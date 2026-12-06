package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Мелкий транспорт у дома: велосипед, самокат, скейтборд и трицикл (одноколёсного нет).

const (
	BikeBicycle = iota
	BikeScooter
	BikeSkate
	BikeTrike
)

type BikeKind struct {
	Name     string
	Max, Acc float64 // м/с, разгон
	Wheel    float64 // база (для поворота)
	Stand    bool    // едешь стоя
	Eye      float64
}

var bikeKinds = []BikeKind{
	{"Велосипед «Ветерок»", 9.5, 2.4, 1.05, false, 1.75},
	{"Самокат", 6.0, 1.7, 0.75, true, 1.85},
	{"Скейтборд", 7.0, 1.9, 0.55, true, 1.80},
	{"Трицикл", 6.5, 1.8, 1.0, false, 1.55},
}

type Bike struct {
	Kind          int     `json:"kind"`
	X             float64 `json:"x"`
	Z             float64 `json:"z"`
	H             float64 `json:"h"`
	V, Steer, Ped float64 `json:"-"`
}

func (b *Bike) Pose() Pose { return carPose(b.X, b.Z, b.H) }

// initBikes — у дома стоят все виды транспорта.
func (gm *Game) initBikes() {
	s := gm.st
	if len(s.Bikes) == len(bikeKinds) {
		return
	}
	H := gm.world.House
	s.Bikes = nil
	for i := range bikeKinds {
		s.Bikes = append(s.Bikes, &Bike{Kind: i, X: H.X + 6 + float64(i)*1.4, Z: H.Z - 6, H: 0})
	}
}

func (gm *Game) nearBike() int {
	best, bi := 1.5, -1
	for i, b := range gm.st.Bikes {
		if d := math.Hypot(gm.px-b.X, gm.pz-b.Z); d < best {
			best, bi = d, i
		}
	}
	return bi
}

func (gm *Game) updateBike(dt float64) {
	b := gm.bike
	k := bikeKinds[b.Kind]
	mdx, mdy := gm.mouseDelta()
	gm.lookYaw = clamp(gm.lookYaw+mdx*0.0028, -2.0, 2.0)
	gm.lookP = clamp(gm.lookP-mdy*0.0028, -1.0, 0.9)
	if rl.IsKeyPressed(rl.KeyC) {
		gm.thirdPerson = !gm.thirdPerson
	}
	key := func(kk int32) float64 {
		if rl.IsKeyDown(kk) {
			return 1
		}
		return 0
	}
	push := key(rl.KeyW)
	if rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl) || rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt) {
		push *= 1.25 // крутишь педали изо всех сил
	}
	b.Steer = approach(b.Steer, key(rl.KeyD)-key(rl.KeyA), 3*dt)
	if key(rl.KeyS) > 0 && b.V <= 0.3 {
		b.V = approach(b.V, -1.2, 3*dt)
	} else {
		if b.V < 0 {
			b.V = approach(b.V, 0, 5*dt)
		}
		b.V += push * k.Acc * (1 - b.V/(k.Max*math.Max(1, push))) * dt
		drag := 0.25 + 0.015*b.V*b.V
		if !gm.world.onRoad(b.X, b.Z) {
			drag += 0.35 + 0.02*b.V*b.V // песок: тяжелее и ниже максималка
			if b.Kind == BikeSkate || b.Kind == BikeScooter {
				drag += 0.35 // маленькие колёса вязнут сильнее, но ехать можно
			}
		}
		if key(rl.KeyS)+key(rl.KeySpace) > 0 {
			drag += 6
		}
		if b.V > 0 {
			b.V = math.Max(0, b.V-drag*dt)
		}
	}
	b.Ped += b.V * dt * 2.2
	delta := b.Steer * 0.55 / (1 + b.V*b.V/90)
	b.H += b.V * math.Tan(delta) / k.Wheel * dt
	if math.Abs(b.V) < 0.5 {
		b.H += b.Steer * 1.2 * dt
	}
	ox, oz := b.X, b.Z
	b.X += math.Sin(b.H) * b.V * dt
	b.Z += -math.Cos(b.H) * b.V * dt
	gm.stopAtRim(&b.X, &b.Z, ox, oz, &b.V, "Обрыв! Дальше не проехать — в каньон спускаются пешком или на машине")
	hit := gm.world.pushCircle(&b.X, &b.Z, 0.35, 1.5)
	for _, t := range gm.world.Trees {
		dx, dz := b.X-t.X, b.Z-t.Z
		if math.Abs(dx) > 3 || math.Abs(dz) > 3 {
			continue
		}
		if d := math.Hypot(dx, dz); d < 0.7 && d > 0 {
			b.X += dx / d * (0.7 - d)
			b.Z += dz / d * (0.7 - d)
			hit = true
		}
	}
	for _, c := range append(gm.otherCars(), &gm.st.CarData) {
		cp := c.Pose()
		if c == &gm.st.CarData {
			cp = gm.car.Pose()
		}
		if pushOutOfCar(cp, &b.X, &b.Z, 0.35) {
			hit = true
		}
	}
	if hit && b.V > 4 {
		gm.snd.Click(6)
		gm.Warn(fmt.Sprintf("Ай! Врезался на %d км/ч", int(b.V*3.6)))
		b.V *= 0.2
	} else if hit {
		b.V *= 0.5
	}
	b.X, b.Z = clamp(b.X, -2200, 2200), clamp(b.Z, -2200, 2200)
	gm.px, gm.pz = b.X, b.Z
	if rl.IsKeyPressed(rl.KeyF) {
		if b.V > 1.5 {
			gm.Warn("Сначала притормози")
		} else {
			p := b.Pose().ToWorld(V3{0.7, 0, 0})
			gm.px, gm.pz = p.X, p.Z
			gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
			gm.yaw, gm.pitch = b.H+gm.lookYaw, 0
			b.V = 0
			gm.bike = nil
			gm.Msg("Слез")
		}
	}
}

func (gm *Game) bikeCamera() (V3, V3) {
	b := gm.bike
	k := bikeKinds[b.Kind]
	p := b.Pose()
	a := b.H + gm.lookYaw
	if gm.thirdPerson {
		fwd := V3{math.Sin(a), 0, -math.Cos(a)}
		eye := p.P.Add(fwd.Mul(-3.2)).Add(V3{0, 1.9, 0})
		return eye, p.P.Add(V3{0, 1.0, 0})
	}
	eye := p.ToWorld(V3{0, k.Eye, -0.15})
	dir := V3{math.Sin(a) * math.Cos(gm.lookP), math.Sin(gm.lookP), -math.Cos(a) * math.Cos(gm.lookP)}
	return eye, eye.Add(dir)
}

// ---------- отрисовка ----------

func wheelSpokes(c V3, r float64, rot float64, col color.RGBA) {
	drawCyl(c, 'x', r, 0.035, color.RGBA{25, 25, 25, 255}, 18)
	drawCyl(c, 'x', r*0.85, 0.04, col, 18)
	for i := 0; i < 4; i++ {
		a := rot + float64(i)*math.Pi/4
		drawLimb(V3{c.X, c.Y + math.Sin(a)*r*0.8, c.Z + math.Cos(a)*r*0.8}, V3{c.X, c.Y - math.Sin(a)*r*0.8, c.Z - math.Cos(a)*r*0.8}, 0.006, 0.006, cAlu)
	}
	drawCyl(c, 'x', r*0.12, 0.06, cAlu, 8)
}

func drawBikeModel(b *Bike, hl bool) {
	k := 1.0
	if hl {
		k = 1.3
	}
	black := color.RGBA{25, 25, 25, 255}
	pushPose(b.Pose())
	switch b.Kind {
	case BikeBicycle:
		fr := shade(color.RGBA{200, 40, 40, 255}, k)
		wheelSpokes(V3{0, 0.34, 0.52}, 0.34, b.Ped, cAlu)
		wheelSpokes(V3{0, 0.34, -0.52}, 0.34, b.Ped, cAlu)
		drawLimb(V3{0, 0.34, -0.52}, V3{0, 0.45, -0.02}, 0.02, 0.02, fr)   // нижнее перо
		drawLimb(V3{0, 0.45, -0.02}, V3{0, 0.85, -0.18}, 0.022, 0.022, fr) // подседельная
		drawLimb(V3{0, 0.85, -0.18}, V3{0, 0.82, 0.38}, 0.022, 0.022, fr)  // верхняя
		drawLimb(V3{0, 0.45, -0.02}, V3{0, 0.82, 0.38}, 0.025, 0.025, fr)  // нижняя
		drawLimb(V3{0, 0.34, -0.52}, V3{0, 0.85, -0.18}, 0.015, 0.015, fr)
		drawLimb(V3{0, 0.34, 0.52}, V3{0, 0.95, 0.40}, 0.02, 0.02, cAlu) // вилка
		drawLimb(V3{-0.28, 1.0, 0.36}, V3{0.28, 1.0, 0.36}, 0.015, 0.015, black)
		drawBox(V3{0, 0.92, -0.2}, V3{0.12, 0.04, 0.24}, black) // седло
		for _, s := range []float64{1, -1} {                    // педали
			p := V3{s * 0.1, 0.45 + math.Sin(b.Ped)*0.12*s, -0.02 + math.Cos(b.Ped)*0.12*s}
			drawBox(p, V3{0.08, 0.02, 0.05}, black)
		}
	case BikeScooter:
		dk := shade(color.RGBA{40, 160, 200, 255}, k)
		drawCyl(V3{0, 0.08, 0.36}, 'x', 0.08, 0.04, black, 14)
		drawCyl(V3{0, 0.08, -0.36}, 'x', 0.08, 0.04, black, 14)
		drawBox(V3{0, 0.12, -0.02}, V3{0.14, 0.03, 0.62}, dk) // дека
		drawLimb(V3{0, 0.1, 0.36}, V3{0, 1.0, 0.30}, 0.02, 0.02, cAlu)
		drawLimb(V3{-0.22, 1.0, 0.30}, V3{0.22, 1.0, 0.30}, 0.016, 0.016, black)
	case BikeSkate:
		dk := shade(color.RGBA{230, 150, 40, 255}, k)
		drawBox(V3{0, 0.1, 0}, V3{0.22, 0.02, 0.8}, dk)
		drawBox(V3{0, 0.115, 0}, V3{0.2, 0.005, 0.7}, color.RGBA{40, 40, 40, 255})
		for _, z := range []float64{0.27, -0.27} {
			drawBox(V3{0, 0.07, z}, V3{0.16, 0.03, 0.04}, cAlu)
			for _, x := range []float64{0.09, -0.09} {
				drawCyl(V3{x, 0.035, z}, 'x', 0.035, 0.035, color.RGBA{240, 230, 200, 255}, 10)
			}
		}
	case BikeTrike:
		fr := shade(color.RGBA{60, 120, 220, 255}, k)
		wheelSpokes(V3{0, 0.3, 0.45}, 0.30, b.Ped, cAlu)
		for _, x := range []float64{0.38, -0.38} {
			wheelSpokes(V3{x, 0.24, -0.45}, 0.24, b.Ped, cAlu)
		}
		drawLimb(V3{-0.38, 0.24, -0.45}, V3{0.38, 0.24, -0.45}, 0.02, 0.02, fr) // задняя ось
		drawLimb(V3{0, 0.24, -0.45}, V3{0, 0.55, 0.3}, 0.03, 0.03, fr)
		drawLimb(V3{0, 0.3, 0.45}, V3{0, 0.9, 0.36}, 0.022, 0.022, cAlu)
		drawLimb(V3{-0.26, 0.92, 0.34}, V3{0.26, 0.92, 0.34}, 0.016, 0.016, black)
		drawBox(V3{0, 0.62, -0.18}, V3{0.3, 0.05, 0.28}, black)          // сиденье
		drawBox(V3{0, 0.82, -0.32}, V3{0.3, 0.35, 0.04}, black)          // спинка
		drawBox(V3{0, 0.42, -0.62}, V3{0.6, 0.18, 0.28}, shade(fr, 0.8)) // корзина
	}
	mPop()
}

func (gm *Game) drawBikes(camP V3) {
	if len(gm.st.Bikes) != len(bikeKinds) {
		gm.initBikes()
	}
	for i, b := range gm.st.Bikes {
		if b.Pose().P.Dist2D(camP) > 200 {
			continue
		}
		hl := gm.bike == nil && gm.nearBike() == i
		drawBikeModel(b, hl)
		if gm.bike == b && gm.thirdPerson {
			k := bikeKinds[b.Kind]
			lk := lookPlayer
			if k.Stand {
				drawPerson(b.Pose().Then(Pose{P: V3{0, 0.13, 0}}), &lk, 0, poseWalk)
			} else {
				lk.SitThigh, lk.SitKnee = 60, 70
				y := 0.92
				if b.Kind == BikeTrike {
					y = 0.66
				}
				drawPerson(b.Pose().Then(Pose{P: V3{0, y - 0.1, -0.22}}), &lk, 0, poseSit)
			}
		}
	}
}

func (gm *Game) drawBikeHUD() {
	b := gm.bike
	k := bikeKinds[b.Kind]
	rect(0, ScreenH-70, ScreenW, 70, color.RGBA{10, 10, 12, 200})
	gauge(70, ScreenH-36, 30, b.V*3.6, 40, "км/ч", fmt.Sprint(int(b.V*3.6)), 999)
	txt(k.Name, 130, ScreenH-62, 18, color.RGBA{255, 230, 150, 255})
	txt("W — ехать (Ctrl — сильнее) · S — тормоз · A/D — руль · C — камера · F — слезть", 130, ScreenH-36, 16, colInfo)
	gm.drawMinimapAt(b.X, b.Z)
}
