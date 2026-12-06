package main

import (
	"encoding/json"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sunkGame — игра с «Пайнвудом» и давними машинами на дне обеих рек.
func sunkGame(t *testing.T) *Game {
	t.Helper()
	gm := wreckGame(t)
	gm.sunkTick(0.1)
	if !gm.st.SunkInit || len(gm.st.Sunk) == 0 {
		t.Fatal("давние машины на дне не появились")
	}
	return gm
}

// riverOf — в какой реке точка.
func riverOf(w *World, x, z float64) string {
	best, name := 1e18, ""
	for _, r := range w.Rivers {
		if d := segDistPoly([2]float64{x, z}, r.Pts); d < best {
			best, name = d, r.Name
		}
	}
	return name
}

// diveNear — нырнул в 4.5 м за машиной, глаза в метре над ней.
func diveNear(gm *Game, sc *SunkCar) Pose {
	pose := gm.wreckPose(sc.CD, sc.Tilt)
	b := pose.ToWorld(V3{0, 0, -4.5})
	diveTo(gm, b.X, b.Z, pose.P.Y+1.0)
	return pose
}

func TestSunkCarsSpawn(t *testing.T) {
	gm := sunkGame(t)
	s, w := gm.st, gm.world
	if len(s.Sunk) != sunkOldN {
		t.Fatalf("давних машин на дне %d, а должно быть %d", len(s.Sunk), sunkOldN)
	}
	wr := s.Wreck
	rivers := map[string]int{}
	for i, sc := range s.Sunk {
		c := sc.CD
		if sc.fresh() || sc.Found || sc.price() != sunkOldPrice {
			t.Fatalf("машина %d: свежая=%v найдена=%v цена %d", i, sc.fresh(), sc.Found, sc.price())
		}
		if !w.sunkSpotOK(c.CarX, c.CarZ, 2.6, 35) || w.onBridgeSpan(c.CarX, c.CarZ) {
			t.Fatalf("«%s» лежит на мелком месте или у моста", c.Name)
		}
		if p := gm.wreckPose(c, sc.Tilt); p.P.Y > -2.6 {
			t.Fatalf("«%s» не на дне: y=%.2f", c.Name, p.P.Y)
		}
		for _, o := range []*CarData{wr.Woody, wr.Cop} {
			if d := math.Hypot(c.CarX-o.CarX, c.CarZ-o.CarZ); d < 60 {
				t.Fatalf("«%s» в %.0f м от «%s»", c.Name, d, o.Name)
			}
		}
		for j := 0; j < i; j++ {
			o := s.Sunk[j].CD
			if d := math.Hypot(c.CarX-o.CarX, c.CarZ-o.CarZ); d < 90 {
				t.Fatalf("машины %d и %d лежат кучей: %.0f м", i, j, d)
			}
		}
		if c.Grime != 1 || c.Battery != 0 || c.Fuel != 0 || c.Price != 0 || c.Washed != nil || c.Abandoned || c.DoorL != 0 {
			t.Fatalf("«%s» не похожа на утонувшую: %+v", c.Name, *c)
		}
		if !longBed(c) && c.Rust < 0.6 {
			t.Fatalf("«%s» почти без ржавчины: %.2f", c.Name, c.Rust)
		}
		if !strings.HasPrefix(c.Name, "Утонувш") {
			t.Fatalf("странное имя: %q", c.Name)
		}
		rivers[riverOf(w, c.CarX, c.CarZ)]++
	}
	if rivers["Сава"] < 3 || rivers["Дунав"] < 3 {
		t.Fatalf("машины не в обеих реках: %v", rivers)
	}
	// плывёшь вдоль реки — до ближайшей машины недалеко (вместе с «Пайнвудом»)
	var gaps []float64
	for _, r := range w.Rivers {
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			l := math.Hypot(b[0]-a[0], b[1]-a[1])
			for k := 0.0; k < l; k += 10 {
				x, z := a[0]+(b[0]-a[0])*k/l, a[1]+(b[1]-a[1])*k/l
				if math.Hypot(x, z) > 1000 {
					continue
				}
				best := 1e18
				for _, wc := range gm.wreckCars() {
					best = math.Min(best, math.Hypot(wc.cd.CarX-x, wc.cd.CarZ-z))
				}
				gaps = append(gaps, best)
			}
		}
	}
	sort.Float64s(gaps)
	med, p90 := gaps[len(gaps)/2], gaps[len(gaps)*9/10]
	t.Logf("реки: %v; до ближайшей машины на дне: медиана %.0f м, 90%% — %.0f м, худшее %.0f м", rivers, med, p90, gaps[len(gaps)-1])
	if med > 160 || p90 > 320 {
		t.Fatalf("машин на дне слишком мало: медиана %.0f м, 90%% — %.0f м", med, p90)
	}
	// второй раз не появляются; у каждой есть id для прицела
	n := len(s.Sunk)
	gm.sunkTick(0.1)
	if len(s.Sunk) != n {
		t.Fatal("давние машины появились ещё раз")
	}
	ids := map[string]bool{}
	for _, wc := range gm.wreckCars() {
		ids[wc.id] = true
	}
	for i := range s.Sunk {
		if !ids[sunkID(i)] {
			t.Fatalf("машины %d нет среди затонувших", i)
		}
	}
}

func TestFindSunkCarByDiving(t *testing.T) {
	gm := sunkGame(t)
	s := gm.st
	sc := s.Sunk[0]
	pose := gm.wreckPose(sc.CD, sc.Tilt)
	b := pose.ToWorld(V3{0, 0, -4.5})
	// над ней на поверхности — силуэт видно, но находка не засчитана
	diveTo(gm, b.X, b.Z, 0.14)
	gm.sunkTick(0.1)
	if sc.Found {
		t.Fatal("нашёл, не ныряя")
	}
	diveNear(gm, sc)
	gm.sunkTick(0.1)
	if !sc.Found || s.SunkFound != 1 {
		t.Fatal("нырнул к машине — находка не засчитана")
	}
	if m := lastMsg(gm); !strings.Contains(m, sc.CD.Name) || !strings.Contains(m, "(250 марок)") || !strings.Contains(m, "Лежит давно") {
		t.Fatalf("сообщение о находке: %q", m)
	}
	// под прицелом — «sunk:0» с подсказкой про водолаза
	aimCam(gm, pose.ToWorld(V3{0, 0.8, 0}))
	tg, ok := gm.wreckAt(gm.camRay())
	if !ok || tg.ID != sunkID(0) {
		t.Fatalf("машина на дне не под прицелом: %+v", tg)
	}
	if h := gm.wreckHint(tg); len(h) != 3 || h[0] != sc.CD.Name || !strings.Contains(h[2], "(250 марок)") {
		t.Fatalf("подсказка: %q", h)
	}
	// сквозь неё не проплыть
	cp := carPose(sc.CD.CarX, sc.CD.CarZ, sc.CD.CarH)
	in := cp.ToWorld(V3{0.5, 0, 0.3})
	diveTo(gm, in.X, in.Z, pose.P.Y+1.0)
	gm.pushOutOfWrecks()
	if l := cp.ToLocal(V3{gm.px, 0, gm.pz}); math.Abs(l.X) < 0.8 && math.Abs(l.Z) < 2.0 {
		t.Fatal("проплыл сквозь машину на дне")
	}
	// пять находок — достижение
	for i := 1; i < 5; i++ {
		diveNear(gm, s.Sunk[i])
		gm.sunkTick(0.1)
	}
	if s.SunkFound != 5 {
		t.Fatalf("найдено %d из 5", s.SunkFound)
	}
	if _, ok := gm.account().Ach["wreckhunt"]; !ok {
		t.Fatal("нет достижения «Подводный поисковик»")
	}
}

func TestRaiseSunkCar(t *testing.T) {
	gm := sunkGame(t)
	s := gm.st
	n := len(s.Sunk)
	sc := s.Sunk[3]
	s.Money = sunkOldPrice - 1
	if gm.raiseSunk(3) || len(s.Sunk) != n {
		t.Fatal("подняли без денег")
	}
	s.Money = 1000
	owned := len(s.Owned)
	gm.useWreck(Target{Kind: TWreck, ID: sunkID(3)}) // R по ней под водой
	if len(s.Sunk) != n-1 || len(s.Owned) != owned+1 || s.Owned[owned] != sc.CD || s.Money != 1000-sunkOldPrice {
		t.Fatal("машину не подняли во двор")
	}
	c := sc.CD
	if gm.world.waterBedAt(c.CarX, c.CarZ) > 0 || c.Items["rope"] == nil {
		t.Fatal("поднятая машина стоит в воде или без троса")
	}
	for _, o := range gm.otherCars() {
		if o != c && math.Hypot(o.CarX-c.CarX, o.CarZ-c.CarZ) < 2.5 {
			t.Fatalf("поднятую поставили на «%s»", o.Name)
		}
	}
	if !sc.Found || s.SunkFound != 1 {
		t.Fatal("поднятая не засчитана как найденная")
	}
	if _, ok := gm.account().Ach["salvage"]; !ok {
		t.Fatal("нет достижения «Со дна — во двор»")
	}
	if nw := s.News[len(s.News)-1].Text; !strings.Contains(nw, c.Name) {
		t.Fatalf("новость: %q", nw)
	}
	// старый id после подъёма никуда не указывает
	if _, x := gm.sunkByID(sunkID(n - 1)); x != nil {
		t.Fatal("id за концом списка указывает на машину")
	}
	// сохранение: машины на дне не теряются
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	st.fixup()
	if len(st.Sunk) != n-1 || !st.SunkInit || st.SunkFound != 1 || st.Sunk[0].CD.Name != s.Sunk[0].CD.Name || st.Sunk[0].CD.CarX != s.Sunk[0].CD.CarX {
		t.Fatal("после сохранения машины на дне не те")
	}
}

// plungeApproaches — где по кольцевой машина может свернуть не туда у каждого моста.
func plungeApproaches(gm *Game) map[int][][2]float64 {
	w := gm.world
	tc := gm.traffic[0]
	total := w.roadLength()[len(w.Road)]
	out := map[int][][2]float64{}
	for _, dir := range []float64{1, -1} {
		for x := 0.0; x < total; x += 1 {
			tc.S, tc.Dir, tc.V, tc.Sink = x, dir, 14, nil
			tc.place(w)
			if gm.startPlunge(tc) {
				out[tc.Sink.Span] = append(out[tc.Sink.Span], [2]float64{x, dir})
			}
		}
	}
	tc.Sink = nil
	return out
}

func TestTrafficDrivesIntoRiver(t *testing.T) {
	gm := sunkGame(t)
	s, w := gm.st, gm.world
	s.Day = 4
	rand.Seed(11)
	gm.traffic = newTraffic(w)
	gm.plungeSet, gm.plungeT = true, 1e9 // своя авария — только эта
	app := plungeApproaches(gm)
	for i := range w.Spans {
		if w.ringSpan(i) && len(app[i]) == 0 {
			t.Errorf("у моста %d («%s») машина никогда не съедет в реку", i, w.plungeWhere(w.Spans[i]))
		}
	}
	// каждый мост: машина съезжает, тонет, ложится на дно — её можно найти и поднять
	for i := range w.Spans {
		if len(app[i]) == 0 {
			continue
		}
		a := app[i][len(app[i])/2]
		tc := gm.traffic[0]
		tc.S, tc.Dir, tc.V, tc.Sink = a[0], a[1], 14, nil
		tc.place(w)
		if !gm.startPlunge(tc) {
			t.Fatalf("мост %d: не свернула", i)
		}
		p := tc.Sink
		sp := w.Spans[p.Span]
		// игрок смотрит с берега: за 40 м до поворота, в 12 м от дороги — в другую сторону
		f := V3{math.Sin(tc.CD.CarH), 0, -math.Cos(tc.CD.CarH)}
		side := V3{-f.Z, 0, f.X}.Mul(math.Copysign(1, p.Goal-p.H))
		stand := V3{tc.CD.CarX, 0, tc.CD.CarZ}.Sub(f.Mul(40)).Sub(side.Mul(12))
		if w.waterBedAt(stand.X, stand.Z) > 0 {
			stand = V3{tc.CD.CarX, 0, tc.CD.CarZ}.Sub(f.Mul(60))
		}
		gm.px, gm.pz, gm.inCar, gm.dead = stand.X, stand.Z, false, false
		gm.swim = swimState{}
		gm.msgs = nil
		sunk := len(s.Sunk)
		var wetAt, maxPitch, maxFill float64
		minY := 0.0
		settled := false
		for k := 0; k < 30*150; k++ {
			gm.trafficTick(1.0 / 30)
			if gm.traffic[0] != tc {
				settled = true
				break
			}
			if p.Wet && wetAt == 0 {
				wetAt = p.T
			}
			maxPitch = math.Max(maxPitch, tc.pose().Pt)
			maxFill = math.Max(maxFill, p.Fill)
			minY = math.Min(minY, p.Y)
		}
		if !settled {
			t.Fatalf("мост %d: машина так и не легла на дно (вода %.2f, y=%.2f)", i, p.Fill, p.Y)
		}
		if wetAt == 0 || wetAt > 8 {
			t.Fatalf("мост %d: до воды ехала %.1f с", i, wetAt)
		}
		if maxPitch < 0.1 {
			t.Fatalf("мост %d: тонула не носом вниз (наклон %.2f)", i, maxPitch)
		}
		if gm.dead {
			t.Fatalf("мост %d: игрока сбило", i)
		}
		said := false
		for _, m := range gm.msgs {
			said = said || strings.Contains(m.Text, "свернула не туда и съехала в реку")
		}
		if !said {
			t.Fatalf("мост %d: рядом съехала машина — а сообщения нет", i)
		}
		// вместо неё по кольцевой едет другая, далеко от игрока
		nt := gm.traffic[0]
		if nt.Sink != nil || nt.CD.Pose().P.Dist2D(gm.playerPos()) < 300 {
			t.Fatalf("мост %d: новая машина трафика появилась рядом или тонет", i)
		}
		if len(s.Sunk) != sunk+1 {
			t.Fatalf("мост %d: на дне не прибавилось машин", i)
		}
		sc := s.Sunk[len(s.Sunk)-1]
		c := sc.CD
		if sc.CD != tc.CD || !sc.fresh() || sc.Day != 4 || sc.price() != sunkFreshPrice {
			t.Fatalf("мост %d: свежая машина не та: %+v", i, *sc)
		}
		if !strings.HasSuffix(c.Name, " — съехала в реку у моста") || c.Grime != 1 || c.Battery != 0 || c.P["crankshaft"].Cond > 0.61 {
			t.Fatalf("мост %d: машина после реки: %q грязь %.1f", i, c.Name, c.Grime)
		}
		if !w.sunkSpotOK(c.CarX, c.CarZ, 2.0, 14) {
			t.Fatalf("мост %d: лежит на мелком месте или под мостом", i)
		}
		dist := segDist(c.CarX, c.CarZ, sp.A, sp.B)
		if dist > 140 {
			t.Fatalf("мост %d: унесло на %.0f м", i, dist)
		}
		want := w.plungeWhere(sp) + " — " + modelTitle(c) + ". Водитель выплыл сам, а машина лежит на дне метрах в " + strconv.Itoa(int(math.Round(dist/10)*10)) + " от моста"
		if nw := s.News[len(s.News)-1].Text; nw != want {
			t.Fatalf("мост %d: новость %q, а должна быть %q", i, nw, want)
		}
		t.Logf("мост %d: в воде через %.1f с, легла на дно в %.0f м от моста (y=%.2f, наклон до %.2f)", i, wetAt, dist, minY, maxPitch)
		// нырнул — нашёл свежую; поднял за 350
		diveNear(gm, sc)
		gm.sunkTick(0.1)
		if !sc.Found || !strings.Contains(lastMsg(gm), "Свежая") || !strings.Contains(lastMsg(gm), "(350 марок)") {
			t.Fatalf("мост %d: свежую не нашёл: %q", i, lastMsg(gm))
		}
		gm.swim = swimState{}
	}
}

func TestPlungeTimer(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	gm.traffic = newTraffic(w)
	G := w.G
	gm.px, gm.pz = G.X, G.Z
	if gm.nearRingBridge(250) {
		t.Fatal("гараж у моста кольцевой — проверка не получится")
	}
	gm.plungeTick(0)
	if !gm.plungeSet || gm.plungeT < 240 || gm.plungeT > 600 {
		t.Fatalf("первая авария через %.0f с", gm.plungeT)
	}
	t0 := gm.plungeT
	gm.plungeTick(1)
	if math.Abs(t0-gm.plungeT-1) > 1e-9 {
		t.Fatal("вдали от мостов часы аварий идут не 1:1")
	}
	// у моста кольцевой — втрое быстрее
	for i, sp := range w.Spans {
		if w.ringSpan(i) {
			bx, bz := w.nearestDry((sp.A[0]+sp.B[0])/2, (sp.A[1]+sp.B[1])/2)
			gm.px, gm.pz = bx, bz
			break
		}
	}
	if !gm.nearRingBridge(250) {
		t.Fatal("игрок не у моста")
	}
	t0 = gm.plungeT
	gm.plungeTick(1)
	if math.Abs(t0-gm.plungeT-plungeNearK) > 1e-9 {
		t.Fatalf("у моста часы аварий идут не втрое быстрее: %.2f", t0-gm.plungeT)
	}
	// одна авария за раз
	gm.traffic[0].Sink = &plunge{}
	t0 = gm.plungeT
	gm.plungeTick(5)
	if gm.plungeT != t0 {
		t.Fatal("пока одна машина тонет, часы следующей аварии идут")
	}
	gm.traffic[0].Sink = nil
	// пора: машины пробуют свернуть не каждый кадр, а четыре раза в секунду
	gm.plungeT, gm.plungeTry = -1, 0
	gm.plungeTick(0.01)
	if gm.plungeTry != 0.25 && !anySinking(gm) {
		t.Fatalf("после попытки пауза %.2f", gm.plungeTry)
	}
	// рано или поздно кто-нибудь съезжает: дальше снова 12–21 минута
	for k := 0; k < 30*600 && !anySinking(gm); k++ {
		gm.trafficTick(1.0 / 30)
	}
	if !anySinking(gm) {
		t.Fatal("за 10 минут у моста никто не съехал в реку")
	}
	if gm.plungeT < plungeEvery*0.8-1 || gm.plungeT > plungeEvery*1.4 {
		t.Fatalf("следующая авария через %.0f с", gm.plungeT)
	}
}

func anySinking(gm *Game) bool {
	for _, t := range gm.traffic {
		if t.Sink != nil {
			return true
		}
	}
	return false
}

func TestFreshSunkCap(t *testing.T) {
	gm := sunkGame(t)
	s := gm.st
	old := len(s.Sunk)
	for d := 1; d <= sunkFreshMax+2; d++ {
		cd := makeFullCar("sedan", [3]uint8{120, 30, 30})
		cd.Name = "Свежая " + strconv.Itoa(d)
		gm.addSunk(&SunkCar{CD: cd, Day: d, Seed: int64(d)})
	}
	fresh, days := 0, []int{}
	for _, sc := range s.Sunk {
		if sc.fresh() {
			fresh++
			days = append(days, sc.Day)
		}
	}
	if fresh != sunkFreshMax || len(s.Sunk) != old+sunkFreshMax || days[0] != 3 {
		t.Fatalf("свежих %d (дни %v), всего %d", fresh, days, len(s.Sunk))
	}
	if nw := s.News[len(s.News)-1].Text; nw != "Хозяин поднял со дна свою машину: Свежая 2" {
		t.Fatalf("новость: %q", nw)
	}
}

func TestSunkSpotNearMovesAway(t *testing.T) {
	gm := sunkGame(t)
	w := gm.world
	for i, sp := range w.Spans {
		m := [2]float64{(sp.A[0] + sp.B[0]) / 2, (sp.A[1] + sp.B[1]) / 2}
		if w.waterBedAt(m[0], m[1]) == 0 && w.riverEdge(m[0], m[1]) > 0 {
			continue // мост не над водой
		}
		x, z, ok := gm.sunkSpotNear(m[0], m[1])
		if !ok {
			t.Logf("мост %d: под ним машине лечь негде — её вытащат сразу", i)
			continue
		}
		if !w.sunkSpotOK(x, z, 2.0, 14) {
			t.Fatalf("мост %d: место %.0f,%.0f — мелко или под мостом", i, x, z)
		}
		for _, wc := range gm.wreckCars() {
			if math.Hypot(wc.cd.CarX-x, wc.cd.CarZ-z) < 6 {
				t.Fatalf("мост %d: легла на «%s»", i, wc.cd.Name)
			}
		}
	}
}

func TestSunkTextsTranslated(t *testing.T) {
	gm := sunkGame(t)
	s, w := gm.st, gm.world
	old := lang
	setLang("en")
	defer setLang(old)
	var all []string
	for _, sc := range s.Sunk {
		all = append(all, sc.CD.Name)
		all = append(all, gm.sunkHint(sc)...)
	}
	for _, g := range sunkGeneric {
		all = append(all, g.name)
	}
	cars := []*CarData{}
	for _, m := range []string{"yugo", "z101", "passat", ""} {
		for _, b := range []string{"sedan", "wagon", "pickup", "muscle", "sedan4"} {
			cd := makeFullCar(b, [3]uint8{1, 2, 3})
			cd.Model = m
			cars = append(cars, cd)
		}
	}
	for i := range w.Spans {
		for _, cd := range cars {
			all = append(all, modelTitle(cd)+" — съехала в реку у моста",
				w.plungeWhere(w.Spans[i])+" — "+modelTitle(cd)+". Водитель выплыл сам, а машина лежит на дне метрах в 40 от моста")
		}
	}
	all = append(all, w.plungeWhere(Span{}), "Хозяин поднял со дна свою машину: "+s.Sunk[0].CD.Name)
	// сообщения о находке и подъёме (давняя и свежая)
	fresh := &SunkCar{CD: cars[0], Day: 2, Seed: 5}
	fresh.CD.Name = modelTitle(fresh.CD) + " — съехала в реку у моста"
	gm.addSunk(fresh)
	gm.msgs = nil
	for _, sc := range []*SunkCar{s.Sunk[0], fresh} {
		diveNear(gm, sc)
		gm.sunkTick(0.1)
	}
	s.Money = 10000
	gm.raiseSunk(0)
	gm.raiseSunk(len(s.Sunk) - 1)
	s.Money = 0
	gm.raiseSunk(0)
	for _, m := range gm.msgs {
		all = append(all, m.Text)
	}
	for _, n := range s.News {
		all = append(all, n.Text)
	}
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
}
