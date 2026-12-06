package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Покраска кузова: верх и низ отдельно (граница — линия 0.62 м), обычная краска или металлик.

const beltY = 0.62

// drawBoxShaded — коробка; металлик — контрастнее и с бликом сверху.
func drawBoxShaded(min, max V3, col color.RGBA, metal bool) {
	if !metal {
		drawBoxMM(min, max, col)
		return
	}
	x0, y0, z0 := min.X, min.Y, min.Z
	x1, y1, z1 := max.X, max.Y, max.Z
	top := mixCol(shade(col, 1.25), color.RGBA{255, 255, 255, 255}, 0.22)
	quad(v3(x0, y1, z0), v3(x0, y1, z1), v3(x1, y1, z1), v3(x1, y1, z0), top)
	quad(v3(x0, y0, z0), v3(x1, y0, z0), v3(x1, y0, z1), v3(x0, y0, z1), shade(col, 0.35))
	quad(v3(x0, y0, z1), v3(x1, y0, z1), v3(x1, y1, z1), v3(x0, y1, z1), shade(col, 1.0))
	quad(v3(x0, y0, z0), v3(x0, y1, z0), v3(x1, y1, z0), v3(x1, y0, z0), shade(col, 0.62))
	quad(v3(x1, y0, z0), v3(x1, y1, z0), v3(x1, y1, z1), v3(x1, y0, z1), shade(col, 0.82))
	quad(v3(x0, y0, z0), v3(x0, y0, z1), v3(x0, y1, z1), v3(x0, y1, z0), shade(col, 0.55))
	// полоска блика вдоль боковин
	if y1-y0 > 0.12 {
		ym := y0 + (y1-y0)*0.7
		hl := mixCol(col, color.RGBA{255, 255, 255, 255}, 0.35)
		e := 0.002
		if x1-x0 < 0.1 {
			quad(v3(x1+e, ym-0.012, z0), v3(x1+e, ym+0.012, z0), v3(x1+e, ym+0.012, z1), v3(x1+e, ym-0.012, z1), hl)
			quad(v3(x0-e, ym-0.012, z0), v3(x0-e, ym-0.012, z1), v3(x0-e, ym+0.012, z1), v3(x0-e, ym+0.012, z0), hl)
		}
	}
}

func mixCol(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(clamp(float64(x)+(float64(y)-float64(x))*t, 0, 255)) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), a.A}
}

// bareCol — зачищенный до металла кузов (после лепесткового круга, до покраски).
var bareCol = color.RGBA{172, 174, 178, 255}

// bareMetal — сейчас рисуется деталь, зачищенная до металла.
var bareMetal bool

// paintBox — панель кузова: часть ниже пояса — цвет низа, выше — цвет верха.
func paintBox(cd *CarData, min, max V3, k float64) {
	key := curSandPart
	if key == "" && (cd.Zones != nil || cd.Washed != nil) {
		key = bodyZoneOf(cd, min, max)
	}
	if curSandPart == "" && cd.Zones != nil {
		// панель кузова: её сторону могли зачистить (металл) или покрасить после зачистки
		if z := cd.Zones[key]; z != nil {
			switch {
			case z.Bare && !bareMetal:
				bareMetal = true
				defer func() { bareMetal = false }()
			case z.Fresh && panelRust < 0:
				panelRust = 0
				defer func() { panelRust = -1 }()
			}
		}
	}
	if key != "" && cd.washedZone(key) && panelGrime < 0 {
		// сторону помыли губкой целиком — на ней ни пыли, ни брызг грязи
		panelGrime = 0
		defer func() { panelGrime = -1 }()
	}
	paintBoxRaw(cd, min, max, k)
	drawSandPatches(cd, key, min, max)
	drawWashPatches(cd, key, min, max, k)
}

func paintBoxRaw(cd *CarData, min, max V3, k float64) {
	if bareMetal {
		withMat(matSteel, 0, func() {
			if lodHi {
				sz := max.Sub(min)
				rboxCached(min.Add(max).Mul(0.5), sz, math.Min(0.011, 0.5*math.Min(sz.X, math.Min(sz.Y, sz.Z))), shade(bareCol, k))
			} else {
				drawBoxMM(min, max, shade(bareCol, k))
			}
		})
		return
	}
	up := shade(frostTint(cd, grimeTint(cd, dentColor(cd, cd.BodyColor()), false)), k)
	lo := shade(frostTint(cd, grimeTint(cd, dentColor(cd, cd.LowerColor()), true)), k)
	clean := grimeOf(cd) < 0.45 // под слоем грязи металлик не блестит
	if lodHi {
		// вблизи: скруглённые кромки и краска с лаком (одна панель, если верх и низ одного цвета)
		switch {
		case max.Y <= beltY+0.001:
			paintPanel(cd, min, max, lo, cd.LowerMetal() && clean)
		case min.Y >= beltY-0.001 || (up == lo && cd.Metal == cd.LowerMetal()):
			paintPanel(cd, min, max, up, cd.Metal && clean)
		default:
			paintPanel(cd, min, V3{max.X, beltY, max.Z}, lo, cd.LowerMetal() && clean)
			paintPanel(cd, V3{min.X, beltY, min.Z}, max, up, cd.Metal && clean)
		}
		if k >= 0.95 {
			panelMarks(cd, min, max)
		}
		return
	}
	switch {
	case max.Y <= beltY+0.001:
		drawBoxShaded(min, max, lo, cd.LowerMetal() && clean)
	case min.Y >= beltY-0.001:
		drawBoxShaded(min, max, up, cd.Metal && clean)
	default:
		drawBoxShaded(min, V3{max.X, beltY, max.Z}, lo, cd.LowerMetal() && clean)
		drawBoxShaded(V3{min.X, beltY, min.Z}, max, up, cd.Metal && clean)
	}
	if k >= 0.95 {
		panelMarks(cd, min, max) // вмятины, царапины, грязь
	}
}

func paintBoxC(cd *CarData, c, s V3, k float64) {
	h := s.Half()
	paintBox(cd, c.Sub(h), c.Add(h), k)
}

// drawPartFor — деталь с учётом машины: крылья и обвес в цвет кузова, капот «Грозы».
func drawPartFor(cd *CarData, d *PartDef, col color.RGBA, k float64) {
	c, s := d.C, d.S
	curPartWear = partRust(cd, d)
	panelRust = paintRust(cd, d)
	curSandPart = d.ID
	defer func() { panelRust, curSandPart = -1, "" }()
	if k := viseSandK; k > 0 {
		// зачистка в тисках: ржавчины и краски всё меньше
		curPartWear *= 1 - k
		col = mixCol(col, bareCol, 0.75*k)
	}
	if ps := cd.P[d.ID]; ps != nil && (ps.Bare || forceBare) {
		// зачищена лепестковым кругом: чистый металл без краски и ржавчины
		curPartWear = 0
		col = mixCol(col, bareCol, 0.75)
		bareMetal = true
		defer func() { bareMetal = false }()
	}
	partModelFor, partBodyFor = cd.Model, cd.Body
	switch {
	case d.Custom:
		drawCustomPart(cd, d, c)
	case rearEngine(cd) && ficaShaped(d.ID):
		drawFicaPart(d, c, shade(col, k))
	case isFrontPart(d):
		drawFrontPart(cd, d) // решётка и фары — как у своей модели
	case d.Shape == "fender":
		h := s.Half()
		x := c.X
		front := c.Z + h.Z - 0.15*cd.Dent[0] // при ударе спереди нос крыла смят вместе с передней панелью
		paintBox(cd, V3{x - h.X, 0.62, c.Z - h.Z}, V3{x + h.X, 0.85, front}, k)
		paintBox(cd, V3{x - h.X, 0.25, 1.58}, V3{x + h.X, 0.62, front}, k)
		paintBox(cd, V3{x - h.X, 0.56, 0.92}, V3{x + h.X, 0.62, 1.58}, k)
		paintBox(cd, V3{x - h.X, 0.25, c.Z - h.Z}, V3{x + h.X, 0.62, 0.92}, k)
		if longBed(cd) {
			drawN150Fender(cd, x)
		}
		if cd.Body == "muscle" {
			// жабры-воздухозаборник на крыле
			for i := 0; i < 3; i++ {
				z := 1.0 + float64(i)*0.07
				drawBoxMM(V3{x - h.X - 0.004, 0.66, z}, V3{x + h.X + 0.004, 0.70, z + 0.035}, color.RGBA{25, 25, 28, 255})
			}
		}
	case d.ID == "hood":
		if cd.Body == "muscle" {
			drawMuscleHood(cd, c, s, k)
			return
		}
		paintBoxC(cd, c, s, k)
	case (d.ID == "bumper_f" || d.ID == "bumper_r") && cd.Model == "passat":
		paintBoxC(cd, c, s, k) // у «Пассата» бамперы в цвет кузова
	case d.ID == "spoiler":
		up := shade(dentColor(cd, cd.BodyColor()), k)
		drawBoxShaded(c.Sub(s.Half()), c.Add(s.Half()), up, cd.Metal)
		for _, sx := range []float64{0.55, -0.55} {
			drawBoxMM(V3{sx - 0.03, 0.85, c.Z - 0.04}, V3{sx + 0.03, c.Y, c.Z + 0.04}, shade(up, 0.8))
			drawBoxMM(V3{sx*1.36 - 0.01, c.Y - 0.06, c.Z - 0.12}, V3{sx*1.36 + 0.01, c.Y + 0.06, c.Z + 0.12}, shade(up, 0.9))
		}
	case d.Shape == "diffuser":
		drawBox(c, s, color.RGBA{28, 28, 30, 255})
		for i := 0; i < 5; i++ {
			x := -0.48 + float64(i)*0.24
			drawBoxMM(V3{x - 0.008, c.Y - 0.03, c.Z - 0.08}, V3{x + 0.008, c.Y + 0.05, c.Z + 0.08}, color.RGBA{40, 40, 44, 255})
		}
	case d.Kit:
		paintBoxC(cd, c, s, k)
	case cd.Engine == "v8" && v8Part(d.ID):
		drawV8Part(d, c, shade(col, k))
	default:
		drawPartShape(d, c, shade(col, k))
	}
}

// drawMuscleHood — капот: середина чуть ниже, по бокам — приподнятые валики.
func drawMuscleHood(cd *CarData, c, s V3, k float64) {
	h := s.Half()
	mid := 0.26
	paintBox(cd, V3{-mid, c.Y - h.Y - 0.012, c.Z - h.Z}, V3{mid, c.Y + h.Y - 0.012, c.Z + h.Z}, k)
	for _, sx := range []float64{1, -1} {
		a, b := sx*mid, sx*h.X
		if a > b {
			a, b = b, a
		}
		paintBox(cd, V3{a, c.Y - h.Y, c.Z - h.Z}, V3{b, c.Y + h.Y + 0.03, c.Z + h.Z}, k)
		// скос от валика к середине
		x := sx * mid
		drawBoxMM(V3{math.Min(x, x+sx*0.02), c.Y - h.Y, c.Z - h.Z}, V3{math.Max(x, x+sx*0.02), c.Y + h.Y + 0.02, c.Z + h.Z}, shade(dentColor(cd, cd.BodyColor()), 0.8*k))
	}
}

// drawMuscleFront — морда «Грозы»: решётка во всю ширину и четыре круглые фары.
func drawMuscleFront(cd *CarData) {
	chrome := color.RGBA{210, 212, 218, 255}
	black := color.RGBA{18, 18, 20, 255}
	frontBody(func() {
		// тёмная полоса во всю ширину (по бокам — за фарами) и хромовые кромки
		drawBoxMM(V3{-0.78, 0.46, 2.025}, V3{-0.30, 0.80, 2.045}, black)
		drawBoxMM(V3{0.30, 0.46, 2.025}, V3{0.78, 0.80, 2.045}, black)
		drawBoxMM(V3{-0.79, 0.45, 2.03}, V3{0.79, 0.47, 2.06}, chrome)
		drawBoxMM(V3{-0.79, 0.79, 2.03}, V3{0.79, 0.81, 2.06}, chrome)
	})
	frontGroup(cd, "grille", func() {
		drawBoxMM(V3{-0.30, 0.47, 2.025}, V3{0.30, 0.79, 2.045}, black)
		for i := 0; i < 7; i++ {
			y := 0.50 + float64(i)*0.04
			drawBoxMM(V3{-0.22, y, 2.04}, V3{0.22, y + 0.008, 2.05}, color.RGBA{60, 60, 64, 255})
		}
	}, nil)
	for _, sx := range []float64{1, -1} {
		frontLamp(cd, sx, func() {
			for _, xx := range []float64{0.62, 0.40} {
				x := sx * xx
				drawCyl(V3{x, 0.635, 2.05}, 'z', 0.085, 0.02, chrome, 16)
				extra := 0.0
				if xx < 0.5 {
					extra = 0.1 // внутренние фары бьются чуть позже наружных
				}
				drawRoundLight(cd, V3{x, 0.635, 2.06}, 0.07, 0.02, color.RGBA{250, 246, 215, 255}, 16, lightState(cd, sx, false, extra))
			}
		}, func() {
			for _, xx := range []float64{0.62, 0.40} {
				drawCyl(V3{sx * xx, 0.635, 2.047}, 'z', 0.085, 0.006, cSocket, 16)
			}
		})
	}
}

// drawMuscleRear — фонари полосой во всю ширину (левая и правая половины бьются отдельно).
func drawMuscleRear(cd *CarData) {
	red := color.RGBA{170, 25, 22, 255}
	drawTailLight(cd, V3{0, 0.66, -2.065}, V3{0.74, 0.78, -2.04}, red, lightState(cd, 1, true, 0))
	drawTailLight(cd, V3{-0.74, 0.66, -2.065}, V3{0, 0.78, -2.04}, red, lightState(cd, -1, true, 0))
	drawBoxMM(V3{-0.76, 0.65, -2.07}, V3{0.76, 0.66, -2.04}, color.RGBA{210, 212, 218, 255})
}

// metallicColors — «крутые металлики» для «Грозы».
var metallicColors = [][3]uint8{
	{150, 20, 30}, {20, 60, 140}, {15, 110, 70}, {120, 125, 135}, {200, 120, 20}, {80, 20, 110}, {20, 20, 24}, {170, 150, 60},
}

var _ = rl.PopMatrix

// curSteer — угол поворота руля текущей машины (у стоящих машин — 0).
var curSteer float64

// drawSteeringWheel — руль: наклонённый обод, три спицы, ступица с сигналом и колонка.
func drawSteeringWheel(c V3, r float64, col color.RGBA) {
	if lodHi {
		drawSteeringWheelHi(c, r, col)
		return
	}
	const tilt = 22.0 // верх руля наклонён вперёд, к лобовому стеклу
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	mRotate(tilt, 1, 0, 0)
	mRotate(float32(curSteer*180/math.Pi), 0, 0, 1)
	rim := shade(col, 1.15)
	const n = 32
	for i := 0; i < n; i++ {
		a0 := float64(i) / n * 2 * math.Pi
		a1 := float64(i+1) / n * 2 * math.Pi
		p0 := V3{math.Cos(a0) * r, math.Sin(a0) * r, 0}
		p1 := V3{math.Cos(a1) * r, math.Sin(a1) * r, 0}
		cylEx(rv(p0), rv(p1), 0.019, 0.019, 8, rim)
		sphere(rv(p0), 0.019, rim)
	}
	// метка «12 часов» — видно, насколько повёрнут руль
	sphere(rv(V3{0, r, 0}), 0.024, color.RGBA{200, 60, 40, 255})
	// спицы: влево, вправо и вниз
	spoke := color.RGBA{70, 72, 78, 255}
	for _, a := range []float64{0, math.Pi, 1.5 * math.Pi} {
		e := V3{math.Cos(a) * r * 0.95, math.Sin(a) * r * 0.95, 0}
		cylEx(rv(V3{math.Cos(a) * 0.04, math.Sin(a) * 0.04, 0.02}), rv(e), 0.016, 0.011, 6, spoke)
	}
	// ступица с кнопкой сигнала
	drawCyl(V3{0, 0, 0.02}, 'z', 0.055, 0.05, cDark, 16)
	drawCyl(V3{0, 0, -0.008}, 'z', 0.045, 0.012, color.RGBA{30, 30, 32, 255}, 16)
	// колонка — вдоль оси руля вперёд-вниз, под торпедо
	cylEx(rv(V3{0, 0, 0.04}), rv(V3{0, 0, 0.34}), 0.022, 0.026, 10, cDark)
	cylEx(rv(V3{0, 0, 0.12}), rv(V3{0, 0, 0.22}), 0.04, 0.045, 10, color.RGBA{40, 40, 44, 255}) // кожух
	mPop()
}

// drawBusInterior — окна салона и разложенное в кровать заднее сиденье микроавтобуса.
func drawBusInterior() {
	win := color.RGBA{38, 52, 62, 255}
	for _, sx := range []float64{1, -1} {
		for _, z := range [][2]float64{{-0.55, -0.15}, {-1.15, -0.65}, {-1.85, -1.25}} {
			x0, x1 := sx*0.811, sx*0.814
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			drawBoxMM(V3{x0, 1.0, z[0]}, V3{x1, 1.65, z[1]}, win)
		}
	}
	// спальное место: основание, матрас, подушка, одеяло
	drawBoxMM(V3{-0.74, 0.68, -1.25}, V3{0.74, 0.86, -0.58}, color.RGBA{60, 55, 50, 255})
	drawBoxMM(V3{-0.72, 0.86, -1.23}, V3{0.72, 0.96, -0.60}, color.RGBA{120, 140, 170, 255})
	drawBoxMM(V3{-0.55, 0.96, -0.78}, V3{0.55, 1.04, -0.62}, color.RGBA{235, 235, 228, 255})
	drawBoxMM(V3{-0.70, 0.96, -1.22}, V3{0.70, 0.99, -0.86}, color.RGBA{170, 80, 60, 255})
	// спинка-перегородка за кроватью
	drawBoxMM(V3{-0.74, 0.86, -1.30}, V3{0.74, 1.45, -1.25}, color.RGBA{90, 70, 55, 255})
}

// busBedBox — где в микроавтобусе спальное место (координаты машины).
var busBedC, busBedH = V3{0, 0.9, -0.92}, V3{0.74, 0.2, 0.36}
