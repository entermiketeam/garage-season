package main

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

// Тесты новых вещей: полиция, вода, «Торвал N 150», подробные модели, установка деталей, городок.

// ---------- полиция ----------

func TestPoliceChaseAndFine(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.inCar = true
	gm.cops = newCops(gm.world)
	c := gm.cops[0]
	// летим мимо патрульной на 144 км/ч по кольцевой
	gm.car.X, gm.car.Z, gm.car.H, gm.car.V = c.X+4, c.Z, c.H, 40
	gm.copTick(1.0 / 60)
	if gm.wanted == 0 || c.Mode != copChase {
		t.Fatalf("превышение на глазах у полиции не заметили: розыск %d, режим %d", gm.wanted, c.Mode)
	}
	if gm.wantFine <= 0 || len(gm.wantWhy) == 0 {
		t.Fatalf("нет штрафа или причины: %d %v", gm.wantFine, gm.wantWhy)
	}
	// останавливаемся рядом с полицией — через пару секунд штраф
	money := s.Money
	gm.car.V = 0
	for i := 0; i < 60*4 && gm.wanted > 0; i++ {
		gm.car.X, gm.car.Z = c.X+5, c.Z
		gm.copTick(1.0 / 60)
	}
	if gm.wanted != 0 {
		t.Fatal("остановился рядом с полицией, а штрафа нет")
	}
	if s.Money >= money {
		t.Fatalf("штраф не списан: было %d, стало %d", money, s.Money)
	}
	if c.Mode == copChase {
		t.Fatal("после штрафа полиция всё ещё в погоне")
	}
}

func TestPoliceEscapeAndNoWitness(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.inCar = true
	gm.cops = newCops(gm.world)
	// нарушение вдали от полиции — никто не видел
	gm.car.X, gm.car.Z = 1900, 1900
	gm.offense("тест", 50)
	if gm.wanted != 0 {
		t.Fatal("погоня без свидетелей")
	}
	gm.addWanted("тест", 50)
	money := s.Money
	far := V3{1900, 0, 1900}
	for i := 0; i < 60*15 && gm.wanted > 0; i++ {
		gm.chaseTick(1.0/60, far, V3{30, 0, 0})
	}
	if gm.wanted != 0 {
		t.Fatal("не удалось оторваться от полиции, уехав за 2 км")
	}
	if s.Money != money {
		t.Fatal("оторвался, а деньги списали")
	}
}

func TestCopDrivesTowardTarget(t *testing.T) {
	gm := builtGame(t)
	gm.cops = newCops(gm.world)
	c := gm.cops[0]
	c.Mode = copChase
	target := V3{c.X + 80, 0, c.Z}
	d0 := math.Hypot(target.X-c.X, target.Z-c.Z)
	for i := 0; i < 60*6; i++ {
		gm.copDrive(c, target, copMaxV, 1.0/60)
	}
	if d := math.Hypot(target.X-c.X, target.Z-c.Z); d > d0*0.6 {
		t.Fatalf("полицейская машина не едет к цели: было %.0f м, стало %.0f м", d0, d)
	}
}

// ---------- вода ----------

// deepRiverPoint — точка на середине реки, где глубоко и нет моста.
func deepRiverPoint(t *testing.T, w *World) V3 {
	for _, r := range w.Rivers {
		for j := 0; j+1 < len(r.Pts); j++ {
			for k := 1; k < 10; k++ {
				f := float64(k) / 10
				x := r.Pts[j][0] + (r.Pts[j+1][0]-r.Pts[j][0])*f
				z := r.Pts[j][1] + (r.Pts[j+1][1]-r.Pts[j][1])*f
				if math.Hypot(x, z) < 900 && w.waterBedAt(x, z) > 2.5 && !w.onBridgeSpan(x, z) {
					return V3{x, 0, z}
				}
			}
		}
	}
	t.Fatal("в реке нет глубокого места")
	return V3{}
}

func TestCarSinksAndDriverDrowns(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	p := deepRiverPoint(t, gm.world)
	gm.inCar = true
	c := &gm.car
	c.X, c.Z = p.X, p.Z
	c.Running, c.RPM, c.Ignition = true, 900, true
	pist := s.P["piston1"].Cond
	for i := 0; i < 60*6; i++ {
		gm.waterTick(1.0 / 60)
	}
	if !gm.wet.In || !gm.floating() && c.Y > -gm.wet.Depth+0.1 {
		t.Fatalf("машина не в воде: in=%v y=%.2f", gm.wet.In, c.Y)
	}
	if c.Running || !gm.wet.Hydro || s.P["piston1"].Cond >= pist {
		t.Fatal("мотор под водой не заглох от гидроудара")
	}
	for i := 0; i < 60*40 && !gm.dead; i++ {
		gm.waterTick(1.0 / 60)
	}
	if !gm.dead {
		t.Fatal("водитель просидел под водой 40 с и не утонул")
	}
	if !gm.wet.Sunk || c.Y > -gm.wet.Depth+0.05 {
		t.Fatalf("машина не легла на дно: y=%.2f глубина %.2f", c.Y, gm.wet.Depth)
	}
}

func TestSwimOutAndDiveTow(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	p := deepRiverPoint(t, gm.world)
	gm.inCar = true
	gm.car.X, gm.car.Z = p.X, p.Z
	for i := 0; i < 60*3; i++ {
		gm.waterTick(1.0 / 60)
	}
	gm.swimOut()
	if gm.inCar || !gm.swim.On || !gm.swim.FromCar {
		t.Fatalf("из машины не выбрался в воду: в машине=%v плывёт=%v", gm.inCar, gm.swim.On)
	}
	swimToShore(t, gm)
	if gm.dead || gm.world.waterBedAt(gm.px, gm.pz) > 0 || gm.swim.FromCar {
		t.Fatalf("не доплыл до берега: утонул=%v глубина %.2f", gm.dead, gm.world.waterBedAt(gm.px, gm.pz))
	}
	s.Money = 1000
	if !gm.diveTow() || s.Money != 1000-divePrice {
		t.Fatalf("эвакуатор с водолазом: деньги %d", s.Money)
	}
	if gm.wet.In || gm.world.waterBedAt(gm.car.X, gm.car.Z) > 0 {
		t.Fatal("машину не вытащили из воды")
	}
	s.Money = 10
	gm.car.X, gm.car.Z = p.X, p.Z
	gm.waterTick(1.0 / 60)
	if gm.diveTow() {
		t.Fatal("водолаз приехал без денег")
	}
}

func TestBridgeRailsButBanksOpen(t *testing.T) {
	w := NewWorld()
	if len(w.Spans) == 0 {
		t.Skip("мостов нет")
	}
	sp := w.Spans[0]
	dx, dz := sp.B[0]-sp.A[0], sp.B[1]-sp.A[1]
	l := math.Hypot(dx, dz)
	mx, mz := (sp.A[0]+sp.B[0])/2, (sp.A[1]+sp.B[1])/2
	x, z := mx-dz/l*(sp.HW+0.6), mz+dx/l*(sp.HW+0.6)
	if w.riverEdge(x, z) < 0.85 && !w.bridgeRails(&x, &z, 0.85) {
		t.Fatal("с моста можно съехать в реку — перил нет")
	}
	// у берега вдали от мостов — въехать можно (новая вода)
	p := deepRiverPoint(t, w)
	bx, bz := p.X, p.Z
	if w.bridgeRails(&bx, &bz, 0.85) {
		t.Fatal("вдали от моста машину не пускает в воду")
	}
}

// ---------- «Торвал N 150» ----------

func TestN150AlwaysWrecked(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 30; i++ {
		cd := makeN150(rng, "Торвал", 500)
		if cd.Model != "n150" || cd.Body != "pickup" || !longBed(cd) {
			t.Fatalf("не тот кузов: %s %s", cd.Body, cd.Model)
		}
		if cd.Rust < 0.75 || cd.Grime < 0.55 {
			t.Fatalf("«Торвал» не убитый: ржавчина %.2f, грязь %.2f", cd.Rust, cd.Grime)
		}
		maxDent := 0.0
		for _, d := range cd.Dent {
			maxDent = math.Max(maxDent, d)
		}
		if maxDent < 0.3 {
			t.Fatalf("без вмятин: %v", cd.Dent)
		}
		for id, ps := range cd.P {
			if ps.In && ps.Cond > 0.41 {
				t.Fatalf("деталь %s в хорошем состоянии: %.2f", id, ps.Cond)
			}
		}
	}
	gm := builtGame(t)
	gm.st.N150Seen = false
	gm.ensureN150()
	found := false
	for _, c := range gm.st.Market {
		if longBed(c) {
			found = true
			if c.Rust < 0.75 {
				t.Fatal("на рынке «Торвал» не ржавый")
			}
		}
	}
	if !found {
		t.Fatal("«Торвал» не привезли на рынок")
	}
	n := len(gm.st.Market)
	gm.ensureN150()
	if len(gm.st.Market) != n {
		t.Fatal("«Торвал» привезли второй раз")
	}
}

func TestN150LongBedGeometry(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Body, s.Model = "pickup", "n150"
	if rearZ(&s.CarData) > -2.5 || cabBackZ(&s.CarData) < -0.6 {
		t.Fatalf("кузов не длинный: корма %.2f, кабина %.2f", rearZ(&s.CarData), cabBackZ(&s.CarData))
	}
	c, h, _, ok := gm.trunkSpace()
	if !ok || c.Z+h.Z > cabBackZ(&s.CarData) || c.Z-h.Z < n150Rear {
		t.Fatalf("грузовой отсек вне кузова: %v ± %v", c, h)
	}
	if hp := gm.car.Pose().ToLocal(gm.hitchPoint()); hp.Z > n150Rear {
		t.Fatalf("фаркоп не на корме длинного кузова: z=%.2f", hp.Z)
	}
	// задний бампер сдвинут вместе с кормой (и болты, и место установки)
	p := dentPose(&s.CarData, PartByID["bumper_r"], gm.car.Pose())
	if l := gm.car.Pose().ToLocal(p.ToWorld(PartByID["bumper_r"].C)); l.Z > n150Rear {
		t.Fatalf("задний бампер не на корме: z=%.2f", l.Z)
	}
}

// ---------- подробные модели ----------

func TestPartModelsFitAndBudget(t *testing.T) {
	defer func() { rec = nil }()
	// детали, которые по смыслу тянутся к соседним (шланги, провода, трубы, ремень, вентилятор)
	reach := map[string]bool{"spark_wires": true, "rad_hoses": true, "wiring": true, "exhaust_pipe": true, "intake": true,
		"exhaust_mani": true, "timing_chain": true, "fan_belt": true, "pump_pulley": true, "gearbox": true, "muffler": true,
		"brake_lines": true, "fuel_line": true, "fuel_tank": true, "turbo": true, "bumper_f": true, "bumper_r": true,
		"timing_cover": true, "alternator": true, "water_pump": true, "fuel_pump": true, "radiator": true, "steering_rack": true,
		"rear_axle": true, "wbar_frame": true, "supercharger": true}
	total := 0
	for _, d := range Parts {
		if !hasHiModel(d) {
			continue
		}
		meshCache = map[any]*meshBuf{}
		rec = &meshBuf{}
		curPartWear = 0.5
		buildPart(d, d.Col, 1, sign(d.C.X)+0.0001)
		m := rec
		rec = nil
		n := len(m.col)
		if n == 0 {
			t.Errorf("%s: модель пустая", d.ID)
			continue
		}
		if n > 5000 {
			t.Errorf("%s: слишком тяжёлая модель — %d треугольников", d.ID, n)
		}
		if !d.Optional {
			total += n
		}
		h := d.S.Half()
		for i, p := range m.p {
			nn := m.n[i]
			if math.IsNaN(p.X + p.Y + p.Z + nn.X + nn.Y + nn.Z) {
				t.Fatalf("%s: NaN в модели", d.ID)
			}
			if m.code[i/3] < 0 { // гладкая геометрия: нормаль единичная
				if l := nn.Len(); l < 0.9 || l > 1.1 {
					t.Fatalf("%s: нормаль длины %.2f", d.ID, l)
				}
			}
			if !reach[d.ID] && (math.Abs(p.X) > h.X+0.06 || math.Abs(p.Y) > h.Y+0.06 || math.Abs(p.Z) > h.Z+0.06) {
				t.Fatalf("%s: модель вылезает за своё место: %v (габарит %v)", d.ID, p, h)
			}
		}
	}
	if total > 70000 {
		t.Errorf("полная машина — %d треугольников, это слишком тяжело", total)
	}
}

func TestInstallSlideAnimation(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Remove("alternator")
	gm.held = "alternator"
	gm.tryInstall()
	if !s.In("alternator") {
		t.Fatal("генератор не встал")
	}
	d := PartByID["alternator"]
	p, _ := gm.partPose(d)
	q := gm.installSlide(d, p)
	if q.P.Sub(p.P).Len() < 0.05 {
		t.Fatal("деталь появилась на месте мгновенно — нет «подвода» к креплению")
	}
	gm.installTick(1)
	if q2 := gm.installSlide(d, p); q2.P.Sub(p.P).Len() > 1e-9 {
		t.Fatal("деталь так и не села на место")
	}
}

// ---------- городок ----------

func TestTownGrid(t *testing.T) {
	w := NewWorld()
	if w.PoliceSpot == ([3]float64{}) {
		t.Fatal("нет полицейского участка")
	}
	if len(w.Streets) < 60 || len(w.Buildings) < 300 {
		t.Fatalf("город слишком пустой: улиц %d, домов %d", len(w.Streets), len(w.Buildings))
	}
	for _, s := range w.Streets {
		for k := 0.0; k <= 1; k += 0.25 {
			x, z := s[0][0]+(s[1][0]-s[0][0])*k, s[0][1]+(s[1][1]-s[0][1])*k
			if w.riverEdge(x, z) < 0 && !w.onBridgeSpan(x, z) {
				t.Fatalf("улица идёт по реке: %.0f, %.0f", x, z)
			}
		}
	}
	for _, b := range w.Buildings {
		c := V3{(b.Min.X + b.Max.X) / 2, 0, (b.Min.Z + b.Max.Z) / 2}
		if c.Dist2D(w.G) < 25 || c.Dist2D(w.House) < 15 {
			t.Fatalf("дом стоит на гараже или доме игрока: %v", c)
		}
	}
	// полицейская машина у участка — не в доме и не в воде
	sp := w.PoliceSpot
	if w.inBuilding(sp[0], sp[1], 0.5) || w.riverEdge(sp[0], sp[1]) < 2 {
		t.Fatal("полицейская машина стоит в доме или в реке")
	}
}

// ---------- перевод ----------

func TestNewMessagesTranslated(t *testing.T) {
	old := lang
	setLang("en")
	defer setLang(old)
	gm := builtGame(t)
	var all []string
	collect := func() {
		for _, m := range gm.msgs {
			all = append(all, m.Text)
		}
		gm.msgs = nil
	}
	gm.inCar = true
	gm.cops = newCops(gm.world)
	c := gm.cops[0]
	gm.car.X, gm.car.Z, gm.car.H, gm.car.V = c.X+4, c.Z, c.H, 40
	gm.copTick(1.0 / 60)
	collect()
	gm.addWanted("езда без прав", copFineNoLic)
	gm.addWanted("таран полицейской машины", copFineRam)
	gm.addWanted("ДТП", copFineCrash)
	collect()
	gm.st.Money = 10
	gm.bust()
	collect()
	gm.addWanted("ДТП", copFineCrash)
	gm.st.Money = 100000
	gm.bust()
	collect()
	gm.addWanted("ДТП", copFineCrash)
	gm.endChase()
	gm.chaseLost = 0
	collect()
	p := deepRiverPoint(t, gm.world)
	gm.car.X, gm.car.Z, gm.car.Running = p.X, p.Z, true
	for i := 0; i < 60*40 && !gm.dead; i++ {
		gm.waterTick(1.0 / 60)
		collect()
	}
	all = append(all, gm.deathReason)
	gm.swimOut()
	collect()
	gm.st.Money = 10
	gm.diveTow()
	collect()
	gm.st.Money = 1000
	gm.diveTow()
	collect()
	for _, n := range n150Market {
		all = append(all, n)
	}
	all = append(all, "Полиция потеряла тебя из виду и уехала", "Брошенный «Торвал N 150» — ржавчина насквозь", "Воздух", "гараж · заправка · рынок · свалки · полиция",
		"Стоишь перед полицией: 1.5 из 2 с", "Отрываешься: 4 из 12 с", "Остановись рядом с полицией — выпишут штраф. Или оторвись (дальше 260 м)",
		"ПОЛИЦИЯ · розыск 2/3 · штраф 230 марок", "Машина выбралась из воды", "Воздух кончается! F — выбраться из машины",
		"Машина утонула и лежит на дне. Вытащить — эвакуатор с водолазом (T), 150 марок")
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
	if len(all) < 10 || !strings.Contains(strings.Join(all, " "), "Полиция") {
		t.Fatalf("сообщений полиции не набралось: %v", all)
	}
}
