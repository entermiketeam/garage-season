package main

import "testing"

func TestDragRace(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	w := gm.world
	if w.DragDir.X == 0 {
		t.Fatal("драг-полоса не построена")
	}
	if !w.onRoad(w.DragA.X+200, w.DragA.Z) {
		t.Fatal("полоса не считается дорогой")
	}
	s.Money = 10000
	gm.startRace(RaceDrag, dragRivals[1])
	rc := gm.race
	if rc == nil || s.Money != 9000 {
		t.Fatal("ставка не принята")
	}
	c := &gm.car
	c.X, c.Z, c.V, c.H = rc.Start.X-3, rc.Start.Z, 0, 0
	gm.inCar = true
	gm.raceTick(0.1)
	if rc.Phase != PhaseCount {
		t.Fatal("отсчёт не начался у черты")
	}
	for i := 0; i < 40; i++ {
		gm.raceTick(0.1)
	}
	if rc.Phase != PhaseGo {
		t.Fatal("зелёный не загорелся")
	}
	// игрок мгновенно у финиша — побеждает
	c.X = rc.Start.X + dragLen + 1
	gm.raceTick(0.1)
	if rc.Phase != PhaseDone || s.Money != 9000+2000 {
		t.Fatalf("победа не засчитана: фаза %d, деньги %d", rc.Phase, s.Money)
	}
	// фальстарт
	gm.race = nil
	gm.startRace(RaceDrag, dragRivals[0])
	rc = gm.race
	c.X, c.Z, c.V = rc.Start.X-3, rc.Start.Z, 0
	gm.raceTick(0.1)
	c.X = rc.Start.X + 3
	gm.raceTick(0.1)
	if rc.Phase != PhaseDone {
		t.Fatal("фальстарт не пойман")
	}
	// уличная: соперник едет по трассе и финиширует
	gm.race = nil
	gm.startRace(RaceStreet, dragRivals[0])
	rc = gm.race
	c.X, c.Z, c.V = rc.Start.X, rc.Start.Z, 0
	for i := 0; i < 2000 && rc.Phase != PhaseDone; i++ {
		gm.raceTick(0.1)
	}
	if rc.Phase != PhaseDone || rc.OTime == 0 {
		t.Fatal("соперник не доехал до финиша уличной гонки")
	}
}

func TestBikesAtHome(t *testing.T) {
	gm := builtGame(t)
	gm.initBikes()
	if len(gm.st.Bikes) != 4 {
		t.Fatalf("у дома %d видов транспорта, а должно быть 4", len(gm.st.Bikes))
	}
	b := gm.st.Bikes[0]
	gm.px, gm.pz = b.X, b.Z+0.5
	if gm.nearBike() != 0 {
		t.Fatal("велосипед рядом не найден")
	}
	for _, x := range gm.st.Bikes {
		if bx, bz := x.X, x.Z; gm.world.pushCircle(&bx, &bz, 0.35, 1.5) {
			t.Fatalf("%s стоит внутри стены", bikeKinds[x.Kind].Name)
		}
	}
}

// на скейте, самокате и остальном можно уехать с песка у дома
func TestBikesMoveOnSand(t *testing.T) {
	for k := range bikeKinds {
		b := &Bike{Kind: k}
		kk := bikeKinds[k]
		// тот же расчёт, что в updateBike, на песке с зажатой W
		for i := 0; i < 300; i++ {
			drag := 0.25 + 0.015*b.V*b.V + 0.35 + 0.02*b.V*b.V
			if k == BikeSkate || k == BikeScooter {
				drag += 0.35
			}
			b.V += kk.Acc * (1 - b.V/kk.Max) / 60
			b.V = maxF(0, b.V-drag/60)
		}
		if b.V < 1.5 {
			t.Fatalf("%s не едет по песку: %.1f м/с", kk.Name, b.V)
		}
	}
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
