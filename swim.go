package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Плавание. В Саву, Дунай и море можно зайти пешком:
//   - по грудь (до 1,25 м) — идёшь по дну, чем глубже, тем медленнее;
//   - глубже — плывёшь: голова над водой, W/A/S/D — плыть, Ctrl — кролем быстрее (голод растёт
//     быстрее), Shift — нырнуть, Пробел — всплыть. Отпустил Shift — сам всплываешь;
//   - под водой воздуха ~20 с (в ледяной зимней воде — 10 с), кончился — утонул;
//   - реку сносит течением, с деталью или инструментом в руках глубоко не зайти;
//   - купание смывает грязь; из утонувшей машины теперь выбираешься в воду и плывёшь сам.

const (
	wadeMax       = 1.25 // глубже — уже не достаёшь до дна
	swimBreathMax = 20.0 // с воздуха под водой
	swimEye       = 0.14 // глаза над водой, когда плывёшь
)

type swimState struct {
	On      bool    // плывёт (не достаёт до дна)
	Depth   float64 // глубина под ногами
	Dive    float64 // насколько глаза ниже поверхности (0 — голова над водой)
	Off     float64 // сдвиг глаз по высоте (вода по грудь, плывёшь, нырнул)
	Breath  float64
	Phase   float64 // фаза гребка (руки)
	Dist    float64 // проплыл, м
	Under   float64 // сколько уже под водой, с
	FromCar bool    // выбрался из утонувшей машины — плывёт к берегу
	warnT   float64
	strokeT float64
	cold    bool
}

// swimBreathCap — сколько воздуха: в ледяной воде меньше.
func swimBreathCap() float64 {
	if iceWater() {
		return swimBreathMax / 2
	}
	return swimBreathMax
}

// swimBlocked — с этим в руках глубоко не зайти.
func (gm *Game) swimBlocked() string {
	switch {
	case isRod(gm.held) || isCarp(gm.held) || isSponge(gm.held):
		return "" // удочка, карась и губка лёгкие — с ними можно плыть
	case gm.held != "":
		return itemName(gm.held)
	case gm.st.Hand != "":
		return handName(gm.st.Hand)
	}
	return ""
}

// swimMove — шаг по воде: можно ли сюда (с вещью в руках глубоко нельзя). Возвращает true,
// если шаг отменён.
func (gm *Game) swimMove(ox, oz float64) bool {
	w := gm.world
	if what := gm.swimBlocked(); what != "" && w.waterBedAt(gm.px, gm.pz) >= 1.0 && w.waterBedAt(gm.px, gm.pz) > w.waterBedAt(ox, oz) {
		gm.px, gm.pz = ox, oz
		if gm.swim.warnT <= 0 {
			gm.swim.warnT = 4
			gm.Warn("С «" + what + "» в руках не поплывёшь — положи на берегу (ПКМ)")
		}
		return true
	}
	return false
}

// swimSpeed — скорость пешком/вплавь с учётом глубины.
func (gm *Game) swimSpeed(sp float64, run bool) float64 {
	sw := &gm.swim
	switch {
	case sw.On && run:
		return 2.1 // кроль
	case sw.On:
		return 1.3 // брасс
	case sw.Depth > 0:
		return sp * math.Max(0.35, 1-0.6*sw.Depth/wadeMax)
	}
	if fd := gm.world.floodDepthAt(gm.px, gm.pz); fd > 0.15 {
		return sp * math.Max(0.45, 1-0.6*fd) // разлив по колено
	}
	return sp
}

// swimTick — вода под ногами: вброд/вплавь, нырок, воздух, течение, купание.
func (gm *Game) swimTick(dt float64, moving bool) {
	s := gm.st
	w := gm.world
	sw := &gm.swim
	sw.warnT -= dt
	d := w.waterBedAt(gm.px, gm.pz)
	if w.onRoad(gm.px, gm.pz) {
		d = 0 // настил моста
	}
	wasOn, wasWet := sw.On, sw.Depth > 0.3
	sw.Depth = d
	sw.On = d >= wadeMax
	if sw.On && !wasOn {
		gm.snd.Click(8)
		if !wasWet {
			gm.Msg("Плюх! Плывёшь: W — вперёд, Ctrl — быстрее, Shift — нырнуть, Пробел — всплыть")
		} else {
			gm.Msg("Дно ушло из-под ног — плывёшь (Shift — нырнуть, Пробел — всплыть)")
		}
		sw.Breath = math.Max(sw.Breath, 0)
		if iceWater() && !sw.cold {
			sw.cold = true
			gm.Bad("Вода ледяная! Долго не проплаваешь, под водой воздуха вдвое меньше")
		}
	}
	if d > 0.3 && !wasWet && !sw.On {
		gm.snd.Click(8)
	}
	if !sw.On && wasOn {
		gm.snd.Click(7)
		sw.Dive = 0
		if d == 0 || d < wadeMax {
			if sw.FromCar {
				sw.FromCar = false
				gm.achieve("swam")
				gm.Good(fmt.Sprintf("Доплыл до берега! Машину вытащит эвакуатор с водолазом (T) за %d марок", divePrice))
			}
		}
	}
	if !iceWater() {
		sw.cold = false
	}
	// глаза: по дну — ниже на глубину; вплавь — у поверхности; нырок — под ней
	target := 0.0
	switch {
	case sw.On:
		if rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) {
			sw.Dive = math.Min(gm.diveLimit(d), sw.Dive+dt*1.1) // ныряешь, но не глубже дна
		} else if rl.IsKeyDown(rl.KeySpace) {
			sw.Dive = math.Max(0, sw.Dive-dt*1.6)
		} else {
			sw.Dive = math.Max(0, sw.Dive-dt*0.8) // сам всплываешь
		}
		bob := 0.03 * math.Sin(float64(gm.frame)/60*2.1)
		if sw.Dive > 0.05 {
			bob = 0
		}
		target = swimEye + bob - sw.Dive - gm.eye
	case d > 0:
		target = -d
	}
	sw.Off += (target - sw.Off) * math.Min(1, dt*6)
	// течение и гребки
	if sw.On {
		f := w.riverFlow(gm.px, gm.pz).Mul(0.45 * dt)
		gm.px += f.X
		gm.pz += f.Z
		if moving {
			sw.Phase += dt * 2.6
			sw.Dist += 1.3 * dt
			sw.strokeT -= dt
			if sw.strokeT <= 0 {
				sw.strokeT = 1.2
				gm.snd.Click(9)
			}
		} else {
			sw.Phase += dt * 0.8 // руки чуть шевелятся — держишься на воде
		}
		s.Hunger = math.Min(100, s.Hunger+dt*100/1500*0.7) // плавать — тратить силы
		if iceWater() {
			s.Hunger = math.Min(100, s.Hunger+dt*100/1500)
		}
		if sw.Dist >= 50 {
			gm.achieve("swimmer")
		}
	}
	// воздух
	under := gm.eyeY() < waterSurface-0.05 && d > 0
	if under {
		sw.Under += dt
		prev := sw.Breath
		sw.Breath -= dt
		if prev > 6 && sw.Breath <= 6 {
			gm.Bad("Воздух кончается — всплывай (Пробел)!")
		}
		if sw.Under >= 10 {
			gm.achieve("diver")
		}
		if sw.Breath <= 0 {
			gm.die("Утонул — нырнул и не рассчитал воздух")
			return
		}
	} else {
		sw.Under = 0
		sw.Breath = math.Min(swimBreathCap(), sw.Breath+dt*4)
	}
	// вода смывает грязь
	if d > 0.6 && s.Dirt > 0 {
		before := s.Dirt
		s.Dirt = math.Max(0, s.Dirt-dt*6)
		if before > 30 && s.Dirt <= 30 {
			gm.Good("Искупался — грязь смыло")
		}
	}
}

// diveLimit — насколько глубоко можно нырнуть: до дна, а над затонувшей машиной — до её крыши.
func (gm *Game) diveLimit(d float64) float64 {
	lim := d - 0.35
	if top := gm.wreckFloor(gm.px, gm.pz); top > -1e8 {
		lim = math.Min(lim, swimEye-(top+0.45))
	}
	return math.Max(0, lim)
}

// eyeY — высота глаз героя (с учётом воды).
func (gm *Game) eyeY() float64 {
	return gm.eye + gm.py + gm.world.groundY(gm.px, gm.pz) + gm.swim.Off
}

// swimOut — выбраться из машины в воде: дальше — вплавь к берегу.
func (gm *Game) swimOut() {
	c := &gm.car
	w := gm.world
	side := c.Pose().ToWorld(V3{1.3, 0, 0})
	gm.px, gm.pz = side.X, side.Z
	gm.pitch = 0.1
	gm.yaw = c.H
	gm.inCar = false
	s := gm.st
	s.Dirt = math.Min(100, s.Dirt+20)
	sw := &gm.swim
	sw.Breath = math.Max(4, gm.wet.Breath) // сколько воздуха осталось в машине (+ рывок)
	sw.Depth = w.waterBedAt(gm.px, gm.pz)
	sw.On = sw.Depth >= wadeMax
	sw.Dive = math.Max(0, math.Min(sw.Depth-0.35, -c.Y-0.6))
	sw.Off = swimEye - sw.Dive - gm.eye
	if !sw.On {
		sw.Off = -sw.Depth
	}
	sw.FromCar = true
	gm.snd.Click(8)
	if sw.Dive > 0.3 {
		gm.Warn("Выбрался через окно под водой — всплывай (Пробел) и плыви к берегу!")
	} else {
		gm.Warn("Выбрался из машины в воду — плыви к берегу (W)")
	}
}

// drawSwimFx — круги на воде вокруг пловца (свои и других игроков).
func drawSwimRings(x, z, k float64) {
	t := flagTime
	for j := 0; j < 2; j++ {
		ph := math.Mod(t*0.7+float64(j)*0.5, 1)
		rad := 0.35 + ph*0.9
		col := color.RGBA{215, 232, 236, uint8(120 * (1 - ph) * k)}
		cs := circle(20)
		for i := 0; i < 20; i++ {
			a := V3{x + cs[2*i]*rad, waterSurface + 0.02, z + cs[2*i+1]*rad}
			b := V3{x + cs[2*i+2]*rad, waterSurface + 0.02, z + cs[2*i+3]*rad}
			a2 := V3{x + cs[2*i]*(rad+0.05), waterSurface + 0.02, z + cs[2*i+1]*(rad+0.05)}
			b2 := V3{x + cs[2*i+2]*(rad+0.05), waterSurface + 0.02, z + cs[2*i+3]*(rad+0.05)}
			quad(a, b, b2, a2, col)
		}
	}
}

func (gm *Game) drawSwimFx() {
	if gm.inCar || gm.swim.Depth < 0.3 || gm.swim.Dive > 0.3 {
		return
	}
	drawSwimRings(gm.px, gm.pz, 1)
}

// drawSwimHands — руки гребут брассом: вперёд, в стороны, к груди.
func (gm *Game) drawSwimHands(o, f, r, u V3) {
	V := func(x, y, z float64) V3 { return o.Add(r.Mul(x)).Add(u.Mul(y)).Add(f.Mul(z)) }
	shR, shL := V(0.24, -0.42, 0.0), V(-0.24, -0.42, 0.0)
	p := math.Mod(gm.swim.Phase, 1)
	// 0..0.35 — вытянуть вперёд, 0.35..0.7 — развести в стороны, 0.7..1 — к груди
	var x, y, z, curl float64
	switch {
	case p < 0.35:
		k := p / 0.35
		x, y, z, curl = 0.12-0.08*k, -0.2+0.06*k, 0.28+0.2*k, 0.15
	case p < 0.7:
		k := (p - 0.35) / 0.35
		x, y, z, curl = 0.04+0.32*k, -0.14-0.04*k, 0.48-0.16*k, 0.25
	default:
		k := (p - 0.7) / 0.3
		x, y, z, curl = 0.36-0.24*k, -0.18-0.02*k, 0.32-0.04*k, 0.45
	}
	for _, side := range []float64{1, -1} {
		sh := shR
		if side < 0 {
			sh = shL
		}
		w := V(side*x, y, z)
		dir := f.Mul(0.8).Add(r.Mul(side * 0.35)).Add(u.Mul(-0.1)).Norm()
		drawArm(sh, w, dir, r, side, curl, 0.4) // ладони вниз и наружу
	}
}
