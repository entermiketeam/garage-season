package main

import (
	"math"
	"testing"
)

func lookAt(gm *Game, from, to V3) {
	gm.px, gm.eye, gm.pz = from.X, from.Y, from.Z
	d := to.Sub(from)
	gm.yaw = math.Atan2(d.X, -d.Z)
	gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
}

func TestFirstPersonInteraction(t *testing.T) {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	s := gm.st

	// все детали лежат внутри гаража
	G := gm.world.G
	for id, it := range s.Items {
		if it.Car {
			continue // трос в багажнике
		}
		if math.Abs(it.P.X-G.X) > 4.6 || math.Abs(it.P.Z-G.Z) > 5.5 {
			t.Errorf("%s лежит вне гаража: %+v", id, it.P)
		}
	}
	// взять коленвал с полки
	it := s.Items["crankshaft"]
	lookAt(gm, V3{it.P.X - 0.9, 1.6, it.P.Z - 0.9}, it.P)
	tg := gm.raycast()
	if tg.Kind != TItem {
		t.Fatalf("не вижу коленвал под прицелом: %+v", tg)
	}
	gm.held = tg.ID
	delete(s.Items, tg.ID)
	// навести на место на стенде
	ep, _ := gm.enginePose()
	slot := ep.ToWorld(PartByID[gm.held].C)
	lookAt(gm, V3{slot.X - 1.2, 1.5, slot.Z}, slot)
	tg = gm.raycast()
	if tg.Kind != TSlot {
		t.Fatalf("не вижу место установки: %+v (держу %s)", tg, gm.held)
	}
	gm.tryInstall()
	if !s.In("crankshaft") {
		t.Fatal("не установился")
	}
	// болт коленвала: смотрим снизу сбоку
	d := PartByID["crankshaft"]
	b := ep.ToWorld(d.BoltList()[0].P)
	lookAt(gm, V3{b.X - 1.0, 0.5, b.Z + 0.2}, b)
	tg = gm.raycast()
	if tg.Kind != TBolt || tg.ID != "crankshaft" {
		t.Fatalf("болт не под прицелом: %+v", tg)
	}
	gm.tool = 5 // ключ 13
	for i := 0; i < 10; i++ {
		gm.turnBolt(tg.ID, tg.Bolt, 1)
	}
	if s.P["crankshaft"].Bolts[tg.Bolt] != 8 {
		t.Fatal("болт не затянулся")
	}
	gm.tool = 3 // любой инструмент подходит
	gm.turnBolt(tg.ID, tg.Bolt, -1)
	if s.P["crankshaft"].Bolts[tg.Bolt] != 7 {
		t.Fatal("болт не откручивается другим инструментом")
	}
	// двигатель на стенде берётся, если смотреть на стенку блока сбоку
	side := ep.ToWorld(V3{blockS.X / 2, 0.05, 0.1})
	lookAt(gm, V3{side.X + 1.2, 1.2, side.Z}, side)
	if tg := gm.raycast(); tg.Kind != TPart || tg.ID != "block" {
		t.Fatalf("блок двигателя не под прицелом: %+v", tg)
	}
	// с двигателем на тельфере попадаем в моторный отсек
	gm.held = "block"
	bay := gm.car.Pose().ToWorld(V3{0.3, 0.7, 1.4})
	lookAt(gm, V3{bay.X + 1.8, 1.6, bay.Z}, bay)
	if tg := gm.raycast(); tg.Kind != TSlot {
		t.Fatalf("моторный отсек не под прицелом: %+v", tg)
	}
}

func TestTightenWhileHolding(t *testing.T) {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	s := gm.st
	s.Install("crankshaft")
	gm.held = "piston4"
	delete(s.Items, "piston4")
	ep, _ := gm.enginePose()
	b := ep.ToWorld(PartByID["crankshaft"].BoltList()[0].P)
	lookAt(gm, V3{b.X + 0.8, 1.3, b.Z + 0.8}, b)
	tg := gm.raycast()
	if tg.Kind != TBolt || tg.ID != "crankshaft" {
		t.Fatalf("с поршнем в руках болт коленвала не под прицелом: %+v", tg)
	}
	gm.tryInstall()
	if s.In("piston4") {
		t.Fatal("поршень встал на незатянутый коленвал")
	}
	for i := range s.P["crankshaft"].Bolts {
		s.P["crankshaft"].Bolts[i] = 8
	}
	gm.tryInstall()
	if !s.In("piston4") {
		t.Fatal("поршень не встал после затяжки коленвала")
	}
}

func TestFlipEngineForOilPan(t *testing.T) {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	s := gm.st
	for _, id := range []string{"crankshaft", "piston1", "piston2", "piston3", "piston4"} {
		s.Install(id)
		for i := range s.P[id].Bolts {
			s.P[id].Bolts[i] = 8
		}
	}
	s.StandRoll = math.Pi // вверх дном
	ep, _ := gm.enginePose()
	slot := ep.ToWorld(PartByID["oil_pan"].C)
	if slot.Y <= ep.P.Y {
		t.Fatalf("после переворота поддон должен оказаться сверху: %.2f <= %.2f", slot.Y, ep.P.Y)
	}
	gm.held = "oil_pan"
	delete(s.Items, "oil_pan")
	lookAt(gm, V3{slot.X + 0.9, 1.7, slot.Z + 0.4}, slot)
	if tg := gm.raycast(); tg.Kind != TSlot {
		t.Fatalf("место поддона не под прицелом: %+v", tg)
	}
	gm.tryInstall()
	if !s.In("oil_pan") {
		t.Fatal("поддон не встал")
	}
	b := ep.ToWorld(PartByID["oil_pan"].BoltList()[0].P)
	lookAt(gm, V3{b.X + 0.6, 1.7, b.Z + 0.5}, b)
	if tg := gm.raycast(); tg.Kind != TBolt || tg.ID != "oil_pan" {
		t.Fatalf("болт поддона не под прицелом: %+v", tg)
	}
}

func TestOpenings(t *testing.T) {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	s := gm.st
	cp := gm.car.Pose()
	front := V3{0, 0.87, 2.0}
	closedY := gm.hoodPose().ToWorld(front).Y
	s.HoodOpen = 1
	if y := gm.hoodPose().ToWorld(front).Y; y < closedY+0.8 {
		t.Fatalf("капот не поднимается передним краем: %.2f -> %.2f", closedY, y)
	}
	s.TrunkOpen = 1
	if y := gm.trunkPose().ToWorld(V3{0, 0.85, -2.0}).Y; y < 1.4 {
		t.Fatalf("багажник не открылся вверх: %.2f", y)
	}
	s.DoorL, s.DoorR = 1, 1
	for _, side := range []float64{1, -1} {
		back := gm.doorPose(side).ToWorld(V3{side * 0.795, 0.5, -0.30})
		if l := cp.ToLocal(back); l.X*side < 1.2 {
			t.Fatalf("дверь %v не открылась наружу: x=%.2f", side, l.X)
		}
	}
	// багажник под прицелом
	s.TrunkOpen = 0
	lid := gm.trunkPose().ToWorld(trunkC)
	lookAt(gm, V3{lid.X, 1.7, lid.Z + 1.8}, lid)
	o, d := gm.camRay()
	if tg, ok := gm.openAt(o, d); !ok || tg.ID != "trunk" {
		t.Fatalf("крышка багажника не под прицелом: %+v", tg)
	}
	// задние амортизаторы не внутри заднего дивана (z -1.12..-0.70)
	for _, id := range []string{"shock_rl", "shock_rr"} {
		d := PartByID[id]
		if d.C.Z+d.S.Z/2 > -1.12 {
			t.Fatalf("%s залезает в задний диван: z=%.2f", id, d.C.Z)
		}
	}
}
