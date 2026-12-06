package main

import (
	"math"
	"testing"
)

func TestHomeWorkshop(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	if w.HomeShop == (V3{}) {
		t.Fatal("мастерской у дома нет")
	}
	if d := w.HomeShop.Dist2D(w.House); d > 60 {
		t.Fatalf("мастерская далеко от дома: %.0f м", d)
	}
	found := false
	for _, f := range w.Fixtures {
		if f.ID == "workshop_home" {
			found = true
			c := f.Min.Add(f.Max).Mul(0.5)
			if c.Dist2D(w.HomeShop) > 8 {
				t.Fatal("прилавок не в мастерской")
			}
		}
	}
	if !found {
		t.Fatal("у мастерской нет прилавка")
	}
	if !gm.useJobFixture("workshop_home") || gm.lm == nil || len(gm.lm.Items) == 0 {
		t.Fatal("меню мастерской у дома не открылось")
	}
	// внутрь можно заехать: ворота открыты, перед воротами свободно
	x, z := w.HomeShop.X-1, w.HomeShop.Z-7
	if w.pushCircle(&x, &z, 0.85, 2) {
		t.Fatal("подъезд к воротам мастерской перегорожен")
	}
	x, z = w.HomeShop.X-1, w.HomeShop.Z-3
	if w.pushCircle(&x, &z, 0.85, 2) {
		t.Fatal("в ворота мастерской не проехать")
	}
	// дом и гараж не задеты
	if w.inBuilding(w.House.X, w.House.Z, 0) || w.HomeShop.Dist2D(w.G) < 20 {
		t.Fatal("мастерская налезла на дом или гараж")
	}
}

func TestBinsNearHomes(t *testing.T) {
	w := NewWorld()
	if len(w.Bins) < 100 {
		t.Fatalf("баков слишком мало: %d", len(w.Bins))
	}
	near := func(p V3, r float64) bool {
		for _, b := range w.Bins {
			if b.P.Dist2D(p) < r {
				return true
			}
		}
		return false
	}
	for name, p := range map[string]V3{"дом героя": w.House, "дом Петровича": w.NH, "дом бабы Нюры": w.BH} {
		if !near(p, 8) {
			t.Errorf("у дома «%s» нет мусорки", name)
		}
	}
	for i, d := range w.Village {
		if !near(d, 7) {
			t.Errorf("у деревенского дома %d нет мусорки", i)
		}
	}
	houses, with := 0, 0
	for _, b := range w.Buildings {
		if b.Kind != bldHouse && b.Kind != bldBrick {
			continue
		}
		houses++
		c := V3{(b.Min.X + b.Max.X) / 2, 0, (b.Min.Z + b.Max.Z) / 2}
		if near(c, math.Hypot(b.Max.X-b.Min.X, b.Max.Z-b.Min.Z)/2+2) {
			with++
		}
	}
	if houses > 0 && with*10 < houses*8 {
		t.Errorf("мусорки только у %d из %d частных домов", with, houses)
	}
	for _, b := range w.Bins {
		if w.roadDist(b.P.X, b.P.Z) < roadW/2+1 || w.streetDist(b.P.X, b.P.Z) < streetHW || w.riverEdge(b.P.X, b.P.Z) < 1 {
			t.Fatalf("бак стоит на дороге или в воде: %v", b.P)
		}
		if w.inBuilding(b.P.X, b.P.Z, 0) {
			t.Fatalf("бак внутри дома: %v", b.P)
		}
	}
	// баки твёрдые: сквозь них не пройти
	b := w.Bins[0]
	x, z := b.P.X, b.P.Z
	if !w.pushCircle(&x, &z, 0.3, 1.8) {
		t.Fatal("сквозь мусорный бак можно пройти")
	}
}

func TestBinModels(t *testing.T) {
	defer func() { rec = nil }()
	for kind := binWheelie; kind <= binDumpster; kind++ {
		for v := 0; v < 4; v++ {
			rec = &meshBuf{}
			drawBinModel(kind, v)
			n := len(rec.col)
			if n == 0 || n > 4000 {
				t.Fatalf("бак %d/%d: %d треугольников", kind, v, n)
			}
			for _, p := range rec.p {
				if p.Y < -0.01 {
					t.Fatalf("бак %d/%d уходит под землю: %v", kind, v, p)
				}
			}
		}
	}
}

func TestFrontHasNoHoleUnderLights(t *testing.T) {
	// под фарами — панель кузова (раньше там была дыра, и поворотники висели в воздухе)
	defer func() { rec = nil }()
	cd := makeFullCar("sedan", [3]uint8{60, 110, 160})
	cd.Simple = false
	rec = &meshBuf{}
	lodHi = false
	drawBody(cd)
	lodHi = true
	covered := func(x, y float64) bool {
		for t := 0; t < len(rec.col); t++ {
			a, b, c := rec.p[3*t], rec.p[3*t+1], rec.p[3*t+2]
			if math.Abs(a.Z-2.0) > 0.05 || math.Abs(b.Z-a.Z) > 1e-6 || math.Abs(c.Z-a.Z) > 1e-6 {
				continue
			}
			// точка внутри треугольника (в плоскости xy)
			d := func(p, q, r [2]float64) float64 { return (p[0]-r[0])*(q[1]-r[1]) - (q[0]-r[0])*(p[1]-r[1]) }
			pt := [2]float64{x, y}
			d1 := d(pt, [2]float64{a.X, a.Y}, [2]float64{b.X, b.Y})
			d2 := d(pt, [2]float64{b.X, b.Y}, [2]float64{c.X, c.Y})
			d3 := d(pt, [2]float64{c.X, c.Y}, [2]float64{a.X, a.Y})
			if !((d1 < 0 || d2 < 0 || d3 < 0) && (d1 > 0 || d2 > 0 || d3 > 0)) {
				return true
			}
		}
		return false
	}
	for _, x := range []float64{0.58, -0.58} {
		if !covered(x, 0.53) {
			t.Fatalf("под фарой (x=%.2f) дыра в передней панели", x)
		}
	}
}
