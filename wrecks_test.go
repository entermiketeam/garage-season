package main

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// wreckGame — игра с затонувшими машинами на дне.
func wreckGame(t *testing.T) *Game {
	t.Helper()
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Diver")
	gm.st.Started = true
	rand.Seed(3)
	gm.wreckTick(0.1)
	if gm.st.Wreck == nil {
		t.Fatal("затонувшие машины не появились")
	}
	return gm
}

// diveTo — герой под водой в точке p, глаза на высоте eyeY.
func diveTo(gm *Game, x, z, eyeY float64) {
	gm.px, gm.pz = x, z
	sw := &gm.swim
	sw.Depth = gm.world.waterBedAt(x, z)
	sw.On = true
	sw.Dive = swimEye - eyeY
	sw.Off = swimEye - sw.Dive - gm.eye
	sw.Breath = swimBreathCap()
}

// aimCam — повернуть камеру на точку.
func aimCam(gm *Game, p V3) {
	o, _ := gm.camRay()
	d := p.Sub(o)
	gm.yaw = math.Atan2(d.X, -d.Z)
	gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
}

func TestRiverWreckSpawn(t *testing.T) {
	gm := wreckGame(t)
	s, w := gm.st, gm.world
	wr := s.Wreck
	if !isPinewood(wr.Woody) || wr.Woody.Body != "wagon" {
		t.Fatalf("на дне не «Пайнвуд»-универсал: %q %q", wr.Woody.Model, wr.Woody.Body)
	}
	if wr.Cop == nil || wr.Cop.Model != "z101" {
		t.Fatal("рядом нет старой милицейской «Заставы»")
	}
	for _, c := range []*CarData{wr.Woody, wr.Cop} {
		if d := w.waterBedAt(c.CarX, c.CarZ); d < riverMaxBed-0.01 {
			t.Fatalf("«%s» лежит на мелком месте: %.2f м", c.Name, d)
		}
		if w.onBridgeSpan(c.CarX, c.CarZ) {
			t.Fatal("машина лежит под мостом")
		}
	}
	if d := math.Hypot(wr.Woody.CarX-wr.Cop.CarX, wr.Woody.CarZ-wr.Cop.CarZ); d < 3 || d > 8 {
		t.Fatalf("милицейская машина не рядом: %.1f м", d)
	}
	if wr.Woody.Items[rodID] == nil {
		t.Fatal("в багажнике нет удочки")
	}
	if p := gm.wreckPose(wr.Woody, wr.WTilt); p.P.Y > -riverMaxBed+0.05 {
		t.Fatalf("машина не на дне: y=%.2f", p.P.Y)
	}
	if n := s.News[len(s.News)-1].Text; !strings.Contains(n, "Рыбаки") || !strings.Contains(n, "машина") {
		t.Fatalf("нет подсказки рыбаков: %q", n)
	}
	// второй раз не появляются, место не меняется
	x := wr.Woody.CarX
	gm.wreckTick(0.1)
	if s.Wreck != wr || wr.Woody.CarX != x {
		t.Fatal("затонувшие машины появились заново")
	}
	// все, кто есть в мире, не лежат в реке (и затонувшие не мешают relocateFromWater)
	if gm.relocateFromWater() != 0 {
		t.Fatal("после появления затонувших что-то пришлось вытаскивать из реки")
	}
}

func TestCarpsSometimes(t *testing.T) {
	gm := wreckGame(t)
	s := gm.st
	empty, full := 0, 0
	for day := 1; day <= 40; day++ {
		s.Day = day
		ks := gm.carpsToday()
		if len(ks) == 0 {
			empty++
		} else {
			full++
		}
		again := gm.carpsToday()
		if len(again) != len(ks) {
			t.Fatal("караси за день поменялись")
		}
		for _, k := range ks {
			p, d := k.at(12.3)
			if math.Abs(p.X) > 1.6 || math.Abs(p.Z-k.c.Z) > 2.8 || p.Y < 0.3 || p.Y > 1.3 || math.Abs(d.Len()-1) > 1e-6 {
				t.Fatalf("карась уплыл не туда: %+v %+v", p, d)
			}
		}
	}
	if empty == 0 || full == 0 {
		t.Fatalf("караси должны быть иногда: дней с ними %d, без них %d", full, empty)
	}
}

func TestFindWreckTakeRodRaise(t *testing.T) {
	gm := wreckGame(t)
	s := gm.st
	wr := s.Wreck
	wd := wr.Woody
	pose := gm.wreckPose(wd, wr.WTilt)
	// сверху (голова над водой) машины не видно и не взять
	behind := pose.ToWorld(V3{0, 0, -3.6})
	diveTo(gm, behind.X, behind.Z, 0.14)
	aimCam(gm, pose.ToWorld(V3{0, 0.9, -2.05}))
	if _, ok := gm.wreckAt(gm.camRay()); ok {
		t.Fatal("затонувшую машину видно с поверхности")
	}
	// нырнул к пятой двери
	diveTo(gm, behind.X, behind.Z, pose.P.Y+1.0)
	gm.wreckTick(0.1)
	if !wr.Found {
		t.Fatal("подплыл к машине — а находка не засчитана")
	}
	if _, ok := gm.account().Ach["treasure"]; !ok {
		t.Fatal("нет достижения «Кладоискатель»")
	}
	aimCam(gm, pose.ToWorld(V3{0, 0.85, -2.05}))
	tg, ok := gm.wreckAt(gm.camRay())
	if !ok || tg.ID != "trunk" {
		t.Fatalf("пятая дверь не под прицелом: %+v", tg)
	}
	gm.useWreck(tg)
	for i := 0; i < 60*3; i++ {
		gm.wreckTick(1.0 / 60)
	}
	if wd.TrunkOpen < 0.99 {
		t.Fatalf("багажник не открылся: %.2f", wd.TrunkOpen)
	}
	it := wd.Items[rodID]
	pose = gm.wreckPose(wd, wr.WTilt)
	aimCam(gm, pose.ToWorld(it.P))
	tg, ok = gm.wreckAt(gm.camRay())
	if !ok || tg.ID != "rod" {
		t.Fatalf("удочка не под прицелом: %+v", tg)
	}
	gm.takeRod()
	if gm.held != rodID || wd.Items[rodID] != nil {
		t.Fatal("удочку не взял")
	}
	// с удочкой можно плыть
	if gm.swimBlocked() != "" {
		t.Fatal("с удочкой в руках не даёт плыть")
	}
	// водолаз с краном: без денег — нет
	s.Money = wreckRaisePrice - 1
	if gm.raiseWoody() {
		t.Fatal("подняли без денег")
	}
	s.Money = 1000
	owned := len(s.Owned)
	if !gm.raiseWoody() {
		t.Fatal("«Пайнвуд» не подняли")
	}
	if s.Money != 1000-wreckRaisePrice || len(s.Owned) != owned+1 || !isPinewood(s.Owned[owned]) || wr.Woody != nil {
		t.Fatal("«Пайнвуд» не стал своей машиной во дворе")
	}
	c := s.Owned[owned]
	if gm.world.waterBedAt(c.CarX, c.CarZ) > 0 || c.Items["rope"] == nil {
		t.Fatal("поднятый «Пайнвуд» стоит в воде или без троса")
	}
	if wr.Cop == nil || len(gm.wreckCars()) != 1 {
		t.Fatal("милицейская машина должна остаться на дне")
	}
}

func TestWreckIsSolidUnderwater(t *testing.T) {
	gm := wreckGame(t)
	wr := gm.st.Wreck
	wd := wr.Woody
	pose := gm.wreckPose(wd, wr.WTilt)
	// на глубине машины сквозь неё не проплыть (заплыл сбоку к двери)
	cp := carPose(wd.CarX, wd.CarZ, wd.CarH)
	in := cp.ToWorld(V3{0.6, 0, 0.3})
	diveTo(gm, in.X, in.Z, pose.P.Y+1.0)
	gm.pushOutOfWrecks()
	if l := carPose(wd.CarX, wd.CarZ, wd.CarH).ToLocal(V3{gm.px, 0, gm.pz}); math.Abs(l.X) < 0.85 && math.Abs(l.Z) < 2.1 {
		t.Fatal("проплыл сквозь затонувшую машину")
	}
	// над ней — глубже крыши не нырнуть
	gm.px, gm.pz = wd.CarX, wd.CarZ
	d := gm.world.waterBedAt(gm.px, gm.pz)
	lim := gm.diveLimit(d)
	if lim >= d-0.35 || swimEye-lim < pose.P.Y+1.3 {
		t.Fatalf("над машиной ныряешь сквозь крышу: предел %.2f при глубине %.2f", lim, d)
	}
	// а с поверхности над ней плыть можно — и нырнув до предела над крышей тоже
	for _, eye := range []float64{swimEye, swimEye - lim} {
		diveTo(gm, wd.CarX+0.2, wd.CarZ+0.3, eye)
		x, z := gm.px, gm.pz
		gm.pushOutOfWrecks()
		if gm.px != x || gm.pz != z {
			t.Fatalf("над машиной не проплыть (глаза на %.2f м)", eye)
		}
	}
}

func TestWreckNewsNamesItsRiver(t *testing.T) {
	w := NewWorld()
	rivers := map[string]int{}
	for seed := int64(1); seed <= 40; seed++ {
		wr := newRiverWreck(w, rand.New(rand.NewSource(seed)))
		if wr == nil {
			t.Fatalf("сид %d: машинам негде лечь", seed)
		}
		rivers[wr.River]++
		n := w.wreckNews(wr)
		want := "через Саву"
		if wr.River == "Дунав" {
			want = "через Дунав"
		}
		if !strings.Contains(n, want) {
			t.Fatalf("сид %d: машина в «%s», а новость: %q", seed, wr.River, n)
		}
		// мост из новости — через эту же реку, и ближе него через неё мостов нет
		var r *River
		for i := range w.Rivers {
			if w.Rivers[i].Name == wr.River {
				r = &w.Rivers[i]
			}
		}
		best := 1e18
		for _, sp := range w.Spans {
			m := [2]float64{(sp.A[0] + sp.B[0]) / 2, (sp.A[1] + sp.B[1]) / 2}
			if segDistPoly(m, r.Pts) < r.HW+5 {
				best = math.Min(best, math.Hypot(m[0]-wr.Woody.CarX, m[1]-wr.Woody.CarZ))
			}
		}
		if best < 1e17 && !strings.Contains(n, " "+strconv.Itoa(int(math.Round(best/10)*10))+" м ") {
			t.Fatalf("сид %d: до моста через %s %.0f м, а в новости: %q", seed, wr.River, best, n)
		}
	}
	t.Logf("реки: %v", rivers)
}

func TestOldWreckNewsFixed(t *testing.T) {
	gm := wreckGame(t)
	s := gm.st
	right := gm.world.wreckNews(s.Wreck)
	// новость из первой версии (мост через другую реку) и чужая новость
	s.News = append(s.News[:0], News{3, 9, "Рыбаки с моста через Дунав жалуются: в 110 м выше по течению крючки цепляются за что-то большое и железное — говорят, на дне лежит старая машина"},
		News{4, 8, "В «Пекаре «Пончик»» новый рецепт бурека — очередь с утра до обеда"})
	gm.wreckNewsFixed = false
	gm.wreckTick(0.1)
	if s.News[0].Text != right || s.News[0].Day != 3 {
		t.Fatalf("старая новость не поправлена: %q", s.News[0].Text)
	}
	if !strings.Contains(s.News[1].Text, "Пончик") {
		t.Fatal("поправка задела другую новость")
	}
}
