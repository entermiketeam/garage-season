package main

import (
	"math"
	"testing"
)

func TestBiomesAndRoads(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	if len(w.Biomes) < 7 || len(w.Highways) != len(w.Biomes) {
		t.Fatalf("биомов %d, шоссе %d", len(w.Biomes), len(w.Highways))
	}
	for i, h := range w.Highways {
		mid := [2]float64{(h[0][0] + h[1][0]) / 2, (h[0][1] + h[1][1]) / 2}
		if !w.onRoad(mid[0], mid[1]) {
			t.Fatalf("шоссе в «%s» не считается дорогой", w.Biomes[i].Name)
		}
		// по шоссе можно проехать: на нём нет стен
		x, z := mid[0], mid[1]
		if w.pushCircle(&x, &z, 0.85, 2) {
			t.Fatalf("на шоссе в «%s» препятствие", w.Biomes[i].Name)
		}
	}
	var ru, beach *Biome
	for i := range w.Biomes {
		switch w.Biomes[i].Kind {
		case BiomeRussia:
			ru = &w.Biomes[i]
		case BiomeBeach:
			beach = &w.Biomes[i]
		}
	}
	// в России вне дороги — глубокий снег, на дороге — чисто
	off := ru.C.Add(V3{40, 0, 40})
	if !w.deepSnow(off.X, off.Z) {
		t.Fatal("в России нет глубокого снега")
	}
	if w.offroadRoll(off.X, off.Z, 0.07) < 0.3 {
		t.Fatal("по снегу едется как по асфальту")
	}
	// в океан не заехать
	x, z := beach.Sea.X, beach.Sea.Z
	if !w.pushOutOfSea(&x, &z, 0.85) || math.Hypot(x-beach.Sea.X, z-beach.Sea.Z) < beach.R*0.7 {
		t.Fatal("в океан можно заехать")
	}
}

func TestJunkyardsHaveCars(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Started = true
	gm.junkTick()
	buses := 0
	for _, c := range s.Abandoned {
		if c.Body == "bus" {
			buses++
		}
	}
	if len(gm.world.Junkyards) < 2 || len(s.Abandoned) < 3*len(gm.world.Junkyards) {
		t.Fatalf("свалок %d, машин на них %d", len(gm.world.Junkyards), len(s.Abandoned))
	}
	if buses == 0 {
		t.Fatal("на свалках нет ни одного микроавтобуса")
	}
}

func TestSleepInBus(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Body = "bus"
	s.Hour = 23
	gm.inCar = false
	cp := gm.car.Pose()
	eye := cp.ToWorld(V3{1.6, 1.6, -0.9})
	tg := cp.ToWorld(busBedC)
	gm.px, gm.pz, gm.eye = eye.X, eye.Z, eye.Y
	dx, dy, dz := tg.X-eye.X, tg.Y-eye.Y, tg.Z-eye.Z
	gm.yaw = math.Atan2(dx, -dz)
	gm.pitch = math.Atan2(dy, math.Hypot(dx, dz))
	o, d := gm.camRay()
	if _, ok := rayPoseBox(o, d, gm.car.Pose(), busBedC, busBedH); !ok {
		t.Fatal("на спальное место микроавтобуса не навестись")
	}
	gm.sleep()
	if s.Hour != 7 {
		t.Fatal("в микроавтобусе не поспать")
	}
}
