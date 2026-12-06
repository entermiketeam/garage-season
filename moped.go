package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Moped — мопед главного героя: садишься и едешь, собирать ничего не надо.
type Moped struct {
	X, Z, H, V float64
	Steer      float64
	Throttle   float64
}

const mopedMax = 12.5 // 45 км/ч

func (m *Moped) Pose() Pose { return carPose(m.X, m.Z, m.H) }

func (gm *Game) nearMoped() bool {
	return math.Hypot(gm.px-gm.moped.X, gm.pz-gm.moped.Z) < 1.8
}

func (gm *Game) updateMoped(dt float64) {
	m := &gm.moped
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
	m.Throttle = approach(m.Throttle, key(rl.KeyW), 3*dt)
	brake := key(rl.KeyS) + key(rl.KeySpace)
	m.Steer = approach(m.Steer, key(rl.KeyD)-key(rl.KeyA), 3*dt)
	if key(rl.KeyS) > 0 && m.V <= 0.3 && m.Throttle < 0.1 {
		// стоим и держим S — откатываемся назад, отталкиваясь ногами
		m.V = approach(m.V, -1.5, 3*dt)
	} else {
		if m.V < 0 {
			m.V = approach(m.V, 0, 6*dt)
		}
		m.V += m.Throttle * 2.6 * (1 - m.V/mopedMax) * dt
		drag := 0.4 + 0.02*m.V*m.V
		if !gm.world.onRoad(m.X, m.Z) {
			drag += 1.2
		}
		if brake > 0 {
			drag += 7
		}
		if m.V > 0 {
			m.V = math.Max(0, m.V-drag*dt)
		}
	}
	delta := m.Steer * 0.5 / (1 + m.V*m.V/120)
	m.H += m.V * math.Tan(delta) / 1.25 * dt
	if math.Abs(m.V) < 0.6 {
		// на месте можно развернуть мопед ногами
		m.H += m.Steer * 0.9 * dt
	}
	ox, oz := m.X, m.Z
	m.X += math.Sin(m.H) * m.V * dt
	m.Z += -math.Cos(m.H) * m.V * dt
	gm.stopAtRim(&m.X, &m.Z, ox, oz, &m.V, "Обрыв! На мопеде в каньон не спуститься")
	// столкновения
	hit := gm.world.pushCircle(&m.X, &m.Z, 0.5, 1.5)
	for _, t := range gm.world.Trees {
		dx, dz := m.X-t.X, m.Z-t.Z
		if math.Abs(dx) > 3 || math.Abs(dz) > 3 {
			continue
		}
		if d := math.Hypot(dx, dz); d < 0.85 && d > 0 {
			m.X += dx / d * (0.85 - d)
			m.Z += dz / d * (0.85 - d)
			hit = true
		}
	}
	for _, c := range append(gm.otherCars(), &gm.st.CarData) {
		cp := c.Pose()
		if c == &gm.st.CarData {
			cp = gm.car.Pose()
		}
		if pushOutOfCar(cp, &m.X, &m.Z, 0.5) {
			hit = true
		}
	}
	if hit && m.V > 3 {
		gm.snd.Click(6)
		gm.Warn(fmt.Sprintf("Бум! Врезался на %d км/ч", int(m.V*3.6)))
		m.V *= 0.2
	} else if hit {
		m.V *= 0.5
	}
	m.X = clamp(m.X, -2200, 2200)
	m.Z = clamp(m.Z, -2200, 2200)
	gm.st.MopedX, gm.st.MopedZ, gm.st.MopedH = m.X, m.Z, m.H

	if rl.IsKeyPressed(rl.KeyF) {
		if m.V > 1 {
			gm.Warn("Сначала остановись")
		} else {
			p := m.Pose().ToWorld(V3{0.9, 0, 0})
			gm.px, gm.pz = p.X, p.Z
			gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
			gm.yaw, gm.pitch = m.H+gm.lookYaw, 0
			gm.onMoped = false
			m.V, m.Throttle = 0, 0
			gm.Msg("Ты слез с мопеда")
		}
	}
}

func (gm *Game) mopedCamera() (V3, V3) {
	m := &gm.moped
	p := m.Pose()
	a := m.H + gm.lookYaw
	if gm.thirdPerson {
		fwd := V3{math.Sin(a), 0, -math.Cos(a)}
		eye := p.P.Add(fwd.Mul(-3.5)).Add(V3{0, 1.8, 0})
		return eye, p.P.Add(V3{0, 0.9, 0})
	}
	eye := p.ToWorld(V3{0, 1.55, -0.2})
	dir := V3{math.Sin(a) * math.Cos(gm.lookP), math.Sin(gm.lookP), -math.Cos(a) * math.Cos(gm.lookP)}
	return eye, eye.Add(dir)
}

func (gm *Game) drawMoped() {
	m := &gm.moped
	pushPose(m.Pose())
	frame := color.RGBA{40, 110, 160, 255}
	black := color.RGBA{25, 25, 25, 255}
	for _, z := range []float64{0.58, -0.55} {
		drawCyl(V3{0, 0.25, z}, 'x', 0.25, 0.07, black, 16)
		drawCyl(V3{0, 0.25, z}, 'x', 0.1, 0.08, cAlu, 10)
	}
	drawBox(V3{0, 0.42, 0}, V3{0.12, 0.08, 1.0}, frame)                        // рама
	drawBox(V3{0, 0.55, -0.05}, V3{0.28, 0.22, 0.45}, frame)                   // кожух двигателя
	drawBox(V3{0, 0.72, -0.25}, V3{0.24, 0.08, 0.55}, black)                   // седло
	drawBox(V3{0, 0.62, 0.22}, V3{0.2, 0.16, 0.22}, frame)                     // бак
	drawBox(V3{0, 0.5, -0.62}, V3{0.22, 0.04, 0.32}, black)                    // багажник
	cylEx(rv(V3{0, 0.25, 0.58}), rv(V3{0, 0.95, 0.42}), 0.025, 0.025, 6, cAlu) // вилка
	cylEx(rv(V3{-0.3, 0.98, 0.42}), rv(V3{0.3, 0.98, 0.42}), 0.018, 0.018, 6, black)
	drawCyl(V3{0, 0.88, 0.5}, 'z', 0.06, 0.05, color.RGBA{240, 235, 200, 255}, 10) // фара
	drawCyl(V3{0.12, 0.3, -0.35}, 'z', 0.03, 0.4, cRust, 8)                        // глушитель
	mPop()
	if gm.onMoped && gm.thirdPerson {
		drawRider(m.Pose())
	}
}

func (gm *Game) drawMopedHUD() {
	m := &gm.moped
	rect(0, ScreenH-70, ScreenW, 70, color.RGBA{10, 10, 12, 200})
	gauge(70, ScreenH-36, 30, m.V*3.6, 60, "км/ч", fmt.Sprint(int(m.V*3.6)), 999)
	txt("Мопед «Пчёлка»", 130, ScreenH-62, 18, color.RGBA{255, 230, 150, 255})
	txt("W — газ · S — тормоз, на месте — назад · A/D — руль (на месте — разворот) · C — камера · F — слезть", 130, ScreenH-36, 16, colInfo)
	gm.drawMinimapAt(gm.moped.X, gm.moped.Z)
}
