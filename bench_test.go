package main

import (
	"math"
	"strings"
	"testing"
)

// Полка с инструментами, тиски, своя деталь из листа, зачистка болгаркой.

func TestToolRackTakeAndReturn(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	ids := map[string]bool{}
	for _, f := range gm.world.Fixtures {
		ids[f.ID] = true
	}
	for _, id := range []string{"rack_grinder", "rack_marker", "rack_disc_cut", "rack_disc_flap", "sheets", "rack_tool_1", "rack_tool_9"} {
		if !ids[id] {
			t.Fatalf("на полке нет %q", id)
		}
	}
	gm.useToolFixture("rack_grinder")
	if s.Hand != "grinder" || gm.tool != 0 {
		t.Fatal("болгарку не взял")
	}
	gm.useToolFixture("rack_disc_flap")
	if s.Disc != 1 {
		t.Fatal("лепестковый круг не поставился")
	}
	gm.useToolFixture("rack_marker") // руки заняты болгаркой — маркер берётся вместо неё
	if s.Hand != "marker" {
		t.Fatal("маркер не взял")
	}
	gm.useToolFixture("rack_tool_5")
	if s.Hand != "" || gm.tool != 5 {
		t.Fatal("ключ с крючка не взялся (маркер должен вернуться на полку)")
	}
	// с болгаркой в руках деталь не взять
	gm.useToolFixture("rack_grinder")
	gm.held = ""
	if hint := toolHint(gm, "rack_grinder"); len(hint) < 2 {
		t.Fatal("нет подсказки")
	}
}

func drawOutline(t *testing.T, gm *Game, pts [][2]float64) {
	t.Helper()
	for _, q := range pts {
		gm.benchSheet(0.016, gm.sheetPoint(q[0], q[1]), true, true, false)
	}
	gm.benchSheet(0.016, V3{}, false, false, false) // отпустил ЛКМ
}

func TestFabricateCustomSpoiler(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Fabber")
	s := gm.st
	gm.useToolFixture("sheets")
	if gm.lm == nil {
		t.Fatal("меню выбора детали не открылось")
	}
	gm.lm.Items[0].Action() // своё антикрыло
	gm.lm = nil
	if s.Vise != "sheet" || s.Fab == nil || s.Fab.Kind != "c_spoiler" {
		t.Fatalf("лист не зажат: %q %+v", s.Vise, s.Fab)
	}
	// болгаркой без контура — нельзя
	gm.useToolFixture("rack_grinder")
	gm.useVise()
	if gm.bench != nil {
		t.Fatal("резать без контура дали")
	}
	gm.useToolFixture("rack_marker")
	gm.useVise()
	if gm.bench == nil {
		t.Fatal("к тискам с маркером не встал")
	}
	// незамкнутая линия — контура нет
	w := demoWing()
	drawOutline(t, gm, w[:20])
	if len(s.Fab.Outline) != 0 {
		t.Fatal("незамкнутый контур принят")
	}
	// петля-«восьмёрка» — нельзя
	eight := [][2]float64{}
	for i := 0; i <= 40; i++ {
		a := float64(i) / 40 * 2 * math.Pi
		eight = append(eight, [2]float64{0.25 + 0.15*math.Sin(a), 0.17 + 0.1*math.Sin(2*a)})
	}
	drawOutline(t, gm, eight)
	if len(s.Fab.Outline) != 0 {
		t.Fatal("самопересекающийся контур принят")
	}
	drawOutline(t, gm, append(w, w[0]))
	if len(s.Fab.Outline) < 10 || !simplePoly(s.Fab.Outline) {
		t.Fatalf("контур крыла не принят: %d точек", len(s.Fab.Outline))
	}
	gm.stopBench()
	// болгарка: отрезной круг
	gm.useToolFixture("rack_grinder")
	s.Disc = 1
	gm.useVise()
	if gm.bench != nil {
		t.Fatal("лепестковым кругом резать лист дали")
	}
	s.Disc = 0
	gm.useVise()
	if gm.bench == nil {
		t.Fatal("к тискам с болгаркой не встал")
	}
	path := closedPath(s.Fab.Outline)
	L := pathLen(path)
	// курсор далеко от линии — пропил не идёт
	gm.benchSheet(0.1, gm.sheetPoint(0.05, 0.3), true, true, false)
	if s.Fab.Cut > 0 {
		t.Fatal("пропил пошёл мимо линии")
	}
	// ведём по линии
	steps := 0
	for d := 0.0; s.Fab != nil && steps < 5000; steps++ {
		q := pathAt(path, math.Min(L, d+0.01))
		gm.benchSheet(0.05, gm.sheetPoint(q[0], q[1]), true, true, false)
		if s.Fab != nil {
			d = s.Fab.Cut
		}
	}
	if s.Fab != nil || s.Vise != "" {
		t.Fatalf("контур не пропилен за %d шагов", steps)
	}
	if steps < int(L/(0.18*0.05)) {
		t.Fatalf("пропил слишком быстрый: %d шагов на %.2f м", steps, L)
	}
	ps := s.P["c_spoiler"]
	if ps.Missing || !ps.Bare || s.Items["c_spoiler"] == nil || len(s.Custom["c_spoiler"]) < 10 {
		t.Fatal("готовая деталь не появилась на верстаке")
	}
	if gm.bench != nil {
		t.Fatal("после готовой детали остался у тисков")
	}
	if _, ok := gm.account().Ach["fab"]; !ok {
		t.Fatal("нет достижения за свою деталь")
	}
	// ставится вместо магазинного антикрыла
	if s.In("spoiler") {
		s.Remove("spoiler")
	}
	delete(s.Items, "c_spoiler")
	s.Install("c_spoiler")
	if !s.In("c_spoiler") || s.Conflict("spoiler") != "c_spoiler" {
		t.Fatal("своё антикрыло не встало или не мешает магазинному")
	}
	// второе такое же не вырезать
	gm.useToolFixture("sheets")
	if gm.lm == nil {
		t.Fatal("меню не открылось")
	}
	gm.lm.Items[0].Action()
	if s.Vise != "" {
		t.Fatal("второе антикрыло начали резать при живом первом")
	}
}

func TestSandPartInVise(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Sander")
	s := gm.st
	id := "muffler"
	if s.In(id) {
		s.Remove(id)
	}
	s.P[id].Cond = 0.3
	gm.held = id
	gm.useVise()
	if s.Vise != id || gm.held != "" {
		t.Fatal("деталь не зажалась в тисках")
	}
	gm.useToolFixture("rack_grinder")
	s.Disc = 0
	gm.useVise()
	if gm.bench != nil {
		t.Fatal("шлифовать отрезным кругом дали")
	}
	gm.useToolFixture("rack_disc_flap")
	gm.useVise()
	b := gm.bench
	if b == nil {
		t.Fatal("к тискам не встал")
	}
	c, sz := gm.workBox()
	front := c.Z + sz.Z/2
	// водим кругом по всей детали
	for y := c.Y - sz.Y/2; y <= c.Y+sz.Y/2; y += 0.02 {
		for x := c.X - sz.X/2; x <= c.X+sz.X/2; x += 0.02 {
			gm.benchSand(0.05, V3{x, y, front}, true)
		}
	}
	ps := s.P[id]
	if !ps.Bare || ps.Cond < 0.85 || !b.done {
		t.Fatalf("деталь не зачистилась: bare=%v cond=%.2f покрытие %.2f", ps.Bare, ps.Cond, sandCoverage(b))
	}
	if _, ok := gm.account().Ach["sand"]; !ok {
		t.Fatal("нет достижения за зачистку")
	}
	gm.stopBench()
	// забрать: сначала положить болгарку
	gm.putHandBack(true)
	gm.useVise()
	if gm.held != id || s.Vise != "" {
		t.Fatal("деталь из тисков не забралась")
	}
	// покрасили машину — поставленная зачищенная деталь в краске
	gm.held = ""
	s.Install(id)
	s.paintBare()
	if ps.Bare {
		t.Fatal("после покраски деталь осталась голым металлом")
	}
	// резину не шлифуют
	if sandable("fan_belt") || sandable("wheel_fl") || !sandable("hood") {
		t.Fatal("неверно определено, что можно шлифовать")
	}
	s.Vise = "fan_belt"
	gm.useToolFixture("rack_grinder")
	gm.useVise()
	if gm.bench != nil {
		t.Fatal("ремень дали шлифовать")
	}
}

func TestTriangulateConcave(t *testing.T) {
	// буква «Г» — невыпуклая
	p := [][2]float64{{0, 0}, {0.3, 0}, {0.3, 0.1}, {0.1, 0.1}, {0.1, 0.4}, {0, 0.4}}
	tris := triangulate(p)
	if len(tris) != len(p)-2 {
		t.Fatalf("треугольников %d, а должно быть %d", len(tris), len(p)-2)
	}
	area := 0.0
	for _, tr := range tris {
		a, b, c := p[tr[0]], p[tr[1]], p[tr[2]]
		area += math.Abs((b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0])) / 2
	}
	if math.Abs(area-math.Abs(polyArea(p))) > 1e-9 {
		t.Fatalf("площадь треугольников %.4f ≠ площади контура %.4f", area, polyArea(p))
	}
	for _, f := range [][][2]float64{demoWing(), demoLip(), demoFlap(), demoBadge()} {
		if !simplePoly(f) {
			t.Fatal("демо-контур с самопересечением")
		}
	}
}

func TestViseNoDuplicates(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	if s.In("muffler") {
		s.Remove("muffler")
	}
	delete(s.Items, "muffler")
	s.Vise = "muffler"
	repairCar(&s.CarData)
	if s.Vise != "" || !s.In("muffler") {
		t.Fatal("после ремонта деталь и в тисках, и на машине")
	}
	s.Remove("muffler")
	delete(s.Items, "muffler")
	s.Vise = "muffler"
	s.P["muffler"].Cond = 0.3
	s.Money = 1e6
	for _, it := range gm.storeItems() {
		if strings.HasPrefix(it.Label, PartByID["muffler"].Name+" ·") && it.Action != nil {
			it.Action()
		}
	}
	if s.Vise != "" || s.Items["muffler"] == nil {
		t.Fatal("купленная деталь раздвоилась с той, что в тисках")
	}
}
