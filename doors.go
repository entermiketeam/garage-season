package main

import (
	"image/color"
	"math"
)

// Двери, которые закрываются: подъёмные ворота гаража (R по воротам или по кнопке у ворот)
// и входная дверь дома. Закрытые — твёрдые: не пройти и не проехать.

type Door struct {
	ID       string
	Min, Max V3      // проём (закрытое полотно)
	Hinge    V3      // петли (у распашной двери)
	Roll     bool    // подъёмные ворота
	Closed   bool    // закрыта (или закрывается)
	Shut     float64 // 0 — открыта настежь, 1 — закрыта (плавно)
}

// buildDoors — ворота гаража и дверь дома (после стен, до деревьев).
func (w *World) buildDoors() {
	G, H := w.G, w.House
	w.Doors = []*Door{
		{ID: "door_garage", Min: V3{G.X - 2.6, 0, G.Z - 5.66}, Max: V3{G.X + 0.6, 2.6, G.Z - 5.54}, Roll: true},
		{ID: "door_house", Min: V3{H.X - 0.6, 0, H.Z - 3.64}, Max: V3{H.X + 0.6, 2.2, H.Z - 3.56}, Hinge: V3{H.X + 0.6, 0, H.Z - 3.6}},
	}
	// кнопки ворот на стене — снаружи и внутри, справа от проёма
	for _, z := range []float64{G.Z - 5.76, G.Z - 5.44} {
		w.Fixtures = append(w.Fixtures, Fixture{"door_garage", "Кнопка ворот", V3{G.X + 0.85, 1.1, z - 0.04}, V3{G.X + 1.05, 1.35, z + 0.04}})
	}
}

// doorBox — где сейчас полотно двери (для прицела и рисования).
func (d *Door) leafBox() (V3, V3) {
	if d.Roll {
		h := d.Max.Y - d.Min.Y
		bottom := d.Min.Y + h*(1-d.Shut)*0.92 // открытые ворота уходят под потолок
		return V3{d.Min.X, bottom, d.Min.Z}, V3{d.Max.X, d.Max.Y, d.Max.Z}
	}
	// распашная: открыта наружу (к −z), вдоль стены у петель
	a := (1 - d.Shut) * math.Pi / 2
	L := d.Max.X - d.Min.X
	tip := V3{d.Hinge.X - math.Cos(a)*L, 0, d.Hinge.Z - math.Sin(a)*L}
	min := V3{math.Min(d.Hinge.X, tip.X) - 0.04, 0, math.Min(d.Hinge.Z, tip.Z) - 0.04}
	max := V3{math.Max(d.Hinge.X, tip.X) + 0.04, d.Max.Y, math.Max(d.Hinge.Z, tip.Z) + 0.04}
	return min, max
}

func (w *World) door(id string) *Door {
	for _, d := range w.Doors {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// doorsBlock — закрытые двери выталкивают круг (как стены).
func (w *World) doorsBlock(x, z *float64, r float64) bool {
	hit := false
	for _, d := range w.Doors {
		if d.Shut < 0.85 {
			continue
		}
		cx := clamp(*x, d.Min.X, d.Max.X)
		cz := clamp(*z, d.Min.Z, d.Max.Z)
		dx, dz := *x-cx, *z-cz
		dist := math.Hypot(dx, dz)
		if dist >= r {
			continue
		}
		hit = true
		if dist < 1e-6 {
			// центр в проёме — выталкиваем на ту сторону, где ближе
			if *z < (d.Min.Z+d.Max.Z)/2 {
				*z = d.Min.Z - r
			} else {
				*z = d.Max.Z + r
			}
			continue
		}
		*x += dx / dist * (r - dist)
		*z += dz / dist * (r - dist)
	}
	return hit
}

// syncDoors — состояние дверей из сохранения.
func (gm *Game) syncDoors() {
	for _, d := range gm.world.Doors {
		d.Closed = gm.st.DoorsClosed[d.ID]
		if d.Closed {
			d.Shut = 1
		} else {
			d.Shut = 0
		}
	}
}

// syncDoorsSoft — двери по сохранению, но плавно (у гостя — как у хозяина).
func (gm *Game) syncDoorsSoft() {
	for _, d := range gm.world.Doors {
		d.Closed = gm.st.DoorsClosed[d.ID]
	}
}

// toggleDoor — открыть/закрыть.
func (gm *Game) toggleDoor(id string) {
	d := gm.world.door(id)
	if d == nil {
		return
	}
	if !d.Closed {
		// не закрывать на машину или на себя
		px, pz := gm.px, gm.pz
		if gm.inCar {
			px, pz = gm.car.X, gm.car.Z
		}
		if px > d.Min.X-0.4 && px < d.Max.X+0.4 && pz > d.Min.Z-0.5 && pz < d.Max.Z+0.5 {
			gm.Warn("Отойди из проёма — дверь не закроется")
			return
		}
		cp := gm.car.Pose()
		for _, off := range []float64{1.2, 0, -1.2} {
			p := cp.ToWorld(V3{0, 0, off})
			if p.X > d.Min.X-0.9 && p.X < d.Max.X+0.9 && p.Z > d.Min.Z-0.9 && p.Z < d.Max.Z+0.9 {
				gm.Warn("В проёме стоит машина — ворота не опустить")
				return
			}
		}
	}
	d.Closed = !d.Closed
	if gm.st.DoorsClosed == nil {
		gm.st.DoorsClosed = map[string]bool{}
	}
	gm.st.DoorsClosed[id] = d.Closed
	gm.snd.Click(4)
	if d.Closed && id == "door_garage" {
		gm.achieve("door")
	}
}

func (gm *Game) doorsTick(dt float64) {
	for _, d := range gm.world.Doors {
		want := 0.0
		if d.Closed {
			want = 1
		}
		speed := 1.4 // распашная — быстро
		if d.Roll {
			speed = 0.6 // ворота едут не спеша
		}
		d.Shut = approach(d.Shut, want, speed*dt)
	}
}

// doorAt — дверь под прицелом (само полотно).
func (gm *Game) doorAt(o, dir V3) (Target, bool) {
	best := Target{Dist: reach}
	ok := false
	for _, d := range gm.world.Doors {
		min, max := d.leafBox()
		c, h := min.Add(max).Mul(0.5), max.Sub(min).Mul(0.5)
		if t, hit := rayBox(o, dir, c, minHalf(h)); hit && t < best.Dist {
			best, ok = Target{Kind: TFix, ID: d.ID, Dist: t}, true
		}
	}
	return best, ok
}

func doorHint(gm *Game, id string) []string {
	d := gm.world.door(id)
	if d == nil {
		return nil
	}
	if d.Roll {
		if d.Closed {
			return []string{"Ворота гаража · закрыты", "R — открыть"}
		}
		return []string{"Ворота гаража · открыты", "R — закрыть"}
	}
	if d.Closed {
		return []string{"Дверь дома · закрыта", "R — открыть"}
	}
	return []string{"Дверь дома · открыта", "R — закрыть"}
}

// drawDoors — полотна дверей и кнопки ворот.
func (gm *Game) drawDoors() {
	for _, d := range gm.world.Doors {
		min, max := d.leafBox()
		if d.Roll {
			// гофрированное полотно: горизонтальные ламели, внизу — резиновый край
			if max.Y-min.Y > 0.05 {
				for y := min.Y; y < max.Y-0.001; y += 0.2 {
					y1 := math.Min(max.Y, y+0.2)
					col := color.RGBA{196, 198, 200, 255}
					if int((y-min.Y)/0.2)%2 == 1 {
						col = color.RGBA{180, 182, 186, 255}
					}
					withMat(matSteel, 0.3, func() { drawBoxMM(V3{min.X, y, min.Z}, V3{max.X, y1, max.Z}, col) })
				}
				drawBoxMM(V3{min.X, min.Y, min.Z - 0.01}, V3{max.X, min.Y + 0.05, max.Z + 0.01}, color.RGBA{30, 30, 32, 255})
			}
			// короб наверху, куда сматываются ворота
			drawBoxMM(V3{d.Min.X - 0.1, 2.6, d.Min.Z + 0.06}, V3{d.Max.X + 0.1, 2.95, d.Max.Z + 0.3}, color.RGBA{150, 150, 155, 255})
			continue
		}
		// распашная дверь на петлях
		a := (1 - d.Shut) * math.Pi / 2
		L := d.Max.X - d.Min.X
		mPush()
		mTranslate(float32(d.Hinge.X), 0, float32(d.Hinge.Z))
		mRotate(float32(-a*180/math.Pi), 0, 1, 0)
		withMat(matWood, 0.3, func() {
			drawBoxMM(V3{-L, 0, -0.04}, V3{0, d.Max.Y - 0.02, 0.04}, color.RGBA{110, 70, 40, 255})
		})
		drawBoxMM(V3{-L + 0.08, 1.0, -0.07}, V3{-L + 0.18, 1.04, 0.07}, cAlu) // ручка
		mPop()
	}
	G := gm.world.G
	for _, z := range []float64{G.Z - 5.76, G.Z - 5.44} {
		drawBoxMM(V3{G.X + 0.85, 1.1, z - 0.02}, V3{G.X + 1.05, 1.35, z + 0.02}, color.RGBA{60, 60, 64, 255})
		drawBoxMM(V3{G.X + 0.92, 1.18, z - 0.035}, V3{G.X + 0.98, 1.26, z + 0.035}, color.RGBA{40, 170, 60, 255})
	}
}
