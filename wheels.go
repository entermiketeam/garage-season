package main

import (
	"image/color"
	"math"
)

// Колесо: шина с протектором и боковиной, литой диск с пятью спицами, ободом, ступицей и гайками.
// Ось колеса — X; sd — какая сторона наружу (+1 — левая сторона машины).

var (
	tyreCol  = color.RGBA{30, 30, 33, 255}
	treadCol = color.RGBA{22, 22, 24, 255}
	rimCol   = color.RGBA{196, 198, 204, 255}
	rimDark  = color.RGBA{70, 72, 78, 255}
)

func drawTyreWheel(c, s V3, tread bool) {
	r := s.Y / 2
	w := s.X
	sd := sign(c.X)
	if sd == 0 {
		sd = 1
	}
	// шина: каркас и скруглённые плечи
	drawCyl(c, 'x', r*0.96, w*0.92, tyreCol, 28)
	for _, k := range []float64{1, -1} {
		drawCyl(V3{c.X + k*w*0.44, c.Y, c.Z}, 'x', r*0.9, w*0.1, shade(tyreCol, 0.9), 28)
	}
	// протектор: два ряда шашек вразбежку и продольная канавка
	const n = 26
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	if tread {
		for i := 0; i < n; i++ {
			mPush()
			mRotate(float32(float64(i)*360/n), 1, 0, 0)
			off := 0.0
			if i%2 == 1 {
				off = w * 0.06
			}
			drawBox(V3{-w*0.22 + off, r * 0.985, 0}, V3{w * 0.36, r * 0.05, r * 0.13}, treadCol)
			drawBox(V3{w*0.22 + off, r * 0.985, 0}, V3{w * 0.36, r * 0.05, r * 0.13}, treadCol)
			mPop()
		}
	} else {
		drawCyl(V3{}, 'x', r, w*0.96, shade(tyreCol, 0.85), 32) // слик: гладкий
	}
	mPop()

	// диск: утопленный внутрь обода
	face := c.X + sd*(w*0.5+0.025) // лицевая сторона диска — снаружи боковины шины
	rimR := r * 0.64
	drawCyl(V3{c.X + sd*w*0.15, c.Y, c.Z}, 'x', rimR*0.98, w*0.8, rimDark, 22) // бочка обода
	ringOnSide(V3{face, c.Y, c.Z}, sd, rimR*1.04, rimR*0.9, rimCol)            // закраина обода
	drawCyl(V3{face - sd*0.03, c.Y, c.Z}, 'x', rimR*0.9, 0.01, rimDark, 22)    // глубина диска
	// пять спиц
	mPush()
	mTranslate(float32(face-sd*0.012), float32(c.Y), float32(c.Z))
	for k := 0; k < 5; k++ {
		mPush()
		mRotate(float32(float64(k)*72), 1, 0, 0)
		drawBox(V3{0, rimR * 0.52, 0}, V3{0.022, rimR * 0.78, rimR * 0.2}, rimCol)
		drawBox(V3{-sd * 0.008, rimR * 0.52, 0}, V3{0.012, rimR * 0.7, rimR * 0.12}, shade(rimCol, 0.8))
		mPop()
	}
	mPop()
	// ступица, колпачок и пять гаек
	drawCyl(V3{face - sd*0.005, c.Y, c.Z}, 'x', rimR*0.3, 0.03, shade(rimCol, 0.92), 16)
	drawCyl(V3{face + sd*0.012, c.Y, c.Z}, 'x', rimR*0.13, 0.015, shade(rimCol, 1.1), 12)
	for k := 0; k < 5; k++ {
		a := float64(k)*2*math.Pi/5 + math.Pi/5
		p := V3{face + sd*0.012, c.Y + math.Sin(a)*rimR*0.21, c.Z + math.Cos(a)*rimR*0.21}
		drawCyl(p, 'x', 0.012, 0.018, rimDark, 6)
	}
}

// ringOnSide — плоское кольцо на боковой стороне (наружу — sd).
func ringOnSide(c V3, sd, rOut, rIn float64, col color.RGBA) {
	const n = 28
	for i := 0; i < n; i++ {
		a0 := float64(i) / n * 2 * math.Pi
		a1 := float64(i+1) / n * 2 * math.Pi
		p := func(a, r float64) V3 { return V3{c.X, c.Y + math.Sin(a)*r, c.Z + math.Cos(a)*r} }
		quad(p(a0, rIn), p(a1, rIn), p(a1, rOut), p(a0, rOut), col)
	}
	_ = sd
}
