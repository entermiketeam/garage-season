package main

import (
	"image/color"
	"math"
	"strings"
)

// Внешний вид машин: износ деталей, ржавчина кузова, скруглённые панели с настоящей краской,
// мягкие сиденья, гладкий руль, разные фары у разных кузовов и «въезд» детали на место при установке.

// quantCol — цвет, огрублённый до ступеней (для ключа кэша: иначе каждое изменение
// износа давало бы новую сетку).
func quantCol(c color.RGBA) color.RGBA {
	q := func(v uint8) uint8 { return v / 12 * 12 }
	return color.RGBA{q(c.R), q(c.G), q(c.B), c.A}
}

// condWear — износ по состоянию детали: новая (1) — 0, убитая (0) — 1.
func condWear(cond float64) float64 { return clamp((0.92-cond)/0.82, 0, 1) }

// ---------- установка детали ----------

const installTime = 0.38 // с — деталь подводится к месту и садится на крепёж

// mountDir — откуда деталь подводят к месту (по стороне, где у неё болты).
func mountDir(d *PartDef) V3 {
	switch d.Layout {
	case "front":
		return V3{0, 0, 1}
	case "back", "bell":
		return V3{0, 0, -1}
	case "side+":
		return V3{1, 0, 0}
	case "side-":
		return V3{-1, 0, 0}
	case "wheel":
		return V3{sign(d.C.X), 0, 0}
	case "underside", "bottom":
		return V3{0, -1, 0}
	}
	return V3{0, 1, 0}
}

// installSlide — пока деталь «садится» на место, она немного не доехала (плавно, с дотяжкой).
func (gm *Game) installSlide(d *PartDef, p Pose) Pose {
	t, ok := gm.instAnim[d.ID]
	if !ok || t <= 0 {
		return p
	}
	k := t / installTime // 1 → 0
	e := k * k * (3 - 2*k)
	dist := 0.16
	if d.ID == "block" {
		dist = 0.35 // двигатель опускается тельфером
	}
	if d.Shape == "wheel" || d.Shape == "slick" {
		dist = 0.12
	}
	off := mountDir(d).Mul(dist * e)
	return p.Then(Pose{P: off})
}

func (gm *Game) installTick(dt float64) {
	for id, t := range gm.instAnim {
		if t -= dt; t <= 0 {
			delete(gm.instAnim, id)
		} else {
			gm.instAnim[id] = t
		}
	}
}

// ---------- кузов ----------

type panelKey struct {
	s   V3
	r   float64
	mat [2]int
	seg bool
}

var white = color.RGBA{255, 255, 255, 255}

// rboxCached — скруглённая коробка через кэш сеток (панели кузова рисуются каждый кадр).
// Сетка белая, цвет — подкраской: машина пачкается, а сетки не строятся заново.
func rboxCached(c, s V3, r float64, col color.RGBA) {
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	drawMeshTint(panelKey{s, r, [2]int{curMat, curWear}, lodFar}, white, col, func() { rbox(V3{}, s, r, white) })
	mPop()
}

// paintPanel — панель кузова со скруглёнными кромками и настоящей краской (лак, металлик, ржавчина).
func paintPanel(cd *CarData, min, max V3, col color.RGBA, metal bool) {
	sz := max.Sub(min)
	r := math.Min(0.011, 0.5*math.Min(sz.X, math.Min(sz.Y, sz.Z)))
	m := matPaint
	if metal {
		m = matMetallic
	}
	rust := cd.Rust
	if panelRust >= 0 {
		rust = panelRust // деталь кузова со своей ржавчиной (rust.go)
	}
	withMat(m, rust, func() { rboxCached(min.Add(max).Mul(0.5), sz, r, col) })
}

// carHalfLen — полудлина машины (у длинного кузова «Торвала» корма дальше).
func carHalfLen(cd *CarData) float64 {
	if longBed(cd) {
		return 2.38
	}
	return 2.1
}

// ---------- сиденья и руль ----------

type seatKey struct {
	c, s    V3
	col     color.RGBA
	wear    int
	bench   bool
	upright bool
}

// partBodyFor — кузов машины, которая сейчас рисуется.
var partBodyFor string

// seatUpright — в кабине пикапа спинка почти вертикальная (сзади сразу стенка кабины).
func seatUpright() bool { return partBodyFor == "pickup" }

// seatBack — где у спинки ось наклона (сдвиг вперёд) и сам наклон, градусы.
func seatBack(upright bool) (float64, float32) {
	if upright {
		return 0.1, -4
	}
	return 0, -12
}

// drawSeatHi — мягкое сиденье: скруглённые подушки, валики, спинка, подголовник на штырях.
// У «Торвала» — половина старого дивана без подголовника, винил в трещинах и пятнах.
func drawSeatHi(c, s V3, col color.RGBA) {
	bench := partModelFor == "n150"
	upright := seatUpright()
	key := seatKey{c, s, quantCol(col), int(clamp(curPartWear*6+0.5, 0, 6)), bench, upright}
	drawMesh(key, func() {
		y0 := c.Y - s.Y/2
		rail := color.RGBA{60, 60, 64, 255}
		withMat(matSteel, curPartWear, func() {
			for _, sx := range []float64{-0.17, 0.17} {
				rbox(V3{c.X + sx, y0 + 0.03, c.Z}, V3{0.04, 0.05, s.Z}, 0.01, rail)
				rbox(V3{c.X + sx, y0 + 0.09, c.Z + 0.02}, V3{0.05, 0.08, 0.05}, 0.01, rail)
			}
		})
		mat := matFabric
		if bench {
			mat = matVinyl
		}
		withMat(mat, curPartWear, func() {
			if bench {
				// диван: широкая плоская подушка и прямая спинка, швы-«рёбра»
				rbox(V3{c.X, y0 + 0.2, c.Z + 0.02}, V3{s.X + 0.04, 0.13, s.Z - 0.04}, 0.05, col)
				for i := -2; i <= 2; i++ {
					rbox(V3{c.X + float64(i)*0.1, y0 + 0.268, c.Z + 0.02}, V3{0.012, 0.01, s.Z - 0.1}, 0.004, shade(col, 0.8))
				}
				mPush()
				mTranslate(float32(c.X), float32(y0+0.26), float32(c.Z-s.Z/2+0.16))
				mRotate(-4, 1, 0, 0)
				rbox(V3{0, 0.27, 0}, V3{s.X + 0.04, 0.54, 0.13}, 0.05, col)
				for i := -2; i <= 2; i++ {
					rbox(V3{float64(i) * 0.1, 0.27, 0.066}, V3{0.012, 0.46, 0.01}, 0.004, shade(col, 0.8))
				}
				mPop()
				return
			}
			rbox(V3{c.X, y0 + 0.19, c.Z + 0.03}, V3{s.X - 0.08, 0.11, s.Z - 0.06}, 0.04, col)
			for _, sx := range []float64{-1, 1} {
				rbox(V3{c.X + sx*(s.X/2-0.04), y0 + 0.21, c.Z + 0.03}, V3{0.08, 0.15, s.Z - 0.06}, 0.035, shade(col, 0.88))
			}
			fwd, tilt := seatBack(upright)
			mPush()
			mTranslate(float32(c.X), float32(y0+0.24), float32(c.Z-s.Z/2+0.07+fwd))
			mRotate(tilt, 1, 0, 0)
			rbox(V3{0, 0.30, 0}, V3{s.X - 0.06, 0.58, 0.10}, 0.045, col)
			for _, sx := range []float64{-1, 1} {
				rbox(V3{sx * (s.X/2 - 0.04), 0.28, 0.03}, V3{0.08, 0.52, 0.12}, 0.035, shade(col, 0.88))
			}
			rbox(V3{0, 0.71, 0}, V3{0.26, 0.15, 0.09}, 0.04, shade(col, 0.96))
			mPop()
		})
		if !bench {
			withMat(matChrome, curPartWear, func() {
				fwd, tilt := seatBack(upright)
				mPush()
				mTranslate(float32(c.X), float32(y0+0.24), float32(c.Z-s.Z/2+0.07+fwd))
				mRotate(tilt, 1, 0, 0)
				for _, sx := range []float64{-0.07, 0.07} {
					scyl(V3{sx, 0.62, 0}, 'y', 0.007, 0.08, 0.001, cMetal, 8)
				}
				mPop()
			})
		}
	})
}

// drawSteeringWheelHi — руль: гладкий обод-тор, спицы, ступица с сигналом, колонка.
// У «Торвала» — большой тонкий руль с двумя спицами.
func drawSteeringWheelHi(c V3, r float64, col color.RGBA) {
	const tilt = 22.0
	big := partModelFor == "n150"
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	mRotate(tilt, 1, 0, 0)
	// колонка не вращается
	drawMesh(partMeshKey{"steer_col", col, 0, 0, false, ""}, func() {
		withMat(matPlastic, 0, func() {
			scyl(V3{0, 0, 0.19}, 'z', 0.024, 0.3, 0.004, cDark, 12)
			scyl(V3{0, 0, 0.17}, 'z', 0.044, 0.1, 0.012, color.RGBA{40, 40, 44, 255}, 14)
		})
	})
	mRotate(float32(curSteer*180/math.Pi), 0, 0, 1)
	rr := r
	if big {
		rr = r * 1.12
	}
	col = quantCol(col)
	drawMesh(partMeshKey{"steer_rim", col, rr, int(clamp(curPartWear*6+0.5, 0, 6)), big, ""}, func() {
		rim := shade(col, 1.15)
		withMat(matVinyl, curPartWear, func() {
			thick := 0.019
			if big {
				thick = 0.013
			}
			torus(V3{}, 'z', rr, thick, 40, 10, rim)
		})
		withMat(matPaint, 0, func() {
			ellipsoid(V3{0, rr, 0}, 0.02, 0.012, 0.02, color.RGBA{200, 60, 40, 255}) // метка «12 часов»
		})
		withMat(matPlastic, curPartWear, func() {
			spoke := color.RGBA{70, 72, 78, 255}
			angles := []float64{0, math.Pi, 1.5 * math.Pi}
			if big {
				angles = []float64{-0.25, math.Pi + 0.25}
			}
			for _, a := range angles {
				e := V3{math.Cos(a) * rr * 0.97, math.Sin(a) * rr * 0.97, 0}
				tube([]V3{{math.Cos(a) * 0.04, math.Sin(a) * 0.04, 0.02}, {math.Cos(a) * rr * 0.5, math.Sin(a) * rr * 0.5, 0.008}, e}, 0.012, 8, spoke, true)
			}
			scyl(V3{0, 0, 0.02}, 'z', 0.055, 0.05, 0.015, cDark, 18)
			scyl(V3{0, 0, -0.008}, 'z', 0.045, 0.014, 0.006, color.RGBA{30, 30, 32, 255}, 18)
		})
	})
	mPop()
}

// ---------- фары разных машин ----------

// lampStyle — какие фары у кузова без отдельной «модели».
func lampStyle(cd *CarData) string {
	switch cd.Body {
	case "sedan4":
		return "rect"
	case "wagon":
		return "twinsq"
	case "pickup":
		return "square"
	case "bus":
		return "biground"
	}
	return "round"
}

// drawStockFront — морда машин «Стриж»: у каждого кузова своя решётка и свои фары.
func drawStockFront(cd *CarData) {
	chrome := color.RGBA{208, 210, 216, 255}
	black := color.RGBA{24, 24, 26, 255}
	lens := color.RGBA{240, 236, 214, 255}
	amber := color.RGBA{236, 156, 50, 255}
	withChrome := func(f func()) { withMat(matChrome, frontWear(cd, 0.8), f) }
	grille := func(f func()) { frontGroup(cd, "grille", f, nil) }
	span := func(sx, a, b float64) (float64, float64) {
		x0, x1 := sx*a, sx*b
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		return x0, x1
	}
	switch lampStyle(cd) {
	case "rect":
		// широкие прямоугольные фары, решётка с вертикальными прутьями
		grille(func() {
			withChrome(func() { drawBoxMM(V3{-0.37, 0.58, 2.03}, V3{0.37, 0.76, 2.044}, chrome) })
			drawBoxMM(V3{-0.35, 0.595, 2.044}, V3{0.35, 0.745, 2.048}, black)
			withChrome(func() {
				for i := 0; i < 9; i++ {
					x := -0.32 + float64(i)*0.08
					drawBoxMM(V3{x - 0.006, 0.6, 2.048}, V3{x + 0.006, 0.74, 2.053}, chrome)
				}
			})
		})
		for _, sx := range []float64{1, -1} {
			x0, x1 := span(sx, 0.4, 0.74)
			frontLamp(cd, sx, func() {
				withChrome(func() { drawBoxMM(V3{x0 - 0.012, 0.59, 2.024}, V3{x1 + 0.012, 0.75, 2.042}, chrome) })
				withMat(matLamp, 0, func() {
					boxLightFront(cd, V3{x0, 0.605, 2.03}, V3{x1, 0.735, 2.052}, lens, lightState(cd, sx, false, 0))
				})
			}, func() { socketBox(V3{x0 - 0.012, 0.59, 0}, V3{x1 + 0.012, 0.75, 0}) })
			frontBody(func() {
				withMat(matLamp, 0, func() { drawBoxMM(V3{x0 + 0.02, 0.47, 2.03}, V3{x1 - 0.12, 0.51, 2.044}, amber) })
			})
		}
	case "twinsq", "square":
		twin := lampStyle(cd) == "twinsq"
		// решётка «сеткой»: универсал — мелкая, пикап — крупная
		cell := 0.06
		if !twin {
			cell = 0.09
		}
		grille(func() {
			for x := -0.33; x <= 0.331; x += cell {
				withChrome(func() { drawBoxMM(V3{x - 0.005, 0.47, 2.03}, V3{x + 0.005, 0.77, 2.05}, chrome) })
			}
			for y := 0.49; y <= 0.771; y += cell {
				drawBoxMM(V3{-0.34, y - 0.005, 2.03}, V3{0.34, y + 0.005, 2.049}, shade(chrome, 0.85))
			}
		})
		for _, sx := range []float64{1, -1} {
			if twin {
				frontLamp(cd, sx, func() {
					for _, xx := range []float64{0.47, 0.64} {
						x0, x1 := span(sx, xx-0.07, xx+0.07)
						withChrome(func() { drawBoxMM(V3{x0 - 0.01, 0.59, 2.024}, V3{x1 + 0.01, 0.75, 2.04}, chrome) })
						withMat(matLamp, 0, func() { boxLightFront(cd, V3{x0, 0.6, 2.03}, V3{x1, 0.74, 2.05}, lens, lightState(cd, sx, false, 0)) })
					}
				}, func() {
					for _, xx := range []float64{0.47, 0.64} {
						x0, x1 := span(sx, xx-0.07, xx+0.07)
						socketBox(V3{x0 - 0.01, 0.59, 0}, V3{x1 + 0.01, 0.75, 0})
					}
				})
				continue
			}
			x0, x1 := span(sx, 0.44, 0.72)
			frontLamp(cd, sx, func() {
				withChrome(func() { drawBoxMM(V3{x0 - 0.014, 0.55, 2.024}, V3{x1 + 0.014, 0.79, 2.04}, chrome) })
				withMat(matLamp, 0, func() {
					boxLightFront(cd, V3{x0, 0.565, 2.03}, V3{x1, 0.775, 2.05}, lens, lightState(cd, sx, false, 0))
				})
			}, func() { socketBox(V3{x0 - 0.014, 0.55, 0}, V3{x1 + 0.014, 0.79, 0}) })
			frontBody(func() {
				withMat(matLamp, 0, func() { drawBoxMM(V3{x0, 0.46, 2.03}, V3{x1, 0.52, 2.045}, amber) })
			})
		}
	case "biground":
		for _, sx := range []float64{1, -1} {
			c := V3{sx * 0.58, 0.68, 2.035}
			frontLamp(cd, sx, func() {
				withChrome(func() { scyl(c, 'z', 0.12, 0.025, 0.008, chrome, 24) })
				withMat(matLamp, 0, func() {
					drawRoundLight(cd, V3{sx * 0.58, 0.68, 2.05}, 0.1, 0.03, lens, 20, lightState(cd, sx, false, 0))
				})
			}, func() { socketRound(c, 0.12) })
		}
		grille(func() {
			for i := 0; i < 4; i++ {
				y := 0.5 + float64(i)*0.06
				withChrome(func() { drawBoxMM(V3{-0.3, y, 2.03}, V3{0.3, y + 0.014, 2.05}, chrome) })
			}
		})
	default:
		// классика: круглые фары в хромовых ободках, решётка из горизонтальных планок
		grille(func() {
			for i := 0; i < 5; i++ {
				y := 0.49 + float64(i)*0.06
				withChrome(func() { drawBoxMM(V3{-0.34, y, 2.03}, V3{0.34, y + 0.016, 2.05}, chrome) })
			}
		})
		for _, sx := range []float64{1, -1} {
			c := V3{sx * 0.58, 0.66, 2.03}
			frontLamp(cd, sx, func() {
				withChrome(func() { scyl(c, 'z', 0.098, 0.02, 0.006, chrome, 22) })
				withMat(matLamp, 0, func() {
					drawRoundLight(cd, V3{sx * 0.58, 0.66, 2.045}, 0.08, 0.03, lens, 18, lightState(cd, sx, false, 0))
				})
			}, func() { socketRound(c, 0.098) })
			frontBody(func() {
				withMat(matLamp, 0, func() { drawBoxMM(V3{sx*0.58 - 0.05, 0.47, 2.03}, V3{sx*0.58 + 0.05, 0.52, 2.045}, amber) })
			})
		}
	}
}

// underHood — деталь под закрытым капотом: её не видно, рисуем попроще.
func underHood(cd *CarData, d *PartDef) bool {
	if rearEngine(cd) {
		return ficaUnderLid(cd, d)
	}
	if !cd.In("hood") || cd.HoodOpen > 0.03 || d.ID == "supercharger" || d.ID == "whirlwind" {
		return false // нагнетатели торчат сквозь капот — их видно всегда
	}
	if d.View == ViewEngine {
		return true
	}
	switch d.ID {
	case "radiator", "battery", "rad_hoses", "wiring", "master_cyl", "strut_fl", "strut_fr", "brake_lines":
		return true
	}
	return false
}

// drawGearLever — рычаг КПП: из чехла на тоннеле длинной «кочергой» назад, к водителю.
func drawGearLever(cd *CarData) {
	if !lodHi {
		drawLimb(V3{0, 0.52, 0.6}, V3{0, 0.72, 0.29}, 0.008, 0.008, cMetal)
		drawSphereS(V3{0, 0.735, 0.28}, 0.022, 0.024, 0.022, color.RGBA{24, 24, 26, 255})
		return
	}
	drawMesh(partMeshKey{"gearlever", color.RGBA{}, 0, int(clamp(cd.Rust*6, 0, 6)), false, ""}, func() {
		withMat(matRubber, cd.Rust, func() {
			lathe(V3{0, 0.48, 0.6}, 'y', [][2]float64{{0.05, 0}, {0.045, 0.012}, {0.036, 0.018}, {0.03, 0.03}, {0.02, 0.036}, {0.012, 0.05}}, 14, color.RGBA{28, 28, 30, 255})
		})
		withMat(matChrome, cd.Rust*0.8, func() {
			tube([]V3{{0, 0.5, 0.6}, {0, 0.6, 0.5}, {0, 0.68, 0.38}, {0, 0.72, 0.29}}, 0.007, 8, color.RGBA{200, 202, 208, 255}, false)
		})
		withMat(matPlastic, cd.Rust, func() {
			ellipsoid(V3{0, 0.735, 0.28}, 0.022, 0.024, 0.022, color.RGBA{24, 24, 26, 255})
		})
	})
}

// drawRearBench — задний диван. Раньше спинка заваливалась назад так, что торчала
// сквозь заднее стекло в багажник и лежала «доской» на крышке багажника. Теперь она
// почти прямая и целиком в салоне (перед стеклом и перегородкой багажника).
func drawRearBench(cd *CarData) {
	col := cBrown
	if !lodHi {
		drawBoxMM(V3{-0.70, 0.25, -1.08}, V3{0.70, 0.40, -0.70}, shade(col, 0.8))
		drawBoxMM(V3{-0.70, 0.40, -1.06}, V3{0.70, 0.54, -0.68}, col)
		mPush()
		mTranslate(0, 0.5, -0.99)
		mRotate(-6, 1, 0, 0)
		drawBox(V3{0, 0.21, 0}, V3{1.40, 0.42, 0.09}, col)
		mPop()
		return
	}
	drawMesh(seatKey{V3{}, V3{1, 0, 0}, col, int(clamp(curPartWear*6+0.5, 0, 6)), false, false}, func() { // ключ «заднего дивана»
		withMat(matFabric, curPartWear, func() {
			rboxMM(V3{-0.70, 0.25, -1.08}, V3{0.70, 0.40, -0.70}, 0.03, shade(col, 0.8))
			for _, x := range []float64{-0.36, 0.36} {
				rboxMM(V3{x - 0.34, 0.38, -1.06}, V3{x + 0.34, 0.54, -0.68}, 0.05, col) // две подушки
			}
			mPush()
			mTranslate(0, 0.5, -0.99)
			mRotate(-6, 1, 0, 0)
			for _, x := range []float64{-0.36, 0.36} {
				rbox(V3{x, 0.21, 0}, V3{0.68, 0.42, 0.1}, 0.045, col)
			}
			mPop()
		})
	})
}

// isBumper — бампер (у разных моделей — разный).
func isBumper(id string) bool { return strings.HasPrefix(id, "bumper") }
