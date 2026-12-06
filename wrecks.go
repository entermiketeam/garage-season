package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strconv"
	"strings"
)

// Затонувшие машины. В каждом мире где-то на дне реки (в глубоком месте подальше от мостов,
// место выбирается случайно; почти всегда это Дунав — на Саве у города мосты через каждые
// несколько сотен метров) лежит «Торвал Пайнвуд» — универсал с деревянными бортами, а рядом —
// старая милицейская «Застава 101». Найти их можно только нырнув: сверху вода мутная,
// подсказки — новость от рыбаков и пузыри на воде над тем местом.
//   - В машинах иногда (в одни дни да, в другие нет) плавают караси — заплывают в окна.
//   - У «Пайнвуда» в багажнике лежит удочка: R по пятой двери — открыть, ЛКМ по удочке — взять.
//   - R по самому «Пайнвуду» — водолаз с краном вытащит его и привезёт во двор (wreckRaisePrice).
//   - Милицейскую машину водолаз не трогает: это имущество милиции.

const (
	TWreck          = 10
	wreckRaisePrice = 400
	wreckReach      = 2.8
	wreckSink       = 0.1 // колёса ушли в ил
)

type RiverWreck struct {
	Woody *CarData   `json:"woody,omitempty"` // «Пайнвуд» (nil — его уже вытащили)
	Cop   *CarData   `json:"cop,omitempty"`   // старая милицейская «Застава»
	WTilt [2]float64 `json:"w_tilt"`          // крен и наклон «Пайнвуда» на дне
	CTilt [2]float64 `json:"c_tilt"`
	Seed  int64      `json:"seed"`
	River string     `json:"river"`
	Found bool       `json:"found,omitempty"` // игрок уже видел их под водой
}

const (
	woodyName = "Торвал Пайнвуд '78 — универсал с деревянными бортами, пролежал на дне реки"
	copName   = "Милицейская «Застава 101» — затонула ещё в восьмидесятых"
)

// wreckSpot — глубокое ровное место в реке, подальше от мостов: x, z, курс и имя реки.
func (w *World) wreckSpot(rng *rand.Rand) (float64, float64, float64, string, bool) {
	type cand struct {
		x, z, h float64
		river   string
	}
	var list []cand
	for i := range w.Rivers {
		r := &w.Rivers[i]
		lat := r.HW - 14
		if lat < 1 {
			continue
		}
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dx, dz)
			if l < 30 {
				continue
			}
			ux, uz := dx/l, dz/l
			for f := 0.1; f < 0.95; f += 0.08 {
				o := (rng.Float64()*2 - 1) * lat
				x, z := a[0]+dx*f-uz*o, a[1]+dz*f+ux*o
				if math.Hypot(x, z) > 1100 || !w.wreckSpotOK(x, z) {
					continue
				}
				h := math.Atan2(ux, -uz) + (rng.Float64()-0.5)*1.4
				// рядом должна поместиться и милицейская машина
				cx, cz, _ := copBeside(x, z, h)
				if !w.wreckSpotOK(cx, cz) {
					continue
				}
				list = append(list, cand{x, z, h, r.Name})
			}
		}
	}
	if len(list) == 0 {
		return 0, 0, 0, "", false
	}
	c := list[rng.Intn(len(list))]
	return c.x, c.z, c.h, c.river, true
}

// wreckSpotOK — под машиной везде максимальная глубина, и до мостов далеко.
func (w *World) wreckSpotOK(x, z float64) bool {
	for _, p := range [][2]float64{{0, 0}, {3, 0}, {-3, 0}, {0, 3}, {0, -3}} {
		if w.waterBedAt(x+p[0], z+p[1]) < riverMaxBed-0.01 {
			return false
		}
	}
	for _, sp := range w.Spans {
		if segDist(x, z, sp.A, sp.B) < sp.HW+60 {
			return false
		}
	}
	return true
}

// copBeside — где лежит милицейская машина: сбоку от «Пайнвуда», чуть развёрнута.
func copBeside(x, z, h float64) (float64, float64, float64) {
	fx, fz := math.Sin(h), -math.Cos(h)
	rx, rz := -fz, fx
	return x + rx*4.3 + fx*1.6, z + rz*4.3 + fz*1.6, h + 0.65
}

// newRiverWreck — машины на дне (вызывается один раз за игру).
func newRiverWreck(w *World, rng *rand.Rand) *RiverWreck {
	x, z, h, river, ok := w.wreckSpot(rng)
	if !ok {
		return nil
	}
	wr := &RiverWreck{Seed: rng.Int63(), River: river}
	wr.Woody = makePinewood(rng, woodyName, 0)
	wr.Woody.CarX, wr.Woody.CarZ, wr.Woody.CarH = x, z, h
	wr.Woody.Items[rodID] = &Item{P: rodTrunkPos, Car: true} // удочка в багажнике
	cop := makeModel(rng, carModel{"z101", "hatch5", copName, 0, 0}, true, 0.55)
	cop.Color, cop.Metal, cop.TwoTone = [3]uint8{232, 232, 226}, false, false
	cop.Rust, cop.RustInit, cop.Grime = 0.9, true, 1
	cop.Dent = [4]float64{rng.Float64() * 0.4, rng.Float64() * 0.3, 0.2 + rng.Float64()*0.4, rng.Float64() * 0.3}
	cop.Battery = 0
	cop.CarX, cop.CarZ, cop.CarH = copBeside(x, z, h)
	wr.Cop = cop
	knockOutGlass(cop) // со дна: боковые и заднее выбиты, лобовое в трещинах («Пайнвуд» — уже)
	wr.WTilt = [2]float64{(rng.Float64() - 0.5) * 0.08, -0.03 - rng.Float64()*0.04}
	wr.CTilt = [2]float64{0.06 + rng.Float64()*0.08, 0.03 + rng.Float64()*0.04}
	return wr
}

// rodTrunkPos — удочка лежит поперёк багажника универсала, у самой пятой двери.
var rodTrunkPos = V3{0, trunkFloorY + rodSize.Y/2, -1.86}

// wreckPose — поза машины на дне (с креном и наклоном).
func (gm *Game) wreckPose(cd *CarData, tilt [2]float64) Pose {
	p := carPose(cd.CarX, cd.CarZ, cd.CarH)
	p.P.Y = -gm.world.waterBedAt(cd.CarX, cd.CarZ) - wreckSink
	p.R, p.Pt = tilt[0], tilt[1]
	return p
}

type wreckCar struct {
	cd   *CarData
	pose Pose
	id   string
}

// wreckCars — машины на дне, которые сейчас там лежат: «Пайнвуд», милицейская и остальные
// (давние и свежие — sunk.go, id "sunk:N").
func (gm *Game) wreckCars() []wreckCar {
	var out []wreckCar
	if wr := gm.st.Wreck; wr != nil {
		if wr.Woody != nil {
			out = append(out, wreckCar{wr.Woody, gm.wreckPose(wr.Woody, wr.WTilt), "woody"})
		}
		if wr.Cop != nil {
			out = append(out, wreckCar{wr.Cop, gm.wreckPose(wr.Cop, wr.CTilt), "cop"})
		}
	}
	for i, sc := range gm.st.Sunk {
		out = append(out, wreckCar{sc.CD, gm.wreckPose(sc.CD, sc.Tilt), sunkID(i)})
	}
	return out
}

// wreckNews — подсказка рыбаков: у какого моста и как далеко по течению.
func (w *World) wreckNews(wr *RiverWreck) string {
	cd := wr.Woody
	if cd == nil {
		return ""
	}
	// мост — только через ту же реку (у слияния Савы и Дуная ближе может оказаться чужой)
	over := func(m V3) bool { return w.riverEdge(m.X, m.Z) <= 5 }
	for i := range w.Rivers {
		if r := &w.Rivers[i]; r.Name == wr.River {
			over = func(m V3) bool { return segDistPoly([2]float64{m.X, m.Z}, r.Pts) < r.HW+5 }
		}
	}
	best, bp := 1e18, V3{}
	for _, sp := range w.Spans {
		m := V3{(sp.A[0] + sp.B[0]) / 2, 0, (sp.A[1] + sp.B[1]) / 2}
		if !over(m) {
			continue // не через эту реку
		}
		if d := math.Hypot(m.X-cd.CarX, m.Z-cd.CarZ); d < best {
			best, bp = d, m
		}
	}
	head := "Рыбаки с моста через Саву жалуются: в "
	if wr.River == "Дунав" {
		head = "Рыбаки с моста через Дунав жалуются: в "
	}
	tail := " м ниже по течению крючки цепляются за что-то большое и железное — говорят, на дне лежит старая машина"
	if f := w.riverFlow(cd.CarX, cd.CarZ); f.X*(cd.CarX-bp.X)+f.Z*(cd.CarZ-bp.Z) < 0 {
		tail = " м выше по течению крючки цепляются за что-то большое и железное — говорят, на дне лежит старая машина"
	}
	if best > 1e17 {
		return "Рыбаки жалуются: в реке крючки цепляются за что-то большое и железное — говорят, на дне лежит старая машина"
	}
	return head + strconv.Itoa(int(math.Round(best/10)*10)) + tail
}

// wreckTick — затонувшие машины: появляются один раз, находятся, открывается багажник.
func (gm *Game) wreckTick(dt float64) {
	s := gm.st
	if !s.Started {
		return
	}
	if !s.WreckInit {
		s.WreckInit = true
		s.Wreck = newRiverWreck(gm.world, rand.New(rand.NewSource(rand.Int63())))
		if s.Wreck != nil {
			gm.addNews(gm.world.wreckNews(s.Wreck))
		}
	}
	wr := s.Wreck
	if wr == nil || wr.Woody == nil {
		return
	}
	if !gm.wreckNewsFixed {
		gm.wreckNewsFixed = true
		gm.fixWreckNews()
	}
	// багажник открывается плавно (R по пятой двери)
	wd := wr.Woody
	goal := b2f(gm.wreckTrunkOpen)
	if !gm.wreckTrunkSet {
		gm.wreckTrunkSet, gm.wreckTrunkOpen = true, wd.TrunkOpen > 0.5
		goal = b2f(gm.wreckTrunkOpen)
	}
	wd.TrunkOpen = approach(wd.TrunkOpen, goal, dt*0.9) // вода держит — медленно
	// нашёл: нырнул и подплыл поближе
	if !wr.Found && gm.eyeY() < -0.6 && math.Hypot(gm.px-wd.CarX, gm.pz-wd.CarZ) < 9 {
		wr.Found = true
		gm.achieve("treasure")
		gm.snd.Click(4)
		gm.Good("Нашёл! На дне лежит «Торвал Пайнвуд» — универсал с деревянными бортами, а рядом старая милицейская «Застава»")
	}
}

// fixWreckNews — первая версия могла взять мост через другую реку (у слияния Савы и Дуная)
// и неверно указать расстояние и сторону течения: поправить уже записанную новость рыбаков.
func (gm *Game) fixWreckNews() {
	want := gm.world.wreckNews(gm.st.Wreck)
	rw := []rune(want)
	if len(rw) < 60 {
		return
	}
	// все варианты новости начинаются с «Рыбаки» и кончаются одинаково
	head, tail := string(rw[:6]), string(rw[len(rw)-40:])
	for i := range gm.st.News {
		n := &gm.st.News[i]
		if strings.HasPrefix(n.Text, head) && strings.HasSuffix(n.Text, tail) && n.Text != want {
			n.Text = want
		}
	}
}

// ---------- взаимодействие ----------

// wreckAt — что из затонувшего под прицелом (только когда сам под водой).
func (gm *Game) wreckAt(o, d V3) (Target, bool) {
	if gm.eyeY() > -0.3 {
		return Target{}, false
	}
	best := Target{Dist: wreckReach}
	ok := false
	for _, wc := range gm.wreckCars() {
		if wc.pose.P.Dist2D(o) > 8 {
			continue
		}
		bc, bh := V3{0, 0.75, 0}, V3{0.86, 0.6, 2.1}
		if boxy(wc.cd.Body) {
			bc, bh = V3{0, 1.0, 0}, V3{0.95, 0.95, 2.35} // фургон и автобус выше и длиннее
		}
		if t, hit := rayPoseBox(o, d, wc.pose, bc, bh); hit && t < best.Dist {
			best, ok = Target{Kind: TWreck, ID: wc.id, Dist: t}, true
		}
		if wc.id != "woody" {
			continue
		}
		cd := wc.cd
		tc, th := trunkBox(cd)
		if t, hit := rayPoseBox(o, d, trunkPoseFor(cd, wc.pose), tc, th.Add(V3{0, 0.03, 0.04})); hit && t < best.Dist+0.3 {
			best, ok = Target{Kind: TWreck, ID: "trunk", Dist: t}, true
		}
		if it := cd.Items[rodID]; it != nil && cd.TrunkOpen > 0.6 {
			ip := wc.pose.Then(Pose{P: it.P, A: it.Yaw})
			if t, hit := rayPoseBox(o, d, ip, V3{}, rodSize.Half().Add(V3{0.02, 0.05, 0.06})); hit && t < best.Dist+0.4 {
				best, ok = Target{Kind: TWreck, ID: "rod", Dist: t}, true
			}
		}
	}
	return best, ok
}

func (gm *Game) wreckHint(t Target) []string {
	if _, sc := gm.sunkByID(t.ID); sc != nil {
		return gm.sunkHint(sc)
	}
	wr := gm.st.Wreck
	if wr == nil {
		return nil
	}
	switch t.ID {
	case "rod":
		return []string{"Удочка — старая, но крепкая", "ЛКМ — взять"}
	case "trunk":
		if wr.Woody != nil && gm.wreckTrunkOpen {
			return []string{"Пятая дверь «Пайнвуда»", "R — закрыть"}
		}
		return []string{"Пятая дверь «Пайнвуда» — там что-то лежит", "R — открыть багажник"}
	case "woody":
		return []string{"«Торвал Пайнвуд» — универсал с деревянными бортами", fmt.Sprintf("R — водолаз с краном вытащит его и привезёт во двор (%d марок)", wreckRaisePrice)}
	case "cop":
		return []string{"Старая милицейская «Застава 101»", "Её водолаз не тронет — это имущество милиции"}
	}
	return nil
}

// useWreck — R по затонувшей машине.
func (gm *Game) useWreck(t Target) {
	if gm.netGuest() {
		gm.Warn("В гостях затонувшие машины трогает только хозяин сервера")
		return
	}
	if i, sc := gm.sunkByID(t.ID); sc != nil {
		gm.raiseSunk(i)
		return
	}
	wr := gm.st.Wreck
	if wr == nil {
		return
	}
	switch t.ID {
	case "trunk", "rod":
		if wr.Woody == nil {
			return
		}
		gm.wreckTrunkOpen = !gm.wreckTrunkOpen
		gm.snd.Click(4)
		if gm.wreckTrunkOpen {
			if wr.Woody.Items[rodID] != nil {
				gm.Msg("Пятая дверь со скрипом поднимается... В багажнике лежит удочка!")
			} else {
				gm.Msg("Пятая дверь со скрипом поднимается — в багажнике пусто, только ил")
			}
		}
	case "woody":
		gm.raiseWoody()
	case "cop":
		gm.Msg("Милицейскую машину водолаз не поднимет: имущество милиции. Пусть лежит — там живут караси")
	}
}

// takeRod — забрать удочку из багажника «Пайнвуда».
func (gm *Game) takeRod() {
	wr := gm.st.Wreck
	if wr == nil || wr.Woody == nil || wr.Woody.Items[rodID] == nil {
		return
	}
	if gm.netGuest() {
		gm.Warn("В гостях затонувшие машины трогает только хозяин сервера")
		return
	}
	if gm.held != "" || gm.st.Hand != "" {
		gm.Warn("Руки заняты — положи то, что держишь")
		return
	}
	delete(wr.Woody.Items, rodID)
	gm.held = rodID
	gm.snd.Click(2)
	gm.Good("Удочка! Старая, но крепкая. Всплывай и закинь её в воду (ЛКМ) — вдруг клюнет")
}

// raiseWoody — водолаз с краном поднимает «Пайнвуд» и везёт во двор: теперь он твой.
func (gm *Game) raiseWoody() bool {
	s := gm.st
	wr := s.Wreck
	if wr == nil || wr.Woody == nil {
		return false
	}
	if s.Money < wreckRaisePrice {
		gm.Warn(fmt.Sprintf("Водолаз с краном стоят %d марок — не хватает денег", wreckRaisePrice))
		return false
	}
	s.Money -= wreckRaisePrice
	cd := wr.Woody
	wr.Woody = nil
	gm.wreckTrunkSet = false
	cd.TrunkOpen, cd.Abandoned = 0, false
	sp := gm.freeYardSpot()
	cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	ensureRope(cd)
	s.Owned = append(s.Owned, cd)
	if !wr.Found {
		wr.Found = true
		gm.achieve("treasure")
	}
	gm.achieve("salvage")
	gm.snd.Click(4)
	msg := fmt.Sprintf("Водолаз зацепил трос, кран поднял «Пайнвуд» — его привезли во двор (-%d марок). Внутри ил и вода, но доски на бортах целы!", wreckRaisePrice)
	if cd.Items[rodID] != nil {
		msg += " Удочка так и лежит в багажнике"
	}
	gm.Good(msg)
	gm.addNews("Со дна реки подняли «Торвал Пайнвуд» — универсал с деревянными бортами. Милицейская «Застава» осталась лежать рядом")
	return true
}

// wreckFloor — над затонувшей машиной глубже её крыши не нырнёшь; -1e9 — машины под тобой нет.
func (gm *Game) wreckFloor(x, z float64) float64 {
	top := -1e9
	for _, wc := range gm.wreckCars() {
		if wc.pose.P.Dist2D(V3{x, 0, z}) > 4 {
			continue
		}
		l := carPose(wc.cd.CarX, wc.cd.CarZ, wc.cd.CarH).ToLocal(V3{x, 0, z})
		hx, hz := 1.0, 2.25
		if boxy(wc.cd.Body) {
			hx, hz = 1.05, 2.45
		}
		if math.Abs(l.X) < hx && math.Abs(l.Z) < hz {
			top = math.Max(top, wc.pose.P.Y+wreckTop(wc.cd))
		}
	}
	return top
}

// pushOutOfWrecks — сквозь машину на дне не проплыть (если ты на её глубине).
func (gm *Game) pushOutOfWrecks() {
	// под водой плывёшь лёжа: тело на уровне глаз. Нырок над машиной останавливается
	// на 0,45 м над крышей (diveLimit) — тогда не выталкиваем, плыви над ней.
	eye := gm.eyeY()
	for _, wc := range gm.wreckCars() {
		if eye > wc.pose.P.Y+wreckTop(wc.cd)+0.3 || wc.pose.P.Dist2D(V3{gm.px, 0, gm.pz}) > 5 {
			continue // проплываешь над ней (или она далеко)
		}
		pushOutOfCar(carPose(wc.cd.CarX, wc.cd.CarZ, wc.cd.CarH), &gm.px, &gm.pz, 0.3)
	}
}

// ---------- караси ----------

type carp struct {
	car                   int // 0 — «Пайнвуд», 1 — милицейская
	c                     V3  // центр круга (в координатах машины)
	rx, rz, speed, ph, sz float64
}

// carpsToday — кто сегодня плавает в машинах (каждый день по-новому; бывает, что никого).
func (gm *Game) carpsToday() []carp {
	s := gm.st
	if s.Wreck == nil {
		return nil
	}
	if gm.carpDay == s.Day && gm.carpCache != nil {
		return gm.carpCache
	}
	rng := rand.New(rand.NewSource(s.Wreck.Seed + int64(s.Day)*7919))
	out := []carp{}
	for car := 0; car < 2; car++ {
		if rng.Float64() > 0.6 {
			continue // сегодня тут пусто
		}
		n := 1 + rng.Intn(4)
		for i := 0; i < n; i++ {
			k := carp{car: car, ph: rng.Float64() * 2 * math.Pi, sz: 0.8 + rng.Float64()*0.45, speed: 0.25 + rng.Float64()*0.2}
			switch rng.Intn(3) {
			case 0: // кружит в салоне
				k.c, k.rx, k.rz = V3{0, 0.82 + rng.Float64()*0.2, -0.25}, 0.32, 0.55
			case 1: // заплывает в одно окно и выплывает в другое
				k.c, k.rx, k.rz = V3{0, 1.02 + rng.Float64()*0.1, 0.18}, 1.25, 0.42
			default: // вокруг машины
				k.c, k.rx, k.rz = V3{0, 0.55 + rng.Float64()*0.6, -0.3}, 1.5, 2.7
			}
			if rng.Intn(2) == 0 {
				k.speed = -k.speed
			}
			out = append(out, k)
		}
	}
	gm.carpDay, gm.carpCache = s.Day, out
	return out
}

// carpPos — где карась и куда плывёт (в координатах машины).
func (k *carp) at(t float64) (V3, V3) {
	r := (k.rx + k.rz) / 2
	a := k.ph + t*k.speed/r
	p := V3{k.c.X + k.rx*math.Cos(a), k.c.Y + 0.05*math.Sin(2*a+k.ph), k.c.Z + k.rz*math.Sin(a)}
	dir := V3{-k.rx * math.Sin(a), 0.1 * math.Cos(2*a+k.ph), k.rz * math.Cos(a)}
	if k.speed < 0 {
		dir = dir.Mul(-1)
	}
	return p, nrm(dir)
}

// ---------- отрисовка ----------

// drawWrecks — машины на дне, ил у колёс, водоросли, караси, пузыри.
func (gm *Game) drawWrecks(camP V3) {
	wr := gm.st.Wreck
	if !underwaterNow {
		gm.drawWreckBubbles(camP)
		gm.drawSunkBubbles(camP)
		gm.drawSunkShadows(camP)
		return
	}
	cars := gm.wreckCars()
	near := false // рядом «Пайнвуд» или милицейская: водоросли, караси, пузыри
	for _, wc := range cars {
		if wc.pose.P.Dist2D(camP) > 45 {
			continue
		}
		if wc.id == "woody" || wc.id == "cop" {
			near = true
		}
		hl := gm.target.Kind == TWreck && gm.target.ID == wc.id
		drawStaticCarAt(wc.cd, wc.pose, hl)
		if wc.id == "cop" {
			drawMilicijaLivery(wc.cd, wc.pose)
		}
		// что лежит в багажнике (удочка)
		for id, it := range wc.cd.Items {
			pushPose(wc.pose.Then(Pose{P: it.P, A: it.Yaw}))
			gm.drawItem(id, gm.target.Kind == TWreck && gm.target.ID == "rod" && id == rodID)
			mPop()
		}
		// ил горкой у колёс и под порогами
		silt := siltCol()
		for _, x := range []float64{0.75, -0.75} {
			for _, z := range []float64{1.25, -1.25} {
				p := wc.pose.ToWorld(V3{x, 0, z})
				ellipsoid(V3{p.X, -gm.world.waterBedAt(p.X, p.Z), p.Z}, 0.42, 0.16, 0.5, shade(silt, 0.95))
			}
		}
		if _, sc := gm.sunkByID(wc.id); sc != nil {
			gm.drawSunkExtras(sc, wc.pose, camP)
		}
	}
	if !near || wr == nil {
		return
	}
	// водоросли вокруг милицейской машины (всегда на тех же местах; она лежит тут всегда)
	if wr.Cop != nil {
		for i := 0; i < 14; i++ {
			a := float64(i)*2.4 + float64(wr.Seed%100)*0.1
			r := 2.6 + 3.5*hash2(float64(i), 3.3)
			x, z := wr.Cop.CarX+math.Cos(a)*r, wr.Cop.CarZ+math.Sin(a)*r
			drawWeed(V3{x, -gm.world.waterBedAt(x, z), z}, 0.7+1.1*hash2(float64(i), 7.7), float64(i)*0.37)
		}
	}
	// караси
	t := flagTime
	for i := range gm.carpsToday() {
		k := &gm.carpCache[i]
		var wc *wreckCar
		for j := range cars {
			if (k.car == 0 && cars[j].id == "woody") || (k.car == 1 && cars[j].id == "cop") {
				wc = &cars[j]
			}
		}
		if wc == nil {
			continue
		}
		lp, ld := k.at(t)
		p := wc.pose.ToWorld(lp)
		if p.Dist2D(camP) > 25 {
			continue
		}
		dir := nrm(wc.pose.Rot(ld))
		drawCarpAt(p, dir, k.sz, t*9+k.ph*3)
	}
	// пузыри из салона «Пайнвуда» к поверхности
	if wr.Woody != nil {
		src := gm.wreckPose(wr.Woody, wr.WTilt).ToWorld(V3{0.2, 1.1, -0.4})
		for i := 0; i < 6; i++ {
			ph := math.Mod(t*0.18+float64(i)*0.163, 1)
			y := src.Y + (waterY()-src.Y)*ph
			x := src.X + math.Sin(t*2+float64(i)*1.9)*0.08*ph
			z := src.Z + math.Cos(t*1.7+float64(i))*0.08*ph
			sphere(rv(V3{x, y, z}), float32(0.012+0.02*ph), color.RGBA{200, 230, 232, 170})
		}
	}
}

// drawWreckBubbles — сверху: над машинами то и дело поднимаются пузыри (подсказка, где искать).
func (gm *Game) drawWreckBubbles(camP V3) {
	wr := gm.st.Wreck
	if wr == nil || wr.Woody == nil {
		return
	}
	c := wr.Woody
	if math.Hypot(c.CarX-camP.X, c.CarZ-camP.Z) > 140 {
		return
	}
	t := flagTime
	wy := waterY()
	for i := 0; i < 5; i++ {
		ph := math.Mod(t*0.21+float64(i)*0.29, 1)
		seed := math.Floor(t*0.21 + float64(i)*0.29)
		x := c.CarX + (hash2(seed, float64(i))-0.5)*2.2
		z := c.CarZ + (hash2(float64(i), seed)-0.5)*3.2
		if ph < 0.35 {
			sphere(rv(V3{x, wy + 0.015, z}), float32(0.03+0.05*ph), color.RGBA{220, 238, 240, uint8(220 * (1 - ph))})
		}
		drawSwimRingAt(x, z, ph, 0.6)
	}
}

// drawSwimRingAt — расходящийся круг на воде.
func drawSwimRingAt(x, z, ph, k float64) {
	rad := 0.15 + ph*0.8
	col := color.RGBA{215, 232, 236, uint8(140 * (1 - ph) * k)}
	cs := circle(16)
	wy := waterY() + 0.02
	for i := 0; i < 16; i++ {
		a := V3{x + cs[2*i]*rad, wy, z + cs[2*i+1]*rad}
		b := V3{x + cs[2*i+2]*rad, wy, z + cs[2*i+3]*rad}
		a2 := V3{x + cs[2*i]*(rad+0.04), wy, z + cs[2*i+1]*(rad+0.04)}
		b2 := V3{x + cs[2*i+2]*(rad+0.04), wy, z + cs[2*i+3]*(rad+0.04)}
		quad(a, b, b2, a2, col)
	}
}

// drawWreckGlass — стёкла затонувших машин: обычно уцелело только лобовое (боковые выбиты — туда и заплывают караси).
func (gm *Game) drawWreckGlass() {
	if !underwaterNow {
		return
	}
	for _, wc := range gm.wreckCars() {
		if !inView(wc.pose.P.Add(V3{0, 0.9, 0}), 3) {
			continue
		}
		withMat(matGlass, 0, func() {
			drawGlassParts(wc.cd, wc.pose, nil) // что уцелело (обычно только лобовое, в трещинах)
		})
	}
}

// drawMilicijaLivery — старая милицейская раскраска: синяя полоса, надпись MILICIJA, синий маячок.
func drawMilicijaLivery(cd *CarData, cp Pose) {
	pushPose(cp)
	blue := color.RGBA{36, 62, 138, 255}
	withMat(matPaint, cd.Rust, func() {
		for _, sx := range []float64{1, -1} {
			x0, x1 := sx*0.812, sx*0.818
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			drawBoxMM(V3{x0, 0.56, -1.95}, V3{x1, 0.64, 1.95}, blue)
			size := 0.075
			o := V3{sx * 0.82, 0.67, 0.6}
			if sx < 0 {
				o.Z -= textWidth3D("MILICIJA", size)
			}
			drawText3D("MILICIJA", o, V3{0, 0, -sx}, V3{0, 1, 0}, size, 0.003, blue)
		}
	})
	withMat(matSteel, cd.Rust, func() {
		scyl(V3{0, 1.335, -0.45}, 'y', 0.08, 0.03, 0.006, color.RGBA{60, 60, 64, 255}, 18)
	})
	withMat(matLamp, 0, func() {
		lathe(V3{0, 1.35, -0.45}, 'y', [][2]float64{{0.066, 0}, {0.066, 0.04}, {0.055, 0.08}, {0.03, 0.105}, {0, 0.11}}, 18, color.RGBA{40, 70, 150, 255})
	})
	mPop()
}
