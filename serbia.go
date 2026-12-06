package main

import (
	"image/color"
	"math"
	"math/rand"
)

// Сербия. На месте пустыни — Белград: Дунав и Сава с мостами, Калемегдан на слиянии рек,
// старый город с пекарнями, кафанами и «кладионицами», Новый Белград с панельными
// «блоками», на окраинах — серые многоэтажки «как в Союзе» и недостроенные кирпичные
// дома с торчащей арматурой. Над городом — гора Авала с телебашней.

type River struct {
	Name string
	Pts  [][2]float64 // осевая линия
	HW   float64      // полуширина русла
	Col  color.RGBA
}

// Span — мост: участок дороги над водой.
type Span struct {
	A, B  [2]float64 // концы — на берегах
	HW    float64    // полуширина настила
	Name  string
	Pylon bool // вантовый мост с пилоном («Мост на Аде»)
}

type Building struct {
	Min, Max V3
	Kind     int
	Floors   int
	Wall     color.RGBA
	Trim     color.RGBA // балконы, карнизы, наличники
	Roof     color.RGBA
	Seed     uint32
	Front    int    // грань-фасад: 0 +z, 1 −z, 2 +x, 3 −x
	Sign     string // вывеска на первом этаже
}

const (
	bldSlab  = iota // панельный дом-«ламела»
	bldTower        // точечная многоэтажка
	bldOld          // дом старого города
	bldBrick        // недостроенный кирпичный дом с арматурой
	bldHouse        // частный дом под черепицей
	bldKiosk        // киоск-«трафика»
)

const streetHW = 4.0 // полуширина бульвара

// ---------- реки ----------

// buildRivers — Сава приходит с запада, Дунав с северо-запада; сливаются у Калемегдана,
// дальше Дунав уходит на восток. Обе реки пересекают кольцевую дорогу по мостам.
func (w *World) buildRivers(rad func(float64) float64) {
	pt := func(a, r float64) [2]float64 { return [2]float64{math.Cos(a) * r, math.Sin(a) * r} }
	c0 := [2]float64{-150, -170}
	w.Confluence = V3{c0[0], 0, c0[1]}
	const aS, aD0, aD1 = 3.75, 4.35, 6.05
	rS, rD0, rD1 := rad(aS), rad(aD0), rad(aD1)
	w.Rivers = append(w.Rivers, River{Name: "Сава", HW: 22, Col: color.RGBA{64, 102, 98, 255},
		Pts: [][2]float64{pt(aS, 2400), pt(aS, rS+80), pt(aS, rS), pt(aS, rS-40), {-235, -200}, c0}})
	w.Rivers = append(w.Rivers, River{Name: "Дунав", HW: 32, Col: color.RGBA{58, 96, 108, 255},
		Pts: [][2]float64{pt(aD0, 2400), pt(aD0, rD0+80), pt(aD0, rD0), pt(aD0, rD0-40), {-146, -260}, c0,
			{30, -110}, {150, -60}, pt(aD1, rD1-40), pt(aD1, rD1), pt(aD1, rD1+80), pt(aD1, 2400)}})
}

// riverEdge — расстояние до кромки воды (отрицательное — точка в реке).
func (w *World) riverEdge(x, z float64) float64 {
	best := 1e18
	for i := range w.Rivers {
		r := &w.Rivers[i]
		for j := 0; j+1 < len(r.Pts); j++ {
			if d := segDist(x, z, r.Pts[j], r.Pts[j+1]) - r.HW; d < best {
				best = d
			}
		}
	}
	return best
}

func (w *World) inRiver(x, z, margin float64) bool { return w.riverEdge(x, z) < margin }

// pushOutOfRiver — в реку не заехать и не зайти. На мосту — держат перила.
func (w *World) pushOutOfRiver(x, z *float64, rad float64) bool {
	if len(w.Rivers) == 0 || w.riverEdge(*x, *z) > rad {
		return false
	}
	if w.onRoad(*x, *z) {
		return false // на настиле моста
	}
	// у моста — перила: возвращаем на настил
	for _, sp := range w.Spans {
		dx, dz := sp.B[0]-sp.A[0], sp.B[1]-sp.A[1]
		l2 := dx*dx + dz*dz
		if l2 < 1e-6 {
			continue
		}
		t := ((*x-sp.A[0])*dx + (*z-sp.A[1])*dz) / l2
		if t < 0 || t > 1 {
			continue
		}
		px, pz := sp.A[0]+dx*t, sp.A[1]+dz*t
		ex, ez := *x-px, *z-pz
		d := math.Hypot(ex, ez)
		if d < sp.HW+rad+1.5 && d > 1e-6 {
			k := (sp.HW - 0.15) / d
			*x, *z = px+ex*k, pz+ez*k
			return true
		}
	}
	pushed := false
	for i := range w.Rivers {
		r := &w.Rivers[i]
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l2 := dx*dx + dz*dz
			t := clamp(((*x-a[0])*dx+(*z-a[1])*dz)/l2, 0, 1)
			px, pz := a[0]+dx*t, a[1]+dz*t
			ex, ez := *x-px, *z-pz
			d := math.Hypot(ex, ez)
			min := r.HW + rad
			if d >= min {
				continue
			}
			if d < 1e-6 {
				ex, ez, d = -dz, dx, math.Sqrt(l2)
			}
			*x, *z = px+ex/d*min, pz+ez/d*min
			pushed = true
		}
	}
	return pushed
}

func (w *World) streetDist(x, z float64) float64 {
	best := 1e9
	for _, s := range w.Streets {
		if d := segDist(x, z, s[0], s[1]); d < best {
			best = d
		}
	}
	return best
}

// lotFree — можно ли поставить дом в прямоугольник (с отступом m от всего остального).
func (w *World) lotFree(min, max V3, m float64) bool {
	for _, b := range w.Boxes {
		if min.X-m < b.Max.X && max.X+m > b.Min.X && min.Z-m < b.Max.Z && max.Z+m > b.Min.Z {
			return false
		}
	}
	for _, o := range w.Buildings {
		if min.X-m < o.Max.X && max.X+m > o.Min.X && min.Z-m < o.Max.Z && max.Z+m > o.Min.Z {
			return false
		}
	}
	sx := math.Max(3, (max.X-min.X)/6)
	sz := math.Max(3, (max.Z-min.Z)/6)
	for x := min.X - m; x <= max.X+m+0.01; x += sx {
		for z := min.Z - m; z <= max.Z+m+0.01; z += sz {
			if w.riverEdge(x, z) < 4 || w.roadDist(x, z) < roadW/2+3 || w.wayDist(x, z) < 4.5 ||
				w.streetDist(x, z) < streetHW+2.5 || w.highwayDist(x, z) < roadW/2+4 || w.dragDist(x, z) < 12 {
				return false
			}
			if w.nearSettlement(x, z) || math.Hypot(x-w.G.X, z-w.G.Z) < 45 || math.Hypot(x-w.House.X, z-w.House.Z) < 25 {
				return false
			}
			if b, k := w.biomeAt(x, z); b != nil && k > 0 {
				return false
			}
		}
	}
	return true
}

// ---------- город ----------

var (
	oldWalls   = []color.RGBA{{222, 206, 168, 255}, {214, 186, 150, 255}, {206, 196, 176, 255}, {226, 214, 190, 255}, {198, 170, 140, 255}, {214, 200, 158, 255}}
	panelWalls = []color.RGBA{{168, 166, 158, 255}, {182, 176, 162, 255}, {158, 160, 160, 255}, {176, 168, 150, 255}}
	houseWalls = []color.RGBA{{226, 210, 170, 255}, {236, 224, 200, 255}, {214, 186, 146, 255}, {200, 206, 190, 255}, {232, 200, 160, 255}}
	tileRoof   = color.RGBA{168, 76, 50, 255}
	shopSigns  = []string{"ПЕКАРА", "КАФАНА «КОД ЗОРАНА»", "АПОТЕКА", "МЕЊАЧНИЦА", "ТРАФИКА", "КЛАДИОНИЦА", "БУРЕК · ЈОГУРТ", "ЋЕВАПИ · ПЉЕСКАВИЦА", "МАРКЕТ", "ФРИЗЕР", "ПОШТА", "ПИЦЕРИЈА", "КАФИЋ", "ЗЛАТАРА", "ПИЈАЦА"}
)

// buildBelgrade — бульвары, дома, «панельки», Калемегдан, храм, «Западные ворота» и Авала.
func (w *World) buildBelgrade(rad func(float64) float64) {
	start := len(w.Boxes)
	defer func() { w.NewBoxes = append(w.NewBoxes, w.Boxes[start:]...) }()
	rng := rand.New(rand.NewSource(1804))
	pt := func(a, r float64) [2]float64 { return [2]float64{math.Cos(a) * r, math.Sin(a) * r} }
	rg := rad(math.Pi / 2)
	dz := w.DragA.Z
	if w.DragDir.X == 0 {
		dz = 0
	}
	street := func(a, b [2]float64) { w.Streets = append(w.Streets, [2][2]float64{a, b}) }
	street([2]float64{0, rg}, [2]float64{0, dz})          // бульвар от кольцевой к драг-полосе
	street(pt(2.84, rad(2.84)), pt(0.3, rad(0.3)))        // поперечный бульвар с запада на восток
	street([2]float64{-60, dz}, [2]float64{-120, -45})    // к старому городу
	street([2]float64{-120, -45}, [2]float64{-205, -55})  // вдоль Калемегдана
	street([2]float64{-205, -55}, [2]float64{-260, -300}) // через Саву — в Новый Белград
	street([2]float64{-260, -300}, pt(4.05, rad(4.05)))   // из Нового Белграда — на кольцевую

	// Калемегдан — крепость на слиянии рек
	K := V3{-150, 0, -100}
	w.Kalemegdan = K
	stone := color.RGBA{170, 158, 134, 255}
	kw := func(x0, z0, x1, z1, h float64, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{K.X + x0, 0, K.Z + z0}, V3{K.X + x1, h, K.Z + z1}, stone, solid, false))
	}
	kw(-25, -22, 25, -19.5, 6, true)
	kw(-25, 19.5, -4.5, 22, 6, true)
	kw(4.5, 19.5, 25, 22, 6, true)
	kw(-25, -22, -22.5, 22, 6, true)
	kw(22.5, -22, 25, 22, 6, true)
	for _, c := range [][2]float64{{-25, -22}, {25, -22}, {-25, 22}, {25, 22}} {
		kw(c[0]-3.5, c[1]-3.5, c[0]+3.5, c[1]+3.5, 9, true) // угловые башни
	}
	kw(-4.5, 19.5, 4.5, 22, 6, false) // ворота: проезд под аркой рисуется отдельно
	w.Boxes[len(w.Boxes)-1].Min.Y = 4.2
	w.Boxes = append(w.Boxes, box(V3{K.X - 0.8, 0, K.Z - 13.8}, V3{K.X + 0.8, 14, K.Z - 12.2}, color.RGBA{150, 140, 120, 255}, true, false)) // «Победник»
	w.Labels = append(w.Labels, Label{V3{K.X, 9.5, K.Z + 23}, "КАЛЕМЕГДАН", color.RGBA{120, 90, 50, 255}})
	w.Flags = append(w.Flags, V3{K.X + 25, 9, K.Z - 22}, V3{K.X - 25, 9, K.Z - 22})

	// храм Святого Саввы — белый, с зелёными куполами
	C := V3{90, 0, rg * 0.55}
	w.Church = C
	w.Boxes = append(w.Boxes, box(V3{C.X - 17, 0, C.Z - 17}, V3{C.X + 17, 22, C.Z + 17}, color.RGBA{236, 234, 226, 255}, true, false))
	w.Labels = append(w.Labels, Label{V3{C.X, 26, C.Z - 19}, "ХРАМ СВЕТОГ САВЕ", color.RGBA{60, 110, 90, 255}})

	// Авала с телебашней — на юге, видна отовсюду
	w.Avala = V3{60, 0, 1250}

	// «Западные ворота Белграда» (Генекс) — у въезда в Новый Белград
	for _, c := range [][2]float64{{-215, -345}, {-235, -335}, {-200, -330}, {-250, -320}, {-225, -310}} {
		min, max := V3{c[0] - 26, 0, c[1] - 8}, V3{c[0] + 26, 0, c[1] + 8}
		if w.lotFree(min, max, 3) {
			w.Genex = V3{c[0], 0, c[1]}
			w.Boxes = append(w.Boxes,
				box(V3{c[0] - 26, 0, c[1] - 7}, V3{c[0] - 12, 92, c[1] + 7}, color.RGBA{}, true, false),
				box(V3{c[0] + 12, 0, c[1] - 7}, V3{c[0] + 26, 76, c[1] + 7}, color.RGBA{}, true, false))
			w.Labels = append(w.Labels, Label{V3{c[0], 6, c[1] + 9}, "ЗАПАДНА КАПИЈА БЕОГРАДА", color.RGBA{90, 90, 96, 255}})
			break
		}
	}

	seed := uint32(77)
	addB := func(b Building) bool {
		b.Max.Y = math.Max(b.Max.Y, 2.6)
		if !w.lotFree(b.Min, V3{b.Max.X, 0, b.Max.Z}, 1.5) {
			return false
		}
		seed = seed*1664525 + 1013904223
		b.Seed = seed
		w.Buildings = append(w.Buildings, b)
		// столкновения — коробкой (сама постройка рисуется отдельно, со всеми окнами)
		w.Boxes = append(w.Boxes, box(V3{b.Min.X, 0, b.Min.Z}, V3{b.Max.X, b.Max.Y, b.Max.Z}, color.RGBA{}, true, false))
		return true
	}
	panel := func(c [2]float64, long, deep float64, alongX bool, floors int, tower bool) bool {
		hx, hz := long/2, deep/2
		if !alongX {
			hx, hz = hz, hx
		}
		k := bldSlab
		if tower {
			k = bldTower
		}
		front := 0
		if !alongX {
			front = 2
		}
		return addB(Building{Min: V3{c[0] - hx, 0, c[1] - hz}, Max: V3{c[0] + hx, float64(floors) * 2.9, c[1] + hz}, Kind: k, Floors: floors,
			Wall: panelWalls[rng.Intn(len(panelWalls))], Trim: color.RGBA{198, 194, 184, 255}, Roof: color.RGBA{92, 92, 96, 255}, Front: front})
	}
	// кварталы панельных домов: Новый Белград и окраины
	cluster := func(c [2]float64, n int, spread float64) {
		placed := 0
		for try := 0; try < 260 && placed < n; try++ {
			p := [2]float64{c[0] + (rng.Float64()*2-1)*spread, c[1] + (rng.Float64()*2-1)*spread}
			if rng.Float64() < 0.3 {
				if panel(p, 18, 18, true, 14+rng.Intn(8), true) {
					placed++
				}
				continue
			}
			if panel(p, 40+rng.Float64()*26, 12, rng.Intn(2) == 0, 8+rng.Intn(6), false) {
				placed++
			}
		}
	}
	cluster([2]float64{-262, -292}, 7, 70)       // Новый Белград
	cluster(pt(1.2, rad(1.2)+110), 5, 75)        // окраина на юго-востоке
	cluster(pt(4.95, rad(4.95)+110), 5, 75)      // окраина на севере
	cluster(pt(2.75, rad(2.75)+110), 4, 70)      // окраина на юго-западе
	cluster([2]float64{110, -290}, 4, 70)        // за Дунаем
	cluster(pt(0.45-0.18, rad(0.27)+120), 3, 50) // у восточного въезда

	// старый город вдоль бульваров: 4–6 этажей, высокие крыши, вывески
	oldHouse := func(min, max V3, front int) {
		floors := 4 + rng.Intn(3)
		b := Building{Min: min, Max: V3{max.X, float64(floors) * 3.3, max.Z}, Kind: bldOld, Floors: floors,
			Wall: oldWalls[rng.Intn(len(oldWalls))], Trim: color.RGBA{236, 230, 214, 255}, Roof: tileRoof, Front: front}
		if rng.Float64() < 0.3 {
			b.Roof = color.RGBA{86, 88, 94, 255} // мансарда под жестью
		}
		if rng.Float64() < 0.55 {
			b.Sign = shopSigns[rng.Intn(len(shopSigns))]
		}
		if addB(b) && b.Sign != "" {
			w.Labels = append(w.Labels, Label{signPos(min, max, front), b.Sign, signColor(b.Sign)})
		}
	}
	// вдоль главного бульвара (x = 0)
	for z := dz + 26.0; z < rg-30; z += 22 + rng.Float64()*6 {
		for _, sd := range []float64{1, -1} {
			d := 12 + rng.Float64()*4
			lw := 16 + rng.Float64()*6
			x0, x1 := sd*(streetHW+3.5), sd*(streetHW+3.5+d)
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			front := 3
			if sd < 0 {
				front = 2
			}
			if z < rg*0.62 {
				oldHouse(V3{x0, 0, z}, V3{x1, 0, z + lw}, front)
			} else {
				w.familyHouse(rng, V3{(x0 + x1) / 2, 0, z + lw/2}, front, addB)
			}
		}
	}
	// вдоль поперечного бульвара
	sb := w.Streets[1]
	for t := 0.06; t < 0.94; t += 0.028 + rng.Float64()*0.01 {
		x := sb[0][0] + (sb[1][0]-sb[0][0])*t
		zc := sb[0][1] + (sb[1][1]-sb[0][1])*t
		if math.Abs(x) < 30 {
			continue // перекрёсток
		}
		for _, sd := range []float64{1, -1} {
			d := 11 + rng.Float64()*4
			lw := 15 + rng.Float64()*6
			z0, z1 := zc+sd*(streetHW+3.5), zc+sd*(streetHW+3.5+d)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			front := 1
			if sd < 0 {
				front = 0
			}
			if math.Abs(x) < 230 {
				oldHouse(V3{x, 0, z0}, V3{x + lw, 0, z1}, front)
			} else {
				w.familyHouse(rng, V3{x + lw/2, 0, (z0 + z1) / 2}, front, addB)
			}
		}
	}
	// у Калемегдана и по дороге к Саве
	for _, s := range w.Streets[2:5] {
		for t := 0.15; t < 0.9; t += 0.2 {
			x := s[0][0] + (s[1][0]-s[0][0])*t
			zc := s[0][1] + (s[1][1]-s[0][1])*t
			for _, sd := range []float64{1, -1} {
				c := V3{x + sd*17, 0, zc + sd*13}
				oldHouse(V3{c.X - 8, 0, c.Z - 6}, V3{c.X + 8, 0, c.Z + 6}, 0)
			}
		}
	}
	// частный сектор на юге: кирпичные дома, многие так и не достроены
	for try, n := 0, 0; try < 900 && n < 46; try++ {
		c := V3{(rng.Float64()*2 - 1) * 330, 0, dz + 40 + rng.Float64()*(rg-dz-60)}
		if math.Hypot(c.X, c.Z) > rg-25 {
			continue
		}
		if w.familyHouse(rng, c, rng.Intn(4), addB) {
			n++
		}
	}
	// и у деревенских домов за кольцевой
	for _, v := range w.Village {
		for k := 0; k < 3; k++ {
			a := rng.Float64() * 2 * math.Pi
			w.familyHouse(rng, v.Add(V3{math.Cos(a) * (22 + rng.Float64()*14), 0, math.Sin(a) * (22 + rng.Float64()*14)}), rng.Intn(4), addB)
		}
	}
	// киоски у перекрёстков
	for _, c := range [][2]float64{{9.5, dz + 16}, {-9.5, 120}, {9.5, 170}, {-9.5, 260}, {60, 128}, {-90, 132}} {
		if addB(Building{Min: V3{c[0] - 1.3, 0, c[1] - 1.1}, Max: V3{c[0] + 1.3, 2.5, c[1] + 1.1}, Kind: bldKiosk, Floors: 1,
			Wall: color.RGBA{238, 238, 232, 255}, Trim: color.RGBA{40, 80, 160, 255}, Roof: color.RGBA{40, 80, 160, 255}}) {
			w.Labels = append(w.Labels, Label{V3{c[0], 3.1, c[1]}, "ТРАФИКА", color.RGBA{40, 80, 160, 255}})
		}
	}
	// фонари вдоль бульваров
	for _, s := range w.Streets[:2] {
		dx, dz2 := s[1][0]-s[0][0], s[1][1]-s[0][1]
		l := math.Hypot(dx, dz2)
		ux, uz := dx/l, dz2/l
		for d := 15.0; d < l-10; d += 32 {
			for _, sd := range []float64{1, -1} {
				p := V3{s[0][0] + ux*d - uz*sd*(streetHW+1.3), 0, s[0][1] + uz*d + ux*sd*(streetHW+1.3)}
				if w.riverEdge(p.X, p.Z) < 2 || w.roadDist(p.X, p.Z) < 6 {
					continue
				}
				w.Lamps = append(w.Lamps, [2]V3{p, V3{uz * sd, 0, -ux * sd}})
				w.Boxes = append(w.Boxes, box(V3{p.X - 0.12, 0, p.Z - 0.12}, V3{p.X + 0.12, 7, p.Z + 0.12}, color.RGBA{}, true, false)) // столб — твёрдый
			}
		}
	}
	// флаги: у заправки и на рынке (шесты твёрдые)
	for _, f := range []V3{w.StationC.Add(V3{12, 0, -7}), w.MarketC.Add(V3{-14, 0, 7})} {
		w.Flags = append(w.Flags, f)
		w.Boxes = append(w.Boxes, box(V3{f.X - 0.1, 0, f.Z - 0.1}, V3{f.X + 0.1, 8, f.Z + 0.1}, color.RGBA{}, true, false))
	}
}

// familyHouse — частный дом: недостроенный кирпичный с арматурой или под черепицей.
func (w *World) familyHouse(rng *rand.Rand, c V3, front int, addB func(Building) bool) bool {
	hw, hd := 4.5+rng.Float64()*2, 4+rng.Float64()*1.5
	b := Building{Min: V3{c.X - hw, 0, c.Z - hd}, Max: V3{c.X + hw, 0, c.Z + hd}, Floors: 2, Front: front,
		Wall: houseWalls[rng.Intn(len(houseWalls))], Trim: color.RGBA{120, 80, 50, 255}, Roof: tileRoof}
	if rng.Float64() < 0.55 {
		b.Kind = bldBrick
		b.Max.Y = 6.0
	} else {
		b.Kind = bldHouse
		b.Floors = 1 + rng.Intn(2)
		b.Max.Y = float64(b.Floors) * 2.9
	}
	return addB(b)
}

// signPos — где висит вывеска (над первым этажом, со стороны фасада).
func signPos(min, max V3, front int) V3 {
	c := V3{(min.X + max.X) / 2, 4.1, (min.Z + max.Z) / 2}
	switch front {
	case 0:
		c.Z = max.Z + 0.8
	case 1:
		c.Z = min.Z - 0.8
	case 2:
		c.X = max.X + 0.8
	case 3:
		c.X = min.X - 0.8
	}
	return c
}

func signColor(s string) color.RGBA {
	switch s {
	case "ПЕКАРА", "БУРЕК · ЈОГУРТ", "ЋЕВАПИ · ПЉЕСКАВИЦА", "ПИЦЕРИЈА":
		return color.RGBA{170, 80, 30, 255}
	case "АПОТЕКА":
		return color.RGBA{40, 140, 80, 255}
	case "КЛАДИОНИЦА":
		return color.RGBA{30, 60, 140, 255}
	case "МЕЊАЧНИЦА", "ЗЛАТАРА":
		return color.RGBA{150, 120, 30, 255}
	}
	return color.RGBA{150, 40, 40, 255}
}

// ---------- мосты ----------

// buildSpans — где дороги идут над водой, там мосты.
func (w *World) buildSpans() {
	poly := func(pts [][2]float64, closed bool, hw float64, name string) {
		n := len(pts)
		last := n - 1
		if closed {
			last = n
		}
		var cur []([2]float64)
		flush := func() {
			if len(cur) >= 2 {
				w.Spans = append(w.Spans, Span{A: cur[0], B: cur[len(cur)-1], HW: hw, Name: name})
			}
			cur = cur[:0]
		}
		for i := 0; i < last; i++ {
			a, b := pts[i], pts[(i+1)%n]
			l := math.Hypot(b[0]-a[0], b[1]-a[1])
			steps := int(math.Ceil(l))
			for k := 0; k < steps; k++ {
				t := float64(k) / float64(steps)
				p := [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
				if w.riverEdge(p[0], p[1]) < 2 {
					cur = append(cur, p)
				} else {
					flush()
				}
			}
		}
		flush()
	}
	poly(w.Road, true, roadW/2+0.3, "")
	for _, s := range w.Streets {
		poly([][2]float64{s[0], s[1]}, false, streetHW+0.3, "")
	}
	for _, s := range w.Ways {
		poly([][2]float64{s[0], s[1]}, false, 3.2, "")
	}
	for _, h := range w.Highways {
		poly([][2]float64{h[0], h[1]}, false, roadW/2+0.3, "")
	}
	// имена мостов
	names := []string{"МОСТ НА АДИ", "ЗЕМУНСКИ МОСТ", "ПАНЧЕВАЧКИ МОСТ", "БРАНКОВ МОСТ", "НОВИ ЖЕЛЕЗНИЧКИ МОСТ", "МОСТ"}
	for i := range w.Spans {
		sp := &w.Spans[i]
		m := [2]float64{(sp.A[0] + sp.B[0]) / 2, (sp.A[1] + sp.B[1]) / 2}
		switch {
		case i < 3 && w.roadDist(m[0], m[1]) < 6:
			// мосты кольцевой: через Саву — вантовый «Мост на Аде»
			sava := segDistPoly(m, w.Rivers[0].Pts)
			danube := segDistPoly(m, w.Rivers[1].Pts)
			if sava < danube {
				sp.Name, sp.Pylon = names[0], true
			} else if m[0] < 0 {
				sp.Name = names[1]
			} else {
				sp.Name = names[2]
			}
		case w.streetDist(m[0], m[1]) < 6:
			sp.Name = names[3]
		default:
			sp.Name = names[5]
		}
		if sp.Name != "" {
			w.Labels = append(w.Labels, Label{V3{sp.A[0], 6.5, sp.A[1]}, sp.Name, color.RGBA{60, 70, 90, 255}})
		}
	}
}

func segDistPoly(p [2]float64, pts [][2]float64) float64 {
	best := 1e18
	for j := 0; j+1 < len(pts); j++ {
		best = math.Min(best, segDist(p[0], p[1], pts[j], pts[j+1]))
	}
	return best
}

// ---------- регионы Сербии ----------

// serbianRegion — во что превратились бывшие биомы.
func serbianRegion(kind int) (name, sign string, ground color.RGBA) {
	switch kind {
	case BiomeRussia:
		return "КОПАОНИК · СНЕГ ДО ДВА МЕТРА", "КРАГУЈЕВАЦ · НИШ · КОПАОНИК", color.RGBA{236, 240, 246, 255}
	case BiomeJungle:
		return "ЂЕРДАП · КЛИСУРА ДУНАВА", "ЂЕРДАП · ГОЛУБАЦ", color.RGBA{58, 98, 52, 255}
	case BiomeForest:
		return "ФРУШКА ГОРА", "ФРУШКА ГОРА · СРЕМСКИ КАРЛОВЦИ", color.RGBA{86, 128, 62, 255}
	case BiomeBeach:
		return "СРЕБРНО ЈЕЗЕРО", "ВЕЛИКО ГРАДИШТЕ · СРЕБРНО ЈЕЗЕРО", color.RGBA{228, 214, 170, 255}
	case BiomeSavanna:
		return "ВОЈВОДИНА · НОВИ САД", "НОВИ САД · СУБОТИЦА", color.RGBA{198, 182, 104, 255}
	case BiomeSwamp:
		return "ОБЕДСКА БАРА", "ОБЕДСКА БАРА · ШАБАЦ", color.RGBA{82, 100, 60, 255}
	case BiomeAlpine:
		return "ЗЛАТИБОР", "ЧАЧАК · УЖИЦЕ · ЗЛАТИБОР", color.RGBA{104, 134, 92, 255}
	}
	return "", "", color.RGBA{}
}

// ---------- цвет земли ----------

var (
	grassCol = color.RGBA{104, 136, 70, 255}
	snowCol  = color.RGBA{238, 242, 248, 255}
)

// groundColor — внутри кольцевой газоны и парки, за городом — лоскуты полей Паннонии.
func (w *World) groundColor(x, z float64) color.RGBA {
	if math.Hypot(x, z) < 390 {
		v := hash01(int(math.Floor(x/24)), int(math.Floor(z/24)))
		return mixCol(color.RGBA{98, 134, 68, 255}, color.RGBA{122, 148, 78, 255}, v)
	}
	h := hash01(int(math.Floor(x/72))+911, int(math.Floor(z/72))-37)
	switch {
	case h < 0.28:
		return color.RGBA{204, 180, 100, 255} // пшеница
	case h < 0.48:
		return color.RGBA{108, 144, 64, 255} // озимые
	case h < 0.62:
		return color.RGBA{132, 106, 76, 255} // пашня
	case h < 0.74:
		return color.RGBA{212, 184, 60, 255} // подсолнухи
	case h < 0.9:
		return color.RGBA{94, 128, 58, 255} // кукуруза
	}
	return color.RGBA{138, 156, 86, 255} // луг
}

// inBuilding — точка внутри дома (с отступом m).
func (w *World) inBuilding(x, z, m float64) bool {
	for _, b := range w.Buildings {
		if x > b.Min.X-m && x < b.Max.X+m && z > b.Min.Z-m && z < b.Max.Z+m {
			return true
		}
	}
	return false
}

// homeFlora — деревья и кусты окрестностей Белграда (их убирают с шоссе).
func homeFlora(k int) bool {
	switch k {
	case TreeSaguaro, TreeBarrel, TreeBush, TreeLeafy, TreePoplar, TreePlum, TreeShrub:
		return true
	}
	return false
}

// smallFlora — мелочь, которую не видно издалека.
func smallFlora(k int) bool {
	switch k {
	case TreeBarrel, TreeBush, TreeRock, TreeReed, TreeShrub, TreePlum, TreeVine:
		return true
	}
	return false
}

// onBridgeSpan — точка на мосту (или над рекой рядом с ним).
func (w *World) onBridgeSpan(x, z float64) bool {
	for _, sp := range w.Spans {
		if segDist(x, z, sp.A, sp.B) < sp.HW+6 {
			return true
		}
	}
	return false
}

// ---------- сохранения со старой картой ----------

// carSpotBlocked — машина тут стоять не может: в реке или внутри новой постройки Белграда.
// (Старые стены, полки и заборы не считаются: там всё стояло и раньше.)
func (w *World) carSpotBlocked(x, z, h float64) bool {
	for _, cc := range carCircles(x, z, h) {
		if w.riverEdge(cc[0], cc[1]) < 1 && !w.onRoad(cc[0], cc[1]) {
			return true
		}
		if w.inNewBox(cc[0], cc[1], 0.85) {
			return true
		}
	}
	return false
}

// inNewBox — точка (с запасом r) внутри того, что появилось вместе с Белградом.
func (w *World) inNewBox(x, z, r float64) bool {
	for _, b := range w.NewBoxes {
		if b.Solid && b.Min.Y < 2 && x > b.Min.X-r && x < b.Max.X+r && z > b.Min.Z-r && z < b.Max.Z+r {
			return true
		}
	}
	return false
}

// freeSpotNear — ближайшее место, где ничего не мешает (по спирали).
func freeSpotNear(x, z float64, blocked func(x, z float64) bool) (float64, float64) {
	for r := 3.0; r < 300; r += 3 {
		for a := 0.0; a < 2*math.Pi; a += 0.25 {
			nx, nz := x+math.Cos(a)*r, z+math.Sin(a)*r
			if !blocked(nx, nz) {
				return nx, nz
			}
		}
	}
	return x, z
}

// relocateFromWater — после появления рек и домов: всё, что в сохранении оказалось
// в воде или внутри стены, переставляется на ближайшее свободное место.
func (gm *Game) relocateFromWater() int {
	w := gm.world
	moved := 0
	cars := append(append(append([]*CarData{}, gm.st.Owned...), gm.st.Market...), gm.st.Abandoned...)
	cars = append(cars, &gm.st.CarData)
	for _, c := range cars {
		h := c.CarH
		if !w.carSpotBlocked(c.CarX, c.CarZ, h) {
			continue
		}
		c.CarX, c.CarZ = freeSpotNear(c.CarX, c.CarZ, func(x, z float64) bool { return w.carSpotBlocked(x, z, h) })
		moved++
	}
	// вещь двигаем, только если она в реке или внутри новой постройки Белграда:
	// колёса на полках и канистры на верстаке лежат правильно — их не трогаем
	itemBlockedAt := func(y float64) func(x, z float64) bool {
		return func(x, z float64) bool {
			return w.riverEdge(x, z) < 0.5 || w.inNewBox(x, z, 0.1)
		}
	}
	fix := func(items map[string]*Item) {
		for _, it := range items {
			blocked := itemBlockedAt(it.P.Y)
			if it.Car || !blocked(it.P.X, it.P.Z) {
				continue
			}
			it.P.X, it.P.Z = freeSpotNear(it.P.X, it.P.Z, blocked)
			moved++
		}
	}
	fix(gm.st.Items)
	for _, c := range gm.st.Owned {
		fix(c.Items)
	}
	if b := itemBlockedAt(1.0); b(gm.st.PX, gm.st.PZ) {
		gm.st.PX, gm.st.PZ = freeSpotNear(gm.st.PX, gm.st.PZ, b)
		moved++
	}
	return moved
}
