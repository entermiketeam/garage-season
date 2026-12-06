package main

import (
	"math"
	"testing"
)

// swimToShore — плывём к ближайшему берегу (как если бы держали W).
func swimToShore(t *testing.T, gm *Game) {
	t.Helper()
	tx, tz := gm.world.nearestDry(gm.px, gm.pz)
	for i := 0; i < 60*240 && !gm.dead; i++ {
		dx, dz := tx-gm.px, tz-gm.pz
		l := math.Hypot(dx, dz)
		if l < 0.3 && gm.world.waterBedAt(gm.px, gm.pz) == 0 {
			gm.swimTick(1.0/60, false)
			return
		}
		ox, oz := gm.px, gm.pz
		sp := gm.swimSpeed(2.6, false)
		gm.px += dx / math.Max(l, 1e-6) * math.Min(l, sp/60)
		gm.pz += dz / math.Max(l, 1e-6) * math.Min(l, sp/60)
		gm.swimMove(ox, oz)
		gm.swimTick(1.0/60, true)
	}
}

func TestSwimming(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Swimmer")
	s := gm.st
	w := gm.world
	p := deepRiverPoint(t, w)
	// на берегу — сухо, глаза на обычной высоте
	bx, bz := w.nearestDry(p.X, p.Z)
	gm.px, gm.pz = bx, bz
	gm.swimTick(0.1, false)
	if gm.swim.Depth != 0 || gm.swim.On {
		t.Fatal("на берегу считается вода")
	}
	// с деталью в руках глубоко не зайти
	gm.held = "alternator"
	delete(s.Items, "alternator")
	gm.px, gm.pz = p.X, p.Z
	if !gm.swimMove(bx, bz) || gm.px != bx {
		t.Fatal("с деталью в руках зашёл на глубину")
	}
	gm.held = ""
	// на глубине — плывёт: голова над водой
	gm.px, gm.pz = p.X, p.Z
	s.Dirt = 80
	for i := 0; i < 120; i++ {
		gm.swimTick(1.0/60, false)
	}
	if !gm.swim.On {
		t.Fatalf("на глубине %.1f м не плывёт", gm.swim.Depth)
	}
	if y := gm.eyeY(); y < waterSurface || y > waterSurface+0.3 {
		t.Fatalf("плывёт, а глаза на высоте %.2f м", y)
	}
	if gm.swimSpeed(2.6, false) >= 2.6 || gm.swimSpeed(2.6, true) <= gm.swimSpeed(2.6, false) {
		t.Fatal("вплавь скорость не та")
	}
	if s.Dirt >= 80 {
		t.Fatal("купание не смывает грязь")
	}
	// течение сносит
	x0, z0 := gm.px, gm.pz
	for i := 0; i < 60*5; i++ {
		gm.swimTick(1.0/60, false)
	}
	if math.Hypot(gm.px-x0, gm.pz-z0) < 1 {
		t.Fatal("течение не сносит пловца")
	}
	// проплыть 50 м — «Пловец»
	gm.swim.Dist = 49.99
	gm.swimTick(1.0/60, true)
	if _, ok := gm.account().Ach["swimmer"]; !ok {
		t.Fatal("нет достижения «Пловец»")
	}
	// нырок: воздух тратится, если не всплывать — утонешь
	gm.swim.Dive, gm.swim.Off = 1.2, swimEye-1.2-gm.eye
	if gm.eyeY() >= waterSurface {
		t.Fatal("нырнул, а глаза над водой")
	}
	b0 := gm.swim.Breath
	gm.swimTick(0.5, false)
	if gm.swim.Breath >= b0 {
		t.Fatal("под водой воздух не тратится")
	}
	for i := 0; i < 60*40 && !gm.dead; i++ {
		gm.swim.Dive = math.Min(gm.swim.Depth-0.35, 1.5) // держим Shift
		gm.swimTick(1.0/60, false)
	}
	if !gm.dead {
		t.Fatal("просидел под водой 40 с и не утонул")
	}
	if _, ok := gm.account().Ach["diver"]; !ok {
		t.Fatal("нет достижения «Ныряльщик»")
	}
}

func TestSwimFromSunkCar(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Walrus")
	p := deepRiverPoint(t, gm.world)
	gm.inCar = true
	gm.car.X, gm.car.Z = p.X, p.Z
	for i := 0; i < 60*8; i++ {
		gm.waterTick(1.0 / 60) // машина ушла под воду
	}
	gm.swimOut()
	if gm.swim.Dive <= 0 || gm.swim.Breath < 4 {
		t.Fatalf("из затонувшей машины выбрался не под водой: нырок %.2f, воздух %.1f", gm.swim.Dive, gm.swim.Breath)
	}
	// всплывает сам, без Shift
	for i := 0; i < 60*4; i++ {
		gm.swimTick(1.0/60, false)
	}
	if gm.dead || gm.swim.Dive > 0.01 {
		t.Fatalf("не всплыл: нырок %.2f, утонул=%v", gm.swim.Dive, gm.dead)
	}
	swimToShore(t, gm)
	if _, ok := gm.account().Ach["swam"]; !ok {
		t.Fatal("доплыл до берега, а «Моржа» не дали")
	}
}
