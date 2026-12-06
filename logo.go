package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Логотип игры: круглая эмблема — закат над столовыми горами, силуэт маслкара
// и два скрещённых гаечных ключа; под эмблемой — название.

func v2(x, y float64) rl.Vector2 { return rl.NewVector2(float32(x), float32(y)) }

// drawLogoBadge — эмблема с центром (cx, cy) и радиусом r.
func drawLogoBadge(cx, cy, r float64) {
	// скрещённые ключи за эмблемой
	steel := color.RGBA{200, 205, 212, 255}
	dark := color.RGBA{40, 40, 46, 255}
	for _, sd := range []float64{1, -1} {
		a := sd * math.Pi / 4
		dx, dy := math.Sin(a), -math.Cos(a)
		p0 := v2(cx-dx*r*1.45, cy-dy*r*1.45)
		p1 := v2(cx+dx*r*1.45, cy+dy*r*1.45)
		rl.DrawLineEx(p0, p1, float32(r*0.16), dark)
		rl.DrawLineEx(p0, p1, float32(r*0.11), steel)
		for _, p := range []rl.Vector2{p0, p1} {
			rl.DrawCircleV(p, float32(r*0.2), dark)
			rl.DrawCircleV(p, float32(r*0.16), steel)
			// зев ключа
			rl.DrawCircleV(rl.NewVector2(p.X+float32(dx*r*0.08*sd), p.Y+float32(dy*r*0.08)), float32(r*0.08), dark)
		}
	}
	// кольцо
	rl.DrawCircleV(v2(cx, cy), float32(r*1.06), dark)
	rl.DrawCircleV(v2(cx, cy), float32(r), color.RGBA{230, 120, 40, 255})
	// небо-закат: полосы сверху вниз
	sky := []color.RGBA{{70, 40, 110, 255}, {150, 60, 100, 255}, {230, 110, 60, 255}, {250, 180, 70, 255}}
	ns := int(math.Max(40, r*1.3))
	for i := 0; i < ns; i++ {
		t := float64(i) / float64(ns-1)
		y := cy - r*0.94 + t*r*1.2
		hw := math.Sqrt(math.Max(0, r*r*0.88-(y-cy)*(y-cy)))
		k := t * float64(len(sky)-1)
		j := int(k)
		if j >= len(sky)-1 {
			j = len(sky) - 2
		}
		c := mixCol(sky[j], sky[j+1], k-float64(j))
		rl.DrawRectangle(int32(cx-hw), int32(y), int32(2*hw), int32(r*1.2/float64(ns))+2, c)
	}
	// солнце
	rl.DrawCircleV(v2(cx, cy+r*0.1), float32(r*0.38), color.RGBA{255, 214, 90, 255})
	for i := 0; i < 4; i++ {
		y := cy + r*(0.02+0.08*float64(i))
		rl.DrawRectangle(int32(cx-r*0.4), int32(y), int32(r*0.8), int32(r*0.025)+1, color.RGBA{230, 120, 40, 255})
	}
	// столовые горы
	mesa := color.RGBA{120, 50, 50, 255}
	rl.DrawRectangle(int32(cx-r*0.85), int32(cy+r*0.1), int32(r*0.45), int32(r*0.3), mesa)
	rl.DrawRectangle(int32(cx+r*0.35), int32(cy+r*0.02), int32(r*0.5), int32(r*0.38), mesa)
	// земля
	ground := color.RGBA{60, 30, 30, 255}
	ng := int(math.Max(12, r*0.6))
	for i := 0; i < ng; i++ {
		y := cy + r*0.4 + float64(i)*r*0.6/float64(ng)
		hw := math.Sqrt(math.Max(0, r*r*0.88-(y-cy)*(y-cy)))
		rl.DrawRectangle(int32(cx-hw), int32(y), int32(2*hw), int32(r*0.6/float64(ng))+2, ground)
	}
	// силуэт маслкара: кузов, крыша-фастбэк, колёса, четыре фары
	car := color.RGBA{24, 20, 24, 255}
	by := cy + r*0.36
	rl.DrawRectangle(int32(cx-r*0.62), int32(by-r*0.12), int32(r*1.24), int32(r*0.14), car)
	rl.DrawTriangle(v2(cx-r*0.32, by-r*0.12), v2(cx+r*0.28, by-r*0.12), v2(cx-r*0.12, by-r*0.27), car)
	rl.DrawTriangle(v2(cx+r*0.28, by-r*0.12), v2(cx-r*0.12, by-r*0.27), v2(cx+r*0.12, by-r*0.27), car)
	for _, wx := range []float64{-0.38, 0.38} {
		rl.DrawCircleV(v2(cx+r*wx, by+r*0.03), float32(r*0.11), car)
		rl.DrawCircleV(v2(cx+r*wx, by+r*0.03), float32(r*0.045), color.RGBA{150, 150, 155, 255})
	}
	for _, fx := range []float64{0.57, 0.5} {
		rl.DrawCircleV(v2(cx+r*fx, by-r*0.06), float32(r*0.028), color.RGBA{255, 240, 180, 255})
	}
	// обод кольца поверх
	rl.DrawRing(v2(cx, cy), float32(r*0.94), float32(r*1.0), 0, 360, 64, color.RGBA{230, 120, 40, 255})
	rl.DrawRing(v2(cx, cy), float32(r*0.995), float32(r*1.06), 0, 360, 64, dark)
}

// drawLogo — эмблема и название под ней.
func drawLogo(cx, cy, r float64) {
	drawLogoBadge(cx, cy, r)
	title := tr("ГАРАЖНЫЙ СЕЗОН")
	size := r * 0.55
	w := float64(rl.MeasureTextEx(fontBold, title, float32(size), 0).X)
	y := cy + r*1.25
	rl.DrawTextEx(fontBold, title, v2(cx-w/2+3, y+3), float32(size), 0, color.RGBA{20, 10, 10, 230})
	rl.DrawTextEx(fontBold, title, v2(cx-w/2, y), float32(size), 0, color.RGBA{250, 200, 80, 255})
	sub := tr("сборка · тюнинг · Сербия")
	ss := r * 0.22
	sw := float64(rl.MeasureTextEx(fontReg, sub, float32(ss), 0).X)
	rl.DrawTextEx(fontReg, sub, v2(cx-sw/2, y+size+4), float32(ss), 0, color.RGBA{230, 180, 140, 255})
}

// exportIcon — эмблема n×n на прозрачном фоне в файл (для иконки приложения).
func exportIcon(path string, n int) {
	rt := rl.LoadRenderTexture(int32(n), int32(n))
	rl.BeginTextureMode(rt)
	rl.ClearBackground(color.RGBA{0, 0, 0, 0})
	// скруглённая «плитка» как у иконок macOS
	rl.DrawRectangleRounded(rl.NewRectangle(float32(n)*0.06, float32(n)*0.06, float32(n)*0.88, float32(n)*0.88), 0.22, 24, color.RGBA{28, 24, 34, 255})
	drawLogoBadge(float64(n)/2, float64(n)/2, float64(n)*0.29)
	rl.EndTextureMode()
	img := rl.LoadImageFromTexture(rt.Texture)
	rl.ImageFlipVertical(img)
	rl.ExportImage(*img, path)
	rl.UnloadImage(img)
	rl.UnloadRenderTexture(rt)
}

// setWindowLogo — эмблема как иконка окна (и файл logo.png рядом с игрой).
func setWindowLogo(save bool) {
	const n = 256
	rt := rl.LoadRenderTexture(n, n)
	rl.BeginTextureMode(rt)
	rl.ClearBackground(color.RGBA{0, 0, 0, 0})
	drawLogoBadge(n/2, n/2, n*0.34)
	rl.EndTextureMode()
	img := rl.LoadImageFromTexture(rt.Texture)
	rl.ImageFlipVertical(img)
	rl.SetWindowIcon(*img)
	if save {
		rl.ExportImage(*img, "logo.png")
	}
	rl.UnloadImage(img)
	rl.UnloadRenderTexture(rt)
}
