package main

import "math"

// Ничего не висит в воздухе:
//   - лежащая деталь или вещь опускается на то, что под ней (пол, полку, верстак,
//     другую вещь, пол багажника), если опора из-под неё пропала;
//   - установленная деталь, у которой сняли то, на чём она держится, падает рядом с машиной.

// footOverlap — пересекаются ли «следы» двух вещей на полу (с запасом).
func footOverlap(a V3, as V3, b V3, bs V3) bool {
	ra := math.Max(as.X, as.Z) * 0.45
	rb := math.Max(bs.X, bs.Z) * 0.45
	return math.Abs(a.X-b.X) < ra+rb && math.Abs(a.Z-b.Z) < ra+rb
}

// trunkFloorFor — высота пола грузового отсека машины этого кузова.
func trunkFloorFor(body string) float64 {
	switch body {
	case "pickup":
		return 0.66
	case "van", "bus":
		return 0.68
	}
	return trunkFloorY
}

// supportY — высота опоры под вещью (низ вещи не может быть ниже).
func (gm *Game) supportY(id string, it *Item, items map[string]*Item, body string) float64 {
	sz := itemSize(id)
	bottom := it.P.Y - sz.Y/2
	sup := 0.0
	if it.Car {
		sup = trunkFloorFor(body)
	} else {
		sup = gm.world.groundY(it.P.X, it.P.Z)
		for _, b := range gm.world.Boxes {
			if b.Max.Y > bottom+0.05 || b.Max.Y <= sup {
				continue
			}
			if it.P.X >= b.Min.X && it.P.X <= b.Max.X && it.P.Z >= b.Min.Z && it.P.Z <= b.Max.Z {
				sup = b.Max.Y
			}
		}
	}
	for oid, o := range items {
		if o == it || o.Car != it.Car {
			continue
		}
		os := itemSize(oid)
		top := o.P.Y + os.Y/2
		if top > bottom+0.05 || top <= sup || o.P.Y >= it.P.Y {
			continue
		}
		if footOverlap(it.P, sz, o.P, os) {
			sup = top
		}
	}
	return sup
}

// settleItems — опустить на опору всё, что висит в воздухе. Возвращает, сколько упало.
func (gm *Game) settleItems(items map[string]*Item, body string) int {
	n := 0
	// несколько проходов: если упала нижняя вещь, верхняя ложится уже на неё
	for pass := 0; pass < 4; pass++ {
		moved := false
		for id, it := range items {
			if _, ok := PartByID[id]; !ok && !isLoose(id) {
				continue
			}
			sz := itemSize(id)
			sup := gm.supportY(id, it, items, body)
			if it.P.Y-sz.Y/2 > sup+0.02 {
				it.P.Y = sup + sz.Y/2
				moved = true
				n++
			}
		}
		if !moved {
			break
		}
	}
	return n
}

// settleAll — у текущей машины и у всех своих машин.
func (gm *Game) settleAll() int {
	s := gm.st
	n := gm.settleItems(s.Items, s.Body)
	for _, c := range s.Owned {
		n += gm.settleItems(c.Items, c.Body)
	}
	return n
}

// unsupportedParts — установленные детали, у которых снято то, на чём они держатся.
func unsupportedParts(cd *CarData) []string {
	var out []string
	for _, d := range Parts {
		if !cd.In(d.ID) {
			continue
		}
		for _, r := range d.Req {
			if !cd.reqOK(r) {
				out = append(out, d.ID)
				break
			}
		}
	}
	return out
}

// gravityTick — раз в полсекунды: вещи ложатся на опору, детали без крепления падают.
func (gm *Game) gravityTick(dt float64) {
	gm.gravT -= dt
	if gm.gravT > 0 {
		return
	}
	gm.gravT = 0.5
	gm.settleAll()
	if gm.held == "block" || gm.dragging != "" {
		return // двигатель сейчас на руках — не трогаем
	}
	if lost := unsupportedParts(&gm.st.CarData); len(lost) > 0 {
		var all []string
		for _, id := range lost {
			if gm.st.In(id) {
				all = append(all, gm.st.DetachTree(id)...)
			}
		}
		if len(all) > 0 {
			gm.dropNearCar(all)
			gm.Warn("Не на чем держаться — упало рядом с машиной: " + names(all))
		}
	}
}
