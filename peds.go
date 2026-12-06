package main

import (
	"image/color"
	"math"
	"math/rand"
)

// Пешеходы гуляют по тротуарам городка: идут вдоль улицы, на перекрёстке сворачивают
// на соседнюю. Машину видят и отходят; сбитый на скорости — падает, полежит и встаёт
// (а полиция, если видела, начинает погоню).

type Ped struct {
	Street     int
	T          float64 // где на улице (0..1)
	Dir, Side  float64 // куда идёт (+1/−1) и по какой стороне улицы
	Speed      float64
	Phase      float64
	Down       float64 // лежит (сбили), секунд осталось
	Look       *Look
	X, Z, H    float64
	cooldownCD float64
}

// по тротуару (он от streetHW до streetHW+2.2, фонари — на +1.3): туда и обратно — по разным полосам,
// чтобы встречные не проходили друг сквозь друга
func pedWalkOff(dir float64) float64 {
	if dir > 0 {
		return streetHW + 0.45
	}
	return streetHW + 0.9
}

// walkMask — где по тротуару можно идти: по каждой улице, по каждой полосе тротуара, через 1 м.
// Считается один раз (проверять дома и заборы каждый кадр — дорого).
type walkMask [][4][]bool

func (w *World) pedMask() walkMask {
	if w.walk != nil {
		return w.walk
	}
	m := make(walkMask, len(w.Streets))
	for i, s := range w.Streets {
		dx, dz := s[1][0]-s[0][0], s[1][1]-s[0][1]
		l := math.Hypot(dx, dz)
		if l < 1 {
			continue
		}
		nx, nz := -dz/l, dx/l
		// препятствия только рядом с этой улицей (иначе — 0.4 с на первом кадре)
		const reach = streetHW + 2.5
		minX, maxX := math.Min(s[0][0], s[1][0])-reach, math.Max(s[0][0], s[1][0])+reach
		minZ, maxZ := math.Min(s[0][1], s[1][1])-reach, math.Max(s[0][1], s[1][1])+reach
		var solid [][2]V3
		for _, b := range w.Boxes {
			if b.Solid && b.Min.Y < 1.8 && b.Max.Y > 0.1 && b.Max.X > minX && b.Min.X < maxX && b.Max.Z > minZ && b.Min.Z < maxZ {
				solid = append(solid, [2]V3{b.Min, b.Max})
			}
		}
		for _, b := range w.Buildings {
			if b.Max.X > minX && b.Min.X < maxX && b.Max.Z > minZ && b.Min.Z < maxZ {
				solid = append(solid, [2]V3{b.Min, b.Max})
			}
		}
		free := func(x, z float64) bool {
			for _, b := range solid {
				if x > b[0].X-0.3 && x < b[1].X+0.3 && z > b[0].Z-0.3 && z < b[1].Z+0.3 {
					return false
				}
			}
			return true
		}
		n := int(l) + 1
		for lane := 0; lane < 4; lane++ {
			m[i][lane] = make([]bool, n+1)
		}
		for _, side := range []float64{1, -1} {
			for k := 0; k <= n; k++ {
				d := math.Min(float64(k), l)
				bx, bz := s[0][0]+dx*d/l, s[0][1]+dz*d/l
				// тротуар есть (как его рисует streetPass) — один раз на обе полосы этой стороны
				mx, mz := bx+nx*side*(streetHW+0.7), bz+nz*side*(streetHW+0.7)
				if w.roadDist(mx, mz) <= 12 || w.dragDist(mx, mz) <= 12 || w.riverEdge(mx, mz) <= 6 {
					continue
				}
				for _, dir := range []float64{1, -1} {
					off := pedWalkOff(dir*side) * side
					m[i][laneIdx(side, dir)][k] = free(bx+nx*off, bz+nz*off)
				}
			}
		}
	}
	w.walk = m
	return m
}

func laneOf(lane int) (side, dir float64) {
	side, dir = 1, 1
	if lane&1 != 0 {
		side = -1
	}
	if lane&2 != 0 {
		dir = -1
	}
	return
}

func laneIdx(side, dir float64) int {
	i := 0
	if side < 0 {
		i |= 1
	}
	if dir < 0 {
		i |= 2
	}
	return i
}

// canWalk — пешеход может стоять там, где сейчас (по заранее посчитанной маске).
func (p *Ped) canWalk(w *World) bool {
	m := w.pedMask()
	if p.Street >= len(m) {
		return false
	}
	lane := m[p.Street][laneIdx(p.Side, p.Dir)]
	if len(lane) == 0 {
		return false
	}
	s := w.Streets[p.Street]
	l := math.Hypot(s[1][0]-s[0][0], s[1][1]-s[0][1])
	k := int(math.Round(clamp(p.T, 0, 1) * l))
	if k >= len(lane) {
		k = len(lane) - 1
	}
	return lane[k]
}

var (
	pedSkins  = []color.RGBA{{236, 196, 166, 255}, {222, 176, 145, 255}, {198, 150, 116, 255}, {160, 112, 82, 255}, {110, 76, 54, 255}}
	pedHair   = []color.RGBA{{40, 32, 26, 255}, {90, 60, 40, 255}, {170, 130, 70, 255}, {200, 200, 196, 255}, {20, 20, 22, 255}}
	pedShirts = []color.RGBA{{180, 40, 40, 255}, {40, 80, 160, 255}, {230, 230, 226, 255}, {60, 120, 70, 255}, {210, 170, 60, 255}, {120, 60, 140, 255}, {40, 40, 44, 255}, {200, 110, 60, 255}}
	pedPants  = []color.RGBA{{40, 50, 80, 255}, {30, 30, 34, 255}, {90, 80, 64, 255}, {60, 66, 72, 255}, {120, 100, 70, 255}}
)

func randLook(rng *rand.Rand) *Look {
	lk := &Look{
		Skin: pedSkins[rng.Intn(len(pedSkins))], Hair: pedHair[rng.Intn(len(pedHair))],
		Shirt: pedShirts[rng.Intn(len(pedShirts))], Pants: pedPants[rng.Intn(len(pedPants))],
		Shoes:  []color.RGBA{{30, 28, 26, 255}, {200, 200, 196, 255}, {90, 60, 40, 255}}[rng.Intn(3)],
		Height: 0.92 + rng.Float64()*0.14,
	}
	lk.Sleeve = lk.Shirt
	switch r := rng.Float64(); {
	case r < 0.25:
		lk.Skirt, lk.ShortSkirt = true, true
		lk.Pants = pedShirts[rng.Intn(len(pedShirts))]
	case r < 0.4:
		lk.Mustache = true
	}
	switch r := rng.Float64(); {
	case r < 0.2:
		lk.Hat, lk.HatCol = 1, pedShirts[rng.Intn(len(pedShirts))]
	case r < 0.28 && lk.Skirt:
		lk.Hat, lk.HatCol = 2, pedShirts[rng.Intn(len(pedShirts))]
	}
	if rng.Float64() < 0.15 {
		lk.Hunch = 6 + rng.Float64()*8 // пожилые сутулятся
	}
	return lk
}

// newPeds — пешеходы на улицах городка (у тротуаров которых есть дома).
func newPeds(w *World) []*Ped {
	rng := rand.New(rand.NewSource(rand.Int63()))
	var out []*Ped
	if len(w.Streets) == 0 {
		return nil
	}
	for i := 0; i < 40; i++ {
		p := &Ped{Street: rng.Intn(len(w.Streets)), T: rng.Float64(), Dir: float64(1 - 2*rng.Intn(2)), Side: float64(1 - 2*rng.Intn(2)),
			Speed: 1.0 + rng.Float64()*0.6, Phase: rng.Float64() * 6, Look: randLook(rng)}
		p.place(w)
		if !p.canWalk(w) {
			continue // у трассы и у реки тротуаров нет, дома и заборы мешают
		}
		out = append(out, p)
	}
	return out
}

func (p *Ped) place(w *World) {
	s := w.Streets[p.Street]
	dx, dz := s[1][0]-s[0][0], s[1][1]-s[0][1]
	l := math.Hypot(dx, dz)
	ux, uz := dx/l, dz/l
	nx, nz := -uz, ux
	off := pedWalkOff(p.Dir * p.Side)
	p.X = s[0][0] + dx*p.T + nx*p.Side*off
	p.Z = s[0][1] + dz*p.T + nz*p.Side*off
	p.H = math.Atan2(ux*p.Dir, -uz*p.Dir) // куда смотрит
}

// nextStreet — на перекрёстке: соседняя улица, которая начинается или кончается здесь.
func (w *World) nextStreet(cur int, at [2]float64) (int, float64, float64) {
	var opts [][3]float64
	for i, s := range w.Streets {
		if i == cur {
			continue
		}
		if math.Hypot(s[0][0]-at[0], s[0][1]-at[1]) < 1 {
			opts = append(opts, [3]float64{float64(i), 0, 1})
		} else if math.Hypot(s[1][0]-at[0], s[1][1]-at[1]) < 1 {
			opts = append(opts, [3]float64{float64(i), 1, -1})
		}
	}
	if len(opts) == 0 {
		return -1, 0, 0
	}
	o := opts[rand.Intn(len(opts))]
	return int(o[0]), o[1], o[2]
}

func (gm *Game) pedTick(dt float64) {
	w := gm.world
	if gm.peds == nil {
		gm.peds = newPeds(w)
	}
	c := &gm.car
	circles := carCircles(c.X, c.Z, c.H)
	for _, p := range gm.peds {
		p.cooldownCD = math.Max(0, p.cooldownCD-dt)
		if p.Down > 0 {
			p.Down -= dt // полежал — встаёт
			continue
		}
		// машина рядом: сбила или пешеход отходит
		hit := false
		for _, cc := range circles {
			d := math.Hypot(p.X-cc[0], p.Z-cc[1])
			if d < 1.25 {
				if math.Abs(c.V) > 3 && p.cooldownCD == 0 {
					hit = true
				} else if d > 1e-6 {
					p.X += (p.X - cc[0]) / d * (1.25 - d)
					p.Z += (p.Z - cc[1]) / d * (1.25 - d)
				}
			}
		}
		if hit {
			p.Down, p.cooldownCD = 8, 10
			gm.snd.Click(6)
			if gm.inCar {
				gm.Bad("Ты сбил пешехода! Он еле поднимается…")
				gm.offense("наезд на пешехода", copFineCrash*2)
			}
			continue
		}
		s := w.Streets[p.Street]
		l := math.Hypot(s[1][0]-s[0][0], s[1][1]-s[0][1])
		if l < 1 {
			continue
		}
		old := *p
		p.T += p.Dir * p.Speed * dt / l
		p.Phase += p.Speed * dt * 3.2
		if p.T < 0 || p.T > 1 {
			end := s[0]
			if p.T > 1 {
				end = s[1]
			}
			if n, t, dir := w.nextStreet(p.Street, end); n >= 0 {
				// сворачивает за угол — по тому тротуару, что ближе (не перепрыгивая улицу)
				x0, z0 := p.X, p.Z
				p.Street, p.T, p.Dir = n, t, dir
				best, bestD := 1.0, 1e18
				for _, sd := range []float64{1, -1} {
					p.Side = sd
					p.place(w)
					if d := math.Hypot(p.X-x0, p.Z-z0); d < bestD {
						best, bestD = sd, d
					}
				}
				p.Side = best
			} else {
				p.Dir = -p.Dir // тупик — назад
				p.T = clamp(p.T, 0, 1)
			}
		}
		p.place(w)
		if !p.canWalk(w) {
			// тротуар кончился (мост, трасса) — остаётся где был и разворачивается
			*p = old
			p.Dir = -p.Dir
		}
	}
}

// drawPeds — пешеходы вблизи.
func (gm *Game) drawPeds(camP V3) {
	for _, p := range gm.peds {
		d := math.Hypot(p.X-camP.X, p.Z-camP.Z)
		if d > 90 {
			continue
		}
		pose := carPose(p.X, p.Z, p.H)
		if p.Down > 0 {
			// сбитый лежит на тротуаре
			pose.P.Y = 0.15
			pose.Pt = -math.Pi / 2
			drawPerson(pose, p.Look, 0, poseWalk)
			continue
		}
		drawPerson(pose, p.Look, p.Phase, poseWalk)
	}
}
