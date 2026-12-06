package main

import (
	"image/color"
	"math"
	"math/rand"
)

// «Торвал N 150 4×4» — американский полноразмерный пикап середины восьмидесятых
// (марка выдуманная): короткая кабина, очень длинный кузов, квадратные фары в хроме,
// синий значок-ромб на решётке, деревянные панели по бортам, буквы TORVAL на заднем борту,
// «N 150» и «4X4» на боках. Внутри — старый диван, засаленный винил и деревянная панель.
// Встречается только убитым: ржавчина насквозь, вмятины, грязь, детали на последнем издыхании.

const (
	n150Rear  = -2.60 // корма длинного кузова
	n150Cab   = -0.50 // задняя стенка кабины (кабина одинарная — сразу за диваном)
	n150Shift = n150Rear + 2.05
)

func longBed(cd *CarData) bool { return cd != nil && cd.Model == "n150" }

// rearZ — где у машины корма (задний борт).
func rearZ(cd *CarData) float64 {
	if longBed(cd) {
		return n150Rear
	}
	return -2.05
}

// rearShift — насколько у длинного кузова отодвинуто всё, что сзади (бампер, фаркоп).
func rearShift(cd *CarData) float64 {
	if longBed(cd) {
		return n150Shift
	}
	return 0
}

// cabBackZ — задняя стенка кабины пикапа.
func cabBackZ(cd *CarData) float64 {
	if longBed(cd) {
		return n150Cab
	}
	return -0.50
}

var (
	woodCol   = color.RGBA{132, 84, 48, 255}
	torvalBlu = color.RGBA{30, 70, 170, 255}
	n150Cols  = [][2][3]uint8{
		{{120, 84, 52}, {214, 200, 164}}, // коричневый с бежевым
		{{196, 184, 150}, {}},            // бежевый
		{{40, 62, 112}, {190, 190, 186}}, // тёмно-синий с серебром
		{{146, 34, 30}, {226, 222, 210}}, // красный с белым
		{{70, 92, 66}, {}},               // зелёный
		{{224, 222, 212}, {120, 84, 52}}, // белый с коричневым
	}
	n150Market = []string{
		"Торвал N 150 4×4 '86 — гнилой, но фермерский",
		"Торвал N 150 4×4 '85 — двадцать лет простоял в поле",
		"Торвал N 150 4×4 '87 — дед возил навоз",
	}
)

// makeN150 — «Торвал» всегда в ужасном состоянии.
func makeN150(rng *rand.Rand, name string, price int) *CarData {
	keep := 0.45 + rng.Float64()*0.2
	engine := rng.Float64() < 0.65
	pair := n150Cols[rng.Intn(len(n150Cols))]
	cd := makeWreck(rng, "pickup", name, pair[0], price, engine, keep)
	cd.Model = "n150"
	if pair[1] != ([3]uint8{}) {
		cd.TwoTone, cd.Color2 = true, pair[1]
	}
	cd.Rust, cd.RustInit = 0.75+rng.Float64()*0.25, true
	cd.Grime = 0.55 + rng.Float64()*0.45
	cd.Dent = [4]float64{0.3 + rng.Float64()*0.5, 0.35 + rng.Float64()*0.5, 0.25 + rng.Float64()*0.55, 0.25 + rng.Float64()*0.55}
	for id, ps := range cd.P {
		if ps.In && !isGlass(id) {
			ps.Cond = 0.06 + rng.Float64()*0.34
		}
	}
	// стёкла (что уцелело) — в трещинах: двадцать лет в поле (без лишних бросков кубика)
	for i, id := range glassIDs {
		if ps := cd.P[id]; ps.In {
			ps.Cond = math.Min(ps.Cond, 0.41-0.033*float64(i))
		}
	}
	cd.Oil, cd.Coolant, cd.Brake = rng.Float64()*0.6, 0, rng.Float64()*0.1
	cd.Fuel, cd.Battery = rng.Float64()*2, 0
	cd.Mixture, cd.Timing = 4.5+rng.Float64()*2, 2+rng.Float64()*4
	return cd
}

// ensureN150 — в старых сохранениях на авторынок привозят «Торвал».
func (gm *Game) ensureN150() {
	s := gm.st
	if s.N150Seen {
		return
	}
	s.N150Seen = true
	for _, c := range append(append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...), s.Abandoned...) {
		if longBed(c) {
			return
		}
	}
	rng := rand.New(rand.NewSource(rand.Int63()))
	cd := makeN150(rng, n150Market[rng.Intn(len(n150Market))], 550+rng.Intn(350))
	ensureRope(cd)
	spot := gm.freeMarketSpot()
	if spot < 0 {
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
	gm.addNews("На авторынок привезли «Торвал N 150 4×4» — ржавый американский пикап, дёшево")
}

// migrateRust — у развалюх на рынке и брошенных машин из старых сохранений появляется ржавчина.
func migrateRust(cd *CarData) {
	if cd.RustInit {
		return
	}
	cd.RustInit = true
	sum, n := 0.0, 0.0
	for _, id := range []string{"fender_fl", "fender_fr", "hood", "bumper_f", "bumper_r"} {
		if ps := cd.P[id]; ps != nil && ps.In {
			sum += ps.Cond
			n++
		}
	}
	avg := 0.5
	if n > 0 {
		avg = sum / n
	}
	cd.Rust = clamp((0.7-avg)*1.3, 0, 0.6) // ржавеют только по-настоящему убитые
}

// ---------- отрисовка ----------

// woodBand — деревянная панель (плёнка «под дерево» в хромовой окантовке) на боку: x — наружная плоскость.
// Дерево не ржавеет — wear только выцветание и облезлость.
func woodBand(cd *CarData, wear, x, sx, y0, y1, z0, z1 float64) {
	out := sx * 0.006
	withMat(matWood, wear, func() {
		rboxMM(V3{math.Min(x, x+out), y0, z0}, V3{math.Max(x, x+out), y1, z1}, 0.002, woodCol)
	})
	withMat(matChrome, wear*0.875, func() { // хромовые окантовки — как сама панель (у зачищенной — чистые)
		ch := color.RGBA{206, 208, 214, 255}
		for _, y := range []float64{y0, y1} {
			xa, xb := x, x+sx*0.01
			rboxMM(V3{math.Min(xa, xb), y - 0.007, z0 - 0.004}, V3{math.Max(xa, xb), y + 0.007, z1 + 0.004}, 0.004, ch)
		}
	})
}

// torvalBadge — синий ромб в хромовой рамке с белой стрелой-горой (значок марки), смотрит по +z.
func torvalBadge(c V3, w, h float64) {
	withMat(matChrome, 0, func() {
		prism(c, 'z', [][2]float64{{w, 0}, {0, h}, {-w, 0}, {0, -h}}, 0.012, color.RGBA{214, 216, 222, 255})
	})
	withMat(matPaint, 0, func() {
		prism(c.Add(V3{0, 0, 0.004}), 'z', [][2]float64{{w * 0.84, 0}, {0, h * 0.8}, {-w * 0.84, 0}, {0, -h * 0.8}}, 0.01, torvalBlu)
		// белая «гора»: две вершины
		prism(c.Add(V3{0, -h * 0.1, 0.008}), 'z', [][2]float64{{-w * 0.55, -h * 0.12}, {-w * 0.18, h * 0.42}, {0, h * 0.12}, {w * 0.2, h * 0.5}, {w * 0.55, -h * 0.12}}, 0.006, color.RGBA{240, 240, 236, 255})
	})
}

// drawN150Front — морда «Торвала»: решётка во всю ширину, квадратные фары в хроме, значок.
func drawN150Front(cd *CarData) {
	chrome := color.RGBA{206, 208, 214, 255}
	black := color.RGBA{20, 20, 22, 255}
	lens := color.RGBA{242, 240, 222, 255}
	amber := color.RGBA{232, 150, 46, 255}
	frontBody(func() {
		withMat(matChrome, cd.Rust*0.7, func() {
			// рамка вокруг решётки и фар (кольцом: без решётки посередине — проём)
			rboxMM(V3{-0.76, 0.455, 2.02}, V3{0.76, 0.48, 2.05}, 0.008, chrome)
			rboxMM(V3{-0.76, 0.785, 2.02}, V3{0.76, 0.81, 2.05}, 0.008, chrome)
			for _, sx := range []float64{1, -1} {
				rboxMM(V3{math.Min(sx*0.73, sx*0.76), 0.455, 2.02}, V3{math.Max(sx*0.73, sx*0.76), 0.81, 2.05}, 0.008, chrome)
			}
		})
		for _, sx := range []float64{1, -1} {
			drawBoxMM(V3{math.Min(sx*0.46, sx*0.73), 0.48, 2.045}, V3{math.Max(sx*0.46, sx*0.73), 0.785, 2.052}, black) // за фарами
		}
	})
	frontGroup(cd, "grille", func() {
		drawBoxMM(V3{-0.46, 0.48, 2.045}, V3{0.46, 0.785, 2.052}, black)
		withMat(matChrome, frontWear(cd, 0.7), func() {
			// решётка: три горизонтальные перекладины и вертикальные рёбра в середине
			for _, y := range []float64{0.545, 0.615, 0.685} {
				rboxMM(V3{-0.44, y - 0.009, 2.048}, V3{0.44, y + 0.009, 2.062}, 0.004, chrome)
			}
			for i := -3; i <= 3; i++ {
				x := float64(i) * 0.125
				rboxMM(V3{x - 0.006, 0.5, 2.048}, V3{x + 0.006, 0.76, 2.058}, 0.003, shade(chrome, 0.9))
			}
		})
		torvalBadge(V3{0, 0.735, 2.066}, 0.07, 0.042)
	}, nil)
	for _, sx := range []float64{1, -1} {
		x0, x1 := sx*0.5, sx*0.71
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		frontLamp(cd, sx, func() {
			withMat(matChrome, frontWear(cd, 0.7), func() {
				rboxMM(V3{x0 - 0.018, 0.585, 2.04}, V3{x1 + 0.018, 0.775, 2.062}, 0.008, chrome) // ободок фары
			})
			withMat(matLamp, 0, func() {
				boxLightFront(cd, V3{x0, 0.6, 2.045}, V3{x1, 0.76, 2.068}, lens, lightState(cd, sx, false, 0))
			})
		}, func() {
			drawBoxMM(V3{x0 - 0.018, 0.585, 2.052}, V3{x1 + 0.018, 0.775, 2.056}, cSocket)
		})
		frontBody(func() {
			withMat(matLamp, 0, func() {
				drawBoxMM(V3{x0 + 0.01, 0.5, 2.045}, V3{x1 - 0.01, 0.56, 2.06}, amber) // габарит-поворотник
			})
		})
	}
}

// drawN150Tail — высокие вертикальные фонари на углах кузова.
func drawN150Tail(cd *CarData, sx float64) {
	x0, x1 := sx*0.665, sx*0.79
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	withMat(matLamp, 0, func() {
		drawTailLight(cd, V3{x0, 0.6, n150Rear - 0.03}, V3{x1, 0.93, n150Rear + 0.002}, color.RGBA{160, 26, 22, 255}, lightState(cd, sx, true, 0))
	})
	withMat(matChrome, cd.Rust*0.7, func() {
		drawBoxMM(V3{x0 - 0.008, 0.59, n150Rear - 0.012}, V3{x1 + 0.006, 0.6, n150Rear + 0.004}, color.RGBA{206, 208, 214, 255})
	})
}

// drawN150Extras — то, чего нет у обычного пикапа: дерево на бортах, надпись «4X4»,
// колёсные арки в кузове, рёбра пола, рама под свесом и запаска под кузовом.
func drawN150Extras(cd *CarData) {
	chrome := color.RGBA{214, 216, 222, 255}
	for _, sx := range []float64{1, -1} {
		a := n150BedWood
		woodBand(cd, cd.Rust*0.8, sx*0.811, sx, a.y0, a.y1, a.z0, a.z1)
		// «4X4» на борту у заднего края
		withMat(matChrome, cd.Rust*0.6, func() {
			size := 0.06
			o := V3{sx * 0.823, 0.74, n150Rear + 0.26}
			if sx > 0 {
				o.Z += textWidth3D("4X4", size)
			}
			drawText3D("4X4", o, V3{0, 0, -sx}, V3{0, 1, 0}, size, 0.004, chrome)
		})
		// колёсные арки внутри кузова
		paintBox(cd, V3{math.Min(sx*0.55, sx*0.78), 0.66, -1.52}, V3{math.Max(sx*0.55, sx*0.78), 0.84, -0.87}, 0.85)
	}
	withMat(matRust, cd.Rust, func() {
		for i := -3; i <= 3; i++ {
			x := float64(i) * 0.2
			drawBoxMM(V3{x - 0.025, 0.66, n150Rear + 0.05}, V3{x + 0.025, 0.675, n150Cab - 0.04}, shade(dentColor(cd, cd.LowerColor()), 0.6)) // рёбра пола
		}
		for _, sx := range []float64{0.42, -0.42} {
			drawBoxMM(V3{sx - 0.04, 0.3, n150Rear + 0.02}, V3{sx + 0.04, 0.44, -1.9}, color.RGBA{38, 36, 34, 255}) // лонжероны рамы
		}
	})
	// запаска под кузовом
	if lodHi {
		drawMesh(partMeshKey{"n150spare", color.RGBA{}, 0, int(clamp(cd.Rust*6, 0, 6)), false, "n150"}, func() {
			withMat(matRubber, cd.Rust, func() {
				lathe(V3{0, 0.36, -2.2}, 'y', [][2]float64{{0.18, -0.08}, {0.25, -0.085}, {0.28, -0.05}, {0.28, 0.05}, {0.25, 0.085}, {0.18, 0.08}}, 28, color.RGBA{34, 34, 36, 255})
			})
			withMat(matRust, cd.Rust, func() {
				lathe(V3{0, 0.36, -2.2}, 'y', [][2]float64{{0.18, -0.06}, {0.18, 0.06}, {0.05, 0.04}, {0, 0.04}}, 20, color.RGBA{100, 70, 50, 255})
			})
		})
	}
}

// drawN150Tailgate — задний борт с выштампованными буквами TORVAL (рисуется в позе борта).
func drawN150Tailgate(cd *CarData) {
	c, h := tailgateFor(cd)
	paintBoxC(cd, c, h.Mul(2), 1)
	withMat(matChrome, cd.Rust*0.7, func() {
		size := 0.13
		w := textWidth3D("TORVAL", size)
		o := V3{w / 2, c.Y - size/2 + 0.01, c.Z - h.Z - 0.002}
		drawText3D("TORVAL", o, V3{-1, 0, 0}, V3{0, 1, 0}, size, 0.008, color.RGBA{214, 216, 222, 255})
		drawBoxMM(V3{-0.16, c.Y + h.Y - 0.05, c.Z - h.Z - 0.02}, V3{0.16, c.Y + h.Y - 0.025, c.Z - h.Z}, color.RGBA{196, 198, 204, 255}) // ручка
	})
}

// tailgateFor — задний борт пикапа: центр и полуразмеры (у «Торвала» уже, между фонарями).
func tailgateFor(cd *CarData) (V3, V3) {
	if longBed(cd) {
		return V3{0, 0.76, n150Rear + 0.02}, V3{0.64, 0.20, 0.025}
	}
	if isUte(cd) {
		return V3{0, 0.71, -2.03}, V3{0.78, 0.15, 0.025} // низкий борт вровень с линией пояса
	}
	return tailgateC, tailgateH
}

// дерево «Торвала» (плёнка в хромовой окантовке): на бортах кузова, на дверях, на крыльях
var (
	n150BedWood    = woodArea{0.66, 0.875, n150Rear + 0.14, n150Cab - 0.06}
	n150DoorWood   = woodArea{0.66, 0.84, -0.27, 0.66}
	n150FenderWood = woodArea{0.66, 0.83, 0.76, 1.97}
)

// drawN150Fender — на переднем крыле: дерево и шильдик «N 150».
func drawN150Fender(cd *CarData, x float64) {
	sx := sign(x)
	a := n150FenderWood
	woodBand(cd, curPartWear, x+sx*0.016, sx, a.y0, a.y1, a.z0, a.z1) // износ — как у самого крыла (зачищенное — как новое)
	withMat(matChrome, curPartWear*0.75, func() {
		size := 0.055
		o := V3{x + sx*0.028, 0.717, 1.88}
		if sx < 0 {
			o.Z -= textWidth3D("N 150", size)
		}
		drawText3D("N 150", o, V3{0, 0, -sx}, V3{0, 1, 0}, size, 0.004, color.RGBA{214, 216, 222, 255})
	})
}

// drawN150Door — деревянная полоса на двери (в позе двери).
func drawN150Door(cd *CarData, s float64) {
	a := n150DoorWood
	woodBand(cd, cd.Rust*0.8, s*0.812, s, a.y0, a.y1, a.z0, a.z1)
}

// drawN150Interior — салон: плоская панель с деревянной вставкой, круглые приборы,
// старое радио, середина дивана, зеркало с ёлочкой-вонючкой, грязный резиновый коврик.
func drawN150Interior(cd *CarData) {
	wear := math.Max(0.75, cd.Rust)
	vinyl := color.RGBA{74, 58, 44, 255}
	withMat(matVinyl, wear, func() {
		rboxMM(V3{-0.76, 0.70, 0.47}, V3{0.76, 0.86, 0.72}, 0.03, vinyl) // торпедо
		rboxMM(V3{-0.76, 0.83, 0.47}, V3{0.76, 0.88, 0.66}, 0.024, shade(vinyl, 0.85))
	})
	withMat(matWood, wear, func() {
		rboxMM(V3{-0.7, 0.735, 0.462}, V3{0.7, 0.79, 0.47}, 0.003, woodCol) // деревянная вставка
	})
	withMat(matPlastic, wear, func() {
		for _, x := range []float64{0.27, 0.45} {
			scyl(V3{x, 0.8, 0.462}, 'z', 0.058, 0.012, 0.004, color.RGBA{20, 20, 20, 255}, 22) // круглые приборы
			torus(V3{x, 0.8, 0.456}, 'z', 0.058, 0.006, 22, 6, color.RGBA{180, 182, 186, 255})
		}
		rboxMM(V3{-0.12, 0.72, 0.455}, V3{0.06, 0.775, 0.47}, 0.006, color.RGBA{40, 38, 36, 255}) // радио
		rboxMM(V3{-0.1, 0.738, 0.452}, V3{0.04, 0.758, 0.456}, 0.002, color.RGBA{190, 150, 70, 255})
		for _, x := range []float64{-0.11, 0.05} {
			scyl(V3{x, 0.747, 0.448}, 'z', 0.011, 0.014, 0.003, color.RGBA{200, 200, 196, 255}, 12)
		}
	})
	withMat(matRubber, wear, func() {
		rboxMM(V3{-0.74, 0.25, -0.38}, V3{0.74, 0.262, 0.7}, 0.004, color.RGBA{44, 40, 36, 255}) // коврик
	})
	withMat(matVinyl, wear, func() {
		// середина дивана — между водительским и пассажирским
		rboxMM(V3{-0.13, 0.36, -0.46}, V3{0.13, 0.49, -0.0}, 0.04, color.RGBA{110, 74, 52, 255})
		rboxMM(V3{-0.13, 0.45, -0.46}, V3{0.13, 0.98, -0.33}, 0.04, color.RGBA{110, 74, 52, 255})
	})
	withMat(matFabric, 1, func() {
		rboxMM(V3{0.12, 0.88, 0.5}, V3{0.3, 0.895, 0.6}, 0.006, color.RGBA{70, 64, 58, 255}) // засаленная тряпка на панели
	})
	withMat(matPlastic, 0.4, func() {
		rboxMM(V3{-0.08, 1.21, 0.27}, V3{0.08, 1.255, 0.29}, 0.008, color.RGBA{30, 30, 32, 255}) // зеркало
	})
	withMat(matPaint, 0.8, func() {
		prism(V3{0, 1.1, 0.285}, 'z', [][2]float64{{-0.03, -0.04}, {0.03, -0.04}, {0, 0.05}}, 0.004, color.RGBA{60, 120, 60, 255}) // ёлочка
	})
}
