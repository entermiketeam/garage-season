package main

import (
	"math"
	"testing"
)

func startEngine(t *testing.T, gm *Game) {
	c := &gm.car
	c.Ignition, c.Choke = true, true
	gm.st.Temp = 70
	for i := 0; i < 600 && !c.Running; i++ {
		gm.engineTick(1.0/60, true)
		gm.physStep(1.0 / 60)
	}
	if !c.Running {
		t.Fatal("мотор не завёлся")
	}
	c.Choke = false
}

func TestRampJump(t *testing.T) {
	gm := builtGame(t)
	r := gm.world.Ramps[len(gm.world.Ramps)-1]
	f := V3{math.Sin(r.H), 0, -math.Cos(r.H)}
	c := &gm.car
	start := V3{r.X, 0, r.Z}.Sub(f.Mul(r.L/2 + 6))
	c.X, c.Z, c.H, c.V = start.X, start.Z, r.H, 24
	flew, maxY := false, 0.0
	for i := 0; i < 60*4; i++ {
		c.Throttle = 0
		gm.physStep(1.0 / 60)
		if c.Air {
			flew = true
		}
		maxY = math.Max(maxY, c.Y)
	}
	if !flew || maxY < r.Top {
		t.Fatalf("с трамплина не полетел: полёт %v, высота %.2f", flew, maxY)
	}
	if c.Air || c.Y > 0.01 {
		t.Fatal("не приземлился")
	}
}

func TestWheelieAndBar(t *testing.T) {
	run := func(bar bool) (maxW float64, flipped bool) {
		gm := builtGame(t)
		s := gm.st
		for _, id := range []string{"turbo", "supercharger", "slick_rl", "slick_rr", "wbar_frame", "wbar_wheel_l", "wbar_wheel_r"} {
			if !bar && id[:4] == "wbar" {
				continue
			}
			s.P[id].Missing = false
			s.Install(id)
			for i := range s.P[id].Bolts {
				s.P[id].Bolts[i] = 8
			}
		}
		s.Body = "muscle"
		s.Mixture, s.Timing = 2.5, 12 // настроенный мотор
		s.Engine = "v8"
		rd := gm.world.DragA
		c := &gm.car
		c.X, c.Z, c.H = rd.X, rd.Z, math.Pi/2
		startEngine(t, gm)
		c.Handbrake, c.Clutch, c.Throttle = false, 0, 1
		for g := 2; g <= 5; g++ {
			c.Gear = g
			for i := 0; i < 60*3; i++ {
				gm.engineTick(1.0/60, false)
				gm.physStep(1.0 / 60)
				maxW = math.Max(maxW, c.Wheelie)
				if gm.dead || (c.V == 0 && i > 30) {
					flipped = true
				}
			}
		}
		return
	}
	w1, _ := run(true)
	if w1 > 0.061 {
		t.Fatalf("с вилибаром передок поднялся на %.2f рад", w1)
	}
	w0, _ := run(false)
	if w0 < 0.1 {
		t.Fatalf("без вилибара мощная машина на сликах не поднимает передок: %.2f", w0)
	}
}

func TestStockCarNoWheelie(t *testing.T) {
	gm := builtGame(t)
	c := &gm.car
	rd := gm.world.DragA
	c.X, c.Z, c.H = rd.X, rd.Z, math.Pi/2
	startEngine(t, gm)
	c.Handbrake, c.Clutch, c.Throttle, c.Gear = false, 0, 1, 2
	for i := 0; i < 60*4; i++ {
		gm.engineTick(1.0/60, false)
		gm.physStep(1.0 / 60)
		if c.Wheelie > 0.01 {
			t.Fatalf("обычная машина встаёт на дыбы: %.2f", c.Wheelie)
		}
	}
}

func TestPickupBetterOffroad(t *testing.T) {
	speed := func(body string) float64 {
		gm := builtGame(t)
		gm.st.Body = body
		c := &gm.car
		G := gm.world.G
		c.X, c.Z, c.H = G.X+200, G.Z-200, 0 // песок
		if gm.world.onRoad(c.X, c.Z) {
			t.Fatal("тест должен быть на песке")
		}
		startEngine(t, gm)
		c.Handbrake, c.Clutch, c.Throttle, c.Gear = false, 0, 1, 2
		for i := 0; i < 60*3; i++ { // 3 с — до ближайшего кактуса не доезжает
			gm.engineTick(1.0/60, false)
			gm.physStep(1.0 / 60)
		}
		return c.V
	}
	if p, sd := speed("pickup"), speed("sedan"); p <= sd {
		t.Fatalf("пикап по песку не быстрее седана: %.1f против %.1f", p, sd)
	}
}

// драгслик ставится вместо заднего колеса
func TestSlickReplacesWheel(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.P["slick_rl"].Missing = false
	if s.Conflict("slick_rl") != "wheel_rl" {
		t.Fatal("слик ставится поверх колеса")
	}
	s.Remove("wheel_rl")
	if m := s.MissingReq("slick_rl"); len(m) > 0 {
		t.Fatalf("слик без колеса не ставится: %v", m)
	}
	s.Install("slick_rl")
	for i := range s.P["slick_rl"].Bolts {
		s.P["slick_rl"].Bolts[i] = 8
	}
	if _, rear := gm.wheelsOK(); !rear {
		t.Fatal("со сликом вместо колеса машина считает, что колеса нет")
	}
}

func dragTime(t *testing.T, setup func(gm *Game)) float64 {
	gm := builtGame(t)
	s := gm.st
	s.Mixture, s.Timing = 2.5, 12
	setup(gm)
	a := gm.world.DragA
	c := &gm.car
	c.X, c.Z, c.H = a.X, a.Z-2.6, math.Pi/2
	startEngine(t, gm)
	c.Handbrake, c.Gear, c.Clutch, c.Throttle = false, 2, 0, 1
	x0 := c.X
	for i := 0; i < 60*40; i++ {
		if c.RPM > 6200 && c.Gear < 5 {
			c.Gear++
		}
		if s.Tight("nitro") && s.Nitro > 0 {
			c.NitroOn = true
			s.Nitro = math.Max(0, s.Nitro-1.0/60/8)
		} else {
			c.NitroOn = false
		}
		gm.engineTick(1.0/60, false)
		gm.physStep(1.0 / 60)
		if c.X-x0 >= dragLen {
			return float64(i) / 60
		}
	}
	return 99
}

func TestV8AndNitroFaster(t *testing.T) {
	stock := dragTime(t, func(gm *Game) {})
	v8 := dragTime(t, func(gm *Game) { gm.st.Engine = "v8" })
	nitro := dragTime(t, func(gm *Game) {
		s := gm.st
		s.Engine = "v8"
		s.P["nitro"].Missing = false
		s.Install("nitro")
		for i := range s.P["nitro"].Bolts {
			s.P["nitro"].Bolts[i] = 8
		}
		s.Nitro = 1
	})
	t.Logf("402 м: рядная четвёрка %.1f с, V8 %.1f с, V8 + нитро %.1f с", stock, v8, nitro)
	if !(v8 < stock && nitro < v8) {
		t.Fatal("V8 или нитро не ускоряют")
	}
}
