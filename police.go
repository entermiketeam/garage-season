package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"
)

// Полиция. Две машины патрулируют кольцевую, третья дежурит у участка в городке.
//   - Если полицейский рядом видит нарушение (превышение скорости, ДТП, езда без прав,
//     таран полицейской машины), включается мигалка и начинается погоня.
//   - Остановишься рядом с полицией на пару секунд — выпишут штраф (за все нарушения погони).
//   - Уйдёшь дальше чем на ~260 м и продержишься — «оторвался».
//   - Чем больше нарушений во время погони, тем выше розыск и тем больше машин подключается.

type Cop struct {
	X, Z, H, V float64
	Mode       int
	S, Dir     float64    // патруль по кольцевой
	Home       [3]float64 // место у участка (у дежурной машины)
	CD         *CarData
	Stuck, Rev float64
	HitCD      float64
	Beat       bool // патрульная (а не дежурная)
}

const (
	copPatrol = iota
	copChase
	copReturn
	copParked
)

const (
	copMaxV       = 37.0 // м/с (~133 км/ч)
	copSeeDist    = 75.0 // м — с такого расстояния полиция замечает нарушение
	copLoseDist   = 260.0
	copLoseTime   = 12.0
	copStopTime   = 2.0
	copCatchDist  = 9.0
	townLimitKmh  = 80.0 // в городе
	roadLimitKmh  = 110.0
	lookCopShirt  = 0
	copFineSpeed  = 80
	copFineCrash  = 150
	copFineRam    = 300
	copFineNoLic  = 100
	copFineEscape = 60  // добавка за каждую ступень розыска
	copGiveUp     = 150 // с — дольше погоня не длится
)

var lookCop = Look{
	Skin: color.RGBA{222, 180, 150, 255}, Hair: color.RGBA{60, 50, 40, 255},
	Shirt: color.RGBA{40, 58, 96, 255}, Sleeve: color.RGBA{40, 58, 96, 255},
	Pants: color.RGBA{30, 40, 66, 255}, Shoes: color.RGBA{20, 20, 22, 255},
	Hat: 1, HatCol: color.RGBA{30, 42, 76, 255}, Mustache: true, Height: 1.03,
}

func makePoliceCar() *CarData {
	cd := makeFullCar("sedan4", [3]uint8{236, 238, 240})
	cd.Model, cd.Police = "passat", true
	cd.Name = "Полиция"
	return cd
}

func newCops(w *World) []*Cop {
	var out []*Cop
	total := w.roadLength()[len(w.Road)]
	for i := 0; i < 2; i++ {
		c := &Cop{S: total * (0.2 + 0.5*float64(i)), Dir: float64(1 - 2*i), Mode: copPatrol, Beat: true, CD: makePoliceCar(), V: 13}
		c.placeOnRoad(w)
		out = append(out, c)
	}
	if w.PoliceSpot != ([3]float64{}) {
		c := &Cop{Mode: copParked, Home: w.PoliceSpot, CD: makePoliceCar()}
		c.X, c.Z, c.H = w.PoliceSpot[0], w.PoliceSpot[1], w.PoliceSpot[2]
		out = append(out, c)
	}
	for _, c := range out {
		c.sync()
	}
	return out
}

func (c *Cop) sync() {
	c.CD.CarX, c.CD.CarZ, c.CD.CarH = c.X, c.Z, c.H
	c.CD.Siren = c.Mode == copChase
}

// placeOnRoad — патрульная едет по своей полосе кольцевой.
func (c *Cop) placeOnRoad(w *World) {
	p, tan := w.roadAt(c.S)
	f := tan.Mul(c.Dir)
	right := V3{-f.Z, 0, f.X}
	pos := p.Add(right.Mul(1.75))
	c.X, c.Z, c.H = pos.X, pos.Z, math.Atan2(f.X, -f.Z)
}

// playerMotion — где игрок и с какой скоростью (на чём бы он ни был).
func (gm *Game) playerMotion() (V3, V3, bool) {
	switch {
	case gm.inCar:
		c := &gm.car
		return V3{c.X, 0, c.Z}, V3{math.Sin(c.H), 0, -math.Cos(c.H)}.Mul(c.V), true
	case gm.onMoped:
		m := &gm.moped
		return V3{m.X, 0, m.Z}, V3{math.Sin(m.H), 0, -math.Cos(m.H)}.Mul(m.V), true
	case gm.onTruck:
		m := &gm.truck
		return V3{m.X, 0, m.Z}, V3{math.Sin(m.H), 0, -math.Cos(m.H)}.Mul(m.V), true
	}
	p := gm.playerPos()
	return V3{p.X, 0, p.Z}, V3{}, false
}

// inTown — точка внутри кольцевой (городские улицы).
func (w *World) inTown(x, z float64) bool {
	n := len(w.Road)
	if n == 0 {
		return false
	}
	a := math.Atan2(z, x)
	if a < 0 {
		a += 2 * math.Pi
	}
	i := int(a/(2*math.Pi)*float64(n)+0.5) % n
	r := math.Hypot(w.Road[i][0], w.Road[i][1])
	return math.Hypot(x, z) < r-12
}

// nearestCop — ближайшая полицейская машина к точке (и расстояние).
func (gm *Game) nearestCop(p V3, chasingOnly bool) (*Cop, float64) {
	var best *Cop
	bd := 1e18
	for _, c := range gm.cops {
		if chasingOnly && c.Mode != copChase {
			continue
		}
		if d := math.Hypot(c.X-p.X, c.Z-p.Z); d < bd {
			best, bd = c, d
		}
	}
	return best, bd
}

// offense — нарушение; если полиция рядом — погоня (или розыск растёт).
func (gm *Game) offense(why string, fine int) {
	if gm.dead || !gm.st.Started {
		return
	}
	p, _, _ := gm.playerMotion()
	if _, d := gm.nearestCop(p, false); d > copSeeDist && gm.wanted == 0 {
		return // никто не видел
	}
	gm.addWanted(why, fine)
}

func (gm *Game) addWanted(why string, fine int) {
	first := gm.wanted == 0
	if gm.wanted < 3 {
		gm.wanted++
	}
	gm.wantFine += fine
	dup := false
	for _, w := range gm.wantWhy {
		if w == why {
			dup = true
		}
	}
	if !dup {
		gm.wantWhy = append(gm.wantWhy, why)
	}
	gm.chaseLost = 0
	p, _, _ := gm.playerMotion()
	rad := 320.0 * float64(gm.wanted)
	for _, c := range gm.cops {
		d := math.Hypot(c.X-p.X, c.Z-p.Z)
		if d < rad || gm.wanted >= 3 || (gm.wanted >= 2 && c.Mode == copParked) {
			c.Mode = copChase
		}
	}
	if c, _ := gm.nearestCop(p, false); c != nil && c.Mode != copChase {
		c.Mode = copChase
	}
	if first {
		gm.addNews("Погоня! Полиция преследует водителя: " + why)
		gm.snd.Click(6)
		gm.Bad("ПОЛИЦИЯ! За тобой погоня: " + why + ". Остановись рядом с полицией — выпишут штраф. Или попробуй оторваться")
	} else {
		gm.Warn("Розыск растёт: " + why)
	}
}

// copTick — патруль, погоня, штраф.
func (gm *Game) copTick(dt float64) {
	w := gm.world
	if gm.cops == nil {
		gm.cops = newCops(w)
	}
	gm.busted = math.Max(0, gm.busted-dt)
	gm.copSpeedCD = math.Max(0, gm.copSpeedCD-dt)
	pp, pv, driving := gm.playerMotion()
	// превышение скорости на глазах у полиции
	if driving && gm.copSpeedCD == 0 && !gm.dead && w.dragDist(pp.X, pp.Z) > 25 {
		kmh := pv.Len() * 3.6
		limit := roadLimitKmh
		if w.inTown(pp.X, pp.Z) {
			limit = townLimitKmh
		}
		if kmh > limit {
			if _, d := gm.nearestCop(pp, false); d < copSeeDist {
				gm.copSpeedCD = 15
				gm.offense(fmt.Sprintf("превышение скорости (%d км/ч при %d)", int(kmh), int(limit)), copFineSpeed)
			}
		}
	}
	// без прав за рулём
	if driving && gm.inCar && !gm.st.License && pv.Len() > 3 && gm.copSpeedCD == 0 {
		if _, d := gm.nearestCop(pp, false); d < 35 {
			gm.copSpeedCD = 30
			gm.offense("езда без прав", copFineNoLic)
		}
	}
	for _, c := range gm.cops {
		c.HitCD = math.Max(0, c.HitCD-dt)
		switch c.Mode {
		case copPatrol:
			gm.copPatrol(c, dt)
		case copChase:
			lead := clamp(math.Hypot(c.X-pp.X, c.Z-pp.Z)/40, 0, 1) * 0.8
			target := pp.Add(pv.Mul(lead))
			d := math.Hypot(c.X-pp.X, c.Z-pp.Z)
			want := copMaxV
			if d < 18 {
				want = math.Max(0, pv.Len()*0.95+(d-8)*0.6) // вплотную — подстраивается, не таранит
			}
			gm.copDrive(c, target, want, dt)
		case copReturn:
			if c.Beat {
				s := w.roadSAt(c.X, c.Z)
				p, tan := w.roadAt(s)
				if math.Hypot(p.X-c.X, p.Z-c.Z) < 6 {
					c.S, c.Mode = s, copPatrol
					f := V3{math.Sin(c.H), 0, -math.Cos(c.H)}
					c.Dir = 1
					if f.Dot(tan) < 0 {
						c.Dir = -1
					}
					break
				}
				gm.copDrive(c, p, 16, dt)
			} else {
				home := V3{c.Home[0], 0, c.Home[1]}
				if math.Hypot(home.X-c.X, home.Z-c.Z) < 3 {
					c.X, c.Z, c.H, c.V, c.Mode = c.Home[0], c.Home[1], c.Home[2], 0, copParked
					break
				}
				gm.copDrive(c, home, 14, dt)
			}
		}
		gm.copCollide(c)
		c.sync()
	}
	gm.chaseTick(dt, pp, pv)
}

// copPatrol — едет по кольцевой, притормаживает перед машинами.
func (gm *Game) copPatrol(c *Cop, dt float64) {
	want := 14.0
	f := V3{math.Sin(c.H), 0, -math.Cos(c.H)}
	r := V3{-f.Z, 0, f.X}
	obst := [][2]float64{}
	for _, cc := range carCircles(gm.car.X, gm.car.Z, gm.car.H) {
		obst = append(obst, cc)
	}
	for _, t := range gm.traffic {
		obst = append(obst, [2]float64{t.CD.CarX, t.CD.CarZ})
	}
	for _, o := range gm.cops {
		if o != c {
			obst = append(obst, [2]float64{o.X, o.Z})
		}
	}
	p := gm.playerPos()
	obst = append(obst, [2]float64{p.X, p.Z})
	for _, o := range obst {
		dx, dz := o[0]-c.X, o[1]-c.Z
		ahead := dx*f.X + dz*f.Z
		lat := dx*r.X + dz*r.Z
		if ahead > 2.5 && ahead < 40 && math.Abs(lat) < 2.3 {
			want = math.Min(want, math.Max(0, (ahead-7)*0.6))
		}
	}
	c.V = approach(c.V, want, 5*dt)
	c.S += c.V * c.Dir * dt
	c.placeOnRoad(gm.world)
}

// copDrive — едет к цели как машина: поворачивает с ограничением, объезжает препятствия,
// застрял — сдаёт назад.
func (gm *Game) copDrive(c *Cop, target V3, want float64, dt float64) {
	w := gm.world
	dx, dz := target.X-c.X, target.Z-c.Z
	desired := math.Atan2(dx, -dz)
	diff := math.Remainder(desired-c.H, 2*math.Pi)
	// объезд: если впереди стена, дом, дерево или вода — выбираем свободную сторону
	f := func(a, l float64) (float64, float64) { return c.X + math.Sin(c.H+a)*l, c.Z - math.Cos(c.H+a)*l }
	if c.V > 2 {
		ax, az := f(0, 7+c.V*0.4)
		if w.copBlocked(ax, az) {
			lx, lz := f(-0.6, 8)
			rx, rz := f(0.6, 8)
			switch {
			case !w.copBlocked(lx, lz) && (w.copBlocked(rx, rz) || diff < 0):
				diff = -0.8
			case !w.copBlocked(rx, rz):
				diff = 0.8
			default:
				want = math.Min(want, 4)
			}
		}
	}
	if math.Abs(diff) > 1.0 {
		want = math.Min(want, 9) // крутой поворот — сбросить скорость
	}
	if c.Rev > 0 {
		// сдаёт назад, выкручивая руль
		c.Rev -= dt
		c.V = approach(c.V, -4, 8*dt)
		diff = -diff
	} else {
		acc := 6.5
		if want < c.V {
			acc = 10
		}
		c.V = approach(c.V, want, acc*dt)
	}
	steer := clamp(diff, -0.6, 0.6)
	yaw := c.V * math.Tan(steer) / 2.45
	if la := math.Abs(yaw * c.V); la > 9 {
		yaw *= 9 / la
	}
	c.H += yaw * dt
	ox, oz := c.X, c.Z
	c.X += math.Sin(c.H) * c.V * dt
	c.Z += -math.Cos(c.H) * c.V * dt
	for _, cc := range carCircles(c.X, c.Z, c.H) {
		if w.canyonBlocked(cc[0], cc[1]) {
			c.X, c.Z, c.V = ox, oz, 0 // в каньон за нарушителем не полезет
			break
		}
	}
	// столкновения с миром
	fx, fz := math.Sin(c.H), -math.Cos(c.H)
	hit := false
	for _, off := range []float64{1.2, -1.2} {
		x, z := c.X+fx*off, c.Z+fz*off
		ox, oz := x, z
		if w.pushCircle(&x, &z, 0.85, 2) {
			hit = true
		}
		w.pushOutOfRiver(&x, &z, 0.85)
		w.pushOutOfSea(&x, &z, 0.85)
		c.X += x - ox
		c.Z += z - oz
	}
	if hit {
		c.V *= 0.6
	}
	if c.Mode == copChase && math.Abs(c.V) < 1.5 && c.Rev <= 0 && math.Hypot(dx, dz) > 12 {
		c.Stuck += dt
		if c.Stuck > 1.4 {
			c.Stuck, c.Rev = 0, 1.3
		}
	} else {
		c.Stuck = 0
	}
}

// copBlocked — туда полицейской машине не проехать.
func (w *World) copBlocked(x, z float64) bool {
	for _, b := range w.Boxes {
		if b.Solid && b.Min.Y < 1.5 && x > b.Min.X-1 && x < b.Max.X+1 && z > b.Min.Z-1 && z < b.Max.Z+1 {
			return true
		}
	}
	if w.riverEdge(x, z) < 1.5 && !w.onRoad(x, z) {
		return true
	}
	if w.canyonBlocked(x, z) {
		return true
	}
	for _, t := range w.Trees {
		if math.Abs(t.X-x) < 1.3 && math.Abs(t.Z-z) < 1.3 && !smallFlora(t.Kind) {
			return true
		}
	}
	return false
}

// copCollide — столкновение полицейской машины с машиной игрока и трафиком.
func (gm *Game) copCollide(c *Cop) {
	circles := carCircles(c.X, c.Z, c.H)
	pc := &gm.car
	for _, a := range carCircles(pc.X, pc.Z, pc.H) {
		for _, b := range circles {
			d := math.Hypot(a[0]-b[0], a[1]-b[1])
			if d >= 1.7 || d == 0 {
				continue
			}
			k := (1.7 - d) / 2
			nx, nz := (a[0]-b[0])/d, (a[1]-b[1])/d
			pc.X += nx * k
			pc.Z += nz * k
			c.X -= nx * k
			c.Z -= nz * k
			if c.HitCD > 0 {
				continue
			}
			c.HitCD = 1.2
			pv := V3{math.Sin(pc.H), 0, -math.Cos(pc.H)}.Mul(pc.V)
			cv := V3{math.Sin(c.H), 0, -math.Cos(c.H)}.Mul(c.V)
			rel := pv.Sub(cv).Len()
			if rel > 4 {
				l := pc.Pose().ToLocal(V3{b[0], 0, b[1]})
				dir := 0
				switch {
				case math.Abs(l.Z) > math.Abs(l.X) && l.Z < 0:
					dir = 1
				case math.Abs(l.Z) <= math.Abs(l.X) && l.X > 0:
					dir = 2
				case math.Abs(l.Z) <= math.Abs(l.X):
					dir = 3
				}
				if gm.inCar {
					gm.crash(rel*0.8, dir)
				}
				// таран: если врезался сам игрок (он ехал быстрее)
				if pv.Len() > cv.Len() && gm.inCar {
					gm.addWanted("таран полицейской машины", copFineRam)
				}
			}
			pc.V *= 0.5
			c.V *= 0.4
		}
	}
	for _, t := range gm.traffic {
		for _, b := range carCircles(t.CD.CarX, t.CD.CarZ, t.CD.CarH) {
			for _, a := range circles {
				d := math.Hypot(a[0]-b[0], a[1]-b[1])
				if d < 1.7 && d > 0 {
					c.X += (a[0] - b[0]) / d * (1.7 - d)
					c.Z += (a[1] - b[1]) / d * (1.7 - d)
					t.Stop = math.Max(t.Stop, 2)
				}
			}
		}
	}
}

// chaseTick — поймали или оторвался.
func (gm *Game) chaseTick(dt float64, pp, pv V3) {
	if gm.wanted == 0 {
		gm.stopT, gm.chaseLost, gm.chaseT = 0, 0, 0
		return
	}
	gm.chaseT += dt
	if gm.chaseT > copGiveUp && gm.stopT == 0 {
		// спрятался там, куда машине не проехать, — полиция в конце концов уезжает
		gm.endChase()
		gm.Good("Полиция потеряла тебя из виду и уехала")
		return
	}
	_, d := gm.nearestCop(pp, true)
	speed := pv.Len()
	near := d < copCatchDist && speed < 1.2
	if !gm.inCar && !gm.onMoped && !gm.onTruck && gm.bike == nil {
		near = d < 5 // пешком — догоняют и всё
	}
	if near {
		gm.stopT += dt
	} else {
		gm.stopT = math.Max(0, gm.stopT-dt*0.5)
	}
	if gm.stopT >= copStopTime {
		gm.bust()
		return
	}
	if d > copLoseDist {
		gm.chaseLost += dt
	} else {
		gm.chaseLost = math.Max(0, gm.chaseLost-dt*2)
	}
	if gm.chaseLost > copLoseTime {
		gm.endChase()
		gm.achieve("escape")
		gm.addNews("Полиция упустила нарушителя на кольцевой — водитель скрылся")
		gm.Good("Ты оторвался от полиции!")
	}
}

// bust — штраф: за всё, что натворил во время погони.
func (gm *Game) bust() {
	s := gm.st
	fine := gm.wantFine + copFineEscape*(gm.wanted-1)
	paid := fine
	if s.Money < paid {
		paid = s.Money
	}
	s.Money -= paid
	why := strings.Join(gm.wantWhy, ", ")
	gm.snd.Click(4)
	if paid < fine {
		gm.Bad(fmt.Sprintf("Полиция: штраф %d марок за: %s. Денег не хватило — забрали всё, что было (%d)", fine, why, paid))
	} else {
		gm.Warn(fmt.Sprintf("Полиция выписала штраф %d марок за: %s", fine, why))
	}
	if gm.inCar {
		gm.car.V = 0
	}
	gm.busted = 5
	gm.achieve("fined")
	gm.addNews(fmt.Sprintf("Полиция остановила нарушителя: штраф %d марок за %s", fine, why))
	gm.endChase()
}

func (gm *Game) endChase() {
	gm.wanted, gm.wantFine, gm.wantWhy = 0, 0, nil
	gm.stopT, gm.chaseLost, gm.chaseT = 0, 0, 0
	for _, c := range gm.cops {
		if c.Mode == copChase {
			c.Mode = copReturn
		}
	}
}

// ---------- отрисовка ----------

// drawPoliceLivery — синяя полоса и надпись POLICIJA по бокам, мигалка на крыше.
func drawPoliceLivery(cd *CarData, cp Pose) {
	pushPose(cp)
	blue := color.RGBA{30, 60, 150, 255}
	withMat(matPaint, 0, func() {
		for _, sx := range []float64{1, -1} {
			x0, x1 := sx*0.812, sx*0.818
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			drawBoxMM(V3{x0, 0.64, -1.95}, V3{x1, 0.76, 1.95}, blue)
			size := 0.08
			o := V3{sx * 0.82, 0.66, 0.55}
			if sx < 0 {
				o.Z -= textWidth3D("POLICIJA", size)
			}
			drawText3D("POLICIJA", o, V3{0, 0, -sx}, V3{0, 1, 0}, size, 0.003, color.RGBA{245, 245, 245, 255})
		}
	})
	// мигалка: синий и красный по очереди
	withMat(matPlastic, 0, func() {
		rboxMM(V3{-0.5, 1.32, -0.42}, V3{0.5, 1.35, -0.22}, 0.01, color.RGBA{40, 40, 44, 255})
	})
	on := cd.Siren
	ph := math.Sin(flagTime*14) > 0
	for i, x := range []float64{-0.25, 0.25} {
		col := color.RGBA{40, 80, 200, 255}
		if i == 1 {
			col = color.RGBA{200, 40, 40, 255}
		}
		lit := on && (ph == (i == 0))
		if !lit {
			col = shade(col, 0.45)
		}
		withMat(matLamp, 0, func() {
			rboxMM(V3{x - 0.22, 1.35, -0.4}, V3{x + 0.22, 1.43, -0.24}, 0.03, col)
		})
		if lit {
			glow := withA(col, 70)
			ellipsoid(V3{x, 1.39, -0.32}, 0.4, 0.22, 0.4, glow)
		}
	}
	mPop()
}

// drawCops — полицейские машины (и сам полицейский, пока выписывает штраф).
func (gm *Game) drawCops(camP V3) {
	for _, c := range gm.cops {
		p := c.CD.Pose()
		if p.P.Dist2D(camP) > 260 {
			continue
		}
		drawShadowBlob(p, 0.95, 2.25)
		drawStaticCar(c.CD, false)
		drawPoliceLivery(c.CD, p)
		drawDriver(p, 0)
	}
	if gm.busted > 0 {
		pp, _, _ := gm.playerMotion()
		if c, d := gm.nearestCop(pp, false); c != nil && d < 30 {
			side := c.CD.Pose().ToWorld(V3{1.3, 0, 0.3})
			n := &NPC{X: side.X, Z: side.Z, H: math.Atan2(pp.X-side.X, -(pp.Z - side.Z)), Look: &lookCop}
			drawHumanoid(n)
		}
	}
}

func (gm *Game) drawCopGlass(camP V3) {
	for _, c := range gm.cops {
		if c.CD.Pose().P.Dist2D(camP) < 260 {
			drawStaticGlass(c.CD)
		}
	}
}

// drawPoliceHUD — плашка погони: розыск, штраф, подсказка.
func (gm *Game) drawPoliceHUD() {
	if gm.wanted == 0 || gm.menu != menuNone {
		return
	}
	title := fmt.Sprintf("ПОЛИЦИЯ · розыск %d/3 · штраф %d марок", gm.wanted, gm.wantFine+copFineEscape*(gm.wanted-1))
	hint := "Остановись рядом с полицией — выпишут штраф. Или оторвись (дальше 260 м)"
	if gm.stopT > 0.05 {
		hint = fmt.Sprintf("Стоишь перед полицией: %.1f из %.0f с", gm.stopT, copStopTime)
	} else if gm.chaseLost > 0.5 {
		hint = fmt.Sprintf("Отрываешься: %.0f из %.0f с", gm.chaseLost, copLoseTime)
	}
	w := math.Max(txtW(title, 20), txtW(hint, 16)) + 40
	x, y := ScreenW/2-w/2, 84.0
	bg := color.RGBA{30, 50, 140, 220}
	if math.Sin(flagTime*10) > 0 {
		bg = color.RGBA{150, 30, 30, 220}
	}
	rect(x, y, w, 56, bg)
	txtC(title, ScreenW/2, y+5, 20, color.RGBA{255, 255, 255, 255})
	txtC(hint, ScreenW/2, y+31, 16, color.RGBA{255, 230, 160, 255})
}

// sirenLevel — насколько громко слышна сирена (ближайшая машина в погоне).
func (gm *Game) sirenLevel() float64 {
	pp, _, _ := gm.playerMotion()
	_, d := gm.nearestCop(pp, true)
	return clamp(1-d/240, 0, 1)
}
