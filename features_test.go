package main

import (
	"math"
	"testing"
)

func newTestGame() *Game {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.st.Started = true
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	gm.st.Market = genMarket(gm.world, 5)
	gm.nbCar = neighborCar(gm.world)
	gm.neighbor, gm.granny = newNPCs(gm.world)
	return gm
}

func TestMarketBuyAndSwap(t *testing.T) {
	gm := newTestGame()
	s := gm.st
	if len(s.Market) != 4 {
		t.Fatalf("на рынке должно быть 4 машины, а их %d", len(s.Market))
	}
	// пикап без двигателя: блока нет, стенд пуст
	var noEngine int = -1
	for i, c := range s.Market {
		if c.Body == "pickup" && c.P["block"].Missing {
			noEngine = i
		}
	}
	if noEngine < 0 {
		t.Fatal("нет пикапа без двигателя")
	}
	s.Money = 5000
	price := s.Market[noEngine].Price
	gm.useCar(Target{Kind: TCar, ID: "market", Bolt: noEngine})
	if len(s.Owned) != 1 || s.Money != 5000-price {
		t.Fatalf("покупка не прошла: owned=%d money=%d", len(s.Owned), s.Money)
	}
	sp := s.Owned[0]
	if math.Hypot(sp.CarX-gm.world.YardSpots[0][0], sp.CarZ-gm.world.YardSpots[0][1]) > 0.1 {
		t.Fatal("машину не привезли во двор")
	}
	s.Items["potato_1"] = &Item{P: V3{1, 0.03, 1}}
	gm.swapProject(0)
	if s.Body != "pickup" || len(s.Owned) != 1 || s.Owned[0].Name != "Усатсума" {
		t.Fatalf("смена проекта не сработала: body=%s", s.Body)
	}
	if _, ok := s.Items["potato_1"]; !ok {
		t.Fatal("картошка пропала при смене проекта")
	}
	if _, ok := gm.enginePose(); ok {
		t.Fatal("у пикапа без двигателя стенд должен быть пуст")
	}
	// магазин предлагает недостающие детали, блок встаёт на стенд
	list := gm.shopList()
	found := false
	for _, id := range list {
		if id == "block" {
			found = true
		}
	}
	if !found {
		t.Fatal("в магазине нет блока двигателя для пикапа")
	}
	s.P["block"].Missing = false
	if _, ok := gm.enginePose(); !ok {
		t.Fatal("купленный блок не появился на стенде")
	}
	gm.swapProject(0)
	if s.Body != "sedan" {
		t.Fatal("не вернулись к седану")
	}
}

func TestNeighborHelpsOnce(t *testing.T) {
	gm := newTestGame()
	s := gm.st
	assembleAll(t, &State{CarData: s.CarData})
	s.Odo = 2500
	s.P["head_gasket"].Cond = 0.1
	lost := s.DetachTree("wheel_fl")
	gm.dropNearCar(lost)
	for i := 0; i < 60*400 && !s.NeighborHelped; i++ {
		gm.npcTick(1.0 / 60)
	}
	if !s.NeighborHelped {
		t.Fatalf("сосед не пришёл помочь (state=%d)", gm.neighbor.State)
	}
	if s.P["head_gasket"].Cond < 0.9 || !s.In("wheel_fl") {
		t.Fatal("сосед не починил машину")
	}
	// второй раз не приходит
	s.P["head_gasket"].Cond = 0.1
	for i := 0; i < 60*200; i++ {
		gm.npcTick(1.0 / 60)
	}
	if gm.neighbor.State == nbGoing || gm.neighbor.State == nbFixing {
		t.Fatal("сосед пришёл второй раз")
	}
}

func TestGrandmaDropsPotatoes(t *testing.T) {
	gm := newTestGame()
	for i := 0; i < 60*700; i++ {
		gm.npcTick(1.0 / 60)
	}
	n := 0
	NG := gm.world.NG
	for id, it := range gm.st.Items {
		if isPotato(id) {
			n++
			if math.Abs(it.P.X-NG.X) > 4 || math.Abs(it.P.Z-NG.Z) > 5 {
				t.Fatalf("картошка не в гараже соседа: %+v", it.P)
			}
		}
	}
	if n == 0 {
		t.Fatal("баба Нюра так и не уронила картошку")
	}
}

func TestGearboxBoltsVisible(t *testing.T) {
	gm := newTestGame()
	s := gm.st
	// ставим всё до КПП и стартер
	for pass := 0; pass < 40; pass++ {
		for _, d := range Parts {
			if d.View == ViewEngine && !s.In(d.ID) && len(s.MissingReq(d.ID)) == 0 {
				s.Install(d.ID)
				if d.ID != "gearbox" {
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
				}
			}
		}
	}
	gb := PartByID["gearbox"]
	// болты не внутри других деталей двигателя
	for i, b := range gb.BoltList() {
		for _, d := range Parts {
			if d.View != ViewEngine || d.ID == "gearbox" {
				continue
			}
			h := d.S.Half()
			if math.Abs(b.P.X-d.C.X) < h.X && math.Abs(b.P.Y-d.C.Y) < h.Y && math.Abs(b.P.Z-d.C.Z) < h.Z {
				t.Fatalf("болт КПП %d спрятан внутри «%s»", i, d.Name)
			}
		}
	}
	// каждый болт ловится прицелом сбоку
	ep, _ := gm.enginePose()
	for i, b := range gb.BoltList() {
		w := ep.ToWorld(b.P)
		side := ep.Rot(b.N)
		from := w.Add(side.Mul(1.0)).Add(V3{0, 0.5, 0})
		lookAt(gm, from, w)
		tg := gm.raycast()
		if tg.Kind != TBolt || tg.ID != "gearbox" || tg.Bolt != i {
			t.Fatalf("болт КПП %d не под прицелом: %+v", i, tg)
		}
	}
}

func TestDrunkInjector(t *testing.T) {
	gm := newTestGame()
	gm.drunk = newDrunk(gm.world)
	s := gm.st
	assembleAll(t, &State{CarData: s.CarData})
	s.Oil, s.Coolant, s.Brake, s.Fuel, s.Battery = OilCap, CoolantCap, BrakeCap, 20, 1
	s.Mixture, s.Timing = 0.5, 12 // карбюратор расстроен
	if _, ok := s.Items["injector"]; ok || !s.P["injector"].Missing {
		t.Fatal("инжектор должен быть только у Толика")
	}
	s.Money = 1000
	gm.talkTo(2) // предложение
	gm.talkTo(2) // покупка
	if !s.DrunkSold || s.Money != 1000-injectorPrice {
		t.Fatalf("покупка у Толика не прошла: money=%d", s.Money)
	}
	if gm.held != "injector" {
		t.Fatalf("после покупки инжектор должен быть в руках, а в руках: %q", gm.held)
	}
	// нельзя поставить, пока стоит карбюратор
	gm.held = "injector"
	delete(s.Items, "injector")
	gm.tryInstall()
	if s.In("injector") {
		t.Fatal("инжектор встал вместе с карбюратором")
	}
	// снимаем то, что держится на карбюраторе, и сам карбюратор
	for _, id := range []string{"air_filter", "fuel_line", "carburetor"} {
		s.Remove(id)
	}
	gm.held = "injector"
	gm.tryInstall()
	if !s.In("injector") {
		t.Fatal("инжектор не встал вместо карбюратора")
	}
	for i := range s.P["injector"].Bolts {
		s.P["injector"].Bolts[i] = 8
	}
	// топливный шланг и фильтр ставятся на инжектор
	for _, id := range []string{"fuel_line", "air_filter"} {
		if m := s.MissingReq(id); len(m) > 0 {
			t.Fatalf("%s не ставится на инжектор: %v", id, m)
		}
		s.Install(id)
		for i := range s.P[id].Bolts {
			s.P[id].Bolts[i] = 8
		}
	}
	if deps := s.Dependents("injector"); len(deps) == 0 {
		t.Fatal("с инжектора можно снять, не снимая шланг")
	}
	// заводится без настройки смеси и без подсоса
	c := &gm.car
	c.Ignition = true
	started := false
	for i := 0; i < 600 && !started; i++ {
		gm.engineTick(1.0/60, true)
		gm.physStep(1.0 / 60)
		started = c.Running
	}
	if !started {
		t.Fatalf("с инжектором не завёлся, q=%.2f", gm.engineQuality())
	}
}

func TestPunchNeighbor(t *testing.T) {
	gm := newTestGame()
	gm.drunk = newDrunk(gm.world)
	nb := gm.neighbor
	from := V3{nb.X, 1.68, nb.Z - 1.0}
	lookAt(gm, from, V3{nb.X, 1.2, nb.Z})
	x0 := nb.Z
	gm.punch()
	if nb.Hit <= 0 || nb.Z <= x0 {
		t.Fatal("сосед не отреагировал на удар")
	}
}

func TestTrunkStorageAndCabinDoor(t *testing.T) {
	gm := newTestGame()
	s := gm.st
	// машину — на открытое место
	rd := gm.world.Road[100]
	gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.3
	cp := gm.car.Pose()
	// закрытый багажник — не кладётся
	gm.held = "can_fuel"
	delete(s.Items, "can_fuel")
	in := cp.ToWorld(V3{0, 0.7, -1.6})
	stand := cp.ToWorld(V3{0, 0, -3.2})
	lookAt(gm, V3{stand.X, 1.6, stand.Z}, in)
	gm.dropHeld(true)
	if it := s.Items["can_fuel"]; it == nil || it.Car {
		t.Fatal("в закрытый багажник положить не должно")
	}
	// открыли — кладётся и едет с машиной
	gm.held = "can_fuel"
	delete(s.Items, "can_fuel")
	s.TrunkOpen = 1
	gm.dropHeld(true)
	it := s.Items["can_fuel"]
	if it == nil || !it.Car {
		t.Fatal("канистра не легла в открытый багажник")
	}
	before := gm.itemPose(it).P
	gm.car.X += 50
	after := gm.itemPose(it).P
	if math.Abs(after.X-before.X-50) > 0.01 {
		t.Fatal("вещь в багажнике не едет вместе с машиной")
	}
	// достаём обратно
	cp = gm.car.Pose()
	stand = cp.ToWorld(V3{0, 0, -3.0})
	lookAt(gm, V3{stand.X, 1.6, stand.Z}, after)
	if tg := gm.raycast(); tg.Kind != TItem || tg.ID != "can_fuel" {
		t.Fatalf("канистру в багажнике не видно под прицелом: %+v", tg)
	}
	// дверь изнутри
	gm.inCar = true
	gm.lookYaw, gm.lookP = -1.0, -0.2 // влево-вперёд, на дверь водителя
	o, d := gm.cabinRay()
	if ot, ok := gm.openAt(o, d); !ok || ot.ID != "door_l" {
		t.Fatalf("дверь водителя изнутри не под прицелом: %+v", ot)
	}
	// сдвиг на сиденье меняет точку обзора
	o1, _ := gm.cabinRay()
	gm.seatX = 0.15
	o2, _ := gm.cabinRay()
	if o1.Dist2D(o2) < 0.1 {
		t.Fatal("сдвиг на сиденье не работает")
	}
}
