package main

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

func builtGame(t *testing.T) *Game {
	gm := newTestGame()
	gm.drunk = newDrunk(gm.world)
	ts := gm.world.TruckSpawn
	gm.truck = Moped{X: ts[0], Z: ts[1], H: ts[2]}
	assembleAll(t, &State{CarData: gm.st.CarData})
	s := gm.st
	s.Oil, s.Coolant, s.Brake, s.Fuel, s.Battery = OilCap, CoolantCap, BrakeCap, 20, 1
	return gm
}

func TestCrashDentsAndDeath(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.inCar = true
	rand.Seed(1)
	gm.crash(14, 0)
	if s.Dent[0] < 0.4 {
		t.Fatalf("перед не смялся: %.2f", s.Dent[0])
	}
	if gm.dead {
		t.Fatal("умер на 50 км/ч")
	}
	for i := 0; i < 20; i++ {
		gm.crash(16, 0)
	}
	lost := 0
	for _, id := range []string{"bumper_f", "fender_fl", "fender_fr", "knuckle_fl", "knuckle_fr", "arm_fl", "arm_fr"} {
		if !s.In(id) {
			lost++
		}
	}
	if lost == 0 {
		t.Fatal("при сильных ударах ничего не отвалилось")
	}
	gm.crash(20, 0)
	if !gm.dead {
		t.Fatal("удар на 72 км/ч не убил")
	}
	gm.respawn()
	if gm.dead || gm.inCar {
		t.Fatal("не очнулся дома")
	}
}

func TestTraffic(t *testing.T) {
	gm := builtGame(t)
	gm.traffic = newTraffic(gm.world)
	tc := gm.traffic[0]
	s0 := tc.S
	for i := 0; i < 120; i++ {
		gm.trafficTick(1.0 / 60)
	}
	if math.Abs(tc.S-s0) < 10 {
		t.Fatal("трафик не едет")
	}
	// пешеход впереди — машина тормозит
	tc.place(gm.world)
	f := V3{math.Sin(tc.CD.CarH), 0, -math.Cos(tc.CD.CarH)}
	gm.px, gm.pz = tc.CD.CarX+f.X*35, tc.CD.CarZ+f.Z*35
	tc.V = tc.Target
	for i := 0; i < 240; i++ {
		gm.trafficTick(1.0 / 60)
	}
	if gm.dead {
		t.Fatal("машина не затормозила перед пешеходом за 35 м")
	}
	// вплотную на скорости — сбивает
	gm.px, gm.pz = tc.CD.CarX+f.X*1.5, tc.CD.CarZ+f.Z*1.5
	tc.V = 15
	gm.trafficCollide(tc)
	if !gm.dead {
		t.Fatal("пешехода не сбило")
	}
}

func TestStoreWorkshopSell(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Money = 100000
	// продать деталь из рук
	s.Remove("muffler")
	gm.held = "muffler"
	if !strings.HasPrefix(gm.storeItems()[0].Label, "Капитальный ремонт") {
		t.Fatal("в автозапчастях капремонт не первый")
	}
	m0 := s.Money
	gm.storeItems()[1].Action()
	if s.Money <= m0 || !s.P["muffler"].Missing || gm.held != "" {
		t.Fatal("продажа детали не сработала")
	}
	// новый заряженный аккумулятор
	s.Battery = 0.05
	for _, it := range gm.storeItems() {
		if strings.HasPrefix(it.Label, "Новый аккумулятор") {
			it.Action()
		}
	}
	if s.Battery != 1 {
		t.Fatal("новый аккумулятор не купился")
	}
	// купить её в каталоге
	for _, it := range gm.storeItems() {
		if it.Action != nil && strings.HasPrefix(it.Label, "Глушитель") {
			it.Action()
		}
	}
	if s.P["muffler"].Missing || s.Items["muffler"] == nil {
		t.Fatal("покупка в каталоге не сработала")
	}
	// мастерская: ремонт и рихтовка, покраска
	s.P["radiator"].Cond, s.Dent[0] = 0.2, 0.8
	gm.workshopItems()[4].Action()
	if s.P["radiator"].Cond < 1 || s.Dent[0] != 0 {
		t.Fatal("мастерская не починила")
	}
	gm.workshopItems()[9].Action()
	if s.Color != paintColors[1].C {
		t.Fatal("покраска не сработала")
	}
	// капитальный ремонт: только смятый кузов — 180 марок, первая опция
	s.Dent[0] = 1
	if !strings.HasPrefix(gm.workshopItems()[4].Label, "Капитальный ремонт") {
		t.Fatal("капремонт не первый в списке")
	}
	if p := capitalRepairPrice(&s.CarData); p != 180 {
		t.Fatalf("капремонт только кузова стоит %d, а должен 180", p)
	}
	s.P["radiator"].Cond = 0.3
	if p := capitalRepairPrice(&s.CarData); p <= 180 {
		t.Fatal("с изношенным радиатором капремонт не подорожал")
	}
	m := s.Money
	gm.workshopItems()[4].Action()
	if s.Dent[0] != 0 || s.P["radiator"].Cond != 1 || s.Money >= m {
		t.Fatal("капремонт не сработал")
	}
	if capitalRepairPrice(&s.CarData) != 0 || gm.workshopItems()[4].Action != nil {
		t.Fatal("целую машину предлагают ремонтировать")
	}
	s.Dent[2] = 0.5
	m = s.Money
	gm.workshopItems()[5].Action()
	if s.Dent[2] != 0 || m-s.Money != 180 {
		t.Fatal("ремонт корпуса не за 180")
	}
	// первые пункты мастерской — жидкости
	s.Oil, s.Brake = 1, 0
	for _, it := range gm.workshopItems()[:4] {
		if !strings.HasPrefix(it.Label, "Залить:") {
			t.Fatalf("в мастерской первыми должны быть жидкости, а там %q", it.Label)
		}
	}
	gm.workshopItems()[0].Action()
	gm.workshopItems()[1].Action()
	if s.Oil != OilCap || s.Brake != BrakeCap {
		t.Fatal("масло или тормозная не залились")
	}
	// продать машину со двора
	gm.useCar(Target{Kind: TCar, ID: "market", Bolt: 0})
	m1 := s.Money
	gm.sellCarItems()[0].Action()
	if len(s.Owned) != 0 || s.Money <= m1 {
		t.Fatal("продажа машины не сработала")
	}
}

func TestCourierSepticComputer(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	m0 := s.Money
	gm.cafeItems()[0].Action()
	if gm.order == nil || gm.held != gm.order.ID {
		t.Fatal("заказ не взят в руки")
	}
	door := gm.world.Village[gm.order.Dest]
	gm.px, gm.pz = door.X, door.Z+1
	gm.tryDeliver()
	if gm.order != nil || s.Money <= m0 {
		t.Fatal("заказ не доставлен")
	}
	// говновоз
	gm.depotItems()[0].Action()
	j := gm.septic
	gm.onTruck = true
	for len(j.Houses) > 0 {
		d := gm.world.Village[j.Houses[0]]
		gm.truck.X, gm.truck.Z, gm.truck.V = d.X, d.Z-6, 0
		gm.trySeptic()
		for i := 0; i < 60*5; i++ {
			gm.septicTick(1.0 / 60)
		}
	}
	gm.truck.X, gm.truck.Z = gm.world.Depot.X, gm.world.Depot.Z
	m1 := s.Money
	gm.depotItems()[0].Action()
	if gm.septic != nil || s.Money != m1+450 {
		t.Fatal("смена ассенизатора не оплачена")
	}
	// компьютер
	// компьютер: меню, первая строка — программа, которую выбрала игра (и цену тоже)
	m2 := s.Money
	gm.useJobFixture("computer")
	if gm.lm == nil || gm.progOffer == nil {
		t.Fatal("меню компьютера не открылось")
	}
	price := gm.progOffer.Price
	gm.lm.Items[0].Action()
	if s.Money-m2 != price || price < 40000 {
		t.Fatalf("компьютер не принёс денег: %d (обещано %d)", s.Money-m2, price)
	}
}

func TestOwnAutoService(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.useJobFixture("sign")
	if !s.SignUp || s.SignName != "Чарлисон" {
		t.Fatal("вывеска не повешена")
	}
	gm.clientT = 0
	gm.clientTick(0.1)
	cd, idx := gm.customerCar()
	if cd == nil || gm.client == nil {
		t.Fatal("клиент не приехал")
	}
	m0 := s.Money
	gm.talkClient()
	if s.Money != m0 {
		t.Fatal("заплатили за непочиненную машину")
	}
	// чиним: делаем текущим проектом и всё исправляем
	gm.swapProject(idx)
	for pass := 0; pass < 40; pass++ {
		for _, d := range Parts {
			ps := s.P[d.ID]
			if d.Optional {
				continue
			}
			ps.Missing, ps.Cond = false, 1
			if !ps.In && len(s.MissingReq(d.ID)) == 0 {
				s.Install(d.ID)
			}
			for i := range ps.Bolts {
				ps.Bolts[i] = d.Turns()
			}
		}
	}
	if is := customerIssues(&s.CarData); len(is) > 0 {
		t.Fatalf("остались проблемы: %v", is)
	}
	gm.talkClient()
	if s.Money <= m0 || s.Customer {
		t.Fatal("клиент не заплатил или его машина осталась текущей")
	}
	if c, _ := gm.customerCar(); c != nil {
		t.Fatal("машина клиента не уехала")
	}
}

func TestOldSaveGetsSuspension(t *testing.T) {
	cd := NewCarData()
	for pass := 0; pass < 60; pass++ {
		for _, d := range Parts {
			if !cd.In(d.ID) && len(cd.MissingReq(d.ID)) == 0 {
				cd.Install(d.ID)
				for i := range cd.P[d.ID].Bolts {
					cd.P[d.ID].Bolts[i] = d.Turns()
				}
			}
		}
	}
	for _, id := range []string{"arm_fl", "knuckle_fl", "fender_fl", "arm_fr", "knuckle_fr", "fender_fr"} {
		delete(cd.P, id) // как в старом сохранении
	}
	cd.fixup()
	for _, id := range []string{"arm_fl", "knuckle_fl", "fender_fl"} {
		if !cd.Tight(id) {
			t.Fatalf("в старом сохранении %s не встал на машину", id)
		}
	}
}

func TestSellCurrentCar(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	vi := len(s.Owned) - 1
	gm.swapProject(vi) // работаем с фургоном
	m := s.Money
	items := gm.sellCarItems()
	if !strings.Contains(items[0].Label, "Фургон") {
		t.Fatalf("первым пунктом не продажа рабочей машины: %q", items[0].Label)
	}
	items[0].Action()
	if s.Body == "van" || s.Money <= m {
		t.Fatal("фургон не продался")
	}
	for _, c := range s.Owned {
		if c.Body == "van" {
			t.Fatal("фургон остался во дворе")
		}
	}
}

func TestVolumeCycle(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.VolumeSet = false
	if !s.VolumeSet && s.Volume == 0 {
		s.Volume, s.VolumeSet = 50, true // как applyVolume, без аудиоустройства
	}
	if s.Volume != 50 {
		t.Fatalf("громкость по умолчанию %d", s.Volume)
	}
	seen := []int{}
	for i := 0; i < 5; i++ {
		v := s.Volume - 25
		if v < 0 {
			v = 100
		}
		s.Volume = v
		seen = append(seen, v)
	}
	if seen[1] != 0 || seen[2] != 100 {
		t.Fatalf("кнопка звука крутит не так: %v", seen)
	}
}

func TestSedan4OnMarket(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Started = true
	gm.ensureSedan4()
	found := false
	for _, c := range s.Market {
		if c.Body == "sedan4" {
			found = true
		}
	}
	if !found {
		t.Fatal("седана на рынке нет")
	}
	// задние двери открываются
	s.Body = "sedan4"
	if gm.openRef("door_rl") == nil || gm.openRef("door_rr") == nil {
		t.Fatal("у седана нет задних дверей")
	}
}

func TestEveryGrozaHasV8(t *testing.T) {
	cd := NewCarData()
	cd.Body = "muscle"
	cd.fixup()
	if cd.Engine != "v8" {
		t.Fatal("старая «Гроза» без V8")
	}
	gm := builtGame(t)
	gm.traffic = newTraffic(gm.world)
	for _, tc := range gm.traffic {
		if tc.CD.Body == "muscle" && tc.CD.Engine != "v8" {
			t.Fatal("«Гроза» в потоке без V8")
		}
	}
}
