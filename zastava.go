package main

import (
	"image/color"
	"math"
	"math/rand"
)

// Машины Сербии: «Застава» — «Юго 45» (трёхдверный хэтчбек) и «101 Стоядин»
// (пятидверный), и «Фольксваген Пассат» B5 — седан и универсал.
// Модель — внешность поверх кузова: у «Юго» кузов hatch, у «Стоядина» hatch5,
// у «Пассата» — sedan4 или wagon (вся механика у них общая).

func hatchBody(body string) bool { return body == "hatch" || body == "hatch5" }

type carModel struct {
	model, body string
	name        string
	price       int
	keep        float64
}

var (
	serbianMarket = []carModel{
		{"yugo", "hatch", "Застава Юго 45 — живая классика", 900, 0.88},
		{"yugo", "hatch", "Застава Юго 45 — гнилые пороги, зато едет", 450, 0.62},
		{"z101", "hatch5", "Застава 101 «Стоядин» — рабочая лошадка", 800, 0.84},
		{"z101", "hatch5", "Застава 101 «Стоядин» — от деда, гаражное хранение", 1200, 0.95},
		{"passat", "sedan4", "Фольксваген Пассат B5 — пригнан из Германии", 2600, 0.93},
		{"passat", "wagon", "Фольксваген Пассат B5 универсал — семейный", 2400, 0.9},
	}
	serbianAbandoned = []carModel{
		{"yugo", "hatch", "Брошенный «Юго» — без номеров", 0, 0},
		{"z101", "hatch5", "Брошенный «Стоядин» — весь в ржавчине", 0, 0},
		{"passat", "sedan4", "Брошенный «Пассат» — растащили на запчасти", 0, 0},
		{ficaModel, "sedan", "Брошенная «Фича» — мотор сзади, если он ещё там", 0, 0},
	}
	zastavaColors = [][3]uint8{{196, 40, 36}, {236, 234, 226}, {40, 80, 156}, {218, 180, 46}, {60, 116, 70}, {120, 30, 30}, {168, 168, 158}, {230, 120, 40}}
	passatColors  = [][3]uint8{{160, 164, 172}, {26, 26, 30}, {32, 50, 92}, {96, 22, 32}, {52, 72, 62}, {204, 204, 200}, {120, 124, 132}}
)

// modelColor — типичный цвет: «Застава» — простая эмаль, «Пассат» — металлик.
func modelColor(rng *rand.Rand, model string) ([3]uint8, bool) {
	if model == "passat" {
		return passatColors[rng.Intn(len(passatColors))], true
	}
	return zastavaColors[rng.Intn(len(zastavaColors))], false
}

// makeModel — машина нужной модели (как с рынка: что-то снято, что-то изношено).
func makeModel(rng *rand.Rand, m carModel, engine bool, keep float64) *CarData {
	col, metal := modelColor(rng, m.model)
	price := m.price
	if price > 0 {
		price += rng.Intn(price/3 + 1)
	}
	cd := makeWreck(rng, m.body, m.name, col, price, engine, keep)
	cd.Model, cd.Metal = m.model, metal
	return cd
}

// ensureSerbianCars — в старых сохранениях на авторынок привозят «Юго» и «Пассат».
func (gm *Game) ensureSerbianCars() {
	s := gm.st
	if s.SerbiaSeen {
		return
	}
	s.SerbiaSeen = true
	rng := rand.New(rand.NewSource(rand.Int63()))
	for _, m := range []carModel{serbianMarket[0], serbianMarket[4]} {
		cd := makeModel(rng, m, true, m.keep)
		ensureRope(cd)
		spot := gm.freeMarketSpot()
		if spot < 0 {
			// мест нет — продавец увозит самую дешёвую машину
			cheap := -1
			for i, c := range s.Market {
				if c.Model == "" && (cheap < 0 || c.Price < s.Market[cheap].Price) {
					cheap = i
				}
			}
			if cheap < 0 {
				continue
			}
			sp := [3]float64{s.Market[cheap].CarX, s.Market[cheap].CarZ, s.Market[cheap].CarH}
			s.Market = append(s.Market[:cheap], s.Market[cheap+1:]...)
			cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
		} else {
			sp := gm.world.MarketSpots[spot]
			cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
		}
		s.Market = append(s.Market, cd)
	}
}

func (gm *Game) freeMarketSpot() int {
	for i, sp := range gm.world.MarketSpots {
		busy := false
		for _, c := range gm.st.Market {
			if math.Hypot(c.CarX-sp[0], c.CarZ-sp[1]) < 2.5 {
				busy = true
			}
		}
		if !busy {
			return i
		}
	}
	return -1
}

// ---------- внешность ----------

// boxLightFront — прямоугольная фара (смотрит вперёд): тот же фонарь-коробка, зеркально.
func boxLightFront(cd *CarData, min, max V3, lens color.RGBA, state int) {
	mPush()
	mScale(1, 1, -1)
	drawTailLight(cd, V3{min.X, min.Y, -max.Z}, V3{max.X, max.Y, -min.Z}, lens, state)
	mPop()
}

// drawModelFront — морда «Юго», «Стоядина» или «Пассата» (вместе со смятой при ударе частью).
func drawModelFront(cd *CarData) {
	chrome := color.RGBA{208, 210, 216, 255}
	black := color.RGBA{24, 24, 26, 255}
	lens := color.RGBA{238, 238, 228, 255}
	grille := func(f func()) { frontGroup(cd, "grille", f, nil) }
	span := func(sx, a, b float64) (float64, float64) {
		x0, x1 := sx*a, sx*b
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		return x0, x1
	}
	switch cd.Model {
	case pinewoodModel:
		drawPinewoodFront(cd)
	case ficaModel:
		drawFicaFront(cd)
	case "yugo":
		grille(func() {
			drawBoxMM(V3{-0.36, 0.58, 2.03}, V3{0.36, 0.75, 2.046}, black)
			for i := 0; i < 3; i++ {
				y := 0.61 + 0.045*float64(i)
				drawBoxMM(V3{-0.33, y, 2.046}, V3{0.33, y + 0.014, 2.052}, color.RGBA{60, 60, 64, 255})
			}
			drawBoxMM(V3{-0.05, 0.64, 2.052}, V3{0.05, 0.695, 2.058}, chrome) // значок «Заставы»
		})
		for _, sx := range []float64{1, -1} {
			x0, x1 := span(sx, 0.39, 0.70)
			frontLamp(cd, sx, func() {
				boxLightFront(cd, V3{x0, 0.6, 2.02}, V3{x1, 0.75, 2.05}, lens, lightState(cd, sx, false, 0))
			}, func() { socketBox(V3{x0, 0.6, 0}, V3{x1, 0.75, 0}) })
		}
	case "z101":
		grille(func() {
			drawBoxMM(V3{-0.4, 0.6, 2.03}, V3{0.4, 0.74, 2.046}, chrome)
			drawBoxMM(V3{-0.37, 0.615, 2.046}, V3{0.37, 0.725, 2.05}, black)
			for i := 0; i < 4; i++ {
				y := 0.625 + 0.026*float64(i)
				drawBoxMM(V3{-0.36, y, 2.05}, V3{0.36, y + 0.008, 2.054}, chrome)
			}
		})
		for _, sx := range []float64{1, -1} {
			x0, x1 := span(sx, 0.43, 0.71)
			frontLamp(cd, sx, func() {
				drawBoxMM(V3{x0 - 0.015, 0.605, 2.025}, V3{x1 + 0.015, 0.745, 2.045}, chrome)
				boxLightFront(cd, V3{x0, 0.62, 2.03}, V3{x1, 0.73, 2.055}, lens, lightState(cd, sx, false, 0))
			}, func() { socketBox(V3{x0 - 0.015, 0.605, 0}, V3{x1 + 0.015, 0.745, 0}) })
		}
	case "passat":
		// небольшая решётка в хромовой рамке и круглый значок посередине
		grille(func() {
			drawBoxMM(V3{-0.3, 0.6, 2.03}, V3{0.3, 0.73, 2.046}, chrome)
			drawBoxMM(V3{-0.27, 0.615, 2.046}, V3{0.27, 0.715, 2.05}, black)
			for i := 0; i < 3; i++ {
				y := 0.63 + 0.03*float64(i)
				drawBoxMM(V3{-0.26, y, 2.05}, V3{0.26, y + 0.01, 2.053}, color.RGBA{70, 72, 76, 255})
			}
			drawCyl(V3{0, 0.665, 2.056}, 'z', 0.055, 0.012, chrome, 16)
			drawCyl(V3{0, 0.665, 2.06}, 'z', 0.04, 0.006, color.RGBA{30, 50, 110, 255}, 16)
		})
		for _, sx := range []float64{1, -1} {
			x0, x1 := span(sx, 0.34, 0.75)
			frontLamp(cd, sx, func() {
				boxLightFront(cd, V3{x0, 0.61, 2.02}, V3{x1, 0.75, 2.05}, lens, lightState(cd, sx, false, 0))
			}, func() { socketBox(V3{x0, 0.61, 0}, V3{x1, 0.75, 0}) })
			// поворотник внизу
			frontBody(func() {
				drawBoxMM(V3{x0 + 0.05, 0.47, 2.03}, V3{x1 - 0.12, 0.52, 2.045}, color.RGBA{240, 170, 60, 255})
			})
		}
	}
}

// modelTailLight — задние фонари по модели (для кузовов, где фонари на самом кузове).
func modelTailLight(cd *CarData, sx float64) {
	red := color.RGBA{150, 30, 25, 255}
	st := lightState(cd, sx, true, 0)
	switch cd.Model {
	case "passat":
		x0, x1 := sx*0.36, sx*0.75
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		drawTailLight(cd, V3{x0, 0.68, -2.06}, V3{x1, 0.8, -2.03}, red, st)
		return
	}
	drawTailLight(cd, V3{sx*0.62 - 0.1, 0.66, -2.06}, V3{sx*0.62 + 0.1, 0.76, -2.03}, red, st)
}

// drawHatchDoor — пятая дверь хэтчбека: наклонное стекло в рамке, внизу — фонари и ручка.
// Рисуется в позе двери (на петлях у края крыши).
// hatchAt — точка наклонной части пятой двери: x — поперёк, t — от края крыши (0) вниз (1).
func hatchAt(x, t float64) V3 {
	const top, bot, zt, zb = 1.30, 0.86, -1.55, -2.02
	return V3{x, top + (bot-top)*t, zt + (zb-zt)*t}
}

// hatchGlassOut — стекло пятой двери стоит чуть снаружи рамки.
var hatchGlassOut = V3{0, 0.73, -0.68}.Mul(0.006)

func drawHatchDoor(cd *CarData) {
	body := grimeTint(cd, dentColor(cd, cd.BodyColor()), false)
	at := hatchAt
	// рамка; стекло в ней — деталь (glass.go), рисуется вместе со всеми стёклами
	quad(at(-0.78, 0), at(0.78, 0), at(0.78, 0.1), at(-0.78, 0.1), body)
	quad(at(-0.78, 0.86), at(0.78, 0.86), at(0.78, 1), at(-0.78, 1), body)
	quad(at(-0.78, 0.1), at(-0.66, 0.1), at(-0.66, 0.86), at(-0.78, 0.86), body)
	quad(at(0.66, 0.1), at(0.78, 0.1), at(0.78, 0.86), at(0.66, 0.86), body)
	// низ двери: вертикальная панель с фонарями и ручкой
	paintBox(cd, V3{-0.78, 0.62, -2.06}, V3{0.78, 0.86, -2.02}, 1)
	red := color.RGBA{150, 30, 25, 255}
	for _, sx := range []float64{1, -1} {
		x0, x1 := sx*0.5, sx*0.76
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		drawTailLight(cd, V3{x0, 0.66, -2.08}, V3{x1, 0.82, -2.055}, red, lightState(cd, sx, true, 0))
	}
	drawBox(V3{0, 0.74, -2.07}, V3{0.26, 0.03, 0.02}, cAlu)
}
