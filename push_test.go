package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestPushCarByHand(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	van := s.Owned[len(s.Owned)-1]
	rd := gm.world.Road[200]
	van.CarX, van.CarZ, van.CarH = rd[0], rd[1], 0.3
	gm.car.X, gm.car.Z = 500, 500
	f := V3{math.Sin(van.CarH), 0, -math.Cos(van.CarH)}
	// встаём сзади вплотную и идём вперёд
	x0, z0 := van.CarX, van.CarZ
	for i := 0; i < 180; i++ {
		back := van.Pose().ToWorld(V3{0, 0, -2.4})
		gm.px, gm.pz = back.X, back.Z
		gm.pushCars(f.X, f.Z, 1.0/60)
		gm.carRollTick(1.0 / 60)
	}
	moved := V3{van.CarX - x0, 0, van.CarZ - z0}
	if moved.Dot(f) < 1.5 {
		t.Fatalf("фургон не толкается: сдвинулся на %.2f м", moved.Dot(f))
	}
	// сбоку машину не сдвинуть
	side := V3{math.Cos(van.CarH), 0, math.Sin(van.CarH)}
	x1, z1 := van.CarX, van.CarZ
	for i := 0; i < 120; i++ {
		sp := van.Pose().ToWorld(V3{-1.1, 0, 0})
		gm.px, gm.pz = sp.X, sp.Z
		gm.pushCars(side.X, side.Z, 1.0/60)
		gm.carRollTick(1.0 / 60)
	}
	if math.Hypot(van.CarX-x1, van.CarZ-z1) > 0.3 {
		t.Fatal("машина едет боком от толчка")
	}
}

func TestTrafficCrashesIntoParkedCar(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.traffic = newTraffic(gm.world)
	tc := gm.traffic[0]
	tc.place(gm.world)
	gm.giveVan()
	van := s.Owned[len(s.Owned)-1]
	// ставим фургон поперёк полосы в 30 м по ходу машины
	ahead := &TrafficCar{S: tc.S + 30*tc.Dir, Dir: tc.Dir, CD: NewCarData()}
	ahead.place(gm.world)
	p := V3{ahead.CD.CarX, 0, ahead.CD.CarZ}
	van.CarX, van.CarZ, van.CarH = p.X, p.Z, ahead.CD.CarH+math.Pi/2
	gm.px, gm.pz = p.X+30, p.Z+30
	gm.car.X, gm.car.Z = 600, 600
	tc.V = 15
	for i := 0; i < 60*5; i++ {
		gm.trafficTick(1.0 / 60)
		gm.carRollTick(1.0 / 60)
	}
	d := van.Dent
	if d[0]+d[1]+d[2]+d[3] < 0.1 {
		t.Fatal("водитель не врезался в стоящий на дороге фургон")
	}
}

// трос привязали «наоборот» (тянет мёртвый пикап) — садишься в живую машину, и тянет она
func TestTowRolesFollowDriver(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	vi := len(s.Owned) - 1
	van := s.Owned[vi]
	rd := gm.world.Road[150]
	gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0
	back := gm.car.Pose().ToWorld(V3{0, 0, -7})
	van.CarX, van.CarZ, van.CarH = back.X, back.Z, 0
	van.Towed = true // седан (текущий) «тянет» фургон
	gm.swapTowRoles(vi)
	if s.Body != "van" || gm.towed() == nil || gm.towed().Body != "sedan" {
		t.Fatal("роли не поменялись: тянуть должен фургон, в который сел")
	}
}

// машину загнало сквозь стену гаража — газ, и она выбирается
func TestCarEscapesWall(t *testing.T) {
	rand.Seed(7) // запуск мотора случайный: иногда за 10 с прокрутки он не схватывал — тест «мигал»
	gm := builtGame(t)
	c := &gm.car
	G := gm.world.G
	c.X, c.Z, c.H = G.X-4.76, G.Z-1.36, 2.3 // как у пикапа: перед внутри гаража, зад снаружи
	c.Ignition = true
	for i := 0; i < 60*30 && !c.Running; i++ {
		gm.engineTick(1.0/60, true)
		gm.physStep(1.0 / 60)
	}
	c.Handbrake, c.Gear, c.Clutch, c.Throttle = false, 0, 0, 0.7
	x0, z0 := c.X, c.Z
	for i := 0; i < 60*10; i++ {
		gm.engineTick(1.0/60, false)
		gm.physStep(1.0 / 60)
		gm.ghostT = math.Max(0, gm.ghostT-1.0/60)
	}
	if math.Hypot(c.X-x0, c.Z-z0) < 3 {
		t.Fatalf("машина так и осталась в стене: сдвинулась на %.1f м", math.Hypot(c.X-x0, c.Z-z0))
	}
}

// кузов пикапа завален деталями, но присев можно открутить кардан и снять двигатель
func TestEngineRemovableWithFullBed(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Body = "pickup"
	for i, id := range []string{"can_oil", "can_fuel", "can_coolant"} {
		s.Items[id] = &Item{P: V3{-0.4 + float64(i)*0.4, 0.66 + canSize.Y/2, -1.2}, Car: true}
	}
	pd := PartByID["driveshaft"]
	p, _ := gm.partPose(pd)
	for i, b := range pd.BoltList() {
		w := p.ToWorld(b.P)
		e := w.Add(gm.car.Pose().Rot(V3{1.3, 0, 0}))
		gm.px, gm.pz, gm.eye = e.X, e.Z, 0.9
		gm.yaw = math.Atan2(w.X-e.X, -(w.Z - e.Z))
		gm.pitch = math.Atan2(w.Y-0.9, math.Hypot(w.X-e.X, w.Z-e.Z))
		tg := gm.raycast()
		if tg.Kind != TBolt || tg.ID != "driveshaft" || tg.Bolt != i {
			t.Fatalf("болт кардана %d не взять: цель %s", i, tg.ID)
		}
		s.P["driveshaft"].Bolts[i] = 0
	}
	gm.tryRemove("driveshaft")
	gm.held = ""
	var strip func(string)
	strip = func(x string) {
		for _, d := range s.Dependents(x) {
			strip(d)
		}
		if s.In(x) {
			for i := range s.P[x].Bolts {
				s.P[x].Bolts[i] = 0
			}
			s.Remove(x)
		}
	}
	for _, id := range s.Dependents("block") {
		strip(id)
	}
	for _, id := range s.Dependents("block") {
		t.Fatalf("двигателю всё ещё мешает %s", id)
	}
	for i := range s.P["block"].Bolts {
		s.P["block"].Bolts[i] = 0
	}
	gm.tryRemove("block")
	if s.In("block") || gm.held != "block" {
		t.Fatal("двигатель не снимается")
	}
}

// поршни внутри двигателя в машине не ловятся снизу сквозь поддон (только сверху в открытый блок)
func TestPistonsNotThroughOilPan(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Remove("rocker_cover")
	for _, id := range []string{"spark_wires", "spark1", "spark2", "spark3", "spark4", "distributor", "camshaft", "intake", "exhaust_mani", "timing_cover", "timing_chain", "air_filter", "carburetor", "fuel_line", "exhaust_pipe", "muffler", "wiring", "rad_hoses", "water_pump", "pump_pulley", "fan_belt", "crank_pulley"} {
		if s.In(id) {
			s.Remove(id)
		}
	}
	s.Remove("cyl_head")
	s.Remove("head_gasket")
	for _, z := range []float64{0.6, 0.4} {
		w := gm.car.Pose().ToWorld(V3{0, 0.33, z})
		for _, side := range []float64{1.3, -1.3} {
			e := w.Add(gm.car.Pose().Rot(V3{side, 0, 0}))
			gm.px, gm.pz, gm.eye = e.X, e.Z, 0.9
			gm.yaw = math.Atan2(w.X-e.X, -(w.Z - e.Z))
			gm.pitch = math.Atan2(w.Y-0.9, math.Hypot(w.X-e.X, w.Z-e.Z))
			if tg := gm.raycast(); len(tg.ID) > 6 && tg.ID[:6] == "piston" {
				t.Fatalf("поршень ловится снизу сквозь поддон")
			}
		}
	}
}

// двигатель снимается одним кликом из собранной машины
func TestEngineOneClick(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.tryRemove("block")
	if s.In("block") || gm.held != "block" {
		t.Fatal("двигатель не снялся одним кликом")
	}
	for _, id := range []string{"driveshaft", "exhaust_pipe", "rad_hoses", "wiring"} {
		if s.In(id) || s.Items[id] == nil {
			t.Fatalf("%s не отсоединился и не лёг рядом", id)
		}
	}
}
