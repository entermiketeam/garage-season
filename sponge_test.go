package main

import (
	"math"
	"strings"
	"testing"
)

// spongeGame — губка в руках (взята из ведра в гараже), машина в пыли.
func spongeGame(t *testing.T) *Game {
	t.Helper()
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Washer")
	gm.washTick(0.01) // ведро с губкой появляется в гараже
	s := gm.st
	if s.Items[spongeID] == nil || s.Items[bucketID] == nil {
		t.Fatal("губки с ведром нет")
	}
	delete(s.Items, spongeID)
	gm.held = spongeID
	s.Grime = 0.8
	debugLMB = true // ЛКМ зажата
	t.Cleanup(func() { debugLMB = false })
	return gm
}

// aimWorld — глаза в точке e (мир), смотришь на p.
func aimWorld(gm *Game, e, p V3) {
	gm.px, gm.pz, gm.py = e.X, e.Z, 0
	gm.eye = e.Y - gm.world.groundY(e.X, e.Z) - gm.swim.Off
	d := p.Sub(e)
	gm.yaw = math.Atan2(d.X, -d.Z)
	gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
}

// washOnCar — пройти губкой всю сторону key машины cd (в позе pose), мочить губку по надобности.
func washOnCar(t *testing.T, gm *Game, cd *CarData, pose Pose, key string) {
	t.Helper()
	sf, ok := surfFor(cd, key)
	if !ok {
		t.Fatalf("нет стороны «%s»", key)
	}
	done := func() bool { return cd.washedZone(key) || cd.Grime == 0 }
	for j := 0; j < sf.ny && !done(); j++ {
		for i := 0; i < sf.nx && !done(); i++ {
			u, v := sf.cellAt(i, j)
			if !sf.metal(u, v) {
				continue
			}
			p := pose.ToWorld(surfPoint(sf, u, v))
			aimWorld(gm, p.Add(dirTo(pose, sf.f.N).Mul(0.7)).Add(V3{0, 0.3, 0}), p)
			if gm.st.SpongeWet <= 0 {
				gm.wetSponge()
			}
			gm.washTick(0.05)
		}
	}
	if !done() {
		var w []byte
		if cd.Washed != nil {
			w = cd.Washed[key]
		}
		t.Fatalf("«%s» не домылась: %.0f%%", key, sf.coverage(w)*100)
	}
}

func TestSpongeAndBucketInGarage(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	if s.SpongeGiven {
		t.Fatal("губка выдана до начала")
	}
	gm.washTick(0.01)
	sp, b := s.Items[spongeID], s.Items[bucketID]
	if !s.SpongeGiven || sp == nil || b == nil || !gm.spongeInBucket() || s.SpongeWet != 1 {
		t.Fatal("в гараже нет ведра с мокрой губкой")
	}
	G := gm.world.G
	if math.Abs(b.P.X-G.X) > 4.45 || math.Abs(b.P.Z-G.Z) > 5.3 || b.P.Y != bucketSize.Y/2 {
		t.Fatalf("ведро не на полу гаража: %+v", b.P.Sub(G))
	}
	for id, it := range s.Items {
		if id != spongeID && id != bucketID && !it.Car && it.P.Y < 0.45 && math.Hypot(it.P.X-b.P.X, it.P.Z-b.P.Z) < 0.45 {
			t.Fatalf("ведро стоит на «%s»", itemName(id))
		}
	}
	for _, bx := range gm.world.Boxes {
		if bx.Solid && bx.Min.Y < bucketSize.Y && math.Hypot(b.P.X-clamp(b.P.X, bx.Min.X, bx.Max.X), b.P.Z-clamp(b.P.Z, bx.Min.Z, bx.Max.Z)) < 0.15 {
			t.Fatalf("ведро в стене или стеллаже: %+v", bx)
		}
	}
	// второй раз не выдаётся
	delete(s.Items, spongeID)
	gm.washTick(0.01)
	if s.Items[spongeID] != nil {
		t.Fatal("губку выдали ещё раз")
	}
}

func TestWashCarWithSponge(t *testing.T) {
	gm := spongeGame(t)
	s := gm.st
	cd := &s.CarData
	cp := gm.car.Pose()
	glass0 := glassGrime(cd)
	// ЛКМ по левому борту — моется пятно, общая грязь та же
	aimWorld(gm, cp.ToWorld(V3{1.5, 1.5, 0.2}), cp.ToWorld(V3{0.81, 0.5, 0.2}))
	gm.washTick(0.05)
	h := gm.washAim
	if h == nil || h.key != "left" || h.cd != cd {
		t.Fatalf("губка не на левом борту: %+v", h)
	}
	if c := h.s.coverage(cd.Washed["left"]); c <= 0 || c > 0.1 {
		t.Fatalf("за одно движение помыто %.0f%%", c*100)
	}
	if s.SpongeWet >= 1 || s.Grime != 0.8 {
		t.Fatalf("вода в губке %.3f, грязь %.2f", s.SpongeWet, s.Grime)
	}
	// домыл борт
	washOnCar(t, gm, cd, cp, "left")
	if !strings.Contains(lastMsg(gm), "помыто. Чистых сторон: ") {
		t.Fatalf("сообщение: %q", lastMsg(gm))
	}
	if g := glassGrime(cd); g >= glass0 {
		t.Fatal("стёкла не чище")
	}
	// поехал на недомытой — помытое снова в пыли, но грязи меньше
	c := copyCar(cd)
	frac := c.washedFrac()
	c.flattenWash()
	if c.Washed != nil || frac <= 0 || math.Abs(c.Grime-0.8*(1-frac)) > 1e-9 {
		t.Fatalf("после поездки: грязь %.3f (помыто %.2f)", c.Grime, frac)
	}
	// толкнул машину (меньше 1 м/с) — помытое не пылится; поехал — пылится
	gm.inCar = false
	gm.car.V = 0.6
	gm.grimeTick(1.0 / 60)
	if cd.Washed == nil {
		t.Fatal("толкнул машину — помытое снова в пыли")
	}
	// вся машина: стороны, крылья, капот
	for _, k := range washKeys(cd) {
		if !cd.washedZone(k) {
			washOnCar(t, gm, cd, cp, k)
		}
	}
	if cd.Grime != 0 || cd.Washed != nil || glassGrime(cd) != 0 {
		t.Fatalf("машина не чистая: грязь %.2f", cd.Grime)
	}
	if _, ok := gm.account().Ach["wash"]; !ok {
		t.Fatal("нет достижения «Чистюля»")
	}
	// чистую мыть незачем
	aimWorld(gm, cp.ToWorld(V3{1.5, 1.5, 0.2}), cp.ToWorld(V3{0.81, 0.5, 0.2}))
	gm.washTick(0.05)
	if lastMsg(gm) != "Машина и так чистая" || cd.Washed != nil {
		t.Fatalf("чистую машину моют: %q", lastMsg(gm))
	}
}

func TestWashedSpotsDustOnDrive(t *testing.T) {
	gm := spongeGame(t)
	cd := &gm.st.CarData
	cp := gm.car.Pose()
	washOnCar(t, gm, cd, cp, "left")
	frac := cd.washedFrac()
	gm.inCar = true
	gm.car.V = 5
	gm.grimeTick(1.0 / 60)
	if cd.Washed != nil || cd.Grime > 0.8*(1-frac)+0.01 {
		t.Fatalf("поехал — помытое не сбросилось: грязь %.3f", cd.Grime)
	}
}

func TestSpongeDryAndWater(t *testing.T) {
	gm := spongeGame(t)
	s := gm.st
	cp := gm.car.Pose()
	s.SpongeWet = 0
	aimWorld(gm, cp.ToWorld(V3{1.5, 1.5, 0.2}), cp.ToWorld(V3{0.81, 0.5, 0.2}))
	gm.washTick(0.05)
	if s.CarData.Washed != nil || !strings.HasPrefix(lastMsg(gm), "Губка сухая") {
		t.Fatalf("сухой губкой моется: %q", lastMsg(gm))
	}
	// R по ведру — намочил
	b := s.Items[bucketID]
	aimWorld(gm, b.P.Add(V3{0, 1.3, -0.9}), b.P)
	if !gm.bucketAim() {
		t.Fatal("ведро не под прицелом")
	}
	gm.wetSponge()
	if s.SpongeWet != 1 {
		t.Fatal("губка не намокла в ведре")
	}
	// ПКМ по ведру — губка в ведре; ЛКМ по ведру — сначала берётся она
	s.SpongeWet = 0.3
	gm.spongeToBucket()
	if gm.held != "" || !gm.spongeInBucket() || s.SpongeWet != 1 {
		t.Fatal("губка не легла в ведро")
	}
	gm.footTarget()
	if gm.target.Kind != TItem || gm.target.ID != bucketID && gm.target.ID != spongeID {
		t.Fatalf("ведро с губкой не под прицелом: %+v", gm.target)
	}
	// в реке губка намокает сама, с ней можно плыть
	delete(s.Items, spongeID)
	gm.held = spongeID
	s.SpongeWet = 0
	gm.swim.Depth = 1.2
	gm.washTick(0.01)
	if s.SpongeWet != 1 {
		t.Fatal("в воде губка не намокла")
	}
	if r := gm.swimBlocked(); r != "" {
		t.Fatalf("с губкой не плыть: %q", r)
	}
}

func TestWashOwnedCarInYard(t *testing.T) {
	gm := spongeGame(t)
	s := gm.st
	oc := makeFullCar("wagon", [3]uint8{90, 120, 60})
	oc.Grime = 0.9
	sp := gm.freeYardSpot()
	oc.CarX, oc.CarZ, oc.CarH = sp[0], sp[1], sp[2]
	s.Owned = append(s.Owned, oc)
	op := oc.Pose()
	aimWorld(gm, op.ToWorld(V3{1.5, 1.5, 0.2}), op.ToWorld(V3{0.81, 0.5, 0.2}))
	gm.washTick(0.05)
	if gm.washAim == nil || gm.washAim.cd != oc || oc.Washed == nil {
		t.Fatal("свою машину во дворе губкой не помыть")
	}
	if s.CarData.Washed != nil {
		t.Fatal("помылась не та машина")
	}
	washOnCar(t, gm, oc, op, "left")
}

func TestBuySponge(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.washTick(0.01)
	s.Money = 100
	gm.buySponge()
	if s.Money != 100 || !strings.Contains(lastMsg(gm), "уже есть") {
		t.Fatal("продали вторую губку")
	}
	delete(s.Items, spongeID)
	gm.buySponge()
	if s.Money != 100-spongePrice || s.Items[spongeID] == nil || s.SpongeWet != 1 {
		t.Fatal("губку не купить")
	}
	// ведро в руках — привозят только губку
	gm.held = bucketID
	delete(s.Items, bucketID)
	delete(s.Items, spongeID)
	gm.buySponge()
	if s.Items[bucketID] != nil || s.Items[spongeID] == nil || s.Money != 100-2*spongePrice {
		t.Fatal("с ведром в руках привезли второе")
	}
	// без денег — нет
	delete(s.Items, spongeID)
	s.Money = spongePrice - 1
	gm.buySponge()
	if s.Items[spongeID] != nil || s.Money != spongePrice-1 {
		t.Fatal("губку отдали без денег")
	}
	found := false
	for _, it := range gm.storeItems() {
		found = found || strings.Contains(it.Label, "Губка и ведро")
	}
	if !found {
		t.Fatal("в магазине нет губки")
	}
}

func TestSpongeTextsTranslated(t *testing.T) {
	gm := spongeGame(t)
	s := gm.st
	cd := &s.CarData
	cp := gm.car.Pose()
	old := lang
	setLang("en")
	defer setLang(old)
	var all []string
	all = append(all, itemName(spongeID), itemName(bucketID), gm.spongeHint())
	washOnCar(t, gm, cd, cp, "left")
	s.SpongeWet = 0
	aimWorld(gm, cp.ToWorld(V3{-1.5, 1.5, 0.2}), cp.ToWorld(V3{-0.81, 0.5, 0.2}))
	gm.washTick(0.05)
	for _, k := range washKeys(cd) {
		if !cd.washedZone(k) {
			washOnCar(t, gm, cd, cp, k)
		}
	}
	gm.buySponge()
	for _, m := range gm.msgs {
		all = append(all, m.Text)
	}
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
}
