package main

import (
	"math"
	"strings"
	"testing"
)

// Ржавчина деталей: зачистил — покрасил — больше не ржавеет; дерево не ржавеет; блок
// чистится на стенде.

// sandAll — провести кругом по всей рабочей стороне (деталь в тисках или блок на стенде).
func sandAll(gm *Game) {
	f := gm.benchFrame()
	for y := -f.Sz.Y / 2; y <= f.Sz.Y/2; y += 0.02 {
		for x := -f.Sz.X / 2; x <= f.Sz.X/2; x += 0.02 {
			gm.benchSand(0.05, f.at(x, y, f.Sz.Z/2), true)
		}
	}
}

// clampAndSand — снять деталь, зажать в тиски и зачистить.
func clampAndSand(t *testing.T, gm *Game, id string) {
	t.Helper()
	s := gm.st
	if s.In(id) {
		s.Remove(id)
	}
	gm.held = id
	gm.useVise()
	if s.Vise != id {
		t.Fatalf("«%s» не зажалась в тисках", id)
	}
	if s.Hand != "grinder" {
		gm.useToolFixture("rack_grinder") // болгарка уже в руках — второй раз положит на полку
	}
	if s.Disc != 1 {
		gm.useToolFixture("rack_disc_flap")
	}
	gm.useVise()
	if gm.bench == nil {
		t.Fatalf("к тискам с «%s» не встал", id)
	}
	sandAll(gm)
	if !gm.bench.done {
		t.Fatalf("«%s» не зачистилась: покрытие %.2f", id, sandCoverage(gm.bench))
	}
	gm.stopBench()
	gm.putHandBack(true)
	gm.useVise()
	if gm.held != id {
		t.Fatalf("«%s» из тисков не забралась", id)
	}
	gm.held = ""
}

func TestSandedPaintedPartStaysClean(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Rusty")
	s := gm.st
	s.Rust = 0.9 // ржавая машина
	id := "hood"
	d := PartByID[id]
	s.P[id].Cond = 0.35
	if w := partRust(&s.CarData, d); w < 0.7 {
		t.Fatalf("капот ржавой машины не ржавый: %.2f", w)
	}
	clampAndSand(t, gm, id)
	ps := s.P[id]
	if !ps.Bare || ps.Cond != 1 {
		t.Fatalf("после зачистки не целая: bare=%v cond=%.2f", ps.Bare, ps.Cond)
	}
	if partRust(&s.CarData, d) != 0 {
		t.Fatal("зачищенная деталь ржавая")
	}
	s.Install(id)
	s.paintBare()
	if ps.Bare || !ps.Fresh || ps.Cond != 1 {
		t.Fatalf("после покраски: bare=%v fresh=%v cond=%.2f", ps.Bare, ps.Fresh, ps.Cond)
	}
	if w := partRust(&s.CarData, d); w != 0 {
		t.Fatalf("покрашенная после зачистки деталь снова ржавая: %.2f", w)
	}
	// и краска на ней (paintPanel) — без ржавчины кузова
	if r := paintRust(&s.CarData, d); r != 0 {
		t.Fatalf("краска покрашенной после зачистки детали ржавая: %.2f", r)
	}
	if r := paintRust(&s.CarData, PartByID["fender_fr"]); math.Abs(r-s.Rust) > 1e-9 {
		t.Fatalf("краска незачищенной детали не как у кузова: %.2f", r)
	}
	// соседняя, не зачищенная — по-прежнему ржавая: усложнение
	if partRust(&s.CarData, PartByID["fender_fr"]) < 0.7 {
		t.Fatal("незачищенная деталь стала чистой от покраски")
	}
	// сняли и поставили обратно — всё ещё чистая
	s.Remove(id)
	s.Install(id)
	if partRust(&s.CarData, d) != 0 {
		t.Fatal("переустановка вернула ржавчину")
	}
	// кузов состарили в мастерской — ржавеет вместе с ним
	s.ageParts()
	if ps.Fresh || partRust(&s.CarData, d) < 0.6 || math.Abs(paintRust(&s.CarData, d)-s.Rust) > 1e-9 {
		t.Fatal("«состарить кузов» не тронул деталь")
	}
}

func TestBoughtPartIsFresh(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Rust = 0.9
	s.Money = 1e6
	id := "fender_fl"
	s.Remove(id)
	s.P[id].Missing = true
	bought := false
	for _, it := range gm.storeItems() {
		if strings.HasPrefix(it.Label, PartByID[id].Name+" · ") && it.Action != nil {
			it.Action()
			bought = true
		}
	}
	if !bought {
		t.Fatal("в магазине не нашлась строчка крыла")
	}
	if ps := s.P[id]; ps.Missing || !ps.Fresh || ps.Cond != 1 {
		t.Fatalf("новая деталь: %+v", *ps)
	}
	if partRust(&s.CarData, PartByID[id]) != 0 {
		t.Fatal("новая деталь ржавая на ржавой машине")
	}
}

func TestFreshKeptOnSwap(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	id := "hood"
	s.Remove(id)
	s.P[id].Fresh = true
	s.P[id].Bare = false
	other := makeFullCar("sedan", [3]uint8{56, 104, 80})
	other.P[id].Missing, other.P[id].In = true, false
	s.Owned = append(s.Owned, other)
	gm.held = id
	if !gm.heldFits(other) {
		t.Fatal("капот не подходит ко второй машине")
	}
	gm.swapProject(len(s.Owned) - 1)
	if ps := s.P[id]; !ps.Fresh {
		t.Fatal("при переходе на другую машину деталь снова стала ржаветь")
	}
}

func TestWoodFenderInVise(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Torval")
	s := gm.st
	s.Model, s.Body = "n150", "pickup"
	s.Rust = 0.9
	for _, id := range []string{"fender_fl", "fender_fr"} {
		// крыло повёрнуто, а не отражено: наружная сторона к себе
		m, sz := viseAxes(id)
		det := m[0]*(m[4]*m[8]-m[5]*m[7]) - m[1]*(m[3]*m[8]-m[5]*m[6]) + m[2]*(m[3]*m[7]-m[4]*m[6])
		if math.Abs(det-1) > 1e-9 {
			t.Fatalf("%s: в тисках зеркально (det %.2f)", id, det)
		}
		d := PartByID[id]
		out := V3{sign(d.C.X), 0, 0}
		if z := m[6]*out.X + m[7]*out.Y + m[8]*out.Z; z < 0.99 {
			t.Fatalf("%s: наружная сторона не к себе (%.2f)", id, z)
		}
		if math.Abs(sz.X-d.S.Z) > 1e-9 || math.Abs(sz.Y-d.S.Y) > 1e-9 {
			t.Fatalf("%s: размеры в тисках %v", id, sz)
		}
		// дерево и арка колеса
		wood, hole, metal := 0, 0, 0
		for j := 0; j < 20; j++ {
			for i := 0; i < 40; i++ {
				m, w := gm.workCell(id, (float64(i)+0.5)/40, (float64(j)+0.5)/20)
				switch {
				case !m:
					hole++
				case w:
					wood++
				default:
					metal++
				}
			}
		}
		if wood == 0 || hole == 0 || metal < wood {
			t.Fatalf("%s: дерево %d, арка %d, металл %d", id, wood, hole, metal)
		}
		// дерево с рисунка: у переднего (по машине) края — металл, середина по высоте полосы — дерево
		zMid := 1.36
		u := 0.5 - (zMid-d.C.Z)/(sign(d.C.X)*d.S.Z)
		v := (0.75-d.C.Y)/d.S.Y + 0.5
		if _, w := gm.workCell(id, u, v); !w {
			t.Fatalf("%s: в середине деревянной полосы не дерево (u %.2f v %.2f)", id, u, v)
		}

		clampAndSand(t, gm, id)
		ps := s.P[id]
		if !ps.Bare || ps.Cond != 1 {
			t.Fatalf("%s не зачистилось", id)
		}
		s.Install(id)
	}
	// у обычной машины дерева нет
	s.Model, s.Body = "", "sedan"
	for i := 0; i < 40; i++ {
		for j := 0; j < 20; j++ {
			if _, w := gm.workCell("fender_fl", float64(i)/40, float64(j)/20); w {
				t.Fatal("дерево на крыле обычной машины")
			}
		}
	}
	if _, w := gm.workCell("hood", 0.5, 0.5); w {
		t.Fatal("дерево на капоте")
	}
}

func TestWoodCellsStartClean(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Model, s.Body = "n150", "pickup"
	id := "fender_fr"
	s.Remove(id)
	gm.held = id
	gm.useVise()
	gm.useToolFixture("rack_grinder")
	gm.useToolFixture("rack_disc_flap")
	gm.useVise()
	b := gm.bench
	if b == nil || !hasTrue(b.wood) {
		t.Fatal("нет клеток дерева у крыла «Торвала»")
	}
	for k := range b.sand {
		if (b.wood[k] || b.hole[k]) && !b.sand[k] {
			t.Fatal("дерево или арку надо «зачищать»")
		}
		if !b.wood[k] && !b.hole[k] && b.sand[k] {
			t.Fatal("металл уже зачищен до начала")
		}
	}
	if c := sandCoverage(b); c >= 0.92 || c < 0.05 {
		t.Fatalf("покрытие в начале %.2f", c)
	}
}

func TestBlockCleanOnStand(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Blocky")
	s := gm.st
	bp := s.P["block"]
	bp.Cond = 0.4
	// в машине — не чистится
	gm.useToolFixture("rack_grinder")
	gm.useToolFixture("rack_disc_flap")
	gm.startBlockBench()
	if gm.bench != nil || gm.benchBlock {
		t.Fatal("блок чистится прямо в машине")
	}
	s.Remove("block")
	if !gm.blockOnStand() {
		t.Fatal("снятый двигатель не на стенде")
	}
	// отрезным кругом — нельзя
	s.Disc = 0
	gm.startBlockBench()
	if gm.bench != nil || gm.benchBlock {
		t.Fatal("блок дали чистить отрезным кругом")
	}
	s.Disc = 1
	for _, roll := range []float64{0, math.Pi / 2} {
		s.StandRoll = roll
		bp.Bare, bp.Cond = false, 0.4
		gm.startBlockBench()
		if gm.bench == nil || !gm.benchBlock {
			t.Fatal("к стенду не встал")
		}
		if w := gm.blockWear(); w <= 0 {
			t.Fatal("у старого блока нет ржавчины")
		}
		eye, at := gm.benchCamera()
		f := gm.benchFrame()
		if eye.Sub(at).Dot(f.N) < 0.5 || at.Sub(f.C).Len() > 1e-9 {
			t.Fatal("камера не перед рабочей стороной блока")
		}
		if math.Abs(f.N.Len()-1) > 1e-9 || math.Abs(f.R.Dot(f.U)) > 1e-9 || cross(f.R, f.U).Sub(f.N).Len() > 1e-9 {
			t.Fatal("оси рабочей стороны блока кривые")
		}
		// луч из камеры в центр попадает на рабочую сторону
		if p, ok := f.hit(eye, nrm(at.Sub(eye))); !ok || p.Sub(f.C).Dot(f.N)-f.Sz.Z/2 > 1e-6 {
			t.Fatal("рабочая сторона блока не под камерой")
		}
		sandAll(gm)
		if !gm.bench.done || !bp.Bare || bp.Cond != 1 {
			t.Fatalf("блок не зачистился (roll %.2f): покрытие %.2f", roll, sandCoverage(gm.bench))
		}
		if gm.blockWear() != 0 {
			t.Fatal("зачищенный блок ржавый")
		}
		gm.stopBench()
		if gm.benchBlock || gm.bench != nil {
			t.Fatal("от стенда не отошёл")
		}
	}
	// блок ржавеет только от износа: ржавчина кузова на него не ложится
	s.Rust = 1
	bp.Bare, bp.Cond = false, 1
	if partRust(&s.CarData, PartByID["block"]) != 0 || gm.blockWear() != 0 {
		t.Fatal("целый блок ржавый от ржавчины кузова")
	}
	// детали двигателя по-прежнему зажимаются в тиски
	clampAndSand(t, gm, "rocker_cover")
	if !s.P["rocker_cover"].Bare {
		t.Fatal("клапанная крышка не зачистилась")
	}
}
