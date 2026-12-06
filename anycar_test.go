package main

import (
	"math"
	"testing"
)

func TestEveryCarHasRopeAndAutoSwap(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	s.Market = genMarket(gm.world, 3)
	s.fixup()
	for _, c := range append(append([]*CarData{&s.CarData}, s.Owned...), s.Market...) {
		if it := c.Items["rope"]; it == nil || !it.Car {
			t.Fatalf("у «%s» нет троса в багажнике", c.Name)
		}
	}
	// подходим к фургону — он сам становится текущим, без R
	vi := len(s.Owned) - 1
	_ = s.Owned[vi]
	gm.car.Running = true // приехал на машине и не заглушил — всё равно переключаемся
	gm.target = Target{Kind: TCar, ID: "owned", Bolt: vi, Dist: 3.5}
	if !gm.autoSwap(V3{}, V3{0, 0, 1}, false) || s.Body != "van" {
		t.Fatal("фургон не стал текущим при подходе")
	}
	// деталь из рук переходит на машину, у которой её нет
	ui := 0
	us := s.Owned[ui]
	us.Remove("muffler")
	us.P["muffler"].Missing = true
	s.Remove("muffler")
	gm.held = "muffler"
	gm.target = Target{Kind: TCar, ID: "owned", Bolt: ui, Dist: 2}
	if !gm.autoSwap(V3{}, V3{0, 0, 1}, false) || s.Name != "Усатсума" {
		t.Fatal("не переключились на Усатсуму с глушителем в руках")
	}
	if gm.held != "muffler" || s.P["muffler"].Missing || !s.Owned[ui].P["muffler"].Missing {
		t.Fatal("глушитель не перешёл на новую машину")
	}
}

func TestTowWithAnyCarAndAbandoned(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Started = true
	gm.px, gm.pz = gm.world.G.X, gm.world.G.Z
	gm.abandonTick(0.1)
	if len(s.Abandoned) == 0 {
		t.Fatal("брошенные машины не появились")
	}
	// цепляем брошенную машину тросом прямо к седану
	c := &gm.car
	rd := gm.world.Road[150]
	c.X, c.Z, c.H = rd[0], rd[1], 0
	ab := s.Abandoned[0]
	back := c.Pose().ToWorld(V3{0, 0, -7.5})
	ab.CarX, ab.CarZ, ab.CarH = back.X, back.Z, c.H
	gm.held = "rope"
	gm.attachTow(Target{Kind: TCar, ID: "current"})
	gm.attachTow(Target{Kind: TCar, ID: "abandoned", Bolt: 0})
	if !ab.Towed || ab.Abandoned || len(s.Owned) == 0 || s.Owned[len(s.Owned)-1] != ab {
		t.Fatal("брошенная машина не прицепилась к седану")
	}
	for i := 0; i < 200; i++ {
		c.V = 5
		gm.physStep(1.0 / 60)
		gm.towTick(1.0 / 60)
	}
	if !ab.Towed || gm.hitchPoint().Dist2D(towPoint(ab)) > ropeLen+0.3 {
		t.Fatal("седан не тянет машину на тросе")
	}
}

// трос «фаркоп к фаркопу»: сначала R по фургону (он тянет), потом R по пикапу, стоящему задом к нему;
// текущей при этом была сама буксируемая машина (трос взяли из её кузова)
func TestTowHitchToHitch(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	vi := len(s.Owned) - 1
	van := s.Owned[vi]
	c := &gm.car
	rd := gm.world.Road[150]
	c.X, c.Z, c.H = rd[0], rd[1], 0
	vp := carPose(c.X, c.Z, c.H).ToWorld(V3{0, 0, -6.5}) // фургон сзади, фаркоп к фаркопу
	van.CarX, van.CarZ, van.CarH = vp.X, vp.Z, math.Pi
	gm.held = "rope"
	delete(s.Items, "rope")
	gm.attachTow(Target{Kind: TCar, ID: "owned", Bolt: vi}) // первый конец — на фаркоп фургона
	if !gm.ropeTied || gm.held != "rope" {
		t.Fatal("первый конец не привязался")
	}
	gm.attachTow(Target{Kind: TCar, ID: "current"}) // второй — на фаркоп седана
	if s.Body != "van" {
		t.Fatal("тянуть должен фургон, а он не стал текущим")
	}
	tw := gm.towed()
	if tw == nil || !tw.TowRear || gm.held != "" {
		t.Fatal("седан не на тросе за фаркоп")
	}
	for i := 0; i < 300; i++ {
		c.V = 5
		gm.physStep(1.0 / 60)
		gm.towTick(1.0 / 60)
	}
	if gm.towed() == nil || gm.hitchPoint().Dist2D(towPoint(tw)) > ropeLen+0.3 {
		t.Fatal("фургон не тянет седан за фаркоп")
	}
}

// машина на тросе: стоит посмотреть на неё — трос убирается, и её можно чинить
func TestSwapToTowedCar(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	vi := len(s.Owned) - 1
	s.Owned[vi].Towed = true
	delete(s.Items, "rope") // трос сейчас натянут
	gm.target = Target{Kind: TCar, ID: "owned", Bolt: vi, Dist: 2}
	for i := 0; i < 600; i++ { // долго смотрим — трос держится
		gm.target = Target{Kind: TCar, ID: "owned", Bolt: vi, Dist: 2}
		if gm.autoSwap(V3{}, V3{0, 0, 1}, false) || gm.towed() == nil {
			t.Fatal("посмотрел на машину на тросе — а трос отцепился")
		}
	}
	gm.target = Target{Kind: TCar, ID: "owned", Bolt: vi, Dist: 2}
	swapped := gm.autoSwap(V3{}, V3{0, 0, 1}, true) // клик — отцепить и чинить
	if !swapped || s.Body != "van" || gm.towed() != nil {
		t.Fatal("на машину на тросе так и не переключились")
	}
	if it := s.Owned[len(s.Owned)-1].Items["rope"]; it == nil || !it.Car {
		t.Fatal("трос не вернулся в багажник машины, которая тянула")
	}
}

func TestPartsNotStuckUnderCar(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Remove("spark2")
	s.Items["spark2"] = &Item{P: V3{gm.car.X, 0.01, gm.car.Z}} // прямо под машиной
	gm.pushItemsFromUnderCars()
	l := gm.car.Pose().ToLocal(s.Items["spark2"].P)
	if l.X*l.X < 1.0 {
		t.Fatalf("свеча так и осталась под машиной: %+v", l)
	}
}

// отцепили буксир, а в багажнике уже лежит свой трос — ни один не должен пропасть
func TestRopeNotLostOnDetach(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	s.fixup() // у седана свой трос в багажнике
	vi := len(s.Owned) - 1
	s.Owned[vi].Towed = true
	gm.stowTow()
	gm.giveVan()
	s.Owned[vi].Towed = true
	gm.detachTow(false)
	n := 0
	for id := range s.Items {
		if isRope(id) {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("тросов у машины %d, а должно быть 3 (свой + два отцепленных)", n)
	}
}

// эвакуатор не ставит машину внутрь другой, уже стоящей в гараже
func TestTowHomeNotIntoOtherCar(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	van := s.Owned[len(s.Owned)-1]
	van.CarX, van.CarZ = gm.world.ParkX, gm.world.ParkZ
	gm.car.X, gm.car.Z = 300, 300
	gm.towHome()
	if d := math.Hypot(gm.car.X-van.CarX, gm.car.Z-van.CarZ); d < 3 {
		t.Fatalf("эвакуатор поставил машину в фургон: %.1f м", d)
	}
}

// аккумуляторы можно переставлять между машинами, заряд едет вместе с ними
func TestSwapBatteriesBetweenCars(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	vi := len(s.Owned) - 1
	van := s.Owned[vi]
	// у седана аккумулятор заряжен, у фургона сел
	s.Battery, van.Battery = 1, 0.05
	// снимаем оба: свой у фургона лежит рядом, седанный — в руках
	for i := range van.P["battery"].Bolts {
		van.P["battery"].Bolts[i] = 0
	}
	van.Remove("battery")
	van.Items["battery"] = &Item{P: V3{van.CarX + 1.5, 0.1, van.CarZ}}
	for i := range s.P["battery"].Bolts {
		s.P["battery"].Bolts[i] = 0
	}
	s.Remove("battery")
	gm.held = "battery"
	if !gm.heldFits(van) {
		t.Fatal("с аккумулятором в руках к фургону не переключиться")
	}
	gm.swapProject(vi) // подошли к фургону с аккумулятором в руках
	if s.Body != "van" || gm.held != "battery" {
		t.Fatal("аккумулятор не перешёл на фургон")
	}
	if s.Battery != 1 {
		t.Fatalf("заряд не переехал с аккумулятором: %.2f", s.Battery)
	}
	sedan := s.Owned[vi]
	if sedan.Items["battery"] == nil || sedan.Battery != 0.05 || sedan.P["battery"].In {
		t.Fatal("севший аккумулятор фургона не стал аккумулятором седана")
	}
	s.Install("battery")
	if !s.In("battery") {
		t.Fatal("в фургон не ставится")
	}
}
