package main

import (
	"image/color"
	"math"
	"strings"
)

// Подробные модели деталей: гладкие формы вместо коробок, у каждой части свой материал
// (литьё, шлифованная сталь, резина, хром, пластик). Каждая модель вписана в габарит детали
// (d.C, d.S) — болты, прицел и места установки остались прежними.
// Сетка строится один раз и потом только выводится (кэш по детали, цвету и износу).

// curPartWear — износ рисуемой детали (0 — новая, 1 — убитая): ржавчина, масло, грязь.
var curPartWear float64

type partMeshKey struct {
	id    string
	col   color.RGBA
	side  float64
	wear  int
	v8    bool
	model string
}

// partModelFor — внешность какой машины сейчас рисуется (у разных моделей разные бамперы и т.п.).
var partModelFor string

// hasHiModel — у детали есть подробная модель (кузовные панели рисует покраска).
func hasHiModel(d *PartDef) bool {
	switch d.Shape {
	case "fender", "hood", "spoiler", "diffuser", "ring", "seat", "engine":
		return false
	}
	return !d.Kit
}

// drawPartHi — подробная модель детали с центром c. false — модели нет (рисовать по-старому).
func drawPartHi(d *PartDef, c V3, col color.RGBA) bool {
	if !lodHi || !hasHiModel(d) {
		return false
	}
	k := 1.0
	if s := float64(d.Col.R) + float64(d.Col.G) + float64(d.Col.B); s > 0 {
		k = (float64(col.R) + float64(col.G) + float64(col.B)) / s
	}
	sd := sign(d.C.X)
	if sd == 0 {
		sd = 1
	}
	// сетка строится в «родном» цвете детали; износ и подсветка — подкраской
	key := partMeshKey{d.ID, color.RGBA{}, sd, int(clamp(curPartWear*6+0.5, 0, 6)), curV8 && d.View == ViewEngine, partModelFor}
	_ = k
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	drawMeshTint(key, d.Col, col, func() { buildPart(d, d.Col, 1, sd) })
	mPop()
	return true
}

// buildPart — модель в координатах детали (центр — в нуле).
func buildPart(d *PartDef, col color.RGBA, k float64, sd float64) {
	w := curPartWear
	E := func(x, y, z float64) V3 { return V3{x, y, z}.Sub(d.C) } // из координат двигателя/машины
	sh := func(c color.RGBA) color.RGBA { return shade(c, k) }
	steel := sh(color.RGBA{158, 160, 166, 255})
	darkSteel := sh(color.RGBA{82, 84, 90, 255})
	rubber := sh(color.RGBA{30, 30, 32, 255})
	chrome := sh(color.RGBA{214, 216, 222, 255})
	alu := sh(color.RGBA{186, 188, 192, 255})
	s := d.S
	h := s.Half()
	M := func(m int, f func()) { withMat(m, w, f) }
	if partModelFor == ficaModel && ficaShaped(d.ID) && buildFicaPart(d, col, sh) {
		return
	}
	switch d.ID {
	case "crankshaft":
		M(matSteel, func() {
			scyl(V3{}, 'z', 0.021, 0.5, 0.004, col, 16) // коренные шейки и ось
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				up := 1.0
				if i == 1 || i == 2 {
					up = -1
				}
				for _, dz := range []float64{-0.029, 0.029} {
					// щека с противовесом: шатунная сторона узкая, противовес — широкий полукруг
					mPush()
					mTranslate(0, float32(-up*0.006), float32(z+dz))
					prism(V3{}, 'z', [][2]float64{{-0.02, up * 0.03}, {0.02, up * 0.03}, {0.036, -up * 0.0}, {0.03, -up * 0.025}, {0.0, -up * 0.036}, {-0.03, -up * 0.025}, {-0.036, -up * 0.0}}, 0.014, shade(col, 0.92))
					mPop()
				}
				scyl(V3{0, up * 0.022, z}, 'z', 0.016, 0.046, 0.003, shade(col, 1.08), 14) // шатунная шейка
			}
			scyl(V3{0, 0, -0.245}, 'z', 0.034, 0.012, 0.003, col, 18) // фланец маховика
			scyl(V3{0, 0, 0.245}, 'z', 0.013, 0.02, 0.002, col, 12)   // носок
		})
	case "piston1", "piston2", "piston3", "piston4":
		M(matSteel, func() {
			// поршень: днище, канавки колец, юбка
			lathe(V3{0, 0.02, 0}, 'y', [][2]float64{{0, 0.04}, {0.039, 0.04}, {0.0415, 0.037}, {0.0415, 0.031}, {0.04, 0.03}, {0.04, 0.027}, {0.0415, 0.026}, {0.0415, 0.02}, {0.04, 0.019}, {0.04, 0.016}, {0.0415, 0.015}, {0.0415, -0.012}, {0.04, -0.016}, {0.034, -0.016}}, 18, col)
			// кольца — тёмные полоски
			withMat(matSteel, w, func() {
				for _, y := range []float64{0.0485, 0.0425, 0.0365} {
					torus(V3{0, y, 0}, 'y', 0.0408, 0.0012, 18, 4, darkSteel)
				}
			})
			scyl(V3{0, 0.012, 0}, 'x', 0.009, 0.07, 0.001, steel, 10) // поршневой палец
		})
		M(matSteel, func() {
			// шатун: двутавр от пальца к большой головке
			prism(V3{0, -0.025, 0}, 'z', [][2]float64{{-0.012, 0.035}, {0.012, 0.035}, {0.016, -0.035}, {-0.016, -0.035}}, 0.014, steel)
			torus(V3{0, 0.012, 0}, 'z', 0.011, 0.004, 12, 5, steel)
			scyl(V3{0, -0.056, 0}, 'z', 0.024, 0.02, 0.003, steel, 14)
			for _, x := range []float64{-0.021, 0.021} {
				hexNut(V3{x, -0.064, 0}, 'y', 0.005, 0.006, darkSteel)
			}
		})
	case "oil_pan":
		M(matSteel, func() {
			rbox(V3{0, h.Y - 0.005, 0}, V3{s.X, 0.01, s.Z}, 0.004, shade(col, 1.1)) // фланец
			rbox(V3{0, h.Y - 0.03, 0.06}, V3{s.X - 0.02, 0.05, s.Z - 0.14}, 0.018, col)
			rbox(V3{0, -0.01, -0.12}, V3{s.X - 0.05, s.Y - 0.02, 0.2}, 0.03, col) // глубокий картер сзади
			hexNut(V3{0, -h.Y + 0.005, -0.12}, 'y', 0.01, 0.008, steel)           // пробка слива
		})
	case "oil_filter":
		M(matPaint, func() {
			r := math.Min(h.X, h.Z)
			lathe(V3{}, 'y', [][2]float64{{0.0, -h.Y}, {r * 0.8, -h.Y}, {r, -h.Y + 0.008}, {r, h.Y - 0.012}, {r * 0.92, h.Y - 0.002}, {r * 0.4, h.Y}, {0, h.Y}}, 20, col)
			lathe(V3{}, 'y', [][2]float64{{r + 0.0008, -0.015}, {r + 0.0008, 0.02}}, 20, sh(color.RGBA{232, 232, 226, 255}))
		})
		M(matSteel, func() { scyl(V3{0, h.Y + 0.004, 0}, 'y', 0.03, 0.008, 0.002, steel, 16) })
	case "fuel_pump":
		M(matCast, func() {
			scyl(V3{-0.01, 0, 0}, 'x', 0.028, 0.035, 0.006, col, 16) // корпус
			scyl(V3{0.016, 0, 0}, 'x', 0.031, 0.012, 0.004, shade(col, 1.08), 16)
			ellipsoid(V3{0.024, 0, 0}, 0.008, 0.027, 0.027, shade(col, 1.12)) // крышка
			rbox(V3{-0.026, 0, 0}, V3{0.008, 0.07, 0.03}, 0.004, col)         // фланец
		})
		M(matSteel, func() {
			hose(V3{0.01, 0.022, 0.012}, V3{0, 1, 0.3}, V3{0.01, 0.034, 0.032}, V3{0, 0.2, 1}, 0.004, alu)
			hose(V3{0.01, -0.022, -0.012}, V3{0, -1, -0.3}, V3{0.01, -0.034, -0.032}, V3{0, -0.2, -1}, 0.004, alu)
		})
	case "head_gasket":
		M(matSteel, func() {
			rbox(V3{}, s, 0.003, col)
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				torus(V3{0, 0.006, z}, 'y', 0.043, 0.0022, 20, 4, shade(col, 1.25)) // окантовка цилиндра
				lathe(V3{0, 0.0061, z}, 'y', [][2]float64{{0, 0}, {0.041, 0}}, 20, sh(color.RGBA{40, 38, 36, 255}))
			}
		})
	case "cyl_head":
		M(matCast, func() {
			rbox(V3{0, -0.01, 0}, V3{s.X, s.Y - 0.02, s.Z}, 0.014, col)
			rbox(V3{0, h.Y - 0.012, 0}, V3{0.2, 0.02, s.Z - 0.02}, 0.008, shade(col, 1.05)) // постель распредвала
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				scyl(V3{h.X - 0.005, 0.01, z}, 'x', 0.02, 0.03, 0.004, shade(col, 1.06), 14) // колодец свечи
				// впускные окна с левой стороны (там коллектор), выпускные — с правой
				scyl(V3{-h.X - 0.001, 0.0, z}, 'x', 0.017, 0.006, 0.002, sh(color.RGBA{36, 34, 32, 255}), 12)
			}
			scyl(V3{0.06, h.Y - 0.01, 0.24}, 'y', 0.022, 0.03, 0.004, shade(col, 1.04), 14) // корпус термостата
		})
	case "spark1", "spark2", "spark3", "spark4":
		// свеча вдоль x наружу: резьба, шестигранник, изолятор, контакт
		M(matSteel, func() {
			scyl(V3{-0.018, 0, 0}, 'x', 0.006, 0.014, 0.001, darkSteel, 10)
			hexNut(V3{-0.006, 0, 0}, 'x', 0.0105, 0.01, steel)
		})
		M(matPlastic, func() {
			lathe(V3{0.0, 0, 0}, 'x', [][2]float64{{0.0075, -0.001}, {0.0075, 0.004}, {0.0065, 0.006}, {0.006, 0.008}, {0.0065, 0.01}, {0.006, 0.012}, {0.0065, 0.014}, {0.006, 0.016}, {0.0045, 0.02}, {0, 0.021}}, 12, sh(color.RGBA{238, 236, 226, 255}))
		})
		M(matSteel, func() { scyl(V3{0.023, 0, 0}, 'x', 0.003, 0.006, 0.0008, steel, 8) })
	case "camshaft":
		M(matSteel, func() {
			scyl(V3{}, 'z', 0.01, 0.5, 0.002, col, 12)
			for i := 0; i < 5; i++ {
				scyl(V3{0, 0, -0.24 + float64(i)*0.12}, 'z', 0.0145, 0.018, 0.002, shade(col, 1.06), 14) // опорные шейки
			}
			for i := 0; i < 8; i++ {
				z := -0.21 + float64(i)*0.06
				a := float64(i) * 1.7
				var poly [][2]float64
				for j := 0; j < 14; j++ {
					t := float64(j) / 14 * 2 * math.Pi
					r := 0.0135 + 0.007*math.Pow(math.Max(0, math.Cos(t)), 3)
					poly = append(poly, [2]float64{math.Cos(t+a) * r, math.Sin(t+a) * r})
				}
				prism(V3{0, 0, z}, 'z', poly, 0.012, shade(col, 0.95)) // кулачок
			}
			scyl(V3{0, 0, 0.245}, 'z', 0.03, 0.008, 0.002, darkSteel, 20) // звёздочка
		})
	case "timing_chain":
		M(matSteel, func() {
			// цепь огибает звёздочку коленвала (внизу) и распредвала (вверху)
			lo, hi := E(0, -0.11, 0.275), E(0, 0.3, 0.275)
			var path []V3
			const n = 14
			for i := 0; i <= n; i++ {
				a := math.Pi + float64(i)/n*math.Pi
				path = append(path, V3{lo.X + math.Cos(a)*0.03, lo.Y + math.Sin(a)*0.03, lo.Z})
			}
			for i := 0; i <= n; i++ {
				a := float64(i) / n * math.Pi
				path = append(path, V3{hi.X + math.Cos(a)*0.042, hi.Y + math.Sin(a)*0.042, hi.Z})
			}
			path = append(path, path[0])
			tube(path, 0.004, 6, darkSteel, false)
			for i, p := range path {
				if i%2 == 0 {
					drawBox(p, V3{0.011, 0.011, 0.013}, steel) // звенья
				}
			}
			rbox(E(0.04, 0.1, 0.275), V3{0.012, 0.18, 0.016}, 0.005, sh(color.RGBA{60, 60, 64, 255})) // успокоитель
		})
	case "timing_cover":
		M(matCast, func() {
			rbox(V3{0, -0.08, 0}, V3{s.X, 0.26, s.Z}, 0.012, col)
			rbox(V3{0, 0.09, -0.002}, V3{0.16, 0.24, s.Z - 0.004}, 0.012, col)
			torus(E(0, -0.11, 0.318), 'z', 0.03, 0.006, 18, 6, sh(color.RGBA{44, 42, 40, 255})) // сальник
		})
	case "rocker_cover":
		M(matPaint, func() {
			rbox(V3{0, -0.008, 0}, V3{s.X, s.Y - 0.016, s.Z}, 0.02, col)
			for i := -2; i <= 2; i++ {
				rbox(V3{float64(i) * 0.05, h.Y - 0.013, 0}, V3{0.012, 0.012, s.Z - 0.08}, 0.005, shade(col, 1.08)) // рёбра
			}
			rbox(V3{0, -h.Y + 0.004, 0}, V3{s.X + 0.012, 0.008, s.Z + 0.012}, 0.003, shade(col, 0.9)) // юбка
		})
		M(matPlastic, func() {
			scyl(V3{0.08, h.Y - 0.002, 0.17}, 'y', 0.024, 0.018, 0.005, sh(color.RGBA{30, 30, 32, 255}), 16) // крышка маслозаливной горловины
		})
	case "distributor":
		M(matCast, func() {
			lathe(V3{}, 'y', [][2]float64{{0.012, -h.Y}, {0.012, -h.Y + 0.03}, {0.022, -h.Y + 0.035}, {0.026, -0.005}, {0.028, 0.0}}, 16, alu)
		})
		M(matPlastic, func() {
			lathe(V3{}, 'y', [][2]float64{{0.028, 0}, {0.03, 0.004}, {0.03, 0.025}, {0.024, 0.034}, {0, 0.036}}, 16, sh(color.RGBA{70, 40, 32, 255}))
			for i := 0; i < 4; i++ {
				a := float64(i)*math.Pi/2 + math.Pi/4
				scyl(V3{math.Cos(a) * 0.017, 0.038, math.Sin(a) * 0.017}, 'y', 0.005, 0.012, 0.001, sh(color.RGBA{70, 40, 32, 255}), 8)
			}
			scyl(V3{0, 0.04, 0}, 'y', 0.006, 0.014, 0.001, sh(color.RGBA{70, 40, 32, 255}), 8)
		})
		M(matSteel, func() { scyl(V3{-0.03, -0.01, 0}, 'x', 0.012, 0.024, 0.004, steel, 12) }) // вакуумный корректор
	case "spark_wires":
		M(matRubber, func() {
			dst := E(0.17, 0.38, -0.22) // крышка трамблёра
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				a := float64(i)*math.Pi/2 + math.Pi/4
				from := dst.Add(V3{math.Cos(a) * 0.017, 0.006, math.Sin(a) * 0.017})
				to := E(0.222, 0.25, z)
				hose(from, V3{0, 1, 0}, to, V3{0.3, -1, 0}, 0.0042, sh(color.RGBA{26, 26, 28, 255}))
				scyl(to.Add(V3{0.008, 0.006, 0}), 'x', 0.008, 0.02, 0.003, sh(color.RGBA{150, 40, 34, 255}), 10) // колпачок
			}
		})
	case "water_pump":
		M(matCast, func() {
			scyl(V3{0, 0, -0.005}, 'z', 0.045, 0.03, 0.006, col, 18)
			ellipsoid(V3{0.025, 0.02, -0.005}, 0.03, 0.025, 0.016, col) // улитка
			scyl(V3{0, 0, 0.016}, 'z', 0.016, 0.014, 0.003, shade(col, 1.08), 12)
		})
		M(matSteel, func() {
			tube([]V3{{0.03, -0.035, -0.008}, {0.05, -0.05, -0.008}, {0.06, -0.055, -0.01}}, 0.011, 10, steel, true)
		})
	case "pump_pulley":
		M(matSteel, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0.01, -h.Z}, {r, -h.Z}, {r, -h.Z + 0.006}, {r - 0.01, 0}, {r, h.Z - 0.006}, {r, h.Z}, {0.02, h.Z}}, 22, col)
		})
		M(matPlastic, func() {
			// крыльчатка вентилятора
			for i := 0; i < 4; i++ {
				a := float64(i)*math.Pi/2 + 0.3
				mPush()
				mTranslate(0, 0, float32(h.Z+0.012))
				mRotate(float32(a*180/math.Pi), 0, 0, 1)
				mRotate(22, 1, 0, 0)
				prism(V3{0.085, 0, 0}, 'z', roundPoly(0.13, 0.05, 0.02, 3), 0.004, sh(color.RGBA{220, 190, 60, 255}))
				mPop()
			}
			scyl(V3{0, 0, h.Z + 0.012}, 'z', 0.03, 0.012, 0.004, sh(color.RGBA{220, 190, 60, 255}), 16)
		})
	case "crank_pulley":
		M(matSteel, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0.012, -h.Z}, {r, -h.Z}, {r, -h.Z + 0.005}, {r - 0.009, 0}, {r, h.Z - 0.005}, {r, h.Z}, {0.03, h.Z}, {0.03, h.Z + 0.006}, {0.012, h.Z + 0.006}}, 22, col)
			rbox(V3{0, r - 0.004, h.Z + 0.001}, V3{0.004, 0.012, 0.002}, 0.001, sh(color.RGBA{240, 240, 236, 255})) // метка ВМТ
		})
	case "alternator":
		M(matCast, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0, -h.Z}, {r * 0.8, -h.Z}, {r, -h.Z + 0.015}, {r, h.Z - 0.02}, {r * 0.85, h.Z - 0.004}, {0.02, h.Z}}, 20, col)
			for i := 0; i < 5; i++ {
				torus(V3{0, 0, -h.Z + 0.03 + float64(i)*0.016}, 'z', r-0.003, 0.0035, 20, 4, shade(col, 0.82)) // рёбра охлаждения
			}
			rbox(V3{0.04, -0.04, 0.03}, V3{0.03, 0.03, 0.03}, 0.006, col) // ушко крепления
			rbox(V3{-0.045, 0.045, -0.02}, V3{0.025, 0.03, 0.03}, 0.006, col)
		})
		M(matSteel, func() {
			scyl(V3{0, 0, h.Z + 0.03}, 'z', 0.006, 0.06, 0.001, steel, 10) // вал
			lathe(V3{0, 0, h.Z + 0.07}, 'z', [][2]float64{{0.008, -0.012}, {0.036, -0.012}, {0.036, -0.008}, {0.027, 0}, {0.036, 0.008}, {0.036, 0.012}, {0.008, 0.012}}, 18, darkSteel)
			scyl(V3{0.02, 0.03, -h.Z - 0.006}, 'z', 0.005, 0.012, 0.001, sh(color.RGBA{190, 120, 70, 255}), 8) // клемма
		})
	case "fan_belt":
		M(matRubber, func() {
			// ремень обходит шкивы коленвала, помпы и генератора
			type pul struct{ x, y, r float64 }
			ps := []pul{{0, -0.11, 0.062}, {0.08, 0.06, 0.067}, {-0.19, 0.02, 0.038}}
			var pts [][2]float64
			for _, p := range ps {
				for i := 0; i < 48; i++ {
					a := float64(i) / 48 * 2 * math.Pi
					pts = append(pts, [2]float64{p.x + math.Cos(a)*p.r, p.y + math.Sin(a)*p.r})
				}
			}
			hull := convexHull(pts)
			z := 0.385 - d.C.Z
			var path []V3
			for _, p := range hull {
				path = append(path, V3{p[0] - d.C.X, p[1] - d.C.Y, z})
			}
			path = append(path, path[0])
			ribbon(path, 0.014, 0.006, col)
		})
	case "intake":
		M(matCast, func() {
			// четыре трубы от окон головки к ресиверу под карбюратором
			pl := E(-0.27, 0.262, 0)
			rbox(pl, V3{0.08, 0.02, 0.1}, 0.01, col)
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				port := E(-0.172, 0.24, z)
				hose(port, V3{-1, 0, 0}, pl.Add(V3{0, -0.004, z * 0.25}), V3{-0.2, 0.3, -z}, 0.016, col)
				scyl(port.Add(V3{-0.003, 0, 0}), 'x', 0.022, 0.006, 0.002, shade(col, 1.08), 12) // фланец
			}
		})
	case "carburetor", "injector":
		if d.ID == "injector" {
			M(matCast, func() {
				scyl(V3{}, 'y', 0.045, s.Y, 0.008, col, 18)
				scyl(V3{0, h.Y, 0}, 'y', 0.05, 0.012, 0.004, alu, 18)
			})
			M(matSteel, func() {
				rbox(V3{0.035, -0.01, 0}, V3{0.02, 0.02, 0.16}, 0.006, alu)
				for i := 0; i < 4; i++ {
					scyl(V3{0.035, -0.035, -0.06 + float64(i)*0.04}, 'y', 0.008, 0.03, 0.002, sh(color.RGBA{30, 30, 30, 255}), 8)
				}
			})
			break
		}
		M(matCast, func() {
			rbox(V3{0, -0.005, 0}, V3{0.07, s.Y - 0.02, 0.07}, 0.012, col)               // корпус
			rbox(V3{0, -h.Y + 0.006, 0}, V3{0.09, 0.012, 0.09}, 0.004, shade(col, 0.95)) // фланец
			rbox(V3{0.0, -0.012, -0.04}, V3{0.06, 0.045, 0.022}, 0.01, shade(col, 1.06)) // поплавковая камера
			scyl(V3{0, h.Y - 0.008, 0}, 'y', 0.036, 0.016, 0.004, shade(col, 1.04), 18)  // горловина
			scyl(V3{-0.04, 0.01, 0.0}, 'x', 0.014, 0.014, 0.003, shade(col, 0.95), 12)   // корпус подсоса
		})
		M(matSteel, func() {
			scyl(V3{0.042, -0.02, 0.01}, 'x', 0.012, 0.004, 0.001, steel, 12) // сектор дросселя
			tube([]V3{{0.044, -0.02, 0.02}, {0.044, -0.03, 0.04}}, 0.0025, 6, steel, true)
			tube([]V3{{0.0, -0.01, -0.052}, {0.0, -0.01, -0.07}}, 0.004, 8, steel, true) // штуцер бензина
		})
	case "air_filter":
		M(matPaint, func() {
			r := math.Min(h.X, h.Z)
			lathe(V3{}, 'y', [][2]float64{{0.035, -h.Y}, {r - 0.004, -h.Y}, {r, -h.Y + 0.006}, {r, -h.Y + 0.016}, {r - 0.01, -h.Y + 0.018}}, 26, col)
			lathe(V3{}, 'y', [][2]float64{{r - 0.01, h.Y - 0.022}, {r, h.Y - 0.02}, {r, h.Y - 0.01}, {r - 0.012, h.Y}, {0, h.Y + 0.004}}, 26, col)
			// патрубок-«хобот» вперёд
			tube([]V3{{0, -0.005, r - 0.02}, {0, -0.005, r + 0.025}, {0, -0.009, r + 0.042}}, 0.022, 12, col, true)
		})
		M(matFabric, func() {
			r := math.Min(h.X, h.Z)
			lathe(V3{}, 'y', [][2]float64{{r - 0.014, -h.Y + 0.018}, {r - 0.014, h.Y - 0.022}}, 26, sh(color.RGBA{214, 170, 70, 255})) // бумажный элемент
		})
		M(matSteel, func() { hexNut(V3{0, h.Y + 0.008, 0}, 'y', 0.012, 0.01, steel) }) // барашек
	case "exhaust_mani":
		M(matCast, func() {
			outlet := E(0.25, 0.1, -0.21)
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				port := E(0.175, 0.2, z)
				hose(port, V3{1, -0.2, 0}, outlet.Add(V3{0, 0.03, 0}), V3{0.1, -1, -0.4}, 0.014, col)
				scyl(port.Add(V3{0.004, 0, 0}), 'x', 0.02, 0.006, 0.002, shade(col, 1.08), 12)
			}
			scyl(outlet, 'y', 0.024, 0.03, 0.004, col, 14)
			scyl(outlet.Add(V3{0, -0.018, 0}), 'y', 0.034, 0.008, 0.003, shade(col, 1.06), 14) // фланец приёмной трубы
		})
	case "flywheel":
		M(matSteel, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0.02, -h.Z}, {r - 0.012, -h.Z}, {r - 0.012, h.Z}, {0.06, h.Z}, {0.06, h.Z - 0.008}, {0.02, h.Z - 0.008}}, 32, col)
			gearRing(V3{}, r-0.012, r, h.Z*2, 64, shade(col, 0.85)) // зубчатый венец
			for i := 0; i < 6; i++ {
				a := float64(i) * math.Pi / 3
				hexNut(V3{math.Cos(a) * 0.04, math.Sin(a) * 0.04, h.Z + 0.002}, 'z', 0.007, 0.006, darkSteel)
			}
		})
	case "clutch_disc":
		M(matSteel, func() {
			lathe(V3{}, 'z', [][2]float64{{0.02, -h.Z * 0.4}, {0.07, -h.Z * 0.4}, {0.07, h.Z * 0.4}, {0.02, h.Z * 0.4}}, 24, steel)
			lathe(V3{}, 'z', [][2]float64{{0.012, -h.Z}, {0.024, -h.Z}, {0.024, h.Z}, {0.012, h.Z}}, 12, darkSteel) // шлицевая ступица
			for i := 0; i < 6; i++ {
				a := float64(i)*math.Pi/3 + 0.3
				mPush()
				mRotate(float32(a*180/math.Pi), 0, 0, 1)
				scyl(V3{0.045, 0, 0}, 'y', 0.007, 0.026, 0.002, darkSteel, 8) // демпферные пружины
				mPop()
			}
		})
		M(matCast, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0.07, -h.Z}, {r, -h.Z}, {r, h.Z}, {0.07, h.Z}}, 28, col) // накладки
		})
	case "clutch_plate":
		M(matSteel, func() {
			r := h.X
			lathe(V3{}, 'z', [][2]float64{{0.05, h.Z}, {0.09, h.Z}, {r - 0.012, -h.Z * 0.3}, {r, -h.Z * 0.3}, {r, -h.Z}, {r - 0.02, -h.Z}}, 28, col)
			for i := 0; i < 12; i++ {
				a := float64(i) / 12 * 2 * math.Pi
				mPush()
				mRotate(float32(a*180/math.Pi), 0, 0, 1)
				prism(V3{0.035, 0, h.Z - 0.004}, 'z', [][2]float64{{-0.025, -0.006}, {0.025, -0.011}, {0.025, 0.011}, {-0.025, 0.006}}, 0.003, shade(col, 1.15)) // лепестки
				mPop()
			}
		})
	case "gearbox":
		M(matCast, func() {
			// колокол сцепления — спереди, корпус, удлинитель с выходным валом
			lathe(V3{0, 0.02, 0}, 'z', [][2]float64{{0.152, h.Z}, {0.152, h.Z - 0.012}, {0.14, h.Z - 0.03}, {0.1, h.Z - 0.12}, {0.09, h.Z - 0.14}}, 28, col)
			rbox(V3{0, -0.005, -0.06}, V3{0.19, 0.19, 0.2}, 0.035, col)
			for _, x := range []float64{-0.098, 0.098} {
				rbox(V3{x, -0.005, -0.06}, V3{0.008, 0.16, 0.17}, 0.004, shade(col, 0.94)) // рёбра жёсткости
			}
			lathe(V3{0, -0.01, -0.17}, 'z', [][2]float64{{0.06, 0.02}, {0.045, -0.04}, {0.035, -0.03 - 0.0}, {0.032, -0.06}, {0, -0.062}}, 18, col)
			scyl(V3{0, 0.09, -0.08}, 'y', 0.035, 0.03, 0.008, shade(col, 1.06), 16) // кулиса
		})
		M(matRubber, func() {
			lathe(V3{0, 0.12, -0.08}, 'y', [][2]float64{{0.03, 0}, {0.026, 0.012}, {0.02, 0.016}, {0.014, 0.026}, {0.008, 0.03}}, 14, rubber) // чехол рычага
		})

	case "starter":
		M(matPaint, func() {
			r := math.Min(h.X, h.Y)
			lathe(V3{0, 0, -0.02}, 'z', [][2]float64{{0, -0.055}, {r * 0.9, -0.055}, {r, -0.045}, {r, 0.04}, {r * 0.9, 0.05}, {0.01, 0.052}}, 18, col)
		})
		M(matCast, func() {
			lathe(V3{0, 0, 0.05}, 'z', [][2]float64{{0.03, -0.02}, {0.03, 0.0}, {0.022, 0.02}, {0.01, 0.03}}, 14, alu)
			scyl(V3{0, h.Y - 0.006, -0.0}, 'z', 0.018, 0.07, 0.006, alu, 14) // втягивающее реле
		})
	case "bumper_f", "bumper_r":
		fr := 1.0
		if d.ID == "bumper_r" {
			fr = -1
		}
		big := partModelFor == "n150"
		M(matChrome, func() {
			hh := s.Y
			if big {
				hh = s.Y * 1.5
			}
			rbox(V3{0, 0, 0}, V3{s.X - 0.12, hh, s.Z}, 0.03, col)
			for _, sx := range []float64{1, -1} {
				// концы загибаются назад вдоль крыла
				mPush()
				mTranslate(float32(sx*(h.X-0.08)), 0, float32(-fr*0.03))
				mRotate(float32(sx*fr*28), 0, 1, 0)
				rbox(V3{sx * 0.02, 0, 0}, V3{0.1, hh * 0.92, s.Z}, 0.028, col)
				mPop()
			}
		})
		M(matRubber, func() {
			rbox(V3{0, 0.006, fr * h.Z}, V3{s.X - 0.2, 0.025, 0.012}, 0.006, rubber) // резиновая полоса
			for _, sx := range []float64{0.42, -0.42} {
				rbox(V3{sx, 0, fr * (h.Z + 0.008)}, V3{0.06, s.Y + 0.04, 0.03}, 0.012, rubber) // клыки
			}
		})
	case "radiator":
		M(matSteel, func() {
			rbox(V3{}, V3{s.X - 0.04, s.Y - 0.1, s.Z * 0.7}, 0.004, shade(col, 0.75)) // соты
			for i := 0; i < 16; i++ {
				y := -h.Y + 0.06 + float64(i)*(s.Y-0.12)/15
				drawBox(V3{0, y, -h.Z * 0.72}, V3{s.X - 0.05, 0.004, 0.004}, shade(col, 1.1))
				drawBox(V3{0, y, h.Z * 0.72}, V3{s.X - 0.05, 0.004, 0.004}, shade(col, 1.1))
			}
		})
		M(matCast, func() {
			rbox(V3{0, h.Y - 0.03, 0}, V3{s.X, 0.06, s.Z}, 0.012, sh(color.RGBA{150, 112, 52, 255})) // латунные бачки
			rbox(V3{0, -h.Y + 0.03, 0}, V3{s.X, 0.06, s.Z}, 0.012, sh(color.RGBA{150, 112, 52, 255}))
			for _, x := range []float64{-h.X + 0.01, h.X - 0.01} {
				rbox(V3{x, 0, 0}, V3{0.02, s.Y, s.Z * 0.9}, 0.005, darkSteel)
			}
			scyl(V3{0.15, h.Y + 0.01, 0}, 'y', 0.018, 0.03, 0.004, sh(color.RGBA{150, 112, 52, 255}), 14) // горловина
		})
		M(matSteel, func() { scyl(V3{0.15, h.Y + 0.028, 0}, 'y', 0.024, 0.008, 0.003, steel, 16) })
	case "battery":
		M(matPlastic, func() {
			rbox(V3{0, -0.01, 0}, V3{s.X, s.Y - 0.02, s.Z}, 0.008, col)
			rbox(V3{0, h.Y - 0.012, 0}, V3{s.X + 0.004, 0.024, s.Z + 0.004}, 0.006, sh(color.RGBA{56, 56, 60, 255}))
			for i := 0; i < 6; i++ {
				scyl(V3{-0.075 + float64(i)*0.03, h.Y + 0.002, -0.02}, 'y', 0.008, 0.006, 0.002, sh(color.RGBA{220, 200, 60, 255}), 10)
			}
			rbox(V3{0, 0, h.Z + 0.001}, V3{s.X * 0.8, 0.05, 0.002}, 0.001, sh(color.RGBA{220, 60, 50, 255})) // наклейка
		})
		M(matSteel, func() {
			for _, sx := range []float64{0.08, -0.08} {
				lathe(V3{sx, h.Y + 0.012, 0.045}, 'y', [][2]float64{{0.011, -0.01}, {0.01, 0.008}, {0.008, 0.012}, {0, 0.013}}, 12, sh(color.RGBA{150, 150, 145, 255}))
			}
		})
		M(matRubber, func() {
			rbox(V3{0.08, h.Y + 0.022, 0.045}, V3{0.03, 0.012, 0.03}, 0.006, sh(color.RGBA{200, 40, 36, 255}))
		})
	case "strut_fl", "strut_fr":
		M(matPaint, func() {
			lathe(V3{0, -0.1, 0}, 'y', [][2]float64{{0, -0.125}, {0.024, -0.12}, {0.026, -0.11}, {0.026, 0.1}, {0.02, 0.11}, {0, 0.112}}, 16, col)
		})
		M(matChrome, func() { scyl(V3{0, 0.08, 0}, 'y', 0.009, 0.2, 0.002, chrome, 10) })
		M(matSteel, func() {
			lathe(V3{0, -0.02, 0}, 'y', [][2]float64{{0.026, -0.004}, {0.055, -0.004}, {0.058, 0.004}, {0.026, 0.004}}, 18, darkSteel)
			lathe(V3{0, 0.19, 0}, 'y', [][2]float64{{0.009, -0.004}, {0.055, -0.004}, {0.058, 0.004}, {0.009, 0.004}}, 18, darkSteel)
		})
		M(matPaint, func() { coil(V3{}, 0.046, 0.007, -0.015, 0.185, 5.5, sh(color.RGBA{40, 44, 52, 255})) })
		M(matRubber, func() { scyl(V3{0, h.Y - 0.01, 0}, 'y', 0.045, 0.025, 0.008, rubber, 16) }) // опора
	case "shock_rl", "shock_rr":
		M(matPaint, func() {
			lathe(V3{0, -0.05, 0}, 'y', [][2]float64{{0, -0.09}, {0.022, -0.085}, {0.024, -0.075}, {0.024, 0.08}, {0.018, 0.09}, {0, 0.092}}, 14, col)
		})
		M(matChrome, func() { scyl(V3{0, 0.09, 0}, 'y', 0.008, 0.11, 0.002, chrome, 10) })
		M(matRubber, func() {
			torus(V3{0, -h.Y + 0.012, 0}, 'x', 0.012, 0.005, 12, 6, rubber)
			torus(V3{0, h.Y - 0.012, 0}, 'x', 0.012, 0.005, 12, 6, rubber)
		})
	case "arm_fl", "arm_fr":
		M(matSteel, func() {
			in, out := -h.X*sd, h.X*sd
			tube([]V3{{in, 0, -h.Z}, {(in + out) * 0.5, 0.01, -h.Z * 0.5}, {out, 0, 0}}, 0.017, 10, col, true)
			tube([]V3{{in, 0, h.Z}, {(in + out) * 0.5, 0.01, h.Z * 0.5}, {out, 0, 0}}, 0.017, 10, col, true)
			prism(V3{(in + out) * 0.5, 0.0, 0}, 'y', [][2]float64{{in * 0.4, -h.Z * 0.6}, {out * 0.4, -0.02}, {out * 0.4, 0.02}, {in * 0.4, h.Z * 0.6}}, 0.006, shade(col, 0.9)) // косынка
		})
		M(matRubber, func() {
			scyl(V3{-h.X * sd, 0, -h.Z}, 'z', 0.022, 0.04, 0.006, rubber, 12) // сайлентблоки
			scyl(V3{-h.X * sd, 0, h.Z}, 'z', 0.022, 0.04, 0.006, rubber, 12)
		})
		M(matSteel, func() {
			ellipsoid(V3{h.X * sd, 0.012, 0}, 0.022, 0.022, 0.022, steel) // шаровая
			lathe(V3{h.X * sd, 0.02, 0}, 'y', [][2]float64{{0.024, -0.01}, {0.02, 0.012}, {0.008, 0.02}}, 12, rubber)
		})
	case "knuckle_fl", "knuckle_fr":
		M(matCast, func() {
			rbox(V3{}, V3{s.X, s.Y * 0.9, 0.06}, 0.016, col)
			scyl(V3{sd * 0.01, 0, 0}, 'x', 0.04, s.X+0.01, 0.006, shade(col, 1.06), 18) // ступица
			mPush()
			mTranslate(0, -0.06, -0.06)
			mRotate(-30, 1, 0, 0)
			rbox(V3{}, V3{0.03, 0.03, 0.1}, 0.01, col) // поворотный рычаг
			mPop()
		})
	case "disc_fl", "disc_fr", "drum_rl", "drum_rr":
		if strings.HasPrefix(d.ID, "drum") {
			M(matCast, func() {
				r := math.Min(h.Y, h.Z)
				lathe(V3{}, 'x', [][2]float64{{0, sd * h.X}, {r * 0.4, sd * h.X}, {r * 0.45, sd * (h.X - 0.006)}, {r - 0.004, sd * (h.X - 0.008)}, {r, sd * (h.X - 0.012)}, {r, -sd * h.X}, {r * 0.3, -sd * h.X}}, 24, col)
				for i := 0; i < 4; i++ {
					torus(V3{-sd * (h.X - 0.012 - float64(i)*0.01), 0, 0}, 'x', r-0.001, 0.0028, 24, 4, shade(col, 0.9)) // рёбра
				}
			})
		} else {
			M(matSteel, func() {
				r := math.Min(h.Y, h.Z)
				lathe(V3{}, 'x', [][2]float64{{0.04, -h.X}, {r, -h.X}, {r, -h.X * 0.25}, {r - 0.012, -h.X * 0.25}, {r - 0.012, h.X * 0.25}, {r, h.X * 0.25}, {r, h.X}, {0.07, h.X}}, 28, col)
				lathe(V3{sd * 0.012, 0, 0}, 'x', [][2]float64{{0.07, -0.01}, {0.065, 0.012}, {0.0, 0.013}}, 20, darkSteel) // «колокол»
			})
		}
		M(matSteel, func() {
			for i := 0; i < 4; i++ {
				a := float64(i)*math.Pi/2 + math.Pi/4
				scyl(V3{sd * (h.X + 0.01), math.Sin(a) * 0.05, math.Cos(a) * 0.05}, 'x', 0.006, 0.03, 0.001, steel, 8) // шпильки
			}
		})
	case "caliper_fl", "caliper_fr":
		M(matPaint, func() {
			rbox(V3{}, s, 0.016, col)
			rbox(V3{-sd * h.X * 0.5, 0, 0}, V3{s.X * 0.5, s.Y * 1.1, s.Z * 0.7}, 0.012, shade(col, 0.92))
		})
		M(matSteel, func() { scyl(V3{0, h.Y, 0.015}, 'y', 0.004, 0.012, 0.001, steel, 8) }) // штуцер прокачки
	case "rear_axle":
		M(matPaint, func() {
			scyl(V3{}, 'x', 0.032, s.X-0.06, 0.006, col, 14)                                                                       // чулки
			ellipsoid(V3{0, 0, 0.01}, 0.11, 0.1, 0.09, col)                                                                        // картер редуктора
			lathe(V3{0, 0, -0.06}, 'z', [][2]float64{{0.095, 0}, {0.09, -0.02}, {0.04, -0.03}, {0, -0.032}}, 20, shade(col, 1.05)) // крышка
			lathe(V3{0, 0, 0.09}, 'z', [][2]float64{{0.045, 0}, {0.03, 0.05}, {0.025, 0.07}}, 14, col)                             // хвостовик
			for _, sx := range []float64{1, -1} {
				scyl(V3{sx * (h.X - 0.03), 0, 0}, 'x', 0.05, 0.012, 0.003, shade(col, 1.05), 18) // фланцы
				rbox(V3{sx * 0.45, 0.04, 0}, V3{0.06, 0.012, 0.09}, 0.005, darkSteel)            // площадки рессор
			}
		})
	case "master_cyl":
		M(matCast, func() { scyl(V3{0, -0.02, 0}, 'z', 0.026, s.Z, 0.006, alu, 16) })
		M(matPlastic, func() {
			rbox(V3{0, 0.02, 0}, V3{0.1, 0.06, 0.1}, 0.012, sh(color.RGBA{220, 214, 190, 255})) // бачок
			scyl(V3{0, h.Y - 0.005, 0}, 'y', 0.022, 0.015, 0.004, sh(color.RGBA{40, 40, 42, 255}), 14)
		})
	case "steering_rack":
		M(matSteel, func() {
			scyl(V3{}, 'x', 0.02, s.X*0.55, 0.004, col, 14)
			scyl(V3{0.08, 0.02, 0.03}, 'y', 0.026, 0.07, 0.006, shade(col, 1.05), 14) // корпус шестерни
			for _, sx := range []float64{1, -1} {
				tube([]V3{{sx * 0.39, 0, 0}, {sx * h.X, 0, -0.02}}, 0.009, 8, steel, true) // рулевые тяги
			}
		})
		M(matRubber, func() {
			for _, sx := range []float64{1, -1} {
				var prof [][2]float64
				for i := 0; i <= 10; i++ {
					r := 0.017
					if i%2 == 1 {
						r = 0.026
					}
					prof = append(prof, [2]float64{r, sx * (0.275 + float64(i)*0.011)})
				}
				lathe(V3{}, 'x', prof, 14, rubber) // пыльники-гармошки
			}
		})
	case "fuel_tank":
		M(matSteel, func() {
			rbox(V3{}, V3{s.X, s.Y * 0.92, s.Z}, 0.05, col)
			rbox(V3{}, V3{s.X + 0.012, 0.01, s.Z + 0.012}, 0.004, shade(col, 1.1)) // шов
			tube([]V3{{0.35, h.Y - 0.04, -0.1}, {0.42, h.Y + 0.05, -0.12}, {0.45, h.Y + 0.12, -0.12}}, 0.025, 12, col, true)
		})
		M(matSteel, func() {
			for _, z := range []float64{-0.14, 0.14} {
				rbox(V3{0, -h.Y * 0.92, z}, V3{s.X + 0.02, 0.006, 0.03}, 0.002, darkSteel) // хомуты
			}
		})
	case "rad_hoses":
		M(matRubber, func() {
			top := E(-0.22, 0.72, 1.85)
			thermo := E(0.06, 0.75, 1.515)
			hose(top, V3{0, 0.3, -1}, thermo, V3{0.3, -0.3, -1}, 0.018, col)
			bot := E(0.24, 0.4, 1.85)
			pump := E(0.13, 0.5, 1.6)
			hose(bot, V3{0, 0, -1}, pump, V3{-0.5, 0.2, -1}, 0.018, col)
		})
		M(matSteel, func() {
			for _, p := range []V3{E(-0.22, 0.72, 1.82), E(0.06, 0.75, 1.54), E(0.24, 0.4, 1.82)} {
				scyl(p, 'z', 0.021, 0.01, 0.002, steel, 12) // хомуты
			}
		})
	case "wiring":
		M(matRubber, func() {
			bat := E(-0.55, 0.66, 1.55)
			mid := E(-0.36, 0.74, 1.3)
			pts := bez(bat, bat.Add(V3{0.1, 0.06, -0.08}), mid.Add(V3{0, 0, 0.15}), mid.Add(V3{0, 0, -0.2}), 10)
			tube(pts, 0.012, 8, sh(color.RGBA{24, 24, 26, 255}), true) // жгут в оплётке
			hose(mid.Add(V3{0, 0, -0.2}), V3{0, 0, -1}, E(-0.19, 0.48, 1.36), V3{0.3, -1, 0}, 0.005, sh(color.RGBA{200, 40, 36, 255}))
			hose(mid.Add(V3{0, 0, -0.18}), V3{0, 0, -1}, E(-0.17, 0.3, 0.7), V3{0.2, -1, -0.2}, 0.005, sh(color.RGBA{40, 80, 190, 255}))
			hose(mid.Add(V3{0, 0, 0.1}), V3{0.3, 0, 0.3}, E(0.17, 0.78, 1.03), V3{0.5, 0.2, -0.3}, 0.004, sh(color.RGBA{220, 200, 50, 255}))
		})
	case "driveshaft":
		M(matSteel, func() {
			scyl(V3{}, 'z', 0.03, s.Z-0.14, 0.005, col, 14)
			for _, sz := range []float64{1, -1} {
				z := sz * (h.Z - 0.05)
				scyl(V3{0, 0, z}, 'z', 0.034, 0.03, 0.006, shade(col, 0.9), 14)        // вилки
				rbox(V3{0, 0, z + sz*0.035}, V3{0.07, 0.014, 0.014}, 0.006, darkSteel) // крестовины
				rbox(V3{0, 0, z + sz*0.035}, V3{0.014, 0.07, 0.014}, 0.006, darkSteel)
			}
			rbox(V3{0, 0.03, 0.2}, V3{0.03, 0.006, 0.03}, 0.003, darkSteel) // балансир
		})
	case "exhaust_pipe":
		M(matRust, func() {
			// от коллектора вниз, под днищем назад, к глушителю
			start := E(0.25, 0.53, 1.03)
			// под днищем (пол на высоте 0.22) — не торчит в салон
			pts := append(bez(start, start.Add(V3{0, -0.24, -0.02}), E(0.3, 0.21, 0.85), E(0.3, 0.19, 0.6), 10), E(0.3, 0.19, -0.9))
			pts = append(pts, bez(E(0.3, 0.19, -0.9), E(0.3, 0.19, -1.05), E(0.4, 0.22, -1.1), E(0.4, 0.24, -1.29), 6)[1:]...)
			tube(pts, 0.022, 10, col, true)
		})
		M(matRubber, func() {
			for _, z := range []float64{0.2, -0.6} {
				p := E(0.3, 0.25, z)
				rbox(p.Add(V3{0, 0.04, 0}), V3{0.02, 0.05, 0.03}, 0.008, rubber) // подвесы
			}
		})
	case "muffler":
		M(matRust, func() {
			mPush()
			mScale(1, float32(s.Y/s.X), 1)
			lathe(V3{}, 'z', [][2]float64{{0.03, h.Z}, {h.X - 0.02, h.Z}, {h.X, h.Z - 0.025}, {h.X, -h.Z + 0.025}, {h.X - 0.02, -h.Z}, {0.03, -h.Z}}, 20, col)
			mPop()
			tube([]V3{{-0.04, 0, -h.Z + 0.02}, {-0.04, 0.008, -h.Z - 0.2}, {-0.04, 0.02, -h.Z - 0.31}}, 0.02, 10, col, true) // выхлопная труба: срез у края бампера
		})
	case "fuel_line":
		M(matRubber, func() {
			// от бака под днищем (пол на высоте 0.22) вперёд и вверх уже в моторном отсеке
			pts := []V3{{0, 0.1, -h.Z + 0.1}, {0, -0.1, -h.Z + 0.3}, {0, -0.11, h.Z + 0.05}, {0.03, -0.02, h.Z + 0.15}, {0.06, 0.12, h.Z + 0.22}}
			tube(pts, 0.006, 8, col, true)
		})
		M(matSteel, func() {
			for _, z := range []float64{-0.5, 0, 0.5} {
				scyl(V3{0, -0.105, z}, 'z', 0.009, 0.01, 0.002, steel, 8) // скобы
			}
		})
	case "brake_lines":
		M(matSteel, func() {
			pts := []V3{{h.X, -0.02, 0}, {h.X - 0.1, 0, 0}, {0.1, 0, 0}, {0.06, 0.02, 0.03}, {0.0, 0, 0}, {-h.X + 0.1, 0, 0}, {-h.X, -0.03, 0}, {-h.X, -0.25, 0.1}}
			tube(pts, 0.0035, 6, col, true)
			tube([]V3{{h.X, -0.02, 0}, {h.X, -0.25, 0.1}}, 0.0035, 6, col, true)
		})
	case "block":
		// блок как деталь «в руках»/на полу — тот же, что на стенде
		drawBlockHi(V3{}, col)
	case "turbo":
		M(matCast, func() {
			lathe(V3{0, 0, -0.035}, 'z', [][2]float64{{0.02, -0.03}, {0.07, -0.03}, {0.078, -0.01}, {0.078, 0.01}, {0.06, 0.03}, {0.02, 0.03}}, 22, sh(color.RGBA{120, 84, 60, 255}))
			tube([]V3{{-0.06, 0.02, -0.035}, {-0.08, 0.05, -0.035}, {-0.08, 0.08, -0.035}}, 0.025, 12, sh(color.RGBA{120, 84, 60, 255}), true)
		})
		M(matSteel, func() {
			lathe(V3{0, 0, 0.035}, 'z', [][2]float64{{0.02, -0.03}, {0.066, -0.028}, {0.072, -0.005}, {0.066, 0.02}, {0.04, 0.03}, {0.04, 0.06}, {0.036, 0.075}}, 22, alu)
			tube([]V3{{-0.06, 0.03, 0.04}, {-0.09, 0.03, 0.04}}, 0.022, 12, alu, true)
		})
	case "supercharger":
		// классический роторный нагнетатель («как на «Чарджере» из кино»): корпус из
		// полированного алюминия с рёбрами, спереди зубчатый шкив и широкий ремень к коленвалу,
		// сверху воздухозаборник-«ловушка». Торчит сквозь капот.
		polish := sh(color.RGBA{214, 216, 220, 255})
		M(matCast, func() {
			rbox(V3{0, -0.055, 0}, V3{0.24, 0.03, 0.34}, 0.006, alu) // проставка на впуск
		})
		M(matSteel, func() {
			for _, x := range []float64{-0.042, 0.042} {
				scyl(V3{x, 0.012, 0}, 'z', 0.068, 0.34, 0.012, polish, 26) // два «лепестка» корпуса — роторы внутри
			}
			rbox(V3{0, 0.012, 0}, V3{0.1, 0.136, 0.34}, 0.01, polish)
		})
		M(matChrome, func() {
			for _, z := range []float64{-0.178, 0.178} {
				rbox(V3{0, 0.012, z}, V3{0.25, 0.15, 0.022}, 0.01, polish) // торцевые крышки
			}
			for _, x := range []float64{-1.0, 1.0} {
				for i := 0; i < 5; i++ {
					y := -0.036 + float64(i)*0.02
					rbox(V3{x * 0.111, y, 0}, V3{0.008, 0.009, 0.31}, 0.003, polish) // рёбра вдоль корпуса
				}
			}
			// «ловушка» (воздухозаборник) сверху: чуть расширяется кверху, спереди сетка
			rbox(V3{0, 0.088, 0}, V3{0.2, 0.016, 0.26}, 0.005, polish)
			taperBox(0.096, [2]float64{0.085, 0.11}, [2]float64{0.095, 0.125}, 0.095, polish)
			rbox(V3{0, 0.193, 0}, V3{0.2, 0.012, 0.26}, 0.005, polish)
		})
		M(matPlastic, func() {
			rbox(V3{0, 0.142, 0.126}, V3{0.17, 0.08, 0.006}, 0.002, sh(color.RGBA{24, 24, 26, 255})) // сетка
			for i := 0; i < 5; i++ {
				rbox(V3{-0.068 + float64(i)*0.034, 0.142, 0.13}, V3{0.004, 0.078, 0.004}, 0.001, polish)
			}
		})
		// привод: длинный носок, зубчатый шкив, ремень вниз к шкиву на коленвале (впереди вентилятора)
		const beltZ = 0.45
		crankY := -0.11 - d.C.Y
		M(matSteel, func() {
			scyl(V3{0, 0.012, (0.19 + beltZ) / 2}, 'z', 0.03, beltZ-0.19, 0.004, polish, 16)
			lathe(V3{0, 0.012, beltZ}, 'z', [][2]float64{{0.02, -0.03}, {0.066, -0.03}, {0.066, 0.03}, {0.02, 0.03}}, 30, darkSteel)
			gearRing(V3{0, 0.012, beltZ}, 0.064, 0.071, 0.05, 36, darkSteel)
			lathe(V3{0, crankY, beltZ}, 'z', [][2]float64{{0.02, -0.03}, {0.074, -0.03}, {0.074, 0.03}, {0.02, 0.03}}, 30, darkSteel)
			gearRing(V3{0, crankY, beltZ}, 0.072, 0.079, 0.05, 40, darkSteel)
			scyl(V3{0, crankY, beltZ - 0.06}, 'z', 0.022, 0.09, 0.004, steel, 12) // проставка на шкив коленвала
		})
		M(matRubber, func() {
			var pts [][2]float64
			for _, c := range [][3]float64{{0, 0.012, 0.074}, {0, crankY, 0.082}} {
				for i := 0; i < 40; i++ {
					a := float64(i) / 40 * 2 * math.Pi
					pts = append(pts, [2]float64{c[0] + math.Cos(a)*c[2], c[1] + math.Sin(a)*c[2]})
				}
			}
			var path []V3
			for _, p := range convexHull(pts) {
				path = append(path, V3{p[0], p[1], beltZ})
			}
			path = append(path, path[0])
			ribbon(path, 0.046, 0.007, rubber) // широкий зубчатый ремень
		})
	case "whirlwind":
		// «Вихрь»: низкий корпус с поперечными рёбрами, шкив спереди и две трубы-«рупора» сверху
		M(matCast, func() {
			rbox(V3{0, -h.Y * 0.35, 0}, V3{s.X, s.Y * 0.65, s.Z}, 0.03, col)
			for i := 0; i < 8; i++ {
				z := -h.Z + 0.03 + float64(i)*(s.Z-0.06)/7
				rbox(V3{0, -h.Y * 0.3, z}, V3{s.X + 0.02, s.Y * 0.5, 0.008}, 0.004, shade(col, 0.9))
			}
		})
		M(matSteel, func() {
			lathe(V3{0, -h.Y * 0.4, h.Z + 0.02}, 'z', [][2]float64{{0.01, -0.015}, {0.07, -0.015}, {0.065, 0}, {0.07, 0.015}, {0.01, 0.015}}, 22, darkSteel)
			for _, dz := range []float64{-0.08, 0.08} {
				lathe(V3{0, h.Y * 0.2, dz}, 'y', [][2]float64{{0.04, -0.03}, {0.05, 0.0}, {0.062, 0.04}, {0.062, 0.05}, {0.05, 0.05}}, 18, chrome)
			}
		})
	case "nitro":
		M(matPaint, func() {
			r := s.Y / 2
			lathe(V3{}, 'x', [][2]float64{{0, -h.X * 0.95}, {r * 0.6, -h.X * 0.93}, {r, -h.X * 0.8}, {r, h.X * 0.75}, {r * 0.7, h.X * 0.9}, {r * 0.3, h.X * 0.95}}, 20, col)
			lathe(V3{}, 'x', [][2]float64{{r + 0.001, -0.08}, {r + 0.001, 0.08}}, 20, sh(color.RGBA{236, 236, 240, 255}))
		})
		M(matChrome, func() {
			scyl(V3{h.X * 0.97, 0, 0}, 'x', 0.02, 0.04, 0.004, chrome, 12)
			scyl(V3{h.X, 0.025, 0}, 'y', 0.012, 0.03, 0.003, sh(color.RGBA{200, 40, 40, 255}), 10)
		})
	case "wbar_frame":
		M(matSteel, func() {
			for _, sx := range []float64{0.38, -0.38} {
				tube([]V3{{sx * 0.6, 0.06, h.Z}, {sx * 0.85, 0.0, 0}, {sx, -0.05, -h.Z + 0.06}}, 0.025, 10, col, true)
				rbox(V3{sx, -0.08, -h.Z + 0.06}, V3{0.06, 0.1, 0.08}, 0.012, shade(col, 0.8))
			}
			tube([]V3{{-0.4, -0.03, -h.Z + 0.1}, {0.4, -0.03, -h.Z + 0.1}}, 0.022, 10, col, true)
			tube([]V3{{-0.25, 0.03, 0.05}, {0.25, 0.03, 0.05}}, 0.02, 10, col, true)
		})
	case "wbar_wheel_l", "wbar_wheel_r":
		M(matRubber, func() {
			r := math.Min(h.Y, h.Z)
			lathe(V3{}, 'x', [][2]float64{{r * 0.5, -h.X}, {r * 0.9, -h.X}, {r, -h.X * 0.6}, {r, h.X * 0.6}, {r * 0.9, h.X}, {r * 0.5, h.X}}, 18, rubber)
		})
		M(matSteel, func() { scyl(V3{}, 'x', math.Min(h.Y, h.Z)*0.5, s.X*0.9, 0.003, steel, 14) })
	case "slick_rl", "slick_rr":
		drawTyreHi(V3{}, s, sd, false, k)
		withMat(matPaint, 0, func() {
			ringOnSideN(V3{sd * s.X * 0.5, 0, 0}, sd, s.Y/2*0.9, s.Y/2*0.84, sh(color.RGBA{220, 200, 60, 255}))
		})
	default:
		if d.Shape == "wheel" {
			drawTyreHi(V3{}, s, sd, true, k)
			return
		}
		// запасной вариант: скруглённая коробка в материале по цвету
		M(matCast, func() { rbox(V3{}, s, math.Min(0.02, math.Min(h.X, math.Min(h.Y, h.Z))*0.5), col) })
	}
}

// convexHull — выпуклая оболочка точек на плоскости (обход против часовой).
func convexHull(p [][2]float64) [][2]float64 {
	// сортировка по x, затем y (простая вставками — точек немного)
	pts := append([][2]float64(nil), p...)
	for i := 1; i < len(pts); i++ {
		for j := i; j > 0 && (pts[j][0] < pts[j-1][0] || (pts[j][0] == pts[j-1][0] && pts[j][1] < pts[j-1][1])); j-- {
			pts[j], pts[j-1] = pts[j-1], pts[j]
		}
	}
	cr := func(o, a, b [2]float64) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	var h [][2]float64
	for _, q := range pts {
		for len(h) >= 2 && cr(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	lo := len(h) + 1
	for i := len(pts) - 2; i >= 0; i-- {
		q := pts[i]
		for len(h) >= lo && cr(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	return h[:len(h)-1]
}

// ribbon — плоская лента (ремень) по замкнутой ломаной в плоскости xy: ширина w вдоль z, толщина t.
func ribbon(path []V3, w, t float64, col color.RGBA) {
	n := len(path)
	for i := 0; i+1 < n; i++ {
		a, b := path[i], path[i+1]
		dir := nrm(b.Sub(a))
		out := V3{dir.Y, -dir.X, 0} // наружу при обходе против часовой
		up := V3{0, 0, 1}
		ao, bo := a.Add(out.Mul(t)), b.Add(out.Mul(t))
		quadN(a.Add(up.Mul(-w/2)), b.Add(up.Mul(-w/2)), b.Add(up.Mul(w/2)), a.Add(up.Mul(w/2)), out.Mul(-1), out.Mul(-1), out.Mul(-1), out.Mul(-1), col)
		quadN(ao.Add(up.Mul(-w/2)), bo.Add(up.Mul(-w/2)), bo.Add(up.Mul(w/2)), ao.Add(up.Mul(w/2)), out, out, out, out, col)
		quadN(a.Add(up.Mul(w/2)), b.Add(up.Mul(w/2)), bo.Add(up.Mul(w/2)), ao.Add(up.Mul(w/2)), up, up, up, up, col)
		quadN(a.Add(up.Mul(-w/2)), b.Add(up.Mul(-w/2)), bo.Add(up.Mul(-w/2)), ao.Add(up.Mul(-w/2)), up.Mul(-1), up.Mul(-1), up.Mul(-1), up.Mul(-1), col)
	}
}

// gearRing — зубчатый венец вокруг оси z: зубья между радиусами r0 и r1, толщина l.
func gearRing(c V3, r0, r1, l float64, teeth int, col color.RGBA) {
	cs := circle(teeth * 2)
	for i := 0; i < teeth*2; i++ {
		r := r0
		if i%2 == 0 {
			r = r1
		}
		a0 := V3{c.X + cs[2*i]*r0, c.Y + cs[2*i+1]*r0, 0}
		a1 := V3{c.X + cs[2*i+2]*r0, c.Y + cs[2*i+3]*r0, 0}
		b0 := V3{c.X + cs[2*i]*r, c.Y + cs[2*i+1]*r, 0}
		b1 := V3{c.X + cs[2*i+2]*r, c.Y + cs[2*i+3]*r, 0}
		n := V3{cs[2*i] + cs[2*i+2], cs[2*i+1] + cs[2*i+3], 0}
		n = nrm(n)
		for _, z := range []float64{-l / 2, l / 2} {
			fz := V3{0, 0, sign(z)}
			quadN(a0.Add(V3{0, 0, z + c.Z}), a1.Add(V3{0, 0, z + c.Z}), b1.Add(V3{0, 0, z + c.Z}), b0.Add(V3{0, 0, z + c.Z}), fz, fz, fz, fz, col)
		}
		quadN(b0.Add(V3{0, 0, -l/2 + c.Z}), b1.Add(V3{0, 0, -l/2 + c.Z}), b1.Add(V3{0, 0, l/2 + c.Z}), b0.Add(V3{0, 0, l/2 + c.Z}), n, n, n, n, col)
		if i%2 == 0 {
			// боковины зуба
			s0 := nrm(V3{-cs[2*i+1], cs[2*i], 0})
			quadN(a0.Add(V3{0, 0, -l/2 + c.Z}), b0.Add(V3{0, 0, -l/2 + c.Z}), b0.Add(V3{0, 0, l/2 + c.Z}), a0.Add(V3{0, 0, l/2 + c.Z}), s0, s0, s0, s0, col)
			quadN(a1.Add(V3{0, 0, -l/2 + c.Z}), b1.Add(V3{0, 0, -l/2 + c.Z}), b1.Add(V3{0, 0, l/2 + c.Z}), a1.Add(V3{0, 0, l/2 + c.Z}), s0, s0, s0, s0, col)
		}
	}
}

// ringOnSideN — плоское кольцо на боковине (ось x).
func ringOnSideN(c V3, sd, rOut, rIn float64, col color.RGBA) {
	const n = 32
	nn := V3{sd, 0, 0}
	for i := 0; i < n; i++ {
		a0 := float64(i) / n * 2 * math.Pi
		a1 := float64(i+1) / n * 2 * math.Pi
		p := func(a, r float64) V3 { return V3{c.X, c.Y + math.Sin(a)*r, c.Z + math.Cos(a)*r} }
		quadN(p(a0, rIn), p(a1, rIn), p(a1, rOut), p(a0, rOut), nn, nn, nn, nn, col)
	}
}

// drawTyreHi — колесо: шина с округлыми плечами и выпуклой боковиной, протектор, диск с ободом,
// спицами, колпачком и гайками. Ось — X, sd — какая сторона наружу.
func drawTyreHi(c V3, s V3, sd float64, tread bool, k float64) {
	r := s.Y / 2
	w := s.X
	tyre := shade(color.RGBA{34, 34, 37, 255}, k)
	rim := shade(rimCol, k)
	dark := shade(rimDark, k)
	withMat(matRubber, curPartWear, func() {
		hw := w / 2
		ri := r * 0.66
		prof := [][2]float64{{ri, -hw * 0.9}, {r * 0.8, -hw * 1.0}, {r * 0.93, -hw * 0.94}, {r * 0.985, -hw * 0.72}, {r, -hw * 0.45}, {r, hw * 0.45}, {r * 0.985, hw * 0.72}, {r * 0.93, hw * 0.94}, {r * 0.8, hw * 1.0}, {ri, hw * 0.9}}
		for i := range prof {
			prof[i][1] = prof[i][1] * sd
		}
		lathe(c, 'x', prof, 36, tyre)
		if tread && !lodFar {
			// шашки протектора с канавками
			const n = 30
			for i := 0; i < n; i++ {
				mPush()
				mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
				mRotate(float32(float64(i)*360/n), 1, 0, 0)
				off := 0.0
				if i%2 == 1 {
					off = w * 0.05
				}
				drawBox(V3{-w*0.22 + off, r * 0.995, 0}, V3{w * 0.34, r * 0.035, r * 0.12}, shade(tyre, 0.85))
				drawBox(V3{w*0.22 + off, r * 0.995, 0}, V3{w * 0.34, r * 0.035, r * 0.12}, shade(tyre, 0.85))
				mPop()
			}
		}
	})
	face := c.X + sd*(w*0.5+0.02)
	rimR := r * 0.64
	withMat(matSteel, curPartWear*0.6, func() {
		// бочка обода, закраина, «тарелка» диска
		lathe(V3{c.X, c.Y, c.Z}, 'x', [][2]float64{{rimR * 0.97, -sd * w * 0.4}, {rimR * 0.97, sd * w * 0.3}, {rimR * 1.04, sd * (w*0.5 + 0.012)}, {rimR * 1.02, sd * (w*0.5 + 0.024)}, {rimR * 0.92, sd * (w*0.5 + 0.02)}, {rimR * 0.86, sd * (w*0.5 + 0.002)}}, 30, rim)
		lathe(V3{c.X, c.Y, c.Z}, 'x', [][2]float64{{rimR * 0.86, sd * (w*0.5 - 0.012)}, {rimR * 0.3, sd * (w*0.5 - 0.012)}}, 30, dark)
		// пять спиц
		for kk := 0; kk < 5; kk++ {
			mPush()
			mTranslate(float32(face-sd*0.014), float32(c.Y), float32(c.Z))
			mRotate(float32(float64(kk)*72), 1, 0, 0)
			prism(V3{0, rimR * 0.55, 0}, 'x', [][2]float64{{-rimR * 0.13, -rimR * 0.36}, {rimR * 0.13, -rimR * 0.36}, {rimR * 0.08, rimR * 0.34}, {-rimR * 0.08, rimR * 0.34}}, 0.022, rim)
			mPop()
		}
		lathe(V3{face, c.Y, c.Z}, 'x', [][2]float64{{rimR * 0.34, -sd * 0.02}, {rimR * 0.32, sd * 0.004}, {rimR * 0.2, sd * 0.014}, {0, sd * 0.016}}, 20, shade(rim, 1.05))
	})
	withMat(matChrome, curPartWear*0.5, func() {
		for kk := 0; kk < 5; kk++ {
			a := float64(kk)*2*math.Pi/5 + math.Pi/5
			hexNut(V3{face + sd*0.004, c.Y + math.Sin(a)*rimR*0.21, c.Z + math.Cos(a)*rimR*0.21}, 'x', 0.011, 0.016, shade(color.RGBA{200, 202, 208, 255}, k))
		}
	})
}

// drawBlockHi — блок цилиндров: литьё со скруглёнными рёбрами, гильзы и колодцы,
// заглушки рубашки, рёбра жёсткости и опоры на резиновых подушках.
func drawBlockHi(c V3, col color.RGBA) {
	if curV8 {
		drawV8BlockHi(c, col)
		return
	}
	h := blockS.Half()
	t := 0.026
	withMat(matCast, curPartWear, func() {
		rbox(V3{c.X + h.X - t/2, c.Y, c.Z}, V3{t, blockS.Y, blockS.Z}, 0.01, col)
		rbox(V3{c.X - h.X + t/2, c.Y, c.Z}, V3{t, blockS.Y, blockS.Z}, 0.01, col)
		rbox(V3{c.X, c.Y, c.Z + h.Z - t/2}, V3{blockS.X, blockS.Y, t}, 0.01, col)
		rbox(V3{c.X, c.Y, c.Z - h.Z + t/2}, V3{blockS.X, blockS.Y, t}, 0.01, col)
		// юбка книзу шире: картер
		rbox(V3{c.X, c.Y - h.Y + 0.03, c.Z}, V3{blockS.X + 0.02, 0.06, blockS.Z}, 0.012, shade(col, 0.95))
		for i := 0; i < 4; i++ {
			z := -0.18 + float64(i)*0.12
			torus(V3{c.X, c.Y + h.Y - 0.006, c.Z + z}, 'y', 0.047, 0.007, 22, 5, shade(col, 1.06)) // торец гильзы
			if i < 3 {
				rbox(V3{c.X, c.Y + 0.05, c.Z + z + 0.06}, V3{blockS.X - 0.04, 0.2, 0.012}, 0.004, shade(col, 0.8))
			}
			for _, sx := range []float64{1, -1} {
				rbox(V3{c.X + sx*(h.X+0.004), c.Y - 0.02, c.Z + z + 0.06}, V3{0.01, blockS.Y * 0.8, 0.016}, 0.005, shade(col, 0.96)) // рёбра
			}
		}
		// бобышка масляного фильтра
		scyl(V3{c.X + h.X + 0.01, c.Y - 0.05, c.Z + 0.05}, 'x', 0.035, 0.02, 0.005, col, 16)
	})
	withMat(matSteel, curPartWear, func() {
		for _, z := range []float64{-0.12, 0.0, 0.12} {
			for _, sx := range []float64{1, -1} {
				lathe(V3{c.X + sx*(h.X+0.005), c.Y + 0.02, c.Z + z}, 'x', [][2]float64{{0.016, -sx * 0.004}, {0.016, sx * 0.002}, {0.012, sx * 0.004}, {0, sx * 0.004}}, 14, shade(color.RGBA{180, 150, 90, 255}, 1)) // заглушки
			}
		}
	})
	withMat(matRubber, curPartWear, func() {
		for _, sx := range []float64{1, -1} {
			rbox(V3{c.X + sx*(h.X+0.022), c.Y - 0.08, c.Z}, V3{0.044, 0.05, 0.36}, 0.012, shade(col, 0.7))
			scyl(V3{c.X + sx*(h.X+0.03), c.Y - 0.11, c.Z}, 'y', 0.03, 0.03, 0.008, shade(color.RGBA{30, 30, 32, 255}, 1), 14) // подушки
		}
	})
}

// drawV8BlockHi — V-образная восьмёрка: картер и два наклонных ряда.
func drawV8BlockHi(c V3, col color.RGBA) {
	withMat(matCast, curPartWear, func() {
		rbox(V3{c.X, c.Y - 0.11, c.Z}, V3{0.38, 0.12, 0.52}, 0.02, col)
		for _, sx := range []float64{1, -1} {
			pushBank(c, sx)
			rbox(V3{0.0725, 0.135, 0}, V3{0.025, 0.27, 0.52}, 0.01, col)
			rbox(V3{-0.0725, 0.135, 0}, V3{0.025, 0.27, 0.52}, 0.01, col)
			rbox(V3{0, 0.135, 0.2475}, V3{0.17, 0.27, 0.025}, 0.01, col)
			rbox(V3{0, 0.135, -0.2475}, V3{0.17, 0.27, 0.025}, 0.01, col)
			for i := 0; i < 4; i++ {
				z := -0.18 + float64(i)*0.12
				torus(V3{0, 0.262, z}, 'y', 0.052, 0.007, 20, 5, shade(col, 1.06))
				if i < 3 {
					rbox(V3{0, 0.12, z + 0.06}, V3{0.12, 0.22, 0.012}, 0.004, shade(col, 0.8))
				}
			}
			mPop()
			rbox(V3{c.X + sx*0.21, c.Y - 0.08, c.Z}, V3{0.04, 0.05, 0.36}, 0.012, shade(col, 0.7))
		}
	})
	withMat(matPaint, 0, func() {
		rbox(V3{c.X, c.Y + 0.02, c.Z + 0.25}, V3{0.06, 0.03, 0.006}, 0.002, color.RGBA{230, 200, 60, 255})
	})
}

// drawV8PartHi — головки, клапанные крышки и поршни V8 — по одной на ряд.
func drawV8PartHi(d *PartDef, c V3, col color.RGBA) {
	base := V3{c.X - d.C.X, c.Y - d.C.Y, c.Z - d.C.Z}
	for _, sx := range []float64{1, -1} {
		pushBank(base, sx)
		switch {
		case strings.HasPrefix(d.ID, "piston"):
			withMat(matSteel, curPartWear, func() {
				lathe(V3{0, 0.17, d.C.Z}, 'y', [][2]float64{{0, 0.04}, {0.043, 0.04}, {0.045, 0.036}, {0.045, -0.035}, {0.04, -0.04}}, 16, col)
				scyl(V3{0, 0.08, d.C.Z}, 'y', 0.011, 0.12, 0.002, cMetal, 8)
			})
		case d.ID == "head_gasket":
			withMat(matSteel, curPartWear, func() { rbox(V3{0, 0.276, 0}, V3{0.17, 0.012, 0.52}, 0.003, col) })
		case d.ID == "cyl_head":
			withMat(matCast, curPartWear, func() {
				rbox(V3{0, 0.34, 0}, V3{0.18, 0.11, 0.52}, 0.014, col)
				for i := 0; i < 4; i++ {
					scyl(V3{0.09, 0.33, -0.18 + float64(i)*0.12}, 'x', 0.018, 0.02, 0.004, shade(col, 1.06), 12)
				}
			})
		case d.ID == "camshaft":
			withMat(matSteel, curPartWear, func() { scyl(V3{0, 0.41, 0}, 'z', 0.022, 0.5, 0.003, col, 12) })
		case d.ID == "rocker_cover":
			withMat(matPaint, curPartWear, func() {
				rbox(V3{0, 0.45, 0}, V3{0.16, 0.06, 0.5}, 0.02, color.RGBA{180, 30, 30, 255})
				for i := -1; i <= 1; i++ {
					rbox(V3{float64(i) * 0.04, 0.481, 0}, V3{0.01, 0.01, 0.42}, 0.004, color.RGBA{196, 40, 40, 255})
				}
			})
			withMat(matChrome, 0, func() {
				for i := 0; i < 4; i++ {
					scyl(V3{0, 0.485, -0.18 + float64(i)*0.12}, 'y', 0.012, 0.01, 0.003, cAlu, 10)
				}
			})
		}
		mPop()
	}
	if d.ID == "rocker_cover" {
		withMat(matPaint, 0, func() {
			rbox(V3{base.X, base.Y + 0.38, base.Z + 0.24}, V3{0.07, 0.03, 0.006}, 0.002, color.RGBA{230, 200, 60, 255})
		})
	}
}
