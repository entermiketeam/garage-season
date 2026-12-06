package main

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Фары и решётка радиатора — съёмные детали; снятая деталь выглядит как на машине;
// кузов зачищается болгаркой прямо на машине.

var frontIDs = []string{"grille", "headlight_l", "headlight_r"}

func TestFrontPartsRemovable(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	if req := PartByID["c_badge"].Req; len(req) != 1 || req[0] != "grille" {
		t.Fatalf("свой шильдик должен вешаться на решётку: %v", req)
	}
	for _, id := range frontIDs {
		d := PartByID[id]
		if d == nil || d.View != ViewCar || d.Bolts == 0 {
			t.Fatalf("«%s» — не съёмная деталь кузова", id)
		}
		if !s.Tight(id) {
			t.Fatalf("на собранной машине «%s» не затянута", id)
		}
		gm.tryRemove(id)
		if gm.held == id || !s.In(id) {
			t.Fatalf("«%s» снялась с затянутыми болтами", id)
		}
		for i := range s.P[id].Bolts {
			s.P[id].Bolts[i] = 0
		}
		gm.tryRemove(id)
		if gm.held != id || s.In(id) {
			t.Fatalf("«%s» не снимается", id)
		}
		gm.held = ""
	}
}

func TestHeadlightBoughtAndBroken(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Money = 1e6
	// заводская фара бьётся вмятиной передка (как раньше)
	s.Dent[0], s.Dent[2] = 0.6, 0.6
	if lightState(&s.CarData, 1, false, 0) != lightBroken {
		t.Fatal("заводская фара не бьётся вмятиной")
	}
	// новая из магазина вмятину не помнит
	id := "headlight_l"
	s.Remove(id)
	s.P[id].Missing = true
	bought := false
	for _, it := range gm.storeItems() {
		if strings.HasPrefix(it.Label, PartByID[id].Name+" · ") && it.Action != nil {
			it.Action()
			bought = true
		}
	}
	if !bought {
		t.Fatal("фары нет в магазине")
	}
	ps := s.P[id]
	if ps.Missing || !ps.Fresh || ps.Cond != 1 {
		t.Fatalf("купленная фара: %+v", *ps)
	}
	s.Install(id)
	if lightState(&s.CarData, 1, false, 0) != lightOK {
		t.Fatal("новая фара на мятом передке не светит")
	}
	// бьётся от ударов: сильнее — на стороне удара
	s.Dent = [4]float64{}
	gm.inCar = true
	gm.crash(5, 0) // слабый удар: детали не отлетают
	l, r := s.P["headlight_l"].Cond, s.P["headlight_r"].Cond
	if !(l < r && r < 1) {
		t.Fatalf("фары от удара: левая %.2f, правая %.2f", l, r)
	}
	for i := 0; i < 4; i++ {
		gm.crash(5, 0)
	}
	if s.P[id].Cond >= 0.1 || lightState(&s.CarData, 1, false, 0) != lightBroken {
		t.Fatalf("после пяти ударов фара цела: %.2f", s.P[id].Cond)
	}
	ps.Cond = 0.2
	if lightState(&s.CarData, 1, false, 0) != lightCracked {
		t.Fatal("фара 20% — не треснула")
	}
}

func TestFrontPartsMigrated(t *testing.T) {
	// старое сохранение: фары и решётка были частью кузова — у собранной машины они на месте
	gm := builtGame(t)
	s := gm.st
	rng := rand.New(rand.NewSource(5))
	s.Wreck = &RiverWreck{Woody: makePinewood(rng, woodyName, 0), Cop: makeFullCar("hatch5", [3]uint8{232, 232, 226})}
	stripped := NewCarData() // старая, целиком разобранная машина
	cars := []*CarData{&s.CarData, s.Wreck.Woody, s.Wreck.Cop, stripped}
	for _, c := range cars[:3] {
		for _, id := range frontIDs {
			delete(c.P, id)
		}
	}
	for _, id := range frontIDs {
		delete(stripped.P, id)
	}
	s.Owned = append(s.Owned, stripped)
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back State
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back.fixup()
	for i, c := range []*CarData{&back.CarData, back.Wreck.Woody, back.Wreck.Cop} {
		for _, id := range frontIDs {
			if !c.Tight(id) {
				t.Fatalf("машина %d: «%s» не поставлена при загрузке", i, id)
			}
		}
	}
	for _, id := range frontIDs {
		ps := back.Owned[len(back.Owned)-1].P[id]
		if ps.In || !ps.Missing {
			t.Fatalf("разобранная машина: «%s» не в магазине: %+v", id, *ps)
		}
	}
	// новая машина — без этого: фары и решётка есть
	if c := NewCarData(); c.P["grille"].Missing || c.P["headlight_l"].Missing {
		t.Fatal("у новой машины нет фар или решётки")
	}
}

func TestFrontPartsDrawEveryModel(t *testing.T) {
	defer func() { rec = nil }()
	type mb struct{ model, body string }
	var all []mb
	for _, b := range []string{"sedan", "sedan4", "hatch", "hatch5", "wagon", "pickup", "van", "bus", "muscle"} {
		all = append(all, mb{"", b})
	}
	all = append(all, mb{"yugo", "hatch"}, mb{"z101", "hatch5"}, mb{"passat", "sedan4"}, mb{"passat", "wagon"},
		mb{pinewoodModel, "wagon"}, mb{"n150", "pickup"}, mb{"condor", "pickup"})
	for _, c := range all {
		cd := makeFullCar(c.body, [3]uint8{170, 30, 30})
		cd.Model, cd.Simple = c.model, false
		name := c.model + "/" + c.body
		rec = &meshBuf{}
		drawBody(cd)
		full := len(rec.col)
		for _, id := range frontIDs {
			d := PartByID[id]
			rec = &meshBuf{}
			drawPartFor(cd, d, d.Col, 1)
			if len(rec.col) == 0 {
				t.Fatalf("%s: «%s» не рисуется", name, id)
			}
			for _, p := range rec.p {
				if p.Z < 1.85 || p.Z > 2.35 {
					t.Fatalf("%s: «%s» не на морде: %v", name, id, p)
				}
				if (id == "headlight_l" && p.X < 0) || (id == "headlight_r" && p.X > 0) {
					t.Fatalf("%s: «%s» не на своей стороне: %v", name, id, p)
				}
			}
			// снятая фара — на кузове пустое гнездо
			cd.Remove(id)
			rec = &meshBuf{}
			drawBody(cd)
			if id != "grille" && len(rec.col) <= full {
				t.Fatalf("%s: без «%s» нет гнезда", name, id)
			}
			cd.Install(id)
		}
	}
}

func TestLooseFenderKeepsLook(t *testing.T) {
	// снятое крыло красной машины — красное (раньше становилось зелёным)
	defer func() { rec = nil }()
	gm := builtGame(t)
	s := gm.st
	s.Color, s.Rust, s.TwoTone = [3]uint8{200, 20, 20}, 0, false
	s.P["fender_fl"].Cond = 1
	s.Remove("fender_fl")
	rec = &meshBuf{}
	gm.drawItemFor(&s.CarData, "fender_fl", false)
	red, green := 0, 0
	for _, c := range rec.col {
		switch {
		case int(c.R) > int(c.G)+60:
			red++
		case int(c.G) > int(c.R)+30:
			green++
		}
	}
	if red == 0 || green > 0 {
		t.Fatalf("снятое крыло красной машины: красных треугольников %d, зелёных %d", red, green)
	}
}

// aimCar — встать в точку eye и смотреть на tg (координаты машины).
func aimCar(gm *Game, eye, tg V3) {
	cp := gm.car.Pose()
	e, p := cp.ToWorld(eye), cp.ToWorld(tg)
	gm.px, gm.pz, gm.py = e.X, e.Z, 0
	gm.eye = e.Y - gm.world.groundY(e.X, e.Z) - gm.swim.Off
	dx, dy, dz := p.X-e.X, p.Y-e.Y, p.Z-e.Z
	gm.yaw = math.Atan2(dx, -dz)
	gm.pitch = math.Atan2(dy, math.Hypot(dx, dz))
	gm.target = gm.raycast()
}

// surfPoint — точка (u, v) стороны в координатах машины.
func surfPoint(sf sandSurf, u, v float64) V3 {
	return sf.f.C.Add(sf.f.R.Mul((u - 0.5) * sf.f.Sz.X)).Add(sf.f.U.Mul((v - 0.5) * sf.f.Sz.Y))
}

// sandOnCar — пройти болгаркой всю сторону key (или деталь на машине), снимая детали, которые
// заслоняют кузов. Возвращает, что пришлось снять.
func sandOnCar(t *testing.T, gm *Game, key string) []string {
	t.Helper()
	cd := &gm.st.CarData
	sf, ok := surfFor(cd, key)
	if !ok {
		t.Fatalf("нет стороны «%s»", key)
	}
	var removed []string
	done := func() bool {
		if PartByID[key] != nil {
			return cd.P[key].Bare
		}
		return cd.zoneDone(key)
	}
	for j := 0; j < sf.ny && !done(); j++ {
		for i := 0; i < sf.nx && !done(); i++ {
			u, v := sf.cellAt(i, j)
			if !sf.metal(u, v) {
				continue
			}
			p := surfPoint(sf, u, v)
			eye := p.Add(sf.f.N.Mul(0.7)).Add(V3{0, 0.3, 0})
			for try := 0; try < 4; try++ {
				aimCar(gm, eye, p)
				h, ok := gm.carSandHit()
				if !ok || h.block == "" {
					break
				}
				removed = append(removed, h.block)
				cd.Remove(h.block) // заслоняет — снять ключом
			}
			gm.carSandTick(0.05)
		}
	}
	if !done() {
		var cov float64
		if z := cd.Zones[key]; z != nil {
			cov = sf.coverage(z.Sand)
		}
		t.Fatalf("«%s» не зачистилась на машине: %.0f%%", key, cov*100)
	}
	return removed
}

func sandingGame(t *testing.T) *Game {
	gm := builtGame(t)
	s := gm.st
	s.Rust = 0.8
	s.Hand, s.Disc = "grinder", 1
	debugLMB = true
	t.Cleanup(func() { debugLMB = false })
	return gm
}

func TestBodySandWholeCar(t *testing.T) {
	gm := sandingGame(t)
	s := gm.st
	cd := &s.CarData
	// крыло и капот — прямо на машине
	for _, id := range []string{"fender_fl", "hood"} {
		sandOnCar(t, gm, id)
		if ps := s.P[id]; !ps.Bare || ps.Cond != 1 || partRust(cd, PartByID[id]) != 0 {
			t.Fatalf("«%s» после зачистки на машине: %+v", id, *ps)
		}
	}
	// бок: наполовину — карта зачистки, целиком — металл
	aimCar(gm, V3{1.5, 1.5, 0.2}, V3{0.81, 0.5, 0.2})
	h, ok := gm.carSandHit()
	if !ok || h.s.key != "left" || h.part != "" || h.block != "" {
		t.Fatalf("болгарка у левой двери не видит борт: ok=%v %+v", ok, h)
	}
	if !gm.carSandTick(0.05) || cd.Zones["left"] == nil || h.s.coverage(cd.Zones["left"].Sand) <= 0 {
		t.Fatal("ЛКМ по борту не зачищает")
	}
	if dirt := s.Dirt; dirt <= 0 {
		t.Fatal("от зачистки не пачкаешься")
	}
	if len(sandOnCar(t, gm, "left")) != 0 {
		t.Fatal("левому борту что-то мешало")
	}
	if z := cd.Zones["left"]; !z.Bare || z.Sand != nil {
		t.Fatalf("левый борт после зачистки: %+v", *z)
	}
	// покрасили только одну сторону — ржавчина у машины осталась
	if s.paintBare() || !cd.Zones["left"].Fresh || s.Rust != 0.8 || s.bodyRestored() {
		t.Fatal("одна покрашенная сторона убрала всю ржавчину")
	}
	if !s.P["hood"].Fresh || s.P["hood"].Bare {
		t.Fatal("зачищенный капот не покрасился вместе с машиной")
	}
	// уже покрашенную сторону больше не шлифуют
	aimCar(gm, V3{1.5, 1.5, 0.2}, V3{0.81, 0.5, 0.2})
	if h, _ := gm.carSandHit(); gm.sandStatus(h) == "" || gm.carSandTick(0.05) {
		t.Fatal("покрашенная после зачистки сторона снова шлифуется")
	}
	// остальные стороны; спереди и сзади мешают бамперы — их снимают
	var removed []string
	for _, k := range bodyZones(cd) {
		if k != "left" {
			removed = append(removed, sandOnCar(t, gm, k)...)
		}
	}
	got := strings.Join(removed, ",")
	if !strings.Contains(got, "bumper_f") || !strings.Contains(got, "bumper_r") {
		t.Fatalf("бамперы не заслоняли панели: сняли %q", got)
	}
	// весь кузов — металл: покрасили — ржавчины нет
	if !s.paintBare() || s.Rust != 0 || len(cd.Zones) != 0 {
		t.Fatalf("весь кузов зачищен и покрашен, а ржавчина %.2f, стороны %v", s.Rust, cd.Zones)
	}
	if partRust(cd, PartByID["fender_fl"]) != 0 || partRust(cd, PartByID["hood"]) != 0 {
		t.Fatal("зачищенные детали заржавели")
	}
	// незачищенные детали (правое крыло, бамперы) — такие же ржавые: их чистят отдельно
	for _, id := range []string{"fender_fr", "bumper_f"} {
		if partRust(cd, PartByID[id]) < 0.6 || paintRust(cd, PartByID[id]) < 0.79 {
			t.Fatalf("незачищенная «%s» стала чистой: %.2f", id, partRust(cd, PartByID[id]))
		}
	}
	// и, сняв правое крыло, его можно зачистить в тисках — тогда и оно чистое
	clampAndSand(t, gm, "fender_fr")
	s.Install("fender_fr")
	s.paintBare()
	if partRust(cd, PartByID["fender_fr"]) != 0 {
		t.Fatal("правое крыло после тисков и покраски ржавое")
	}
	// «состарили» кузов — стороны снова ржавые
	cd.zone("left").Fresh = true
	s.ageParts()
	if cd.Zones != nil {
		t.Fatal("«состарить кузов» не тронул зачищенные стороны")
	}
}

func TestBodySandRefusals(t *testing.T) {
	gm := sandingGame(t)
	s := gm.st
	cd := &s.CarData
	eye, door := V3{1.5, 1.5, 0.2}, V3{0.81, 0.5, 0.2}
	tick := func() bool {
		aimCar(gm, eye, door)
		return gm.carSandTick(0.05)
	}
	// отрезной круг
	s.Disc = 0
	if tick() || cd.Zones["left"] != nil {
		t.Fatal("отрезной круг шлифует кузов")
	}
	if gm.sandAim == nil {
		t.Fatal("с отрезным кругом нет подсказки")
	}
	s.Disc = 1
	// не ржавый кузов
	s.Rust = 0
	if tick() || cd.Zones["left"] != nil {
		t.Fatal("шлифуется кузов без ржавчины")
	}
	s.Rust = 0.8
	// открытая дверь — в стороне
	s.DoorL = 0.6
	aimCar(gm, eye, door)
	if h, ok := gm.carSandHit(); ok && h.s.key == "left" {
		t.Fatal("шлифуется открытая дверь")
	}
	s.DoorL = 0
	// в машине — нет
	gm.inCar = true
	if tick() {
		t.Fatal("шлифуется из машины")
	}
	gm.inCar = false
	// бампер заслоняет переднюю панель: подсказка, но не шлифуется
	sf, _ := surfFor(cd, "front")
	p := surfPoint(sf, 0.2, 0.5) // за бампером
	aimCar(gm, p.Add(V3{0, 0.3, 0.7}), p)
	h, ok := gm.carSandHit()
	if !ok || h.block != "bumper_f" {
		t.Fatalf("бампер не заслоняет панель: ok=%v block=%q", ok, h.block)
	}
	if gm.carSandTick(0.05) || cd.Zones["front"] != nil {
		t.Fatal("панель шлифуется сквозь бампер")
	}
	// подсказка вместо «положи болгарку на полку»
	if gm.sandAim == nil {
		t.Fatal("нет подсказки про бампер")
	}
}

func TestBodySandSkipsWood(t *testing.T) {
	// дерево не ржавеет: на досках «Пайнвуда» и плёнке «Торвала» шлифовать нечего, борт
	// зачищается целиком по металлу вокруг
	for _, c := range []struct {
		model, body string
		eye, wood   V3
	}{
		{pinewoodModel, "wagon", V3{1.5, 1.5, 0.3}, V3{0.81, 0.6, 0.2}},
		{"n150", "pickup", V3{1.5, 1.5, -1.5}, V3{0.81, 0.75, -1.6}},
	} {
		gm := sandingGame(t)
		s := gm.st
		s.Model, s.Body = c.model, c.body
		cd := &s.CarData
		sf, _ := surfFor(cd, "left")
		wood := 0
		for j := 0; j < sf.ny; j++ {
			for i := 0; i < sf.nx; i++ {
				if u, v := sf.cellAt(i, j); sf.wood != nil && sf.wood(u, v) {
					wood++
					if sf.metal(u, v) {
						t.Fatalf("%s: дерево считается металлом", c.model)
					}
				}
			}
		}
		if wood == 0 {
			t.Fatalf("%s: на борту нет дерева", c.model)
		}
		aimCar(gm, c.eye, c.wood)
		h, ok := gm.carSandHit()
		if !ok || !h.wood || h.s.key != "left" {
			t.Fatalf("%s: круг не упирается в дерево: ok=%v %+v", c.model, ok, h)
		}
		if gm.carSandTick(0.05) || cd.Zones["left"] != nil {
			t.Fatalf("%s: дерево шлифуется", c.model)
		}
		sandOnCar(t, gm, "left")
	}
	// дерево на пятой двери «Пайнвуда»
	cd := makeFullCar("wagon", [3]uint8{1, 2, 3})
	cd.Model = pinewoodModel
	if sf, _ := surfFor(cd, "rear"); sf.wood == nil || !sf.wood(0.5, 0.8) || sf.metal(0.5, 0.8) {
		t.Fatal("дерево пятой двери «Пайнвуда» шлифуется")
	}
}

func TestBodyZoneOf(t *testing.T) {
	cd := makeFullCar("sedan", [3]uint8{60, 110, 160})
	for _, c := range []struct {
		min, max V3
		want     string
	}{
		{V3{-0.78, 0.22, 2.0}, V3{0.78, 0.45, 2.04}, "front"},
		{V3{0.78, 0.25, -1.0}, V3{0.81, 0.85, 0.7}, "left"},
		{V3{-0.81, 0.25, -1.0}, V3{-0.78, 0.85, 0.7}, "right"},
		{V3{-0.78, 0.22, -2.04}, V3{0.78, 0.85, -2.0}, "rear"},
		{V3{-0.72, 1.28, -0.97}, V3{0.72, 1.32, 0.27}, "roof"},
		{V3{-0.78, 0.84, -2.0}, V3{0.78, 0.88, -1.15}, "deck"},
		{V3{-0.78, 0.25, 0.73}, V3{0.78, 0.85, 0.77}, ""}, // моторный щит — внутри
	} {
		if got := bodyZoneOf(cd, c.min, c.max); got != c.want {
			t.Errorf("панель %v–%v: %q, а надо %q", c.min, c.max, got, c.want)
		}
	}
	// у фургона нет крыши (не достать) и крышки багажника
	van := makeFullCar("van", [3]uint8{1, 2, 3})
	if z := strings.Join(bodyZones(van), ","); strings.Contains(z, "roof") || strings.Contains(z, "deck") {
		t.Fatalf("стороны фургона: %s", z)
	}
	for _, b := range []string{"sedan", "sedan4", "hatch", "hatch5", "wagon", "pickup", "van", "bus", "muscle"} {
		c := makeFullCar(b, [3]uint8{1, 2, 3})
		for _, k := range bodyZones(c) {
			sf, ok := surfFor(c, k)
			if !ok || sf.coverage(make([]byte, sf.nx*sf.ny)) != 0 {
				t.Fatalf("%s: сторона «%s» без металла", b, k)
			}
		}
	}
}

func TestSandPatchesDrawn(t *testing.T) {
	// зачищенные места видны на борту: голый металл поверх краски
	defer func() { rec = nil }()
	cd := makeFullCar("sedan", [3]uint8{170, 30, 30})
	cd.Simple, cd.Rust = false, 0.8
	steel := shade(bareCol, 1.05)
	count := func() (l, r int) {
		rec = &meshBuf{}
		drawBody(cd)
		for i, c := range rec.col {
			if c != steel {
				continue
			}
			if x := rec.p[3*i].X; x > 0.8 {
				l++
			} else if x < -0.8 {
				r++
			}
		}
		return
	}
	if l, r := count(); l != 0 || r != 0 {
		t.Fatalf("пятна металла на нешлифованном кузове: %d/%d", l, r)
	}
	sf, _ := surfFor(cd, "left")
	z := cd.zone("left")
	z.Sand = make([]byte, sf.nx*sf.ny)
	for i := range z.Sand {
		z.Sand[i] = 1
	}
	if l, r := count(); l == 0 || r != 0 {
		t.Fatalf("пятна металла: слева %d, справа %d", l, r)
	}
}

func TestBodySandNetSync(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.net = &Net{pending: map[string]time.Time{}, base: copyCar(&s.CarData), baseMoney: s.Money}
	z := s.zone("left")
	z.Sand = []byte{1, 0, 1, 1}
	send := func() *netEdit {
		e := gm.netDiff()
		if e == nil {
			t.Fatal("правка гостя не ушла")
		}
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		var out netEdit
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}
	e := send()
	if e.Zones["left"] == nil || !bytes.Equal(e.Zones["left"].Sand, z.Sand) {
		t.Fatalf("зачистка борта не ушла хозяину: %+v", e.Zones)
	}
	host := builtGame(t)
	host.netApplyEdit(&peer{name: "Гость"}, e)
	if !sameZone(host.st.Zones["left"], z) {
		t.Fatal("хозяин не увидел зачистку гостя")
	}
	// гость покрасил — сторона ушла
	s.Zones = nil
	e = send()
	if v, ok := e.Zones["left"]; !ok || v != nil {
		t.Fatalf("покраска стороны не ушла: %+v", e.Zones)
	}
	host.netApplyEdit(&peer{name: "Гость"}, e)
	if host.st.Zones["left"] != nil {
		t.Fatal("у хозяина сторона осталась зачищенной")
	}
	if sameZone(&BodyZone{Sand: []byte{1}}, &BodyZone{Sand: []byte{0}}) || !sameZone(nil, nil) || sameZone(nil, &BodyZone{}) {
		t.Fatal("sameZone")
	}
}
