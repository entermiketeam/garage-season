package main

import "testing"

func TestWagonOnMarket(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Started = true
	gm.ensureWagon()
	found := false
	for _, c := range s.Market {
		if c.Body == "wagon" {
			found = true
		}
	}
	if !found {
		t.Fatal("универсала на рынке нет")
	}
	s.Body = "wagon"
	if gm.openRef("door_rl") == nil || !fourDoor(s.Body) {
		t.Fatal("у универсала нет задних дверей")
	}
	s.TrunkOpen = 1
	_, h, _, ok := gm.trunkSpace()
	if !ok || h.Y < 0.25 {
		t.Fatalf("багажник универсала должен быть высоким: %v %v", ok, h)
	}
}

func TestCarGetsDirtyAndWashes(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	c := &gm.car
	gm.inCar = true
	c.onRoad = false
	c.V = 15
	for i := 0; i < 60*20; i++ { // 20 с по пустыне на 54 км/ч
		gm.grimeTick(1.0 / 60)
	}
	if s.Grime < 0.5 {
		t.Fatalf("после 300 м по песку машина почти чистая: %.2f", s.Grime)
	}
	s.Money = 100
	gm.washCar()
	if s.Grime != 0 || s.Money != 100-washPrice {
		t.Fatalf("мойка не сработала: грязь %.2f, деньги %d", s.Grime, s.Money)
	}
}

func TestFloatingItemsFall(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	// баллончик повис в багажнике над полом — должен лечь на пол
	s.Items["spray_test"] = &Item{P: V3{-0.45, 1.2, -1.45}, Car: true}
	// деталь на полке стеллажа должна остаться на полке
	var shelfID string
	var shelfY float64
	for id, it := range s.Items {
		if !it.Car && it.P.Y > 0.3 {
			shelfID, shelfY = id, it.P.Y
			break
		}
	}
	gm.settleAll()
	if y := s.Items["spray_test"].P.Y; y > trunkFloorY+spraySize.Y/2+0.01 {
		t.Fatalf("баллончик висит в воздухе: y=%.2f", y)
	}
	if shelfID != "" && s.Items[shelfID].P.Y != shelfY {
		t.Fatalf("«%s» упал с полки: %.2f → %.2f", shelfID, shelfY, s.Items[shelfID].P.Y)
	}
	// установленных деталей без опоры у собранной машины нет
	if u := unsupportedParts(&s.CarData); len(u) > 0 {
		t.Fatalf("детали без опоры: %v", u)
	}
}

func TestBrokenLightsState(t *testing.T) {
	cd := NewCarData()
	if lightState(cd, 1, false, 0) != lightOK {
		t.Fatal("у целой машины фара не целая")
	}
	cd.Dent = [4]float64{0.4, 0, 0, 0}
	if lightState(cd, 1, false, 0) != lightCracked {
		t.Fatal("после среднего удара фара должна треснуть")
	}
	cd.Dent = [4]float64{1, 0.17, 1, 0} // как у «Усатсумы»
	if lightState(cd, 1, false, 0) != lightBroken || lightState(cd, -1, false, 0) != lightBroken {
		t.Fatal("после сильного удара спереди обе фары должны быть разбиты")
	}
	if lightState(cd, 1, true, 0) != lightOK {
		t.Fatal("задний фонарь от лёгкого удара сзади не бьётся")
	}
}
