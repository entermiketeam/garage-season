package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Fixture — предмет в доме, с которым можно взаимодействовать (R).
type Fixture struct {
	ID, Name string
	Min, Max V3
}

const TFix = 6

const (
	FoodPrice   = 25
	FoodPortion = 5
)

var houseWall = color.RGBA{214, 196, 150, 255}

// buildHouse — дом рядом с гаражом: кухня с холодильником, ванная с душем и туалетом.
func (w *World) buildHouse() {
	H := w.G.Add(V3{15, 0, -1})
	w.House = H
	add := func(x0, y0, z0, x1, y1, z1 float64, c color.RGBA, solid bool) {
		w.Boxes = append(w.Boxes, box(V3{H.X + x0, y0, H.Z + z0}, V3{H.X + x1, y1, H.Z + z1}, c, solid, false))
	}
	const wh = 2.8
	// наружные стены (дверь на север, к дороге)
	add(-4.2, 0, -3.7, -0.6, wh, -3.5, houseWall, true)
	add(0.6, 0, -3.7, 4.2, wh, -3.5, houseWall, true)
	add(-0.6, 2.2, -3.7, 0.6, wh, -3.5, houseWall, false)
	add(-4.2, 0, 3.5, 4.2, wh, 3.7, houseWall, true)
	add(-4.2, 0, -3.7, -4.0, wh, 3.7, houseWall, true)
	add(4.0, 0, -3.7, 4.2, wh, 3.7, houseWall, true)
	// окна (тёмные вставки снаружи)
	glass := color.RGBA{60, 80, 100, 255}
	add(-3.2, 1.0, -3.72, -1.6, 1.9, -3.69, glass, false)
	add(1.6, 1.0, -3.72, 3.2, 1.9, -3.69, glass, false)
	add(-4.22, 1.0, -1.5, -4.19, 1.9, 0.5, glass, false)
	// перегородка ванной (дверной проём z 0.5..1.3)
	inner := color.RGBA{225, 225, 215, 255}
	add(1.5, 0, 1.3, 1.6, wh, 3.5, inner, true)
	add(1.5, 0, 0.4, 4.0, wh, 0.5, inner, true)
	add(1.5, 2.1, 0.5, 1.6, wh, 1.3, inner, false)
	// мебель (столкновения)
	wood := color.RGBA{140, 100, 65, 255}
	add(-3.15, 0, -3.45, -1.5, 0.9, -2.85, wood, true)                          // кухонная тумба
	add(-3.9, 0, 1.5, -1.9, 0.45, 3.4, color.RGBA{90, 110, 150, 255}, true)     // кровать
	add(-3.9, 0.45, 2.9, -1.9, 0.6, 3.4, color.RGBA{235, 235, 230, 255}, false) // подушка
	add(-0.7, 0.72, -0.5, 0.7, 0.78, 0.5, wood, true)                           // стол
	for _, p := range [][2]float64{{-0.65, -0.45}, {0.6, -0.45}, {-0.65, 0.4}, {0.6, 0.4}} {
		add(p[0], 0, p[1], p[0]+0.06, 0.72, p[1]+0.06, shade(wood, 0.8), false)
	}
	w.Fixtures = []Fixture{
		{"fridge", "Холодильник", V3{H.X - 3.95, 0, H.Z - 3.45}, V3{H.X - 3.2, 1.85, H.Z - 2.75}},
		{"toilet", "Туалет", V3{H.X + 3.3, 0, H.Z + 0.9}, V3{H.X + 3.95, 0.85, H.Z + 1.45}},
		{"shower", "Душ", V3{H.X + 2.75, 0, H.Z + 2.3}, V3{H.X + 3.95, 2.2, H.Z + 3.45}},
		{"bed", "Кровать", V3{H.X - 3.9, 0, H.Z + 1.5}, V3{H.X - 1.9, 0.62, H.Z + 3.4}},
	}
	for _, f := range w.Fixtures {
		w.Boxes = append(w.Boxes, Box{f.Min, f.Max, color.RGBA{}, true, false})
	}
	// тропинка от гаража к дому
	w.Ways = append(w.Ways, [2][2]float64{{w.G.X + 3, w.G.Z - 8}, {H.X, H.Z - 5}})
}

func (gm *Game) fixtureAt(o, d V3) (Target, bool) {
	best := Target{Dist: reach}
	ok := false
	for _, f := range gm.world.Fixtures {
		c := f.Min.Add(f.Max).Mul(0.5)
		if t, hit := rayBox(o, d, c, f.Max.Sub(f.Min).Mul(0.5)); hit && t < best.Dist {
			best = Target{Kind: TFix, ID: f.ID, Dist: t}
			ok = true
		}
	}
	return best, ok
}

// needsTick — голод, нужда и грязь.
func (gm *Game) needsTick(dt float64) {
	s := gm.st
	s.Hunger = math.Min(100, s.Hunger+dt*100/1500*gm.needsRate())
	s.Bladder = math.Min(100, s.Bladder+dt*100/1300*gm.needsRate())
	gm.once("hungry", s.Hunger > 80, func() {
		gm.Warn("Живот урчит — пора поесть (холодильник в доме)")
	})
	gm.once("starving", s.Hunger >= 100, func() { gm.Bad("Ты очень голоден и еле двигаешься") })
	gm.once("bladder", s.Bladder > 80, func() { gm.Warn("Пора в туалет (дом рядом с гаражом)") })
	if s.Bladder >= 100 {
		s.Bladder = 0
		s.Dirt = 100
		gm.Bad("Не дотерпел... Срочно в душ.")
	}
	gm.once("dirty", s.Dirt > 80, func() { gm.Warn("Ты весь в масле — неплохо бы помыться") })
}

func (gm *Game) addDirt(v float64) { gm.st.Dirt = math.Min(100, gm.st.Dirt+v) }

func (gm *Game) useFixture(id string) {
	s := gm.st
	if isToolFixture(id) {
		gm.useToolFixture(id)
		return
	}
	if gm.useJobFixture(id) {
		return
	}
	switch id {
	case "fridge":
		if s.Food <= 0 {
			gm.Warn("Холодильник пуст. Продукты продаются на заправке (магазин, B)")
			return
		}
		if s.Hunger < 10 {
			gm.Msg("Ты не голоден")
			return
		}
		s.Food--
		s.Hunger = math.Max(0, s.Hunger-45)
		s.Bladder = math.Min(100, s.Bladder+15)
		gm.snd.Click(5)
		gm.Good(fmt.Sprintf("Ты поел. В холодильнике осталось порций: %d", s.Food))
	case "toilet":
		s.Bladder = 0
		gm.snd.Click(5)
		gm.save()
		gm.Good("Полегчало. Игра сохранена.")
	case "bed":
		gm.sleep()
	case "shower":
		s.Dirt = 0
		gm.snd.Click(5)
		gm.save()
		gm.Good("Ты принял душ и чистый. Игра сохранена.")
	}
}

// ---------- отрисовка ----------

func (gm *Game) drawHouse() {
	w := gm.world
	H := w.House
	// пол
	drawBoxMM(V3{H.X - 4.0, -0.01, H.Z - 3.5}, V3{H.X + 4.0, 0.02, H.Z + 3.5}, color.RGBA{150, 110, 70, 255})
	drawBoxMM(V3{H.X + 1.6, 0.02, H.Z + 0.5}, V3{H.X + 4.0, 0.03, H.Z + 3.5}, color.RGBA{170, 200, 215, 255})
	// крыша (двускатная)
	roof := color.RGBA{150, 50, 40, 255}
	y0, y1 := 2.8, 4.2
	x0, x1 := H.X-4.5, H.X+4.5
	z0, z1 := H.Z-4.0, H.Z+4.0
	quad(V3{x0, y0, z0}, V3{x1, y0, z0}, V3{x1, y1, H.Z}, V3{x0, y1, H.Z}, roof)
	quad(V3{x0, y0, z1}, V3{x1, y0, z1}, V3{x1, y1, H.Z}, V3{x0, y1, H.Z}, shade(roof, 0.8))
	tri(V3{H.X - 4.2, y0, H.Z - 3.7}, V3{H.X - 4.2, y0, H.Z + 3.7}, V3{H.X - 4.2, y1, H.Z}, houseWall)
	tri(V3{H.X + 4.2, y0, H.Z - 3.7}, V3{H.X + 4.2, y0, H.Z + 3.7}, V3{H.X + 4.2, y1, H.Z}, houseWall)
	drawBoxMM(V3{H.X - 4.0, 2.78, H.Z - 3.5}, V3{H.X + 4.0, 2.8, H.Z + 3.5}, color.RGBA{235, 235, 225, 255}) // потолок
	// дверь (открыта) и крыльцо
	drawBoxMM(V3{H.X - 1, 0, H.Z - 4.6}, V3{H.X + 1, 0.12, H.Z - 3.7}, color.RGBA{130, 125, 120, 255})
	// лампа
	drawCyl(V3{H.X - 1, 2.7, H.Z}, 'y', 0.15, 0.08, color.RGBA{255, 245, 200, 255}, 12)
	hl := ""
	if gm.target.Kind == TFix {
		hl = gm.target.ID
	}
	k := func(id string) float64 {
		if id == hl {
			return 1.25
		}
		return 1
	}
	white := color.RGBA{232, 232, 228, 255}
	for _, f := range w.Fixtures {
		switch f.ID {
		case "fridge":
			c := shade(white, k(f.ID))
			drawBoxMM(f.Min, f.Max, c)
			drawBoxMM(V3{f.Max.X, 1.15, f.Min.Z + 0.02}, V3{f.Max.X + 0.01, 1.17, f.Max.Z - 0.02}, color.RGBA{160, 160, 160, 255})
			drawBoxMM(V3{f.Max.X, 0.9, f.Max.Z - 0.12}, V3{f.Max.X + 0.04, 1.4, f.Max.Z - 0.08}, color.RGBA{120, 120, 120, 255})
			drawBoxMM(V3{f.Max.X, 1.3, f.Max.Z - 0.12}, V3{f.Max.X + 0.04, 1.7, f.Max.Z - 0.08}, color.RGBA{120, 120, 120, 255})
		case "toilet":
			c := shade(white, k(f.ID))
			cx := (f.Min.X + f.Max.X) / 2
			cz := (f.Min.Z + f.Max.Z) / 2
			drawCyl(V3{cx - 0.05, 0.2, cz}, 'y', 0.17, 0.4, c, 14)
			drawCyl(V3{cx - 0.05, 0.42, cz}, 'y', 0.2, 0.04, color.RGBA{60, 60, 60, 255}, 14)
			drawBoxMM(V3{f.Max.X - 0.2, 0.4, f.Min.Z + 0.05}, V3{f.Max.X, 0.85, f.Max.Z - 0.05}, c)
		case "shower":
			c := shade(white, k(f.ID))
			drawBoxMM(f.Min, V3{f.Max.X, 0.1, f.Max.Z}, c)
			drawCyl(V3{f.Max.X - 0.08, 1.1, (f.Min.Z + f.Max.Z) / 2}, 'y', 0.02, 2.0, color.RGBA{180, 180, 185, 255}, 8)
			drawCyl(V3{f.Max.X - 0.2, 2.05, (f.Min.Z + f.Max.Z) / 2}, 'y', 0.1, 0.04, color.RGBA{180, 180, 185, 255}, 12)
		}
	}
}

func (gm *Game) drawHouseGlass() {
	for _, f := range gm.world.Fixtures {
		if f.ID != "shower" {
			continue
		}
		g := color.RGBA{170, 210, 230, 70}
		x0, z0, z1 := f.Min.X, f.Min.Z, f.Max.Z
		quad(V3{x0, 0.1, z0}, V3{x0, 0.1, z1}, V3{x0, 2.0, z1}, V3{x0, 2.0, z0}, g)
		quad(V3{x0, 0.1, z0}, V3{f.Max.X, 0.1, z0}, V3{f.Max.X, 2.0, z0}, V3{x0, 2.0, z0}, g)
	}
}

func (gm *Game) drawNeeds() {
	s := gm.st
	x, y := ScreenW-200, 14.0
	rect(x-10, y-6, 200, 92, color.RGBA{10, 10, 14, 170})
	b := func(i int, label string, v float64, c color.RGBA) {
		yy := y + float64(i)*28
		txt(fmt.Sprintf("%s %d%%", label, int(v)), x, yy, 15, colInfo)
		rect(x, yy+18, 170, 6, color.RGBA{40, 40, 40, 255})
		rect(x, yy+18, 170*clamp(v/100, 0, 1), 6, c)
	}
	b(0, "Голод", s.Hunger, color.RGBA{230, 160, 60, 255})
	b(1, "Нужда", s.Bladder, color.RGBA{220, 200, 70, 255})
	b(2, "Грязь", s.Dirt, color.RGBA{140, 110, 80, 255})
}

func fixtureHint(gm *Game, id string) []string {
	switch id {
	case "fridge":
		return []string{"Холодильник", fmt.Sprintf("Порций еды: %d", gm.st.Food), "R — поесть"}
	case "toilet":
		return []string{"Туалет", "R — справить нужду (и сохраниться)"}
	case "bed":
		return []string{"Кровать · сейчас " + clockText(gm.st.Hour), "R — лечь спать (после 19:00, проснёшься в 07:00, игра сохранится)"}
	case "shower":
		return []string{"Душ", "R — помыться (и сохраниться)"}
	case "door_garage", "door_house":
		return doorHint(gm, id)
	}
	if isToolFixture(id) {
		return toolHint(gm, id)
	}
	return jobFixtureHint(gm, id)
}

var _ = rl.White
