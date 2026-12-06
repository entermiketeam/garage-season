package main

import (
	"image/color"
	"math"
	"math/rand"
	"strconv"
)

// Машины трафика иногда сворачивают не туда у моста и съезжают в реку: плюх — машина какое-то
// время держится на плаву (её сносит течением), набирает воду и уходит на дно носом вперёд.
// Водитель выплывает сам, а машина остаётся лежать на дне — её можно найти и поднять (sunk.go).
//   - Случается нечасто: раз в 12–21 минуту игры; когда ты у моста — втрое чаще
//     (интереснее увидеть своими глазами). Первый раз — через 4–10 минут.
//   - Сворачивает в ту сторону, куда течёт река: течение уносит машину от моста. Если с той
//     стороны у моста суша или путь к воде загорожен — в другую.
//   - В новостях пишут, у какого моста и как далеко от него она лежит.

const (
	plungeEvery = 900.0 // с: в среднем между авариями
	plungeNearK = 3.0   // у моста (ближе 250 м) часы тикают втрое быстрее
	plungeTurn  = 0.55  // рад: насколько машина уходит в сторону с дороги
	plungeFill  = 0.085 // доля воды в салоне за секунду
)

// plunge — машина трафика съезжает в реку.
type plunge struct {
	X, Z, H        float64 // где машина и куда смотрит
	Y, Pitch, Roll float64
	V              float64
	Goal           float64 // курс, на который выворачивает
	Fill           float64 // сколько воды набрала (0..1)
	Wet            bool    // уже в воде
	Splash         float64 // брызги при въезде (с)
	Span           int     // у какого моста
	T              float64
	Done           bool // легла на дно
}

// pose — где рисовать машину трафика (на дороге или съезжающую в реку).
func (t *TrafficCar) pose() Pose {
	if p := t.Sink; p != nil {
		return Pose{P: V3{p.X, p.Y, p.Z}, A: math.Pi - p.H, R: p.Roll, Pt: p.Pitch}
	}
	return t.CD.Pose()
}

// ringSpan — мост кольцевой дороги (по ней ездит трафик).
func (w *World) ringSpan(i int) bool {
	sp := w.Spans[i]
	return w.roadDist((sp.A[0]+sp.B[0])/2, (sp.A[1]+sp.B[1])/2) < 6
}

// nearRingBridge — игрок недалеко от моста кольцевой (видно, если кто-то съедет в реку).
func (gm *Game) nearRingBridge(r float64) bool {
	pp := gm.playerPos()
	for i, sp := range gm.world.Spans {
		if gm.world.ringSpan(i) && segDist(pp.X, pp.Z, sp.A, sp.B) < r {
			return true
		}
	}
	return false
}

// plungeTick — не пора ли кому-нибудь из трафика съехать в реку (только у хозяина игры).
func (gm *Game) plungeTick(dt float64) {
	if !gm.st.Started || gm.netGuest() {
		return
	}
	if !gm.plungeSet {
		gm.plungeSet = true
		gm.plungeT = 240 + rand.Float64()*360
	}
	for _, t := range gm.traffic {
		if t.Sink != nil {
			return // одна авария за раз
		}
	}
	k := 1.0
	if gm.nearRingBridge(250) {
		k = plungeNearK
	}
	gm.plungeT -= dt * k
	if gm.plungeT > 0 {
		return
	}
	// пора: у кого из трафика получится — пробуем четыре раза в секунду, а не каждый кадр
	gm.plungeTry -= dt
	if gm.plungeTry > 0 {
		return
	}
	gm.plungeTry = 0.25
	for _, t := range gm.traffic {
		if gm.startPlunge(t) {
			gm.plungeT = plungeEvery * (0.8 + 0.6*rand.Float64())
			return
		}
	}
}

// startPlunge — машина t в 26–38 м перед мостом сворачивает не туда (если путь до воды свободен).
func (gm *Game) startPlunge(t *TrafficCar) bool {
	w := gm.world
	cd := t.CD
	f := V3{math.Sin(cd.CarH), 0, -math.Cos(cd.CarH)}
	for i, sp := range w.Spans {
		if !w.ringSpan(i) || segDist(cd.CarX, cd.CarZ, sp.A, sp.B) < sp.HW+2 {
			continue // уже на мосту: с настила не съехать (перила)
		}
		for _, e := range [][2]float64{sp.A, sp.B} {
			dx, dz := e[0]-cd.CarX, e[1]-cd.CarZ
			d := math.Hypot(dx, dz)
			if d < 26 || d > 38 || dx*f.X+dz*f.Z < 0.9*d {
				continue // мост не впереди
			}
			// свернёт туда, куда течёт река (течение унесёт машину от моста); там до воды
			// не доехать — в другую сторону
			flow := w.riverFlow((sp.A[0]+sp.B[0])/2, (sp.A[1]+sp.B[1])/2)
			side := 1.0
			if (V3{-f.Z, 0, f.X}).Dot(flow) < 0 {
				side = -1
			}
			for _, sd := range []float64{side, -side} {
				p := &plunge{X: cd.CarX, Z: cd.CarZ, H: cd.CarH, V: math.Max(t.V, 10), Goal: cd.CarH + sd*plungeTurn, Span: i}
				if gm.plungePathClear(p) {
					t.Sink = p
					return true
				}
			}
		}
	}
	return false
}

// plungeLand — шаг по берегу: руль вывернут, водитель тормозит, но поздно.
func plungeLand(p *plunge, dt float64) {
	p.H = approach(p.H, p.Goal, 0.9*dt)
	p.V = math.Max(7, p.V-3*dt)
	p.X += math.Sin(p.H) * p.V * dt
	p.Z -= math.Cos(p.H) * p.V * dt
}

// plungeFront — передок машины (по нему видно, что она въехала в воду).
func plungeFront(p *plunge) (float64, float64) {
	return p.X + math.Sin(p.H)*1.6, p.Z - math.Cos(p.H)*1.6
}

// plungePathClear — до воды по пути нет деревьев, стен, машин и самого моста.
func (gm *Game) plungePathClear(p0 *plunge) bool {
	w := gm.world
	// дальше 70 м машина не уедет: что может встать на пути — отобрать один раз, а не
	// перебирать весь мир на каждом шаге
	const R = 80
	var boxes []Box
	for _, b := range w.Boxes {
		if b.Solid && b.Min.Y <= 1.5 && b.Max.X > p0.X-R && b.Min.X < p0.X+R && b.Max.Z > p0.Z-R && b.Min.Z < p0.Z+R {
			boxes = append(boxes, b)
		}
	}
	var trees, cars [][2]float64
	for _, tr := range w.Trees {
		if !smallFlora(tr.Kind) && math.Abs(tr.X-p0.X) < R && math.Abs(tr.Z-p0.Z) < R {
			trees = append(trees, [2]float64{tr.X, tr.Z})
		}
	}
	for _, o := range gm.otherCars() {
		if math.Abs(o.CarX-p0.X) < R && math.Abs(o.CarZ-p0.Z) < R {
			cars = append(cars, [2]float64{o.CarX, o.CarZ})
		}
	}
	blocked := func(x, z float64) bool {
		for _, b := range boxes { // стены, заборы — как pushCircle с радиусом 0.9
			if math.Hypot(x-clamp(x, b.Min.X, b.Max.X), z-clamp(z, b.Min.Z, b.Max.Z)) < 0.9 {
				return true
			}
		}
		for _, t := range trees {
			if math.Abs(t[0]-x) < 1.4 && math.Abs(t[1]-z) < 1.4 {
				return true
			}
		}
		for _, c := range cars {
			if math.Hypot(c[0]-x, c[1]-z) < 2.6 {
				return true
			}
		}
		return false
	}
	p := *p0
	for i := 0; i < 400; i++ {
		plungeLand(&p, 1.0/30)
		fx, fz := plungeFront(&p)
		if w.waterBedAt(fx, fz) > 0.3 {
			// въезжает в воду: не под мостом, и дальше по курсу глубоко
			sp := w.Spans[p.Span]
			if segDist(fx, fz, sp.A, sp.B) < sp.HW+5 {
				return false
			}
			ax, az := fx+math.Sin(p.H)*10, fz-math.Cos(p.H)*10
			return w.waterBedAt(ax, az) > 1.5 && !w.onRoad(ax, az)
		}
		if math.Hypot(p.X-p0.X, p.Z-p0.Z) > 70 {
			return false // вода так и не началась
		}
		if !w.onRoad(p.X, p.Z) {
			for _, c := range carCircles(p.X, p.Z, p.H) {
				if blocked(c[0], c[1]) {
					return false
				}
			}
		}
	}
	return false
}

// plungeStep — машина съезжает в реку, плывёт, тонет; легла на дно — p.Done (дальше settlePlunge).
func (gm *Game) plungeStep(t *TrafficCar, dt float64) {
	p := t.Sink
	w := gm.world
	p.T += dt
	p.Splash = math.Max(0, p.Splash-dt)
	if !p.Wet {
		plungeLand(p, dt)
		if fx, fz := plungeFront(p); w.waterBedAt(fx, fz) > 0.3 {
			p.Wet, p.Splash = true, 1.4
			if d := math.Hypot(gm.px-p.X, gm.pz-p.Z); d < 160 {
				if d < 90 {
					gm.snd.Click(6)
				}
				gm.Bad("Машина у моста свернула не туда и съехала в реку! Водитель выплывет, а машина уйдёт на дно")
			}
		}
	} else {
		// в воде: тормозит вода, заливает, нос (мотор тяжёлый) идёт вниз
		d := w.waterBedAt(p.X, p.Z)
		p.V *= math.Exp(-dt * 1.1)
		p.X += math.Sin(p.H) * p.V * dt
		p.Z -= math.Cos(p.H) * p.V * dt
		p.Fill = math.Min(1, p.Fill+plungeFill*dt)
		bottom := -d - wreckSink
		target := -0.42 - 1.1*p.Fill
		if p.Fill > 0.55 {
			k := (p.Fill - 0.55) / 0.45
			target += (bottom - target) * k * k
		}
		target = math.Max(bottom, target)
		p.Y += (target - p.Y) * math.Min(1, dt*1.4)
		p.Pitch += (0.2*p.Fill - p.Pitch) * math.Min(1, dt*1.2)
		p.Roll = 0.05 * math.Sin(p.T*1.4) * (1 - p.Fill)
		if p.Y > bottom+0.06 {
			// на плаву: сносит течением и тянет от берега туда, где глубже
			fl := w.riverFlow(p.X, p.Z).Mul(0.6 * dt * (1 - p.Fill))
			p.X += fl.X
			p.Z += fl.Z
			if d < 2.8 {
				cx, cz := w.riverCenter(p.X, p.Z)
				if l := math.Hypot(cx-p.X, cz-p.Z); l > 0.5 {
					k := 1.1 * dt * (1 - 0.5*p.Fill)
					p.X += (cx - p.X) / l * k
					p.Z += (cz - p.Z) / l * k
				}
			}
		}
		if p.Fill >= 1 && p.Y < bottom+0.05 {
			p.Done = true
		}
	}
	t.V = p.V
	t.CD.CarX, t.CD.CarZ, t.CD.CarH = p.X, p.Z, p.H
	if !p.Wet {
		gm.trafficCollide(t)
	}
}

// riverCenter — ближайшая точка осевой линии реки.
func (w *World) riverCenter(x, z float64) (float64, float64) {
	best, bx, bz := 1e18, x, z
	for i := range w.Rivers {
		r := &w.Rivers[i]
		for j := 0; j+1 < len(r.Pts); j++ {
			a, b := r.Pts[j], r.Pts[j+1]
			dx, dz := b[0]-a[0], b[1]-a[1]
			l2 := dx*dx + dz*dz
			if l2 < 1e-9 {
				continue
			}
			k := clamp(((x-a[0])*dx+(z-a[1])*dz)/l2, 0, 1)
			px, pz := a[0]+dx*k, a[1]+dz*k
			if d := math.Hypot(x-px, z-pz); d < best {
				best, bx, bz = d, px, pz
			}
		}
	}
	return bx, bz
}

// plungeWhere — у какого моста и в какую реку (начало новости). Мосты кольцевой названы
// так же, как в buildSpans: через Саву — «Мост на Аде», через Дунай — Земунский (на западе)
// и Панчевачкий (на востоке).
func (w *World) plungeWhere(sp Span) string {
	if len(w.Rivers) < 2 {
		return "У моста машина свернула не туда и съехала в реку"
	}
	m := [2]float64{(sp.A[0] + sp.B[0]) / 2, (sp.A[1] + sp.B[1]) / 2}
	switch {
	case segDistPoly(m, w.Rivers[0].Pts) < segDistPoly(m, w.Rivers[1].Pts):
		return "У Моста на Аде машина свернула не туда и съехала в Саву"
	case m[0] < 0:
		return "У Земунского моста машина свернула не туда и съехала в Дунав"
	}
	return "У Панчевачкого моста машина свернула не туда и съехала в Дунав"
}

// settlePlunge — машина i легла на дно: теперь она лежит в реке (sunk.go), а по кольцевой
// вместо неё поедет другая (появится далеко от игрока).
func (gm *Game) settlePlunge(i int) {
	s := gm.st
	w := gm.world
	t := gm.traffic[i]
	p := t.Sink
	cd := t.CD
	gm.respawnTraffic(i)
	x, z, ok := gm.sunkSpotNear(p.X, p.Z)
	if !ok {
		return // течением унесло туда, где не найти, — машину сразу вытащили
	}
	cd.CarX, cd.CarZ, cd.CarH = x, z, p.H
	soak(cd)
	cd.Name, cd.Price = modelTitle(cd)+" — съехала в реку у моста", 0
	cd.Dent[0] = math.Max(cd.Dent[0], 0.15+rand.Float64()*0.3) // ударилась о воду
	for _, id := range append([]string{"crankshaft"}, pistons...) {
		if ps := cd.P[id]; ps != nil { // гидроудар: мотор хлебнул воды
			k := 0.4
			if id == "crankshaft" {
				k = 0.6
			}
			ps.Cond *= k
		}
	}
	day := s.Day
	if day < 1 {
		day = 1
	}
	sp := w.Spans[p.Span]
	sc := &SunkCar{CD: cd, Day: day, Seed: rand.Int63()}
	sc.Tilt = [2]float64{(rand.Float64() - 0.5) * 0.08, 0.03 + rand.Float64()*0.05}
	gm.addSunk(sc)
	n := int(math.Round(segDist(x, z, sp.A, sp.B)/10) * 10)
	gm.addNews(w.plungeWhere(sp) + " — " + modelTitle(cd) + ". Водитель выплыл сам, а машина лежит на дне метрах в " + strconv.Itoa(n) + " от моста")
}

// sunkSpotNear — где машина может лежать: глубоко, не под мостом и не на другой машине.
// Если там, где она легла, нельзя, — течение протащило её дальше.
func (gm *Game) sunkSpotNear(x, z float64) (float64, float64, bool) {
	w := gm.world
	free := func(x, z float64) bool {
		if !w.sunkSpotOK(x, z, 2.0, 14) {
			return false
		}
		for _, wc := range gm.wreckCars() {
			if math.Hypot(wc.cd.CarX-x, wc.cd.CarZ-z) < 6 {
				return false
			}
		}
		return true
	}
	if free(x, z) {
		return x, z, true
	}
	// вниз по течению и к середине
	for k := 1; k <= 30; k++ {
		f := w.riverFlow(x, z)
		cx, cz := w.riverCenter(x, z)
		x += f.X * 3
		z += f.Z * 3
		if l := math.Hypot(cx-x, cz-z); l > 1 {
			x += (cx - x) / l * math.Min(l, 1.5)
			z += (cz - z) / l * math.Min(l, 1.5)
		}
		if free(x, z) {
			return x, z, true
		}
	}
	return 0, 0, false
}

// addSunk — ещё одна свежая машина на дне. Свежих слишком много — самую давнюю из них
// забирает хозяин.
func (gm *Game) addSunk(sc *SunkCar) {
	s := gm.st
	fresh, oldest := 0, -1
	for i, o := range s.Sunk {
		if o.fresh() {
			fresh++
			if oldest < 0 || o.Day < s.Sunk[oldest].Day {
				oldest = i
			}
		}
	}
	if fresh >= sunkFreshMax && oldest >= 0 {
		gone := s.Sunk[oldest]
		s.Sunk = append(s.Sunk[:oldest], s.Sunk[oldest+1:]...)
		gm.addNews("Хозяин поднял со дна свою машину: " + gone.CD.Name)
	}
	s.Sunk = append(s.Sunk, sc)
}

// respawnTraffic — вместо машины i по кольцевой едет новая (появляется вдали от игрока).
func (gm *Game) respawnTraffic(i int) {
	w := gm.world
	old := gm.traffic[i]
	total := w.roadLength()[len(w.Road)]
	pp := gm.playerPos()
	for try := 0; try < 30; try++ {
		s := rand.Float64() * total
		if p, _ := w.roadAt(s); p.Dist2D(pp) > 300 || try == 29 {
			nt := newTrafficCar(s, old.Dir, false)
			nt.place(w)
			gm.traffic[i] = nt
			return
		}
	}
}

// ---------- отрисовка ----------

// drawPlungeFx — брызги при въезде и пузыри над тонущей машиной трафика.
func (gm *Game) drawPlungeFx(camP V3) {
	t := flagTime
	wy := waterY()
	for _, tc := range gm.traffic {
		p := tc.Sink
		if p == nil || !p.Wet || math.Hypot(p.X-camP.X, p.Z-camP.Z) > 200 {
			continue
		}
		pose := tc.pose()
		n := 10
		if p.Splash > 0 {
			n = 26
		}
		for i := 0; i < n; i++ {
			ph := math.Mod(t*0.8+float64(i)*0.37, 1)
			q := pose.ToWorld(V3{math.Sin(float64(i)*2.3) * 0.8, 0, math.Cos(float64(i)*1.7) * 1.8})
			q.Y = wy + 0.02 + ph*0.05
			r := 0.03 + 0.05*ph
			if p.Splash > 0 {
				q.Y += p.Splash * 0.9 * math.Sin(ph*math.Pi)
				r += 0.06
			}
			sphere(rv(q), float32(r), color.RGBA{220, 236, 240, uint8(200 * (1 - ph))})
		}
		if p.Fill < 1 {
			for k := 0; k < 2; k++ {
				ph := math.Mod(t*0.5+float64(k)*0.5, 1)
				drawSwimRingAt(p.X, p.Z, ph, 1)
				drawSwimRingAt(p.X+math.Sin(p.H)*1.2, p.Z-math.Cos(p.H)*1.2, math.Mod(ph+0.3, 1), 1)
			}
		}
	}
}
