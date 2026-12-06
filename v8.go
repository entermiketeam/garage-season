package main

import (
	"image/color"
	"strings"
)

// V-образная восьмёрка: картер внизу, два ряда по 4 цилиндра под углом 60° (по 30° от вертикали),
// на каждом ряду своя прокладка, головка, распредвал и клапанная крышка.

var curV8 bool // рисуем двигатель V8 (выставляется перед отрисовкой двигателя машины)

const v8Bank = 30.0 // наклон ряда цилиндров от вертикали, градусы
const v8PivotY = -0.05

// pushBank — система координат ряда цилиндров: y — вдоль цилиндров, x — поперёк ряда.
func pushBank(c V3, sx float64) {
	mPush()
	mTranslate(float32(c.X), float32(c.Y+v8PivotY), float32(c.Z))
	mRotate(float32(sx*v8Bank), 0, 0, 1)
}

func drawV8Block(c V3, col color.RGBA) {
	// картер с коленвалом
	drawBox(V3{c.X, c.Y - 0.11, c.Z}, V3{0.38, 0.12, 0.52}, col)
	dark := shade(col, 0.55)
	for _, sx := range []float64{1, -1} {
		pushBank(c, sx)
		// ряд: полый, сверху открыт — видны гильзы и поршни
		drawBox(V3{0.0725, 0.135, 0}, V3{0.025, 0.27, 0.52}, col)
		drawBox(V3{-0.0725, 0.135, 0}, V3{0.025, 0.27, 0.52}, col)
		drawBox(V3{0, 0.135, 0.2475}, V3{0.17, 0.27, 0.025}, col)
		drawBox(V3{0, 0.135, -0.2475}, V3{0.17, 0.27, 0.025}, col)
		for i := 0; i < 4; i++ {
			z := -0.18 + float64(i)*0.12
			drawCyl(V3{0, 0.265, z}, 'y', 0.055, 0.012, dark, 14) // гильза
			if i < 3 {
				drawBox(V3{0, 0.12, z + 0.06}, V3{0.12, 0.22, 0.012}, shade(col, 0.8))
			}
		}
		mPop()
	}
	// опоры двигателя
	for _, sx := range []float64{1, -1} {
		drawBox(V3{c.X + sx*0.21, c.Y - 0.08, c.Z}, V3{0.04, 0.05, 0.36}, shade(col, 0.7))
	}
	// шильдик в развале
	drawBox(V3{c.X, c.Y + 0.02, c.Z + 0.25}, V3{0.06, 0.03, 0.006}, color.RGBA{230, 200, 60, 255})
}

// v8Part — какие детали у V8 рисуются по-своему (по одной на каждый ряд).
func v8Part(id string) bool {
	return strings.HasPrefix(id, "piston") || id == "head_gasket" || id == "cyl_head" || id == "camshaft" || id == "rocker_cover"
}

// drawV8Part — деталь V8: на оба ряда цилиндров (поршни — по одному в каждом ряду: всего 8).
func drawV8Part(d *PartDef, c V3, col color.RGBA) {
	if lodHi {
		mPush()
		mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
		drawMeshTint(partMeshKey{d.ID, color.RGBA{}, 0, int(clamp(curPartWear*6+0.5, 0, 6)), true, "v8"}, d.Col, col, func() { drawV8PartHi(d, V3{}, d.Col) })
		mPop()
		return
	}
	base := V3{c.X - d.C.X, c.Y - d.C.Y, c.Z - d.C.Z} // центр двигателя
	for _, sx := range []float64{1, -1} {
		pushBank(base, sx)
		switch {
		case strings.HasPrefix(d.ID, "piston"):
			drawCyl(V3{0, 0.17, d.C.Z}, 'y', 0.045, 0.08, col, 14)
			drawCyl(V3{0, 0.08, d.C.Z}, 'y', 0.012, 0.12, cMetal, 6) // шатун
		case d.ID == "head_gasket":
			drawBox(V3{0, 0.276, 0}, V3{0.17, 0.012, 0.52}, col)
		case d.ID == "cyl_head":
			drawBox(V3{0, 0.34, 0}, V3{0.18, 0.11, 0.52}, col)
		case d.ID == "camshaft":
			drawCyl(V3{0, 0.41, 0}, 'z', 0.025, 0.5, col, 10)
		case d.ID == "rocker_cover":
			drawBox(V3{0, 0.45, 0}, V3{0.16, 0.06, 0.5}, color.RGBA{180, 30, 30, 255})
			for i := 0; i < 4; i++ {
				drawCyl(V3{0, 0.485, -0.18 + float64(i)*0.12}, 'y', 0.012, 0.01, cAlu, 6)
			}
		}
		mPop()
	}
	if d.ID == "rocker_cover" {
		drawBox(V3{base.X, base.Y + 0.38, base.Z + 0.24}, V3{0.07, 0.03, 0.006}, color.RGBA{230, 200, 60, 255}) // шильдик V8
	}
}
