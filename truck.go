package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Говновоз — служебный грузовик ассенизаторов (едет без сборки).

const truckMax = 19.0

func (gm *Game) nearTruck() bool {
	return pushOutOfTruckTest(gm.truck.Pose(), gm.px, gm.pz, 1.2)
}

func pushOutOfTruckTest(tp Pose, x, z, r float64) bool {
	l := tp.ToLocal(V3{x, 0, z})
	return math.Abs(l.X) < 1.2+r && math.Abs(l.Z) < 3.3+r
}

func pushOutOfTruck(tp Pose, x, z *float64, r float64) bool {
	l := tp.ToLocal(V3{*x, 0, *z})
	hx, hz := 1.2+r, 3.3+r
	if math.Abs(l.X) >= hx || math.Abs(l.Z) >= hz {
		return false
	}
	if hx-math.Abs(l.X) < hz-math.Abs(l.Z) {
		l.X = sign(l.X) * hx
	} else {
		l.Z = sign(l.Z) * hz
	}
	w := tp.ToWorld(l)
	*x, *z = w.X, w.Z
	return true
}

func (gm *Game) updateTruck(dt float64) {
	m := &gm.truck
	if gm.septic != nil && gm.septic.Pumping > 0 {
		m.V = 0
	}
	mdx, mdy := gm.mouseDelta()
	gm.lookYaw = clamp(gm.lookYaw+mdx*0.0028, -2.0, 2.0)
	gm.lookP = clamp(gm.lookP-mdy*0.0028, -1.0, 0.9)
	if rl.IsKeyPressed(rl.KeyC) {
		gm.thirdPerson = !gm.thirdPerson
	}
	key := func(k int32) float64 {
		if rl.IsKeyDown(k) {
			return 1
		}
		return 0
	}
	m.Throttle = approach(m.Throttle, key(rl.KeyW), 2*dt)
	m.Steer = approach(m.Steer, key(rl.KeyD)-key(rl.KeyA), 2*dt)
	if key(rl.KeyS) > 0 && m.V <= 0.3 && m.Throttle < 0.1 {
		m.V = approach(m.V, -3, 2*dt)
	} else {
		if m.V < 0 {
			m.V = approach(m.V, 0, 6*dt)
		}
		m.V += m.Throttle * 1.8 * (1 - m.V/truckMax) * dt
		drag := 0.3 + 0.01*m.V*m.V
		if !gm.world.onRoad(m.X, m.Z) {
			drag += 1.0
		}
		if key(rl.KeyS)+key(rl.KeySpace) > 0 {
			drag += 6
		}
		if m.V > 0 {
			m.V = math.Max(0, m.V-drag*dt)
		}
	}
	delta := m.Steer * 0.55 / (1 + m.V*m.V/250)
	m.H += m.V * math.Tan(delta) / 3.6 * dt
	if math.Abs(m.V) < 0.5 {
		m.H += m.Steer * 0.4 * dt
	}
	ox, oz := m.X, m.Z
	m.X += math.Sin(m.H) * m.V * dt
	m.Z += -math.Cos(m.H) * m.V * dt
	for _, off := range []float64{2.6, 0, -2.6} {
		x, z := m.X+math.Sin(m.H)*off, m.Z-math.Cos(m.H)*off
		if gm.world.canyonBlocked(x, z) {
			m.X, m.Z, m.V = ox, oz, 0
			gm.Warn("Обрыв! Говновоз в каньон не полезет")
			break
		}
	}
	hit := false
	fx, fz := math.Sin(m.H), -math.Cos(m.H)
	for _, off := range []float64{2.0, -2.0} {
		x, z := m.X+fx*off, m.Z+fz*off
		ox, oz := x, z
		if gm.world.pushCircle(&x, &z, 1.3, 3) {
			hit = true
			m.X += x - ox
			m.Z += z - oz
		}
		for _, t := range gm.world.Trees {
			dx, dz := x-t.X, z-t.Z
			if math.Abs(dx) > 4 || math.Abs(dz) > 4 {
				continue
			}
			if d := math.Hypot(dx, dz); d < 1.7 && d > 0 {
				m.X += dx / d * (1.7 - d)
				m.Z += dz / d * (1.7 - d)
				hit = true
			}
		}
	}
	for _, c := range append(gm.otherCars(), &gm.st.CarData) {
		cp := c.Pose()
		if c == &gm.st.CarData {
			cp = gm.car.Pose()
		}
		for _, cc := range carCircles(m.X, m.Z, m.H) {
			if d := cp.P.Dist2D(V3{cc[0], 0, cc[1]}); d < 2.4 {
				hit = true
			}
		}
	}
	if hit {
		if math.Abs(m.V) > 4 {
			gm.snd.Click(6)
			gm.Warn(fmt.Sprintf("Говновоз во что-то врезался на %d км/ч", int(math.Abs(m.V)*3.6)))
		}
		m.V *= -0.2
	}
	m.X, m.Z = clamp(m.X, -2200, 2200), clamp(m.Z, -2200, 2200)
	if rl.IsKeyPressed(rl.KeyR) {
		gm.trySeptic()
	}
	if rl.IsKeyPressed(rl.KeyF) {
		if math.Abs(m.V) > 1 {
			gm.Warn("Сначала остановись")
		} else {
			p := m.Pose().ToWorld(V3{1.8, 0, 1.6})
			gm.px, gm.pz = p.X, p.Z
			gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
			gm.yaw, gm.pitch = m.H+gm.lookYaw, 0
			gm.onTruck = false
			m.V, m.Throttle = 0, 0
			gm.Msg("Ты вылез из говновоза")
		}
	}
}

func (gm *Game) truckCamera() (V3, V3) {
	m := &gm.truck
	p := m.Pose()
	a := m.H + gm.lookYaw
	if gm.thirdPerson {
		fwd := V3{math.Sin(a), 0, -math.Cos(a)}
		eye := p.P.Add(fwd.Mul(-10)).Add(V3{0, 4, 0})
		return eye, p.P.Add(V3{0, 1.5, 0})
	}
	eye := p.ToWorld(V3{0.5, 2.35, 2.2})
	dir := V3{math.Sin(a) * math.Cos(gm.lookP), math.Sin(gm.lookP), -math.Cos(a) * math.Cos(gm.lookP)}
	return eye, eye.Add(dir)
}

func (gm *Game) drawTruck() {
	m := &gm.truck
	pushPose(m.Pose())
	cab := color.RGBA{220, 120, 30, 255}
	black := color.RGBA{25, 25, 25, 255}
	for _, z := range []float64{2.2, -1.2, -2.4} {
		for _, sx := range []float64{1, -1} {
			drawCyl(V3{sx * 1.0, 0.48, z}, 'x', 0.48, 0.32, black, 16)
			drawCyl(V3{sx * 1.17, 0.48, z}, 'x', 0.22, 0.03, cAlu, 10)
		}
	}
	drawBox(V3{0, 0.9, -0.2}, V3{1.5, 0.25, 6.4}, color.RGBA{40, 40, 44, 255}) // рама
	drawBox(V3{0, 1.75, 2.35}, V3{2.3, 1.6, 1.6}, cab)                         // кабина
	drawBox(V3{0, 2.1, 3.16}, V3{2.0, 0.7, 0.04}, color.RGBA{140, 180, 200, 255})
	drawBox(V3{0, 1.15, 3.2}, V3{2.2, 0.5, 0.1}, color.RGBA{60, 60, 60, 255})
	for _, sx := range []float64{0.8, -0.8} {
		drawCyl(V3{sx, 1.25, 3.25}, 'z', 0.12, 0.04, color.RGBA{240, 235, 200, 255}, 10)
	}
	drawCyl(V3{0, 2.0, -1.0}, 'z', 1.0, 3.8, color.RGBA{190, 190, 180, 255}, 20) // цистерна
	drawCyl(V3{0, 2.0, -2.95}, 'z', 0.3, 0.1, color.RGBA{90, 90, 90, 255}, 12)
	drawCyl(V3{0.9, 1.1, -2.8}, 'z', 0.08, 1.4, black, 8) // шланг
	drawBox(V3{0, 3.05, -1.0}, V3{0.5, 0.15, 0.5}, color.RGBA{90, 90, 90, 255})
	mPop()
}

func (gm *Game) drawTruckHUD() {
	m := &gm.truck
	rect(0, ScreenH-70, ScreenW, 70, color.RGBA{10, 10, 12, 200})
	gauge(70, ScreenH-36, 30, math.Abs(m.V)*3.6, 80, "км/ч", fmt.Sprint(int(math.Abs(m.V)*3.6)), 999)
	txt("Говновоз «Чистый двор»", 130, ScreenH-62, 18, color.RGBA{255, 230, 150, 255})
	txt("W — газ · S — тормоз/назад · A/D — руль · R — откачка у дома · C — камера · F — выйти", 130, ScreenH-36, 16, colInfo)
	gm.drawMinimapAt(m.X, m.Z)
}
