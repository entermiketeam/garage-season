package main

import (
	"image/color"
	"math"
)

// Отрисовка Белграда: реки, бульвары, мосты, дома, достопримечательности.

var (
	winCols      = []color.RGBA{{46, 60, 76, 255}, {56, 70, 84, 255}, {40, 50, 64, 255}, {150, 140, 118, 255}, {70, 82, 92, 255}, {120, 104, 90, 255}}
	balconyCols  = []color.RGBA{{196, 190, 176, 255}, {120, 150, 190, 255}, {214, 190, 100, 255}, {150, 110, 80, 255}, {130, 160, 120, 255}, {200, 120, 90, 255}, {224, 222, 214, 255}}
	graffitiCols = []color.RGBA{{220, 60, 50, 255}, {40, 110, 200, 255}, {240, 200, 40, 255}, {30, 30, 34, 255}, {90, 190, 90, 255}, {230, 230, 230, 255}}
	cConcrete    = color.RGBA{160, 158, 152, 255}
	cIron        = color.RGBA{44, 44, 48, 255}
)

// snowQ — уровень снега, огрублённый до пяти ступеней (ключ кэша геометрии).
func snowQ() int { return int(snowNow*4 + 0.5) }

// snowy — цвет крыши/земли под снегом.
func snowy(c color.RGBA, k float64) color.RGBA {
	if snowNow <= 0.02 {
		return c
	}
	return mixCol(c, snowCol, clamp(snowNow*k, 0, 1))
}

// ---------- реки ----------

func waterY() float64 { return math.Max(-0.004, floodDepthMax()) } // чуть выше порога «песчаного зерна» шейдера — вода гладкая

func (gm *Game) drawRivers(camP V3) {
	defer setDecal(0)
	setDecal(1)
	gm.drawRiverWater(camP, true)
	setDecal(2)
	gm.drawRiverWater(camP, false)
	setDecal(3)
	gm.drawRiverFlow(camP)
}

// riverCol — вода (одна на обе реки: где Сава вливается в Дунай, нет шва).
func riverCol() color.RGBA {
	col := color.RGBA{60, 99, 104, 255}
	if floodNow > 0 {
		col = mixCol(col, color.RGBA{112, 100, 72, 255}, floodNow*0.35) // мутная вода
	}
	if snowNow > 0 {
		col = mixCol(col, color.RGBA{118, 134, 146, 255}, snowNow*0.35)
	}
	return col
}

// drawRiverFlow — светлые струйки течения на воде (вблизи).
func (gm *Game) drawRiverFlow(camP V3) {
	wy := waterY()
	for i := range gm.world.Rivers {
		r := &gm.world.Rivers[i]
		flow := shade(riverCol(), 1.14)
		hw := r.HW
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dx, dz)
			ux, uz := dx/l, dz/l
			nx, nz := -uz, ux
			for s := 0.0; s < l; s += 40 {
				m := V3{a[0] + ux*(s+20), 0, a[1] + uz*(s+20)}
				if m.Dist2D(camP) > 500 || !inView(m, 25+hw) {
					continue
				}
				e := math.Min(l, s+40)
				for k, off := range []float64{-0.45, 0.1, 0.5} {
					f0 := s + float64(k)*9
					f1 := math.Min(e, f0+14)
					if f1 <= f0 {
						continue
					}
					c0 := [2]float64{a[0] + ux*f0 + nx*off*hw, a[1] + uz*f0 + nz*off*hw}
					c1 := [2]float64{a[0] + ux*f1 + nx*off*hw, a[1] + uz*f1 + nz*off*hw}
					quad(V3{c0[0] + nx*0.25, wy + 0.002, c0[1] + nz*0.25}, V3{c1[0] + nx*0.25, wy + 0.002, c1[1] + nz*0.25}, V3{c1[0] - nx*0.25, wy + 0.002, c1[1] - nz*0.25}, V3{c0[0] - nx*0.25, wy + 0.002, c0[1] - nz*0.25}, flow)
				}
			}
		}
	}
}

// drawRiverWater — берега (banks=true) или вода с изгибами русла (banks=false).
func (gm *Game) drawRiverWater(camP V3, banks bool) {
	w := gm.world
	wy := waterY()
	col := riverCol()
	for i := range w.Rivers {
		r := &w.Rivers[i]
		bank := snowy(color.RGBA{112, 106, 80, 255}, 0.7)
		hw := r.HW
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dx, dz)
			ux, uz := dx/l, dz/l
			nx, nz := -uz, ux
			for s := 0.0; s < l; s += 40 {
				e := math.Min(l, s+40)
				p := [2]float64{a[0] + ux*s, a[1] + uz*s}
				q := [2]float64{a[0] + ux*e, a[1] + uz*e}
				m := V3{(p[0] + q[0]) / 2, 0, (p[1] + q[1]) / 2}
				if m.Dist2D(camP) > 1700 || !inView(m, 25+hw) {
					continue
				}
				if !banks {
					quad(V3{p[0] + nx*hw, wy, p[1] + nz*hw}, V3{q[0] + nx*hw, wy, q[1] + nz*hw}, V3{q[0] - nx*hw, wy, q[1] - nz*hw}, V3{p[0] - nx*hw, wy, p[1] - nz*hw}, col)
					continue
				}
				for _, sd := range []float64{1, -1} {
					o0, o1 := sd*hw, sd*(hw+3.5)
					quad(V3{p[0] + nx*o0, -0.009, p[1] + nz*o0}, V3{q[0] + nx*o0, -0.009, q[1] + nz*o0}, V3{q[0] + nx*o1, -0.009, q[1] + nz*o1}, V3{p[0] + nx*o1, -0.009, p[1] + nz*o1}, bank)
				}
			}
			// изгиб русла: круг воды и берега на стыке отрезков
			if j > 0 {
				c := V3{a[0], 0, a[1]}
				if c.Dist2D(camP) < 1700 && inView(c, hw+4) {
					cs := circle(20)
					for k := 0; k < 20; k++ {
						p0 := V3{a[0] + cs[2*k]*hw, wy, a[1] + cs[2*k+1]*hw}
						p1 := V3{a[0] + cs[2*k+2]*hw, wy, a[1] + cs[2*k+3]*hw}
						if !banks {
							tri(V3{a[0], wy, a[1]}, p0, p1, col)
							continue
						}
						o0 := V3{a[0] + cs[2*k]*(hw+3.5), -0.009, a[1] + cs[2*k+1]*(hw+3.5)}
						o1 := V3{a[0] + cs[2*k+2]*(hw+3.5), -0.009, a[1] + cs[2*k+3]*(hw+3.5)}
						quad(V3{p0.X, -0.009, p0.Z}, V3{p1.X, -0.009, p1.Z}, o1, o0, bank)
					}
				}
			}
		}
	}
}

// ---------- бульвары ----------

func (gm *Game) drawStreets(camP V3) {
	defer setDecal(0)
	setDecal(3)
	withMat(matAsphalt, 0, func() { gm.streetPass(camP, false) })
	setDecal(4)
	gm.streetPass(camP, true)
	gm.drawCrossings(camP)
}

// streetPass — асфальт (marks=false) или тротуары и разметка (marks=true).
func (gm *Game) streetPass(camP V3, marks bool) {
	w := gm.world
	asph := snowy(color.RGBA{76, 76, 80, 255}, 0.3)
	walk := snowy(color.RGBA{156, 152, 144, 255}, 0.85)
	line := color.RGBA{232, 232, 226, 255}
	for _, s := range w.Streets {
		dx, dz := s[1][0]-s[0][0], s[1][1]-s[0][1]
		l := math.Hypot(dx, dz)
		if l < 0.5 {
			continue
		}
		ux, uz := dx/l, dz/l
		nx, nz := -uz, ux
		for d, k := 0.0, 0; d < l; d, k = d+20, k+1 {
			e := math.Min(l, d+20)
			p := [2]float64{s[0][0] + ux*d, s[0][1] + uz*d}
			q := [2]float64{s[0][0] + ux*e, s[0][1] + uz*e}
			m := V3{(p[0] + q[0]) / 2, 0, (p[1] + q[1]) / 2}
			if m.Dist2D(camP) > 340 || !inView(m, 16) {
				continue
			}
			h := streetHW
			if !marks {
				quad(V3{p[0] + nx*h, 0.012, p[1] + nz*h}, V3{q[0] + nx*h, 0.012, q[1] + nz*h}, V3{q[0] - nx*h, 0.012, q[1] - nz*h}, V3{p[0] - nx*h, 0.012, p[1] - nz*h}, asph)
				continue
			}
			if k%2 == 0 {
				quad(V3{p[0] + nx*0.08, 0.02, p[1] + nz*0.08}, V3{p[0] + ux*9 + nx*0.08, 0.02, p[1] + uz*9 + nz*0.08}, V3{p[0] + ux*9 - nx*0.08, 0.02, p[1] + uz*9 - nz*0.08}, V3{p[0] - nx*0.08, 0.02, p[1] - nz*0.08}, line)
			}
			// тротуары — где рядом нет других дорог и воды
			if w.roadDist(m.X, m.Z) > 12 && w.dragDist(m.X, m.Z) > 12 && w.riverEdge(m.X, m.Z) > 6 {
				for _, sd := range []float64{1, -1} {
					o0, o1 := sd*h, sd*(h+2.2)
					quad(V3{p[0] + nx*o0, 0.014, p[1] + nz*o0}, V3{q[0] + nx*o0, 0.014, q[1] + nz*o0}, V3{q[0] + nx*o1, 0.014, q[1] + nz*o1}, V3{p[0] + nx*o1, 0.014, p[1] + nz*o1}, walk)
				}
			}
		}
	}
}

// ---------- мосты ----------

// beam — брус вдоль отрезка a→b (полуширина hw, по высоте от y0 до y1).
func beam(a, b [2]float64, hw, y0, y1 float64, col color.RGBA) {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dz)
	if l < 1e-6 {
		return
	}
	nx, nz := -dz/l*hw, dx/l*hw
	p := func(c [2]float64, s, y float64) V3 { return V3{c[0] + nx*s, y, c[1] + nz*s} }
	a0, a1, b0, b1 := p(a, 1, y0), p(a, -1, y0), p(b, 1, y0), p(b, -1, y0)
	A0, A1, B0, B1 := p(a, 1, y1), p(a, -1, y1), p(b, 1, y1), p(b, -1, y1)
	quad(A0, B0, B1, A1, shade(col, 1.0))
	quad(a0, b0, b1, a1, shade(col, 0.5))
	quad(a0, b0, B0, A0, shade(col, 0.8))
	quad(a1, b1, B1, A1, shade(col, 0.7))
	quad(a0, a1, A1, A0, shade(col, 0.75))
	quad(b0, b1, B1, B0, shade(col, 0.75))
}

func (gm *Game) drawBridges(camP V3) {
	for _, sp := range gm.world.Spans {
		dx, dz := sp.B[0]-sp.A[0], sp.B[1]-sp.A[1]
		l := math.Hypot(dx, dz)
		if l < 1 {
			continue
		}
		ux, uz := dx/l, dz/l
		nx, nz := -uz, ux
		// мост чуть длиннее воды — с подходами на берегах
		a := [2]float64{sp.A[0] - ux*4, sp.A[1] - uz*4}
		b := [2]float64{sp.B[0] + ux*4, sp.B[1] + uz*4}
		l += 8
		m := V3{(a[0] + b[0]) / 2, 0, (a[1] + b[1]) / 2}
		if sp.Pylon {
			if m.Dist2D(camP) > 2200 || !inView(m.Add(V3{0, 40, 0}), l/2+90) {
				continue
			}
		} else if m.Dist2D(camP) > 900 || !inView(m, l/2+15) {
			continue
		}
		edge := sp.HW + 0.35
		for _, sd := range []float64{1, -1} {
			off := func(c [2]float64, o float64) [2]float64 { return [2]float64{c[0] + nx*sd*o, c[1] + nz*sd*o} }
			beam(off(a, edge), off(b, edge), 0.35, -0.6, 0.28, cConcrete) // бордюр и балка
			beam(off(a, edge+0.1), off(b, edge+0.1), 0.04, 1.05, 1.12, cIron)
			beam(off(a, edge+0.1), off(b, edge+0.1), 0.02, 0.62, 0.66, cIron)
			for d := 0.0; d <= l; d += 2.5 {
				c := [2]float64{a[0] + ux*d + nx*sd*(edge+0.1), a[1] + uz*d + nz*sd*(edge+0.1)}
				drawBoxMM(V3{c[0] - 0.04, 0.28, c[1] - 0.04}, V3{c[0] + 0.04, 1.08, c[1] + 0.04}, cIron)
			}
			// фонари
			for d := 6.0; d < l-2; d += 22 {
				c := [2]float64{a[0] + ux*d + nx*sd*(edge+0.4), a[1] + uz*d + nz*sd*(edge+0.4)}
				drawStreetLamp(V3{c[0], 0.28, c[1]}, V3{-nx * sd, 0, -nz * sd})
			}
		}
		// опоры, видные над водой
		for d := 12.0; d < l-6; d += 24 {
			c := [2]float64{a[0] + ux*d, a[1] + uz*d}
			for _, sd := range []float64{1, -1} {
				o := [2]float64{c[0] + nx*sd*(edge-0.6), c[1] + nz*sd*(edge-0.6)}
				drawBoxMM(V3{o[0] - 0.6, -0.5, o[1] - 0.6}, V3{o[0] + 0.6, 0.0, o[1] + 0.6}, shade(cConcrete, 0.8))
			}
		}
		if sp.Pylon {
			// вантовый «Мост на Аде»: игла-пилон сбоку и веер тросов к настилу
			base := V3{m.X + nx*(edge+9), 0, m.Z + nz*(edge+9)}
			top := base.Add(V3{0, 95, 0})
			cylEx(rv(base), rv(top), 2.6, 0.9, 10, color.RGBA{214, 214, 210, 255})
			cylEx(rv(top), rv(top.Add(V3{0, 14, 0})), 0.9, 0.1, 8, color.RGBA{214, 214, 210, 255})
			for d := 4.0; d < l-4; d += 6 {
				for _, sd := range []float64{1, -1} {
					p := V3{a[0] + ux*d + nx*sd*edge, 1.1, a[1] + uz*d + nz*sd*edge}
					t := top.Add(V3{0, -2 - math.Abs(d-l/2)*0.12, 0})
					cylEx(rv(p), rv(t), 0.05, 0.05, 5, color.RGBA{230, 230, 226, 255})
				}
			}
		}
	}
}

// drawStreetLamp — фонарь: столб, кронштейн к дороге, плафон (ночью светится).
func drawStreetLamp(p, to V3) {
	pole := color.RGBA{70, 74, 80, 255}
	top := p.Add(V3{0, 7, 0})
	cylEx(rv(p), rv(top), 0.09, 0.06, 6, pole)
	arm := top.Add(to.Mul(1.4)).Add(V3{0, 0.2, 0})
	cylEx(rv(top), rv(arm), 0.05, 0.05, 4, pole)
	head := color.RGBA{230, 228, 214, 255}
	if night := daylightNow < 0.75; night {
		head = color.RGBA{255, 226, 150, 255}
	}
	drawBoxMM(arm.Add(V3{-0.35, -0.18, -0.35}), arm.Add(V3{0.35, 0.05, 0.35}), head)
}

// ---------- дома ----------

type bldKey struct {
	i    int
	far  bool
	snow int
}

func (gm *Game) drawBuildings(camP V3) {
	w := gm.world
	sq := snowQ()
	for i := range w.Buildings {
		b := &w.Buildings[i]
		c := V3{(b.Min.X + b.Max.X) / 2, b.Max.Y / 2, (b.Min.Z + b.Max.Z) / 2}
		r := math.Hypot(b.Max.X-b.Min.X, b.Max.Z-b.Min.Z)/2 + b.Max.Y/2
		d := c.Dist2D(camP)
		lim := 650.0
		if b.Kind == bldSlab || b.Kind == bldTower {
			lim = 1500 // панельки видны издалека
		}
		if d > lim || !inView(c, r) {
			continue
		}
		far := d > 160
		cachedGeom(bldKey{i, far, sq}, func() { withMat(matPlaster, 0.3, func() { drawBuildingGeom(b, far) }) })
	}
}

func drawBuildingGeom(b *Building, far bool) {
	switch b.Kind {
	case bldSlab, bldTower:
		drawPanelBlock(b, far)
	case bldOld:
		drawOldHouse(b, far)
	case bldBrick:
		drawBrickHouse(b, far)
	case bldHouse:
		drawFamilyHouse(b, far)
	case bldKiosk:
		drawKiosk(b)
	}
}

func faceLen(min, max V3, f int) float64 {
	if f < 2 {
		return max.X - min.X
	}
	return max.Z - min.Z
}

// faceRect — прямоугольник на грани f коробки (u — вдоль грани, v — высота), вынесенный на out.
func faceRect(min, max V3, f int, u0, u1, v0, v1, out float64, col color.RGBA) {
	switch f {
	case 0:
		z := max.Z + out
		quad(V3{min.X + u0, v0, z}, V3{min.X + u1, v0, z}, V3{min.X + u1, v1, z}, V3{min.X + u0, v1, z}, col)
	case 1:
		z := min.Z - out
		quad(V3{min.X + u0, v0, z}, V3{min.X + u0, v1, z}, V3{min.X + u1, v1, z}, V3{min.X + u1, v0, z}, col)
	case 2:
		x := max.X + out
		quad(V3{x, v0, min.Z + u0}, V3{x, v1, min.Z + u0}, V3{x, v1, min.Z + u1}, V3{x, v0, min.Z + u1}, col)
	default:
		x := min.X - out
		quad(V3{x, v0, min.Z + u0}, V3{x, v0, min.Z + u1}, V3{x, v1, min.Z + u1}, V3{x, v1, min.Z + u0}, col)
	}
}

// faceBlock — коробка, выступающая из грани f (от d0 до d1 наружу).
func faceBlock(min, max V3, f int, u0, u1, v0, v1, d0, d1 float64, col color.RGBA) {
	switch f {
	case 0:
		drawBoxMM(V3{min.X + u0, v0, max.Z + d0}, V3{min.X + u1, v1, max.Z + d1}, col)
	case 1:
		drawBoxMM(V3{min.X + u0, v0, min.Z - d1}, V3{min.X + u1, v1, min.Z - d0}, col)
	case 2:
		drawBoxMM(V3{max.X + d0, v0, min.Z + u0}, V3{max.X + d1, v1, min.Z + u1}, col)
	default:
		drawBoxMM(V3{min.X - d1, v0, min.Z + u0}, V3{min.X - d0, v1, min.Z + u1}, col)
	}
}

// bldPoint — точка на грани f дома.
func bldPoint(min, max V3, f int, u, v, out float64) V3 {
	switch f {
	case 0:
		return V3{min.X + u, v, max.Z + out}
	case 1:
		return V3{min.X + u, v, min.Z - out}
	case 2:
		return V3{max.X + out, v, min.Z + u}
	}
	return V3{min.X - out, v, min.Z + u}
}

// hipRoof — вальмовая крыша над коробкой.
func hipRoof(min, max V3, y, over float64, col color.RGBA) {
	x0, x1, z0, z1 := min.X-over, max.X+over, min.Z-over, max.Z+over
	w, d := x1-x0, z1-z0
	rise := math.Min(w, d) * 0.36
	top := y + rise
	quad(V3{x0, y, z0}, V3{x1, y, z0}, V3{x1, y, z1}, V3{x0, y, z1}, shade(col, 0.45)) // свес снизу
	if w >= d {
		r0, r1, zc := x0+d/2, x1-d/2, (z0+z1)/2
		quad(V3{x0, y, z0}, V3{x1, y, z0}, V3{r1, top, zc}, V3{r0, top, zc}, col)
		quad(V3{x0, y, z1}, V3{r0, top, zc}, V3{r1, top, zc}, V3{x1, y, z1}, shade(col, 0.86))
		tri(V3{x0, y, z0}, V3{r0, top, zc}, V3{x0, y, z1}, shade(col, 0.93))
		tri(V3{x1, y, z0}, V3{x1, y, z1}, V3{r1, top, zc}, shade(col, 0.8))
		return
	}
	r0, r1, xc := z0+w/2, z1-w/2, (x0+x1)/2
	quad(V3{x0, y, z0}, V3{x0, y, z1}, V3{xc, top, r1}, V3{xc, top, r0}, col)
	quad(V3{x1, y, z0}, V3{xc, top, r0}, V3{xc, top, r1}, V3{x1, y, z1}, shade(col, 0.86))
	tri(V3{x0, y, z0}, V3{xc, top, r0}, V3{x1, y, z0}, shade(col, 0.93))
	tri(V3{x0, y, z1}, V3{x1, y, z1}, V3{xc, top, r1}, shade(col, 0.8))
}

// drawPanelBlock — панельный дом «как в Союзе»: швы панелей, окна, лоджии разного цвета,
// кто-то застеклил балкон, где-то спутниковая тарелка, внизу подъезды и граффити.
func drawPanelBlock(b *Building, far bool) {
	min, max := b.Min, b.Max
	rn := &rnd01{b.Seed | 1}
	H := max.Y
	fh := H / float64(b.Floors)
	wall := b.Wall
	drawBoxMM(min, max, wall)
	drawBoxMM(V3{min.X, H, min.Z}, V3{max.X, H + 0.3, max.Z}, snowy(shade(wall, 0.8), 1))
	if far {
		band := color.RGBA{60, 70, 80, 255}
		for i := 1; i < b.Floors; i++ {
			y := float64(i) * fh
			for f := 0; f < 4; f++ {
				faceRect(min, max, f, 0.6, faceLen(min, max, f)-0.6, y+0.85, y+2.1, 0.03, band)
			}
		}
		return
	}
	seam := shade(wall, 0.8)
	for f := 0; f < 4; f++ {
		L := faceLen(min, max, f)
		cols := int(L / 3.6)
		if cols < 2 {
			cols = 2
		}
		cw := L / float64(cols)
		long := L > 20 || b.Kind == bldTower
		balcFace := long && (f == b.Front || f == b.Front^1)
		for i := 1; i < b.Floors; i++ {
			y := float64(i) * fh
			faceRect(min, max, f, 0, L, y-0.05, y+0.05, 0.015, seam)
		}
		for c := 1; c < cols; c++ {
			faceRect(min, max, f, float64(c)*cw-0.04, float64(c)*cw+0.04, 0.4, H, 0.015, shade(wall, 0.86))
		}
		for c := 0; c < cols; c++ {
			u0 := float64(c) * cw
			stack := balconyCols[int(hashU(b.Seed, f, c)%uint32(len(balconyCols)))]
			balc := balcFace && c%2 == 1
			for i := 1; i < b.Floors; i++ {
				y := float64(i) * fh
				wc := winCols[int(rn.f()*float64(len(winCols)))%len(winCols)]
				if !balc {
					faceRect(min, max, f, u0+cw*0.2, u0+cw*0.8, y+0.9, y+2.2, 0.02, wc)
					faceRect(min, max, f, u0+cw*0.17, u0+cw*0.83, y+0.84, y+0.9, 0.04, shade(wall, 1.12))
					continue
				}
				faceRect(min, max, f, u0+cw*0.12, u0+cw*0.45, y+0.25, y+2.3, 0.02, wc)
				faceRect(min, max, f, u0+cw*0.52, u0+cw*0.88, y+0.95, y+2.2, 0.02, wc)
				pc := stack
				if rn.f() < 0.22 {
					pc = balconyCols[int(rn.f()*float64(len(balconyCols)))%len(balconyCols)] // этот застеклил по-своему
				}
				faceBlock(min, max, f, u0+0.12, u0+cw-0.12, y, y+1.1, 0, 1.25, pc)
				if rn.f() < 0.33 {
					faceBlock(min, max, f, u0+0.16, u0+cw-0.16, y+1.1, y+2.55, 1.16, 1.22, color.RGBA{118, 138, 150, 255})
					faceBlock(min, max, f, u0+0.12, u0+cw-0.12, y+2.55, y+2.7, 0, 1.25, shade(pc, 0.9))
				}
				if rn.f() < 0.06 {
					p := bldPoint(min, max, f, u0+cw*0.75, y+1.7, 1.45)
					drawSphereS(p, 0.32, 0.32, 0.32, color.RGBA{226, 226, 220, 255}) // тарелка
				}
			}
		}
		// подъезды с козырьками
		if f == b.Front && long {
			n := int(L/18) + 1
			for k := 0; k < n; k++ {
				u := (float64(k) + 0.5) * L / float64(n)
				faceRect(min, max, f, u-0.9, u+0.9, 0, 2.2, 0.02, color.RGBA{64, 52, 44, 255})
				faceBlock(min, max, f, u-1.5, u+1.5, 2.35, 2.55, 0, 1.4, shade(wall, 0.78))
			}
		}
		// граффити внизу
		for k := 0; k < 3; k++ {
			if rn.f() < 0.45 || L < 6 {
				continue
			}
			u := 0.5 + rn.f()*(L-5)
			gc := graffitiCols[int(rn.f()*float64(len(graffitiCols)))%len(graffitiCols)]
			faceRect(min, max, f, u, u+1.6+rn.f()*2.4, 0.35, 0.9+rn.f()*0.7, 0.025, gc)
			faceRect(min, max, f, u+0.3, u+1.3+rn.f()*1.6, 0.55, 0.75, 0.03, graffitiCols[int(rn.f()*6)%6])
		}
	}
	// крыша: будка лифта и антенны
	cx, cz := (min.X+max.X)/2, (min.Z+max.Z)/2
	drawBoxMM(V3{cx - 2.5, H + 0.3, cz - 2}, V3{cx + 2.5, H + 2.6, cz + 2}, shade(wall, 0.9))
	for k := 0; k < 4; k++ {
		p := V3{min.X + 2 + rn.f()*(max.X-min.X-4), H + 0.3, min.Z + 2 + rn.f()*(max.Z-min.Z-4)}
		cylEx(rv(p), rv(p.Add(V3{0, 2.5, 0})), 0.03, 0.03, 4, cIron)
		cylEx(rv(p.Add(V3{-0.6, 2.2, 0})), rv(p.Add(V3{0.6, 2.2, 0})), 0.02, 0.02, 4, cIron)
	}
}

func hashU(seed uint32, a, b int) uint32 {
	h := seed ^ uint32(a*73856093) ^ uint32(b*19349663)
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return h
}

// drawOldHouse — дом старого города: руст, карнизы, окна с наличниками, витрины, вальмовая крыша.
func drawOldHouse(b *Building, far bool) {
	min, max := b.Min, b.Max
	rn := &rnd01{b.Seed | 1}
	H := max.Y
	fh := H / float64(b.Floors)
	drawBoxMM(min, max, b.Wall)
	drawBoxMM(V3{min.X - 0.06, 0, min.Z - 0.06}, V3{max.X + 0.06, fh, max.Z + 0.06}, shade(b.Wall, 0.86))
	drawBoxMM(V3{min.X - 0.15, fh, min.Z - 0.15}, V3{max.X + 0.15, fh + 0.2, max.Z + 0.15}, b.Trim)
	drawBoxMM(V3{min.X - 0.4, H - 0.32, min.Z - 0.4}, V3{max.X + 0.4, H, max.Z + 0.4}, b.Trim)
	roof := snowy(b.Roof, 0.9)
	if far {
		band := color.RGBA{70, 74, 80, 255}
		for i := 1; i < b.Floors; i++ {
			y := float64(i) * fh
			for f := 0; f < 4; f++ {
				faceRect(min, max, f, 0.8, faceLen(min, max, f)-0.8, y+0.8, y+2.3, 0.03, band)
			}
		}
		hipRoof(min, max, H, 0.45, roof)
		return
	}
	for f := 0; f < 4; f++ {
		L := faceLen(min, max, f)
		cols := int(L / 3.0)
		if cols < 1 {
			cols = 1
		}
		cw := L / float64(cols)
		for c := 0; c < cols; c++ {
			u := (float64(c) + 0.5) * cw
			for i := 1; i < b.Floors; i++ {
				y := float64(i) * fh
				faceRect(min, max, f, u-0.62, u+0.62, y+0.6, y+2.45, 0.02, b.Trim)
				faceRect(min, max, f, u-0.5, u+0.5, y+0.72, y+2.33, 0.03, winCols[int(rn.f()*float64(len(winCols)))%len(winCols)])
				faceRect(min, max, f, u-0.78, u+0.78, y+2.5, y+2.68, 0.05, b.Trim)
				if f == b.Front && i == 1 && rn.f() < 0.35 {
					faceBlock(min, max, f, u-0.9, u+0.9, y, y+0.14, 0, 0.75, b.Trim)
					faceBlock(min, max, f, u-0.9, u+0.9, y+0.14, y+1.0, 0.7, 0.75, cIron) // кованая решётка
				}
			}
			if f == b.Front {
				if c%3 == 1 {
					faceRect(min, max, f, u-0.7, u+0.7, 0, 2.6, 0.03, color.RGBA{86, 60, 40, 255})
				} else {
					faceRect(min, max, f, u-cw*0.44, u+cw*0.44, 0.45, fh-0.45, 0.02, cIron)
					faceRect(min, max, f, u-cw*0.4, u+cw*0.4, 0.5, fh-0.5, 0.03, color.RGBA{70, 92, 104, 255})
				}
			} else {
				faceRect(min, max, f, u-0.45, u+0.45, 1.0, fh-0.6, 0.03, winCols[0])
			}
		}
	}
	hipRoof(min, max, H, 0.45, roof)
	// печные трубы
	for k := 0; k < 2; k++ {
		x := min.X + 1.5 + rn.f()*(max.X-min.X-3)
		z := min.Z + 1.5 + rn.f()*(max.Z-min.Z-3)
		drawBoxMM(V3{x - 0.35, H, z - 0.35}, V3{x + 0.35, H + 2.6, z + 0.35}, color.RGBA{150, 90, 70, 255})
	}
}

// drawBrickHouse — недостроенный дом: первый этаж оштукатурен, второй — голый кирпич
// с пустыми проёмами, сверху бетонная плита и торчащая арматура «на третий этаж».
func drawBrickHouse(b *Building, far bool) {
	min, max := b.Min, b.Max
	rn := &rnd01{b.Seed | 1}
	H := max.Y
	g := H / 2
	brick := color.RGBA{172, 88, 60, 255}
	ground := b.Wall
	if b.Seed%3 == 0 {
		ground = brick
	}
	drawBoxMM(min, V3{max.X, g, max.Z}, ground)
	drawBoxMM(V3{min.X, g, min.Z}, V3{max.X, H - 0.25, max.Z}, brick)
	drawBoxMM(V3{min.X - 0.06, H - 0.25, min.Z - 0.06}, V3{max.X + 0.06, H, max.Z + 0.06}, snowy(cConcrete, 1))
	if far {
		return
	}
	mortar := color.RGBA{198, 182, 164, 255}
	for f := 0; f < 4; f++ {
		L := faceLen(min, max, f)
		for y := g + 0.32; y < H-0.35; y += 0.32 {
			faceRect(min, max, f, 0, L, y-0.015, y+0.015, 0.008, mortar)
		}
		if ground == brick {
			for y := 0.32; y < g; y += 0.32 {
				faceRect(min, max, f, 0, L, y-0.015, y+0.015, 0.008, mortar)
			}
		}
		cols := int(L / 3.4)
		if cols < 1 {
			cols = 1
		}
		cw := L / float64(cols)
		for c := 0; c < cols; c++ {
			u := (float64(c) + 0.5) * cw
			// внизу живут: окна с рамами и ролетами
			if f == b.Front && c == cols/2 {
				faceRect(min, max, f, u-0.55, u+0.55, 0, 2.2, 0.03, color.RGBA{90, 64, 44, 255})
			} else {
				faceRect(min, max, f, u-0.65, u+0.65, 0.9, 2.3, 0.02, color.RGBA{232, 232, 228, 255})
				faceRect(min, max, f, u-0.55, u+0.55, 1.0, 2.2, 0.03, winCols[1])
				faceRect(min, max, f, u-0.55, u+0.55, 1.75, 2.2, 0.04, color.RGBA{120, 90, 64, 255})
			}
			// наверху — пустые проёмы
			faceRect(min, max, f, u-0.6, u+0.6, g+0.9, g+2.3, 0.01, color.RGBA{36, 32, 30, 255})
		}
	}
	// арматура
	rust := color.RGBA{118, 66, 42, 255}
	for _, p := range [][2]float64{{min.X + 0.15, min.Z + 0.15}, {max.X - 0.15, min.Z + 0.15}, {min.X + 0.15, max.Z - 0.15}, {max.X - 0.15, max.Z - 0.15},
		{(min.X + max.X) / 2, min.Z + 0.15}, {(min.X + max.X) / 2, max.Z - 0.15}, {min.X + 0.15, (min.Z + max.Z) / 2}, {max.X - 0.15, (min.Z + max.Z) / 2}} {
		for k := 0; k < 4; k++ {
			o := V3{p[0] + float64(k%2)*0.12 - 0.06, H, p[1] + float64(k/2)*0.12 - 0.06}
			e := o.Add(V3{(rn.f() - 0.5) * 0.25, 0.8 + rn.f()*0.5, (rn.f() - 0.5) * 0.25})
			cylEx(rv(o), rv(e), 0.014, 0.012, 4, rust)
		}
	}
	// во дворе — поддон кирпича
	if rn.f() < 0.5 {
		x, z := max.X+1.5, min.Z+1+rn.f()*(max.Z-min.Z-2)
		drawBoxMM(V3{x, 0, z}, V3{x + 1.1, 0.12, z + 1.1}, color.RGBA{150, 120, 80, 255})
		drawBoxMM(V3{x + 0.05, 0.12, z + 0.05}, V3{x + 1.05, 0.85, z + 1.05}, brick)
	}
}

// drawFamilyHouse — достроенный частный дом: штукатурка, ролеты, черепичная крыша.
func drawFamilyHouse(b *Building, far bool) {
	min, max := b.Min, b.Max
	H := max.Y
	drawBoxMM(min, max, b.Wall)
	drawBoxMM(V3{min.X - 0.05, 0, min.Z - 0.05}, V3{max.X + 0.05, 0.5, max.Z + 0.05}, shade(b.Wall, 0.75))
	roof := snowy(b.Roof, 0.9)
	if !far {
		fh := H / float64(b.Floors)
		for f := 0; f < 4; f++ {
			L := faceLen(min, max, f)
			cols := int(L / 3.2)
			if cols < 1 {
				cols = 1
			}
			cw := L / float64(cols)
			for c := 0; c < cols; c++ {
				u := (float64(c) + 0.5) * cw
				for i := 0; i < b.Floors; i++ {
					y := float64(i) * fh
					if f == b.Front && i == 0 && c == cols/2 {
						faceRect(min, max, f, u-0.55, u+0.55, 0, 2.2, 0.03, color.RGBA{110, 76, 50, 255})
						continue
					}
					faceRect(min, max, f, u-0.62, u+0.62, y+0.85, y+2.25, 0.02, color.RGBA{236, 236, 232, 255})
					faceRect(min, max, f, u-0.52, u+0.52, y+0.95, y+2.15, 0.03, winCols[2])
					faceRect(min, max, f, u-0.52, u+0.52, y+1.6, y+2.15, 0.04, color.RGBA{116, 86, 60, 255}) // ролета
				}
			}
		}
	}
	hipRoof(min, max, H, 0.5, roof)
}

func drawKiosk(b *Building) {
	min, max := b.Min, b.Max
	drawBoxMM(min, max, b.Wall)
	drawBoxMM(V3{min.X - 0.1, max.Y - 0.35, min.Z - 0.1}, V3{max.X + 0.1, max.Y, max.Z + 0.1}, b.Trim)
	for f := 0; f < 4; f++ {
		faceRect(min, max, f, 0.25, faceLen(min, max, f)-0.25, 0.9, max.Y-0.5, 0.02, color.RGBA{90, 110, 120, 255})
	}
}

// ---------- достопримечательности ----------

func (gm *Game) drawLandmarks(camP V3) {
	w := gm.world
	sq := snowQ()
	if K := w.Kalemegdan; K.Dist2D(camP) < 900 && inView(K.Add(V3{0, 5, 0}), 40) {
		cachedGeom(struct {
			name string
			s    int
		}{"kalemegdan", sq}, func() { drawKalemegdan(K) })
	}
	if C := w.Church; C.Dist2D(camP) < 2000 && inView(C.Add(V3{0, 20, 0}), 40) {
		cachedGeom(struct {
			name string
			s    int
		}{"church", sq}, func() { drawChurch(C) })
	}
	if G := w.Genex; G != (V3{}) && G.Dist2D(camP) < 2400 && inView(G.Add(V3{0, 45, 0}), 60) {
		cachedGeom(struct {
			name string
			s    int
		}{"genex", sq}, func() { drawGenex(G) })
	}
	if A := w.Avala; A.Dist2D(camP) < 3000 && inView(A.Add(V3{0, 90, 0}), 200) {
		cachedGeom(struct {
			name string
			s    int
		}{"avala", sq}, func() { drawAvala(A) })
	}
	for _, f := range w.Flags {
		if f.Dist2D(camP) < 400 && inView(f.Add(V3{0, 5, 0}), 8) {
			drawFlag(f)
		}
	}
	for _, l := range w.Lamps {
		if l[0].Dist2D(camP) < 260 && inView(l[0].Add(V3{0, 4, 0}), 5) {
			drawStreetLamp(l[0], l[1])
		}
	}
}

func drawKalemegdan(K V3) {
	stone := color.RGBA{170, 158, 134, 255}
	dark := shade(stone, 0.8)
	// трава во дворе
	quad(V3{K.X - 22.5, 0.016, K.Z - 19.5}, V3{K.X + 22.5, 0.016, K.Z - 19.5}, V3{K.X + 22.5, 0.016, K.Z + 19.5}, V3{K.X - 22.5, 0.016, K.Z + 19.5}, snowy(color.RGBA{96, 138, 70, 255}, 1))
	// зубцы на стенах
	merlon := func(x0, z0, x1, z1, y float64) {
		l := math.Hypot(x1-x0, z1-z0)
		n := int(l / 1.7)
		for i := 0; i <= n; i += 1 {
			t := float64(i) / float64(n)
			x, z := x0+(x1-x0)*t, z0+(z1-z0)*t
			drawBoxMM(V3{x - 0.45, y, z - 0.45}, V3{x + 0.45, y + 0.8, z + 0.45}, dark)
		}
	}
	merlon(K.X-25, K.Z-20.75, K.X+25, K.Z-20.75, 6)
	merlon(K.X-25, K.Z+20.75, K.X-5, K.Z+20.75, 6)
	merlon(K.X+5, K.Z+20.75, K.X+25, K.Z+20.75, 6)
	merlon(K.X-23.75, K.Z-22, K.X-23.75, K.Z+22, 6)
	merlon(K.X+23.75, K.Z-22, K.X+23.75, K.Z+22, 6)
	for _, c := range [][2]float64{{-25, -22}, {25, -22}, {-25, 22}, {25, 22}} {
		x, z := K.X+c[0], K.Z+c[1]
		merlon(x-3.5, z-3.5, x+3.5, z-3.5, 9)
		merlon(x-3.5, z+3.5, x+3.5, z+3.5, 9)
		drawBoxMM(V3{x - 3.6, 8.7, z - 3.6}, V3{x + 3.6, 9.0, z + 3.6}, snowy(dark, 1))
	}
	// арка ворот
	faceRect(V3{K.X - 4.5, 0, K.Z + 19.5}, V3{K.X + 4.5, 6, K.Z + 22}, 0, 0, 9, 4.0, 4.2, 0.01, dark)
	// «Победник» на колонне
	top := V3{K.X, 14, K.Z - 13}
	bronze := color.RGBA{86, 110, 92, 255}
	drawBoxMM(V3{top.X - 1.1, 13.6, top.Z - 1.1}, V3{top.X + 1.1, 14.0, top.Z + 1.1}, stone)
	drawLimb(top.Add(V3{0, 0.4, 0}), top.Add(V3{0, 2.0, 0}), 0.28, 0.22, bronze)
	sphere(rv(top.Add(V3{0, 2.3, 0})), 0.26, bronze)
	drawLimb(top.Add(V3{0.1, 1.8, 0}), top.Add(V3{0.9, 2.4, 0.2}), 0.08, 0.07, bronze)
	drawLimb(top.Add(V3{-0.1, 1.8, 0}), top.Add(V3{-0.5, 1.3, 0.3}), 0.08, 0.07, bronze)
	sphere(rv(top.Add(V3{0.95, 2.45, 0.2})), 0.12, bronze)
}

func drawChurch(C V3) {
	white := color.RGBA{238, 236, 228, 255}
	green := snowy(color.RGBA{96, 150, 122, 255}, 0.9)
	gold := color.RGBA{220, 180, 70, 255}
	min, max := V3{C.X - 17, 0, C.Z - 17}, V3{C.X + 17, 22, C.Z + 17}
	// арочные окна и порталы
	for f := 0; f < 4; f++ {
		for c := 0; c < 5; c++ {
			u := 3.4 + float64(c)*6.8
			faceRect(min, max, f, u-0.9, u+0.9, 8, 15, 0.02, color.RGBA{70, 90, 110, 255})
			faceRect(min, max, f, u-1.1, u+1.1, 15, 15.6, 0.03, gold)
		}
		faceBlock(min, max, f, 12, 22, 0, 12, 0, 2.5, white)
		faceRect(min, max, f, 14.5, 19.5, 0, 9, 2.52, color.RGBA{90, 70, 50, 255})
	}
	drawBoxMM(V3{C.X - 18, 21.4, C.Z - 18}, V3{C.X + 18, 22.4, C.Z + 18}, white)
	// барабан и главный купол
	drawCyl(V3{C.X, 26, C.Z}, 'y', 10, 8, white, 24)
	sphere(rv(V3{C.X, 30, C.Z}), 10, green)
	drawCyl(V3{C.X, 41, C.Z}, 'y', 0.6, 2.5, gold, 8)
	drawBoxMM(V3{C.X - 0.15, 42, C.Z - 0.15}, V3{C.X + 0.15, 46, C.Z + 0.15}, gold)
	drawBoxMM(V3{C.X - 1.2, 44.4, C.Z - 0.15}, V3{C.X + 1.2, 44.8, C.Z + 0.15}, gold)
	// малые купола по углам
	for _, c := range [][2]float64{{-12, -12}, {12, -12}, {-12, 12}, {12, 12}} {
		p := V3{C.X + c[0], 22, C.Z + c[1]}
		drawCyl(p.Add(V3{0, 2.5, 0}), 'y', 3.4, 5, white, 16)
		sphere(rv(p.Add(V3{0, 5, 0})), 3.4, green)
		drawBoxMM(p.Add(V3{-0.1, 8.2, -0.1}), p.Add(V3{0.1, 10.5, 0.1}), gold)
		drawBoxMM(p.Add(V3{-0.7, 9.6, -0.1}), p.Add(V3{0.7, 9.85, 0.1}), gold)
	}
}

// drawGenex — «Западные ворота Белграда»: две бетонные башни, мост между ними,
// круглый ресторан на макушке.
func drawGenex(G V3) {
	conc := color.RGBA{150, 148, 140, 255}
	dark := color.RGBA{58, 62, 68, 255}
	tower := func(x0, x1, h float64) {
		min, max := V3{G.X + x0, 0, G.Z - 7}, V3{G.X + x1, h, G.Z + 7}
		drawBoxMM(min, max, conc)
		for f := 0; f < 4; f++ {
			L := faceLen(min, max, f)
			for y := 4.0; y < h-3; y += 3.1 {
				faceRect(min, max, f, 1.2, L-1.2, y, y+1.5, 0.03, dark)
			}
			for u := 0.0; u <= L; u += L / 4 {
				faceBlock(min, max, f, u-0.3, u+0.3, 0, h, 0, 0.5, shade(conc, 0.9)) // рёбра
			}
		}
		drawBoxMM(V3{min.X, h, min.Z}, V3{max.X, h + 0.4, max.Z}, snowy(shade(conc, 0.8), 1))
	}
	tower(-26, -12, 92)
	tower(12, 26, 76)
	// мост между башнями
	drawBoxMM(V3{G.X - 12, 62, G.Z - 5}, V3{G.X + 12, 70, G.Z + 5}, conc)
	for x := -11.0; x < 11; x += 2.2 {
		drawBoxMM(V3{G.X + x, 64, G.Z - 5.05}, V3{G.X + x + 1.4, 68, G.Z + 5.05}, dark)
	}
	// ресторан на макушке и шпиль
	top := V3{G.X - 19, 92.4, G.Z}
	drawCyl(top.Add(V3{0, 3, 0}), 'y', 8.5, 6, conc, 20)
	drawCyl(top.Add(V3{0, 3, 0}), 'y', 8.6, 3.5, dark, 20)
	cylEx(rv(top.Add(V3{0, 6, 0})), rv(top.Add(V3{0, 26, 0})), 0.6, 0.15, 6, color.RGBA{210, 60, 50, 255})
}

// drawAvala — гора Авала и телебашня на ней.
func drawAvala(A V3) {
	hill := snowy(color.RGBA{78, 112, 62, 255}, 0.85)
	cylEx(rv(A.Add(V3{0, -2, 0})), rv(A.Add(V3{0, 34, 0})), 175, 110, 16, hill)
	cylEx(rv(A.Add(V3{0, 34, 0})), rv(A.Add(V3{0, 58, 0})), 110, 48, 16, shade(hill, 1.05))
	cylEx(rv(A.Add(V3{0, 58, 0})), rv(A.Add(V3{0, 66, 0})), 48, 10, 16, shade(hill, 1.1))
	base := A.Add(V3{0, 66, 0})
	grey := color.RGBA{214, 214, 208, 255}
	for i := 0; i < 3; i++ {
		a := float64(i) * 2 * math.Pi / 3
		foot := base.Add(V3{math.Cos(a) * 9, -1, math.Sin(a) * 9})
		cylEx(rv(foot), rv(base.Add(V3{0, 28, 0})), 1.6, 1.2, 6, grey)
	}
	cylEx(rv(base.Add(V3{0, 26, 0})), rv(base.Add(V3{0, 120, 0})), 2.6, 1.8, 10, grey)
	drawCyl(base.Add(V3{0, 104, 0}), 'y', 6.5, 7, grey, 16)
	drawCyl(base.Add(V3{0, 104, 0}), 'y', 6.6, 3, color.RGBA{60, 70, 80, 255}, 16)
	cylEx(rv(base.Add(V3{0, 108, 0})), rv(base.Add(V3{0, 150, 0})), 0.9, 0.2, 6, color.RGBA{220, 70, 60, 255})
}

// drawFlag — флаг Сербии на шесте (красный, синий, белый), колышется.
func drawFlag(p V3) {
	cylEx(rv(p), rv(p.Add(V3{0, 8, 0})), 0.07, 0.05, 6, color.RGBA{200, 200, 196, 255})
	cols := []color.RGBA{{200, 32, 44, 255}, {22, 60, 140, 255}, {240, 240, 238, 255}}
	t := flagTime
	const n = 6
	for s, c := range cols {
		y1 := p.Y + 8 - float64(s)*0.5
		y0 := y1 - 0.5
		for i := 0; i < n; i++ {
			x0, x1 := float64(i)*0.4, float64(i+1)*0.4
			z0 := math.Sin(t*3+x0*1.8) * 0.12 * x0 / 2.4
			z1 := math.Sin(t*3+x1*1.8) * 0.12 * x1 / 2.4
			quad(V3{p.X + x0, y0, p.Z + z0}, V3{p.X + x1, y0, p.Z + z1}, V3{p.X + x1, y1, p.Z + z1}, V3{p.X + x0, y1, p.Z + z0}, c)
		}
	}
}

// flagTime и daylightNow — время для анимации флага и освещённость (ставятся каждый кадр).
var flagTime, daylightNow float64

// drawHills — на месте столовых гор пустыни: зелёные холмы Шумадии.
func (gm *Game) drawHills() {
	for _, m := range gm.mesas {
		g := snowy(color.RGBA{uint8(80 + int(m.Col.R)%30), uint8(110 + int(m.Col.G)%30), uint8(60 + int(m.Col.B)%20), 255}, 0.85)
		h := m.H * 0.55
		cylEx(rv(V3{m.X, -1, m.Z}), rv(V3{m.X, h * 0.5, m.Z}), float32(m.R*1.3), float32(m.R), 12, g)
		cylEx(rv(V3{m.X, h * 0.5, m.Z}), rv(V3{m.X, h * 0.85, m.Z}), float32(m.R), float32(m.R*0.6), 12, shade(g, 1.05))
		cylEx(rv(V3{m.X, h * 0.85, m.Z}), rv(V3{m.X, h, m.Z}), float32(m.R*0.6), float32(m.R*0.15), 12, shade(g, 1.1))
	}
}
