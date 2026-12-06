package main

import (
	"image/color"
	"math"
	"math/rand"
)

// Городок. Внутри кольцевой раньше были поля с редкими домами — теперь сетка улиц
// с тротуарами, зебрами и фонарями, кварталы домов вдоль улиц (в центре — старый город
// с магазинами, дальше — частный сектор) и полицейский участок.

// Crossing — пешеходный переход: центр и направление улицы.
type Crossing struct {
	P, Dir V3
}

const gridStep = 64.0

// buildGrid — улицы сеткой, дома вдоль них, участок полиции.
func (w *World) buildGrid(rad func(float64) float64) {
	start := len(w.Boxes)
	defer func() { w.NewBoxes = append(w.NewBoxes, w.Boxes[start:]...) }()
	rng := rand.New(rand.NewSource(2026))
	nOld := len(w.Streets)
	inside := func(x, z float64) bool {
		a := math.Atan2(z, x)
		return math.Hypot(x, z) < rad(a)-9
	}
	pointOK := func(x, z float64) bool {
		if !inside(x, z) || w.riverEdge(x, z) < 7 || w.dragDist(x, z) < 14 {
			return false
		}
		if math.Hypot(x-w.G.X, z-w.G.Z) < 30 || math.Hypot(x-w.House.X, z-w.House.Z) < 22 {
			return false
		}
		for _, b := range w.Boxes {
			if (b.Solid || b.Col.A > 0) && x > b.Min.X-2 && x < b.Max.X+2 && z > b.Min.Z-2 && z < b.Max.Z+2 {
				return false
			}
		}
		if w.inBuilding(x, z, 2) {
			return false
		}
		if b, k := w.biomeAt(x, z); b != nil && k > 0 {
			return false
		}
		return true
	}
	// по старым бульварам улица не идёт второй раз
	alongOld := func(a, b [2]float64) bool {
		n, near := 0, 0
		for t := 0.0; t <= 1.0001; t += 0.1 {
			x, z := a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t
			n++
			for _, s := range w.Streets[:nOld] {
				if segDist(x, z, s[0], s[1]) < streetHW+3 {
					near++
					break
				}
			}
		}
		return near*10 > n*4
	}
	segOK := func(a, b [2]float64) bool {
		l := math.Hypot(b[0]-a[0], b[1]-a[1])
		for d := 0.0; d <= l; d += 3 {
			t := d / l
			if !pointOK(a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t) {
				return false
			}
		}
		return !alongOld(a, b)
	}
	const n = 7
	node := func(i, j int) [2]float64 { return [2]float64{float64(i) * gridStep, float64(j)*gridStep + 2} }
	deg := map[[2]int]int{}
	type seg struct {
		a, b   [2]float64
		ia, ib [2]int
	}
	var segs []seg
	for i := -n; i <= n; i++ {
		for j := -n; j <= n; j++ {
			for _, d := range [][2]int{{1, 0}, {0, 1}} {
				a, b := node(i, j), node(i+d[0], j+d[1])
				if segOK(a, b) {
					segs = append(segs, seg{a, b, [2]int{i, j}, [2]int{i + d[0], j + d[1]}})
					deg[[2]int{i, j}]++
					deg[[2]int{i + d[0], j + d[1]}]++
				}
			}
		}
	}
	for _, s := range segs {
		w.Streets = append(w.Streets, [2][2]float64{s.a, s.b})
	}
	// зебры у перекрёстков
	for _, s := range segs {
		for _, end := range []struct {
			p, q [2]float64
			id   [2]int
		}{{s.a, s.b, s.ia}, {s.b, s.a, s.ib}} {
			if deg[end.id] < 3 {
				continue
			}
			dir := nrm(V3{end.q[0] - end.p[0], 0, end.q[1] - end.p[1]})
			w.Crossings = append(w.Crossings, Crossing{V3{end.p[0], 0, end.p[1]}.Add(dir.Mul(streetHW + 4)), dir})
		}
	}

	// дома вдоль новых улиц
	seed := uint32(5150)
	addB := func(b Building) bool {
		b.Max.Y = math.Max(b.Max.Y, 2.6)
		if !w.lotFree(b.Min, V3{b.Max.X, 0, b.Max.Z}, 1.2) {
			return false
		}
		seed = seed*1664525 + 1013904223
		b.Seed = seed
		w.Buildings = append(w.Buildings, b)
		w.Boxes = append(w.Boxes, box(V3{b.Min.X, 0, b.Min.Z}, V3{b.Max.X, b.Max.Y, b.Max.Z}, color.RGBA{}, true, false))
		return true
	}
	center := V3{0, 0, 130}
	// участок полиции — первым, на ближайшей к центру улице
	bestD, best := 1e18, -1
	for i, s := range segs {
		m := V3{(s.a[0] + s.b[0]) / 2, 0, (s.a[1] + s.b[1]) / 2}
		if d := m.Dist2D(center); d < bestD && d > 40 {
			bestD, best = d, i
		}
	}
	policeDone := false
	tryPolice := func(s seg) bool {
		alongX := s.a[1] == s.b[1]
		l := math.Hypot(s.b[0]-s.a[0], s.b[1]-s.a[1])
		for _, t := range []float64{0.5, 0.35, 0.65} {
			for _, sd := range []float64{1, -1} {
				mx, mz := s.a[0]+(s.b[0]-s.a[0])*t, s.a[1]+(s.b[1]-s.a[1])*t
				var b Building
				var spot [3]float64
				front := 0
				if alongX {
					z0, z1 := mz+sd*(streetHW+3.4), mz+sd*(streetHW+3.4+15)
					if z0 > z1 {
						z0, z1 = z1, z0
					}
					front = map[bool]int{true: 1, false: 0}[sd > 0]
					b = Building{Min: V3{mx - 12, 0, z0}, Max: V3{mx + 12, 3 * 3.4, z1}}
					spot = [3]float64{mx + 2, mz + sd*2.4, math.Pi / 2}
				} else {
					x0, x1 := mx+sd*(streetHW+3.4), mx+sd*(streetHW+3.4+15)
					if x0 > x1 {
						x0, x1 = x1, x0
					}
					front = map[bool]int{true: 3, false: 2}[sd > 0]
					b = Building{Min: V3{x0, 0, mz - 12}, Max: V3{x1, 3 * 3.4, mz + 12}}
					spot = [3]float64{mx + sd*2.4, mz + 2, 0}
				}
				_ = l
				b.Kind, b.Floors, b.Front = bldOld, 3, front
				b.Wall, b.Trim, b.Roof = color.RGBA{206, 218, 232, 255}, color.RGBA{240, 242, 246, 255}, color.RGBA{70, 76, 90, 255}
				b.Sign = "ПОЛИЦИЈА"
				if addB(b) {
					w.PoliceSpot = spot
					w.PoliceC = V3{(b.Min.X + b.Max.X) / 2, 0, (b.Min.Z + b.Max.Z) / 2}
					w.Labels = append(w.Labels, Label{signPos(b.Min, b.Max, front), "ПОЛИЦИЈА", color.RGBA{30, 60, 150, 255}})
					return true
				}
			}
		}
		return false
	}
	if best >= 0 {
		policeDone = tryPolice(segs[best])
	}
	for i := 0; !policeDone && i < len(segs); i++ {
		policeDone = tryPolice(segs[i])
	}

	for _, s := range segs {
		alongX := s.a[1] == s.b[1]
		l := math.Hypot(s.b[0]-s.a[0], s.b[1]-s.a[1])
		for _, sd := range []float64{1, -1} {
			for d := 9.0 + rng.Float64()*4; d < l-9; {
				lw := 10 + rng.Float64()*6
				deep := 9 + rng.Float64()*4
				t := (d + lw/2) / l
				mx, mz := s.a[0]+(s.b[0]-s.a[0])*t, s.a[1]+(s.b[1]-s.a[1])*t
				dist := V3{mx, 0, mz}.Dist2D(center)
				var min, max V3
				front := 0
				off0, off1 := streetHW+3.2, streetHW+3.2+deep
				if alongX {
					z0, z1 := mz+sd*off0, mz+sd*off1
					if z0 > z1 {
						z0, z1 = z1, z0
					}
					min, max = V3{mx - lw/2, 0, z0}, V3{mx + lw/2, 0, z1}
					front = map[bool]int{true: 1, false: 0}[sd > 0]
				} else {
					x0, x1 := mx+sd*off0, mx+sd*off1
					if x0 > x1 {
						x0, x1 = x1, x0
					}
					min, max = V3{x0, 0, mz - lw/2}, V3{x1, 0, mz + lw/2}
					front = map[bool]int{true: 3, false: 2}[sd > 0]
				}
				r := rng.Float64()
				switch {
				case dist < 190 || (dist < 300 && r < 0.45):
					floors := 2 + rng.Intn(2)
					if dist < 190 {
						floors = 3 + rng.Intn(3)
					}
					b := Building{Min: min, Max: V3{max.X, float64(floors) * 3.3, max.Z}, Kind: bldOld, Floors: floors,
						Wall: oldWalls[rng.Intn(len(oldWalls))], Trim: color.RGBA{236, 230, 214, 255}, Roof: tileRoof, Front: front}
					if rng.Float64() < 0.3 {
						b.Roof = color.RGBA{86, 88, 94, 255}
					}
					if rng.Float64() < 0.5 && dist < 260 {
						b.Sign = shopSigns[rng.Intn(len(shopSigns))]
					}
					if addB(b) && b.Sign != "" {
						w.Labels = append(w.Labels, Label{signPos(b.Min, b.Max, front), b.Sign, signColor(b.Sign)})
					}
				default:
					w.familyHouse(rng, min.Add(max).Mul(0.5), front, addB)
				}
				d += lw + 2.5 + rng.Float64()*4
			}
		}
		// фонари — через один пролёт, по очереди с разных сторон
		ux, uz := (s.b[0]-s.a[0])/l, (s.b[1]-s.a[1])/l
		for d, k := 20.0, 0; d < l-12; d, k = d+44, k+1 {
			sd := float64(1 - 2*(k%2))
			p := V3{s.a[0] + ux*d - uz*sd*(streetHW+1.3), 0, s.a[1] + uz*d + ux*sd*(streetHW+1.3)}
			if w.riverEdge(p.X, p.Z) < 2 || w.roadDist(p.X, p.Z) < 6 || w.inBuilding(p.X, p.Z, 0.5) {
				continue
			}
			w.Lamps = append(w.Lamps, [2]V3{p, V3{uz * sd, 0, -ux * sd}})
			w.Boxes = append(w.Boxes, box(V3{p.X - 0.12, 0, p.Z - 0.12}, V3{p.X + 0.12, 7, p.Z + 0.12}, color.RGBA{}, true, false))
		}
	}
}

// drawCrossings — «зебры» у перекрёстков городка.
func (gm *Game) drawCrossings(camP V3) {
	white := snowy(color.RGBA{236, 236, 230, 255}, 0.4)
	for _, c := range gm.world.Crossings {
		if c.P.Dist2D(camP) > 160 || !inView(c.P, 6) {
			continue
		}
		across := V3{-c.Dir.Z, 0, c.Dir.X}
		for k := -3; k <= 3; k++ {
			m := c.P.Add(across.Mul(float64(k) * 1.05))
			a := m.Add(c.Dir.Mul(-1.4)).Add(across.Mul(-0.28))
			b := m.Add(c.Dir.Mul(1.4)).Add(across.Mul(-0.28))
			cc := m.Add(c.Dir.Mul(1.4)).Add(across.Mul(0.28))
			d := m.Add(c.Dir.Mul(-1.4)).Add(across.Mul(0.28))
			a.Y, b.Y, cc.Y, d.Y = 0.021, 0.021, 0.021, 0.021
			quad(a, b, cc, d, white)
		}
	}
}

// clearStreets — сносит дома, стоявшие раньше улиц сеткой, если улица прошла по ним:
// раньше несколько домов стояли прямо на асфальте и тротуаре (машина упиралась в стену
// посреди дороги, пешеходы шли сквозь дом). Дома с вывесками не трогаются.
func (w *World) clearStreets() {
	gone := func(b Building) bool {
		if b.Sign != "" {
			return false
		}
		for _, s := range w.Streets {
			dx, dz := s[1][0]-s[0][0], s[1][1]-s[0][1]
			l := math.Hypot(dx, dz)
			for d := 0.0; d <= l; d += 1 {
				x, z := s[0][0]+dx*d/l, s[0][1]+dz*d/l
				cx, cz := clamp(x, b.Min.X, b.Max.X), clamp(z, b.Min.Z, b.Max.Z)
				if math.Hypot(x-cx, z-cz) < streetHW+2.2 {
					return true
				}
			}
		}
		return false
	}
	sameBox := func(bx Box, b Building) bool {
		return bx.Col.A == 0 && bx.Min.X == b.Min.X && bx.Min.Z == b.Min.Z && bx.Max.X == b.Max.X && bx.Max.Z == b.Max.Z
	}
	keep := w.Buildings[:0]
	var removed []Building
	for _, b := range w.Buildings {
		if gone(b) {
			removed = append(removed, b)
			continue
		}
		keep = append(keep, b)
	}
	w.Buildings = keep
	if len(removed) == 0 {
		return
	}
	drop := func(list []Box) []Box {
		out := list[:0]
		for _, bx := range list {
			hit := false
			for _, b := range removed {
				if sameBox(bx, b) {
					hit = true
					break
				}
			}
			if !hit {
				out = append(out, bx)
			}
		}
		return out
	}
	w.Boxes = drop(w.Boxes)
	w.NewBoxes = drop(w.NewBoxes)
}
