package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// Машины на дне рек. Кроме «Пайнвуда» с милицейской «Заставой» (wrecks.go) в Саве и Дунае
// лежат и другие машины:
//   - давние — затонули много лет назад: ржавые, в иле; их по обеим рекам больше десятка,
//     так что, если плыть вдоль реки, на машину наткнёшься довольно скоро;
//   - свежие — машина из трафика у моста свернула не туда и съехала в реку (plunge.go):
//     об этом пишут в новостях, над местом пятно масла и пузыри.
// Как искать: плыви по реке — сверху в мутной воде над машиной темнеет силуэт (метров
// с двадцати), над каждой то и дело поднимаются пузыри. Нырнул и подплыл — нашёл.
// R по машине под водой — водолаз с краном вытащит её и привезёт во двор.

const (
	sunkOldN       = 14  // давних машин на дне обеих рек
	sunkOldPrice   = 250 // водолаз с краном: поднять давнюю машину
	sunkFreshPrice = 350 // свежую — дороже: она почти целая
	sunkFreshMax   = 6   // свежих в реке не больше: самую старую забирает город
	sunkSeeR       = 24  // с поверхности силуэт машины на дне виден с этого расстояния
	sunkFindR      = 8   // нырнул и подплыл ближе — нашёл
	sunkOilDays    = 3   // сколько дней над свежей машиной держится пятно масла
)

// SunkCar — машина на дне реки (давняя или свежая — съехала с дороги у моста).
type SunkCar struct {
	CD    *CarData   `json:"car"`
	Tilt  [2]float64 `json:"tilt"`            // крен и наклон на дне
	Day   int        `json:"day,omitempty"`   // день, когда съехала в реку (0 — давняя)
	Found bool       `json:"found,omitempty"` // игрок уже видел её под водой
	Seed  int64      `json:"seed"`
}

func (sc *SunkCar) fresh() bool { return sc.Day > 0 }

func (sc *SunkCar) price() int {
	if sc.fresh() {
		return sunkFreshPrice
	}
	return sunkOldPrice
}

func sunkID(i int) string { return "sunk:" + strconv.Itoa(i) }

// sunkSig — подпись списка машин на дне: меняется, когда машина съехала в реку или её подняли
// (по ней хозяин понимает, что гостю пора прислать мир заново).
func sunkSig(s *State) int64 {
	sig := int64(len(s.Sunk))
	for _, sc := range s.Sunk {
		sig = sig*31 + sc.Seed
	}
	return sig
}

// sunkByID — машина на дне по id цели ("sunk:N").
func (gm *Game) sunkByID(id string) (int, *SunkCar) {
	if !strings.HasPrefix(id, "sunk:") {
		return -1, nil
	}
	i, err := strconv.Atoi(id[5:])
	if err != nil || i < 0 || i >= len(gm.st.Sunk) {
		return -1, nil
	}
	return i, gm.st.Sunk[i]
}

// ---------- где лежат ----------

// sunkSpotOK — под машиной глубоко (не меньше minBed), до мостов не ближе gap.
func (w *World) sunkSpotOK(x, z, minBed, gap float64) bool {
	for _, p := range [][2]float64{{0, 0}, {2.5, 0}, {-2.5, 0}, {0, 2.5}, {0, -2.5}} {
		if w.waterBedAt(x+p[0], z+p[1]) < minBed {
			return false
		}
	}
	for _, sp := range w.Spans {
		if segDist(x, z, sp.A, sp.B) < sp.HW+gap {
			return false
		}
	}
	return true
}

// sunkSpots — места для давних машин: глубоко, подальше от мостов, от avoid и друг от друга.
// Кандидаты идут вдоль обеих рек каждые 12 м — машины разбросаны по всей длине. Каждой реке —
// доля машин по её длине, но не меньше трёх (раньше места разыгрывались вперемешку, и в Саве
// иногда оказывалось одна-две машины); короткая река набирает свою долю первой.
func (w *World) sunkSpots(rng *rand.Rand, n int, avoid [][2]float64) [][3]float64 {
	type cand struct{ x, z, h float64 }
	var groups [][]cand
	for i := range w.Rivers {
		var list []cand
		r := &w.Rivers[i]
		lat := r.HW - 11 // дальше от середины — мельче
		if lat < 1 {
			continue
		}
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dx, dz)
			if l < 10 {
				continue
			}
			ux, uz := dx/l, dz/l
			for s := 5.0; s < l-5; s += 12 {
				o := (rng.Float64()*2 - 1) * lat
				x, z := a[0]+ux*s-uz*o, a[1]+uz*s+ux*o
				if math.Hypot(x, z) > 1100 || !w.sunkSpotOK(x, z, 2.6, 35) {
					continue
				}
				h := math.Atan2(ux, -uz) + (rng.Float64()-0.5)*2.4 // течение развернуло как попало
				list = append(list, cand{x, z, h})
			}
		}
		rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		groups = append(groups, list)
	}
	sort.SliceStable(groups, func(i, j int) bool { return len(groups[i]) < len(groups[j]) })
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	var out [][3]float64
	take := func(c cand) bool {
		for _, p := range avoid {
			if math.Hypot(c.x-p[0], c.z-p[1]) < 60 {
				return false
			}
		}
		for _, p := range out {
			if math.Hypot(c.x-p[0], c.z-p[1]) < 90 {
				return false
			}
		}
		out = append(out, [3]float64{c.x, c.z, c.h})
		return true
	}
	// каждой реке — доля по длине (по числу мест), но не меньше трёх машин
	for _, g := range groups {
		q := max(3, int(math.Round(float64(n*len(g))/float64(max(total, 1)))))
		for k := 0; k < len(g) && q > 0 && len(out) < n; k++ {
			if take(g[k]) {
				q--
			}
		}
	}
	// не уместились по квоте — добираем, где найдётся место
	for _, g := range groups {
		for k := 0; k < len(g) && len(out) < n; k++ {
			take(g[k])
		}
	}
	return out
}

var sunkGeneric = []struct{ body, name string }{
	{"sedan", "Утонувший седан — на дне с незапамятных времён"},
	{"pickup", "Утонувший пикап — в кузове ил и ракушки"},
	{"sedan4", "Утонувший седан — номера уже не прочитать"},
	{"wagon", "Утонувший универсал — с рыбалки так и не вернулся"},
	{"hatch", "Утонувший хэтчбек — съехал со льда зимой"},
}

// makeSunkOld — давняя машина со дна: ржавая, в иле, что-то растащили, что-то сгнило.
func makeSunkOld(rng *rand.Rand) *CarData {
	keep := 0.35 + rng.Float64()*0.3
	engine := rng.Float64() < 0.6
	var cd *CarData
	switch r := rng.Float64(); {
	case r < 0.24:
		cd = makeModel(rng, carModel{"z101", "hatch5", "Утонувший «Стоядин» — на дне с восьмидесятых", 0, 0}, engine, keep)
	case r < 0.46:
		cd = makeModel(rng, carModel{"yugo", "hatch", "Утонувший «Юго» — пролежал в реке лет двадцать", 0, 0}, engine, keep)
	case r < 0.56:
		cd = makeModel(rng, carModel{"passat", "sedan4", "Утонувший «Пассат» — угнали и утопили", 0, 0}, engine, keep)
	case r < 0.62:
		cd = makeMuscle(rng, "Утонувшая «Гроза GT» — редкая находка со дна!", 0, 0.45+rng.Float64()*0.3)
	case r < 0.67:
		cd = makeN150(rng, "Утонувший «Торвал N 150» — дерево на бортах разбухло", 0)
	case r < 0.72:
		cd = makeBus(rng, "Утонувший микроавтобус — внутри ил и раки", 0, engine, keep)
	default:
		g := sunkGeneric[rng.Intn(len(sunkGeneric))]
		col := [3]uint8{uint8(70 + rng.Intn(110)), uint8(60 + rng.Intn(90)), uint8(40 + rng.Intn(90))}
		cd = makeWreck(rng, g.body, g.name, col, 0, engine, keep)
	}
	cd.Price = 0
	soak(cd)
	if !longBed(cd) { // «Торвал» гниёт по-своему (дерево)
		cd.Rust, cd.RustInit = 0.6+rng.Float64()*0.35, true
	}
	cd.Dent = [4]float64{rng.Float64() * 0.5, rng.Float64() * 0.4, rng.Float64() * 0.4, rng.Float64() * 0.4}
	for id, ps := range cd.P {
		if !isGlass(id) {
			ps.Cond *= 0.55 + rng.Float64()*0.3 // годы в воде
		}
	}
	knockOutGlass(cd) // боковые и заднее выбиты, лобовое в трещинах
	return cd
}

// soak — машина побывала на дне: грязь, мокрая проводка, разряженный аккумулятор.
func soak(cd *CarData) {
	cd.Grime, cd.Battery, cd.Fuel = 1, 0, 0
	cd.TrunkOpen, cd.DoorL, cd.DoorR, cd.DoorRL, cd.DoorRR, cd.HoodOpen = 0, 0, 0, 0, 0, 0
	cd.Abandoned, cd.Simple = false, false
	cd.Washed = nil
}

// modelTitle — как называется машина (имя свежей машины со дна, новости).
func modelTitle(cd *CarData) string {
	switch {
	case cd.Model == "yugo":
		return "Застава Юго 45"
	case cd.Model == "z101":
		return "Застава 101 «Стоядин»"
	case cd.Model == "passat" && cd.Body == "wagon":
		return "Фольксваген Пассат B5 универсал"
	case cd.Model == "passat":
		return "Фольксваген Пассат B5"
	case cd.Body == "muscle":
		return "Гроза GT"
	case cd.Body == "pickup":
		return "Пикап"
	case cd.Body == "wagon":
		return "Универсал"
	}
	return "Седан"
}

// sunkInit — один раз за игру раскидать давние машины по дну рек.
func (gm *Game) sunkInit(rng *rand.Rand) {
	s := gm.st
	s.SunkInit = true
	var avoid [][2]float64
	if wr := s.Wreck; wr != nil {
		for _, c := range []*CarData{wr.Woody, wr.Cop} {
			if c != nil {
				avoid = append(avoid, [2]float64{c.CarX, c.CarZ})
			}
		}
	}
	for _, sc := range s.Sunk {
		avoid = append(avoid, [2]float64{sc.CD.CarX, sc.CD.CarZ})
	}
	for _, p := range gm.world.sunkSpots(rng, sunkOldN, avoid) {
		cd := makeSunkOld(rng)
		cd.CarX, cd.CarZ, cd.CarH = p[0], p[1], p[2]
		sc := &SunkCar{CD: cd, Seed: rng.Int63()}
		sc.Tilt = [2]float64{(rng.Float64() - 0.5) * 0.16, (rng.Float64() - 0.5) * 0.08}
		s.Sunk = append(s.Sunk, sc)
	}
}

// ---------- поиск и подъём ----------

// sunkTick — давние машины появляются один раз; нырнул рядом — нашёл.
func (gm *Game) sunkTick(dt float64) {
	s := gm.st
	if !s.Started {
		return
	}
	if !s.SunkInit && !gm.netGuest() {
		gm.sunkInit(rand.New(rand.NewSource(rand.Int63())))
	}
	if gm.eyeY() > -0.3 || gm.inCar {
		return
	}
	for _, sc := range s.Sunk {
		if sc.Found || math.Hypot(gm.px-sc.CD.CarX, gm.pz-sc.CD.CarZ) > sunkFindR {
			continue
		}
		sc.Found = true
		s.SunkFound++
		gm.snd.Click(4)
		what := "Лежит давно: вся в иле и ржавчине."
		if sc.fresh() {
			what = "Свежая — недавно съехала в реку, почти целая."
		}
		gm.Good("Нашёл машину на дне: " + sc.CD.Name + ". " + what + " R по ней — водолаз с краном поднимет её (" + strconv.Itoa(sc.price()) + " марок)")
		if s.SunkFound >= 5 {
			gm.achieve("wreckhunt")
		}
	}
}

// raiseSunk — водолаз с краном поднимает машину со дна и везёт во двор: теперь она твоя.
func (gm *Game) raiseSunk(i int) bool {
	s := gm.st
	if i < 0 || i >= len(s.Sunk) {
		return false
	}
	sc := s.Sunk[i]
	price := sc.price()
	if s.Money < price {
		gm.Warn(fmt.Sprintf("Водолаз с краном стоят %d марок — не хватает денег", price))
		return false
	}
	s.Money -= price
	s.Sunk = append(s.Sunk[:i], s.Sunk[i+1:]...)
	cd := sc.CD
	soak(cd)
	sp := gm.freeYardSpot()
	cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
	ensureRope(cd)
	s.Owned = append(s.Owned, cd)
	if !sc.Found {
		sc.Found = true
		s.SunkFound++
	}
	gm.achieve("salvage")
	gm.snd.Click(4)
	msg := "Водолаз зацепил трос, кран поднял машину со дна — её привезли во двор (-" + strconv.Itoa(price) + " марок). "
	if sc.fresh() {
		msg += "Внутри вода и ил, мотор хлебнул воды — но машина почти целая!"
	} else {
		msg += "Ржавая и в иле, но на запчасти — в самый раз"
	}
	gm.Good(msg)
	gm.addNews("Со дна реки подняли машину: " + cd.Name + ". Водолаз говорит, внизу лежат ещё")
	return true
}

func (gm *Game) sunkHint(sc *SunkCar) []string {
	how := "Пролежала на дне много лет: ржавая, в иле"
	if sc.fresh() {
		how = "Свежая: съехала в реку у моста — почти целая, только мотор хлебнул воды"
	}
	return []string{sc.CD.Name, how, fmt.Sprintf("R — водолаз с краном вытащит её и привезёт во двор (%d марок)", sc.price())}
}

// ---------- отрисовка сверху ----------

// wreckTop — высота крыши машины на дне над её дном (фургон и автобус выше).
func wreckTop(cd *CarData) float64 {
	if boxy(cd.Body) {
		return 1.95
	}
	return 1.4
}

// softBlot — мягкое пятно на воде: эллипс rx×rz (повёрнут на a), к краю тает до нуля.
func softBlot(c V3, a, rx, rz float64, col color.RGBA) {
	edge := withA(col, 0)
	const n = 18
	cs := circle(n)
	for k := 0; k < n; k++ {
		p := c.Add(rotY(V3{cs[2*k] * rx, 0, cs[2*k+1] * rz}, a))
		q := c.Add(rotY(V3{cs[2*k+2] * rx, 0, cs[2*k+3] * rz}, a))
		triC(c, p, q, col, edge, edge)
	}
}

// drawSunkShadows — сверху в мутной воде над машиной на дне темнеет силуэт. Углы машины
// переносятся на поверхность воды вдоль лучей взгляда: силуэт на экране ровно там и такого
// размера, как машина под водой — и с моста, и когда плывёшь (плоское пятно над машиной с
// высоты глаз пловца видно только с ребра). Чем длиннее путь взгляда в воде, тем бледнее.
// Середина темнее, к краю силуэт плавно тает — без жёсткого контура.
func (gm *Game) drawSunkShadows(camP V3) {
	wy := waterY()
	if camP.Y < wy+0.02 || floodNow > 0.5 {
		return
	}
	type shadow struct {
		hull   [][2]float64
		cx, cz float64
		a      float64
	}
	var shs []shadow
	t := flagTime
	for i, wc := range gm.wreckCars() {
		if wc.pose.P.Dist2D(camP) > sunkSeeR || !inView(wc.pose.P.Add(V3{0, 1, 0}), 4) {
			continue
		}
		hx, hz, top := 0.8, 2.0, wreckTop(wc.cd)-0.1
		if boxy(wc.cd.Body) {
			hx, hz = 0.9, 2.3
		}
		// где луч от глаз к точке p входит в воду
		entry := func(p V3) V3 { return camP.Add(p.Sub(camP).Mul((wy - camP.Y) / (p.Y - camP.Y))) }
		var pts [][2]float64
		for _, y := range []float64{0.15, top} {
			for _, c := range [][2]float64{{hx, hz}, {-hx, hz}, {-hx, -hz}, {hx, -hz}} {
				q := entry(wc.pose.ToWorld(V3{c[0], y, c[1]}))
				pts = append(pts, [2]float64{q.X, q.Z})
			}
		}
		hull := convexHull(pts)
		if len(hull) < 3 {
			continue
		}
		mid := wc.pose.ToWorld(V3{0, top / 2, 0})
		path := mid.Sub(entry(mid)).Len() // сколько воды между глазами и машиной
		vis := clamp(1-path/26, 0, 1)
		a := 165 * math.Pow(vis, 0.8)
		if a < 4 {
			continue
		}
		var cx, cz, ext float64
		for _, p := range hull {
			cx += p[0] / float64(len(hull))
			cz += p[1] / float64(len(hull))
		}
		for _, p := range hull {
			ext = math.Max(ext, math.Hypot(p[0]-cx, p[1]-cz))
		}
		// вода колышется — силуэт чуть плывёт
		w := float64(i) * 1.7
		ox, oz := math.Sin(t*0.7+w)*ext*0.02, math.Cos(t*0.6+w)*ext*0.02
		for k := range hull {
			hull[k][0] += ox
			hull[k][1] += oz
		}
		shs = append(shs, shadow{hull, cx + ox, cz + oz, a})
	}
	if len(shs) == 0 {
		return
	}
	y := wy + 0.004
	setDecal(4)
	defer setDecal(0)
	noDepthWrite(func() {
		for _, sh := range shs {
			dark := func(k float64) color.RGBA { return color.RGBA{14, 30, 30, uint8(sh.a * k)} }
			cIn, cEdge, cOut := dark(1), dark(0.55), dark(0)
			c := V3{sh.cx, y, sh.cz}
			// три кольца: середина (тёмная) → контур машины → размытый край (тает в воде)
			ring := func(p [2]float64) (in, edge, out V3) {
				dx, dz := p[0]-sh.cx, p[1]-sh.cz
				r := math.Hypot(dx, dz)
				f := 1.0
				if r > 1e-6 {
					f = 1 + (0.12*r+0.3)/r
				}
				return V3{sh.cx + dx*0.55, y, sh.cz + dz*0.55}, V3{p[0], y, p[1]}, V3{sh.cx + dx*f, y, sh.cz + dz*f}
			}
			for k := range sh.hull {
				i0, e0, o0 := ring(sh.hull[k])
				i1, e1, o1 := ring(sh.hull[(k+1)%len(sh.hull)])
				triC(c, i0, i1, cIn, cIn, cIn)
				triC(i0, e0, e1, cIn, cEdge, cEdge)
				triC(i0, e1, i1, cIn, cEdge, cIn)
				triC(e0, o0, o1, cEdge, cOut, cOut)
				triC(e0, o1, e1, cEdge, cOut, cEdge)
			}
		}
	})
}

// drawSunkBubbles — сверху: над каждой машиной на дне то и дело поднимаются пузыри,
// над свежей — радужное пятно масла.
func (gm *Game) drawSunkBubbles(camP V3) {
	t := flagTime
	wy := waterY()
	for i, sc := range gm.st.Sunk {
		c := sc.CD
		d := math.Hypot(c.CarX-camP.X, c.CarZ-camP.Z)
		if d > 160 || !inView(V3{c.CarX, wy, c.CarZ}, 6) {
			continue
		}
		seed := float64(sc.Seed%1000) * 0.37
		// пузыри — пачками, раз в несколько секунд
		for b := 0; b < 4; b++ {
			ph := math.Mod(t*0.17+seed+float64(b)*0.31+float64(i)*0.13, 1)
			if ph > 0.45 {
				continue
			}
			n := math.Floor(t*0.17 + seed + float64(b)*0.31)
			x := c.CarX + (hash2(n, float64(b)+seed)-0.5)*1.8
			z := c.CarZ + (hash2(float64(b)+seed, n)-0.5)*2.6
			p := ph / 0.45
			sphere(rv(V3{x, wy + 0.015, z}), float32(0.035+0.05*p), color.RGBA{222, 238, 240, uint8(230 * (1 - p))})
			drawSwimRingAt(x, z, p, 0.8)
		}
		if sc.fresh() && gm.st.Day-sc.Day < sunkOilDays {
			noDepthWrite(func() { // пятна плёнки перекрываются — без рваной пилы
				drawOilSlick(c, float64(sunkOilDays-(gm.st.Day-sc.Day))/float64(sunkOilDays), t, seed)
			})
		}
	}
}

// drawOilSlick — радужная плёнка масла на воде над свежей машиной (k — насколько свежая).
func drawOilSlick(c *CarData, k, t, seed float64) {
	wy := waterY() + 0.003
	cols := []color.RGBA{{110, 50, 150, 255}, {30, 100, 170, 255}, {40, 150, 100, 255}, {200, 150, 40, 255}}
	setDecal(4)
	defer setDecal(0)
	for i := 0; i < 7; i++ {
		a := float64(i)*2.1 + seed
		r := 0.6 + 1.6*hash2(float64(i), seed)
		x := c.CarX + math.Cos(a+t*0.02)*r
		z := c.CarZ + math.Sin(a+t*0.02)*r*1.3
		col := withA(cols[i%len(cols)], uint8(95*k))
		sz := (1.3 + 1.0*hash2(seed, float64(i))) * (0.7 + 0.3*k)
		softBlot(V3{x, wy, z}, a, sz, sz*0.75, col) // плёнка: радужные разводы без краёв
	}
}

// drawSunkExtras — под водой у машины: давняя обросла водорослями, из свежей ещё идёт воздух.
func (gm *Game) drawSunkExtras(sc *SunkCar, pose Pose, camP V3) {
	cd := sc.CD
	seed := float64(sc.Seed%1000) * 0.13
	if !sc.fresh() {
		for i := 0; i < 7; i++ {
			a := float64(i)*2.4 + seed
			r := 2.2 + 2.6*hash2(float64(i), seed)
			x, z := cd.CarX+math.Cos(a)*r, cd.CarZ+math.Sin(a)*r
			drawWeed(V3{x, -gm.world.waterBedAt(x, z), z}, 0.6+1.0*hash2(seed, float64(i)), float64(i)*0.41+seed)
		}
		return
	}
	if gm.st.Day-sc.Day > 1 || pose.P.Dist2D(camP) > 25 {
		return
	}
	// воздух из салона ещё выходит — струйка пузырей к поверхности
	t := flagTime
	src := pose.ToWorld(V3{0.15, 1.05, -0.2})
	for i := 0; i < 6; i++ {
		ph := math.Mod(t*0.22+float64(i)*0.167, 1)
		y := src.Y + (waterY()-src.Y)*ph
		x := src.X + math.Sin(t*2.1+float64(i)*1.7)*0.08*ph
		z := src.Z + math.Cos(t*1.9+float64(i))*0.08*ph
		sphere(rv(V3{x, y, z}), float32(0.012+0.02*ph), color.RGBA{200, 230, 232, 170})
	}
}
