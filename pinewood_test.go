package main

import (
	"math"
	"math/rand"
	"testing"
)

func TestPinewoodWreckCar(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	cd := makePinewood(rng, "Пайнвуд", 300)
	if !isPinewood(cd) || cd.Body != "wagon" {
		t.Fatalf("не «Пайнвуд»-универсал: %q %q", cd.Model, cd.Body)
	}
	if cd.Rust < 0.7 || cd.Fuel != 0 || cd.Oil != 0 || cd.Battery != 0 {
		t.Fatal("со дна реки машина вышла как новая")
	}
	for id, ps := range cd.P {
		if ps.In && ps.Cond > 0.45 {
			t.Fatalf("деталь %s после реки как новая: %.2f", id, ps.Cond)
		}
	}
}

func TestPinewoodWoodPanels(t *testing.T) {
	defer func() { rec = nil; lodHi = true }()
	cd := makePinewood(rand.New(rand.NewSource(1)), "Пайнвуд", 300)
	cd.Simple = false
	// доски лежат снаружи на борту, с обеих сторон, не выше подоконной линии
	rec = &meshBuf{}
	drawPinewoodSides(cd)
	drawPinewoodDoor(cd, 1)
	drawPinewoodDoor(cd, -1)
	drawPinewoodRearDoor(cd, 1)
	drawPinewoodRearDoor(cd, -1)
	l, r := 0, 0
	for _, p := range rec.p {
		ax := math.Abs(p.X)
		if ax < 0.805 || ax > 0.86 || p.Y < 0.28 || p.Y > 0.85 || p.Z < -2.0 || p.Z > 0.68 {
			t.Fatalf("дерево не на борту: %v", p)
		}
		if p.X > 0 {
			r++
		} else {
			l++
		}
	}
	if l != r || l == 0 {
		t.Fatalf("доски не симметричны: слева %d, справа %d", l, r)
	}
	// сколько стоят доски и морда (треугольников) — машина и так тяжёлая
	plain := makeFullCar("wagon", [3]uint8{200, 200, 200})
	plain.Simple = false
	rec = &meshBuf{}
	drawBody(plain)
	base := len(rec.col)
	rec = &meshBuf{}
	drawBody(cd)
	woody := len(rec.col)
	if woody-base > 30000 {
		t.Fatalf("«Пайнвуд» слишком тяжёлый: +%d треугольников (обычный универсал %d)", woody-base, base)
	}
	t.Logf("универсал %d треугольников, «Пайнвуд» %d", base, woody)
	// пятая дверь: дерево позади кузова, буквы поверх дерева
	rec = &meshBuf{}
	drawPinewoodTailgate(cd)
	for _, p := range rec.p {
		if p.Z > -2.05 || p.Z < -2.1 {
			t.Fatalf("дерево пятой двери не на ней: %v", p)
		}
	}
}
