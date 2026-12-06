package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"
)

// Фургон игрока и буксировка на тросе.

const ropeLen = 4.0

var ropeSize = V3{0.34, 0.10, 0.34}

func isRope(id string) bool { return id == "rope" || strings.HasPrefix(id, "rope_") }

// freeRopeID — ключ для ещё одного троса, чтобы не затереть уже лежащий.
func freeRopeID(items map[string]*Item) string {
	if items["rope"] == nil {
		return "rope"
	}
	for i := 2; ; i++ {
		if id := fmt.Sprintf("rope_%d", i); items[id] == nil {
			return id
		}
	}
}

// makeVan — синий фургон: полностью собран, заправлен, настроен; в багажнике — трос.
func makeVan() *CarData {
	cd := makeFullCar("van", [3]uint8{40, 80, 170})
	cd.Simple = false
	cd.Name = "Фургон"
	cd.Oil, cd.Coolant, cd.Brake, cd.Fuel, cd.Battery = OilCap, CoolantCap, BrakeCap, FuelCap, 1
	cd.Mixture, cd.Timing = 2.5, 12
	cd.Items["rope"] = &Item{P: V3{0.3, 0.68 + ropeSize.Y/2, -1.7}, Car: true}
	return cd
}

func (gm *Game) giveVan() {
	s := gm.st
	if s.VanGiven {
		return
	}
	v := makeVan()
	sp := gm.freeYardSpot()
	v.CarX, v.CarZ, v.CarH = sp[0], sp[1], sp[2]
	s.Owned = append(s.Owned, v)
	s.VanGiven = true
	gm.Good("Во дворе стоит твой синий фургон! Подойди к нему — и садись (F). В багажнике буксировочный трос.")
	ensureRope(v)
}

func (gm *Game) towed() *CarData {
	for _, c := range gm.st.Owned {
		if c.Towed {
			return c
		}
	}
	return nil
}

func (gm *Game) hitchPoint() V3 {
	return gm.car.Pose().ToWorld(V3{0, 0.40, -2.28 + rearShift(&gm.st.CarData)})
}

// towPoint — за какое место привязан трос у буксируемой машины: перед или фаркоп сзади.
func towPoint(c *CarData) V3 {
	if c.TowRear {
		return c.Pose().ToWorld(V3{0, 0.40, -2.28 + rearShift(c)})
	}
	return c.Pose().ToWorld(V3{0, 0.40, 2.12})
}

const towMaxGap = 11.0

// livePose — поза машины (у текущей — из физики).
func (gm *Game) livePose(cd *CarData) Pose {
	if cd == &gm.st.CarData {
		return gm.car.Pose()
	}
	return cd.Pose()
}

// ropeTarget — машина под прицелом для троса.
func (gm *Game) ropeTarget(t Target) (*CarData, int) {
	s := gm.st
	switch t.ID {
	case "current":
		return &s.CarData, -1
	case "owned":
		if t.Bolt < len(s.Owned) {
			return s.Owned[t.Bolt], t.Bolt
		}
	}
	return nil, -2
}

// attachTow — трос с фаркопа на фаркоп в два шага:
// R по первой машине — конец на её фаркоп (она будет тянуть), R по второй — второй конец (её потянут).
func (gm *Game) attachTow(t Target) {
	s := gm.st
	if t.ID == "abandoned" {
		gm.claimAbandoned(t.Bolt)
		t.ID, t.Bolt = "owned", len(s.Owned)-1
	}
	tgt, _ := gm.ropeTarget(t)
	if tgt == nil {
		gm.Warn("Цеплять можно только свою машину")
		return
	}
	if !gm.ropeTied {
		gm.ropeTied, gm.ropeFrom = true, tgt
		if tgt == &s.CarData {
			gm.ropeFrom = nil // текущая машина
		}
		gm.snd.Click(3)
		gm.Good("Трос привязан к фаркопу «" + tgt.Name + "». Теперь наведись на машину, которую надо тащить, и R.")
		return
	}
	puller := gm.ropeFrom
	if puller == nil {
		puller = &s.CarData
	}
	if puller == tgt {
		gm.Warn("Это та же машина — второй конец привяжи к другой")
		return
	}
	hitch := gm.livePose(puller).ToWorld(V3{0, 0.40, -2.28})
	tp := gm.livePose(tgt)
	front, rear := tp.ToWorld(V3{0, 0.40, 2.12}), tp.ToWorld(V3{0, 0.40, -2.28})
	useRear := rear.Dist2D(hitch) < front.Dist2D(hitch)
	gap := math.Min(rear.Dist2D(hitch), front.Dist2D(hitch))
	if gap > towMaxGap {
		gm.Warn(fmt.Sprintf("Машины далеко друг от друга (%.0f м). Подгони «%s» задом поближе — до %.0f м", gap, puller.Name, towMaxGap))
		return
	}
	gm.held = ""
	gm.ropeTied, gm.ropeFrom = false, nil
	// тянет всегда текущая машина: если тянуть будет другая — переключаемся на неё
	if puller != &s.CarData {
		wasCurrent := tgt == &s.CarData
		for i, o := range s.Owned {
			if o == puller {
				gm.detachTow(false)
				gm.quietSwap = true
				gm.swapProject(i)
				gm.quietSwap = false
				if wasCurrent {
					tgt = s.Owned[i] // бывшая текущая машина теперь в списке на месте тянущей
				}
				break
			}
		}
	}
	for _, o := range s.Owned {
		o.Towed = false
	}
	tgt.Towed, tgt.TowRear = true, useRear
	gm.snd.Click(4)
	gm.Good("«" + tgt.Name + "» на тросе! Садись в «" + s.Name + "» (F) и тяни. R по ней — отцепить.")
}

// detachTow — отцепить трос (в руки или на землю рядом).
func (gm *Game) detachTow(toHands bool) {
	c := gm.towed()
	if c == nil {
		return
	}
	c.Towed = false
	if toHands {
		gm.giveToHands("rope")
		gm.Msg("Трос отцеплен — он у тебя в руках")
		return
	}
	p := towPoint(c)
	gm.st.Items[freeRopeID(gm.st.Items)] = &Item{P: V3{p.X, ropeSize.Y / 2, p.Z}}
}

// towTick — машина на тросе едет за фургоном.
func (gm *Game) towTick(dt float64) {
	c := gm.towed()
	if c == nil {
		return
	}
	h := gm.hitchPoint()
	f := towPoint(c)
	d := h.Dist2D(f)
	if d > ropeLen {
		cp := c.Pose().P
		dir := V3{h.X - cp.X, 0, h.Z - cp.Z}.Norm()
		front := V3{h.X - dir.X*ropeLen, 0, h.Z - dir.Z*ropeLen}
		ox, oz, oh := c.CarX, c.CarZ, c.CarH
		if c.TowRear {
			// привязана фаркопом — едет задом вперёд
			c.CarH = math.Atan2(-dir.X, dir.Z)
			c.CarX, c.CarZ = front.X-dir.X*2.28, front.Z-dir.Z*2.28
		} else {
			c.CarH = math.Atan2(dir.X, -dir.Z)
			c.CarX, c.CarZ = front.X-dir.X*2.12, front.Z-dir.Z*2.12
		}
		gm.car.V *= 1 - 0.25*dt // тяжело тянуть
		was := carCircles(ox, oz, oh)
		for i, p := range carCircles(c.CarX, c.CarZ, c.CarH) {
			if gm.world.canyonCliff(was[i][0], was[i][1], p[0], p[1]) {
				// тянут через край обрыва (или на скалу) — трос не выдерживает
				c.CarX, c.CarZ, c.CarH = ox, oz, oh
				gm.detachTow(false)
				gm.Bad("Трос лопнул на краю обрыва — «" + c.Name + "» осталась наверху")
				return
			}
		}
	}
	if d > 25 {
		// машину увезли (эвакуатор и т.п.) — трос не бросаем на дороге, а убираем в багажник
		gm.stowTow()
	}
}

func (gm *Game) drawRope() {
	if gm.ropeTied && isRope(gm.held) {
		from := &gm.st.CarData
		if gm.ropeFrom != nil {
			from = gm.ropeFrom
		}
		h := gm.livePose(from).ToWorld(V3{0, 0.40, -2.28})
		hand := V3{gm.px + math.Sin(gm.yaw)*0.5, 0.9, gm.pz - math.Cos(gm.yaw)*0.5}
		drawLimb(h, hand, 0.012, 0.012, color.RGBA{200, 160, 40, 255})
	}
	c := gm.towed()
	if c == nil {
		return
	}
	h, f := gm.hitchPoint(), towPoint(c)
	d := h.Dist2D(f)
	sag := math.Max(0, ropeLen-d) * 0.4
	mid := h.Add(f).Mul(0.5)
	mid.Y = math.Max(0.05, mid.Y-sag)
	col := color.RGBA{200, 160, 40, 255}
	drawLimb(h, mid, 0.012, 0.012, col)
	drawLimb(mid, f, 0.012, 0.012, col)
}

// drawRopeItem — моток троса.
func drawRopeItem(hl bool) {
	col := color.RGBA{200, 160, 40, 255}
	if hl {
		col = shade(col, 1.25)
	}
	for k := 0; k < 3; k++ {
		y := -0.03 + float64(k)*0.03
		r := 0.15 - float64(k)*0.015
		n := 14
		for i := 0; i < n; i++ {
			a0 := float64(i) / float64(n) * 2 * math.Pi
			a1 := float64(i+1) / float64(n) * 2 * math.Pi
			cylEx(rv(V3{math.Cos(a0) * r, y, math.Sin(a0) * r}), rv(V3{math.Cos(a1) * r, y, math.Sin(a1) * r}), 0.014, 0.014, 5, col)
		}
	}
	drawBox(V3{0.12, 0, 0}, V3{0.05, 0.05, 0.03}, cMetal) // крюк
}
