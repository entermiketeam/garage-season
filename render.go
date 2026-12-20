package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func rv(v V3) rl.Vector3 { return rl.NewVector3(float32(v.X), float32(v.Y), float32(v.Z)) }

func shade(c color.RGBA, k float64) color.RGBA {
	f := func(v uint8) uint8 { return uint8(clamp(float64(v)*k, 0, 255)) }
	return color.RGBA{f(c.R), f(c.G), f(c.B), c.A}
}

func withA(c color.RGBA, a uint8) color.RGBA { c.A = a; return c }

func pushPose(p Pose) {
	mPush()
	mTranslate(float32(p.P.X), float32(p.P.Y), float32(p.P.Z))
	mRotate(float32(p.A*180/math.Pi), 0, 1, 0)
	if p.R != 0 {
		mRotate(float32(p.R*180/math.Pi), 0, 0, 1)
	}
	if p.Pt != 0 {
		mRotate(float32(p.Pt*180/math.Pi), 1, 0, 0)
	}
}

func quad(a, b, c, d V3, col color.RGBA) {
	tri(a, b, c, col)
	tri(a, c, d, col)
}

// drawBox — коробка с простым затенением граней (в текущей матрице).
func drawBox(c, s V3, col color.RGBA) {
	h := s.Half()
	x0, x1 := c.X-h.X, c.X+h.X
	y0, y1 := c.Y-h.Y, c.Y+h.Y
	z0, z1 := c.Z-h.Z, c.Z+h.Z
	quad(v3(x0, y1, z0), v3(x0, y1, z1), v3(x1, y1, z1), v3(x1, y1, z0), shade(col, 1.0))
	quad(v3(x0, y0, z0), v3(x1, y0, z0), v3(x1, y0, z1), v3(x0, y0, z1), shade(col, 0.45))
	quad(v3(x0, y0, z1), v3(x1, y0, z1), v3(x1, y1, z1), v3(x0, y1, z1), shade(col, 0.85))
	quad(v3(x0, y0, z0), v3(x0, y1, z0), v3(x1, y1, z0), v3(x1, y0, z0), shade(col, 0.72))
	quad(v3(x1, y0, z0), v3(x1, y1, z0), v3(x1, y1, z1), v3(x1, y0, z1), shade(col, 0.78))
	quad(v3(x0, y0, z0), v3(x0, y0, z1), v3(x0, y1, z1), v3(x0, y1, z0), shade(col, 0.65))
}

func drawBoxMM(min, max V3, col color.RGBA) {
	drawBox(min.Add(max).Mul(0.5), max.Sub(min), col)
}

var lightDir = V3{0.35, 0.85, 0.4}.Norm()

// drawCyl — цилиндр вдоль оси ('x','y','z').
func drawCyl(c V3, axis byte, r, length float64, col color.RGBA, sides int) {
	h := length / 2
	mk := func(a, u, v float64) V3 {
		switch axis {
		case 'x':
			return V3{c.X + a, c.Y + u, c.Z + v}
		case 'y':
			return V3{c.X + u, c.Y + a, c.Z + v}
		}
		return V3{c.X + u, c.Y + v, c.Z + a}
	}
	nrm := func(u, v float64) V3 { return mk(0, u, v).Sub(c) }
	capN := mk(1, 0, 0).Sub(c)
	capK := 0.55 + 0.45*math.Abs(capN.Norm().Dot(lightDir))
	if lodFar && sides > 10 {
		sides = 10
	}
	cs := circle(sides)
	for i := 0; i < sides; i++ {
		u0, v0 := cs[2*i]*r, cs[2*i+1]*r
		u1, v1 := cs[2*i+2]*r, cs[2*i+3]*r
		n := nrm((u0+u1)/2, (v0+v1)/2).Norm()
		k := 0.5 + 0.5*math.Max(0, n.Dot(lightDir))
		quad(mk(-h, u0, v0), mk(h, u0, v0), mk(h, u1, v1), mk(-h, u1, v1), shade(col, k))
		tri(mk(h, 0, 0), mk(h, u0, v0), mk(h, u1, v1), shade(col, capK))
		tri(mk(-h, 0, 0), mk(-h, u1, v1), mk(-h, u0, v0), shade(col, capK*0.8))
	}
}

// drawPartShape — рисует деталь с центром c (локальные координаты).
func drawPartShape(d *PartDef, c V3, col color.RGBA) {
	if drawPartHi(d, c, col) {
		return
	}
	s := d.S
	switch d.Shape {
	case "cylX":
		drawCyl(c, 'x', math.Min(s.Y, s.Z)/2, s.X, col, 14)
	case "cylY":
		drawCyl(c, 'y', math.Min(s.X, s.Z)/2, s.Y, col, 14)
	case "cylZ":
		drawCyl(c, 'z', math.Min(s.X, s.Y)/2, s.Z, col, 14)
	case "pulley":
		drawCyl(c, 'z', s.X/2, s.Z, col, 16)
		for i := 0; i < 4; i++ {
			a := float64(i) * math.Pi / 2
			drawBox(V3{c.X + math.Cos(a)*0.09, c.Y + math.Sin(a)*0.09, c.Z + 0.03}, V3{0.06, 0.06, 0.005}, cDark)
		}
	case "wheel":
		drawTyreWheel(c, s, true)
	case "plug":
		drawCyl(V3{c.X - s.X*0.15, c.Y, c.Z}, 'x', s.Y/2, s.X*0.7, col, 10)
		drawCyl(V3{c.X + s.X*0.35, c.Y, c.Z}, 'x', s.Y*0.35, s.X*0.3, cMetal, 8)
	case "belt":
		t := 0.015
		h := s.Half()
		drawBox(V3{c.X, c.Y + h.Y, c.Z}, V3{s.X, t, s.Z}, col)
		drawBox(V3{c.X, c.Y - h.Y, c.Z}, V3{s.X, t, s.Z}, col)
		drawBox(V3{c.X + h.X, c.Y, c.Z}, V3{t, s.Y, s.Z}, col)
		drawBox(V3{c.X - h.X, c.Y, c.Z}, V3{t, s.Y, s.Z}, col)
	case "ring":
		drawSteeringWheel(c, s.X/2-0.02, col)
	case "nitro":
		// синий баллон с вентилем и шлангом
		r := s.Y / 2
		drawCyl(c, 'x', r, s.X*0.9, col, 16)
		drawCyl(V3{c.X + s.X*0.45, c.Y, c.Z}, 'x', r*0.95, 0.04, shade(col, 1.2), 16)
		drawCyl(V3{c.X - s.X*0.47, c.Y, c.Z}, 'x', r*0.35, 0.06, cAlu, 10)
		drawCyl(V3{c.X - s.X*0.5, c.Y + 0.05, c.Z}, 'y', 0.02, 0.08, color.RGBA{200, 40, 40, 255}, 8)
		drawBox(V3{c.X, c.Y + r + 0.002, c.Z}, V3{s.X * 0.5, 0.004, r * 0.8}, color.RGBA{240, 240, 245, 255})
	case "wbar":
		// две балки назад от моста и поперечина с кронштейнами колёсиков
		h := s.Half()
		for _, sx := range []float64{0.38, -0.38} {
			cylEx(rv(V3{sx * 0.6, c.Y + 0.06, c.Z + h.Z}), rv(V3{sx, c.Y - 0.05, c.Z - h.Z + 0.06}), 0.025, 0.025, 8, col)
			drawBox(V3{sx, c.Y - 0.08, c.Z - h.Z + 0.06}, V3{0.06, 0.1, 0.08}, shade(col, 0.8))
		}
		cylEx(rv(V3{-0.4, c.Y - 0.03, c.Z - h.Z + 0.1}), rv(V3{0.4, c.Y - 0.03, c.Z - h.Z + 0.1}), 0.022, 0.022, 8, col)
		cylEx(rv(V3{-0.25, c.Y + 0.03, c.Z + 0.05}), rv(V3{0.25, c.Y + 0.03, c.Z + 0.05}), 0.02, 0.02, 8, col)
	case "slick":
		// широкая гладкая шина с надписью-полосой
		r := s.Y / 2
		drawTyreWheel(c, s, false) // гладкая шина без протектора
		sd := sign(c.X)
		if sd == 0 {
			sd = 1
		}
		// жёлтая надпись-полоса на боковине
		ringOnSide(V3{c.X + sd*s.X*0.5, c.Y, c.Z}, sd, r*0.9, r*0.84, color.RGBA{220, 200, 60, 255})
	case "hood":
		drawBox(c, s, col)
	case "fender":
		// крыло: верх, часть перед аркой и полоса над колесом
		h := s.Half()
		x := c.X
		drawBoxMM(V3{x - h.X, 0.62, c.Z - h.Z}, V3{x + h.X, 0.85, c.Z + h.Z}, col)
		drawBoxMM(V3{x - h.X, 0.25, 1.58}, V3{x + h.X, 0.62, c.Z + h.Z}, col)
		drawBoxMM(V3{x - h.X, 0.56, 0.92}, V3{x + h.X, 0.62, 1.58}, col)
		drawBoxMM(V3{x - h.X, 0.25, c.Z - h.Z}, V3{x + h.X, 0.62, 0.92}, col)
	case "arm":
		// А-образный рычаг: две трубы к шаровой опоре
		h := s.Half()
		in, out := c.X-h.X*sign(c.X), c.X+h.X*sign(c.X)
		cylEx(rv(V3{in, c.Y, c.Z - h.Z}), rv(V3{out, c.Y, c.Z}), 0.022, 0.022, 8, col)
		cylEx(rv(V3{in, c.Y, c.Z + h.Z}), rv(V3{out, c.Y, c.Z}), 0.022, 0.022, 8, col)
		drawCyl(V3{out, c.Y, c.Z}, 'y', 0.03, 0.04, cMetal, 10)
	case "seat":
		drawSeat(c, s, col)
	case "injector":
		// дроссельный узел, топливная рампа и форсунки
		drawCyl(V3{c.X, c.Y, c.Z}, 'y', 0.045, s.Y, col, 14)
		drawCyl(V3{c.X, c.Y + s.Y/2, c.Z}, 'y', 0.05, 0.012, cAlu, 14)
		drawBox(V3{c.X + 0.035, c.Y - 0.01, c.Z}, V3{0.02, 0.02, 0.16}, cAlu)
		for i := 0; i < 4; i++ {
			drawCyl(V3{c.X + 0.035, c.Y - 0.035, c.Z - 0.06 + float64(i)*0.04}, 'y', 0.008, 0.03, color.RGBA{30, 30, 30, 255}, 6)
		}
		drawBox(V3{c.X - 0.05, c.Y + 0.02, c.Z}, V3{0.012, 0.03, 0.03}, color.RGBA{200, 160, 40, 255})
	case "turbo":
		// «улитка»: горячая часть, холодная часть и патрубок
		drawCyl(V3{c.X, c.Y, c.Z - 0.035}, 'z', 0.075, 0.06, shade(cRust, 1.1), 16)
		drawCyl(V3{c.X, c.Y, c.Z + 0.035}, 'z', 0.07, 0.06, cAlu, 16)
		drawCyl(V3{c.X, c.Y, c.Z + 0.08}, 'z', 0.04, 0.05, cAlu, 12)
		drawCyl(V3{c.X - 0.06, c.Y + 0.02, c.Z + 0.035}, 'x', 0.03, 0.06, cAlu, 10)
		drawCyl(V3{c.X, c.Y - 0.06, c.Z - 0.035}, 'y', 0.03, 0.05, cRust, 10)
	case "blower":
		// нагнетатель на впуске: корпус с рёбрами, шкив и дроссельные заслонки сверху
		h := s.Half()
		drawBox(V3{c.X, c.Y - h.Y*0.35, c.Z}, V3{s.X, s.Y * 0.65, s.Z}, col)
		for i := 0; i < 8; i++ {
			z := c.Z - h.Z + 0.03 + float64(i)*(s.Z-0.06)/7
			drawBox(V3{c.X, c.Y - h.Y*0.35, z}, V3{s.X + 0.02, s.Y * 0.55, 0.008}, shade(col, 0.85))
		}
		drawCyl(V3{c.X, c.Y - h.Y*0.4, c.Z + h.Z + 0.02}, 'z', 0.07, 0.03, cDark, 16)
		for _, dz := range []float64{-0.08, 0.08} {
			drawCyl(V3{c.X, c.Y + h.Y*0.35, c.Z + dz}, 'y', 0.055, s.Y*0.35, cDark, 14)
			drawCyl(V3{c.X, c.Y + h.Y*0.55, c.Z + dz}, 'y', 0.06, 0.01, cAlu, 14)
		}
	case "engine":
		drawBlock(c, col)
	default:
		drawBox(c, s, col)
	}
}

// drawBlock — полый блок цилиндров (видно поршни и коленвал).
func drawBlock(c V3, col color.RGBA) {
	if lodHi {
		mPush()
		mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
		drawMeshTint(partMeshKey{"block", color.RGBA{}, 0, int(clamp(curPartWear*6+0.5, 0, 6)), curV8, ""}, cCast, col, func() { drawBlockHi(V3{}, cCast) })
		mPop()
		return
	}
	if curV8 {
		drawV8Block(c, col)
		return
	}
	h := blockS.Half()
	t := 0.025
	drawBox(V3{c.X + h.X - t/2, c.Y, c.Z}, V3{t, blockS.Y, blockS.Z}, col)
	drawBox(V3{c.X - h.X + t/2, c.Y, c.Z}, V3{t, blockS.Y, blockS.Z}, col)
	drawBox(V3{c.X, c.Y, c.Z + h.Z - t/2}, V3{blockS.X, blockS.Y, t}, col)
	drawBox(V3{c.X, c.Y, c.Z - h.Z + t/2}, V3{blockS.X, blockS.Y, t}, col)
	// перегородки между цилиндрами
	for i := 0; i < 3; i++ {
		z := -0.12 + float64(i)*0.12
		drawBox(V3{c.X, c.Y + 0.05, c.Z + z}, V3{blockS.X - 0.04, 0.2, 0.012}, shade(col, 0.8))
	}
	// опоры
	for _, sx := range []float64{1, -1} {
		drawBox(V3{c.X + sx*(h.X+0.02), c.Y - 0.08, c.Z}, V3{0.04, 0.05, 0.36}, shade(col, 0.7))
	}
}

func boltColor(f float64) color.RGBA {
	switch {
	case f >= 1:
		return color.RGBA{70, 200, 80, 255}
	case f > 0:
		return color.RGBA{225, 195, 50, 255}
	}
	return color.RGBA{215, 65, 55, 255}
}

func (gm *Game) drawBolts(d *PartDef, hl int) {
	ps := gm.st.P[d.ID]
	for i, b := range boltsFor(&gm.st.CarData, d) {
		f := float64(ps.Bolts[i]) / float64(d.Turns())
		col := boltColor(f)
		k := boltScale(d.ID)
		// головка болта выступает тем сильнее, чем меньше затянут
		out := (0.004 + 0.022*(1-f)) * k
		p := b.P.Add(b.N.Mul(out))
		ax := byte('y')
		switch {
		case b.N.X != 0:
			ax = 'x'
		case b.N.Z != 0:
			ax = 'z'
		}
		drawCyl(b.P.Add(b.N.Mul(out/2)), ax, 0.006*k, out+0.004, cMetal, 6)
		drawCyl(p, ax, 0.016*k, 0.012*k, col, 6)
		if k > 1 {
			// шайба под головкой — болт видно издалека
			drawCyl(b.P.Add(b.N.Mul(0.003)), ax, 0.026*k, 0.004, color.RGBA{230, 230, 235, 255}, 12)
		}
		if f < 1 {
			// незатянутый болт мигает
			pulse := 0.5 + 0.5*math.Sin(float64(gm.frame)/6+float64(i))
			a := uint8(90 + 120*pulse)
			glDraw(func() { rl.DrawSphereWires(rv(p), float32((0.024+0.01*pulse)*k), 5, 8, color.RGBA{255, 200, 40, a}) })
		}
		if i == hl {
			glDraw(func() { rl.DrawSphereWires(rv(p), float32(0.034*k), 6, 8, rl.White) })
		}
	}
}

// ---------- кузов ----------

func drawBody(cd *CarData) {
	partModelFor, partBodyFor = cd.Model, cd.Body
	curPartWear = math.Max(cd.Rust*0.9, condWear(cd.P["seat"].Cond))
	b := dentColor(cd, cd.BodyColor())
	pickup := cd.Body == "pickup"
	van := boxy(cd.Body)
	muscle := cd.Body == "muscle"
	dark := color.RGBA{40, 40, 42, 255}
	for _, sx := range []float64{1, -1} {
		x0, x1 := sx*0.78, sx*0.81
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// борта с проёмом под дверь (z -0.30..0.70)
		if van {
			paintBox(cd, V3{x0, 0.62, -2.05}, V3{x1, 1.85, -0.30}, 1) // высокий борт фургона
			paintBox(cd, V3{x0, 1.30, -0.30}, V3{x1, 1.85, 0.30}, 1)  // над дверью
		} else if pickup {
			paintBox(cd, V3{x0, 0.62, rearZ(cd)}, V3{x1, bedTop(cd), cabBackZ(cd)}, 1) // борт кузова
			paintBox(cd, V3{x0, 0.62, cabBackZ(cd)}, V3{x1, 0.85, -0.30}, 1)
		} else if fourDoor(cd.Body) {
			paintBox(cd, V3{x0, 0.62, -2.05}, V3{x1, 0.85, -0.92}, 1) // до проёма задней двери
			if cd.Body == "wagon" {
				// квадратная корма универсала: вертикальные стойки C и D
				paintBox(cd, V3{x0 - sx*0.03, 0.85, -0.98}, V3{x1 - sx*0.03, 1.30, -0.92}, 1)
				paintBox(cd, V3{x0 - sx*0.03, 0.85, -2.05}, V3{x1 - sx*0.03, 1.30, -1.97}, 1)
			}
		} else {
			paintBox(cd, V3{x0, 0.62, -2.05}, V3{x1, 0.85, -0.30}, 1)
		}
		paintBox(cd, V3{x0, 0.62, 0.70}, V3{x1, 0.85, 0.74}, 1) // стык с крылом
		if !fourDoor(cd.Body) {
			paintBox(cd, V3{x0, 0.20, -0.86}, V3{x1, 0.62, -0.30}, 1)
		} else {
			paintBox(cd, V3{x0, 0.20, -0.92}, V3{x1, 0.25, -0.30}, 0.7) // порог под задней дверью
		}
		paintBox(cd, V3{x0, 0.20, 0.70}, V3{x1, 0.62, 0.92}, 1)
		paintBox(cd, V3{x0, 0.20, -0.30}, V3{x1, 0.25, 0.70}, 0.7)    // порог
		paintBox(cd, V3{x0, 0.25, rearZ(cd)}, V3{x1, 0.62, -1.53}, 1) // за аркой
		paintBox(cd, V3{x0, 0.56, -1.53}, V3{x1, 0.62, -0.86}, 1)     // арка зад
		// подкрылки — закрывают проёмы над колёсами изнутри
		liner := color.RGBA{30, 30, 32, 255}
		lx0, lx1 := sx*0.64, sx*0.78
		if lx0 > lx1 {
			lx0, lx1 = lx1, lx0
		}
		drawBoxMM(V3{lx0, 0.60, 0.92}, V3{lx1, 0.63, 1.58}, liner)
		drawBoxMM(V3{lx0, 0.60, -1.53}, V3{lx1, 0.63, -0.86}, liner)
		drawBoxMM(V3{lx0, 0.25, 0.90}, V3{lx1, 0.62, 0.93}, liner)
		drawBoxMM(V3{lx0, 0.25, -0.89}, V3{lx1, 0.62, -0.86}, liner)
		drawBoxMM(V3{lx0, 0.25, -1.55}, V3{lx1, 0.62, -1.52}, liner)
		// стойки
		if van {
			cylEx(rv(V3{sx * 0.77, 0.85, 0.72}), rv(V3{sx * 0.72, 1.84, 0.30}), 0.035, 0.035, 6, b)
		} else {
			cylEx(rv(V3{sx * 0.77, 0.85, 0.72}), rv(V3{sx * 0.70, 1.31, 0.25}), 0.03, 0.03, 6, b)
		}
		if hatchBody(cd.Body) {
			cylEx(rv(V3{sx * 0.775, 0.86, -2.0}), rv(V3{sx * 0.73, 1.30, -1.55}), 0.045, 0.04, 6, b)
		} else if !pickup && !van && cd.Body != "wagon" {
			cylEx(rv(V3{sx * 0.77, 0.85, -1.15}), rv(V3{sx * 0.70, 1.31, -0.95}), 0.04, 0.04, 6, b)
		}
		paintBox(cd, V3{sx*0.76 - 0.02, 0.85, -0.33}, V3{sx*0.76 + 0.02, 1.31, -0.27}, 1)
		// задний фонарь (фары — ниже, вместе с передней панелью); у универсала и хэтчбеков — на пятой двери
		if longBed(cd) {
			drawN150Tail(cd, sx)
		} else if isUte(cd) {
			drawCondorTail(cd, sx)
		} else if rearEngine(cd) {
			ficaTailLight(cd, sx)
		} else if !muscle && cd.Body != "wagon" && !hatchBody(cd.Body) {
			modelTailLight(cd, sx)
		}
	}
	floorZ := -2.0
	if rearEngine(cd) {
		drawFicaBay(cd)
		floorZ = -1.0 // дальше — моторный отсек, снизу открыт
	} else {
		drawEngineBay(cd)
	}
	drawBoxMM(V3{-0.78, 0.22, floorZ}, V3{0.78, 0.25, 0.75}, dark) // пол
	drawBoxMM(V3{-0.14, 0.25, -0.9}, V3{0.14, 0.42, 0.73}, dark)   // тоннель
	drawBoxMM(V3{-0.17, 0.42, 0.44}, V3{0.17, 0.5, 0.73}, dark)    // горб над коробкой передач
	paintBox(cd, V3{-0.78, 0.25, 0.73}, V3{0.78, 0.85, 0.77}, 0.8) // моторный щит
	mPush()
	mTranslate(0, float32(-0.02*cd.Dent[0]), float32(-0.15*cd.Dent[0])) // перед смят
	paintBox(cd, V3{-0.78, 0.22, 2.0}, V3{0.78, 0.45, 2.04}, 1)         // передняя панель
	paintBox(cd, V3{-0.78, 0.62, 2.0}, V3{-0.36, 0.78, 2.03}, 1)
	paintBox(cd, V3{0.36, 0.62, 2.0}, V3{0.78, 0.78, 2.03}, 1)
	// под фарами — панель (раньше там была сквозная дыра, и поворотники висели в воздухе)
	paintBox(cd, V3{-0.78, 0.45, 2.0}, V3{-0.36, 0.62, 2.03}, 1)
	paintBox(cd, V3{0.36, 0.45, 2.0}, V3{0.78, 0.62, 2.03}, 1)
	drawFrontFor(cd) // решётка и фары — детали (frontparts.go): здесь только гнёзда снятых
	mPop()
	if muscle {
		drawMuscleRear(cd)
	}
	if van {
		paintBox(cd, V3{-0.78, 0.22, -2.04}, V3{0.78, 0.66, -2.0}, 1)
		paintBox(cd, V3{-0.80, 1.83, -2.05}, V3{0.80, 1.89, 0.32}, 1)
		drawBoxMM(V3{-0.78, 0.62, -2.0}, V3{0.78, 0.66, -0.55}, color.RGBA{70, 66, 60, 255})
		drawBoxMM(V3{-0.78, 0.66, -2.0}, V3{0.78, 0.68, -0.55}, color.RGBA{90, 85, 75, 255})
		if cd.Body == "bus" {
			drawBusInterior()
		}
	} else if pickup {
		rz, cb := rearZ(cd), cabBackZ(cd)
		paintBox(cd, V3{-0.78, 0.22, rz + 0.01}, V3{0.78, 0.56, rz + 0.05}, 1) // под задним бортом
		paintBox(cd, V3{-0.72, 1.28, cb}, V3{0.72, 1.32, 0.27}, 1)             // крыша кабины
		paintBox(cd, V3{-0.78, 0.62, cb - 0.02}, V3{0.78, 0.90, cb + 0.04}, 1) // задняя стенка кабины
		paintBox(cd, V3{-0.78, 1.25, cb - 0.02}, V3{0.78, 1.31, cb + 0.04}, 1)
		withMat(matSteel, cd.Rust, func() {
			drawBoxMM(V3{-0.78, 0.62, rz + 0.05}, V3{0.78, 0.66, cb - 0.02}, color.RGBA{60, 58, 55, 255}) // пол кузова
		})
		if longBed(cd) {
			drawN150Extras(cd)
		}
		if isUte(cd) {
			drawCondorExtras(cd)
		}
	} else if cd.Body == "wagon" {
		if isPinewood(cd) {
			drawPinewoodSides(cd) // доски на задних крыльях
		}
		paintBox(cd, V3{-0.78, 0.22, -2.04}, V3{0.78, 0.62, -2.0}, 1)                                 // задняя панель под пятой дверью
		drawBoxMM(V3{-0.74, 0.628, -1.99}, V3{0.74, trunkFloorY, -1.16}, color.RGBA{48, 46, 50, 255}) // пол багажника
		paintBox(cd, V3{-0.76, 1.28, -2.04}, V3{0.76, 1.32, 0.27}, 1)                                 // длинная плоская крыша
		for _, sx := range []float64{0.55, -0.55} {
			drawBoxMM(V3{sx - 0.02, 1.32, -1.9}, V3{sx + 0.02, 1.36, -0.1}, color.RGBA{40, 40, 42, 255}) // рейлинги
		}
	} else if hatchBody(cd.Body) {
		paintBox(cd, V3{-0.78, 0.22, -2.04}, V3{0.78, 0.62, -2.0}, 1)                                 // задняя панель под пятой дверью
		drawBoxMM(V3{-0.74, 0.628, -1.99}, V3{0.74, trunkFloorY, -1.16}, color.RGBA{48, 46, 50, 255}) // пол багажника
		paintBox(cd, V3{-0.74, 1.28, -1.55}, V3{0.74, 1.32, 0.27}, 1)                                 // крыша до пятой двери
	} else if rearEngine(cd) {
		paintBox(cd, V3{-0.78, 0.22, -2.04}, V3{0.78, 0.85, -2.0}, 1)
		drawFicaRear(cd)
		paintBox(cd, V3{-0.72, 1.28, -0.97}, V3{0.72, 1.32, 0.27}, 1) // крыша
	} else {
		paintBox(cd, V3{-0.78, 0.22, -2.04}, V3{0.78, 0.85, -2.0}, 1)
		drawBoxMM(V3{-0.74, 0.628, -1.99}, V3{0.74, trunkFloorY, -1.16}, color.RGBA{48, 46, 50, 255}) // коврик багажника
		paintBox(cd, V3{-0.72, 1.28, -0.97}, V3{0.72, 1.32, 0.27}, 1)                                 // крыша
	}
	// фаркоп — у каждой машины (у длинного кузова — дальше назад)
	hz, hz0 := rearShift(cd), -1.95
	if rearEngine(cd) {
		hz0 = -2.0 // за задней панелью — радиатор
	}
	drawBoxMM(V3{-0.06, 0.30, -2.30 + hz}, V3{0.06, 0.36, hz0 + hz}, color.RGBA{40, 40, 42, 255})
	drawSphereS(V3{0, 0.40, -2.28 + hz}, 0.035, 0.035, 0.035, cMetal)
	drawLimb(V3{0, 0.36, -2.28 + hz}, V3{0, 0.39, -2.28 + hz}, 0.015, 0.015, cMetal)
	if cd.In("gearbox") && cd.In("block") && !boxy(cd.Body) {
		drawGearLever(cd)
	}
	if longBed(cd) {
		drawN150Interior(cd)
	} else {
		withMat(matVinyl, curPartWear, func() {
			drawBoxMM(V3{-0.76, 0.70, 0.48}, V3{0.76, 0.86, 0.72}, color.RGBA{50, 45, 42, 255}) // торпедо
		})
	}
	// пассажирское сиденье и задний диван
	drawSeat(V3{-0.36, 0.725, -0.25}, V3{0.50, 0.95, 0.56}, cBrown)
	if !pickup && !van {
		drawRearBench(cd)
	}
	// приборы
	drawCyl(V3{0.36, 0.86, 0.50}, 'z', 0.06, 0.02, color.RGBA{20, 20, 20, 255}, 12)
}

// drawEngineBay — несущие части моторного отсека: лонжероны, подрамник, опоры мотора,
// чашки стоек, рамка радиатора и полка аккумулятора. Без них детали «висели в воздухе».
func drawEngineBay(cd *CarData) {
	frame := color.RGBA{36, 36, 38, 255}
	apron := shade(dentColor(cd, cd.LowerColor()), 0.55)
	// при ударе спереди рамка радиатора и концы лонжеронов уходят назад вместе с передней панелью
	cz, cy := -0.15*cd.Dent[0], -0.02*cd.Dent[0]
	for _, sx := range []float64{1, -1} {
		mm := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA) {
			a, b := sx*x0, sx*x1
			if a > b {
				a, b = b, a
			}
			drawBoxMM(V3{a, y0, z0}, V3{b, y1, z1}, c)
		}
		mm(0.48, 0.16, 0.75, 0.56, 0.22, 1.96+cz, frame)          // лонжерон
		mm(0.22, 0.165, 1.30, 0.26, 0.365, 1.38, frame)           // опора двигателя
		mm(0.53, 0.76, 1.18, 0.67, 0.79, 1.32, apron)             // чашка стойки
		mm(0.67, 0.74, 1.21, 0.79, 0.79, 1.29, apron)             // к крылу
		mm(0.40, 0.35+cy, 1.84+cz, 0.44, 0.80+cy, 1.90+cz, frame) // стойка рамки радиатора
		mm(0.38, 0.22, 1.69, 0.42, 0.33, 1.75, frame)             // кронштейн рулевой рейки
		mm(0.74, 0.30, 0.77, 0.78, 0.80, 0.92, apron)             // брызговик у щита
	}
	drawBoxMM(V3{-0.56, 0.11, 1.30}, V3{0.56, 0.165, 1.42}, frame)                     // подрамник под мотором
	drawBoxMM(V3{-0.78, 0.30 + cy, 1.84 + cz}, V3{0.78, 0.35 + cy, 1.96 + cz}, frame)  // нижняя поперечина рамки радиатора
	drawBoxMM(V3{-0.78, 0.80 + cy, 1.86 + cz}, V3{0.78, 0.835 + cy, 1.93 + cz}, frame) // верхняя поперечина
	drawBoxMM(V3{-0.56, 0.22, 1.69}, V3{0.56, 0.24, 1.75}, frame)                      // поперечина под рейкой
	// полка аккумулятора с кронштейнами (аккумулятор справа: x = -0.55)
	drawBoxMM(V3{-0.66, 0.43, 1.47}, V3{-0.44, 0.46, 1.66}, frame)
	drawBoxMM(V3{-0.79, 0.43, 1.58}, V3{-0.66, 0.46, 1.66}, frame)
	drawBoxMM(V3{-0.54, 0.22, 1.54}, V3{-0.50, 0.43, 1.58}, frame)
	// кронштейн главного тормозного цилиндра на щите
	drawBoxMM(V3{0.39, 0.64, 0.77}, V3{0.51, 0.67, 0.80}, frame)
}

// ---------- сцена ----------

func (gm *Game) camera() rl.Camera3D {
	cam := rl.Camera3D{Up: rl.NewVector3(0, 1, 0), Fovy: 70, Projection: rl.CameraPerspective}
	if gm.bench != nil {
		e, t := gm.benchCamera()
		cam.Position, cam.Target = rv(e), rv(t)
		cam.Fovy = 55
		return cam
	}
	if gm.onTruck {
		e, t := gm.truckCamera()
		cam.Position, cam.Target = rv(e), rv(t)
		return cam
	}
	if gm.bike != nil {
		e, t := gm.bikeCamera()
		cam.Position, cam.Target = rv(e), rv(t)
		return cam
	}
	if gm.onMoped {
		e, t := gm.mopedCamera()
		cam.Position, cam.Target = rv(e), rv(t)
		return cam
	}
	if gm.passenger {
		eye, dir := gm.passengerRay()
		cam.Position = rv(eye)
		cam.Target = rv(eye.Add(dir))
		cam.Fovy = 75
		return cam
	}
	if gm.inCar {
		c := &gm.car
		p := c.Pose()
		if gm.thirdPerson {
			a := c.H + gm.lookYaw
			fwd := V3{math.Sin(a), 0, -math.Cos(a)}
			eye := p.P.Add(fwd.Mul(-6.5)).Add(V3{0, 2.4, 0})
			cam.Position = rv(eye)
			cam.Target = rv(p.P.Add(V3{0, 0.8, 0}))
			return cam
		}
		eye, dir := gm.cabinRay()
		_ = p
		cam.Position = rv(eye)
		cam.Target = rv(eye.Add(dir))
		cam.Fovy = 75
		return cam
	}
	o, d := gm.camRay()
	cam.Position = rv(o)
	cam.Target = rv(o.Add(d))
	return cam
}

func (gm *Game) draw3D() {
	s := gm.st
	w := gm.world
	cam := gm.camera()
	camP := V3{float64(cam.Position.X), float64(cam.Position.Y), float64(cam.Position.Z)}
	if gm.fog == nil {
		gm.fog = loadFog()
		gm.mesas = w.hills()
	}
	rl.SetClipPlanes(0.05, 3000)
	setView(cam)
	lodFar = false
	resetMatrices()
	rl.BeginMode3D(cam)
	rl.DisableBackfaceCulling()
	underwaterNow = gm.camUnderwater()
	gm.fog.begin(camP, gm.st.Hour)

	// земля — песок пустыни, на горизонте столовые горы
	flagTime = float64(gm.frame) / 60
	daylightNow = daylight(gm.st.Hour)
	gm.drawDesertGround(camP)
	gm.drawBiomeGround(camP)
	gm.drawHills()
	gm.drawRivers(camP)
	if underwaterNow {
		gm.drawRiverBed(camP)
		gm.drawSeaBed(camP)
	}
	gm.drawDragStrip(camP)
	gm.drawRamps(camP)
	gm.drawRace()
	setDecal(3) // асфальт — поверх воды (мосты) и земли
	withMat(matAsphalt, 0, func() {
		gm.drawRoads(camP)
		gm.drawHighways(camP)
	})
	setDecal(0)
	gm.drawStreets(camP)
	gm.drawRuts(camP)
	gm.drawBumps(camP)
	gm.drawBridges(camP)
	// пол гаража
	G := w.G
	drawBoxMM(V3{G.X - 4.6, -0.01, G.Z - 5.5}, V3{G.X + 4.6, 0.005, G.Z + 5.5}, color.RGBA{118, 116, 112, 255})
	for _, b := range w.Boxes {
		if b.Col.A == 0 {
			continue
		}
		// что не в кадре — не рисуем (стены Копаоника, заборы отпадов, далёкие дома)
		c := V3{(b.Min.X + b.Max.X) / 2, (b.Min.Y + b.Max.Y) / 2, (b.Min.Z + b.Max.Z) / 2}
		if !inView(c, b.Max.Sub(b.Min).Len()/2) {
			continue
		}
		drawBoxMM(b.Min, b.Max, b.Col)
	}
	gm.drawBuildings(camP)
	gm.drawLandmarks(camP)
	gm.drawHomeWorkshop(camP)
	gm.drawBins(camP)
	// лампа
	drawBoxMM(V3{G.X - 0.8, 3.0, G.Z - 0.05}, V3{G.X + 0.8, 3.05, G.Z + 0.05}, color.RGBA{255, 250, 220, 255})
	// стенд двигателя
	sp := w.StandPose
	red := color.RGBA{170, 55, 40, 255}
	drawBoxMM(V3{sp.P.X - 0.04, 0, sp.P.Z - 0.6}, V3{sp.P.X + 0.04, 0.05, sp.P.Z + 0.6}, red)
	drawBoxMM(V3{sp.P.X - 0.35, 0, sp.P.Z - 0.6}, V3{sp.P.X + 0.35, 0.05, sp.P.Z - 0.52}, red)
	drawBoxMM(V3{sp.P.X - 0.04, 0, sp.P.Z - 0.62}, V3{sp.P.X + 0.04, 0.80, sp.P.Z - 0.54}, red)
	drawBoxMM(V3{sp.P.X - 0.04, 0.72, sp.P.Z - 0.62}, V3{sp.P.X + 0.04, 0.80, sp.P.Z - 0.26}, red)
	// тельфер над стендом
	drawBoxMM(V3{G.X - 3, 2.9, sp.P.Z - 0.05}, V3{G.X + 4.5, 3.0, sp.P.Z + 0.05}, color.RGBA{200, 160, 40, 255})

	gm.drawHouse()
	gm.drawDoors()
	gm.drawToolRack(camP)
	gm.drawRoofs()
	// другие машины, люди, мопед
	for _, c := range gm.otherCars() {
		if c.Pose().P.Dist2D(camP) < 250 {
			hl := false
			if gm.target.Kind == TCar {
				if (gm.target.ID == "owned" && gm.target.Bolt < len(gm.st.Owned) && gm.st.Owned[gm.target.Bolt] == c) ||
					(gm.target.ID == "abandoned" && gm.target.Bolt < len(gm.st.Abandoned) && gm.st.Abandoned[gm.target.Bolt] == c) ||
					(gm.target.ID == "market" && gm.target.Bolt < len(gm.st.Market) && gm.st.Market[gm.target.Bolt] == c) {
					hl = true
				}
			}
			drawShadowBlob(c.Pose(), 0.95, 2.25)
			drawStaticCar(c, hl)
			snowOnCar(c)
		}
	}
	for _, t := range gm.traffic {
		if p := t.pose(); p.P.Dist2D(camP) < 230 {
			if t.Sink == nil || !t.Sink.Wet {
				drawShadowBlob(p, 0.95, 2.25)
			}
			drawStaticCarAt(t.CD, p, false)
			if t.Sink == nil || p.P.Y > -0.5 {
				drawDriver(p, 0) // в воде водитель выбрался и плывёт к берегу
			}
		}
	}
	gm.drawCops(camP)
	gm.drawWrecks(camP)
	gm.drawPeds(camP)
	gm.drawNetPlayers(camP)
	drawHumanoid(gm.neighbor)
	drawHumanoid(gm.granny)
	if gm.drunk != nil && gm.drunk.pos().Dist2D(camP) < 150 {
		drawHumanoid(gm.drunk)
		if !gm.st.DrunkSold {
			drawDrunkInjector(gm.drunk)
		}
	}
	gm.drawMoped()
	gm.drawBikes(camP)
	if gm.truck.Pose().P.Dist2D(camP) < 250 {
		gm.drawTruck()
	}
	if gm.client != nil {
		drawHumanoid(gm.client)
	}
	gm.drawJobFixtures()

	// деревья
	for _, t := range w.Trees {
		dx, dz := t.X-camP.X, t.Z-camP.Z
		lim := 300.0
		if smallFlora(t.Kind) {
			lim = 160
		}
		if dx*dx+dz*dz > lim*lim {
			continue
		}
		drawFlora(t)
	}

	// машина
	cp := gm.car.Pose()
	drawShadowBlob(cp, 0.95, carHalfLen(&gm.st.CarData)+0.15)
	lodHi = hiAt(cp.P, 22)
	pushPose(cp)
	drawBody(&gm.st.CarData)
	mPop()
	lodHi = true
	if gm.inCar && gm.thirdPerson {
		drawDriver(cp, gm.seatX)
	}
	if gm.st.Frost >= 0.2 && !gm.inCar {
		snowOnCar(&gm.st.CarData) // снег на своей машине, оставленной на улице
	}
	gm.drawOpenings()
	gm.drawRope()
	gm.drawSprayMist()
	if gm.car.NitroOn && gm.st.In("muffler") {
		tx := 0.4
		if rearEngine(&gm.st.CarData) {
			tx = -0.44 // у «Фичи» глушитель справа
		}
		tip := cp.ToWorld(V3{tx, 0.24, -2.05})
		back := cp.ToWorld(V3{tx, 0.24, -2.6})
		cylEx(rv(tip), rv(back), 0.07, 0.0, 8, color.RGBA{90, 160, 255, 190})
		sphere(rv(tip), 0.06, color.RGBA{200, 230, 255, 220})
	}

	// детали
	hlBolt := -1
	if gm.target.Kind == TBolt {
		hlBolt = gm.target.Bolt
	}
	ep, engOK := gm.enginePose()
	curV8 = s.Engine == "v8"
	if engOK {
		ep = gm.installSlide(PartByID["block"], ep)
		lodHi = hiAt(ep.P, 20)
		curPartWear = gm.blockWear()
		pushPose(ep)
		drawBlock(blockC, cCast)
		mPop()
		gm.drawBlockWork()
	}
	for _, d := range Parts {
		if !s.In(d.ID) || d.ID == "block" || isGlass(d.ID) {
			continue // стёкла — в конце кадра, вместе со всеми стёклами
		}
		p, ok := gm.partPose(d)
		if !ok {
			continue
		}
		p = gm.installSlide(d, p)
		if d.View == ViewEngine {
			p = gm.installSlide(PartByID["block"], p) // двигатель опускают вместе со всем, что на нём
		}
		lodHi = hiAt(p.ToWorld(d.C), 20) && !underHood(&gm.st.CarData, d)
		pushPose(p)
		k := 1.0
		if gm.target.Kind == TPart && gm.target.ID == d.ID {
			k = 1.35
		}
		if c := s.P[d.ID].Cond; c < 0.5 {
			k *= 0.6 + 0.6*c
		}
		drawPartFor(&gm.st.CarData, d, d.Col, k)
		hl := -1
		if gm.target.Kind == TBolt && gm.target.ID == d.ID {
			hl = hlBolt
		}
		if !gm.inCar {
			gm.drawBolts(d, hl)
		}
		mPop()
	}
	lodHi = true
	if s.In("block") && !gm.inCar {
		pushPose(cp)
		hl := -1
		if gm.target.Kind == TBolt && gm.target.ID == "block" {
			hl = hlBolt
		}
		gm.drawBolts(PartByID["block"], hl)
		mPop()
	}
	// лежащие предметы
	for id, it := range s.Items {
		ip := gm.itemPose(it)
		if ip.P.Dist2D(camP) > 120 || isGlass(id) {
			continue // снятое стекло — в конце кадра (drawLooseGlass)
		}
		lodHi = hiAt(ip.P, 12)
		pushPose(ip)
		gm.drawItem(id, gm.target.Kind == TItem && gm.target.ID == id)
		mPop()
	}
	lodHi = true
	// вещи других своих машин (детали на земле, трос в багажнике)
	for _, c := range gm.st.Owned {
		for id, it := range c.Items {
			ip := otherItemPose(c, it)
			if ip.P.Dist2D(camP) > 120 || isGlass(id) {
				continue
			}
			pushPose(ip)
			gm.drawItemFor(c, id, false)
			mPop()
		}
	}
	drawSparks(gm.bodySparks) // зачистка кузова болгаркой
	// предмет в руках и место установки
	if gm.held != "" && !gm.inCar && !gm.onMoped && gm.bike == nil {
		gm.drawHeld()
	}
	// кулак при ударе — теперь часть рук (drawViewModel)
	gm.drawLabels(cam, camP)
	gm.drawWaterFx()
	gm.drawPlungeFx(camP)
	gm.drawFoam()
	gm.drawFishing()
	gm.drawSwimFx()
	drawWires()
	gm.drawFlood(camP)
	gm.drawSplash(flagTime)
	if !underwaterNow {
		// глубину не пишут: прозрачный край снежинки не вырезает дыр в соседних
		noDepthWrite(func() { gm.drawPrecip(camP, flagTime) })
	}
	// стёкла — последними: полупрозрачное стекло пишет глубину, и всё, что нарисовано после
	// него, за стеклом пропадало (из машины не было видно ни снега, ни дождя, ни разлива)
	withMat(matGlass, 0, func() {
		drawCarGlass(&gm.st.CarData, cp, gm)
	})
	gm.drawLooseGlass(camP) // снятые стёкла: на полу, на полке и в руках
	gm.drawHouseGlass()
	for _, c := range gm.otherCars() {
		if c.Pose().P.Dist2D(camP) < 250 {
			drawStaticGlass(c)
		}
	}
	for _, t := range gm.traffic {
		if p := t.pose(); p.P.Dist2D(camP) < 230 {
			drawStaticGlassAt(t.CD, p)
		}
	}
	gm.drawCopGlass(camP)
	gm.drawWreckGlass()
	// руки героя — поверх всего, чтобы не уходили в стены
	flushTris()
	clearDepth()
	gm.drawViewModel()
	gm.fog.end()
	flushTris()
	rl.EndMode3D()
}

func (gm *Game) drawItem(id string, hl bool) { gm.drawItemFor(&gm.st.CarData, id, hl) }

// drawItemFor — предмет; деталь — такой, какой она была у своей машины cd (цвет, ржавчина,
// форма модели). Раньше детали других своих машин рисовались по текущей машине — крыло
// с красной машины на полу становилось зелёным.
func (gm *Game) drawItemFor(cd *CarData, id string, hl bool) {
	if isRod(id) {
		drawRodItem(hl)
		return
	}
	if isCarp(id) {
		drawCarpItem(hl)
		return
	}
	if isSponge(id) {
		drawSpongeModel(gm.st.SpongeWet, hl)
		return
	}
	if isBucket(id) {
		drawBucketModel(hl, true)
		return
	}
	if isGarageSign(id) {
		gm.drawSignModel(hl)
		return
	}
	if isSpray(id) {
		drawSprayItem(id, hl)
		return
	}
	if isRope(id) {
		drawRopeItem(hl)
		return
	}
	if isOrder(id) {
		c := color.RGBA{230, 200, 140, 255}
		if hl {
			c = shade(c, 1.2)
		}
		drawBox(V3{}, orderSize, c)
		drawBox(V3{0, orderSize.Y/2 + 0.002, 0}, V3{0.2, 0.004, 0.2}, color.RGBA{200, 60, 40, 255})
		return
	}
	if isPotato(id) {
		c := color.RGBA{150, 115, 70, 255}
		if hl {
			c = shade(c, 1.3)
		}
		sphere(rl.NewVector3(0, 0, 0), 0.04, c)
		sphere(rl.NewVector3(0.02, 0.005, 0.015), 0.033, shade(c, 0.9))
		return
	}
	if isCanister(id) {
		for _, c := range Canisters {
			if c.ID == id {
				col := c.Col
				if hl {
					col = shade(col, 1.35)
				}
				drawBox(V3{}, canSize, col)
				drawCyl(V3{0.05, canSize.Y/2 + 0.02, 0}, 'y', 0.02, 0.04, cBlack, 8)
				drawBox(V3{-0.03, canSize.Y/2 + 0.02, 0}, V3{0.07, 0.03, 0.025}, cBlack)
			}
		}
		return
	}
	d := PartByID[id]
	if isGlass(id) {
		mPush()
		mTranslate(float32(-d.C.X), float32(-d.C.Y), float32(-d.C.Z))
		drawGlassItem(cd, d, hl)
		mPop()
		return
	}
	k := 1.0
	if hl {
		k = 1.35
	}
	if c := cd.P[id].Cond; c < 0.5 {
		k *= 0.6 + 0.6*c
	}
	if d.ID == "block" {
		curPartWear = gm.blockWear()
		drawBlock(V3{}, shade(d.Col, k))
		return
	}
	// снятая деталь — точно такая же, как на машине: цвет кузова, форма своей модели (у
	// «Торвала» — дерево), ржавчина. Детали заданы в координатах машины (двигателя), поэтому
	// рисуем как там, сдвинув центр детали в начало координат.
	mPush()
	mTranslate(float32(-d.C.X), float32(-d.C.Y), float32(-d.C.Z))
	drawPartFor(cd, d, d.Col, k)
	mPop()
}

func (gm *Game) drawHeld() {
	o, d := gm.camRay()
	right := V3{math.Cos(gm.yaw), 0, math.Sin(gm.yaw)}
	t := gm.target
	pulse := uint8(150 + 100*math.Sin(float64(gm.frame)/8))
	if gm.held == "block" {
		// двигатель на тельфере перед игроком
		pos := o.Add(d.Mul(1.3))
		pos.Y = math.Max(pos.Y, 0.6)
		glDraw(func() { rl.DrawLine3D(rv(pos.Add(V3{0, 0.4, 0})), rv(V3{pos.X, 2.95, pos.Z}), rl.Gold) })
		pushPose(Pose{P: pos, A: -gm.yaw})
		curV8 = gm.st.Engine == "v8"
		curPartWear = gm.blockWear()
		drawBlock(V3{}, cCast)
		for _, pd := range Parts {
			if pd.View == ViewEngine && gm.st.In(pd.ID) {
				drawPartFor(&gm.st.CarData, pd, pd.Col, 1)
			}
		}
		mPop()
		ghost := func(p Pose, ok bool) {
			c := withA(color.RGBA{90, 230, 90, 255}, pulse)
			if !ok {
				c = withA(color.RGBA{230, 90, 70, 255}, pulse)
			}
			pushPose(p)
			glDraw(func() { rl.DrawCubeWires(rv(blockC), float32(blockS.X), float32(blockS.Y), float32(blockS.Z), c) })
			mPop()
		}
		ghost(gm.car.Pose().Then(engineInCarFor(&gm.st.CarData)), len(gm.st.MissingReq("block")) == 0 || t.Kind == TSlot)
		ghost(gm.standPose(), true)
		return
	}
	if isRod(gm.held) || isSponge(gm.held) || isGarageSign(gm.held) {
		return // удочку, губку и вывеску держит рука (drawViewModel)
	}
	if isGlass(gm.held) {
		gm.drawGlassGhost(pulse) // само стекло в руках — в конце кадра (drawLooseGlass)
		return
	}
	sz := itemSize(gm.held)
	dist := 0.45 + math.Max(sz.X, math.Max(sz.Y, sz.Z))*0.6
	pos := o.Add(d.Mul(dist)).Add(right.Mul(0.18)).Add(V3{0, -0.12, 0})
	pushPose(Pose{P: pos, A: -gm.yaw})
	gm.drawItem(gm.held, false)
	mPop()
	if isLoose(gm.held) {
		return
	}
	pd := PartByID[gm.held]
	p, ok := gm.partPose(pd)
	if !ok {
		return
	}
	c := color.RGBA{90, 230, 90, 255}
	if len(gm.st.MissingReq(pd.ID)) > 0 {
		c = color.RGBA{230, 90, 70, 255}
	}
	if t.Kind != TSlot {
		c = shade(c, 0.6)
	}
	pushPose(p)
	glDraw(func() {
		rl.DrawCubeWires(rv(pd.C), float32(pd.S.X+0.01), float32(pd.S.Y+0.01), float32(pd.S.Z+0.01), withA(c, pulse))
	})
	mPop()
}

func (gm *Game) drawRoads(camP V3) {
	w := gm.world
	n := len(w.Road)
	asph := color.RGBA{82, 82, 86, 255}
	line := color.RGBA{220, 210, 150, 255}
	for i := 0; i < n; i++ {
		a, b := w.Road[i], w.Road[(i+1)%n]
		if math.Hypot(a[0]-camP.X, a[1]-camP.Z) > 300 {
			continue
		}
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dz)
		nx, nz := -dz/l*roadW/2, dx/l*roadW/2
		quad(V3{a[0] + nx, 0.01, a[1] + nz}, V3{b[0] + nx, 0.01, b[1] + nz}, V3{b[0] - nx, 0.01, b[1] - nz}, V3{a[0] - nx, 0.01, a[1] - nz}, asph)
		// стык
		c := w.Road[(i+2)%n]
		ex, ez := c[0]-b[0], c[1]-b[1]
		el := math.Hypot(ex, ez)
		mx, mz := -ez/el*roadW/2, ex/el*roadW/2
		quad(V3{b[0] + nx, 0.01, b[1] + nz}, V3{b[0] + mx, 0.01, b[1] + mz}, V3{b[0] - mx, 0.01, b[1] - mz}, V3{b[0] - nx, 0.01, b[1] - nz}, asph)
		if i%4 == 0 {
			kx, kz := -dz/l*0.07, dx/l*0.07
			quad(V3{a[0] + kx, 0.02, a[1] + kz}, V3{b[0] + kx, 0.02, b[1] + kz}, V3{b[0] - kx, 0.02, b[1] - kz}, V3{a[0] - kx, 0.02, a[1] - kz}, line)
		}
	}
	gravel := color.RGBA{150, 135, 105, 255}
	for _, sgm := range w.Ways {
		a, b := sgm[0], sgm[1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dz)
		nx, nz := -dz/l*2.8, dx/l*2.8
		quad(V3{a[0] + nx, 0.008, a[1] + nz}, V3{b[0] + nx, 0.008, b[1] + nz}, V3{b[0] - nx, 0.008, b[1] - nz}, V3{a[0] - nx, 0.008, a[1] - nz}, gravel)
	}
	// площадка у заправки
	sp := w.StationSpot
	drawBoxMM(V3{sp.X - 12, -0.005, sp.Z - 12}, V3{sp.X + 12, 0.006, sp.Z + 6}, color.RGBA{95, 95, 98, 255})
}

// drawSeat — ковшеобразное сиденье: салазки, подушка, наклонная спинка, подголовник.
func drawSeat(c, s V3, col color.RGBA) {
	if lodHi {
		drawSeatHi(c, s, col)
		return
	}
	y0 := c.Y - s.Y/2
	rail := color.RGBA{60, 60, 64, 255}
	for _, sx := range []float64{-0.17, 0.17} {
		drawBox(V3{c.X + sx, y0 + 0.03, c.Z}, V3{0.04, 0.05, s.Z}, rail)
		drawBox(V3{c.X + sx, y0 + 0.09, c.Z + 0.02}, V3{0.05, 0.08, 0.05}, rail)
	}
	// подушка с боковыми валиками
	drawBox(V3{c.X, y0 + 0.19, c.Z + 0.03}, V3{s.X - 0.08, 0.11, s.Z - 0.06}, col)
	for _, sx := range []float64{-1, 1} {
		drawBox(V3{c.X + sx*(s.X/2-0.04), y0 + 0.21, c.Z + 0.03}, V3{0.08, 0.15, s.Z - 0.06}, shade(col, 0.85))
	}
	// спинка с наклоном назад (в пикапе — почти прямая: сзади стенка кабины)
	fwd, tilt := seatBack(seatUpright())
	mPush()
	mTranslate(float32(c.X), float32(y0+0.24), float32(c.Z-s.Z/2+0.07+fwd))
	mRotate(tilt, 1, 0, 0)
	drawBox(V3{0, 0.30, 0}, V3{s.X - 0.06, 0.58, 0.10}, col)
	for _, sx := range []float64{-1, 1} {
		drawBox(V3{sx * (s.X/2 - 0.04), 0.28, 0.03}, V3{0.08, 0.52, 0.12}, shade(col, 0.85))
	}
	// подголовник на двух штырях
	for _, sx := range []float64{-0.07, 0.07} {
		drawBox(V3{sx, 0.62, 0}, V3{0.015, 0.08, 0.015}, cMetal)
	}
	drawBox(V3{0, 0.71, 0}, V3{0.26, 0.15, 0.09}, shade(col, 0.95))
	mPop()
}

// drawFist — удар кулаком в кадре.
func (gm *Game) drawFist() {
	o, d := gm.camRay()
	right := V3{math.Cos(gm.yaw), 0, math.Sin(gm.yaw)}
	p := 1 - gm.punchT/0.3
	ext := math.Sin(p * math.Pi)
	down := V3{0, -1, 0}
	shoulder := o.Add(right.Mul(0.2)).Add(down.Mul(0.26)).Add(d.Mul(0.2))
	fist := o.Add(d.Mul(0.42 + 0.3*ext)).Add(right.Mul(0.1 - 0.05*ext)).Add(down.Mul(0.13 - 0.05*ext))
	drawLimb(shoulder, fist, 0.032, 0.026, lookPlayer.Sleeve)
	drawSphereS(fist, 0.034, 0.03, 0.038, lookPlayer.Skin)
}
