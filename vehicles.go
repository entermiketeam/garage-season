package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// Другие машины: свои (во дворе), развалюхи на авторынке и машина соседа.

const TCar = 8

// Детали, без которых двигатель развалюхи не может стоять в машине.
var engineCore = []string{"crankshaft", "piston1", "piston2", "piston3", "piston4", "head_gasket", "cyl_head",
	"camshaft", "timing_chain", "flywheel", "clutch_disc", "clutch_plate", "gearbox", "block"}

// makeWreck — развалюха: часть деталей стоит (изношенные), остальных нет — их надо купить.
func makeWreck(rng *rand.Rand, body, name string, col [3]uint8, price int, engine bool, keep float64) *CarData {
	cd := NewCarData()
	cd.Body, cd.Name, cd.Color, cd.Price = body, name, col, price
	want := map[string]bool{}
	for _, d := range Parts {
		if isGlass(d.ID) {
			continue // стёкла — rollWreckGlass (своя случайность: остальная генерация не сдвигается)
		}
		want[d.ID] = rng.Float64() < keep
	}
	for _, id := range engineCore {
		want[id] = engine
	}
	if !engine {
		for _, d := range Parts {
			if d.View == ViewEngine {
				want[d.ID] = false
			}
		}
	}
	for pass := 0; pass < 60; pass++ {
		for _, d := range Parts {
			if cd.In(d.ID) || !want[d.ID] || len(cd.MissingReq(d.ID)) > 0 {
				continue
			}
			cd.Install(d.ID)
			for i := range cd.P[d.ID].Bolts {
				cd.P[d.ID].Bolts[i] = d.Turns()
			}
			cd.P[d.ID].Cond = 0.35 + rng.Float64()*0.6
		}
	}
	for _, d := range Parts {
		if !cd.In(d.ID) {
			cd.P[d.ID].Missing = true
		}
	}
	cd.Battery = 0.1
	cd.Rust, cd.RustInit = clamp((0.9-keep)*1.5, 0, 0.6), true // донор на запчасти — ржавый, «от деда» — чистый
	rollWreckGlass(cd, keep)
	cd.Oil = rng.Float64() * 1.5
	cd.Mixture, cd.Timing = 1+rng.Float64()*3, 4+rng.Float64()*14
	return cd
}

// makeMuscle — «Гроза GT»: двухдверное купе, четыре круглые фары, почти всегда металлик.
func makeMuscle(rng *rand.Rand, name string, price int, keep float64) *CarData {
	col := metallicColors[rng.Intn(len(metallicColors))]
	cd := makeWreck(rng, "muscle", name, col, price, true, keep)
	cd.Metal = rng.Float64() < 0.9
	cd.Engine = "v8"
	return cd
}

// ensureSedan4 — в старых сохранениях на авторынок привозят четырёхдверный седан.
func (gm *Game) ensureSedan4() {
	s := gm.st
	if s.Sedan4Seen {
		return
	}
	s.Sedan4Seen = true
	for _, c := range append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...) {
		if c.Body == "sedan4" {
			return
		}
	}
	rng := rand.New(rand.NewSource(rand.Int63()))
	cd := makeWreck(rng, "sedan4", "Стриж-4 седан — четыре двери, семейный", paintColors[rng.Intn(len(paintColors))].C, 1600, true, 0.92)
	ensureRope(cd)
	sp := gm.world.MarketSpots[len(gm.world.MarketSpots)-1]
	cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	s.Market = append(s.Market, cd)
}

// ensureWagon — в старых сохранениях на авторынок привозят квадратный универсал.
func (gm *Game) ensureWagon() {
	s := gm.st
	if s.WagonSeen {
		return
	}
	s.WagonSeen = true
	for _, c := range append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...) {
		if c.Body == "wagon" {
			return
		}
	}
	rng := rand.New(rand.NewSource(rand.Int63()))
	cd := makeWreck(rng, "wagon", "Стриж-Универсал — квадратный, багажник огромный", paintColors[rng.Intn(len(paintColors))].C, 1500, true, 0.92)
	ensureRope(cd)
	spots := gm.world.MarketSpots
	sp := spots[len(spots)-1]
	for _, c := range s.Market {
		if math.Hypot(c.CarX-sp[0], c.CarZ-sp[1]) < 2 {
			// место занято — ставим рядом с ним, ближе к центру рынка
			sp[0] += 5
		}
	}
	cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	s.Market = append(s.Market, cd)
}

// ensureMuscle — в старых сохранениях «Гроза» появляется на авторынке.
func (gm *Game) ensureMuscle() {
	s := gm.st
	for _, c := range append(append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...), s.Abandoned...) {
		if c.Body == "muscle" {
			return
		}
	}
	if s.MuscleSeen {
		return
	}
	s.MuscleSeen = true
	rng := rand.New(rand.NewSource(rand.Int63()))
	cd := makeMuscle(rng, "Гроза GT '70 — купе, металлик, двигатель на месте", 4800, 0.9)
	ensureRope(cd)
	sp := gm.world.MarketSpots[len(gm.world.MarketSpots)-1]
	cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	s.Market = append(s.Market, cd)
}

func genMarket(w *World, seed int64) []*CarData {
	rng := rand.New(rand.NewSource(seed))
	list := []*CarData{
		makeWreck(rng, "sedan", "Стриж 1600 седан '74 — ржавый, давно стоит", [3]uint8{150, 92, 52}, 650, true, 0.8),
		makeWreck(rng, "pickup", "Стриж-Пикап '77 — без двигателя", [3]uint8{60, 82, 122}, 420, false, 0.7),
		makeWreck(rng, "pickup", "Стриж-Пикап '79 — почти целый", [3]uint8{205, 203, 190}, 950, true, 0.88),
		makeWreck(rng, "sedan", "Стриж 1600 седан '71 — донор на запчасти", [3]uint8{140, 42, 36}, 300, true, 0.45),
	}
	for i, cd := range list {
		sp := w.MarketSpots[i]
		cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	}
	return list
}

// neighborCar — пикап соседа в его гараже (только для красоты).
func neighborCar(w *World) *CarData {
	cd := NewCarData()
	cd.Body, cd.Name, cd.Color = "pickup", "Пикап соседа", [3]uint8{170, 60, 40}
	for pass := 0; pass < 60; pass++ {
		for _, d := range Parts {
			if !cd.In(d.ID) && len(cd.MissingReq(d.ID)) == 0 {
				cd.Install(d.ID)
				for i := range cd.P[d.ID].Bolts {
					cd.P[d.ID].Bolts[i] = d.Turns()
				}
			}
		}
	}
	cd.CarX, cd.CarZ, cd.CarH = w.NG.X, w.NG.Z+0.5, 0
	return cd
}

func (cd *CarData) Pose() Pose {
	p := carPose(cd.CarX, cd.CarZ, cd.CarH)
	if curWorld != nil && curWorld.nearCanyon(cd.CarX, cd.CarZ, 4) {
		// в каньоне машина стоит на его дне или спуске, а не висит над провалом
		y, pitch := curWorld.restOn(cd.CarX, cd.CarZ, cd.CarH)
		p.P.Y, p.Pt = y, -pitch
	}
	return p
}

// otherCars — все неактивные машины в мире.
func (gm *Game) otherCars() []*CarData {
	out := append([]*CarData{}, gm.st.Owned...)
	out = append(out, gm.st.Market...)
	out = append(out, gm.st.Abandoned...)
	if gm.nbCar != nil {
		out = append(out, gm.nbCar)
	}
	return out
}

func (gm *Game) freeYardSpot() [3]float64 {
	for _, sp := range gm.world.YardSpots {
		busy := false
		for _, c := range gm.otherCars() {
			if math.Hypot(c.CarX-sp[0], c.CarZ-sp[1]) < 2.5 {
				busy = true
			}
		}
		if math.Hypot(gm.car.X-sp[0], gm.car.Z-sp[1]) < 2.5 {
			busy = true
		}
		if !busy {
			return sp
		}
	}
	sp := gm.world.YardSpots[len(gm.world.YardSpots)-1]
	return [3]float64{sp[0], sp[1] - 6, sp[2]}
}

// carAt — своя или рыночная машина под прицелом.
func (gm *Game) carAt(o, d V3) (Target, bool) {
	best := Target{Dist: 4}
	ok := false
	check := func(list []*CarData, id string) {
		for i, c := range list {
			bz := rearShift(c) / 2
			if t, hit := rayPoseBox(o, d, c.Pose(), V3{0, 0.7, bz}, V3{0.85, 0.62, 2.1 - bz}); hit && t < best.Dist {
				best, ok = Target{Kind: TCar, ID: id, Bolt: i, Dist: t}, true
			}
		}
	}
	check(gm.st.Owned, "owned")
	check(gm.st.Market, "market")
	check(gm.st.Abandoned, "abandoned")
	return best, ok
}

func (gm *Game) useCar(t Target) {
	if gm.netGuest() {
		gm.Warn("В гостях машинами распоряжается хозяин сервера")
		return
	}
	s := gm.st
	switch t.ID {
	case "market":
		c := s.Market[t.Bolt]
		if s.Money < c.Price {
			gm.Warn(fmt.Sprintf("Не хватает денег: нужно %d марок", c.Price))
			return
		}
		s.Money -= c.Price
		s.Market = append(s.Market[:t.Bolt], s.Market[t.Bolt+1:]...)
		sp := gm.freeYardSpot()
		c.CarX, c.CarZ, c.CarH = sp[0], sp[1], sp[2]
		s.Owned = append(s.Owned, c)
		gm.snd.Click(4)
		gm.Good(fmt.Sprintf("Куплено: %s (-%d марок). Её отбуксируют к тебе во двор.", c.Name, c.Price))
	case "owned":
		gm.swapProject(t.Bolt)
	case "abandoned":
		gm.claimAbandoned(t.Bolt)
	}
}

// swapProject — сделать другую свою машину текущим проектом.
func (gm *Game) swapProject(i int) {
	s := gm.st
	next := s.Owned[i]
	carry := gm.held != "" && gm.held != "block" && gm.heldFits(next)
	if gm.held != "" && !carry {
		gm.dropHeld(true)
	}
	c := &gm.car
	if c.Running {
		c.Running = false
	}
	s.CarX, s.CarZ, s.CarH = c.X, c.Z, c.H
	// предметы, которые не детали (канистры, картошка), остаются в мире
	shared := map[string]*Item{}
	for id, it := range s.Items {
		if _, isPart := PartByID[id]; !isPart {
			if it.Car {
				continue // вещи в багажнике остаются в своей машине
			}
			shared[id] = it
			delete(s.Items, id)
		}
	}
	gm.detachTow(false)
	old := s.CarData
	old.Towed = false // текущую машину никто не тянет
	s.CarData = *s.Owned[i]
	s.Owned[i] = &old
	for id, it := range shared {
		if _, busy := s.Items[id]; busy {
			old.Items[id] = it // у новой машины такой предмет свой — этот остаётся на месте
			s.Owned[i].Items[id] = it
			continue
		}
		s.Items[id] = it
	}
	if carry {
		if _, isPart := PartByID[gm.held]; isPart {
			id := gm.held
			prev := s.Owned[i] // машина, с которой несём деталь
			ops := prev.P[id]
			nps := s.P[id] // своя деталь новой машины (её нет или она снята)
			carried := &PartState{Cond: ops.Cond, Bare: ops.Bare, Fresh: ops.Fresh, Rust: math.Max(ops.Rust, prev.Rust), Bolts: make([]int, len(ops.Bolts))}
			if nps.Missing {
				// деталь из рук переходит на новую машину
				s.P[id] = carried
				ops.Missing, ops.In = true, false
				if id == "battery" {
					s.Battery, prev.Battery = prev.Battery, 0 // заряд едет вместе с аккумулятором
				}
			} else {
				// меняемся: деталь из рук — новой машине, её снятая деталь — прежней
				prev.P[id] = &PartState{Cond: nps.Cond, Bare: nps.Bare, Fresh: nps.Fresh, Rust: math.Max(nps.Rust, s.Rust), Bolts: make([]int, len(nps.Bolts))}
				if it := s.Items[id]; it != nil {
					prev.Items[id] = it
					delete(s.Items, id)
				}
				s.P[id] = carried
				if id == "battery" {
					s.Battery, prev.Battery = prev.Battery, s.Battery
				}
				gm.Msg("«" + PartByID[id].Name + "» поменялись местами: снятый с «" + s.Name + "» теперь числится за «" + prev.Name + "»")
			}
		}
	}
	s.Towed = false
	c.X, c.Z, c.H, c.V, c.RPM = s.CarX, s.CarZ, s.CarH, 0, 0
	c.resetVertical()
	c.Gear, c.Handbrake, c.Ignition = 1, true, false
	if gm.quietSwap {
		return
	}
	gm.snd.Click(4)
	missing := 0
	for _, d := range Parts {
		if s.P[d.ID].Missing && !d.Optional {
			missing++
		}
	}
	gm.Good("Работаешь с машиной: " + s.Name)
	if missing > 0 {
		gm.Msg(fmt.Sprintf("Не хватает деталей: %d — их можно купить на заправке (B)", missing))
	}
}

// pushOutOfCar — вытолкнуть точку-круг из прямоугольника машины.
func pushOutOfCar(cp Pose, x, z *float64, r float64) bool {
	l := cp.ToLocal(V3{*x, 0, *z})
	hx, hz := 0.85+r, 2.1+r
	if math.Abs(l.X) >= hx || math.Abs(l.Z) >= hz {
		return false
	}
	if hx-math.Abs(l.X) < hz-math.Abs(l.Z) {
		l.X = sign(l.X) * hx
	} else {
		l.Z = sign(l.Z) * hz
	}
	w := cp.ToWorld(l)
	*x, *z = w.X, w.Z
	return true
}

// carCircles — два круга вдоль машины для столкновений.
// carCirclesFor — круги машины с учётом длинного кузова.
func carCirclesFor(cd *CarData) [][2]float64 {
	c := carCircles(cd.CarX, cd.CarZ, cd.CarH)
	out := [][2]float64{c[0], c[1]}
	if longBed(cd) {
		fx, fz := math.Sin(cd.CarH), -math.Cos(cd.CarH)
		out = append(out, [2]float64{cd.CarX - fx*1.75, cd.CarZ - fz*1.75})
	}
	return out
}

func carCircles(x, z, h float64) [2][2]float64 {
	fx, fz := math.Sin(h), -math.Cos(h)
	return [2][2]float64{{x + fx*1.2, z + fz*1.2}, {x - fx*1.2, z - fz*1.2}}
}

// ---------- отрисовка ----------

func drawStaticCar(cd *CarData, hl bool) { drawStaticCarAt(cd, cd.Pose(), hl) }

// drawStaticCarAt — неподвижная машина в заданной позе (затонувшие лежат на дне с креном).
func drawStaticCarAt(cd *CarData, cp Pose, hl bool) {
	curSteer = 0
	if !inView(cp.P.Add(V3{0, 0.8, 0}), 3.2) {
		return // не в кадре
	}
	defer func(old bool) { lodFar = old }(lodFar)
	defer func() { lodHi = true }()
	lodFar = farFrom(cp.P, 35)
	near := hiAt(cp.P, 18)
	lodHi = near
	pushPose(cp)
	drawBody(cd)
	mPop()
	drawOpeningsFor(cd, cp)
	engIn := cd.In("block") && !cd.Simple
	ep := cp.Then(engineInCarFor(cd))
	curV8 = cd.Engine == "v8"
	if engIn {
		pushPose(ep)
		drawBlock(blockC, cCast)
		mPop()
	}
	for _, d := range Parts {
		if !cd.In(d.ID) || d.ID == "block" || isGlass(d.ID) {
			continue // стёкла — в drawStaticGlassAt
		}
		if cd.Simple && (d.View == ViewEngine || !(d.Shape == "wheel" || d.Shape == "fender" || d.Shape == "grille" || d.Shape == "headlight" || d.ID == "hood" || strings.HasPrefix(d.ID, "bumper") || d.ID == "seat" || d.ID == "steering_wheel")) {
			continue
		}
		p := cp
		switch {
		case d.View == ViewEngine:
			if !engIn {
				continue
			}
			p = ep
		case d.ID == "hood":
			p = hoodPoseFor(cd, cp)
		case d.ID == "spoiler" || d.ID == "c_spoiler":
			p = spoilerPoseFor(cd, cp)
		}
		p = dentPose(cd, d, p)
		k := 1.0
		if c := cd.P[d.ID].Cond; c < 0.6 {
			k = 0.55 + 0.6*c
		}
		if hl {
			k *= 1.2
		}
		lodHi = near && !underHood(cd, d)
		pushPose(p)
		drawPartFor(cd, d, d.Col, k)
		mPop()
	}
}

func drawStaticGlass(cd *CarData) { drawStaticGlassAt(cd, cd.Pose()) }

// drawStaticGlassAt — стёкла неподвижной машины в позе cp.
func drawStaticGlassAt(cd *CarData, cp Pose) {
	defer restoreMat(setMat(matGlass, 0))
	drawCarGlass(cd, cp, nil)
}

func carHint(gm *Game, t Target) []string {
	s := gm.st
	// машину только что купили/забрали — список стал короче, а прицел ещё старый
	switch t.ID {
	case "market":
		if t.Bolt >= len(s.Market) {
			return nil
		}
	case "owned":
		if t.Bolt >= len(s.Owned) {
			return nil
		}
	case "abandoned":
		if t.Bolt >= len(s.Abandoned) {
			return nil
		}
	}
	if t.ID == "market" {
		c := s.Market[t.Bolt]
		missing := 0
		for _, d := range Parts {
			if c.P[d.ID].Missing && !d.Optional {
				missing++
			}
		}
		return []string{c.Name, fmt.Sprintf("Цена: %d марок · не хватает деталей: %d", c.Price, missing), "R — купить (привезут во двор)"}
	}
	if isRope(gm.held) {
		var name string
		switch t.ID {
		case "current":
			name = s.Name
		case "owned":
			name = s.Owned[t.Bolt].Name
		case "abandoned":
			name = s.Abandoned[t.Bolt].Name
		default:
			return nil
		}
		if !gm.ropeTied {
			return []string{name, "R — привязать трос к её фаркопу (эта машина будет тянуть)"}
		}
		from := s.Name
		if gm.ropeFrom != nil {
			from = gm.ropeFrom.Name
		}
		return []string{name, "R — привязать второй конец: её потянет «" + from + "»"}
	}
	if t.ID == "abandoned" {
		return abandonedHint(s.Abandoned[t.Bolt])
	}
	c := s.Owned[t.Bolt]
	if c.Towed {
		return []string{c.Name + " (на тросе)", "R — отцепить трос"}
	}
	return []string{c.Name + " (твоя)", "Просто подойди и чини"}
}

// makeBus — микроавтобус «Буханка»: низ цветной, верх кремовый, сзади можно спать.
func makeBus(rng *rand.Rand, name string, price int, engine bool, keep float64) *CarData {
	cols := [][3]uint8{{70, 110, 90}, {160, 70, 50}, {60, 90, 150}, {200, 150, 50}, {110, 110, 115}}
	cd := makeWreck(rng, "bus", name, cols[rng.Intn(len(cols))], price, engine, keep)
	cd.TwoTone, cd.Color2, cd.Color = true, cd.Color, [3]uint8{226, 220, 200}
	return cd
}

// boxy — высокий кузов-коробка (фургон и микроавтобус).
func boxy(body string) bool { return body == "van" || body == "bus" }

// fourDoor — у кузова есть задние двери.
func fourDoor(body string) bool { return body == "sedan4" || body == "wagon" || body == "hatch5" }
