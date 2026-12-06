package main

import (
	"image/color"
	"math"
)

// Дно рек и моря — видно, когда нырнёшь. Сверху вода непрозрачная, поэтому дно рисуется
// только пока камера под водой. Профиль — как у waterBedAt: у кромки мелко, через ~11 м
// уже 3,4 м, дальше ровное илистое дно. Под водой мутно: всё зеленеет и тонет в дымке за 10–15 м,
// по дну бегут солнечные блики (это делает шейдер, см. underwaterNow).

var underwaterNow bool // камера под водой — шейдер рисует мутную воду вместо дымки

// bedDepth — глубина дна реки на расстоянии o от оси русла (hw — полуширина реки).
func bedDepth(hw, o float64) float64 {
	e := hw - math.Abs(o)
	if e < 0 {
		return 0
	}
	return math.Min(riverMaxBed, 0.18+e*0.3)
}

// silt — цвет ила (в паводок — глинистее, зимой — серее).
func siltCol() color.RGBA {
	c := color.RGBA{92, 86, 62, 255}
	if floodNow > 0 {
		c = mixCol(c, color.RGBA{110, 92, 60, 255}, floodNow*0.5)
	}
	return c
}

// underCol — цвет мутной воды (им же очищается экран под водой).
func underCol(hour float64) color.RGBA {
	k := 0.3 + 0.7*daylight(hour)
	c := color.RGBA{uint8(34 * k), uint8(72 * k), uint8(66 * k), 255}
	if floodNow > 0 {
		c = mixCol(c, color.RGBA{uint8(70 * k), uint8(62 * k), uint8(40 * k), 255}, floodNow*0.6)
	}
	return c
}

// drawRiverBed — дно рек рядом с камерой (только под водой).
func (gm *Game) drawRiverBed(camP V3) {
	w := gm.world
	col := siltCol()
	for i := range w.Rivers {
		r := &w.Rivers[i]
		hw := r.HW
		deep := hw - (riverMaxBed-0.18)/0.3 // отсюда к середине — ровное дно
		offs := []float64{-(hw + 0.5), -hw, -(hw - 2.5), -(hw - 5), -(hw - 7.5), -deep, deep, hw - 7.5, hw - 5, hw - 2.5, hw, hw + 0.5}
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dx, dz)
			if l < 1e-6 || segDist(camP.X, camP.Z, a, b) > hw+70 {
				continue
			}
			ux, uz := dx/l, dz/l
			nx, nz := -uz, ux
			for s := 0.0; s < l; s += 20 {
				e := math.Min(l, s+20)
				m := V3{a[0] + ux*(s+e)/2, 0, a[1] + uz*(s+e)/2}
				if m.Dist2D(camP) > hw+80 || !inView(V3{m.X, -2, m.Z}, hw+12) {
					continue
				}
				for k := 0; k+1 < len(offs); k++ {
					o0, o1 := offs[k], offs[k+1]
					y0, y1 := -bedDepth(hw, o0), -bedDepth(hw, o1)
					p0 := V3{a[0] + ux*s + nx*o0, y0, a[1] + uz*s + nz*o0}
					p1 := V3{a[0] + ux*e + nx*o0, y0, a[1] + uz*e + nz*o0}
					p2 := V3{a[0] + ux*e + nx*o1, y1, a[1] + uz*e + nz*o1}
					p3 := V3{a[0] + ux*s + nx*o1, y1, a[1] + uz*s + nz*o1}
					quad(p0, p1, p2, p3, col)
				}
			}
			// изгиб русла: воронка дна вокруг стыка отрезков (закрывает щель снаружи поворота)
			if j > 0 && math.Hypot(a[0]-camP.X, a[1]-camP.Z) < hw+80 {
				rings := []float64{hw + 0.5, hw, hw - 2.5, hw - 5, hw - 7.5, deep, 0}
				cs := circle(24)
				for k := 0; k+1 < len(rings); k++ {
					r0, r1 := rings[k], rings[k+1]
					y0, y1 := -bedDepth(hw, r0), -bedDepth(hw, r1)
					for q := 0; q < 24; q++ {
						c0x, c0z, c1x, c1z := cs[2*q], cs[2*q+1], cs[2*q+2], cs[2*q+3]
						quad(V3{a[0] + c0x*r0, y0, a[1] + c0z*r0}, V3{a[0] + c1x*r0, y0, a[1] + c1z*r0},
							V3{a[0] + c1x*r1, y1, a[1] + c1z*r1}, V3{a[0] + c0x*r1, y1, a[1] + c0z*r1}, col)
					}
				}
			}
		}
	}
	gm.drawBedStones(camP)
}

// drawSeaBed — дно моря у пляжа (воронкой к середине, как waterBedAt).
func (gm *Game) drawSeaBed(camP V3) {
	col := color.RGBA{176, 160, 120, 255} // морской песок
	for _, b := range gm.world.Biomes {
		if b.Kind != BiomeBeach {
			continue
		}
		R := b.R * 0.75
		if math.Hypot(camP.X-b.Sea.X, camP.Z-b.Sea.Z) > R+60 {
			continue
		}
		depth := func(r float64) float64 {
			e := R - r
			if e < 0 {
				return 0
			}
			return math.Min(seaMaxBed, 0.18+e*0.18)
		}
		rings := []float64{R + 0.5, R, R - 5, R - 10, R - 15, R - (seaMaxBed-0.18)/0.18, 0}
		cs := circle(64)
		for k := 0; k+1 < len(rings); k++ {
			r0, r1 := rings[k], rings[k+1]
			if r1 < 0 {
				r1 = 0
			}
			y0, y1 := -depth(r0), -depth(r1)
			for q := 0; q < 64; q++ {
				c0x, c0z, c1x, c1z := cs[2*q], cs[2*q+1], cs[2*q+2], cs[2*q+3]
				m := V3{b.Sea.X + (c0x+c1x)/2*(r0+r1)/2, -2, b.Sea.Z + (c0z+c1z)/2*(r0+r1)/2}
				if m.Dist2D(camP) > 90 && !inView(m, R*0.2+10) {
					continue
				}
				quad(V3{b.Sea.X + c0x*r0, y0, b.Sea.Z + c0z*r0}, V3{b.Sea.X + c1x*r0, y0, b.Sea.Z + c1z*r0},
					V3{b.Sea.X + c1x*r1, y1, b.Sea.Z + c1z*r1}, V3{b.Sea.X + c0x*r1, y1, b.Sea.Z + c0z*r1}, col)
			}
		}
	}
}

// drawBedStones — камни и коряги на дне вокруг камеры (одни и те же на одном месте).
func (gm *Game) drawBedStones(camP V3) {
	w := gm.world
	const cell = 6.0
	cx0, cz0 := math.Floor(camP.X/cell), math.Floor(camP.Z/cell)
	for ix := -4.0; ix <= 4; ix++ {
		for iz := -4.0; iz <= 4; iz++ {
			gx, gz := cx0+ix, cz0+iz
			h := hash2(gx, gz)
			if h > 0.45 {
				continue
			}
			x := (gx + hash2(gz+3.1, gx-7.7)) * cell
			z := (gz + hash2(gx+11.3, gz+5.2)) * cell
			d := w.waterBedAt(x, z)
			if d < 0.6 || w.riverEdge(x, z) > 0 {
				continue
			}
			if math.Hypot(x-camP.X, z-camP.Z) > 26 {
				continue
			}
			y := -d
			k := hash2(x*0.7, z*1.3)
			stone := mixCol(color.RGBA{88, 86, 78, 255}, color.RGBA{120, 112, 92, 255}, k)
			withMat(matCast, 0.3, func() {
				ellipsoid(V3{x, y + 0.05, z}, 0.18+0.25*k, 0.09+0.08*h, 0.14+0.2*hash2(k, h), stone)
				if h < 0.2 {
					ellipsoid(V3{x + 0.35, y + 0.03, z - 0.2}, 0.1+0.1*k, 0.06, 0.09+0.06*k, shade(stone, 0.85))
				}
			})
			if h > 0.3 {
				drawWeed(V3{x - 0.4, y, z + 0.3}, 0.9+k, hash2(z, x))
			}
		}
	}
}

// hash2 — псевдослучайное 0..1 по двум числам (камни на дне всегда на своих местах).
func hash2(a, b float64) float64 {
	v := math.Sin(a*127.1+b*311.7) * 43758.5453
	return v - math.Floor(v)
}

// drawWeed — пучок водорослей: ленты колышутся течением.
func drawWeed(base V3, h, seed float64) {
	col := color.RGBA{58, 96, 48, 255}
	t := flagTime
	for i := 0; i < 4; i++ {
		a := seed*6.3 + float64(i)*1.7
		ox, oz := math.Cos(a)*0.08, math.Sin(a)*0.08
		hh := h * (0.6 + 0.4*hash2(seed, float64(i)))
		prev := base.Add(V3{ox, 0, oz})
		for k := 1; k <= 5; k++ {
			f := float64(k) / 5
			sway := math.Sin(t*1.3+seed*5+float64(i)+f*2.2) * 0.18 * f
			p := base.Add(V3{ox + sway, hh * f, oz + sway*0.5})
			wd := 0.035 * (1 - f*0.6)
			side := V3{math.Sin(a) * wd, 0, -math.Cos(a) * wd}
			quad(prev.Sub(side), prev.Add(side), p.Add(side), p.Sub(side), shade(col, 0.8+0.3*f))
			prev = p
		}
	}
}
