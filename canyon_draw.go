package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Отрисовка каньонов. Сетка земли (клетки 24 м) и подложка до горизонта плоские, поэтому
// вокруг каньона клетки рисует он сам: «степь» одного цвета, у края — мелкими квадратами
// по 2 м, а сам провал — сечениями поперёк оси (стены, полки, дно) и закруглением на глухом конце.
// Полоса поля у края есть и в сечениях, и в квадратах: там они одного цвета и на одной высоте,
// так что где перекрываются — не видно. Всё это строится один раз и лежит в видеокарте
// (своя сетка на каждый из 13 уровней снега).

var (
	canyonSteppe = color.RGBA{136, 146, 92, 255}  // сухая степь у края
	canyonGravel = color.RGBA{146, 136, 112, 255} // галька на дне
	canyonBed    = color.RGBA{122, 120, 112, 255} // сухое русло посередине дна
	canyonScree  = color.RGBA{150, 138, 120, 255} // осыпь
	canyonLedge  = color.RGBA{116, 120, 78, 255}  // полки, поросшие кустами
	// слои скал снизу вверх: у каждой скалы нижняя и верхняя половина
	canyonRock = [3][2]color.RGBA{
		{{172, 152, 128, 255}, {188, 170, 146, 255}},
		{{178, 140, 104, 255}, {196, 168, 134, 255}},
		{{206, 196, 176, 255}, {186, 176, 156, 255}},
	}
)

const groundCellY = -0.012 // высота клеток земли (drawDesertGround)

type canyonGeomKey struct{ i, snow int }

// canyonSnowLvl — уровень снега для сетки каньона (13 ступеней — разница с клетками
// вокруг меньше, чем между соседними клетками).
func canyonSnowLvl() int { return int(snowNow*12 + 0.5) }

// activeCanyons — каньоны, которые сейчас рисуются (ближе canyonDrawDist).
func (w *World) activeCanyons(camP V3) []int {
	var out []int
	for i := range w.Canyons {
		c := &w.Canyons[i]
		dx := math.Max(0, math.Max(c.Min[0]-camP.X, camP.X-c.Max[0]))
		dz := math.Max(0, math.Max(c.Min[1]-camP.Z, camP.Z-c.Max[1]))
		if math.Hypot(dx, dz) < canyonDrawDist {
			out = append(out, i)
		}
	}
	return out
}

// canyonCellOwned — клетку земли (x, z) рисует каньон из act.
func (w *World) canyonCellOwned(act []int, x, z int) bool {
	for _, i := range act {
		if w.Canyons[i].inZone(x, z) {
			return true
		}
	}
	return false
}

// drawCanyons — сетки каньонов (вызывается после клеток земли).
func (gm *Game) drawCanyons(act []int) {
	lvl := canyonSnowLvl()
	if gm.canyonLvl == nil {
		gm.canyonLvl = map[int]int{}
	}
	for _, i := range act {
		c := &gm.world.Canyons[i]
		if old, ok := gm.canyonLvl[i]; ok && old != lvl {
			// снег лёг или растаял — прежняя сетка больше не нужна
			if m := meshCache[canyonGeomKey{i, old}]; m != nil {
				flushTris()
				gpuMeshFree(m)
				meshCacheVerts -= len(m.p)
				delete(meshCache, canyonGeomKey{i, old})
			}
		}
		gm.canyonLvl[i] = lvl
		mid := V3{(c.Min[0] + c.Max[0]) / 2, -c.D / 2, (c.Min[1] + c.Max[1]) / 2}
		r := math.Hypot(float64(c.C1[0]-c.C0[0]+1), float64(c.C1[1]-c.C0[1]+1)) * canyonCell / 2
		if !inView(mid, r) {
			continue
		}
		drawMesh(canyonGeomKey{i, lvl}, func() {
			old := snowNow
			snowNow = float64(lvl) / 12
			c.buildGeom()
			snowNow = old
		})
	}
}

// drawFarGround — подложка до горизонта (5×5 км вокруг камеры) с дырами под каньоны;
// клетки габарита каньона, которых нет ни в сетке, ни в степи каньона, — тоже подложкой.
func (gm *Game) drawFarGround(camP V3, act []int, cx, cz, n int) {
	col := snowy(grassCol, 0.9)
	const y, half = -0.02, 2500.0
	x0, x1, z0, z1 := camP.X-half, camP.X+half, camP.Z-half, camP.Z+half
	type rect struct{ x0, x1, z0, z1 float64 }
	// дыра и под клетками сетки рядом с камерой: подложка не спорит с ними за глубину
	win := rect{float64(cx-n) * canyonCell, float64(cx+n+1) * canyonCell, float64(cz-n) * canyonCell, float64(cz+n+1) * canyonCell}
	holes := []rect{win}
	xs := []float64{x0, x1, win.x0, win.x1}
	for _, i := range act {
		c := &gm.world.Canyons[i]
		h := rect{float64(c.C0[0]) * canyonCell, float64(c.C1[0]+1) * canyonCell, float64(c.C0[1]) * canyonCell, float64(c.C1[1]+1) * canyonCell}
		holes = append(holes, h)
		xs = append(xs, clamp(h.x0, x0, x1), clamp(h.x1, x0, x1))
	}
	sortFloats(xs)
	for k := 0; k+1 < len(xs); k++ {
		a, b := xs[k], xs[k+1]
		if b-a < 1e-6 {
			continue
		}
		// какие дыры перекрывают эту полосу — те и вырезаем
		var cut [][2]float64
		for _, h := range holes {
			if h.x0 <= a && h.x1 >= b {
				cut = append(cut, [2]float64{h.z0, h.z1})
			}
		}
		z := z0
		for len(cut) > 0 || z < z1 {
			// ближайшая дыра выше z
			best := -1
			for j, ct := range cut {
				if ct[1] > z && (best < 0 || ct[0] < cut[best][0]) {
					best = j
				}
			}
			if best < 0 {
				quad(V3{a, y, z}, V3{a, y, z1}, V3{b, y, z1}, V3{b, y, z}, col)
				break
			}
			if top := math.Min(cut[best][0], z1); top > z {
				quad(V3{a, y, z}, V3{a, y, top}, V3{b, y, top}, V3{b, y, z}, col)
			}
			z = math.Max(z, cut[best][1])
			cut = append(cut[:best], cut[best+1:]...)
			if z >= z1 {
				break
			}
		}
	}
	// клетки в габарите каньонов вне степи и вне сетки
	for _, i := range act {
		c := &gm.world.Canyons[i]
		for x := c.C0[0]; x <= c.C1[0]; x++ {
			for z := c.C0[1]; z <= c.C1[1]; z++ {
				if c.inZone(x, z) || (abs(x-cx) <= n && abs(z-cz) <= n) {
					continue
				}
				xa, za := float64(x)*canyonCell, float64(z)*canyonCell
				quad(V3{xa, y, za}, V3{xa, y, za + canyonCell}, V3{xa + canyonCell, y, za + canyonCell}, V3{xa + canyonCell, y, za}, col)
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// sortFloats — сортировка вставками (точек мало).
func sortFloats(a []float64) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// ---------- сетка каньона ----------

// canyonCol — цвет участка сечения (k — номер участка от оси наружу, half — половина скалы)
// со снегом: на дне и полках лежит, на скалах — только иней.
func canyonCol(k, half int, s float64, slice int, seed int) color.RGBA {
	var c color.RGBA
	snow := 0.92
	switch k {
	case 0:
		c = canyonBed
	case 1:
		c = canyonGravel
	case 2:
		c, snow = canyonScree, 0.6
	case 3, 5, 7:
		c, snow = canyonRock[(k-3)/2][half], 0.18
	case 4, 6:
		c = canyonLedge
	default:
		c = canyonSteppe
	}
	if k >= 1 && k <= 7 {
		// камень не однотонный: соседние сечения чуть светлее или темнее
		c = shade(c, 0.95+0.1*hash01(slice*3+k*17+half, seed))
	}
	c = snowy(c, snow)
	if k < 8 && s < 24 {
		// у въезда провал только начинается: цвета переходят в степь
		c = mixCol(snowy(canyonSteppe, 0.92), c, clamp(s/24, 0, 1))
	}
	return c
}

// sectPt — точка сечения по одной стороне: u — от оси, d — глубина; k и half — участок,
// который кончается в этой точке (0 русло, 1 галька, 2 осыпь, 3/5/7 скалы — нижняя и верхняя
// половины, 4/6 полки, 8 поле у края).
type sectPt struct {
	u, d    float64
	k, half int
}

// section — сечение: дно с руслом, осыпь, скалы (каждая — два слоя), полки и полоса поля.
func (c *Canyon) section(s, wl float64) []sectPt {
	us, ds := c.edges(s, wl)
	bed := math.Min(2.5, us[1]*0.4)
	pts := []sectPt{{0, ds[0], 0, 0}, {bed, ds[0], 0, 0}, {us[1], ds[1], 1, 0}}
	for k := 2; k < 8; k++ {
		if k == 3 || k == 5 || k == 7 {
			pts = append(pts, sectPt{(us[k-1] + us[k]) / 2, (ds[k-1] + ds[k]) / 2, k, 0})
			pts = append(pts, sectPt{us[k], ds[k], k, 1})
			continue
		}
		pts = append(pts, sectPt{us[k], ds[k], k, 0})
	}
	return append(pts, sectPt{us[7] + canyonMargin, 0, 8, 0})
}

// sectNormals — нормали участков сечения (в его плоскости, к оси и вверх); out — «наружу».
func sectNormals(p []sectPt, out V3) []V3 {
	n := make([]V3, len(p)-1)
	for i := range n {
		du, dy := p[i+1].u-p[i].u, p[i].d-p[i+1].d
		n[i] = V3{0, du, 0}.Sub(out.Mul(dy)).Norm()
	}
	return n
}

// buildGeom — вся сетка каньона в мировых координатах: степь, квадраты у края, сечения, закругление.
func (c *Canyon) buildGeom() {
	steppe := snowy(canyonSteppe, 0.92)
	const sub = 2.0
	ns := int(canyonCell / sub)
	for x := c.C0[0]; x <= c.C1[0]; x++ {
		for z := c.C0[1]; z <= c.C1[1]; z++ {
			if !c.inZone(x, z) {
				continue
			}
			xa, za := float64(x)*canyonCell, float64(z)*canyonCell
			_, u, _ := c.axisAt(xa+canyonCell/2, za+canyonCell/2)
			if u > c.HWMax+canyonMargin+18 {
				quad(V3{xa, groundCellY, za}, V3{xa, groundCellY, za + canyonCell}, V3{xa + canyonCell, groundCellY, za + canyonCell}, V3{xa + canyonCell, groundCellY, za}, steppe)
				continue
			}
			// у края: квадратами по 2 м — там, где нет сечений; подряд идущие — одной полосой
			for j := 0; j < ns; j++ {
				z0 := za + float64(j)*sub
				run := -1
				flush := func(end int) {
					if run >= 0 {
						x0, x1 := xa+float64(run)*sub, xa+float64(end)*sub
						quad(V3{x0, groundCellY, z0}, V3{x0, groundCellY, z0 + sub}, V3{x1, groundCellY, z0 + sub}, V3{x1, groundCellY, z0}, steppe)
						run = -1
					}
				}
				for i := 0; i < ns; i++ {
					px, pz := xa+(float64(i)+0.5)*sub, z0+sub/2
					s, u, wl := c.axisAt(px, pz)
					draw := s < -1.5
					if !draw {
						us, _ := c.edges(s, wl)
						draw = u >= us[7]+canyonMargin-2
					}
					if draw {
						if run < 0 {
							run = i
						}
					} else {
						flush(i)
					}
				}
				flush(ns)
			}
		}
	}
	// сечения вдоль оси: от 3 м перед въездом до глухого конца
	type slice struct {
		a, n V3 // точка оси и «лево»
		s    float64
	}
	var sl []slice
	tan := func(j int) V3 {
		a, b := c.Pts[max(0, j-1)], c.Pts[min(len(c.Pts)-1, j+1)]
		return V3{b[0] - a[0], 0, b[1] - a[1]}.Norm()
	}
	t0 := tan(0)
	sl = append(sl, slice{V3{c.Pts[0][0], 0, c.Pts[0][1]}.Sub(t0.Mul(3)), V3{-t0.Z, 0, t0.X}, -3})
	for j := range c.Pts {
		t := tan(j)
		sl = append(sl, slice{V3{c.Pts[j][0], 0, c.Pts[j][1]}, V3{-t.Z, 0, t.X}, c.Cum[j]})
	}
	for _, side := range []float64{1, -1} {
		wl := (side + 1) / 2
		var prev, prevN []V3
		for si, q := range sl {
			p := c.section(q.s, wl)
			pts := make([]V3, len(p))
			for i, e := range p {
				pts[i] = q.a.Add(q.n.Mul(side * e.u))
				pts[i].Y = groundCellY - e.d
			}
			nrms := sectNormals(p, q.n.Mul(side))
			if prev != nil {
				canyonStrip(prev, pts, prevN, nrms, p, q.s, si, c.Seed, false)
			}
			prev, prevN = pts, nrms
		}
	}
	// глухой конец — закругление: сечения веером от левой стены к правой
	last := sl[len(sl)-1]
	t := V3{last.n.Z, 0, -last.n.X} // вперёд по оси
	const fan = 18
	var prev, prevN []V3
	for m := 0; m <= fan; m++ {
		phi := float64(m) / fan * math.Pi
		dir := last.n.Mul(math.Cos(phi)).Add(t.Mul(math.Sin(phi)))
		p := c.section(c.Len, 1-phi/math.Pi)
		pts := make([]V3, len(p))
		for i, e := range p {
			pts[i] = last.a.Add(dir.Mul(e.u))
			pts[i].Y = groundCellY - e.d
		}
		nrms := sectNormals(p, dir)
		if prev != nil {
			canyonStrip(prev, pts, prevN, nrms, p, c.Len, len(sl)+m, c.Seed, true)
		}
		prev, prevN = pts, nrms
	}
}

// canyonStrip — полоса между соседними сечениями. fan — сечения веером (у оси сходятся в точку).
func canyonStrip(prev, cur, prevN, curN []V3, p []sectPt, s float64, slice, seed int, fan bool) {
	for i := 0; i+1 < len(p); i++ {
		k, half := p[i+1].k, p[i+1].half
		col := canyonCol(k, half, s, slice, seed)
		a, b, cc, d := prev[i], cur[i], cur[i+1], prev[i+1]
		switch {
		case fan && i == 0:
			tri(a, cc, d, col)
		case k <= 1 || k == 8:
			quad(a, b, cc, d, col) // дно и поле — плоские, как клетки земли
		default:
			triN(a, b, cc, prevN[i], curN[i], curN[i], col)
			triN(a, cc, d, prevN[i], curN[i], prevN[i], col)
		}
	}
}

// drawCanyonsOnMap — каньоны на мини-карте: тёмные провалы вдоль оси.
func drawCanyonsOnMap(w *World, m func(x, z float64) rl.Vector2, k float64) {
	for i := range w.Canyons {
		c := &w.Canyons[i]
		for j := 0; j+3 < len(c.Pts); j += 3 {
			a, b := c.Pts[j], c.Pts[j+3]
			rl.DrawLineEx(m(a[0], a[1]), m(b[0], b[1]), float32(math.Max(3, 1.4*c.HWMax*k)), color.RGBA{96, 70, 54, 255})
		}
	}
}
