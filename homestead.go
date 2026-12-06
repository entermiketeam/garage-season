package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Автомастерская у дома и мусорные баки у домов.
//   - Мастерская «Гаечный ключ» у дома: открытые ворота, подъёмник, шиномонтаж, шкаф
//     с инструментами, бочки с маслом. У прилавка — тот же ремонт, что и у рынка.
//   - У каждого жилого дома — мусорка: пластиковый бак на колёсиках (частные дома),
//     старый оцинкованный бак (деревенские дома, соседи) или большой контейнер с пакетами
//     (многоэтажки и старый город).

// ---------- мастерская у дома ----------

// buildHomeWorkshop — мастерская к востоку от дома героя, воротами к дороге.
func (w *World) buildHomeWorkshop() {
	start := len(w.Boxes)
	defer func() { w.NewBoxes = append(w.NewBoxes, w.Boxes[start:]...) }()
	WS := w.G.Add(V3{38, 0, 4})
	w.HomeShop = WS
	add := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{WS.X + x0, y0, WS.Z + z0}, V3{WS.X + x1, y1, WS.Z + z1}, c, solid, false))
	}
	wall := color.RGBA{176, 172, 160, 255}
	const h = 4.2
	add(-6, 0, 4.8, 6, h, 5.0, wall, true)                                       // задняя стена
	add(-6.2, 0, -5, -6, h, 5.0, wall, true)                                     // боковые
	add(6, 0, -5, 6.2, h, 5.0, wall, true)                                       //
	add(-6.2, 0, -5.2, -3.6, h, -5, wall, true)                                  // перед слева от ворот
	add(1.6, 0, -5.2, 6.2, h, -5, wall, true)                                    // перед справа
	add(-3.6, 3.3, -5.2, 1.6, h, -5, wall, false)                                // над воротами
	add(-6.3, h, -5.3, 6.3, h+0.18, 5.1, color.RGBA{86, 88, 94, 255}, false)     // крыша
	add(-6, -0.005, -5, 6, 0.009, 4.8, color.RGBA{128, 126, 122, 255}, false)    // бетонный пол
	add(-3.8, -0.004, -9, 1.8, 0.008, -5, color.RGBA{118, 116, 112, 255}, false) // площадка перед воротами
	// полосатая подъёмная дверь, поднятая под потолок
	add(-3.5, 3.15, -4.9, 1.5, 3.3, -2.4, color.RGBA{200, 200, 196, 255}, false)
	// подъёмник: две стойки и лапы
	lift := color.RGBA{40, 90, 170, 255}
	add(-3.4, 0, -0.4, -3.1, 2.9, -0.1, lift, true)
	add(0.9, 0, -0.4, 1.2, 2.9, -0.1, lift, true)
	add(-3.4, 2.75, -0.4, 1.2, 2.9, -0.1, lift, false)
	add(-3.1, 0.35, -0.35, -2.1, 0.42, -0.15, lift, false)
	add(-0.1, 0.35, -0.35, 0.9, 0.42, -0.15, lift, false)
	// шкаф с инструментами и верстак у задней стены
	add(2.2, 0, 4.2, 3.6, 1.2, 4.8, color.RGBA{180, 36, 32, 255}, true)
	add(3.8, 0.85, 4.1, 5.8, 0.92, 4.8, color.RGBA{140, 105, 70, 255}, true)
	add(3.9, 0, 4.2, 4.0, 0.85, 4.7, color.RGBA{90, 70, 50, 255}, false)
	add(5.6, 0, 4.2, 5.7, 0.85, 4.7, color.RGBA{90, 70, 50, 255}, false)
	add(-5.9, 0, 3.0, -5.3, 1.7, 4.7, color.RGBA{120, 90, 60, 255}, true) // стеллаж
	// столкновения для покрышек, бочек и компрессора (рисуются отдельно)
	add(-5.8, 0, -4.6, -4.4, 1.0, -3.2, color.RGBA{}, true)
	add(4.6, 0, -4.7, 5.8, 1.0, -3.5, color.RGBA{}, true)
	add(4.9, 0, 0.6, 5.8, 1.0, 2.2, color.RGBA{}, true)
	// прилавок мастера
	min, max := WS.Add(V3{2.4, 0, -1.7}), WS.Add(V3{3.9, 1.1, -1.0})
	w.Fixtures = append(w.Fixtures, Fixture{"workshop_home", "Автомастерская у дома", min, max})
	w.Boxes = append(w.Boxes, Box{min, max, color.RGBA{}, true, false})
	w.Labels = append(w.Labels, Label{WS.Add(V3{-1, 4.9, -5.4}), "АУТО СЕРВИС «КЉУЧ»", color.RGBA{60, 120, 70, 255}})
	// подъезд от кольцевой
	best, bp := 1e18, [2]float64{}
	for _, p := range w.Road {
		if d := math.Hypot(p[0]-WS.X, p[1]-(WS.Z-30)); d < best {
			best, bp = d, p
		}
	}
	w.Ways = append(w.Ways, [2][2]float64{bp, {WS.X - 1, WS.Z - 9}})
}

var lookMechanic = Look{
	Skin: color.RGBA{220, 178, 146, 255}, Hair: color.RGBA{50, 44, 40, 255},
	Shirt: color.RGBA{60, 80, 120, 255}, Sleeve: color.RGBA{60, 80, 120, 255},
	Pants: color.RGBA{48, 64, 104, 255}, Shoes: color.RGBA{30, 28, 26, 255},
	Hat: 1, HatCol: color.RGBA{180, 40, 34, 255}, Mustache: true, Overalls: true, Height: 1.0,
}

// drawHomeWorkshop — покрышки, бочки, компрессор, домкрат и пятна масла на полу.
func (gm *Game) drawHomeWorkshop(camP V3) {
	WS := gm.world.HomeShop
	if WS == (V3{}) || WS.Dist2D(camP) > 160 || !inView(WS.Add(V3{0, 2, 0}), 9) {
		return
	}
	near := WS.Dist2D(camP) < 45
	cachedGeom(shopKey{near}, func() {
		tyre := color.RGBA{30, 30, 32, 255}
		// стопка покрышек у ворот
		withMat(matRubber, 0.5, func() {
			for i := 0; i < 4; i++ {
				c := WS.Add(V3{-5.1, 0.11 + float64(i)*0.2, -3.9})
				lathe(c, 'y', [][2]float64{{0.2, -0.1}, {0.28, -0.1}, {0.31, -0.06}, {0.31, 0.06}, {0.28, 0.1}, {0.2, 0.1}}, 20, tyre)
			}
			for i := 0; i < 3; i++ {
				c := WS.Add(V3{-4.75 + float64(i)*0.05, 0.31, -3.25 + float64(i)*0.02})
				lathe(c, 'z', [][2]float64{{0.2, -0.1}, {0.28, -0.1}, {0.31, -0.06}, {0.31, 0.06}, {0.28, 0.1}, {0.2, 0.1}}, 20, tyre)
			}
		})
		// бочки с маслом
		for i, col := range []color.RGBA{{30, 70, 140, 255}, {170, 40, 34, 255}, {40, 40, 44, 255}} {
			c := WS.Add(V3{4.9 + float64(i%2)*0.6, 0.45, -4.4 + float64(i/2)*0.7})
			withMat(matPaint, 0.6, func() {
				lathe(c, 'y', [][2]float64{{0, -0.45}, {0.29, -0.45}, {0.29, 0.45}, {0, 0.45}}, 18, col)
			})
			withMat(matSteel, 0.6, func() {
				for _, y := range []float64{-0.15, 0.15} {
					torus(c.Add(V3{0, y, 0}), 'y', 0.29, 0.012, 18, 4, shade(col, 0.8))
				}
			})
		}
		// компрессор: ресивер на колёсах и мотор
		withMat(matPaint, 0.4, func() {
			lathe(WS.Add(V3{5.35, 0.42, 1.4}), 'z', [][2]float64{{0, -0.62}, {0.16, -0.6}, {0.24, -0.5}, {0.24, 0.5}, {0.16, 0.6}, {0, 0.62}}, 18, color.RGBA{200, 50, 40, 255})
			rbox(WS.Add(V3{5.35, 0.78, 1.3}), V3{0.26, 0.2, 0.34}, 0.04, color.RGBA{60, 60, 66, 255})
		})
		withMat(matRubber, 0.4, func() {
			for _, z := range []float64{0.9, 1.9} {
				scyl(WS.Add(V3{5.35, 0.12, z}), 'x', 0.12, 0.42, 0.02, tyre, 14)
			}
		})
		// подкатной домкрат под подъёмником
		withMat(matPaint, 0.5, func() {
			rbox(WS.Add(V3{-1.0, 0.1, -2.4}), V3{0.36, 0.14, 0.8}, 0.03, color.RGBA{200, 40, 36, 255})
		})
		withMat(matSteel, 0.5, func() {
			tube([]V3{WS.Add(V3{-1.0, 0.16, -2.8}), WS.Add(V3{-1.0, 0.7, -3.5})}, 0.015, 8, color.RGBA{150, 150, 156, 255}, true)
		})
		// пятна масла на бетоне
		if near {
			for i := 0; i < 6; i++ {
				x := -2.6 + float64(i%3)*1.4
				z := -1.6 + float64(i/3)*1.9
				r := 0.25 + 0.15*hash01(i, 3)
				cs := circle(10)
				for k := 0; k < 10; k++ {
					a := WS.Add(V3{x, 0.012, z})
					b := WS.Add(V3{x + cs[2*k]*r, 0.012, z + cs[2*k+1]*r*0.7})
					c := WS.Add(V3{x + cs[2*k+2]*r, 0.012, z + cs[2*k+3]*r*0.7})
					tri(a, b, c, color.RGBA{70, 66, 60, 255})
				}
			}
		}
	})
}

type shopKey struct{ near bool }

// ---------- мусорные баки ----------

const (
	binWheelie  = iota // пластиковый бак на колёсиках
	binCan             // старый оцинкованный бак с крышкой
	binDumpster        // большой контейнер
)

type Bin struct {
	P    V3
	A    float64 // поворот: «перед» бака смотрит от дома
	Kind int
	Var  int // вариант: цвет, открытая крышка, пакеты рядом
}

// binSize — габарит бака для столкновений (полуразмеры x, z и высота).
func binSize(kind int) (float64, float64, float64) {
	switch kind {
	case binCan:
		return 0.28, 0.28, 0.8
	case binDumpster:
		return 0.85, 0.75, 1.15
	}
	return 0.32, 0.4, 1.05
}

// addBin — поставить бак, если место свободно (не на дороге, не в воде, не в доме).
func (w *World) addBin(p V3, outward V3, kind, variant int) bool {
	hx, hz, h := binSize(kind)
	r := math.Max(hx, hz) + 0.15
	if w.riverEdge(p.X, p.Z) < 2 || w.roadDist(p.X, p.Z) < roadW/2+1.2 || w.streetDist(p.X, p.Z) < streetHW+0.4 ||
		w.wayDist(p.X, p.Z) < 3.0 || w.highwayDist(p.X, p.Z) < roadW/2+1.2 || w.dragDist(p.X, p.Z) < 12 || w.inBuilding(p.X, p.Z, r) {
		return false
	}
	for _, b := range w.Boxes {
		if (b.Solid || b.Col.A > 0) && b.Max.Y > 0.05 && p.X > b.Min.X-r && p.X < b.Max.X+r && p.Z > b.Min.Z-r && p.Z < b.Max.Z+r {
			return false
		}
	}
	for _, t := range w.Trees {
		if math.Abs(t.X-p.X) < 1.6 && math.Abs(t.Z-p.Z) < 1.6 {
			return false
		}
	}
	for _, o := range w.Bins {
		if o.P.Dist2D(p) < r+0.6 {
			return false
		}
	}
	a := math.Atan2(outward.X, outward.Z)
	w.Bins = append(w.Bins, Bin{p, a, kind, variant})
	// столкновения: прямоугольник по осям, описанный вокруг повёрнутого бака
	ca, sa := math.Abs(math.Cos(a)), math.Abs(math.Sin(a))
	ex, ez := hx*ca+hz*sa, hx*sa+hz*ca
	w.Boxes = append(w.Boxes, box(V3{p.X - ex, 0, p.Z - ez}, V3{p.X + ex, h, p.Z + ez}, color.RGBA{}, true, false))
	// в бак можно выбросить ненужное: R, наведясь на него
	w.Fixtures = append(w.Fixtures, Fixture{"bin", "Мусорный бак", V3{p.X - ex, 0, p.Z - ez}, V3{p.X + ex, h, p.Z + ez}})
	return true
}

// binAt — мусорный бак под прицелом (и с деталью в руках).
func (gm *Game) binAt(o, d V3) (Target, bool) {
	best := Target{Dist: reach}
	ok := false
	for _, f := range gm.world.Fixtures {
		if f.ID != "bin" {
			continue
		}
		c := f.Min.Add(f.Max).Mul(0.5)
		if math.Abs(c.X-o.X) > 6 || math.Abs(c.Z-o.Z) > 6 {
			continue
		}
		if t, hit := rayBox(o, d, c, f.Max.Sub(f.Min).Mul(0.5)); hit && t < best.Dist {
			best, ok = Target{Kind: TFix, ID: "bin", Dist: t}, true
		}
	}
	return best, ok
}

// throwReason — почему это нельзя выбросить ("" — можно).
func throwReason(id string) string {
	switch {
	case id == "":
		return "Возьми ненужное в руки и нажми R — выбросить"
	case id == "block":
		return "Двигатель в мусорку не влезет"
	case isCanister(id):
		return "Канистру выбрасывать жалко — она ещё пригодится"
	case isOrder(id):
		return "Это заказ клиента — его надо доставить, а не выбросить"
	}
	return ""
}

// throwAway — выбросить то, что в руках. Деталь пропадает совсем: новую — в «Автозапчастях».
func (gm *Game) throwAway() {
	s := gm.st
	id := gm.held
	if r := throwReason(id); r != "" {
		gm.Msg(r)
		return
	}
	name := itemName(id)
	if _, isPart := PartByID[id]; isPart {
		ps := s.P[id]
		ps.In, ps.Missing = false, true
		for i := range ps.Bolts {
			ps.Bolts[i] = 0
		}
		if id == "battery" {
			s.Battery = 0
		}
		gm.held = ""
		gm.snd.Click(2)
		gm.achieve("trash")
		gm.Good("«" + name + "» — в мусорку. Новую деталь можно купить в «Автозапчастях»")
		return
	}
	delete(s.Items, id)
	gm.held = ""
	gm.snd.Click(2)
	gm.achieve("trash")
	gm.Good("«" + name + "» — в мусорку")
}

// ---------- Михалыч чинит все машины ----------

// repairCar — машина как новая: всё, что отвалилось или снято, — на месте (недостающее — новое),
// износа нет, болты затянуты, жидкости залиты, карбюратор и зажигание настроены, кузов выправлен.
// Тюнинг и слики не трогаются.
func repairCar(cd *CarData) (installed, replaced int) {
	for pass := 0; pass < 100; pass++ {
		done := true
		for _, d := range Parts {
			ps := cd.P[d.ID]
			if ps.In || d.Optional {
				continue
			}
			if cd.Conflict(d.ID) != "" {
				continue // вместо колеса стоит слик, вместо карбюратора — инжектор
			}
			wasMissing := ps.Missing
			ps.Missing = false
			if len(cd.MissingReq(d.ID)) > 0 {
				ps.Missing = wasMissing
				continue
			}
			if cd.Vise == d.ID {
				cd.Vise = "" // деталь из тисков ставится на машину, а не раздваивается
			}
			cd.Install(d.ID)
			for i := range ps.Bolts {
				ps.Bolts[i] = d.Turns()
			}
			if wasMissing {
				replaced++
			} else {
				installed++
			}
			done = false
		}
		if done {
			break
		}
	}
	for _, d := range Parts {
		if ps := cd.P[d.ID]; ps.In {
			ps.Cond = 1
			for i := range ps.Bolts {
				ps.Bolts[i] = d.Turns()
			}
		}
	}
	cd.Oil, cd.Coolant, cd.Brake, cd.Battery = OilCap, CoolantCap, BrakeCap, 1
	cd.Fuel = math.Max(cd.Fuel, FuelCap*0.75)
	cd.Mixture, cd.Timing, cd.Temp = 2.5, 12, 18
	cd.Dent = [4]float64{}
	cd.HoodOpen, cd.TrunkOpen, cd.DoorL, cd.DoorR, cd.DoorRL, cd.DoorRR = 0, 0, 0, 0, 0, 0
	return
}

// repairGift — разово, в старом сохранении: Михалыч в честь открытия мастерской у дома чинит все свои машины.
func (gm *Game) repairGift() {
	s := gm.st
	if s.RepairGift || !s.Started {
		return
	}
	s.RepairGift = true
	cars := append([]*CarData{&s.CarData}, s.Owned...)
	n, put, fresh := 0, 0, 0
	for _, c := range cars {
		if c.Customer {
			continue // машины клиентов чинишь сам — за это платят
		}
		a, b := repairCar(c)
		put += a
		fresh += b
		n++
	}
	gm.Good(fmt.Sprintf("Михалыч в честь открытия мастерской у дома починил все твои машины (%d): поставил на место %d деталей, %d заменил новыми, залил жидкости, выправил кузова", n, put, fresh))
}

// buildBins — мусорки у всех жилых домов.
func (w *World) buildBins() {
	start := len(w.Boxes)
	defer func() { w.NewBoxes = append(w.NewBoxes, w.Boxes[start:]...) }()
	rng := rand.New(rand.NewSource(4242))
	// у дома героя — зелёный бак на колёсиках и старый бак рядом, у восточной стены
	H := w.House
	w.addBin(H.Add(V3{4.9, 0, -2.6}), V3{1, 0, 0}, binWheelie, 0)
	w.addBin(H.Add(V3{4.9, 0, -1.5}), V3{1, 0, 0}, binCan, 0)
	// у мастерской — контейнер
	if w.HomeShop != (V3{}) {
		w.addBin(w.HomeShop.Add(V3{7.3, 0, -3.5}), V3{1, 0, 0}, binDumpster, 0)
	}
	// у соседа Петровича и у бабы Нюры — старые баки у крыльца (дверь на север)
	// spotsAround — места у дома с дверью на север (hw, hd — полуразмеры): у крыльца, у боковых стен, за домом
	spotsAround := func(c V3, hw, hd float64) [][2]V3 {
		return [][2]V3{
			{c.Add(V3{hw - 0.4, 0, -hd - 0.9}), V3{0, 0, -1}}, {c.Add(V3{-hw + 0.4, 0, -hd - 0.9}), V3{0, 0, -1}},
			{c.Add(V3{hw + 0.9, 0, -hd + 0.8}), V3{1, 0, 0}}, {c.Add(V3{-hw - 0.9, 0, -hd + 0.8}), V3{-1, 0, 0}},
			{c.Add(V3{hw + 0.9, 0, 0}), V3{1, 0, 0}}, {c.Add(V3{-hw - 0.9, 0, 0}), V3{-1, 0, 0}},
			{c.Add(V3{hw - 0.6, 0, hd + 0.9}), V3{0, 0, 1}}, {c.Add(V3{-hw + 0.6, 0, hd + 0.9}), V3{0, 0, 1}},
		}
	}
	place := func(spots [][2]V3, kind, v int) {
		for _, sp := range spots {
			if w.addBin(sp[0], sp[1], kind, v) {
				return
			}
		}
	}
	place(spotsAround(w.NH, 3.7, 3.2), binCan, 1)
	place(spotsAround(w.BH, 3.2, 2.7), binCan, 1)
	// деревенские дома у кольцевой (дверь — точка в Village, дом — в 4 м за ней)
	for i, d := range w.Village {
		kind := binWheelie
		if i%2 == 1 {
			kind = binCan
		}
		c := d.Add(V3{0, 0, 2.8 + 1.2})
		place(spotsAround(c, 3.4, 3.0), kind, rng.Intn(4))
	}
	// дома городка: у частных домов — бак, у старого города и многоэтажек — контейнеры
	faceOut := func(f int) V3 {
		switch f {
		case 0:
			return V3{0, 0, 1}
		case 1:
			return V3{0, 0, -1}
		case 2:
			return V3{1, 0, 0}
		}
		return V3{-1, 0, 0}
	}
	for i := range w.Buildings {
		b := &w.Buildings[i]
		out := faceOut(b.Front)
		L := faceLen(b.Min, b.Max, b.Front)
		switch b.Kind {
		case bldHouse, bldBrick:
			kind := binWheelie
			if rng.Float64() < 0.3 {
				kind = binCan
			}
			for _, u := range []float64{0.7, L - 0.7, 1.5} {
				if w.addBin(bldPoint(b.Min, b.Max, b.Front, u, 0, 0.75), out, kind, rng.Intn(4)) {
					break
				}
			}
		case bldOld:
			if i%2 == 0 {
				for _, u := range []float64{1.2, L - 1.2} {
					if w.addBin(bldPoint(b.Min, b.Max, b.Front, u, 0, 1.1), out, binDumpster, rng.Intn(4)) {
						break
					}
				}
			}
		case bldSlab, bldTower:
			n := 0
			for _, u := range []float64{1.4, L - 1.4, L / 2} {
				if n < 2 && w.addBin(bldPoint(b.Min, b.Max, b.Front, u, 0, 1.6), out, binDumpster, rng.Intn(4)) {
					n++
				}
			}
		}
	}
}

// binColor — цвет бака по виду и варианту.
func binColor(kind, v int) color.RGBA {
	switch kind {
	case binDumpster:
		return []color.RGBA{{46, 86, 58, 255}, {40, 70, 120, 255}, {96, 98, 100, 255}, {120, 72, 40, 255}}[v%4]
	case binCan:
		return color.RGBA{150, 152, 150, 255}
	}
	return []color.RGBA{{40, 110, 60, 255}, {70, 72, 76, 255}, {40, 80, 160, 255}, {110, 76, 44, 255}}[v%4]
}

type binKey struct{ kind, v int }

// drawBins — вблизи подробная модель, подальше — простая коробка.
func (gm *Game) drawBins(camP V3) {
	for i := range gm.world.Bins {
		b := &gm.world.Bins[i]
		d := b.P.Dist2D(camP)
		if d > 110 {
			continue
		}
		_, _, h := binSize(b.Kind)
		if !inView(b.P.Add(V3{0, h / 2, 0}), 1.6) {
			continue
		}
		pushPose(Pose{P: b.P, A: b.A})
		if d < 40 {
			drawMesh(binKey{b.Kind, b.Var}, func() { drawBinModel(b.Kind, b.Var) })
		} else {
			hx, hz, h := binSize(b.Kind)
			drawBox(V3{0, h / 2, 0}, V3{hx * 1.6, h, hz * 1.6}, binColor(b.Kind, b.Var))
		}
		mPop()
	}
}

// taperBox — коробка, сверху шире (бак, контейнер): низ hb, верх ht (полуразмеры x, z), высота h.
func taperBox(y0 float64, hb, ht [2]float64, h float64, col color.RGBA) {
	b := [4]V3{{-hb[0], y0, -hb[1]}, {hb[0], y0, -hb[1]}, {hb[0], y0, hb[1]}, {-hb[0], y0, hb[1]}}
	t := [4]V3{{-ht[0], y0 + h, -ht[1]}, {ht[0], y0 + h, -ht[1]}, {ht[0], y0 + h, ht[1]}, {-ht[0], y0 + h, ht[1]}}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		n := faceNormal(b[i], b[j], t[j])
		if n.Dot(b[i].Add(b[j])) < 0 {
			n = n.Mul(-1)
		}
		quadN(b[i], b[j], t[j], t[i], n, n, n, n, col)
	}
	dn := V3{0, -1, 0}
	quadN(b[0], b[1], b[2], b[3], dn, dn, dn, dn, shade(col, 0.6))
}

// garbageBag — чёрный мешок с завязкой.
func garbageBag(c V3, s float64) {
	withMat(matPlastic, 0.2, func() {
		bag := color.RGBA{22, 22, 24, 255}
		ellipsoid(c, 0.24*s, 0.2*s, 0.22*s, bag)
		ellipsoid(c.Add(V3{0, 0.2 * s, 0}), 0.05*s, 0.07*s, 0.05*s, bag)
	})
}

// drawBinModel — бак в своих координатах: низ на земле, перед смотрит в +z.
func drawBinModel(kind, v int) {
	col := binColor(kind, v)
	switch kind {
	case binWheelie:
		withMat(matPlastic, 0.55, func() {
			taperBox(0.04, [2]float64{0.25, 0.3}, [2]float64{0.29, 0.36}, 0.9, col)
			rbox(V3{0, 0.95, 0}, V3{0.62, 0.05, 0.76}, 0.015, shade(col, 0.92)) // край
			// крышка на петлях сзади (у некоторых приоткрыта — торчит мешок)
			open := 0.0
			if v == 2 {
				open = 14
			}
			mPush()
			mTranslate(0, 0.98, -0.38)
			mRotate(float32(-open), 1, 0, 0)
			rbox(V3{0, 0.02, 0.38}, V3{0.62, 0.04, 0.78}, 0.015, shade(col, 1.05))
			rbox(V3{0, 0.0, 0.76}, V3{0.3, 0.03, 0.04}, 0.01, shade(col, 0.9)) // ручка крышки
			mPop()
			for i := -1; i <= 1; i++ {
				rbox(V3{float64(i) * 0.16, 0.5, 0.33}, V3{0.06, 0.55, 0.02}, 0.01, shade(col, 0.88)) // рёбра спереди
			}
		})
		withMat(matSteel, 0.6, func() {
			tube([]V3{{-0.28, 0.9, -0.42}, {0.28, 0.9, -0.42}}, 0.016, 8, color.RGBA{60, 60, 64, 255}, true) // ручка сзади
			scyl(V3{0, 0.1, -0.3}, 'x', 0.012, 0.62, 0.002, color.RGBA{120, 120, 126, 255}, 8)               // ось
		})
		withMat(matRubber, 0.5, func() {
			for _, x := range []float64{-0.29, 0.29} {
				scyl(V3{x, 0.1, -0.3}, 'x', 0.1, 0.06, 0.012, color.RGBA{28, 28, 30, 255}, 16)
			}
		})
		if v == 2 {
			garbageBag(V3{0.05, 1.0, 0.12}, 0.8)
		}
		if v == 3 {
			garbageBag(V3{0.45, 0.21, 0.15}, 1)
		}
	case binCan:
		withMat(matSteel, 0.75, func() {
			lathe(V3{}, 'y', [][2]float64{{0, 0.01}, {0.24, 0.01}, {0.25, 0.03}, {0.27, 0.66}, {0.275, 0.68}}, 20, col)
			for _, y := range []float64{0.2, 0.45} {
				torus(V3{0, y, 0}, 'y', 0.258, 0.008, 20, 4, shade(col, 1.08)) // рёбра
			}
			// крышка-куполом с ручкой (у варианта 1 — сдвинута)
			off := V3{}
			if v == 1 {
				off = V3{0.06, 0.02, 0.05}
			}
			lathe(off.Add(V3{0, 0.68, 0}), 'y', [][2]float64{{0.29, 0}, {0.29, 0.025}, {0.2, 0.06}, {0, 0.07}}, 20, shade(col, 1.05))
			tube([]V3{off.Add(V3{-0.07, 0.75, 0}), off.Add(V3{-0.05, 0.79, 0}), off.Add(V3{0.05, 0.79, 0}), off.Add(V3{0.07, 0.75, 0})}, 0.008, 6, shade(col, 0.8), true)
			for _, x := range []float64{-0.28, 0.28} {
				tube([]V3{{x, 0.58, -0.05}, {x * 1.08, 0.6, 0}, {x, 0.58, 0.05}}, 0.007, 6, shade(col, 0.8), true) // боковые ручки
			}
		})
	case binDumpster:
		withMat(matPaint, 0.7, func() {
			taperBox(0.16, [2]float64{0.62, 0.42}, [2]float64{0.75, 0.52}, 0.92, col)
			rbox(V3{0, 1.08, 0}, V3{1.54, 0.05, 1.08}, 0.02, shade(col, 0.9)) // кромка
			for _, x := range []float64{-0.77, 0.77} {
				scyl(V3{x, 0.85, 0}, 'x', 0.04, 0.1, 0.01, shade(col, 0.8), 12) // цапфы для мусоровоза
			}
		})
		withMat(matPlastic, 0.6, func() {
			// две крышки: правая у некоторых откинута назад
			lid := color.RGBA{36, 38, 40, 255}
			for i, x := range []float64{-0.38, 0.38} {
				open := 0.0
				if i == 1 && (v == 1 || v == 3) {
					open = 105
				}
				mPush()
				mTranslate(float32(x), 1.11, -0.53)
				mRotate(float32(-open), 1, 0, 0)
				rbox(V3{0, 0.02, 0.53}, V3{0.74, 0.04, 1.08}, 0.015, lid)
				mPop()
			}
		})
		withMat(matRubber, 0.6, func() {
			for _, p := range [][2]float64{{-0.52, -0.32}, {0.52, -0.32}, {-0.52, 0.32}, {0.52, 0.32}} {
				scyl(V3{p[0], 0.07, p[1]}, 'x', 0.07, 0.05, 0.01, color.RGBA{28, 28, 30, 255}, 12)
			}
		})
		if v == 1 || v == 3 {
			garbageBag(V3{0.35, 1.12, -0.05}, 0.9) // пакеты горкой в открытом контейнере
			garbageBag(V3{0.5, 1.1, 0.2}, 0.8)
		}
		if v == 0 || v == 3 {
			garbageBag(V3{0.95, 0.23, 0.35}, 1.1) // и рядом на земле
			garbageBag(V3{1.1, 0.19, -0.1}, 0.9)
		}
		if v == 2 {
			withMat(matFabric, 0.8, func() {
				rbox(V3{-1.0, 0.2, 0.2}, V3{0.45, 0.4, 0.35}, 0.02, color.RGBA{170, 132, 86, 255}) // коробка из-под телевизора
			})
		}
	}
}
