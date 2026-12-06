package main

import (
	"fmt"
	"math"
	"math/rand"
)

// Работа с любой своей машиной без «проектов»: подошёл — и чинишь.
// Трос в багажнике у каждой машины, фаркоп у каждой. Редкие брошенные машины у дорог.

// ropeTrunkPos — где лежит трос в багажнике (координаты машины).
func ropeTrunkPos(cd *CarData) V3 {
	if rearEngine(cd) {
		return V3{0.15, ficaFrunkFloor + ropeSize.Y/2, 1.47} // у «Фичи» багажник спереди
	}
	switch cd.Body {
	case "bus":
		return V3{0.3, 0.68 + ropeSize.Y/2, -1.75}
	case "van":
		return V3{0.3, 0.68 + ropeSize.Y/2, -1.7}
	case "pickup":
		return V3{0.3, 0.66 + ropeSize.Y/2, -1.3}
	}
	return V3{0.3, trunkFloorY + ropeSize.Y/2, -1.6}
}

// ensureRope — один раз кладёт трос в багажник машины.
func ensureRope(cd *CarData) {
	if cd.RopeGiven {
		return
	}
	cd.RopeGiven = true
	if cd.Items == nil {
		cd.Items = map[string]*Item{}
	}
	if cd.Items["rope"] == nil {
		cd.Items["rope"] = &Item{P: ropeTrunkPos(cd), Car: true}
	}
}

// canAutoSwap — можно ли сейчас незаметно переключиться на другую свою машину.
func (gm *Game) canAutoSwap() bool {
	if gm.inCar || gm.onMoped || gm.onTruck || gm.bike != nil || gm.dragging != "" {
		return false
	}
	return gm.held != "block" && !isRope(gm.held)
}

// heldFits — деталь из рук можно перенести на машину c (у неё такой детали нет).
func (gm *Game) heldFits(c *CarData) bool {
	if gm.held == "" {
		return true
	}
	if _, isPart := PartByID[gm.held]; isPart {
		ps := c.P[gm.held]
		// подходит, если у той машины такой детали нет или её собственная снята (тогда меняемся)
		return ps != nil && !ps.In
	}
	_, busy := c.Items[gm.held]
	return !busy
}

// autoSwap — смотришь вблизи на свою машину или на её деталь — она становится текущей.
func (gm *Game) autoSwap(o, d V3, click bool) bool {
	if !isRope(gm.held) {
		gm.ropeTied, gm.ropeFrom = false, nil
	}
	if !gm.canAutoSwap() {
		return false
	}
	i := gm.swapCandidate(o, d)
	if i < 0 {
		return false
	}
	if gm.towed() != nil {
		// идёт буксировка: просто смотреть можно, трос отцепится только по клику
		if !click {
			return false
		}
		gm.stowTow()
	}
	gm.swapQuiet(i)
	return true
}

// swapCandidate — на какую свою машину (или её деталь) смотрит игрок; -1 — ни на какую.
func (gm *Game) swapCandidate(o, d V3) int {
	s := gm.st
	t := gm.target
	if t.Kind == TCar && t.ID == "owned" && t.Bolt < len(s.Owned) && gm.heldFits(s.Owned[t.Bolt]) {
		return t.Bolt
	}
	if gm.held != "" {
		return -1
	}
	best, bi := math.Min(t.Dist, 2.6), -1
	for i, c := range s.Owned {
		for id, it := range c.Items {
			sz := itemSize(id)
			if hit, ok := rayPoseBox(o, d, otherItemPose(c, it), V3{}, minHalf(sz.Half())); ok && hit < best {
				best, bi = hit, i
			}
		}
	}
	return bi
}

// stowTow — отцепить трос и убрать его в багажник машины, которая тянула.
func (gm *Game) stowTow() {
	c := gm.towed()
	if c == nil {
		return
	}
	c.Towed = false
	s := gm.st
	pos := ropeTrunkPos(&s.CarData)
	for _, it := range s.Items {
		if it.Car && math.Abs(it.P.X-pos.X) < 0.2 && math.Abs(it.P.Z-pos.Z) < 0.2 {
			pos.X -= 0.45 // место занято другим тросом — кладём рядом
		}
	}
	s.Items[freeRopeID(s.Items)] = &Item{P: pos, Car: true}
	gm.Msg("Трос отцеплен и убран в багажник «" + s.Name + "»")
}

func otherItemPose(c *CarData, it *Item) Pose {
	if it.Car {
		return c.Pose().Then(Pose{P: it.P, A: it.Yaw})
	}
	return Pose{P: it.P, A: it.Yaw}
}

func (gm *Game) swapQuiet(i int) {
	gm.quietSwap = true
	gm.swapProject(i)
	gm.quietSwap = false
	gm.Msg("Работаешь с машиной: " + gm.st.Name)
}

// nearOwnedCar — своя машина, у которой стоишь (для посадки по F).
func (gm *Game) nearOwnedCar(r float64) int {
	best, bi := r, -1
	for i, c := range gm.st.Owned {
		if c.Towed {
			continue
		}
		if dd := math.Hypot(gm.px-c.CarX, gm.pz-c.CarZ); dd < best {
			best, bi = dd, i
		}
	}
	return bi
}

// ---------- брошенные машины ----------

var abandonedNames = []struct{ body, name string }{
	{"sedan", "Брошенный седан — зарос травой"},
	{"pickup", "Брошенный пикап — ржавый, без номеров"},
	{"sedan4", "Брошенный седан — стёкла в пыли"},
	{"wagon", "Брошенный универсал — с дачи не вернулся"},
	{"pickup", "Брошенный пикап — кто-то снял что смог"},
}

// spawnAbandoned — брошенная машина на обочине вдали от игрока.
func (gm *Game) spawnAbandoned(rng *rand.Rand) {
	w := gm.world
	total := w.roadLength()[len(w.Road)]
	for try := 0; try < 40; try++ {
		p, tan := w.roadAt(rng.Float64() * total)
		side := 1.0
		if rng.Intn(2) == 0 {
			side = -1
		}
		n := V3{-tan.Z, 0, tan.X}
		p = p.Add(n.Mul(side * 7))
		if math.Hypot(p.X-gm.px, p.Z-gm.pz) < 150 || math.Hypot(p.X-w.G.X, p.Z-w.G.Z) < 120 {
			continue
		}
		free := true
		for _, c := range append(gm.otherCars(), &gm.st.CarData) {
			if math.Hypot(c.CarX-p.X, c.CarZ-p.Z) < 40 {
				free = false
			}
		}
		for _, b := range w.Boxes {
			if p.X > b.Min.X-3 && p.X < b.Max.X+3 && p.Z > b.Min.Z-3 && p.Z < b.Max.Z+3 {
				free = false
			}
		}
		if w.riverEdge(p.X, p.Z) < 4 || w.onBridgeSpan(p.X, p.Z) {
			free = false // не на мосту и не в реке
		}
		if !free {
			continue
		}
		an := abandonedNames[rng.Intn(len(abandonedNames))]
		col := [3]uint8{uint8(70 + rng.Intn(110)), uint8(60 + rng.Intn(90)), uint8(40 + rng.Intn(90))}
		cd := makeWreck(rng, an.body, an.name, col, 0, rng.Float64() < 0.6, 0.35+rng.Float64()*0.35)
		if rng.Float64() < 0.15 {
			// «Торвал» бросают — он и так еле живой
			cd = makeN150(rng, "Брошенный «Торвал N 150» — ржавчина насквозь", 0)
		} else if rng.Float64() < 0.08 {
			cd = makeCondor(rng, condorAbandoned, 0, 0.35+rng.Float64()*0.3)
		} else if rng.Float64() < 0.4 {
			// брошенные «Юго» и «Стоядины» — обычное дело
			cd = makeModel(rng, serbianAbandoned[rng.Intn(len(serbianAbandoned))], rng.Float64() < 0.6, 0.35+rng.Float64()*0.35)
			cd.Price = 0
		}
		switch r := rng.Float64(); {
		case r < 0.35:
			// микроавтобусы бросают чаще всего
			cd = makeBus(rng, "Брошенный микроавтобус — внутри матрас", 0, rng.Float64() < 0.6, 0.35+rng.Float64()*0.35)
		case r < 0.45:
			cd = makeMuscle(rng, "Брошенная «Гроза GT» — редкая находка!", 0, 0.4+rng.Float64()*0.3)
		}
		cd.Abandoned = true
		if !longBed(cd) {
			cd.Dent = [4]float64{rng.Float64() * 0.6, rng.Float64() * 0.5, rng.Float64() * 0.4, rng.Float64() * 0.4}
			cd.Rust, cd.RustInit = 0.2+rng.Float64()*0.5, true
		}
		cd.CarX, cd.CarZ = p.X, p.Z
		cd.CarH = math.Atan2(tan.X, -tan.Z) + (rng.Float64()-0.5)*0.8
		ensureRope(cd)
		gm.st.Abandoned = append(gm.st.Abandoned, cd)
		return
	}
}

func (gm *Game) abandonTick(dt float64) {
	s := gm.st
	if !s.Started {
		return
	}
	if !s.AbandonInit {
		s.AbandonInit = true
		rng := rand.New(rand.NewSource(rand.Int63()))
		gm.spawnAbandoned(rng)
		gm.spawnAbandoned(rng)
		gm.abandonT = 1200
		return
	}
	gm.abandonT -= dt
	if gm.abandonT > 0 {
		return
	}
	gm.abandonT = 1200 + rand.Float64()*900 // редко: раз в 20–35 минут
	if len(s.Abandoned) < 3 {
		gm.spawnAbandoned(rand.New(rand.NewSource(rand.Int63())))
	}
}

// claimAbandoned — забрать брошенную машину себе (она остаётся на месте, тащи на тросе).
func (gm *Game) claimAbandoned(i int) {
	s := gm.st
	c := s.Abandoned[i]
	s.Abandoned = append(s.Abandoned[:i], s.Abandoned[i+1:]...)
	c.Abandoned = false
	s.Owned = append(s.Owned, c)
	gm.snd.Click(4)
	gm.Good("«" + c.Name + "» теперь твоя! Возьми трос из багажника любой своей машины, R по этой — прицепить, и тащи домой.")
}

func abandonedHint(c *CarData) []string {
	missing := 0
	for _, d := range Parts {
		if c.P[d.ID].Missing && !d.Optional {
			missing++
		}
	}
	return []string{c.Name, fmt.Sprintf("Брошена у дороги · не хватает деталей: %d", missing), "R — забрать себе (бесплатно)"}
}

// pushItemsFromUnderCars — детали на земле не должны оставаться под машиной
// (машину поставили или притащили на них): выдвигаем их сбоку, там их видно и можно взять.
func (gm *Game) pushItemsFromUnderCars() {
	if math.Abs(gm.car.V) > 0.5 {
		return
	}
	s := gm.st
	cars := []*CarData{&s.CarData}
	poses := []Pose{gm.car.Pose()}
	for _, c := range s.Owned {
		cars = append(cars, c)
		poses = append(poses, c.Pose())
	}
	for _, owner := range cars {
		for _, it := range owner.Items {
			if it.Car || it.P.Y > 0.6 {
				continue
			}
			for _, cp := range poses {
				l := cp.ToLocal(V3{it.P.X, 0, it.P.Z})
				if math.Abs(l.X) < 0.95 && math.Abs(l.Z) < 2.2 {
					sd := 1.0
					if l.X < 0 {
						sd = -1
					}
					w := cp.ToWorld(V3{sd * 1.3, 0, l.Z})
					it.P.X, it.P.Z = w.X, w.Z
				}
			}
		}
	}
}
