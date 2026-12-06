package main

import "testing"

// Полная сборка в порядке зависимостей должна быть возможна.
func assembleAll(t *testing.T, s *State) {
	for pass := 0; pass < 100; pass++ {
		progress := false
		for _, d := range Parts {
			if s.In(d.ID) || len(s.MissingReq(d.ID)) > 0 {
				continue
			}
			s.Install(d.ID)
			for i := range s.P[d.ID].Bolts {
				s.P[d.ID].Bolts[i] = d.Turns()
			}
			progress = true
		}
		if !progress {
			break
		}
	}
	for _, d := range Parts {
		if d.Optional {
			continue // по желанию: инжектор, турбина, обвесы
		}
		if !s.Tight(d.ID) {
			t.Fatalf("не удалось собрать %s, не хватает %v", d.ID, s.MissingReq(d.ID))
		}
	}
}

func TestAssemblyAndDrive(t *testing.T) {
	gm := &Game{st: NewState(), flags: map[string]bool{}}
	gm.world = NewWorld()
	gm.world.LayoutItems(gm.st)
	gm.parkInGarage()
	s := gm.st
	assembleAll(t, s)
	s.Oil, s.Coolant, s.Brake, s.Fuel, s.Battery = OilCap, CoolantCap, BrakeCap, 20, 1
	s.Mixture, s.Timing = 2.5, 12

	// снять деталь с зависимостями нельзя
	if len(s.Dependents("crankshaft")) == 0 {
		t.Fatal("у коленвала должны быть зависимые детали")
	}

	c := &gm.car
	c.Ignition, c.Choke = true, true
	ok, why := gm.engineCanRun()
	if !ok {
		t.Fatal(why)
	}
	// крутим стартером, пока не заведётся (симулируем без клавиатуры)
	for i := 0; i < 600 && !c.Running; i++ {
		c.Cranking = true
		gm.physStep(1.0 / 60)
		if c.RPM > 120 && gm.engineQuality() > 0.2 {
			c.Running = true
			c.RPM = 750
		}
	}
	c.Cranking = false
	if !c.Running {
		t.Fatalf("двигатель не завёлся, rpm=%.0f q=%.2f", c.RPM, gm.engineQuality())
	}
	for i := 0; i < 120; i++ {
		gm.physStep(1.0 / 60)
	}
	t.Logf("холостой ход: %.0f об/мин", c.RPM)
	if c.RPM < 500 || c.RPM > 1300 {
		t.Fatalf("плохие холостые: %.0f", c.RPM)
	}
	// трогаемся на 1-й
	// машина в гараже: выедем задом? нет — ставим на дорогу
	rd := gm.world.Road[0]
	c.X, c.Z, c.H = rd[0], rd[1], 0
	c.Handbrake = false
	c.Clutch = 1
	c.Gear = 2
	c.Throttle = 0.5
	for i := 0; i < 60*8; i++ {
		c.Clutch = approach(c.Clutch, 0, 0.6/60)
		gm.physStep(1.0 / 60)
		if !c.Running {
			t.Fatalf("заглох при трогании на %d кадре, rpm=%.0f", i, c.RPM)
		}
	}
	t.Logf("через 8 с: %.1f км/ч, %.0f об/мин", c.V*3.6, c.RPM)
	if c.V < 3 {
		t.Fatal("машина не поехала")
	}
}
