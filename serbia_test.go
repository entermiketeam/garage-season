package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestBelgradeLayout(t *testing.T) {
	w := NewWorld()
	if len(w.Rivers) != 2 {
		t.Fatalf("рек должно быть две (Дунав и Сава), а их %d", len(w.Rivers))
	}
	if len(w.Spans) < 4 {
		t.Fatalf("мостов меньше четырёх: %d", len(w.Spans))
	}
	for _, sp := range w.Spans {
		if sp.Name == "" {
			t.Fatal("мост без названия")
		}
	}
	// важные места — на суше
	places := map[string]V3{"гараж": w.G, "дом": w.House, "заправка": w.StationC, "рынок": w.MarketC, "база": w.Depot,
		"мастерская": w.Workshop, "Калемегдан": w.Kalemegdan, "храм": w.Church, "драг-полоса": w.DragA}
	for i, v := range w.Village {
		places["деревенский дом "+string(rune('1'+i))] = v
	}
	for _, j := range w.Junkyards {
		places[j.Name] = j.C
	}
	for name, p := range places {
		if e := w.riverEdge(p.X, p.Z); e < 10 {
			t.Errorf("«%s» у самой воды или в реке (до кромки %.0f м)", name, e)
		}
	}
	for _, sp := range append(append([][3]float64{}, w.MarketSpots...), w.YardSpots...) {
		if w.riverEdge(sp[0], sp[1]) < 5 {
			t.Errorf("стоянка в реке: %.0f,%.0f", sp[0], sp[1])
		}
	}
	// дороги над водой — это мосты (по ним можно ехать)
	n := len(w.Road)
	for i := 0; i < n; i++ {
		p := w.Road[i]
		if w.riverEdge(p[0], p[1]) < 0 && !w.onRoad(p[0], p[1]) {
			t.Fatalf("кольцевая уходит под воду у %.0f,%.0f", p[0], p[1])
		}
	}
	// дома не стоят на дорогах и в воде
	for _, b := range w.Buildings {
		c := V3{(b.Min.X + b.Max.X) / 2, 0, (b.Min.Z + b.Max.Z) / 2}
		if w.riverEdge(c.X, c.Z) < 2 || w.onRoad(c.X, c.Z) {
			t.Errorf("дом посреди дороги или в реке: %.0f,%.0f", c.X, c.Z)
		}
	}
	slabs := 0
	for _, b := range w.Buildings {
		if b.Kind == bldSlab || b.Kind == bldTower {
			slabs++
		}
	}
	if slabs < 15 {
		t.Fatalf("панельных домов на окраинах маловато: %d", slabs)
	}
}

func TestRiverBlocksButBridgeCarries(t *testing.T) {
	w := NewWorld()
	// посреди Дуная, вдали от мостов — выталкивает на берег
	r := w.Rivers[1]
	a, b := r.Pts[5], r.Pts[6] // слияние → вниз по течению
	x, z := (a[0]+b[0])/2, (a[1]+b[1])/2
	if !w.pushOutOfRiver(&x, &z, 0.85) || w.riverEdge(x, z) < 0.8 {
		t.Fatalf("в реку можно заехать: %.1f,%.1f", x, z)
	}
	// на мосту — не выталкивает
	sp := w.Spans[0]
	mx, mz := (sp.A[0]+sp.B[0])/2, (sp.A[1]+sp.B[1])/2
	if w.pushOutOfRiver(&mx, &mz, 0.85) {
		t.Fatal("с моста выталкивает в сторону")
	}
}

func TestFloodSlowsAndSnowSlips(t *testing.T) {
	defer func() { floodNow, snowNow = 0, 0 }()
	run := func(flood float64) float64 {
		floodNow = flood
		gm := builtGame(t)
		startEngine(t, gm)
		c := &gm.car
		// у самой воды, в зоне разлива, параллельно Дунаю
		r := gm.world.Rivers[1]
		a, b := r.Pts[6], r.Pts[7]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dz)
		c.X, c.Z = (a[0]+b[0])/2-dz/l*(r.HW+12), (a[1]+b[1])/2+dx/l*(r.HW+12)
		c.H = math.Atan2(dx, -dz)
		c.Handbrake, c.Gear, c.Clutch = false, 2, 0
		gm.st.Temp = 85
		for i := 0; i < 60*3; i++ {
			c.Throttle, c.Clutch = 1, 0
			gm.engineTick(1.0/60, false)
			gm.physStep(1.0 / 60)
		}
		return c.V
	}
	dry, wet := run(0), run(1)
	if wet > dry*0.75 {
		t.Fatalf("по воде едет почти как посуху: %.1f против %.1f м/с", wet, dry)
	}
	gm := builtGame(t)
	snowNow = 0
	grip := gm.traction(true)
	snowNow = 1
	if gm.traction(true) > grip*0.7 {
		t.Fatal("на снегу шины держат как на сухом")
	}
}

func TestWeatherComesAndGoes(t *testing.T) {
	defer resetWeatherNow()
	gm := builtGame(t)
	s := gm.st
	gm.startWeather(wxFlood)
	peak := 0.0
	for i := 0; i < 60*60*20 && s.Wx != wxClear; i++ { // до 20 игровых часов
		gm.weatherTick(1)
		peak = math.Max(peak, s.Flood)
	}
	if peak < 0.99 || s.Wx != wxClear || s.Flood != 0 {
		t.Fatalf("наводнение не пришло и не ушло: пик %.2f, сейчас %d/%.2f", peak, s.Wx, s.Flood)
	}
	// снег — в мороз (погода по месяцу, climate.go): декабрь
	t.Setenv("GARAGE_MONTH", "12")
	s.Month, s.Snow = 12, 0
	gm.startWeather(wxSnow)
	for i := 0; i < 60*3 && s.Snow < 0.99; i++ { // до 3 игровых часов: даже слабый снег заметёт за два
		gm.weatherTick(1)
	}
	if s.Snow < 0.99 || s.Wx != wxSnow {
		t.Fatalf("снег не выпал: %.2f (погода %d)", s.Snow, s.Wx)
	}
}

func TestSerbianCars(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for _, m := range serbianMarket {
		cd := makeModel(rng, m, true, 1)
		if cd.Model != m.model || cd.Body != m.body {
			t.Fatalf("«%s»: модель %q кузов %q", m.name, cd.Model, cd.Body)
		}
	}
	if !fourDoor("hatch5") || fourDoor("hatch") {
		t.Fatal("у «Стоядина» четыре двери, у «Юго» — две")
	}
	gm := builtGame(t)
	s := gm.st
	s.Body, s.Model = "hatch", "yugo"
	s.TrunkOpen = 1
	if _, h, _, ok := gm.trunkSpace(); !ok || h.Y < 0.15 {
		t.Fatal("в багажник «Юго» ничего не положить")
	}
	// на дорогах ездят «Заставы» и «Пассаты»
	seen := map[string]bool{}
	for k := 0; k < 20; k++ {
		for _, tc := range newTraffic(gm.world) {
			seen[tc.CD.Model] = true
			seen[tc.CD.Body] = true
		}
	}
	for _, want := range []string{"yugo", "z101", "passat", "wagon"} {
		if !seen[want] {
			t.Errorf("в потоке не встречается %q", want)
		}
	}
}

func TestOldSavesMoveOutOfWater(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	// канистра на верстаке — на своём месте, её трогать нельзя
	G := gm.world.G
	s.Items["can_fuel"] = &Item{P: V3{G.X + 1.8, 1.05, G.Z - 4.53}}
	before := s.Items["can_fuel"].P
	s.Items["wheel_rl"] = &Item{P: V3{G.X - 1.9, 1.31, G.Z + 5.0}} // на полке у южной стены
	shelf := s.Items["wheel_rl"].P
	r := gm.world.Rivers[1]
	a, b := r.Pts[5], r.Pts[6]
	car := NewCarData()
	car.CarX, car.CarZ = (a[0]+b[0])/2, (a[1]+b[1])/2
	s.Owned = append(s.Owned, car)
	if gm.relocateFromWater() == 0 || gm.world.carSpotBlocked(car.CarX, car.CarZ, car.CarH) {
		t.Fatal("машина из старого сохранения осталась в реке")
	}
	if s.Items["can_fuel"].P != before {
		t.Fatalf("канистру сдвинули с верстака: %v → %v", before, s.Items["can_fuel"].P)
	}
	if s.Items["wheel_rl"].P != shelf {
		t.Fatalf("колесо сняли с полки: %v → %v", shelf, s.Items["wheel_rl"].P)
	}
}
