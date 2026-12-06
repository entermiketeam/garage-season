package main

import (
	"math"
	"math/rand"
	"testing"
)

func ficaGame(t *testing.T) *Game {
	gm := builtGame(t)
	gm.st.Model, gm.st.Body = ficaModel, "sedan"
	return gm
}

// У «Фичи» двигатель, коробка, радиатор, аккумулятор и глушитель — в корме, бак — спереди;
// всё внутри кузова, а болтов у каждой детали столько же, сколько у обычной.
func TestFicaRearEngineLayout(t *testing.T) {
	gm := ficaGame(t)
	s := gm.st
	cp := gm.car.Pose()
	ep, ok := gm.enginePose()
	if l := cp.ToLocal(ep.P); !ok || l.Z > -1.1 {
		t.Fatalf("двигатель не сзади: %v", l)
	}
	at := func(id string) V3 {
		d := PartByID[id]
		p, _ := gm.partPose(d)
		return cp.ToLocal(p.ToWorld(d.C))
	}
	for _, id := range []string{"cyl_head", "radiator", "battery", "muffler", "exhaust_pipe", "rad_hoses", "wiring", "water_pump"} {
		if l := at(id); l.Z > -1.0 {
			t.Fatalf("%s не в корме: %v", id, l)
		}
	}
	if l := at("gearbox"); l.Z > -0.5 || l.Z < -1.0 {
		t.Fatalf("коробка не под задним диваном: %v", l)
	}
	if l := at("fuel_tank"); l.Z < 1.2 {
		t.Fatalf("бак не спереди: %v", l)
	}
	for _, d := range Parts {
		if n := len(boltsFor(&s.CarData, d)); n != len(d.BoltList()) {
			t.Fatalf("%s: болтов %d вместо %d", d.ID, n, len(d.BoltList()))
		}
		if !s.In(d.ID) || d.Kit || d.Custom {
			continue
		}
		if l := at(d.ID); math.Abs(l.X) > 0.86 || l.Z < -2.15 || l.Z > 2.2 || l.Y < 0.05 || l.Y > 1.4 {
			t.Fatalf("%s торчит из кузова: %v", d.ID, l)
		}
	}
	// у обычной машины ничего не переехало
	s.Model = "yugo"
	if l := cp.ToLocal(gm.partPoseMust(t, "radiator").ToWorld(PartByID["radiator"].C)); l.Z < 1.5 {
		t.Fatalf("у «Юго» радиатор уехал: %v", l)
	}
}

func (gm *Game) partPoseMust(t *testing.T, id string) Pose {
	p, ok := gm.partPose(PartByID[id])
	if !ok {
		t.Fatalf("нет позы у %s", id)
	}
	return p
}

// Моторный отсек — под задней крышкой: закрыта — мотора не достать (и болты сквозь неё
// не крутятся), открыта — достать; передний капот открывает багажник.
func TestFicaLidAndFrunk(t *testing.T) {
	gm := ficaGame(t)
	s := gm.st
	if openNameFor(&s.CarData, "trunk") != "Крышка моторного отсека" {
		t.Fatal("задняя крышка называется не по-«фичевски»")
	}
	aimCar(gm, V3{0.1, 1.7, -2.9}, V3{0, 0.62, -1.55})
	gm.footTarget()
	if gm.target.Kind != TOpen || gm.target.ID != "trunk" {
		t.Fatalf("закрытая крышка не закрывает мотор: %+v", gm.target)
	}
	if !underHood(&s.CarData, PartByID["cyl_head"]) || underHood(&s.CarData, PartByID["fuel_tank"]) {
		t.Fatal("под закрытой крышкой не то")
	}
	s.TrunkOpen = 1
	aimCar(gm, V3{0.1, 1.7, -2.9}, V3{0, 0.62, -1.55})
	gm.footTarget()
	if gm.target.Kind != TPart && gm.target.Kind != TBolt {
		t.Fatalf("в открытом моторном отсеке ничего не под прицелом: %+v", gm.target)
	}
	if id := gm.target.ID; PartByID[id].View != ViewEngine && !ficaBayParts[id] {
		t.Fatalf("под прицелом не мотор: %+v", gm.target)
	}
	// передний багажник: только при открытом капоте, на баке
	s.HoodOpen = 0
	if _, _, _, ok := gm.trunkSpace(); ok {
		t.Fatal("багажник открыт при закрытом капоте")
	}
	s.HoodOpen = 1
	c, _, floor, ok := gm.trunkSpace()
	if !ok || c.Z < 1.2 || floor != ficaFrunkFloor {
		t.Fatalf("передний багажник: %v %v %.2f", ok, c, floor)
	}
	// трос и вещи из «заднего багажника» переезжают вперёд
	cd := NewCarData()
	cd.Model = ficaModel
	ensureRope(cd)
	cd.Items["box"] = &Item{P: V3{0.2, trunkFloorY + 0.1, -1.6}, Car: true}
	cd.fixup()
	for id, it := range cd.Items {
		if it.Car && it.P.Z < 1.2 {
			t.Fatalf("%s остался на моторе: %v", id, it.P)
		}
	}
}

// Удар сзади бьёт радиатор «Фичи», удар спереди — нет.
func TestFicaRadiatorAtRear(t *testing.T) {
	gm := ficaGame(t)
	s := gm.st
	rand.Seed(5)
	gm.crash(10, 0)
	if c := s.P["radiator"].Cond; c != 1 {
		t.Fatalf("удар спереди задел радиатор в корме: %.2f", c)
	}
	gm.crash(10, 1)
	if c := s.P["radiator"].Cond; c >= 1 {
		t.Fatalf("удар сзади не задел радиатор: %.2f", c)
	}
}

// «Фича» заводится и едет; на рынке появляется один раз.
func TestFicaDrivesAndSold(t *testing.T) {
	gm := ficaGame(t)
	s := gm.st
	s.Mixture, s.Timing = 2.5, 12
	c := &gm.car
	c.Ignition, c.Choke = true, true
	if ok, why := gm.engineCanRun(); !ok {
		t.Fatal(why)
	}
	for i := 0; i < 600 && !c.Running; i++ {
		c.Cranking = true
		gm.physStep(1.0 / 60)
		if c.RPM > 120 && gm.engineQuality() > 0.2 {
			c.Running, c.RPM = true, 750
		}
	}
	c.Cranking = false
	if !c.Running {
		t.Fatal("«Фича» не завелась")
	}
	rd := gm.world.Road[0]
	c.X, c.Z, c.H = rd[0], rd[1], 0
	c.resetVertical()
	c.Handbrake, c.Clutch, c.Gear, c.Throttle = false, 1, 2, 0.5
	for i := 0; i < 60*8; i++ {
		c.Clutch = approach(c.Clutch, 0, 0.6/60)
		gm.physStep(1.0 / 60)
	}
	if c.V < 3 {
		t.Fatalf("«Фича» не поехала: %.1f м/с", c.V)
	}

	gm2 := newTestGame()
	count := func() int {
		n := 0
		for _, cd := range gm2.st.Market {
			if rearEngine(cd) {
				n++
			}
		}
		return n
	}
	gm2.ensureFica()
	gm2.ensureFica()
	if n := count(); n != 1 {
		t.Fatalf("«Фич» на рынке: %d", n)
	}
	for _, cd := range gm2.st.Market {
		if rearEngine(cd) && (cd.Body != "sedan" || cd.Price <= 0) {
			t.Fatalf("«Фича» на рынке странная: %s %d", cd.Body, cd.Price)
		}
	}
}
