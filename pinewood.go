package main

import (
	"image/color"
	"math"
	"math/rand"
)

// «Торвал Пайнвуд» — большой американский универсал конца семидесятых (марка выдуманная).
// По бокам — коричневые деревянные доски в светлой рамке из ясеня: на задних крыльях,
// на всех четырёх дверях и на пятой двери. Спереди — широкая хромовая решётка, сдвоенные
// круглые фары и синий ромб «Торвала». Сзади на дереве — хромовые буквы PINEWOOD.
// Встречается только на дне реки: лежит там вместе со старой милицейской «Заставой»
// (см. wrecks.go). Кузов — обычный универсал (wagon), вся механика общая.

const pinewoodModel = "pinewood"

func isPinewood(cd *CarData) bool { return cd != nil && cd.Model == pinewoodModel }

var (
	woodyPlank   = color.RGBA{116, 70, 38, 255}   // коричневые доски
	woodyAsh     = color.RGBA{198, 160, 104, 255} // светлая рамка
	pinewoodCols = [][3]uint8{
		{226, 218, 196}, // кремовый
		{52, 80, 60},    // тёмно-зелёный
		{110, 32, 36},   // вишнёвый
		{36, 48, 86},    // тёмно-синий
		{176, 150, 110}, // песочный
	}
)

// makePinewood — «Пайнвуд», как его достанут со дна: ржавый, в иле, детали еле живые.
func makePinewood(rng *rand.Rand, name string, price int) *CarData {
	col := pinewoodCols[rng.Intn(len(pinewoodCols))]
	cd := makeWreck(rng, "wagon", name, col, price, true, 0.7+rng.Float64()*0.15)
	cd.Model = pinewoodModel
	cd.Rust, cd.RustInit = 0.7+rng.Float64()*0.2, true
	cd.Grime = 0.9
	cd.Dent = [4]float64{0.15 + rng.Float64()*0.3, rng.Float64() * 0.3, rng.Float64() * 0.25, rng.Float64() * 0.25}
	for id, ps := range cd.P {
		if ps.In && !isGlass(id) {
			ps.Cond = 0.1 + rng.Float64()*0.35
		}
	}
	knockOutGlass(cd) // со дна: боковые и заднее выбиты, лобовое в трещинах
	cd.Oil, cd.Coolant, cd.Brake, cd.Fuel, cd.Battery = 0, 0, 0, 0, 0
	return cd
}

// ---------- отрисовка ----------

type woodyKey struct {
	l, h int // размер панели, мм
	wear int
}

// woodyPanel — деревянная вставка на борту: рамка из светлого ясеня, внутри — коричневые доски.
// x — наружная плоскость борта, sx — в какую сторону «наружу» (±1), y0..y1, z0..z1 — её размеры.
func woodyPanel(cd *CarData, sx, x, y0, y1, z0, z1 float64) {
	l, h := z1-z0, y1-y0
	key := woodyKey{int(l * 1000), int(h * 1000), int(clamp(cd.Rust*6+0.5, 0, 6))}
	mPush()
	mTranslate(float32(x), float32((y0+y1)/2), float32((z0+z1)/2))
	if sx < 0 {
		mScale(-1, 1, 1)
	}
	drawMesh(key, func() { buildWoodyPanel(l, h, float64(key.wear)/6) })
	// стойки рамки — отдельной сеткой, повёрнутой стоймя: шейдер ведёт волокна вдоль оси z сетки,
	// и у вертикальной стойки они должны идти вверх, а не кольцами поперёк
	const fr = 0.034
	stile := func(z, w, t, r, k float64) {
		sk := woodyStileKey{int(h * 1000), int(w * 1000), int(t * 1000), int(k * 100), key.wear}
		mPush()
		mTranslate(0, 0, float32(z))
		mRotate(90, 1, 0, 0) // z сетки — вверх по борту, y сетки — вдоль машины
		drawMesh(sk, func() {
			withMat(matWood, float64(key.wear)/6, func() {
				rbox(V3{t / 2, 0, 0}, V3{t, w, h - 2*fr + 0.002}, r, shade(woodyAsh, k))
			})
		})
		mPop()
	}
	for _, sz := range []float64{1, -1} {
		stile(sz*(l/2-fr/2), fr, 0.018, 0.007, 0.96)
	}
	if l > 0.8 {
		stile(0, fr*0.8, 0.017, 0.006, 0.94)
	}
	mPop()
}

type woodyStileKey struct {
	h, w, t, k, wear int
}

// buildWoodyPanel — панель в своих координатах: x — наружу от борта, y — вверх, z — вдоль машины.
func buildWoodyPanel(l, h, wear float64) {
	const fr = 0.034 // ширина рамки
	inner := h - 2*fr
	n := int(math.Max(2, math.Round(inner/0.085)))
	ph := inner / float64(n)
	withMat(matWood, wear, func() {
		for i := 0; i < n; i++ {
			y := -h/2 + fr + ph*(float64(i)+0.5)
			k := 0.88 + 0.24*hash2(float64(i)*1.7, l*13) // доски чуть разного тона
			rbox(V3{0.005, y, 0}, V3{0.01, ph - 0.005, l - 2*fr + 0.004}, 0.0025, shade(woodyPlank, k))
		}
		// тёмные щели между досками
		for i := 1; i < n; i++ {
			y := -h/2 + fr + ph*float64(i)
			rbox(V3{0.002, y, 0}, V3{0.004, 0.006, l - 2*fr}, 0.001, color.RGBA{40, 26, 16, 255})
		}
		// рамка: верх и низ (стойки — в woodyPanel, у них волокна вертикальные)
		for _, sy := range []float64{1, -1} {
			rbox(V3{0.009, sy * (h/2 - fr/2), 0}, V3{0.018, fr, l}, 0.007, woodyAsh)
		}
	})
}

// drawPinewoodSides — дерево на задних крыльях (за аркой и над ней).
func drawPinewoodSides(cd *CarData) {
	for _, sx := range []float64{1, -1} {
		for _, a := range pinewoodQuarter {
			woodyPanel(cd, sx, sx*0.81, a.y0, a.y1, a.z0, a.z1)
		}
	}
}

// woodArea — деревянная панель на борту (по высоте y0..y1, вдоль машины z0..z1; на задней
// двери — поперёк, по x): рисуется досками и не ржавеет — зачищать там нечего.
type woodArea struct{ y0, y1, z0, z1 float64 }

func (a woodArea) has(z, y float64) bool { return y > a.y0 && y < a.y1 && z > a.z0 && z < a.z1 }

var (
	pinewoodQuarter = []woodArea{{0.29, 0.84, -1.99, -1.56}, {0.625, 0.84, -1.545, -0.955}} // задние крылья
	pinewoodDoorF   = woodArea{0.3, 0.83, -0.27, 0.67}
	pinewoodDoorR   = woodArea{0.3, 0.83, -0.875, -0.345}
	pinewoodTail    = woodArea{0.635, 0.875, -0.46, 0.46} // пятая дверь: z0..z1 — это x
)

// drawPinewoodDoor — дерево на передней двери (в позе двери) и хромовая ручка поверх.
func drawPinewoodDoor(cd *CarData, s float64) {
	a := pinewoodDoorF
	woodyPanel(cd, s, s*0.81, a.y0, a.y1, a.z0, a.z1)
	withMat(matChrome, cd.Rust*0.7, func() {
		drawBox(V3{s * 0.838, 0.72, -0.15}, V3{0.018, 0.024, 0.12}, color.RGBA{206, 208, 214, 255})
	})
}

// drawPinewoodRearDoor — дерево на задней двери (в её позе).
func drawPinewoodRearDoor(cd *CarData, s float64) {
	a := pinewoodDoorR
	woodyPanel(cd, s, s*0.81, a.y0, a.y1, a.z0, a.z1)
	withMat(matChrome, cd.Rust*0.7, func() {
		drawBox(V3{s * 0.838, 0.72, -0.78}, V3{0.018, 0.024, 0.1}, color.RGBA{206, 208, 214, 255})
	})
}

// drawPinewoodTailgate — дерево на пятой двери между фонарями и буквы PINEWOOD (в позе двери).
func drawPinewoodTailgate(cd *CarData) {
	mPush()
	mTranslate(0, 0, -2.055)
	mRotate(90, 0, 1, 0) // наружу (локальная x) — это назад, -z
	a := pinewoodTail
	woodyPanel(cd, 1, 0, a.y0, a.y1, a.z0, a.z1)
	mPop()
	chrome := color.RGBA{214, 216, 222, 255}
	withMat(matChrome, cd.Rust*0.7, func() {
		size := 0.055
		w := textWidth3D("PINEWOOD", size)
		drawText3D("PINEWOOD", V3{w / 2, 0.726, -2.076}, V3{-1, 0, 0}, V3{0, 1, 0}, size, 0.004, chrome)
		drawBox(V3{0, 0.81, -2.078}, V3{0.24, 0.03, 0.02}, chrome) // ручка поверх дерева
	})
}

// drawPinewoodFront — морда: хромовая решётка во всю ширину, сдвоенные круглые фары, ромб «Торвала».
func drawPinewoodFront(cd *CarData) {
	chrome := color.RGBA{208, 210, 216, 255}
	black := color.RGBA{20, 20, 22, 255}
	lens := color.RGBA{242, 238, 220, 255}
	amber := color.RGBA{236, 150, 46, 255}
	frontBody(func() {
		withMat(matChrome, cd.Rust*0.7, func() {
			// рамка кольцом: без решётки посередине — проём
			rboxMM(V3{-0.77, 0.46, 2.02}, V3{0.77, 0.485, 2.046}, 0.008, chrome)
			rboxMM(V3{-0.77, 0.775, 2.02}, V3{0.77, 0.80, 2.046}, 0.008, chrome)
			for _, sx := range []float64{1, -1} {
				rboxMM(V3{math.Min(sx*0.74, sx*0.77), 0.46, 2.02}, V3{math.Max(sx*0.74, sx*0.77), 0.80, 2.046}, 0.008, chrome)
			}
		})
		for _, sx := range []float64{1, -1} {
			drawBoxMM(V3{math.Min(sx*0.31, sx*0.74), 0.485, 2.044}, V3{math.Max(sx*0.31, sx*0.74), 0.775, 2.05}, black) // за фарами
		}
	})
	frontGroup(cd, "grille", func() {
		drawBoxMM(V3{-0.31, 0.485, 2.044}, V3{0.31, 0.775, 2.05}, black)
		withMat(matChrome, frontWear(cd, 0.7), func() {
			// решётка: горизонтальные планки и вертикальная перегородка посередине
			for i := 0; i < 6; i++ {
				y := 0.505 + float64(i)*0.045
				rboxMM(V3{-0.3, y - 0.007, 2.046}, V3{0.3, y + 0.007, 2.058}, 0.003, chrome)
			}
			rboxMM(V3{-0.014, 0.49, 2.046}, V3{0.014, 0.77, 2.062}, 0.005, chrome)
		})
		torvalBadge(V3{0, 0.74, 2.066}, 0.06, 0.036)
	}, nil)
	for _, sx := range []float64{1, -1} {
		frontLamp(cd, sx, func() {
			for _, xx := range []float64{0.40, 0.61} {
				c := V3{sx * xx, 0.645, 2.046}
				withMat(matChrome, frontWear(cd, 0.7), func() { scyl(c, 'z', 0.092, 0.02, 0.006, chrome, 22) })
				withMat(matLamp, 0, func() {
					drawRoundLight(cd, c.Add(V3{0, 0, 0.012}), 0.074, 0.026, lens, 18, lightState(cd, sx, false, 0))
				})
			}
		}, func() {
			for _, xx := range []float64{0.40, 0.61} {
				drawCyl(V3{sx * xx, 0.645, 2.052}, 'z', 0.092, 0.006, cSocket, 18)
			}
		})
		frontBody(func() {
			withMat(matLamp, 0, func() {
				x0, x1 := sx*0.36, sx*0.66
				if x0 > x1 {
					x0, x1 = x1, x0
				}
				drawBoxMM(V3{x0, 0.495, 2.045}, V3{x1, 0.53, 2.058}, amber) // поворотники под фарами
			})
		})
	}
}
