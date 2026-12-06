package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Рельеф (трамплины и неровности на дороге), полёт машины, подъём передка
// от разгона и плохой аэродинамики, сцепление шин (драгслики) и вилибар.

type Ramp struct {
	X, Z, H float64 // центр и курс (въезд — с низкой стороны)
	L, W    float64 // длина и ширина
	Top     float64 // высота края
}

// genRamps — трамплины в открытой пустыне (вокруг драг-полосы и у дорог).
func (w *World) genRamps() {
	rng := rand.New(rand.NewSource(2024))
	add := func(x, z, h float64) {
		w.Ramps = append(w.Ramps, Ramp{x, z, h, 9, 4.5, 1.3 + rng.Float64()*0.9})
	}
	if w.DragDir.X != 0 {
		a := w.DragA
		add(a.X+60, a.Z+30, math.Pi/2)
		add(a.X+200, a.Z-32, math.Pi/2)
		add(a.X+320, a.Z+34, -math.Pi/2)
	}
	for len(w.Ramps) < 9 {
		x, z := rng.Float64()*900-450, rng.Float64()*900-450
		if w.roadDist(x, z) < 25 || w.wayDist(x, z) < 15 || w.nearSettlement(x, z) || w.dragDist(x, z) < 20 ||
			w.riverEdge(x, z) < 15 || w.streetDist(x, z) < 15 || w.inBuilding(x, z, 12) || w.nearCanyon(x, z, 30) {
			continue
		}
		bad := false
		for _, b := range w.Boxes {
			if x > b.Min.X-20 && x < b.Max.X+20 && z > b.Min.Z-20 && z < b.Max.Z+20 {
				bad = true
			}
		}
		if !bad {
			add(x, z, rng.Float64()*2*math.Pi)
		}
	}
	// неровности на дороге: пологие бугры через 70–150 м
	total := w.roadLength()[len(w.Road)]
	for s := 40.0; s < total; s += 70 + rng.Float64()*80 {
		w.Bumps = append(w.Bumps, s)
	}
}

const bumpLen, bumpH = 9.0, 0.16

// groundY — высота земли в точке (трамплины, бугры на дороге и каньоны).
func (w *World) groundY(x, z float64) float64 {
	y := 0.0
	for _, r := range w.Ramps {
		dx, dz := x-r.X, z-r.Z
		if dx*dx+dz*dz > 60 {
			continue
		}
		f := V3{math.Sin(r.H), 0, -math.Cos(r.H)}
		along := dx*f.X + dz*f.Z
		lat := dx*f.Z - dz*f.X
		if math.Abs(lat) < r.W/2 && along > -r.L/2 && along < r.L/2 {
			y = math.Max(y, (along+r.L/2)/r.L*r.Top)
		}
	}
	if len(w.Bumps) > 0 && w.roadDist(x, z) < roadW/2+0.5 {
		s := w.roadSAt(x, z)
		for _, b := range w.Bumps {
			if d := s - b; d > -bumpLen/2 && d < bumpLen/2 {
				y = math.Max(y, bumpH*0.5*(1+math.Cos(d/bumpLen*2*math.Pi)))
			}
		}
	}
	return y - w.canyonDepth(x, z)
}

// roadSAt — расстояние вдоль дороги до ближайшей её точки.
func (w *World) roadSAt(x, z float64) float64 {
	cum := w.roadLength()
	n := len(w.Road)
	best, bs := 1e18, 0.0
	for i := 0; i < n; i++ {
		a := w.Road[i]
		if math.Abs(a[0]-x) > 25 || math.Abs(a[1]-z) > 25 {
			continue
		}
		b := w.Road[(i+1)%n]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l2 := dx*dx + dz*dz
		t := clamp(((x-a[0])*dx+(z-a[1])*dz)/l2, 0, 1)
		px, pz := a[0]+dx*t, a[1]+dz*t
		if d := (px-x)*(px-x) + (pz-z)*(pz-z); d < best {
			best, bs = d, cum[i]+t*math.Sqrt(l2)
		}
	}
	return bs
}

// ---------- шины и аэродинамика ----------

func (gm *Game) hasSlicks() bool { return gm.st.Tight("slick_rl") && gm.st.Tight("slick_rr") }
func (gm *Game) hasWheelieBar() bool {
	s := gm.st
	return s.Tight("wbar_frame") && s.Tight("wbar_wheel_l") && s.Tight("wbar_wheel_r")
}

// traction — сколько силы задние колёса могут передать на дорогу (Н).
func (gm *Game) traction(onRoad bool) float64 {
	mu := 0.95
	switch {
	case gm.hasSlicks() && onRoad:
		mu = 1.75 // драгслики на асфальте
	case gm.hasSlicks():
		mu = 0.5 // слики в песке беспомощны
	case !onRoad && longBed(&gm.st.CarData):
		mu = 1.2 // «Торвал» 4×4: тянут все четыре колеса, грунтозацепы
	case !onRoad && gm.st.Body == "pickup":
		mu = 0.9 // пикап — внедорожник
	case !onRoad:
		mu = 0.62
	}
	// снег: на асфальте каша, в поле ещё хуже
	mu *= 1 - 0.42*snowNow
	// при разгоне вес переносится назад — задним колёсам легче
	return mu * carMass * 9.81 * 0.62
}

// aeroLift — насколько кузов «парусит» на скорости (обвес помогает).
func (gm *Game) aeroLift() float64 {
	s := gm.st
	k := map[string]float64{"sedan": 1.0, "pickup": 1.15, "van": 1.45, "bus": 1.5, "muscle": 1.2, "sedan4": 1.0, "wagon": 1.1, "hatch": 1.05, "hatch5": 1.05}[s.Body]
	if k == 0 {
		k = 1
	}
	if s.Tight("spoiler") {
		k *= 0.35
	}
	if s.Tight("c_spoiler") {
		k *= 0.45 // своё антикрыло из листа — чуть хуже магазинного
	}
	if s.Tight("lip_f") {
		k *= 0.8
	}
	if s.Tight("c_lip") {
		k *= 0.85
	}
	if s.Tight("diffuser") {
		k *= 0.85
	}
	return k
}

// verticalTick — высота, полёт, приземление и подъём передка. accel — продольное ускорение.
func (gm *Game) verticalTick(dt, accel float64) {
	c := &gm.car
	w := gm.world
	if gm.inDeepWater() {
		return // в глубокой воде высоту и наклон задаёт вода (waterTick)
	}
	fx, fz := math.Sin(c.H), -math.Cos(c.H)
	yf := w.groundY(c.X+fx*1.25, c.Z+fz*1.25)
	yr := w.groundY(c.X-fx*1.2, c.Z-fz*1.2)
	gy := (yf + yr) / 2
	terrainPitch := math.Atan2(yf-yr, 2.45)

	if c.Air {
		c.VY -= 9.81 * dt
		c.Y += c.VY * dt
		// в полёте нос медленно опускается (над краем обрыва — не круче 70°)
		c.AirPitch += (clamp(terrainPitch, -1.2, 1.2) - c.AirPitch) * 0.6 * dt
		if c.Y <= gy {
			impact := -c.VY
			c.Y, c.VY, c.Air = gy, 0, false
			gm.snd.Click(6)
			if impact > 6 {
				if fall := c.FallTop - gy; gm.inCar && (impact-6)*3+6 >= deathSpeed && fall > 4 {
					gm.die(fmt.Sprintf("Машина сорвалась с обрыва и упала с высоты %d м", int(fall+0.5)))
				}
				gm.crash((impact-6)*3+6, 0)
				gm.Bad("Жёсткое приземление!")
			} else if impact > 3 {
				gm.Msg("Приземлился!")
			}
		}
	} else {
		pred := c.Y + c.VY*dt - 4.9*dt*dt
		// с обрыва каньона машина срывается и на малой скорости
		// (провал под машиной или земля впереди уходит вниз круче 31°)
		cliff := (gy < c.Y-0.5 || yf-yr < -1.5) && w.nearCanyon(c.X, c.Z, 4)
		if (gy < pred-0.03 && math.Abs(c.V) > 6) || cliff {
			// земля ушла вниз быстрее, чем падает машина — полёт
			c.Air, c.Y, c.AirPitch, c.FallTop = true, pred, terrainPitch, c.Y
			if cliff {
				c.AirPitch = c.Pitch // нос опускается постепенно, а не разом
			}
			c.VY -= 9.81 * dt
		} else {
			if dt > 0 {
				c.VY = (gy - c.Y) / dt
			}
			c.Y = gy
		}
	}

	// подъём передка: резкий разгон + «парусность» кузова на скорости
	lift := math.Max(0, accel)/9.81/0.78 + math.Pow(math.Abs(c.V)/58, 2)*gm.aeroLift()
	maxW := 1.3 // без вилибара можно перевернуться назад
	if gm.hasWheelieBar() {
		maxW = 0.06 // колёсики вилибара упираются в землю
	}
	if c.Air {
		lift = 0
	}
	want := 0.0
	if lift > 1 {
		want = (lift - 1) * 0.9
	}
	if want > c.Wheelie {
		c.Wheelie += math.Min(want-c.Wheelie, 1.4*dt)
	} else {
		c.Wheelie = math.Max(want, c.Wheelie-2.2*dt)
	}
	if c.Wheelie > maxW {
		c.Wheelie = maxW
		if !gm.hasWheelieBar() {
			// перевернулся назад
			c.Wheelie, c.V = 0, 0
			gm.crash(15, 1)
			gm.Bad("Машина встала на дыбы и опрокинулась! Поставь вилибар или антикрыло.")
		}
	}
	if c.Wheelie > 0.12 {
		gm.once("wheelie", true, func() {
			gm.Warn("Передок поднимается! Сбрось газ — или поставь вилибар")
		})
	} else {
		gm.flags["wheelie"] = false
	}
	if c.Air {
		c.Pitch = c.AirPitch
	} else {
		c.Pitch = terrainPitch
	}
}

// ---------- отрисовка рельефа ----------

func (gm *Game) drawRamps(camP V3) {
	for _, r := range gm.world.Ramps {
		if math.Hypot(r.X-camP.X, r.Z-camP.Z) > 250 {
			continue
		}
		p := Pose{P: V3{r.X, 0, r.Z}, A: math.Pi - r.H}
		hl, hw := r.L/2, r.W/2
		top := p.ToWorld(V3{0, 0, 0})
		_ = top
		lo1, lo2 := p.ToWorld(V3{-hw, 0, -hl}), p.ToWorld(V3{hw, 0, -hl})
		hi1, hi2 := p.ToWorld(V3{-hw, r.Top, hl}), p.ToWorld(V3{hw, r.Top, hl})
		b1, b2 := p.ToWorld(V3{-hw, 0, hl}), p.ToWorld(V3{hw, 0, hl})
		wood := color.RGBA{150, 110, 70, 255}
		quad(lo1, lo2, hi2, hi1, wood)
		quad(b1, b2, hi2, hi1, shade(wood, 0.6))
		tri(lo1, b1, hi1, shade(wood, 0.75))
		tri(lo2, b2, hi2, shade(wood, 0.75))
		// полосы на въезде
		for i := 1; i < 5; i++ {
			t := float64(i) / 5
			a := p.ToWorld(V3{-hw, r.Top*t + 0.01, -hl + r.L*t})
			b := p.ToWorld(V3{hw, r.Top*t + 0.01, -hl + r.L*t})
			drawLimb(a, b, 0.03, 0.03, color.RGBA{230, 200, 40, 255})
		}
	}
}

// drawBumps — бугры на асфальте.
func (gm *Game) drawBumps(camP V3) {
	w := gm.world
	asph := color.RGBA{86, 86, 90, 255}
	for _, b := range w.Bumps {
		p, tan := w.roadAt(b)
		if p.Dist2D(camP) > 220 {
			continue
		}
		right := V3{-tan.Z, 0, tan.X}
		const n = 8
		for i := 0; i < n; i++ {
			d0 := -bumpLen/2 + bumpLen*float64(i)/n
			d1 := -bumpLen/2 + bumpLen*float64(i+1)/n
			h0 := bumpH * 0.5 * (1 + math.Cos(d0/bumpLen*2*math.Pi))
			h1 := bumpH * 0.5 * (1 + math.Cos(d1/bumpLen*2*math.Pi))
			c0 := p.Add(tan.Mul(d0))
			c1 := p.Add(tan.Mul(d1))
			a := c0.Add(right.Mul(roadW / 2))
			bb := c0.Add(right.Mul(-roadW / 2))
			cc := c1.Add(right.Mul(-roadW / 2))
			dd := c1.Add(right.Mul(roadW / 2))
			a.Y, bb.Y, cc.Y, dd.Y = h0+0.012, h0+0.012, h1+0.012, h1+0.012
			quad(a, bb, cc, dd, shade(asph, 1+(h1-h0)*3))
		}
	}
}
