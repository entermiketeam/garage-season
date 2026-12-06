package main

import (
	"image/color"
	"math/rand"
)

// «Кондор 350» — легковой пикап начала семидесятых (марка выдуманная): длинный низкий нос
// купе, сдвоенные круглые фары в тёмных рамках, широкая решётка с хромовыми планками,
// короткая кабина, задние стойки которой «парусами» стекают на борта, и неглубокий открытый
// кузов вровень с линией пояса. На заднем борту — буквы CONDOR, фонари — над бампером.

const condorBedTop = 0.86

func isUte(cd *CarData) bool { return cd != nil && cd.Model == "condor" }

// bedTop — верх бортов кузова пикапа (у «Кондора» — вровень с линией пояса).
func bedTop(cd *CarData) float64 {
	if isUte(cd) {
		return condorBedTop
	}
	return 0.95
}

var (
	condorCols   = [][3]uint8{{38, 74, 52}, {196, 92, 30}, {24, 24, 28}, {110, 26, 30}, {214, 206, 180}, {60, 90, 140}, {150, 120, 40}}
	condorMarket = []string{
		"Кондор 350 '72 — легковой пикап, V8 под капотом",
		"Кондор 350 '71 — ржавый, но с характером",
		"Кондор 350 '73 — купе спереди, кузов сзади",
	}
	condorAbandoned = "Брошенный «Кондор 350» — паруса стоек в ржавчине"
)

// makeCondor — «Кондор»: чаще с V8, всегда немного ржавый (хозяева любили, но не красили).
func makeCondor(rng *rand.Rand, name string, price int, keep float64) *CarData {
	col := condorCols[rng.Intn(len(condorCols))]
	cd := makeWreck(rng, "pickup", name, col, price, true, keep)
	cd.Model = "condor"
	cd.Metal = rng.Float64() < 0.6
	if rng.Float64() < 0.65 {
		cd.Engine = "v8"
	}
	cd.Rust, cd.RustInit = 0.2+rng.Float64()*0.45, true
	return cd
}

// ensureCondor — в старых сохранениях на авторынок привозят «Кондор».
func (gm *Game) ensureCondor() {
	s := gm.st
	if s.CondorSeen {
		return
	}
	s.CondorSeen = true
	for _, c := range append(append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...), s.Abandoned...) {
		if isUte(c) {
			return
		}
	}
	rng := rand.New(rand.NewSource(rand.Int63()))
	cd := makeCondor(rng, condorMarket[rng.Intn(len(condorMarket))], 2200+rng.Intn(900), 0.7+rng.Float64()*0.2)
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
	gm.addNews("На авторынок пригнали «Кондор 350» — легковой пикап с длинным носом")
}

// drawCondorFront — морда: широкая решётка с хромовыми планками и значком, сдвоенные круглые фары.
func drawCondorFront(cd *CarData) {
	chrome := color.RGBA{208, 210, 216, 255}
	black := color.RGBA{22, 22, 24, 255}
	lens := color.RGBA{240, 236, 214, 255}
	amber := color.RGBA{236, 156, 50, 255}
	withChrome := func(f func()) { withMat(matChrome, frontWear(cd, 0.8), f) }
	// решётка во всю ширину между фарами, со значком
	frontGroup(cd, "grille", func() {
		withChrome(func() { drawBoxMM(V3{-0.38, 0.5, 2.03}, V3{0.38, 0.75, 2.044}, chrome) })
		drawBoxMM(V3{-0.36, 0.515, 2.044}, V3{0.36, 0.735, 2.049}, black)
		withChrome(func() {
			for i := 0; i < 5; i++ {
				y := 0.535 + float64(i)*0.044
				drawBoxMM(V3{-0.35, y, 2.049}, V3{0.35, y + 0.012, 2.055}, chrome)
			}
			drawBoxMM(V3{-0.006, 0.52, 2.049}, V3{0.006, 0.73, 2.055}, chrome) // вертикальная планка посередине
		})
		// значок: хромовое кольцо, оранжевый круг и серебряные «крылья» кондора
		withChrome(func() { scyl(V3{0, 0.625, 2.06}, 'z', 0.052, 0.012, 0.004, chrome, 20) })
		drawCyl(V3{0, 0.625, 2.064}, 'z', 0.04, 0.006, color.RGBA{214, 96, 30, 255}, 20)
		withChrome(func() {
			for _, sx := range []float64{1, -1} {
				mPush()
				mTranslate(float32(sx*0.03), 0.632, 2.069)
				mRotate(float32(sx*14), 0, 0, 1)
				drawBoxMM(V3{-0.032, -0.006, -0.003}, V3{0.032, 0.006, 0.003}, chrome)
				mPop()
			}
		})
	}, nil)
	// сдвоенные круглые фары в тёмных рамках с хромовым кантом
	for _, sx := range []float64{1, -1} {
		x0, x1 := sx*0.39, sx*0.76
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		frontLamp(cd, sx, func() {
			withChrome(func() { drawBoxMM(V3{x0 - 0.01, 0.56, 2.022}, V3{x1 + 0.01, 0.76, 2.036}, chrome) })
			drawBoxMM(V3{x0, 0.57, 2.036}, V3{x1, 0.75, 2.042}, black)
			for _, xx := range []float64{0.48, 0.67} {
				c := V3{sx * xx, 0.66, 2.046}
				withChrome(func() { scyl(c, 'z', 0.074, 0.016, 0.005, chrome, 20) })
				withMat(matLamp, 0, func() {
					drawRoundLight(cd, c.Add(V3{0, 0, 0.006}), 0.062, 0.02, lens, 18, lightState(cd, sx, false, 0))
				})
			}
		}, func() { socketBox(V3{x0 - 0.01, 0.56, 0}, V3{x1 + 0.01, 0.76, 0}) })
		// поворотники под фарами
		frontBody(func() {
			withMat(matLamp, 0, func() { drawBoxMM(V3{x0 + 0.04, 0.47, 2.03}, V3{x1 - 0.1, 0.52, 2.045}, amber) })
		})
	}
}

// drawCondorTail — задний фонарь над бампером (по одному с каждой стороны).
func drawCondorTail(cd *CarData, sx float64) {
	x0, x1 := sx*0.4, sx*0.74
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	withMat(matChrome, cd.Rust*0.8, func() {
		drawBoxMM(V3{x0 - 0.012, 0.435, -2.058}, V3{x1 + 0.012, 0.545, -2.04}, color.RGBA{208, 210, 216, 255})
	})
	drawTailLight(cd, V3{x0, 0.445, -2.07}, V3{x1, 0.535, -2.05}, color.RGBA{150, 30, 25, 255}, lightState(cd, sx, true, 0))
}

// drawCondorTailgate — низкий задний борт с хромовыми буквами CONDOR (в позе борта).
func drawCondorTailgate(cd *CarData) {
	c, h := tailgateFor(cd)
	paintBoxC(cd, c, h.Mul(2), 1)
	withMat(matChrome, cd.Rust*0.7, func() {
		size := 0.1
		w := textWidth3D("CONDOR", size)
		o := V3{w / 2, c.Y - size/2, c.Z - h.Z - 0.002}
		drawText3D("CONDOR", o, V3{-1, 0, 0}, V3{0, 1, 0}, size, 0.007, color.RGBA{214, 216, 222, 255})
		// хромовый кант по верху борта
		drawBoxMM(V3{-0.76, c.Y + h.Y - 0.012, c.Z - h.Z - 0.008}, V3{0.76, c.Y + h.Y, c.Z + h.Z}, color.RGBA{196, 198, 204, 255})
	})
}

// drawCondorExtras — «паруса» задних стоек, хромовые накладки на борта, рёбра пола кузова.
func drawCondorExtras(cd *CarData) {
	cb, rz := cabBackZ(cd), rearZ(cd)
	up := frostTint(cd, grimeTint(cd, dentColor(cd, cd.BodyColor()), false))
	m := matPaint
	if cd.Metal && cd.Grime < 0.45 {
		m = matMetallic
	}
	const sail = 0.82 // насколько «парус» уходит назад по борту
	for _, sx := range []float64{1, -1} {
		// стойка от края крыши плавно стекает на борт кузова (выпуклый многоугольник в плоскости y-z)
		poly := [][2]float64{{0.85, cb + 0.04}, {1.31, cb + 0.04}, {1.285, cb - 0.16}, {1.13, cb - 0.46}, {0.9, cb - sail}, {0.85, cb - sail}}
		withMat(m, cd.Rust, func() { prism(V3{sx * 0.77, 0, 0}, 'x', poly, 0.05, up) })
		// хромовая накладка по верху борта — от паруса до кормы
		withMat(matChrome, cd.Rust*0.8, func() {
			x0, x1 := sx*0.765, sx*0.818
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			drawBoxMM(V3{x0, condorBedTop, rz + 0.02}, V3{x1, condorBedTop + 0.012, cb - sail + 0.02}, color.RGBA{200, 202, 208, 255})
		})
	}
	// рёбра жёсткости на полу кузова
	withMat(matSteel, cd.Rust, func() {
		for i := 0; i < 6; i++ {
			x := -0.55 + float64(i)*0.22
			drawBoxMM(V3{x - 0.02, 0.66, rz + 0.08}, V3{x + 0.02, 0.675, cb - 0.06}, color.RGBA{72, 70, 66, 255})
		}
	})
}
