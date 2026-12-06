package main

import (
	"math"
	"math/rand"
)

// Трафик: машины ездят по кольцевой дороге по своей полосе.

type TrafficCar struct {
	S, V, Target float64
	Dir          float64 // +1 по ходу точек дороги, -1 навстречу
	Stop, HitCD  float64
	CD           *CarData
	Sink         *plunge // свернула не туда у моста и съезжает в реку (plunge.go)
}

func (w *World) roadLength() []float64 {
	if w.roadCum != nil {
		return w.roadCum
	}
	n := len(w.Road)
	cum := make([]float64, n+1)
	for i := 0; i < n; i++ {
		a, b := w.Road[i], w.Road[(i+1)%n]
		cum[i+1] = cum[i] + math.Hypot(b[0]-a[0], b[1]-a[1])
	}
	w.roadCum = cum
	return cum
}

// roadAt — точка и направление дороги на расстоянии s от начала.
func (w *World) roadAt(s float64) (V3, V3) {
	cum := w.roadLength()
	n := len(w.Road)
	total := cum[n]
	s = math.Mod(s, total)
	if s < 0 {
		s += total
	}
	lo, hi := 0, n
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if cum[mid] <= s {
			lo = mid
		} else {
			hi = mid
		}
	}
	a, b := w.Road[lo], w.Road[(lo+1)%n]
	seg := cum[lo+1] - cum[lo]
	t := (s - cum[lo]) / seg
	p := V3{a[0] + (b[0]-a[0])*t, 0, a[1] + (b[1]-a[1])*t}
	tan := V3{b[0] - a[0], 0, b[1] - a[1]}.Norm()
	return p, tan
}

func makeFullCar(body string, col [3]uint8) *CarData {
	cd := NewCarData()
	cd.Body, cd.Color, cd.Simple = body, col, true
	for pass := 0; pass < 60; pass++ {
		for _, d := range Parts {
			if !cd.In(d.ID) && len(cd.MissingReq(d.ID)) == 0 {
				cd.Install(d.ID)
				for i := range cd.P[d.ID].Bolts {
					cd.P[d.ID].Bolts[i] = d.Turns()
				}
			}
		}
	}
	return cd
}

func newTraffic(w *World) []*TrafficCar {
	total := w.roadLength()[len(w.Road)]
	var out []*TrafficCar
	for i := 0; i < 10; i++ {
		dir := 1.0
		if i%2 == 1 {
			dir = -1
		}
		out = append(out, newTrafficCar(total*float64(i)/10, dir, i%5 == 2))
	}
	return out
}

// newTrafficCar — машина на кольцевой в точке s (muscle — «Гроза» в металлике).
func newTrafficCar(s, dir float64, muscle bool) *TrafficCar {
	bodies := []string{"sedan", "sedan4", "pickup", "wagon"}
	t := &TrafficCar{S: s, Dir: dir, Target: 12 + rand.Float64()*7,
		CD: makeFullCar(bodies[rand.Intn(len(bodies))], paintColors[rand.Intn(len(paintColors))].C)}
	// по Белграду ездят «Заставы» и «Пассаты»
	switch r := rand.Float64(); {
	case r < 0.32:
		m := serbianMarket[rand.Intn(4)] // «Юго» или «Стоядин»
		col, _ := modelColor(rand.New(rand.NewSource(rand.Int63())), m.model)
		t.CD = makeFullCar(m.body, col)
		t.CD.Model = m.model
	case r < 0.38:
		m := ficaMarket[0] // «Фича» с мотором сзади
		col, _ := modelColor(rand.New(rand.NewSource(rand.Int63())), m.model)
		t.CD = makeFullCar(m.body, col)
		t.CD.Model = m.model
	case r < 0.55:
		m := serbianMarket[4+rand.Intn(2)] // «Пассат»
		col, metal := modelColor(rand.New(rand.NewSource(rand.Int63())), m.model)
		t.CD = makeFullCar(m.body, col)
		t.CD.Model, t.CD.Metal = m.model, metal
	}
	if muscle {
		// изредка навстречу проносится «Гроза» в металлике
		t.CD = makeFullCar("muscle", metallicColors[rand.Intn(len(metallicColors))])
		t.CD.Metal, t.CD.Engine = true, "v8"
		t.Target += 5
	}
	t.V = t.Target
	return t
}

func (t *TrafficCar) place(w *World) {
	p, tan := w.roadAt(t.S)
	f := tan.Mul(t.Dir)
	right := V3{-f.Z, 0, f.X}
	pos := p.Add(right.Mul(1.75))
	t.CD.CarX, t.CD.CarZ, t.CD.CarH = pos.X, pos.Z, math.Atan2(f.X, -f.Z)
}

func (gm *Game) trafficTick(dt float64) {
	w := gm.world
	// препятствия: игрок, его машина, мопед, говновоз и сам трафик
	type obs struct{ X, Z float64 }
	var obstacles []obs
	add := func(x, z float64) { obstacles = append(obstacles, obs{x, z}) }
	pp := gm.playerPos()
	add(pp.X, pp.Z)
	for _, c := range carCircles(gm.car.X, gm.car.Z, gm.car.H) {
		add(c[0], c[1])
	}
	add(gm.moped.X, gm.moped.Z)
	for _, c := range carCircles(gm.truck.X, gm.truck.Z, gm.truck.H) {
		add(c[0], c[1])
	}
	for _, o := range gm.traffic {
		add(o.CD.CarX, o.CD.CarZ)
	}
	for _, c := range gm.cops {
		add(c.X, c.Z)
	}
	for _, t := range gm.traffic {
		t.HitCD = math.Max(0, t.HitCD-dt)
		if t.Sink != nil {
			gm.plungeStep(t, dt) // свернула не туда — съезжает в реку
			continue
		}
		want := t.Target
		if t.Stop > 0 {
			t.Stop -= dt
			want = 0
		}
		f := V3{math.Sin(t.CD.CarH), 0, -math.Cos(t.CD.CarH)}
		r := V3{-f.Z, 0, f.X}
		for _, o := range obstacles {
			dx, dz := o.X-t.CD.CarX, o.Z-t.CD.CarZ
			if math.Abs(dx) > 45 || math.Abs(dz) > 45 {
				continue
			}
			ahead := dx*f.X + dz*f.Z
			lat := dx*r.X + dz*r.Z
			if ahead > 2.5 && ahead < 42 && math.Abs(lat) < 2.3 {
				want = math.Min(want, math.Max(0, (ahead-7)*0.6))
			}
		}
		rate := 4.0
		if want < t.V-2 {
			rate = 9 // экстренное торможение
		}
		t.V = approach(t.V, want, rate*dt)
		t.S += t.V * t.Dir * dt
		t.place(w)
		gm.trafficCollide(t)
		gm.trafficHitParked(t)
	}
	for i, t := range gm.traffic {
		if t.Sink != nil && t.Sink.Done {
			gm.settlePlunge(i) // легла на дно
			break
		}
	}
	gm.plungeTick(dt)
}

func (gm *Game) trafficCollide(t *TrafficCar) {
	tf := V3{math.Sin(t.CD.CarH), 0, -math.Cos(t.CD.CarH)}
	tv := tf.Mul(t.V)
	circles := carCircles(t.CD.CarX, t.CD.CarZ, t.CD.CarH)
	// пешеход
	if !gm.inCar && !gm.onMoped && !gm.onTruck && !gm.dead {
		for _, c := range circles {
			if math.Hypot(gm.px-c[0], gm.pz-c[1]) < 1.15 {
				if t.V > 3 {
					gm.die("Тебя сбила машина")
					t.Stop = 8
					return
				}
				pushOutOfCar(t.CD.Pose(), &gm.px, &gm.pz, 0.3)
			}
		}
	}
	// мопед
	if gm.onMoped {
		m := &gm.moped
		for _, c := range circles {
			if math.Hypot(m.X-c[0], m.Z-c[1]) < 1.3 && t.HitCD == 0 {
				mv := V3{math.Sin(m.H), 0, -math.Cos(m.H)}.Mul(m.V)
				rel := mv.Sub(tv).Len()
				t.HitCD, t.Stop = 1, 6
				m.V = 0
				gm.snd.Click(6)
				if rel > 9 {
					gm.die("Разбился на мопеде, столкнувшись с машиной")
				} else {
					gm.Bad("Мопед врезался в машину!")
				}
			}
		}
	}
	// машина игрока
	c := &gm.car
	pv := V3{math.Sin(c.H), 0, -math.Cos(c.H)}.Mul(c.V)
	for _, pc := range carCircles(c.X, c.Z, c.H) {
		for _, tc := range circles {
			d := math.Hypot(pc[0]-tc[0], pc[1]-tc[1])
			if d >= 1.7 || d == 0 {
				continue
			}
			c.X += (pc[0] - tc[0]) / d * (1.7 - d)
			c.Z += (pc[1] - tc[1]) / d * (1.7 - d)
			if t.HitCD > 0 {
				continue
			}
			t.HitCD, t.Stop = 1, 6
			rel := pv.Sub(tv).Len()
			l := c.Pose().ToLocal(V3{tc[0], 0, tc[1]})
			dir := 0
			switch {
			case math.Abs(l.Z) > math.Abs(l.X) && l.Z < 0:
				dir = 1
			case math.Abs(l.Z) <= math.Abs(l.X) && l.X > 0:
				dir = 2
			case math.Abs(l.Z) <= math.Abs(l.X):
				dir = 3
			}
			c.V *= -0.2
			t.V = 0
			gm.crash(rel, dir)
			if rel > 4 {
				gm.offense("ДТП", copFineCrash)
			}
		}
	}
}
