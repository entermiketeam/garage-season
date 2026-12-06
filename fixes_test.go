package main

import (
	"math"
	"testing"
	"time"
)

// Тесты: мусорка, ремонт от Михалыча, прицел с деталью в руках, нагнетатели, задний диван, сирена.

func aimAt(gm *Game, eye, target V3) {
	gm.px, gm.pz, gm.eye, gm.py = eye.X, eye.Z, eye.Y, 0
	d := target.Sub(eye)
	gm.yaw = math.Atan2(d.X, -d.Z)
	gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
}

func TestThrowRadiatorInBin(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.P["radiator"].Cond = 0
	s.DetachTree("radiator")
	delete(s.Items, "radiator")
	gm.held = "radiator"
	// бак у дома героя
	var bin Bin
	for _, b := range gm.world.Bins {
		if b.P.Dist2D(gm.world.House) < 8 {
			bin = b
		}
	}
	if bin.P == (V3{}) {
		t.Fatal("у дома нет бака")
	}
	aimAt(gm, bin.P.Add(V3{1.6, 1.6, 0.4}), bin.P.Add(V3{0, 0.6, 0}))
	o, d := gm.camRay()
	tg, ok := gm.binAt(o, d)
	if !ok || tg.Kind != TFix || tg.ID != "bin" {
		t.Fatal("с деталью в руках бак не ловится прицелом")
	}
	gm.useFixture("bin")
	if gm.held != "" || !s.P["radiator"].Missing || s.In("radiator") {
		t.Fatal("радиатор не выброшен")
	}
	// канистру и двигатель — нельзя
	gm.held = "can_oil"
	gm.useFixture("bin")
	if gm.held != "can_oil" {
		t.Fatal("выбросил канистру")
	}
	gm.held = ""
}

func TestRepairGiftFixesEverythingOnce(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.RepairGift = false
	// убитая машина: заклинило мотор, отвалилось колесо, нет пары деталей, без жидкостей, сбито зажигание
	s.P["crankshaft"].Cond = 0
	for _, id := range s.DetachTree("wheel_fl") {
		s.Items[id] = &Item{P: V3{gm.world.G.X + 2, 0.3, gm.world.G.Z}}
	}
	for _, id := range s.DetachTree("battery") {
		s.P[id].Missing = true
	}
	s.Oil, s.Coolant, s.Brake, s.Timing = 0, 0, 0, 4
	s.Dent = [4]float64{1, 0.5, 1, 0}
	// у второй машины слики вместо задних колёс — их Михалыч не трогает
	van := makeVan()
	for _, id := range []string{"slick_rl", "slick_rr"} {
		van.P[id].Missing = false
	}
	van.Remove("wheel_rl")
	van.Remove("wheel_rr")
	van.Install("slick_rl")
	van.Install("slick_rr")
	s.Owned = append(s.Owned, van)
	gm.repairGift()
	for _, d := range Parts {
		if d.Optional {
			continue
		}
		if !s.In(d.ID) {
			t.Errorf("после ремонта не стоит %s", d.ID)
		}
		if s.In(d.ID) && (s.P[d.ID].Cond < 1 || !s.Tight(d.ID)) {
			t.Errorf("%s: износ %.2f или не затянута", d.ID, s.P[d.ID].Cond)
		}
	}
	if s.Oil < OilCap || s.Brake < BrakeCap || s.Timing != 12 || s.Dent != ([4]float64{}) {
		t.Fatal("жидкости, зажигание или кузов не в порядке")
	}
	if _, lying := s.Items["wheel_fl"]; lying {
		t.Fatal("колесо так и осталось лежать на земле")
	}
	if van.In("wheel_rl") || !van.In("slick_rl") {
		t.Fatal("слики заменили обычными колёсами")
	}
	s.P["crankshaft"].Cond = 0.3
	gm.repairGift()
	if s.P["crankshaft"].Cond != 0.3 {
		t.Fatal("подарок сработал второй раз")
	}
	if !NewState().RepairGift {
		t.Fatal("в новой игре подарок не должен срабатывать")
	}
}

func TestHeldPartSlotNotStolenByBoltsBehind(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.DetachTree("spark_wires")
	delete(s.Items, "spark_wires")
	d := PartByID["spark_wires"]
	p, _ := gm.partPose(d)
	c := p.ToWorld(d.C)
	hits := 0
	for k := 0; k < 12; k++ {
		a := float64(k) / 12 * 2 * math.Pi
		aimAt(gm, V3{c.X + math.Cos(a)*1.3, 1.6, c.Z + math.Sin(a)*1.3}, c)
		gm.held = "spark_wires"
		if gm.raycast().Kind == TSlot {
			hits++
		}
	}
	gm.held = ""
	if hits < 6 {
		t.Fatalf("место проводов видно только с %d сторон из 12 — болты перехватывают прицел", hits)
	}
}

func TestWhirlwindAndSuperchargerConflict(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	for _, id := range []string{"supercharger", "whirlwind"} {
		s.P[id].Missing = false
	}
	s.Install("supercharger")
	if s.Conflict("whirlwind") != "supercharger" || len(s.MissingReq("whirlwind")) == 0 {
		t.Fatal("на впуск встали оба нагнетателя")
	}
	s.Remove("supercharger")
	if s.Conflict("whirlwind") != "" {
		t.Fatal("«Вихрь» не ставится на свободное место")
	}
	// модели разные: классический — высокий, с ремнём до коленвала
	defer func() { rec = nil }()
	size := func(id string) (lo, hi float64) {
		rec = &meshBuf{}
		buildPart(PartByID[id], PartByID[id].Col, 1, 1)
		lo, hi = 1e9, -1e9
		for _, p := range rec.p {
			lo, hi = math.Min(lo, p.Y), math.Max(hi, p.Y)
		}
		return
	}
	sLo, sHi := size("supercharger")
	wLo, _ := size("whirlwind")
	if sHi < 0.17 || sLo > -0.5 || wLo < -0.2 {
		t.Fatalf("модели нагнетателей не те: классический %.2f..%.2f, «Вихрь» от %.2f", sLo, sHi, wLo)
	}
}

func TestRearBenchInsideCabin(t *testing.T) {
	defer func() { rec = nil; lodHi = true }()
	for _, hi := range []bool{false, true} {
		rec = &meshBuf{}
		lodHi = hi
		drawRearBench(makeFullCar("sedan", [3]uint8{50, 50, 50}))
		for _, p := range rec.p {
			if p.Z < -1.12 || p.Y > 0.96 {
				t.Fatalf("задний диван торчит к стеклу/в багажник: %v (подробно=%v)", p, hi)
			}
		}
	}
}

func TestSirenSoundSafe(t *testing.T) {
	s := &Sound{rng: 1, lastSet: time.Now()}
	buf := make([]float32, 512)
	peak := 0.0
	for i := 0; i < 300; i++ {
		s.Set(6000, 1, true, false, true)
		s.SetSiren(1)
		s.render(buf)
		for _, v := range buf {
			if math.IsNaN(float64(v)) {
				t.Fatal("NaN в звуке")
			}
			peak = math.Max(peak, math.Abs(float64(v)))
		}
	}
	if peak > 0.46 {
		t.Fatalf("с сиреной звук громче безопасного: %.2f", peak)
	}
}
