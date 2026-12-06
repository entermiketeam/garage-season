package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"
)

// Гонки в пустыне: драг-рейсинг на прямой 402 м и уличная гонка по трассе. На всё — ставки.

const dragLen = 402.0

// buildDrag — прямая полоса в пустыне внутри кольца дороги, с будкой судьи и трибуной.
func (w *World) buildDrag() {
	for _, zc := range []float64{-40, 0, 40, -80, 80, -120, 120} {
		x0, x1 := -230.0, -230.0+dragLen+110
		ok := true
		for x := x0 - 20; x <= x1+10 && ok; x += 10 {
			if w.roadDist(x, zc) < 20 || w.riverEdge(x, zc) < 22 {
				ok = false
			}
			for _, b := range w.Boxes {
				if x > b.Min.X-15 && x < b.Max.X+15 && zc > b.Min.Z-20 && zc < b.Max.Z+20 {
					ok = false
				}
			}
		}
		if !ok {
			continue
		}
		w.DragA = V3{x0, 0, zc}
		w.DragDir = V3{1, 0, 0}
		// подъезд к ближайшей точке трассы
		best, bp := 1e9, [2]float64{}
		for _, p := range w.Road {
			if d := math.Hypot(p[0]-(x0-15), p[1]-zc); d < best {
				best, bp = d, p
			}
		}
		w.Ways = append(w.Ways, [2][2]float64{{x0 - 12, zc}, bp})
		booth := V3{x0 - 6, 0, zc + 10}
		w.Fixtures = append(w.Fixtures, Fixture{"drag", "Судья драг-рейсинга", booth.Add(V3{-0.6, 0, -0.4}), booth.Add(V3{0.6, 1.1, 0.4})})
		w.Boxes = append(w.Boxes,
			box(booth.Add(V3{-2, 0, 1.5}), booth.Add(V3{2, 2.6, 4.3}), color.RGBA{210, 170, 90, 255}, true, false),
			box(booth.Add(V3{-2.3, 2.6, 0.3}), booth.Add(V3{2.3, 2.8, 4.6}), color.RGBA{180, 50, 40, 255}, false, false),
		)
		// трибуна вдоль полосы
		for i := 0; i < 4; i++ {
			y := float64(i) * 0.45
			w.Boxes = append(w.Boxes, box(V3{x0 + 120, y, zc + 12 + float64(i)*0.9}, V3{x0 + 200, y + 0.45, zc + 12.9 + float64(i)*0.9}, color.RGBA{150, 150, 155, 255}, true, false))
		}
		w.Labels = append(w.Labels, Label{booth.Add(V3{0, 3.6, 0}), "ДРЕГ ТРКЕ 402 М · УЛИЧНЕ ТРКЕ", color.RGBA{200, 60, 30, 255}})
		return
	}
}

func (w *World) dragDist(x, z float64) float64 {
	if w.DragDir.X == 0 && w.DragDir.Z == 0 {
		return 1e9
	}
	a := [2]float64{w.DragA.X - 30, w.DragA.Z}
	b := [2]float64{w.DragA.X + dragLen + 120, w.DragA.Z}
	return segDist(x, z, a, b)
}

func (w *World) onDrag(x, z float64) bool {
	l := x - w.DragA.X
	return w.DragDir.X != 0 && l > -15 && l < dragLen+115 && math.Abs(z-w.DragA.Z) < 7
}

type Rival struct {
	Name     string
	Body     string
	Acc, Max float64 // разгон и максималка соперника
	Bet      int
}

var dragRivals = []Rival{
	{"Сосед Колян на седане", "sedan", 2.1, 36, 200},
	{"Парень на пикапе", "pickup", 2.9, 44, 1000},
	{"Чемпион пустыни на «Грозе GT»", "muscle", 4.0, 55, 5000},
	{"Король полосы на «Грозе» с турбиной", "muscle", 5.4, 66, 25000},
}

const (
	RaceDrag = iota
	RaceStreet
)

const (
	PhaseToStart = iota
	PhaseCount
	PhaseGo
	PhaseDone
)

type Race struct {
	Kind         int
	Rival        Rival
	Phase        int
	T            float64
	Opp          *CarData
	OppS, OppV   float64
	Start, Dir   V3      // драг: старт полосы игрока и направление
	RoadS0, Len  float64 // улица: откуда и сколько ехать по трассе
	Finish       V3
	PTime, OTime float64
	Result       string
}

func (gm *Game) dragItems() []MenuItem {
	var out []MenuItem
	if gm.race != nil && gm.race.Phase != PhaseDone {
		out = append(out, MenuItem{"Отменить заезд (ставку вернут)", "", func() bool {
			gm.st.Money += gm.race.Rival.Bet
			gm.race = nil
			gm.Msg("Заезд отменён")
			return true
		}})
		return out
	}
	for _, r := range dragRivals {
		r := r
		out = append(out, MenuItem{"Драг 402 м: " + r.Name, fmt.Sprintf("ставка %d → выигрыш %d", r.Bet, r.Bet*2), func() bool {
			return gm.startRace(RaceDrag, r)
		}})
	}
	for _, r := range dragRivals {
		r := r
		r.Bet *= 2
		r.Max *= 1.05
		out = append(out, MenuItem{"Уличная гонка 1,5 км по трассе: " + r.Name, fmt.Sprintf("ставка %d → выигрыш %d", r.Bet, r.Bet*2), func() bool {
			return gm.startRace(RaceStreet, r)
		}})
	}
	return out
}

func (gm *Game) startRace(kind int, r Rival) bool {
	s := gm.st
	if s.Money < r.Bet {
		gm.Warn("Не хватает денег на ставку")
		return false
	}
	s.Money -= r.Bet
	w := gm.world
	rc := &Race{Kind: kind, Rival: r}
	col := paintColors[rand.Intn(len(paintColors))].C
	if r.Body == "muscle" {
		col = metallicColors[rand.Intn(len(metallicColors))]
	}
	rc.Opp = makeFullCar(r.Body, col)
	rc.Opp.Metal = r.Body == "muscle"
	if r.Body == "muscle" {
		rc.Opp.Engine = "v8"
	}
	rc.Opp.Simple = false
	if kind == RaceDrag {
		rc.Dir = w.DragDir
		right := V3{-rc.Dir.Z, 0, rc.Dir.X}
		rc.Start = w.DragA.Add(right.Mul(-2.6))
		op := w.DragA.Add(right.Mul(2.6)).Add(rc.Dir.Mul(-2.2))
		rc.Opp.CarX, rc.Opp.CarZ, rc.Opp.CarH = op.X, op.Z, math.Atan2(rc.Dir.X, -rc.Dir.Z)
		rc.Finish = rc.Start.Add(rc.Dir.Mul(dragLen))
		gm.Good(fmt.Sprintf("Ставка %d принята. Встань на левую полосу у стартовой черты и остановись — загорится светофор.", r.Bet))
	} else {
		// старт — ближайшая к подъезду точка трассы
		rc.RoadS0 = gm.roadSNear(w.DragA.X-15, w.DragA.Z)
		rc.Len = 1500
		p, tan := w.roadAt(rc.RoadS0)
		rc.Start, rc.Dir = p, tan
		fp, _ := w.roadAt(rc.RoadS0 + rc.Len)
		rc.Finish = fp
		rc.OppS = rc.RoadS0 - 3
		gm.placeStreetOpp(rc)
		gm.Good(fmt.Sprintf("Ставка %d принята. Встань на трассе у машины соперника (возле подъезда к полосе) и остановись. Финиш — арка через 1,5 км.", r.Bet))
	}
	gm.race = rc
	return true
}

func (gm *Game) roadSNear(x, z float64) float64 {
	cum := gm.world.roadLength()
	best, bs := 1e9, 0.0
	for i, p := range gm.world.Road {
		if d := math.Hypot(p[0]-x, p[1]-z); d < best {
			best, bs = d, cum[i]
		}
	}
	return bs
}

func (gm *Game) placeStreetOpp(rc *Race) {
	p, tan := gm.world.roadAt(rc.OppS)
	right := V3{-tan.Z, 0, tan.X}
	pos := p.Add(right.Mul(1.75))
	rc.Opp.CarX, rc.Opp.CarZ, rc.Opp.CarH = pos.X, pos.Z, math.Atan2(tan.X, -tan.Z)
}

// progress — сколько игрок проехал от старта (драг — по прямой, улица — по дуге трассы).
func (gm *Game) raceProgress(rc *Race) float64 {
	c := &gm.car
	if rc.Kind == RaceDrag {
		return V3{c.X - rc.Start.X, 0, c.Z - rc.Start.Z}.Dot(rc.Dir)
	}
	return V3{c.X - rc.Start.X, 0, c.Z - rc.Start.Z}.Dot(rc.Dir) // только для старта
}

func (gm *Game) raceTick(dt float64) {
	rc := gm.race
	if rc == nil {
		return
	}
	c := &gm.car
	rc.T += dt
	switch rc.Phase {
	case PhaseToStart:
		pr := gm.raceProgress(rc)
		lat := V3{c.X - rc.Start.X, 0, c.Z - rc.Start.Z}.Sub(rc.Dir.Mul(pr)).Len()
		near := pr > -7 && pr < 1.0 && lat < 3.5
		if rc.Kind == RaceStreet {
			near = math.Hypot(c.X-rc.Start.X, c.Z-rc.Start.Z) < 10
		}
		if near && gm.inCar && math.Abs(c.V) < 0.5 {
			rc.Phase, rc.T = PhaseCount, 0
			gm.snd.Click(3)
		}
	case PhaseCount:
		if rc.Kind == RaceDrag && gm.raceProgress(rc) > 1.2 {
			gm.finishRace(false, "Фальстарт! Сорвался до зелёного — ставка сгорела.")
			return
		}
		if rc.T >= 3 {
			rc.Phase, rc.T = PhaseGo, 0
			gm.snd.Click(5)
		}
	case PhaseGo:
		r := rc.Rival
		lim := r.Max
		if rc.Kind == RaceStreet {
			lim = math.Min(lim, gm.curveLimit(rc.OppS))
		}
		if rc.OppV < lim {
			rc.OppV += r.Acc * (1 - rc.OppV/r.Max) * 1.6 * dt
		} else {
			rc.OppV = math.Max(lim, rc.OppV-7*dt)
		}
		if rc.Kind == RaceDrag {
			rc.OppS += rc.OppV * dt
			op := V3{rc.Opp.CarX, 0, rc.Opp.CarZ}.Add(rc.Dir.Mul(rc.OppV * dt))
			rc.Opp.CarX, rc.Opp.CarZ = op.X, op.Z
			if rc.OTime == 0 && rc.OppS >= dragLen {
				rc.OTime = rc.T
			}
			if rc.PTime == 0 && gm.raceProgress(rc) >= dragLen {
				rc.PTime = rc.T
			}
		} else {
			rc.OppS += rc.OppV * dt
			gm.placeStreetOpp(rc)
			if rc.OTime == 0 && rc.OppS >= rc.RoadS0+rc.Len {
				rc.OTime = rc.T
			}
			if rc.PTime == 0 && math.Hypot(c.X-rc.Finish.X, c.Z-rc.Finish.Z) < 12 {
				rc.PTime = rc.T
			}
		}
		if rc.Kind == RaceDrag && rc.OppS > dragLen+90 {
			rc.OppV = math.Max(0, rc.OppV-15*dt) // тормозит на выбеге
		}
		switch {
		case rc.PTime > 0 && (rc.OTime == 0 || rc.PTime < rc.OTime):
			gm.finishRace(true, fmt.Sprintf("ПОБЕДА! Твоё время %.2f с, скорость %d км/ч. +%d марок", rc.PTime, int(math.Abs(c.V)*3.6), rc.Rival.Bet*2))
		case rc.OTime > 0 && rc.PTime == 0 && rc.T > rc.OTime+0.01:
			gm.finishRace(false, fmt.Sprintf("Проиграл: %s пришёл первым за %.2f с. Ставка ушла ему.", rc.Rival.Name, rc.OTime))
		case rc.T > 180:
			gm.finishRace(false, "Гонка не закончена за 3 минуты — проигрыш.")
		}
	case PhaseDone:
		if rc.Kind == RaceDrag && rc.OppV > 0 {
			rc.OppV = math.Max(0, rc.OppV-12*dt)
			op := V3{rc.Opp.CarX, 0, rc.Opp.CarZ}.Add(rc.Dir.Mul(rc.OppV * dt))
			rc.Opp.CarX, rc.Opp.CarZ = op.X, op.Z
		}
		if rc.T > 25 {
			gm.race = nil
		}
	}
}

// curveLimit — соперник сбрасывает скорость в поворотах.
func (gm *Game) curveLimit(s float64) float64 {
	_, t0 := gm.world.roadAt(s + 15)
	_, t1 := gm.world.roadAt(s + 60)
	a := math.Acos(clamp(t0.Dot(t1), -1, 1))
	if a < 0.02 {
		return 999
	}
	k := a / 45 // кривизна, 1/м
	return math.Sqrt(8.5 / k)
}

func (gm *Game) finishRace(win bool, msg string) {
	rc := gm.race
	rc.Phase, rc.T, rc.Result = PhaseDone, 0, msg
	if win {
		gm.st.Money += rc.Rival.Bet * 2
		gm.Good(msg)
	} else {
		gm.Bad(msg)
	}
}

// ---------- отрисовка ----------

func (gm *Game) drawDragStrip(camP V3) {
	w := gm.world
	if w.DragDir.X == 0 || w.DragA.Dist2D(camP) > 900 {
		return
	}
	a := w.DragA
	asph := color.RGBA{58, 58, 62, 255}
	setDecal(3)
	quad(V3{a.X - 25, 0.006, a.Z - 6.5}, V3{a.X - 25, 0.006, a.Z + 6.5}, V3{a.X + dragLen + 115, 0.006, a.Z + 6.5}, V3{a.X + dragLen + 115, 0.006, a.Z - 6.5}, asph)
	setDecal(4)
	defer setDecal(0)
	white := color.RGBA{235, 235, 230, 255}
	// осевая, края, старт и финиш
	for x := a.X - 20; x < a.X+dragLen+110; x += 8 {
		quad(V3{x, 0.01, a.Z - 0.08}, V3{x, 0.01, a.Z + 0.08}, V3{x + 4, 0.01, a.Z + 0.08}, V3{x + 4, 0.01, a.Z - 0.08}, white)
	}
	for _, sz := range []float64{-6.2, 6.2} {
		quad(V3{a.X - 25, 0.01, a.Z + sz - 0.1}, V3{a.X - 25, 0.01, a.Z + sz + 0.1}, V3{a.X + dragLen + 115, 0.01, a.Z + sz + 0.1}, V3{a.X + dragLen + 115, 0.01, a.Z + sz - 0.1}, white)
	}
	quad(V3{a.X - 0.3, 0.012, a.Z - 6.2}, V3{a.X - 0.3, 0.012, a.Z + 6.2}, V3{a.X + 0.3, 0.012, a.Z + 6.2}, V3{a.X + 0.3, 0.012, a.Z - 6.2}, white)
	for i := 0; i < 10; i++ { // шахматка на финише
		for j := 0; j < 2; j++ {
			c := white
			if (i+j)%2 == 0 {
				c = color.RGBA{20, 20, 20, 255}
			}
			x := a.X + dragLen + float64(j)*0.7
			z := a.Z - 6.2 + float64(i)*1.24
			quad(V3{x, 0.013, z}, V3{x, 0.013, z + 1.24}, V3{x + 0.7, 0.013, z + 1.24}, V3{x + 0.7, 0.013, z}, c)
		}
	}
	setDecal(0)
	// финишная арка
	fx := a.X + dragLen
	drawBoxMM(V3{fx - 0.2, 0, a.Z - 7.2}, V3{fx + 0.2, 5, a.Z - 6.8}, color.RGBA{200, 200, 205, 255})
	drawBoxMM(V3{fx - 0.2, 0, a.Z + 6.8}, V3{fx + 0.2, 5, a.Z + 7.2}, color.RGBA{200, 200, 205, 255})
	drawBoxMM(V3{fx - 0.3, 4.6, a.Z - 7.2}, V3{fx + 0.3, 5.4, a.Z + 7.2}, color.RGBA{200, 50, 35, 255})
	// «ёлка» светофора на старте
	tx := a.X + 1.5
	drawBoxMM(V3{tx - 0.1, 0, a.Z - 0.1}, V3{tx + 0.1, 2.4, a.Z + 0.1}, color.RGBA{40, 40, 44, 255})
	drawBoxMM(V3{tx - 0.18, 2.4, a.Z - 0.35}, V3{tx + 0.18, 3.9, a.Z + 0.35}, color.RGBA{25, 25, 28, 255})
	lit := -1
	green := false
	if rc := gm.race; rc != nil && rc.Kind == RaceDrag {
		switch rc.Phase {
		case PhaseCount:
			lit = int(rc.T)
		case PhaseGo:
			green = rc.T < 4
		}
	}
	for i := 0; i < 3; i++ {
		c := color.RGBA{90, 70, 20, 255}
		if lit >= i {
			c = color.RGBA{255, 200, 40, 255}
		}
		for _, sz := range []float64{-0.18, 0.18} {
			sphere(rv(V3{tx - 0.2, 3.6 - float64(i)*0.32, a.Z + sz}), 0.1, c)
		}
	}
	gc := color.RGBA{30, 80, 30, 255}
	if green {
		gc = color.RGBA{60, 255, 80, 255}
	}
	for _, sz := range []float64{-0.18, 0.18} {
		sphere(rv(V3{tx - 0.2, 2.6, a.Z + sz}), 0.11, gc)
	}
}

func (gm *Game) drawRace() {
	rc := gm.race
	if rc == nil {
		return
	}
	drawShadowBlob(rc.Opp.Pose(), 0.95, 2.25)
	drawStaticCar(rc.Opp, false)
	drawDriver(rc.Opp.Pose(), 0)
	if rc.Kind == RaceStreet {
		// стартовая и финишная арки на трассе
		for _, p := range []V3{rc.Start, rc.Finish} {
			right := V3{-rc.Dir.Z, 0, rc.Dir.X}
			l, r := p.Add(right.Mul(5)), p.Add(right.Mul(-5))
			drawBoxMM(V3{l.X - 0.2, 0, l.Z - 0.2}, V3{l.X + 0.2, 5, l.Z + 0.2}, color.RGBA{200, 50, 35, 255})
			drawBoxMM(V3{r.X - 0.2, 0, r.Z - 0.2}, V3{r.X + 0.2, 5, r.Z + 0.2}, color.RGBA{200, 50, 35, 255})
			drawLimb(V3{l.X, 5, l.Z}, V3{r.X, 5, r.Z}, 0.25, 0.25, color.RGBA{240, 240, 235, 255})
		}
	}
}

func (gm *Game) drawRaceHUD() {
	rc := gm.race
	if rc == nil {
		return
	}
	cx := ScreenW / 2
	var lines []string
	kind := "Драг 402 м"
	if rc.Kind == RaceStreet {
		kind = "Уличная гонка 1,5 км"
	}
	lines = append(lines, fmt.Sprintf("%s · соперник: %s · ставка %d", kind, rc.Rival.Name, rc.Rival.Bet))
	switch rc.Phase {
	case PhaseToStart:
		if rc.Kind == RaceDrag {
			lines = append(lines, "Подъезжай к стартовой черте (левая полоса) и остановись")
		} else {
			lines = append(lines, "Встань на трассе рядом с соперником и остановись")
		}
	case PhaseCount:
		lines = append(lines, strings.Repeat("● ", int(rc.T)+1)+"  ЖДИ ЗЕЛЁНЫЙ!")
	case PhaseGo:
		lines = append(lines, fmt.Sprintf("ГАЗ!  %.2f с · %d км/ч", rc.T, int(math.Abs(gm.car.V)*3.6)))
	case PhaseDone:
		lines = append(lines, rc.Result)
	}
	panelText(lines, cx-300, 90, color.RGBA{255, 220, 120, 255})
}
