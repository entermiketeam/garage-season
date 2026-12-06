package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Вода. В Саву, Дунай и море теперь можно заехать — и утонуть.
//   - У берега мелко (вброд), дальше глубина растёт до 3–4 м.
//   - На глубине машина сначала держится на плаву и её сносит течением, потом набирает воду
//     (быстрее с открытыми дверями) и уходит на дно носом вперёд (мотор тяжёлый).
//   - Вода в воздухозаборнике — гидроудар: мотор глохнет, гнутся шатуны. Проводку замыкает.
//   - Под водой у водителя ~12 секунд воздуха: F — выбраться и выплыть на берег.
//   - Утонувшую машину вытаскивает эвакуатор с водолазом (T) — 150 марок.

const (
	waterWade    = 0.32 // м — глубже колёса уже не достают до дна, машина плывёт
	waterBreath  = 12.0 // с воздуха под водой
	divePrice    = 150  // эвакуатор с водолазом
	riverMaxBed  = 3.4
	seaMaxBed    = 4.2
	waterSurface = 0.0
)

type waterState struct {
	In     bool    // машина в глубокой воде
	Depth  float64 // глубина под машиной
	Fill   float64 // сколько воды внутри (0..1)
	Sunk   bool    // лежит на дне, полная воды
	Breath float64 // осталось воздуха у водителя
	Hydro  bool    // мотор хлебнул воды
	Splash float64 // таймер брызг при въезде
	Calm   float64 // пауза: «плюх» и сообщение не повторяются у самой кромки
}

// waterBedAt — глубина реки или моря в точке (0 — суша, мост или мелководье у самой кромки).
func (w *World) waterBedAt(x, z float64) float64 {
	d := 0.0
	if len(w.Rivers) > 0 {
		if e := -w.riverEdge(x, z); e > 0 && !w.onRoad(x, z) {
			d = math.Min(riverMaxBed, 0.18+e*0.3)
		}
	}
	for _, b := range w.Biomes {
		if b.Kind != BiomeBeach {
			continue
		}
		if e := b.R*0.75 - math.Hypot(x-b.Sea.X, z-b.Sea.Z); e > 0 {
			d = math.Max(d, math.Min(seaMaxBed, 0.18+e*0.18))
		}
	}
	return d
}

// riverFlow — куда течёт вода в точке (для сноса машины), нулевой вектор — стоячая.
func (w *World) riverFlow(x, z float64) V3 {
	best, dir := 1e18, V3{}
	for i := range w.Rivers {
		r := &w.Rivers[i]
		for j := 0; j+1 < len(r.Pts); j++ {
			if d := segDist(x, z, r.Pts[j], r.Pts[j+1]); d < best {
				best = d
				dir = nrm(V3{r.Pts[j+1][0] - r.Pts[j][0], 0, r.Pts[j+1][1] - r.Pts[j][1]})
			}
		}
	}
	return dir
}

// bridgeRails — перила мостов: с настила в реку не съехать (а с берега — можно).
func (w *World) bridgeRails(x, z *float64, rad float64) bool {
	if len(w.Rivers) == 0 || w.riverEdge(*x, *z) > rad || w.onRoad(*x, *z) {
		return false
	}
	for _, sp := range w.Spans {
		dx, dz := sp.B[0]-sp.A[0], sp.B[1]-sp.A[1]
		l2 := dx*dx + dz*dz
		if l2 < 1e-6 {
			continue
		}
		t := ((*x-sp.A[0])*dx + (*z-sp.A[1])*dz) / l2
		if t < 0 || t > 1 {
			continue
		}
		px, pz := sp.A[0]+dx*t, sp.A[1]+dz*t
		ex, ez := *x-px, *z-pz
		d := math.Hypot(ex, ez)
		if d < sp.HW+rad+1.5 && d > 1e-6 {
			k := (sp.HW - 0.15) / d
			*x, *z = px+ex*k, pz+ez*k
			return true
		}
	}
	return false
}

// nearestDry — ближайшая к (x, z) точка на берегу (куда выплывает водитель).
func (w *World) nearestDry(x, z float64) (float64, float64) {
	for r := 1.0; r < 200; r += 1.5 {
		for k := 0; k < 32; k++ {
			a := float64(k) / 32 * 2 * math.Pi
			px, pz := x+math.Cos(a)*r, z+math.Sin(a)*r
			if w.waterBedAt(px, pz) == 0 && w.riverEdge(px, pz) > 1.2 {
				qx, qz := px, pz
				if !w.pushCircle(&qx, &qz, 0.3, 1.8) {
					return px, pz
				}
			}
		}
	}
	return x, z
}

// floating — колёса не достают до дна.
func (gm *Game) floating() bool {
	wt := &gm.wet
	return wt.In && gm.car.Y > -wt.Depth+0.06
}

// waterTick — машина в воде: плавучесть, затопление, гидроудар, воздух у водителя.
func (gm *Game) waterTick(dt float64) {
	c := &gm.car
	s := gm.st
	w := gm.world
	wt := &gm.wet
	if c.Air {
		return
	}
	// затопленная улица: глубоко и на скорости — мотор хлебнёт воды (у «Торвала» воздухозаборник высоко)
	if fd := w.floodDepthAt(c.X, c.Z); fd > 0.62 && c.Running && math.Abs(c.V) > 1.5 && !wt.Hydro && !longBed(&s.CarData) {
		gm.hydrolock("ГИДРОУДАР! На затопленной дороге мотор хлебнул воды и заглох")
	}
	d := w.waterBedAt(c.X, c.Z)
	wt.Depth = d
	wt.Splash = math.Max(0, wt.Splash-dt)
	wt.Calm = math.Max(0, wt.Calm-dt)
	// с запасом: въехал — глубже 0.36 м, выехал — мельче 0.24 м (у кромки не «дребезжит»)
	wade := wadeDepth(&s.CarData)
	if (!wt.In && d < wade+0.04) || (wt.In && d < wade-0.08) {
		if wt.In && wt.Calm == 0 {
			gm.Msg("Машина выбралась из воды")
			wt.Calm = 4
		}
		wt.In, wt.Sunk = false, false
		if w.floodDepthAt(c.X, c.Z) < 0.3 {
			wt.Hydro = false // из воды выбрались — в следующий раз мотор снова может хлебнуть воды
		}
		if d == 0 {
			wt.Fill = math.Max(0, wt.Fill-dt*0.03) // вода вытекает
		}
		wt.Breath = waterBreath
		return
	}
	if !wt.In {
		wt.In, wt.Breath = true, waterBreath
		if wt.Calm == 0 {
			wt.Splash, wt.Calm = 1.2, 4
			gm.snd.Click(6)
			gm.Bad("Машина в воде! Её сносит течением и заливает — выбирайся (F)")
			s.flattenWash()
			s.Grime = math.Min(1, s.Grime+0.4)
		}
	}
	// заливает: через щели, а с открытыми дверями — потоком
	open := math.Max(math.Max(s.DoorL, s.DoorR), math.Max(s.DoorRL, s.DoorRR))
	wt.Fill = math.Min(1, wt.Fill+(0.05+0.25*open)*dt)
	// плавучесть: пока внутри воздух — на плаву (чем больше воды, тем ниже сидит),
	// а когда воды больше половины — машина идёт на дно
	target := -0.42 - 1.1*wt.Fill
	if wt.Fill > 0.55 {
		k := (wt.Fill - 0.55) / 0.45
		target += (-d - target) * k * k
	}
	target = math.Max(-d, target)
	c.Y += (target - c.Y) * math.Min(1, dt*1.4)
	c.VY = 0
	c.Pitch += (-0.16*wt.Fill - c.Pitch) * math.Min(1, dt*1.2) // мотор тяжёлый — нос вниз
	c.Wheelie = 0
	// на плаву: тормозит вода и сносит течение
	c.V *= math.Exp(-dt * 1.3)
	if gm.floating() {
		f := w.riverFlow(c.X, c.Z).Mul(0.6 * dt * (1 - wt.Fill))
		c.X += f.X
		c.Z += f.Z
	}
	sub := -c.Y // насколько низ машины ниже поверхности
	if sub > 0.35 && s.Battery > 0 {
		s.Battery = math.Max(0, s.Battery-0.25*dt) // замыкает проводку
		if c.Ignition && s.Battery <= 0 {
			c.Ignition = false
		}
	}
	if c.Running && sub > wadeDepth(&s.CarData)+0.28 && !wt.Hydro {
		gm.hydrolock("ГИДРОУДАР! Мотор хлебнул воды и заглох — погнуло шатуны")
	}
	if !wt.Sunk && wt.Fill >= 1 && c.Y <= -d+0.03 {
		wt.Sunk = true
		gm.Bad(fmt.Sprintf("Машина утонула и лежит на дне. Вытащить — эвакуатор с водолазом (T), %d марок", divePrice))
		gm.addNews("Ещё одна машина ушла под воду — водолазы готовят трос")
	}
	// водитель под водой
	if gm.inCar && sub > 1.1 {
		prev := wt.Breath
		wt.Breath -= dt
		if prev > 6 && wt.Breath <= 6 {
			gm.Bad("Воздух кончается! F — выбраться из машины")
		}
		if wt.Breath <= 0 {
			gm.die("Утонул вместе с машиной")
		}
	} else {
		wt.Breath = math.Min(waterBreath, wt.Breath+dt*2)
	}
}

// hydrolock — вода в воздухозаборнике: мотор глохнет, гнутся шатуны.
func (gm *Game) hydrolock(msg string) {
	s := gm.st
	gm.wet.Hydro = true
	gm.car.Running = false
	for _, p := range pistons {
		s.P[p].Cond = math.Max(0, s.P[p].Cond*0.4)
	}
	s.P["crankshaft"].Cond = math.Max(0, s.P["crankshaft"].Cond*0.6)
	gm.snd.Click(6)
	gm.Bad(msg)
}

// wadeDepth — до какой глубины машина идёт вброд (у высокого «Торвала» — глубже).
func wadeDepth(cd *CarData) float64 {
	if longBed(cd) {
		return 0.55
	}
	return waterWade
}

// waterVertical — в воде высоту машины задаёт waterTick (не земля).
func (gm *Game) inDeepWater() bool { return gm.wet.In && !gm.car.Air }

// diveTow — эвакуатор с водолазом: машину достают из воды и везут к гаражу.
func (gm *Game) diveTow() bool {
	s := gm.st
	if s.Money < divePrice {
		gm.Warn(fmt.Sprintf("Водолаз с эвакуатором стоят %d марок — не хватает денег", divePrice))
		return false
	}
	s.Money -= divePrice
	gm.towHome()
	s.Battery = 0
	gm.Good(fmt.Sprintf("Водолаз зацепил трос, машину вытащили и привезли к гаражу (-%d марок). Внутри всё мокрое", divePrice))
	return true
}

// ---------- отрисовка ----------

// drawWaterFx — пузыри над тонущей машиной и брызги при въезде.
func (gm *Game) drawWaterFx() {
	wt := &gm.wet
	if !wt.In {
		return
	}
	c := &gm.car
	p := c.Pose()
	t := flagTime
	if wt.Fill < 1 || wt.Splash > 0 {
		n := 10
		if wt.Splash > 0 {
			n = 22
		}
		for i := 0; i < n; i++ {
			ph := math.Mod(t*0.8+float64(i)*0.37, 1)
			l := V3{math.Sin(float64(i)*2.3) * 0.7, 0, math.Cos(float64(i)*1.7) * 1.6}
			q := p.ToWorld(l)
			q.Y = waterSurface + 0.02 + ph*0.05
			r := 0.03 + 0.05*ph
			if wt.Splash > 0 {
				q.Y += wt.Splash * 0.6 * math.Sin(ph*math.Pi)
				r += 0.05
			}
			sphere(rv(q), float32(r), color.RGBA{220, 236, 240, uint8(200 * (1 - ph))})
		}
	}
	// круги на воде вокруг машины
	for k := 0; k < 2; k++ {
		ph := math.Mod(t*0.5+float64(k)*0.5, 1)
		rad := 1.6 + ph*2.5
		col := color.RGBA{200, 220, 225, uint8(140 * (1 - ph))}
		cs := circle(28)
		for i := 0; i < 28; i++ {
			a := V3{c.X + cs[2*i]*rad, waterSurface + 0.015, c.Z + cs[2*i+1]*rad}
			b := V3{c.X + cs[2*i+2]*rad, waterSurface + 0.015, c.Z + cs[2*i+3]*rad}
			a2 := V3{c.X + cs[2*i]*(rad+0.08), waterSurface + 0.015, c.Z + cs[2*i+1]*(rad+0.08)}
			b2 := V3{c.X + cs[2*i+2]*(rad+0.08), waterSurface + 0.015, c.Z + cs[2*i+3]*(rad+0.08)}
			quad(a, b, b2, a2, col)
		}
	}
}

// camUnderwater — камера под водой (в утонувшей машине): мутная зелень на весь экран.
func (gm *Game) camUnderwater() bool {
	cam := gm.camera()
	y := float64(cam.Position.Y)
	return y < waterSurface-0.02 && gm.world.waterBedAt(float64(cam.Position.X), float64(cam.Position.Z)) > 0
}

func (gm *Game) drawWaterHUD() {
	if gm.camUnderwater() {
		a := uint8(170)
		if gm.fog != nil && gm.fog.ok && !noFog {
			a = 55 // муть рисует шейдер — поверх только лёгкая зелень
		}
		rl.DrawRectangle(0, 0, int32(ScreenW), int32(ScreenH), color.RGBA{24, 58, 54, a})
	}
	wt := &gm.wet
	if sw := &gm.swim; !gm.inCar && sw.Depth > 0 && sw.Breath < swimBreathCap()-0.05 {
		drawAirBar(sw.Breath / swimBreathCap())
	}
	if gm.inCar && wt.In && wt.Breath < waterBreath-0.05 {
		w := 260.0
		x, y := ScreenW/2-w/2, ScreenH*0.3
		rect(x-8, y-30, w+16, 54, color.RGBA{0, 0, 0, 160})
		txtC("Воздух", ScreenW/2, y-26, 18, color.RGBA{200, 230, 255, 255})
		rect(x, y, w, 12, color.RGBA{40, 50, 60, 255})
		k := clamp(wt.Breath/waterBreath, 0, 1)
		col := color.RGBA{90, 180, 255, 255}
		if k < 0.5 {
			col = color.RGBA{255, 90, 80, 255}
		}
		rect(x, y, w*k, 12, col)
	}
}

// drawAirBar — полоска воздуха под водой.
func drawAirBar(k float64) {
	w := 260.0
	x, y := ScreenW/2-w/2, ScreenH*0.3
	rect(x-8, y-30, w+16, 54, color.RGBA{0, 0, 0, 160})
	txtC("Воздух", ScreenW/2, y-26, 18, color.RGBA{200, 230, 255, 255})
	rect(x, y, w, 12, color.RGBA{40, 50, 60, 255})
	col := color.RGBA{90, 180, 255, 255}
	if k < 0.35 {
		col = color.RGBA{255, 90, 80, 255}
	}
	rect(x, y, w*clamp(k, 0, 1), 12, col)
}
