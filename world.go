package main

import (
	"image/color"
	"math"
	"math/rand"
	"sort"
)

type Tree struct {
	X, Z, R, H float64
	Kind       int // кактус, бочка, куст, камень
}

// Box — осевой параллелепипед в мире (для столкновений и отрисовки).
type Box struct {
	Min, Max V3
	Col      color.RGBA
	Solid    bool // столкновения
	Surface  bool // на него можно положить деталь
}

func (b Box) Center() V3 { return b.Min.Add(b.Max).Mul(0.5) }
func (b Box) Half() V3   { return b.Max.Sub(b.Min).Mul(0.5) }

type World struct {
	Road        [][2]float64
	Ways        [][2][2]float64
	Trees       []Tree
	Boxes       []Box
	G           V3 // центр гаража (на полу)
	StandPose   Pose
	ParkX       float64
	ParkZ       float64
	StationSpot V3
	StationC    V3
	House       V3
	NG, NH, BH  V3 // гараж соседа, дом соседа, дом бабки
	MarketC     V3
	MarketSpots [][3]float64
	YardSpots   [][3]float64
	MopedSpawn  [3]float64
	Roofs       []Roof
	Village     []V3 // двери деревенских домов (адреса доставки)
	Depot       V3   // база ассенизаторов
	Workshop    V3   // мастерская
	Labels      []Label
	roadCum     []float64
	TruckSpawn  [3]float64
	Fixtures    []Fixture
	Biomes      []Biome // климатические зоны вокруг пустыни
	Highways    [][2][2]float64
	Peaks       []Mesa     // горы
	Junkyards   []Junkyard // свалки
	Ramps       []Ramp     // трамплины
	Bumps       []float64  // бугры на дороге (расстояние вдоль дороги)
	DragA       V3         // старт драг-полосы
	DragDir     V3
	// Белград
	Rivers     []River         // Дунав и Сава
	Spans      []Span          // мосты (участки дорог над водой)
	Streets    [][2][2]float64 // городские бульвары
	Buildings  []Building      // дома, «панельки», кафаны
	Confluence V3              // слияние Савы и Дуная
	Kalemegdan V3              // крепость
	Church     V3              // храм Святого Саввы
	Genex      V3              // «Западные ворота»
	Avala      V3              // гора Авала с телебашней
	Flags      []V3            // флаги Сербии
	NewBoxes   []Box           // всё твёрдое, что появилось вместе с Белградом (для старых сохранений)
	walk       walkMask        // где пешеходам можно идти (считается при первом появлении пешеходов)
	Lamps      [][2]V3         // уличные фонари: основание и куда смотрит плафон
	Crossings  []Crossing      // зебры у перекрёстков городка
	PoliceSpot [3]float64      // где дежурит полицейская машина (x, z, курс)
	PoliceC    V3              // полицейский участок
	HomeShop   V3              // автомастерская у дома героя
	Doors      []*Door         // двери, которые закрываются (ворота гаража, дверь дома)
	Bins       []Bin           // мусорные баки у домов
	Canyons    []Canyon        // каньоны в глухих полях (canyon.go)
}

const roadW = 7.0

func box(min, max V3, c color.RGBA, solid, surface bool) Box {
	return Box{min, max, c, solid, surface}
}

func NewWorld() *World {
	w := &World{}
	rng := rand.New(rand.NewSource(1977))
	N := 900
	rad := func(t float64) float64 {
		return 430 + 70*math.Sin(3*t+0.5) + 45*math.Sin(5*t+1.3) + 22*math.Cos(8*t)
	}
	for i := 0; i < N; i++ {
		t := float64(i) / float64(N) * 2 * math.Pi
		r := rad(t)
		w.Road = append(w.Road, [2]float64{math.Cos(t) * r, math.Sin(t) * r})
	}
	// гараж — к югу от дороги, ворота на север
	rg := rad(math.Pi / 2)
	G := V3{0, 0, rg + 42}
	w.G = G
	w.Ways = append(w.Ways, [2][2]float64{{0, rg}, {-1, G.Z - 5}})
	wallC := color.RGBA{150, 140, 125, 255}
	add := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA, solid, surf bool) {
		w.Boxes = append(w.Boxes, box(V3{G.X + x0, y0, G.Z + z0}, V3{G.X + x1, y1, G.Z + z1}, c, solid, surf))
	}
	add(-4.8, 0, -5.7, -2.6, 3.2, -5.5, wallC, true, false) // северная стена (с воротами)
	add(0.6, 0, -5.7, 4.8, 3.2, -5.5, wallC, true, false)
	add(-2.6, 2.6, -5.7, 0.6, 3.2, -5.5, wallC, false, false) // над воротами
	add(-4.8, 0, 5.5, 4.8, 3.2, 5.7, wallC, true, false)      // южная
	add(-4.8, 0, -5.7, -4.6, 3.2, 5.7, wallC, true, false)    // западная
	add(4.6, 0, -5.7, 4.8, 3.2, 5.7, wallC, true, false)      // восточная
	add(-4.8, 3.2, -5.7, 4.8, 3.35, 5.7, color.RGBA{90, 70, 60, 255}, false, false)
	// стеллаж у южной стены
	shelfC := color.RGBA{120, 90, 60, 255}
	add(-2.2, 0, 4.75, 4.3, 2.0, 5.25, color.RGBA{0, 0, 0, 0}, true, false)
	for _, y := range []float64{0.42, 1.02, 1.62} {
		add(-2.2, y-0.03, 4.75, 4.3, y, 5.25, shelfC, false, true)
	}
	for _, x := range []float64{-2.2, 1.05, 4.25} {
		add(x, 0, 4.75, x+0.05, 2.0, 5.25, shelfC, false, false)
	}
	// стеллаж у восточной стены
	add(4.0, 0, -0.9, 4.45, 2.0, 4.3, color.RGBA{0, 0, 0, 0}, true, false)
	for _, y := range []float64{0.42, 1.02, 1.62} {
		add(4.0, y-0.03, -0.9, 4.45, y, 4.3, shelfC, false, true)
	}
	for _, z := range []float64{-0.9, 1.7, 4.25} {
		add(4.0, 0, z, 4.45, 2.0, z+0.05, shelfC, false, false)
	}
	// верстак
	add(1.0, 0.85, -5.25, 3.4, 0.9, -4.55, color.RGBA{140, 105, 70, 255}, true, true)
	add(1.05, 0, -5.2, 1.15, 0.85, -4.6, shelfC, false, false)
	add(3.25, 0, -5.2, 3.35, 0.85, -4.6, shelfC, false, false)
	// стенд двигателя
	w.StandPose = Pose{P: V3{G.X + 2.6, 0.82, G.Z + 1.3}}
	add(2.25, 0, 0.6, 2.95, 0.55, 2.0, color.RGBA{0, 0, 0, 0}, true, false)
	w.ParkX, w.ParkZ = G.X-1.0, G.Z+0.5

	// заправка — к северу от дороги
	rs := rad(3 * math.Pi / 2)
	w.StationSpot = V3{0, 0, -rs - 22}
	w.StationC = V3{0, 0, -rs - 40}
	w.Ways = append(w.Ways, [2][2]float64{{0, -rs}, {0, -rs - 26}})
	sc := w.StationC
	w.Boxes = append(w.Boxes,
		box(V3{sc.X - 10, 0, sc.Z - 6}, V3{sc.X + 10, 4, sc.Z + 6}, color.RGBA{170, 170, 180, 255}, true, false),
		box(V3{sc.X - 10.2, 4, sc.Z - 6.2}, V3{sc.X + 10.2, 4.3, sc.Z + 6.2}, color.RGBA{180, 50, 40, 255}, false, false),
		box(V3{-0.4, 0, -rs - 22.3}, V3{0.4, 1.7, -rs - 21.7}, color.RGBA{200, 50, 40, 255}, true, false),
		box(V3{-6, 4.2, -rs - 25}, V3{6, 4.5, -rs - 19}, color.RGBA{220, 220, 220, 255}, false, false),
		box(V3{-5.8, 0, -rs - 22.2}, V3{-5.5, 4.2, -rs - 21.8}, color.RGBA{200, 200, 200, 255}, true, false),
		box(V3{5.5, 0, -rs - 22.2}, V3{5.8, 4.2, -rs - 21.8}, color.RGBA{200, 200, 200, 255}, true, false),
	)

	w.buildRivers(rad) // Дунав и Сава — раньше всего: остальное строится в обход воды
	w.buildHouse()
	w.buildNeighbors(rg)
	w.buildHomeWorkshop() // мастерская у дома
	w.buildDoors()        // ворота гаража и дверь дома закрываются
	w.buildToolRack()     // полка с инструментами, листы и тиски над верстаком
	w.buildMarket(rad(0))
	w.buildTown(rad)
	w.buildDrag()
	w.buildBelgrade(rad)
	w.buildGrid(rad) // городок: улицы сеткой и кварталы
	w.clearStreets() // старые дома, на которые легла новая улица, — снесены

	// деревья: ореховые и липы, тополя вдоль полей, сливы в садах, кусты
	for len(w.Trees) < 2400 {
		x, z := rng.Float64()*1500-750, rng.Float64()*1500-750
		if w.roadDist(x, z) < 10 || w.wayDist(x, z) < 7 || w.dragDist(x, z) < 16 || w.streetDist(x, z) < 9 || w.riverEdge(x, z) < 5 {
			continue
		}
		if math.Hypot(x-G.X, z-G.Z) < 22 || math.Hypot(x-w.House.X, z-w.House.Z) < 14 || w.nearSettlement(x, z) || math.Hypot(x-sc.X, z-sc.Z) < 28 || w.inBuilding(x, z, 3) {
			continue
		}
		switch r := rng.Float64(); {
		case r < 0.3:
			w.Trees = append(w.Trees, Tree{x, z, rng.Float64() * math.Pi, 6 + rng.Float64()*5, TreeLeafy})
		case r < 0.46:
			w.Trees = append(w.Trees, Tree{x, z, rng.Float64() * math.Pi, 13 + rng.Float64()*6, TreePoplar})
		case r < 0.62:
			w.Trees = append(w.Trees, Tree{x, z, rng.Float64() * math.Pi, 3 + rng.Float64()*1.5, TreePlum})
		case r < 0.9:
			w.Trees = append(w.Trees, Tree{x, z, 0.8 + rng.Float64()*0.6, 1.2 + rng.Float64()*0.8, TreeShrub})
		default:
			w.Trees = append(w.Trees, Tree{x, z, 0.5 + rng.Float64()*1.0, 0.3 + rng.Float64()*0.7, TreeRock})
		}
	}
	w.buildBiomes(rad)
	// убрать деревья с шоссе
	kept := w.Trees[:0]
	for _, t := range w.Trees {
		if homeFlora(t.Kind) && w.highwayDist(t.X, t.Z) < 9 {
			continue
		}
		kept = append(kept, t)
	}
	w.Trees = kept
	w.buildCanyons()
	w.buildSpans()
	w.genRamps()
	w.buildBins() // мусорки у всех жилых домов — в самом конце, когда всё остальное уже стоит
	curWorld = w
	return w
}

func segDist(px, pz float64, a, b [2]float64) float64 {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dz*dz
	t := 0.0
	if l2 > 0 {
		t = clamp(((px-a[0])*dx+(pz-a[1])*dz)/l2, 0, 1)
	}
	return math.Hypot(px-a[0]-t*dx, pz-a[1]-t*dz)
}

func (w *World) roadDist(x, z float64) float64 {
	best := 1e9
	n := len(w.Road)
	for i := 0; i < n; i++ {
		a := w.Road[i]
		if math.Abs(a[0]-x) > 60 || math.Abs(a[1]-z) > 60 {
			continue
		}
		if d := segDist(x, z, a, w.Road[(i+1)%n]); d < best {
			best = d
		}
	}
	return best
}

func (w *World) wayDist(x, z float64) float64 {
	best := 1e9
	for _, s := range w.Ways {
		best = math.Min(best, segDist(x, z, s[0], s[1]))
	}
	return best
}

func (w *World) onRoad(x, z float64) bool {
	if w.roadDist(x, z) < roadW/2+0.3 || w.wayDist(x, z) < 3.2 || w.onDrag(x, z) || w.highwayDist(x, z) < roadW/2+0.3 || w.streetDist(x, z) < streetHW+0.3 {
		return true
	}
	return math.Hypot(x-w.G.X, z-w.G.Z) < 6 || math.Hypot(x-w.StationSpot.X, z-w.StationSpot.Z) < 14
}

// pushCircle выталкивает круг (x,z,r) из твёрдых коробок. Возвращает true при столкновении.
func (w *World) pushCircle(x, z *float64, r, yTop float64) bool {
	hit := false
	for _, b := range w.Boxes {
		if !b.Solid || b.Min.Y > yTop {
			continue
		}
		cx := clamp(*x, b.Min.X, b.Max.X)
		cz := clamp(*z, b.Min.Z, b.Max.Z)
		dx, dz := *x-cx, *z-cz
		d := math.Hypot(dx, dz)
		if d >= r {
			continue
		}
		hit = true
		if d < 1e-6 {
			// центр внутри — выталкиваем по ближайшей стороне
			l, rr := *x-b.Min.X, b.Max.X-*x
			t, bt := *z-b.Min.Z, b.Max.Z-*z
			m := math.Min(math.Min(l, rr), math.Min(t, bt))
			switch m {
			case l:
				*x = b.Min.X - r
			case rr:
				*x = b.Max.X + r
			case t:
				*z = b.Min.Z - r
			default:
				*z = b.Max.Z + r
			}
			continue
		}
		*x += dx / d * (r - d)
		*z += dz / d * (r - d)
	}
	if w.doorsBlock(x, z, r) {
		hit = true // закрытые ворота и дверь — как стена
	}
	return hit
}

// ---------- канистры и раскладка деталей ----------

type CanDef struct {
	ID, Name string
	Col      color.RGBA
}

var Canisters = []CanDef{
	{"can_oil", "Канистра моторного масла", color.RGBA{210, 170, 40, 255}},
	{"can_coolant", "Канистра антифриза", color.RGBA{60, 180, 90, 255}},
	{"can_brake", "Тормозная жидкость", color.RGBA{220, 220, 150, 255}},
	{"can_fuel", "Канистра бензина", color.RGBA{200, 50, 40, 255}},
}

var canSize = V3{0.18, 0.30, 0.12}

func isCanister(id string) bool {
	for _, c := range Canisters {
		if c.ID == id {
			return true
		}
	}
	return false
}

func itemName(id string) string {
	if isPotato(id) {
		return "Картошка"
	}
	if isOrder(id) {
		return "Заказ из кафе"
	}
	if isRope(id) {
		return "Буксировочный трос"
	}
	if isSpray(id) {
		return sprayName(id)
	}
	if isRod(id) {
		return "Удочка"
	}
	if isCarp(id) {
		return "Карась"
	}
	if isSponge(id) {
		return "Губка для мытья машины"
	}
	if isBucket(id) {
		return "Ведро с мыльной водой"
	}
	if isGarageSign(id) {
		return "Вывеска автосервиса"
	}
	for _, c := range Canisters {
		if c.ID == id {
			return c.Name
		}
	}
	if d, ok := PartByID[id]; ok {
		return d.Name
	}
	return id
}

func itemSize(id string) V3 {
	if isCanister(id) {
		return canSize
	}
	if isPotato(id) {
		return potatoSize
	}
	if isOrder(id) {
		return orderSize
	}
	if isRope(id) {
		return ropeSize
	}
	if isSpray(id) {
		return spraySize
	}
	if isRod(id) {
		return rodSize
	}
	if isCarp(id) {
		return carpSize
	}
	if isSponge(id) {
		return spongeSize
	}
	if isBucket(id) {
		return bucketSize
	}
	if isGarageSign(id) {
		return signSize
	}
	return PartByID[id].S
}

type packRegion struct {
	x0, x1, z0, z1, y, maxH float64
	cx, cz, row             float64
}

// LayoutItems раскладывает все незакреплённые детали по стеллажам и полу гаража.
func (w *World) LayoutItems(s *State) {
	G := w.G
	shelves := []*packRegion{
		{x0: -2.1, x1: 1.0, z0: 4.78, z1: 5.22, y: 0.42, maxH: 0.55},
		{x0: 1.1, x1: 4.2, z0: 4.78, z1: 5.22, y: 0.42, maxH: 0.55},
		{x0: -2.1, x1: 1.0, z0: 4.78, z1: 5.22, y: 1.02, maxH: 0.55},
		{x0: 1.1, x1: 4.2, z0: 4.78, z1: 5.22, y: 1.02, maxH: 0.55},
		{x0: -2.1, x1: 1.0, z0: 4.78, z1: 5.22, y: 1.62, maxH: 0.6},
		{x0: 1.1, x1: 4.2, z0: 4.78, z1: 5.22, y: 1.62, maxH: 0.6},
		{x0: 4.03, x1: 4.42, z0: -0.85, z1: 4.2, y: 0.42, maxH: 0.55},
		{x0: 4.03, x1: 4.42, z0: -0.85, z1: 4.2, y: 1.02, maxH: 0.55},
		{x0: 4.03, x1: 4.42, z0: -0.85, z1: 4.2, y: 1.62, maxH: 0.6},
	}
	floor := []*packRegion{
		{x0: -4.45, x1: -2.25, z0: -5.3, z1: 5.3, maxH: 9},
		{x0: 0.9, x1: 4.4, z0: -4.4, z1: -1.4, maxH: 9},
		{x0: -2.0, x1: 1.8, z0: 3.1, z1: 4.6, maxH: 9},
	}
	bench := []*packRegion{{x0: 1.05, x1: 3.35, z0: -5.2, z1: -4.6, y: 0.9, maxH: 2}}
	for _, r := range append(append(shelves, floor...), bench...) {
		r.cx, r.cz = r.x0, r.z0
	}
	var ids []string
	for _, c := range Canisters {
		ids = append(ids, c.ID)
	}
	for _, d := range Parts {
		if d.ID != "block" && !s.In(d.ID) && !s.P[d.ID].Missing {
			ids = append(ids, d.ID)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := itemSize(ids[i]), itemSize(ids[j])
		return math.Max(a.X, a.Z) > math.Max(b.X, b.Z)
	})
	place := func(r *packRegion, id string) bool {
		sz := itemSize(id)
		yaw := 0.0
		fx, fz := sz.X, sz.Z
		// длинная сторона — вдоль более длинной оси региона
		alongZ := (r.z1 - r.z0) > (r.x1 - r.x0)
		if (alongZ && fx > fz) || (!alongZ && fz > fx) {
			yaw = math.Pi / 2
			fx, fz = fz, fx
		}
		if sz.Y > r.maxH || fx > r.x1-r.x0 || fz > r.z1-r.z0 {
			return false
		}
		gap := 0.04
		if r.cx+fx > r.x1 {
			r.cx = r.x0
			r.cz += r.row + gap
			r.row = 0
		}
		if r.cz+fz > r.z1 {
			return false
		}
		s.Items[id] = &Item{P: V3{G.X + r.cx + fx/2, r.y + sz.Y/2, G.Z + r.cz + fz/2}, Yaw: yaw}
		r.cx += fx + gap
		r.row = math.Max(r.row, fz)
		return true
	}
	for _, id := range ids {
		sz := itemSize(id)
		var order []*packRegion
		switch {
		case isCanister(id):
			order = append(bench, floor...)
		case math.Max(sz.X, math.Max(sz.Y, sz.Z)) <= 0.5:
			order = append(append(shelves, bench...), floor...)
		default:
			order = floor
		}
		ok := false
		for _, r := range order {
			if place(r, id) {
				ok = true
				break
			}
		}
		if !ok {
			s.Items[id] = &Item{P: V3{G.X + 0.5, sz.Y / 2, G.Z - 3}}
		}
	}
}

// Roof — двускатная крыша простого дома (или плоская у гаража).
type Roof struct {
	C      V3
	HW, HD float64
	Wall   color.RGBA
	Col    color.RGBA
	Flat   bool
}

func (w *World) nearSettlement(x, z float64) bool {
	for _, c := range []V3{w.NG, w.NH, w.BH} {
		if math.Hypot(x-c.X, z-c.Z) < 15 {
			return true
		}
	}
	if math.Hypot(x-w.MarketC.X, z-w.MarketC.Z) < 30 {
		return true
	}
	for _, v := range w.Village {
		if math.Hypot(x-v.X, z-v.Z) < 14 {
			return true
		}
	}
	for _, c := range []V3{w.Depot, w.Workshop, w.StationC, w.HomeShop} {
		if c != (V3{}) && math.Hypot(x-c.X, z-c.Z) < 35 {
			return true
		}
	}
	for _, sp := range w.YardSpots {
		if math.Hypot(x-sp[0], z-sp[1]) < 8 {
			return true
		}
	}
	return false
}

// simpleHouse — дом с дверью на север и двускатной крышей.
func (w *World) simpleHouse(c V3, hw, hd float64, wall, roof color.RGBA) {
	add := func(x0, y0, z0, x1, y1, z1 float64, col color.RGBA, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{c.X + x0, y0, c.Z + z0}, V3{c.X + x1, y1, c.Z + z1}, col, solid, false))
	}
	const h = 2.7
	add(-hw, 0, -hd-0.2, -0.55, h, -hd, wall, true)
	add(0.55, 0, -hd-0.2, hw, h, -hd, wall, true)
	add(-0.55, 2.1, -hd-0.2, 0.55, h, -hd, wall, false)
	add(-hw, 0, hd, hw, h, hd+0.2, wall, true)
	add(-hw-0.2, 0, -hd-0.2, -hw, h, hd+0.2, wall, true)
	add(hw, 0, -hd-0.2, hw+0.2, h, hd+0.2, wall, true)
	glass := color.RGBA{60, 80, 100, 255}
	add(-hw+0.6, 1.0, -hd-0.22, -1.2, 1.8, -hd-0.19, glass, false)
	add(1.2, 1.0, -hd-0.22, hw-0.6, 1.8, -hd-0.19, glass, false)
	add(-hw, -0.01, -hd, hw, 0.02, hd, color.RGBA{140, 105, 70, 255}, false)
	add(0.55, 0, -hd-0.9, 0.6, 2.05, -hd-0.2, color.RGBA{110, 70, 40, 255}, false) // открытая дверь
	w.Roofs = append(w.Roofs, Roof{C: c, HW: hw, HD: hd, Wall: wall, Col: roof})
}

func (w *World) buildNeighbors(rg float64) {
	G := w.G
	// гараж соседа
	NG := G.Add(V3{-26, 0, 0})
	w.NG = NG
	add := func(x0, y0, z0, x1, y1, z1 float64, col color.RGBA, solid, surf bool) {
		w.Boxes = append(w.Boxes, box(V3{NG.X + x0, y0, NG.Z + z0}, V3{NG.X + x1, y1, NG.Z + z1}, col, solid, surf))
	}
	wall := color.RGBA{160, 150, 140, 255}
	add(-4.2, 0, -5.2, -1.8, 3.0, -5.0, wall, true, false)
	add(1.8, 0, -5.2, 4.2, 3.0, -5.0, wall, true, false)
	add(-1.8, 2.5, -5.2, 1.8, 3.0, -5.0, wall, false, false)
	add(-4.2, 0, 5.0, 4.2, 3.0, 5.2, wall, true, false)
	add(-4.2, 0, -5.2, -4.0, 3.0, 5.2, wall, true, false)
	add(4.0, 0, -5.2, 4.2, 3.0, 5.2, wall, true, false)
	add(-4.2, 3.0, -5.2, 4.2, 3.15, 5.2, color.RGBA{70, 70, 75, 255}, false, false)
	add(-4.0, -0.01, -5.0, 4.0, 0.006, 5.0, color.RGBA{105, 103, 100, 255}, false, false)
	add(2.6, 0.85, 1.5, 3.9, 0.9, 4.6, color.RGBA{140, 105, 70, 255}, true, true) // верстак
	add(-3.9, 0, 3.0, -3.4, 1.8, 4.9, color.RGBA{120, 90, 60, 255}, true, false)  // стеллаж
	w.Ways = append(w.Ways, [2][2]float64{{NG.X, rg}, {NG.X, NG.Z - 5}})
	// дом соседа и домик бабки
	w.NH = G.Add(V3{-40, 0, -1})
	w.simpleHouse(w.NH, 3.5, 3, color.RGBA{200, 180, 140, 255}, color.RGBA{90, 70, 60, 255})
	w.BH = G.Add(V3{-60, 0, 7})
	w.simpleHouse(w.BH, 3, 2.5, color.RGBA{170, 190, 205, 255}, color.RGBA{120, 60, 50, 255})
	w.Ways = append(w.Ways, [2][2]float64{{w.BH.X, w.BH.Z - 3.5}, {NG.X, NG.Z - 7}})
	// двор для купленных машин и мопед
	for i := 0; i < 5; i++ {
		w.YardSpots = append(w.YardSpots, [3]float64{G.X + 6 + 3.4*float64(i), G.Z - 13, 0})
	}
	w.MopedSpawn = [3]float64{w.House.X - 2.5, w.House.Z - 6.5, 0}
}

// buildMarket — авторынок у дороги на востоке карты.
func (w *World) buildMarket(r0 float64) {
	M := V3{r0 + 40, 0, 0}
	w.MarketC = M
	fence := color.RGBA{120, 110, 90, 255}
	add := func(x0, y0, z0, x1, y1, z1 float64, col color.RGBA, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{M.X + x0, y0, M.Z + z0}, V3{M.X + x1, y1, M.Z + z1}, col, solid, false))
	}
	add(-13, 0, -17, 13, 1.0, -16.8, fence, true)
	add(-13, 0, 16.8, 13, 1.0, 17, fence, true)
	add(12.8, 0, -17, 13, 1.0, 17, fence, true)
	add(-13, 0, -17, -12.8, 1.0, -5, fence, true)
	add(-13, 0, 5, -12.8, 1.0, 17, fence, true)
	add(-12.9, -0.005, -16.9, 12.9, 0.007, 16.9, color.RGBA{120, 115, 100, 255}, false)
	// вывеска
	add(-13.2, 0, -5.6, -12.9, 3.4, -5.3, fence, true)
	add(-13.2, 0, 5.3, -12.9, 3.4, 5.6, fence, true)
	add(-13.25, 2.6, -5.6, -12.85, 3.6, 5.6, color.RGBA{200, 60, 40, 255}, false)
	// будка продавца
	add(6, 0, 10, 11, 2.6, 15, color.RGBA{180, 170, 120, 255}, true)
	w.Ways = append(w.Ways, [2][2]float64{{r0 - 2, 0}, {M.X - 13, 0}})
	for i := 0; i < 4; i++ {
		w.MarketSpots = append(w.MarketSpots, [3]float64{M.X + 2, M.Z - 10.5 + 7*float64(i), -math.Pi / 2})
	}
	w.MarketSpots = append(w.MarketSpots, [3]float64{M.X - 6, M.Z - 8, -math.Pi / 2})  // место для «Грозы»
	w.MarketSpots = append(w.MarketSpots, [3]float64{M.X - 6, M.Z + 2, -math.Pi / 2})  // место для седана
	w.MarketSpots = append(w.MarketSpots, [3]float64{M.X - 6, M.Z + 10, -math.Pi / 2}) // место для универсала
}

// Label — табличка-надпись над зданием (рисуется как билборд).
type Label struct {
	P    V3
	Text string
	Col  color.RGBA
}

// buildTown — деревенские дома, кафе, автозапчасти, мастерская, база ассенизаторов, колонка, компьютер, вывеска.
func (w *World) buildTown(rad func(float64) float64) {
	fix := func(id, name string, min, max V3) {
		w.Fixtures = append(w.Fixtures, Fixture{id, name, min, max})
		w.Boxes = append(w.Boxes, Box{min, max, color.RGBA{}, true, false})
	}
	walls := []color.RGBA{{200, 180, 140, 255}, {170, 190, 205, 255}, {210, 200, 170, 255}, {190, 160, 150, 255}}
	for i, t := range []float64{0.45, 1.05, 2.0, 2.6, 3.6, 4.15, 5.2, 5.85} {
		r := rad(t)
		p := V3{math.Cos(t) * r, 0, math.Sin(t) * r}
		n := V3{math.Cos(t), 0, math.Sin(t)}
		c := p.Add(n.Mul(26))
		w.simpleHouse(c, 3.2, 2.8, walls[i%len(walls)], tileRoof)
		door := c.Add(V3{0, 0, -2.8 - 1.2})
		w.Village = append(w.Village, door)
		w.Ways = append(w.Ways, [2][2]float64{{p.X, p.Z}, {door.X, door.Z}})
	}
	sc := w.StationC
	cafe := sc.Add(V3{26, 0, 2})
	w.simpleHouse(cafe, 4, 3, color.RGBA{230, 160, 80, 255}, color.RGBA{180, 60, 40, 255})
	fix("cafe", "Кафе «Пончик»", cafe.Add(V3{1.0, 0, -4.4}), cafe.Add(V3{2.2, 1.1, -3.7}))
	w.Labels = append(w.Labels, Label{cafe.Add(V3{0, 4.4, -3.4}), "ПЕКАРА «ПОНЧИК» · ДОСТАВА", color.RGBA{200, 70, 40, 255}})
	store := sc.Add(V3{-26, 0, 2})
	w.simpleHouse(store, 4, 3, color.RGBA{150, 170, 200, 255}, color.RGBA{60, 70, 110, 255})
	fix("partsstore", "Автозапчасти", store.Add(V3{1.0, 0, -4.4}), store.Add(V3{2.2, 1.1, -3.7}))
	w.Labels = append(w.Labels, Label{store.Add(V3{0, 4.4, -3.4}), "АУТО ДЕЛОВИ ЗА СВА КОЛА", color.RGBA{50, 80, 150, 255}})
	sp := w.StationSpot
	fix("pump", "Бензоколонка", V3{sp.X - 0.45, 0, sp.Z - 0.35}, V3{sp.X + 0.45, 1.75, sp.Z + 0.35})
	w.Labels = append(w.Labels, Label{V3{sp.X, 5.2, sp.Z}, "БЕНЗИНСКА ПУМПА", color.RGBA{190, 40, 30, 255}})
	M := w.MarketC
	ws := M.Add(V3{0, 0, 30})
	w.Workshop = ws
	wall := color.RGBA{140, 145, 150, 255}
	add := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{ws.X + x0, y0, ws.Z + z0}, V3{ws.X + x1, y1, ws.Z + z1}, c, solid, false))
	}
	add(-6, 0, 4, 6, 4, 4.3, wall, true)
	add(-6.3, 0, -4, -6, 4, 4.3, wall, true)
	add(6, 0, -4, 6.3, 4, 4.3, wall, true)
	add(-6.3, 4, -4.3, 6.3, 4.2, 4.3, color.RGBA{80, 80, 85, 255}, false)
	add(-6, -0.005, -6, 6, 0.008, 4, color.RGBA{100, 100, 100, 255}, false)
	fix("workshop", "Мастерская «Гаечный ключ»", ws.Add(V3{4.2, 0, -3.6}), ws.Add(V3{5.6, 1.1, -2.8}))
	w.Labels = append(w.Labels, Label{ws.Add(V3{0, 4.9, -4.2}), "АУТО СЕРВИС «КЉУЧ»", color.RGBA{60, 120, 70, 255}})
	w.Ways = append(w.Ways, [2][2]float64{{M.X - 13, 0}, {ws.X, ws.Z - 6}})
	fix("market_booth", "Продавец авторынка", M.Add(V3{5.5, 0, 9.0}), M.Add(V3{6.0, 1.2, 10.0}))
	w.Labels = append(w.Labels, Label{M.Add(V3{-13, 4.6, 0}), "АУТО ПИЈАЦА · КУПОВИНА И ПРОДАЈА", color.RGBA{200, 60, 40, 255}})
	t := math.Pi
	r := rad(t)
	p := V3{math.Cos(t) * r, 0, math.Sin(t) * r}
	n := V3{-1, 0, 0}
	dp := p.Add(n.Mul(32))
	w.Depot = dp
	w.Boxes = append(w.Boxes, box(V3{dp.X - 9, 0, dp.Z - 4}, V3{dp.X - 3, 3, dp.Z + 4}, color.RGBA{120, 110, 90, 255}, true, false))
	w.Boxes = append(w.Boxes, box(V3{dp.X - 12, -0.005, dp.Z - 10}, V3{dp.X + 6, 0.008, dp.Z + 10}, color.RGBA{110, 105, 95, 255}, false, false))
	fix("depot", "Диспетчер ассенизаторов", V3{dp.X - 2.9, 0, dp.Z - 0.5}, V3{dp.X - 2.2, 1.2, dp.Z + 0.5})
	w.Labels = append(w.Labels, Label{V3{dp.X - 6, 4, dp.Z}, "ЧИШЋЕЊЕ ЈАМА «ЧИСТО ДВОРИШТЕ»", color.RGBA{120, 90, 40, 255}})
	w.Ways = append(w.Ways, [2][2]float64{{p.X, p.Z}, {dp.X, dp.Z}})
	w.TruckSpawn = [3]float64{dp.X + 1, dp.Z + 4, 0}
	H := w.House
	fix("computer", "Компьютер", V3{H.X - 0.35, 0.78, H.Z - 0.3}, V3{H.X + 0.35, 1.2, H.Z - 0.1})
	G := w.G
	fix("sign", "Место для вывески", V3{G.X - 2.2, 2.75, G.Z - 5.95}, V3{G.X + 0.2, 3.25, G.Z - 5.7})
}
