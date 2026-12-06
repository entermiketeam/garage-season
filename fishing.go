package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Удочка (из багажника затонувшего «Пайнвуда») и караси.
//   - С удочкой в руках: ЛКМ — забросить в реку или море (с берега или стоя в воде),
//     поплавок дёрнулся — ЛКМ, подсечь. Не успел — карась объел наживку. ЛКМ без поклёвки — смотать.
//   - У затонувших машин клюёт быстрее: там живут караси.
//   - Пойманный карась ложится у ног. Его можно съесть (R) — сырой, но голод отступает.
//   - С удочкой и карасём в руках можно плавать (они лёгкие).

const rodID = "rod"

var (
	rodSize  = V3{1.3, 0.06, 0.08}
	carpSize = V3{0.13, 0.07, 0.26} // карась лежит на боку
	carpGold = color.RGBA{178, 142, 62, 255}
)

func isRod(id string) bool  { return id == rodID }
func isCarp(id string) bool { return strings.HasPrefix(id, "carp_") }

type fishState struct {
	On     bool    // поплавок в воде
	Bob    V3      // где поплавок
	T      float64 // сколько ждём
	Bite   float64 // когда клюнет
	Biting float64 // сколько ещё дёргается поплавок (окно подсечки)
}

// rodClick — ЛКМ с удочкой: забросить, подсечь или смотать.
func (gm *Game) rodClick() {
	f := &gm.fish
	if f.On {
		if f.Biting > 0 {
			gm.hookCarp()
			return
		}
		*f = fishState{}
		gm.snd.Click(1)
		gm.Msg("Смотал леску")
		return
	}
	gm.castRod()
}

// castTarget — куда упадёт поплавок: туда, куда смотришь, на 4–14 м.
func (gm *Game) castTarget() V3 {
	o, d := gm.camRay()
	wy := waterY()
	fwd := nrm(V3{d.X, 0, d.Z})
	dist := 10.0
	if d.Y < -0.02 {
		if t := (wy - o.Y) / d.Y; t > 0 {
			dist = clamp(math.Hypot(d.X*t, d.Z*t), 4, 14)
		}
	}
	return V3{o.X + fwd.X*dist, wy, o.Z + fwd.Z*dist}
}

// castRod — забросить.
func (gm *Game) castRod() bool {
	switch {
	case gm.eyeY() < waterSurface:
		gm.Warn("Под водой не порыбачишь — всплыви")
		return false
	case gm.swim.On:
		gm.Warn("Вплавь с удочкой не порыбачишь — встань на берегу или в воде по пояс")
		return false
	}
	p := gm.castTarget()
	if gm.world.waterBedAt(p.X, p.Z) < 0.5 {
		gm.Warn("Забрасывать надо в воду: подойди к реке или морю и посмотри на воду")
		return false
	}
	bite := 6 + rand.Float64()*12
	if gm.nearWreck(p, 30) {
		bite = 2.5 + rand.Float64()*5 // у затонувших машин живут караси
	}
	gm.fish = fishState{On: true, Bob: p, Bite: bite}
	gm.snd.Click(8)
	gm.Msg("Заброшено! Жди поклёвки — поплавок дёрнется, тогда ЛКМ")
	return true
}

// nearWreck — точка рядом с затонувшими машинами.
func (gm *Game) nearWreck(p V3, r float64) bool {
	wr := gm.st.Wreck
	if wr == nil {
		return false
	}
	for _, c := range []*CarData{wr.Woody, wr.Cop} {
		if c != nil && math.Hypot(c.CarX-p.X, c.CarZ-p.Z) < r {
			return true
		}
	}
	return false
}

// fishTick — поплавок ждёт, клюёт, срывается.
func (gm *Game) fishTick(dt float64) {
	f := &gm.fish
	if !f.On {
		return
	}
	if !isRod(gm.held) || gm.inCar || math.Hypot(gm.px-f.Bob.X, gm.pz-f.Bob.Z) > 20 {
		*f = fishState{} // удочку убрал или ушёл далеко — леска смотана
		return
	}
	f.T += dt
	if f.Biting > 0 {
		f.Biting -= dt
		if f.Biting <= 0 {
			*f = fishState{}
			gm.Warn("Сорвалось — карась объел наживку. Забрось ещё раз (ЛКМ)")
		}
		return
	}
	if f.T >= f.Bite {
		f.Biting = 1.5
		gm.snd.Click(9)
		gm.Good("Клюёт! ЛКМ — подсекай!")
	}
}

// hookCarp — подсечь: карась (почти всегда) на берегу у ног.
func (gm *Game) hookCarp() {
	s := gm.st
	gm.fish = fishState{}
	if rand.Float64() < 0.15 {
		gm.Warn("Сошёл с крючка у самого берега! Забрось ещё раз")
		return
	}
	id := fmt.Sprintf("carp_%d", s.CarpN)
	s.CarpN++
	x, z := gm.px+math.Cos(gm.yaw)*0.6, gm.pz+math.Sin(gm.yaw)*0.6
	if gm.world.waterBedAt(x, z) > 0 {
		x, z = gm.world.nearestDry(gm.px, gm.pz)
	}
	s.Items[id] = &Item{P: V3{x, carpSize.Y / 2, z}, Yaw: rand.Float64() * 6}
	gm.snd.Click(4)
	gm.achieve("fisher")
	gm.Good(fmt.Sprintf("Карась! Граммов %d. Лежит у ног на берегу — положи удочку (ПКМ) и подбери", 150+rand.Intn(30)*10))
}

// eatCarp — R с карасём в руках.
func (gm *Game) eatCarp() {
	s := gm.st
	delete(s.Items, gm.held)
	gm.held = ""
	s.Hunger = math.Max(0, s.Hunger-20)
	gm.snd.Click(5)
	gm.Good("Съел карася прямо сырым... Голод отступил, но лучше бы его пожарить")
}

// ---------- отрисовка ----------

type rodKey struct{}

// drawRodModel — удочка вдоль +z от торца рукоятки: пробка, катушка, бланк с кольцами.
func drawRodModel() {
	drawMesh(rodKey{}, func() {
		withMat(matRubber, 0.3, func() {
			lathe(V3{}, 'z', [][2]float64{{0, 0}, {0.015, 0.002}, {0.017, 0.02}}, 16, color.RGBA{30, 30, 30, 255})
		})
		withMat(matCast, 0.2, func() { // пробковая рукоятка
			lathe(V3{}, 'z', [][2]float64{{0.017, 0.02}, {0.018, 0.12}, {0.016, 0.24}, {0.014, 0.3}}, 16, color.RGBA{178, 140, 98, 255})
		})
		withMat(matChrome, 0.4, func() { // держатель катушки
			lathe(V3{}, 'z', [][2]float64{{0.013, 0.3}, {0.013, 0.39}, {0.01, 0.4}}, 14, color.RGBA{190, 192, 198, 255})
		})
		withMat(matPaint, 0.3, func() { // старый стеклопластик, тёмно-зелёный
			lathe(V3{}, 'z', [][2]float64{{0.01, 0.4}, {0.007, 0.8}, {0.0045, 1.1}, {0.0028, 1.3}}, 10, color.RGBA{50, 66, 40, 255})
		})
		withMat(matChrome, 0.3, func() { // кольца снизу бланка
			for i, z := range []float64{0.55, 0.78, 0.98, 1.15, 1.28} {
				r := 0.016 - float64(i)*0.0022
				torus(V3{0, -0.018 - r, z}, 'z', r, 0.0016, 12, 5, color.RGBA{200, 202, 208, 255})
				drawLimb(V3{0, -0.004, z}, V3{0, -0.018, z}, 0.0018, 0.0015, color.RGBA{60, 60, 64, 255})
			}
		})
		// катушка под рукояткой
		withMat(matSteel, 0.35, func() {
			drawLimb(V3{0, -0.012, 0.35}, V3{0, -0.05, 0.35}, 0.005, 0.005, color.RGBA{70, 70, 74, 255})
			scyl(V3{0, -0.075, 0.34}, 'z', 0.03, 0.045, 0.006, color.RGBA{60, 62, 66, 255}, 18)
			scyl(V3{0, -0.075, 0.375}, 'z', 0.026, 0.03, 0.004, color.RGBA{180, 182, 188, 255}, 18)
			drawLimb(V3{0.03, -0.075, 0.34}, V3{0.05, -0.1, 0.33}, 0.003, 0.003, color.RGBA{60, 62, 66, 255})
		})
		withMat(matPlastic, 0.3, func() {
			ellipsoid(V3{0.055, -0.105, 0.33}, 0.008, 0.012, 0.008, color.RGBA{30, 30, 32, 255})
		})
		withMat(matPlastic, 0.2, func() { // леска на шпуле
			scyl(V3{0, -0.075, 0.38}, 'z', 0.021, 0.02, 0.003, color.RGBA{200, 210, 190, 255}, 18)
		})
	})
}

// drawRodItem — удочка лежит (вдоль x, по центру) на боку: на катушке и рукоятке
// (катушка висит под бланком — положи удочку «прямо», и она уйдёт под землю).
func drawRodItem(hl bool) {
	mPush()
	mTranslate(-0.65, 0, 0)
	mRotate(90, 0, 1, 0)
	mRotate(90, 0, 0, 1) // катушкой вбок
	drawRodModel()
	mPop()
	if hl {
		withMat(matPlastic, 0, func() {
			torus(V3{0.65, 0, 0}, 'x', 0.03, 0.004, 14, 4, color.RGBA{255, 220, 120, 255})
		})
	}
}

// rodFrame — как удочка лежит в руке: точка хвата и оси (вдоль удочки — z).
func (gm *Game) rodFrame() (V3, V3, V3, V3) {
	o, f, r, u := gm.camBasis()
	bob := 0.0
	if rl.IsWindowReady() && (rl.IsKeyDown(rl.KeyW) || rl.IsKeyDown(rl.KeyS) || rl.IsKeyDown(rl.KeyA) || rl.IsKeyDown(rl.KeyD)) {
		bob = math.Sin(gm.stepT/0.75*2*math.Pi) * 0.008
	}
	grip := o.Add(r.Mul(0.17)).Add(u.Mul(-0.22 - bob)).Add(f.Mul(0.34))
	lift := 0.55
	if gm.fish.On {
		lift = 0.3 // заброшено — удочка ниже, к воде
		if gm.fish.Biting > 0 {
			lift = 0.3 + 0.1*math.Sin(flagTime*30) // дёргается
		}
	}
	z := nrm(f.Mul(0.8).Add(u.Mul(lift)).Add(r.Mul(-0.08)))
	x := nrm(cross3(u, z))
	y := cross3(z, x)
	return grip, x, y, z
}

// rodTip — кончик удочки (там начинается леска).
func (gm *Game) rodTip() V3 {
	g, _, _, z := gm.rodFrame()
	return g.Add(z.Mul(1.3 - 0.14))
}

// drawRodHands — удочка в правой руке, левая у катушки.
func (gm *Game) drawRodHands(shR, shL V3) {
	g, x, y, z := gm.rodFrame()
	toolFrame(g.Sub(z.Mul(0.14)), x, y, z, drawRodModel)
	_, _, r, _ := gm.camBasis()
	drawArm(shR, g, z, r, 1, 0.85, 1.3)
	reel := g.Add(z.Mul(0.2)).Add(y.Mul(-0.09)).Add(x.Mul(-0.05))
	drawArm(shL, reel, z.Mul(0.5).Add(x).Norm(), r, -1, 0.6, 1.2)
}

// drawFishing — леска и поплавок (в мире).
func (gm *Game) drawFishing() {
	f := &gm.fish
	if !f.On || !isRod(gm.held) {
		return
	}
	b := f.Bob
	b.Y = waterY() + 0.01 + 0.008*math.Sin(flagTime*2.4)
	if f.Biting > 0 {
		b.Y -= 0.04 + 0.03*math.Abs(math.Sin(flagTime*18)) // тонет и дёргается
		drawSwimRingAt(b.X, b.Z, math.Mod(flagTime*1.5, 1), 1)
	}
	// поплавок крупнее настоящего — чтобы с 5–14 м было видно, как он дёргается
	withMat(matPlastic, 0, func() {
		ellipsoid(b.Add(V3{0, 0.04, 0}), 0.036, 0.044, 0.036, color.RGBA{220, 40, 30, 255})
		ellipsoid(b.Add(V3{0, -0.01, 0}), 0.034, 0.04, 0.034, color.RGBA{236, 236, 230, 255})
		drawLimb(b.Add(V3{0, 0.07, 0}), b.Add(V3{0, 0.16, 0}), 0.006, 0.004, color.RGBA{220, 40, 30, 255})
	})
	tip := gm.rodTip()
	glDraw(func() { rl.DrawLine3D(rv(tip), rv(b.Add(V3{0, 0.16, 0})), color.RGBA{225, 228, 220, 200}) })
}

type carpKey struct{}
type carpTailKey struct{}

// buildCarp — карась: высокое золотистое тело, тёмная спина, светлое брюхо, плавники, глаза.
// Длина ~25 см вдоль z (голова к +z), высота вдоль y, толщина вдоль x.
func buildCarp() {
	withMat(matMetallic, 0, func() { // чешуя поблёскивает
		ellipsoid(V3{0, 0, 0}, 0.03, 0.062, 0.115, carpGold)
		ellipsoid(V3{0, 0.02, -0.005}, 0.024, 0.044, 0.1, shade(carpGold, 0.62))
		ellipsoid(V3{0, -0.022, 0.012}, 0.026, 0.034, 0.08, mixCol(carpGold, color.RGBA{236, 222, 180, 255}, 0.6))
	})
	withMat(matPaint, 0, func() {
		ellipsoid(V3{0, 0.003, 0.088}, 0.026, 0.044, 0.046, shade(carpGold, 0.9)) // голова
		for _, sx := range []float64{1, -1} {
			ellipsoid(V3{sx * 0.021, 0.014, 0.108}, 0.006, 0.009, 0.009, color.RGBA{230, 210, 150, 255})
			ellipsoid(V3{sx * 0.025, 0.014, 0.11}, 0.004, 0.006, 0.006, color.RGBA{14, 14, 14, 255}) // глаза
		}
	})
	fin := mixCol(carpGold, color.RGBA{150, 70, 40, 255}, 0.45)
	withMat(matPlastic, 0, func() {
		// спинной плавник
		prism(V3{0, 0, 0}, 'x', [][2]float64{{0.05, -0.06}, {0.052, 0.045}, {0.088, 0.02}, {0.084, -0.045}}, 0.004, fin)
		// брюшные и анальный
		prism(V3{0, 0, 0}, 'x', [][2]float64{{-0.05, 0.02}, {-0.05, -0.02}, {-0.074, -0.01}, {-0.07, 0.025}}, 0.004, fin)
		prism(V3{0, 0, 0}, 'x', [][2]float64{{-0.045, -0.06}, {-0.048, -0.035}, {-0.068, -0.055}}, 0.004, fin)
		for _, sx := range []float64{1, -1} { // грудные
			prism(V3{sx * 0.028, -0.02, 0.055}, 'y', [][2]float64{{0, 0}, {sx * 0.018, -0.03}, {sx * 0.008, -0.04}}, 0.003, fin)
		}
	})
}

func buildCarpTail() {
	fin := mixCol(carpGold, color.RGBA{150, 70, 40, 255}, 0.45)
	withMat(matPlastic, 0, func() {
		// раздвоенный хвост: две лопасти
		prism(V3{}, 'x', [][2]float64{{0.012, 0}, {0.058, -0.06}, {0.03, -0.075}, {0, -0.02}}, 0.004, fin)
		prism(V3{}, 'x', [][2]float64{{-0.012, 0}, {0, -0.02}, {-0.03, -0.075}, {-0.058, -0.06}}, 0.004, fin)
		ellipsoid(V3{0, 0, -0.008}, 0.012, 0.022, 0.02, shade(carpGold, 0.8))
	})
}

// drawCarpModel — карась в своих координатах; wag — фаза взмахов хвоста.
func drawCarpModel(wag float64) {
	drawMesh(carpKey{}, buildCarp)
	mPush()
	mTranslate(0, 0, -0.105)
	mRotate(float32(18*math.Sin(wag)), 0, 1, 0)
	drawMesh(carpTailKey{}, buildCarpTail)
	mPop()
}

// drawCarpAt — плывущий карась: p — где, dir — куда, sz — размер.
func drawCarpAt(p, dir V3, sz, wag float64) {
	z := nrm(dir)
	x := nrm(cross3(V3{0, 1, 0}, z))
	if x.Len() < 0.5 {
		x = V3{1, 0, 0}
	}
	y := cross3(z, x)
	toolFrame(p, x.Mul(sz), y.Mul(sz), z.Mul(sz), func() { drawCarpModel(wag) })
}

// drawCarpItem — пойманный карась лежит на боку.
func drawCarpItem(hl bool) {
	mPush()
	mTranslate(0, 0.012, 0) // брюшные плавники не в землю
	mRotate(90, 0, 0, 1)
	drawCarpModel(0.6)
	mPop()
	if hl {
		withMat(matPlastic, 0, func() {
			torus(V3{0, 0.045, 0}, 'y', 0.09, 0.004, 18, 4, color.RGBA{255, 220, 120, 255})
		})
	}
}

// rodHint — подсказка внизу экрана с удочкой в руках.
func (gm *Game) rodHint() string {
	f := &gm.fish
	switch {
	case f.On && f.Biting > 0:
		return "КЛЮЁТ! ЛКМ — подсекай!"
	case f.On:
		return "Ждёшь поклёвки… · ЛКМ — смотать леску · ПКМ — положить удочку"
	}
	return "ЛКМ — забросить удочку в воду · ПКМ — положить"
}
