package main

import (
	"image/color"
	"math"
	"math/rand"
)

// «Застава 750» — «Фича»: маленькая двухдверка с мотором СЗАДИ.
// Механика у неё та же, что у всех, но силовой агрегат стоит в корме: двигатель
// развёрнут маховиком вперёд, коробка — под задним диваном, к колёсам идут полуоси
// (качающиеся «чулки» вместо цельного моста), радиатор и аккумулятор — у мотора.
// Спереди под капотом — бак и маленький багажник. Крышка багажника сзади — это
// крышка моторного отсека.

const ficaModel = "fica"

func rearEngine(cd *CarData) bool { return cd != nil && cd.Model == ficaModel }

// ficaBay — куда переезжает моторный отсек: поворот на 180° вокруг центра машины,
// чуть назад и ниже (под крышку моторного отсека).
var ficaBay = Pose{P: V3{0, -0.075, -0.06}, A: math.Pi}

// bayFor — поза моторного отсека в координатах машины (у обычных — на месте).
func bayFor(cd *CarData) Pose {
	if rearEngine(cd) {
		return ficaBay
	}
	return Pose{}
}

// engineInCarFor — где двигатель стоит в машине.
func engineInCarFor(cd *CarData) Pose { return bayFor(cd).Then(engineInCar) }

// ficaBayParts — детали моторного отсека, которые едут назад вместе с двигателем.
var ficaBayParts = map[string]bool{"radiator": true, "battery": true, "rad_hoses": true, "wiring": true}

// ficaSpot — новое место детали «Фичи» (в координатах машины): центр, полуразмеры
// для прицела (0 — как у детали) и болты (если деталь другой формы).
type ficaSpot struct {
	C, H  V3
	Bolts []BoltPos
}

var ficaSpots = map[string]ficaSpot{
	"fuel_tank": {C: V3{0, 0.56, 1.50}}, // под передним капотом
	"muffler":   {C: V3{-0.40, 0.24, -1.62}},
	// приёмная труба — короткая: от коллектора под мотором к глушителю
	"exhaust_pipe": {C: V3{-0.325, 0.32, -1.22}, H: V3{0.10, 0.16, 0.16}, Bolts: []BoltPos{
		{V3{-0.25, 0.47, -1.09}, V3{0, 1, 0}}, {V3{-0.40, 0.24, -1.355}, V3{-1, 0, 0}}}},
	// вместо кардана — две полуоси от коробки к качающимся «чулкам»
	"driveshaft": {C: V3{0, 0.29, -1.055}, H: V3{0.27, 0.05, 0.15}, Bolts: []BoltPos{
		{V3{0.17, 0.26, -0.93}, V3{0, -1, 0}}, {V3{-0.17, 0.26, -0.93}, V3{0, -1, 0}},
		{V3{0.24, 0.26, -1.18}, V3{0, -1, 0}}, {V3{-0.24, 0.26, -1.18}, V3{0, -1, 0}}}},
	// топливный шланг — от бака спереди под днищем назад, к бензонасосу
	"fuel_line": {C: V3{-0.245, 0.31, -0.185}, H: V3{0.07, 0.15, 1.46}, Bolts: []BoltPos{
		{V3{-0.30, 0.45, 1.27}, V3{0, 0, 1}}, {V3{-0.21, 0.40, -1.53}, V3{0, 0, -1}}}},
}

// ficaShaped — детали другой формы (своя модель): по ним рисуется только подробная модель.
func ficaShaped(id string) bool {
	switch id {
	case "exhaust_pipe", "driveshaft", "fuel_line", "rear_axle":
		return true
	}
	return false
}

// ficaPose — поза, в которой рисуется деталь «Фичи» (p — поза кузова).
func ficaPose(d *PartDef, p Pose) Pose {
	if ficaBayParts[d.ID] {
		return p.Then(ficaBay)
	}
	if sp, ok := ficaSpots[d.ID]; ok {
		return p.Then(Pose{P: sp.C.Sub(d.C)})
	}
	return p
}

// partHalfFor — полуразмеры детали для прицела.
func partHalfFor(cd *CarData, d *PartDef) V3 {
	if rearEngine(cd) {
		if sp, ok := ficaSpots[d.ID]; ok && sp.H != (V3{}) {
			return sp.H
		}
	}
	return d.S.Half()
}

// boltsFor — болты детали в её позе (у «Фичи» некоторые детали другой формы).
func boltsFor(cd *CarData, d *PartDef) []BoltPos {
	if rearEngine(cd) {
		if sp, ok := ficaSpots[d.ID]; ok && sp.Bolts != nil {
			off := sp.C.Sub(d.C) // поза детали сдвинута на off
			out := make([]BoltPos, len(sp.Bolts))
			for i, b := range sp.Bolts {
				out[i] = BoltPos{b.P.Sub(off), b.N}
			}
			return out
		}
	}
	return d.BoltList()
}

// ficaUnderLid — деталь под закрытой крышкой моторного отсека.
func ficaUnderLid(cd *CarData, d *PartDef) bool {
	if cd.TrunkOpen > 0.03 || d.ID == "supercharger" || d.ID == "whirlwind" {
		return false
	}
	return d.View == ViewEngine || ficaBayParts[d.ID]
}

// ficaFrunkFloor — пол переднего багажника (коврик на баке).
const ficaFrunkFloor = 0.70

// ficaStowFront — вещи, что лежали «в багажнике» сзади (там у «Фичи» мотор), — в передний багажник.
func ficaStowFront(c *CarData) {
	if !rearEngine(c) {
		return
	}
	for _, it := range c.Items {
		if it.Car && it.P.Z < -0.9 {
			it.P = V3{clamp(it.P.X, -0.35, 0.35), ficaFrunkFloor + math.Max(0.02, it.P.Y-trunkFloorY), 1.47}
		}
	}
}

// ---------- рынок ----------

var ficaMarket = []carModel{
	{ficaModel, "sedan", "Застава 750 «Фича» — мотор сзади, багажник спереди", 550, 0.86},
	{ficaModel, "sedan", "Застава 750 «Фича» — дедова, стояла в сарае", 380, 0.66},
}

// ensureFica — в старые сохранения на рынок привозят «Фичу».
func (gm *Game) ensureFica() {
	s := gm.st
	if s.FicaSeen {
		return
	}
	s.FicaSeen = true
	rng := rand.New(rand.NewSource(rand.Int63()))
	m := ficaMarket[0]
	cd := makeModel(rng, m, true, m.keep)
	ensureRope(cd)
	spot := gm.freeMarketSpot()
	if spot < 0 {
		// мест нет — продавец увозит самую дешёвую машину без модели
		cheap := -1
		for i, c := range s.Market {
			if c.Model == "" && (cheap < 0 || c.Price < s.Market[cheap].Price) {
				cheap = i
			}
		}
		if cheap < 0 {
			return
		}
		cd.CarX, cd.CarZ, cd.CarH = s.Market[cheap].CarX, s.Market[cheap].CarZ, s.Market[cheap].CarH
		s.Market = append(s.Market[:cheap], s.Market[cheap+1:]...)
	} else {
		sp := gm.world.MarketSpots[spot]
		cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	}
	s.Market = append(s.Market, cd)
}

// ---------- кузов ----------

var ficaChrome = color.RGBA{212, 214, 220, 255}

// drawFicaFront — морда без решётки (радиатора спереди нет): гладкий нос, хромовые
// «усы» со значком, круглые фары в ободках и поворотники под ними.
func drawFicaFront(cd *CarData) {
	withChrome := func(f func()) { withMat(matChrome, frontWear(cd, 0.8), f) }
	lens := color.RGBA{238, 238, 228, 255}
	amber := color.RGBA{240, 170, 60, 255}
	frontBody(func() {
		paintBox(cd, V3{-0.36, 0.45, 2.0}, V3{0.36, 0.78, 2.03}, 1) // нос закрыт — воздух берут сзади
	})
	frontGroup(cd, "grille", func() {
		// «усы»: две хромовые планки от значка к фарам
		withChrome(func() {
			for _, sx := range []float64{1, -1} {
				for i, y := range []float64{0.60, 0.575} {
					l := 0.30 - 0.06*float64(i)
					a, b := sx*0.07, sx*(0.07+l)
					if a > b {
						a, b = b, a
					}
					rboxMM(V3{a, y, 2.04}, V3{b, y + 0.014, 2.056}, 0.005, ficaChrome)
				}
			}
			lathe(V3{0, 0.60, 2.045}, 'z', [][2]float64{{0.06, 0}, {0.058, 0.008}, {0.05, 0.012}, {0, 0.014}}, 20, ficaChrome)
		})
		withMat(matPaint, 0, func() {
			drawCyl(V3{0, 0.60, 2.06}, 'z', 0.042, 0.004, color.RGBA{170, 30, 30, 255}, 18) // значок
		})
	}, nil)
	for _, sx := range []float64{1, -1} {
		c := V3{sx * 0.56, 0.665, 2.035}
		frontLamp(cd, sx, func() {
			withChrome(func() {
				lathe(c, 'z', [][2]float64{{0.07, -0.01}, {0.1, -0.005}, {0.104, 0.01}, {0.098, 0.022}, {0.084, 0.026}}, 24, ficaChrome)
			})
			withMat(matLamp, 0, func() {
				drawRoundLight(cd, c.Add(V3{0, 0, 0.014}), 0.083, 0.03, lens, 20, lightState(cd, sx, false, 0))
			})
		}, func() { socketRound(c, 0.1) })
		frontBody(func() {
			withMat(matLamp, 0, func() {
				drawRoundLight(cd, V3{sx * 0.56, 0.49, 2.04}, 0.035, 0.012, amber, 14, lightState(cd, sx, false, 0))
			})
		})
	}
}

// drawFicaRear — корма: жалюзи моторного отсека в задней панели (за ними радиатор)
// и маленькие круглые фонари.
func drawFicaRear(cd *CarData) {
	withChrome := func(f func()) { withMat(matChrome, cd.Rust*0.8, f) }
	slat := color.RGBA{30, 30, 32, 255}
	withMat(matPaint, cd.Rust, func() {
		rboxMM(V3{-0.40, 0.46, -2.052}, V3{0.40, 0.78, -2.035}, 0.02, shade(dentColor(cd, cd.BodyColor()), 0.9))
	})
	for i := 0; i < 7; i++ {
		y := 0.48 + 0.042*float64(i)
		rboxMM(V3{-0.36, y, -2.062}, V3{0.36, y + 0.02, -2.045}, 0.006, slat)
	}
	withChrome(func() { rboxMM(V3{-0.12, 0.81, -2.06}, V3{0.12, 0.83, -2.035}, 0.008, ficaChrome) })
}

func ficaTailLight(cd *CarData, sx float64) {
	withChrome := func(f func()) { withMat(matChrome, cd.Rust*0.8, f) }
	red := color.RGBA{150, 30, 25, 255}
	c := V3{sx * 0.62, 0.72, -2.04}
	withChrome(func() {
		lathe(c, 'z', [][2]float64{{0.05, 0.01}, {0.072, 0.004}, {0.075, -0.008}, {0.066, -0.016}}, 20, ficaChrome)
	})
	mPush()
	mScale(1, 1, -1) // фонарь смотрит назад
	withMat(matLamp, 0, func() {
		drawRoundLight(cd, V3{c.X, c.Y, -c.Z + 0.008}, 0.058, 0.02, red, 18, lightState(cd, sx, true, 0))
	})
	mPop()
}

// drawFicaLid — крышка моторного отсека (в позе крышки багажника): жалюзи и замок.
func drawFicaLid(cd *CarData) {
	paintBoxC(cd, trunkC, trunkH.Mul(2), 1)
	slat := color.RGBA{28, 28, 30, 255}
	for i := 0; i < 6; i++ {
		z := -1.36 - 0.06*float64(i)
		for _, sx := range []float64{1, -1} {
			a, b := sx*0.12, sx*0.52
			if a > b {
				a, b = b, a
			}
			rboxMM(V3{a, 0.858, z - 0.016}, V3{b, 0.868, z + 0.016}, 0.004, slat)
		}
	}
	withMat(matChrome, cd.Rust*0.8, func() { rboxMM(V3{-0.09, 0.84, -2.02}, V3{0.09, 0.87, -1.98}, 0.008, ficaChrome) })
}

// drawFicaBay — несущие части: сзади — опоры мотора, подрамник, рамка радиатора, полка
// аккумулятора, задняя стенка салона; спереди остаются чашки стоек, кронштейны рейки и
// поддон багажника над баком.
func drawFicaBay(cd *CarData) {
	frame := color.RGBA{36, 36, 38, 255}
	apron := shade(dentColor(cd, cd.LowerColor()), 0.55)
	for _, sx := range []float64{1, -1} {
		mm := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA) {
			a, b := sx*x0, sx*x1
			if a > b {
				a, b = b, a
			}
			drawBoxMM(V3{a, y0, z0}, V3{b, y1, z1}, c)
		}
		mm(0.48, 0.16, 0.75, 0.56, 0.22, 1.96, frame) // лонжерон
		mm(0.53, 0.76, 1.18, 0.67, 0.79, 1.32, apron) // чашка стойки
		mm(0.67, 0.74, 1.21, 0.79, 0.79, 1.29, apron)
		mm(0.38, 0.22, 1.69, 0.42, 0.33, 1.75, frame) // кронштейн рулевой рейки
		mm(0.74, 0.30, 0.77, 0.78, 0.80, 0.92, apron)
	}
	drawBoxMM(V3{-0.56, 0.22, 1.69}, V3{0.56, 0.24, 1.75}, frame)
	drawBoxMM(V3{0.39, 0.64, 0.77}, V3{0.51, 0.67, 0.80}, frame)
	withMat(matRubber, cd.Rust, func() {
		rboxMM(V3{-0.50, 0.685, 1.22}, V3{0.50, 0.70, 1.76}, 0.006, color.RGBA{44, 42, 46, 255}) // коврик багажника на баке
	})
	// корма: всё в позе моторного отсека (повёрнуто вместе с мотором)
	pushPose(ficaBay)
	for _, sx := range []float64{1, -1} {
		mm := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA) {
			a, b := sx*x0, sx*x1
			if a > b {
				a, b = b, a
			}
			drawBoxMM(V3{a, y0, z0}, V3{b, y1, z1}, c)
		}
		mm(0.48, 0.20, 0.86, 0.56, 0.26, 1.96, frame)  // лонжерон под моторным отсеком
		mm(0.22, 0.20, 1.30, 0.26, 0.365, 1.38, frame) // опора двигателя
		mm(0.40, 0.35, 1.84, 0.44, 0.80, 1.90, frame)  // стойка рамки радиатора
	}
	drawBoxMM(V3{-0.56, 0.15, 1.30}, V3{0.56, 0.20, 1.42}, frame) // подрамник
	drawBoxMM(V3{-0.78, 0.30, 1.84}, V3{0.78, 0.35, 1.96}, frame)
	drawBoxMM(V3{-0.78, 0.80, 1.86}, V3{0.78, 0.835, 1.93}, frame)
	drawBoxMM(V3{-0.66, 0.43, 1.47}, V3{-0.44, 0.46, 1.66}, frame) // полка аккумулятора
	drawBoxMM(V3{-0.54, 0.26, 1.54}, V3{-0.50, 0.43, 1.58}, frame)
	mPop()
	// задняя стенка салона (за ней мотор) и кожух коробки под задним диваном
	paintBox(cd, V3{-0.78, 0.48, -1.05}, V3{0.78, 0.86, -1.035}, 0.8)
	drawBoxMM(V3{-0.16, 0.40, -0.72}, V3{0.16, 0.48, -0.50}, frame)
}

// buildFicaPart — модели деталей «Фичи» другой формы (в координатах детали).
func buildFicaPart(d *PartDef, col color.RGBA, sh func(color.RGBA) color.RGBA) bool {
	w := curPartWear
	M := func(m int, f func()) { withMat(m, w, f) }
	c := d.C
	if sp, ok := ficaSpots[d.ID]; ok {
		c = sp.C
	}
	F := func(x, y, z float64) V3 { return V3{x, y, z}.Sub(c) } // из координат машины
	rubber := sh(color.RGBA{30, 30, 32, 255})
	steel := sh(color.RGBA{158, 160, 166, 255})
	darkSteel := sh(color.RGBA{82, 84, 90, 255})
	switch d.ID {
	case "exhaust_pipe":
		M(matRust, func() {
			start := F(-0.25, 0.455, -1.09)
			pts := bez(start, start.Add(V3{0, -0.2, -0.01}), F(-0.29, 0.18, -1.06), F(-0.32, 0.175, -1.15), 10)
			pts = append(pts, bez(F(-0.32, 0.175, -1.15), F(-0.35, 0.17, -1.26), F(-0.40, 0.2, -1.28), F(-0.40, 0.24, -1.36), 8)[1:]...)
			tube(pts, 0.022, 10, col, true)
			scyl(start.Add(V3{0, 0.01, 0}), 'y', 0.04, 0.012, 0.003, shade(col, 0.9), 14) // фланец у коллектора
		})
	case "driveshaft":
		M(matSteel, func() {
			for _, sx := range []float64{1, -1} {
				a, b := F(sx*0.17, 0.29, -0.93), F(sx*0.24, 0.29, -1.18)
				tube([]V3{a, b}, 0.02, 12, col, true)
				for _, p := range []V3{a, b} {
					ax := b.Sub(a).Norm()
					M(matRubber, func() { tube([]V3{p.Sub(ax.Mul(0.04)), p.Add(ax.Mul(0.04))}, 0.034, 12, rubber, true) }) // пыльник ШРУСа
				}
			}
		})
	case "rear_axle":
		// качающиеся «чулки» полуосей: от шарниров у коробки к ступицам
		M(matPaint, func() {
			h := d.S.Half()
			for _, sx := range []float64{1, -1} {
				scyl(V3{sx * (0.24 + h.X - 0.03) / 2, 0, 0}, 'x', 0.034, h.X-0.03-0.24, 0.006, col, 14)
				ellipsoid(V3{sx * 0.24, 0, 0}, 0.05, 0.055, 0.055, shade(col, 0.95))             // шарнир
				scyl(V3{sx * (h.X - 0.03), 0, 0}, 'x', 0.05, 0.012, 0.003, shade(col, 1.05), 18) // фланцы
				rbox(V3{sx * 0.45, 0.04, 0}, V3{0.06, 0.012, 0.09}, 0.005, darkSteel)            // площадки пружин
				rbox(V3{sx * 0.40, -0.01, 0.12}, V3{0.035, 0.03, 0.26}, 0.008, darkSteel)        // продольный рычаг
			}
		})
	case "fuel_line":
		M(matRubber, func() {
			pts := []V3{F(-0.30, 0.45, 1.27), F(-0.30, 0.34, 1.24), F(-0.30, 0.19, 1.12), F(-0.30, 0.19, -0.80),
				F(-0.19, 0.17, -1.0), F(-0.19, 0.17, -1.58), F(-0.20, 0.25, -1.65), F(-0.21, 0.36, -1.62), F(-0.21, 0.40, -1.53)}
			tube(pts, 0.006, 8, col, true)
		})
		M(matSteel, func() {
			for _, z := range []float64{0.8, 0, -0.6} {
				scyl(F(-0.30, 0.205, z), 'z', 0.009, 0.01, 0.002, steel, 8) // скобы
			}
		})
	default:
		return false
	}
	return true
}

// drawFicaPart — деталь другой формы: только подробная модель (коробка по старым
// размерам торчала бы из машины).
func drawFicaPart(d *PartDef, c V3, col color.RGBA) {
	old := lodHi
	lodHi = true
	drawPartHi(d, c, col)
	lodHi = old
}
