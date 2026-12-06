package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Аварии: вмятины, отрыв деталей кузова и подвески, смерть водителя.

const deathSpeed = 17.0 // м/с (~60 км/ч) — удар на такой скорости смертелен

// crash — удар машины игрока. dir: 0 перед, 1 зад, 2 левый бок, 3 правый бок.
func (gm *Game) crash(impact float64, dir int) {
	if impact < 3 {
		return
	}
	s := gm.st
	s.Dent[dir] = math.Min(1, s.Dent[dir]+impact*0.035)
	gm.glassHit(impact, dir) // стекло с той стороны трескается или бьётся (glass.go)
	if dir == 0 {
		// фары бьются: сильнее — на той стороне, куда пришёлся удар
		hit := 1.0
		if s.Dent[3] > s.Dent[2] {
			hit = -1
		}
		for _, sx := range []float64{1, -1} {
			if ps := s.P[lampID(sx)]; ps != nil && ps.In {
				k := 0.75
				if sx == hit {
					k = 1.25
				}
				ps.Cond = math.Max(0, ps.Cond-impact*0.05*k)
			}
		}
	}
	if impact < 6 {
		gm.snd.Click(1)
		return
	}
	gm.snd.Click(6)
	var lost []string
	detach := func(id string, chance float64) {
		if s.In(id) && rand.Float64() < chance {
			lost = append(lost, s.DetachTree(id)...)
		}
	}
	switch dir {
	case 0:
		dmg := impact * 0.025
		if s.In("bumper_f") {
			dmg *= 0.4
		}
		if s.In("radiator") && !rearEngine(&s.CarData) {
			s.P["radiator"].Cond = math.Max(0, s.P["radiator"].Cond-dmg)
		}
		detach("bumper_f", (impact-9)/8)
		side := []string{"l", "r"}[rand.Intn(2)]
		detach("fender_f"+side, (impact-10)/10)
		if impact > 12 {
			// удар в угол — ломается подвеска, колесо уходит
			detach("knuckle_f"+side, (impact-12)/8)
			detach("arm_f"+side, (impact-12)/10)
		}
		if impact > 11 && s.In("hood") {
			s.HoodOpen = math.Max(s.HoodOpen, 0.15) // капот повело
		}
	case 1:
		if rearEngine(&s.CarData) && s.In("radiator") {
			// у «Фичи» радиатор в корме — достаётся ему при ударе сзади
			dmg := impact * 0.025
			if s.In("bumper_r") {
				dmg *= 0.4
			}
			s.P["radiator"].Cond = math.Max(0, s.P["radiator"].Cond-dmg)
		}
		detach("bumper_r", (impact-9)/8)
	case 2:
		s.DoorL = math.Max(s.DoorL, 0) // дверь мнётся
		detach("fender_fl", (impact-10)/10)
	case 3:
		detach("fender_fr", (impact-10)/10)
	}
	if len(lost) > 0 {
		gm.dropNearCar(lost)
		gm.Bad("От удара отвалилось: " + names(lost))
	}
	if impact > 10 {
		gm.broke = true
	}
	if impact >= deathSpeed && gm.inCar {
		gm.die(fmt.Sprintf("Авария на скорости %d км/ч", int(impact*3.6)))
		return
	}
	if impact > 13.9 && gm.inCar {
		gm.achieve("crash") // больше 50 км/ч — и жив
	}
	gm.Bad(fmt.Sprintf("Удар на скорости %d км/ч!", int(impact*3.6)))
}

func (gm *Game) die(reason string) {
	if gm.dead {
		return
	}
	gm.dead = true
	gm.deathReason = reason
	c := &gm.car
	c.Running, c.V, c.Throttle = false, 0, 0
	gm.snd.Click(6)
}

// respawn — очнуться дома.
func (gm *Game) respawn() {
	s := gm.st
	gm.dead = false
	gm.endChase() // очнулся дома — погони больше нет
	gm.inCar, gm.onMoped = false, false
	if gm.held != "" && gm.held != "block" {
		gm.dropHeld(true)
	}
	gm.held = ""
	H := gm.world.House
	gm.px, gm.pz, gm.yaw, gm.pitch = H.X-2.5, H.Z+2.2, math.Pi/2, 0
	lostMoney := s.Money / 5
	s.Money -= lostMoney
	s.Hunger = math.Min(100, s.Hunger+20)
	gm.towHome()
	gm.Bad(fmt.Sprintf("Ты очнулся дома. Лечение стоило %d марок, машину отбуксировали к гаражу.", lostMoney))
	gm.save()
}

func (gm *Game) updateDeath() {
	x, y, w, h := ScreenW/2-200, ScreenH/2+60, 400.0, 56.0
	if (rl.IsMouseButtonPressed(rl.MouseButtonLeft) && mouseIn(x, y, w, h)) || rl.IsKeyPressed(rl.KeyEnter) {
		gm.respawn()
	}
}

func (gm *Game) drawDeath() {
	rect(0, 0, ScreenW, ScreenH, color.RGBA{60, 0, 0, 200})
	txtC("ТЫ ПОГИБ", ScreenW/2, ScreenH/2-120, 56, color.RGBA{255, 90, 80, 255})
	txtC(gm.deathReason, ScreenW/2, ScreenH/2-40, 24, colInfo)
	x, y, w, h := ScreenW/2-200, ScreenH/2+60, 400.0, 56.0
	bg := color.RGBA{60, 40, 40, 240}
	if mouseIn(x, y, w, h) {
		bg = color.RGBA{180, 140, 50, 250}
	}
	rect(x, y, w, h, bg)
	txtC("Очнуться дома (Enter)", x+w/2, y+16, 22, color.RGBA{250, 250, 250, 255})
}

// dentPose — вмятины смещают детали кузова.
func dentPose(cd *CarData, d *PartDef, p Pose) Pose {
	f, r := cd.Dent[0], cd.Dent[1]
	if rearEngine(cd) {
		p = ficaPose(d, p)
		if d.ID == "radiator" {
			return p.Then(Pose{P: V3{0, 0, -0.12 * r}}) // в повёрнутом отсеке «назад» — это вперёд
		}
	}
	if dz := rearShift(cd); dz != 0 {
		switch d.ID {
		case "bumper_r", "diffuser", "wbar_frame", "wbar_wheel_l", "wbar_wheel_r":
			p = p.Then(Pose{P: V3{0, 0, dz}}) // у длинного кузова корма дальше
		case "muffler":
			p = p.Then(Pose{P: V3{0, 0, dz * 0.4}})
		}
	}
	switch d.ID {
	case "grille", "headlight_l", "headlight_r":
		return p.Then(Pose{P: V3{0, -0.02 * f, -0.15 * f}}) // вместе со смятой передней панелью
	case "bumper_f":
		return p.Hinge(d.C, 0.18*f, 0).Then(Pose{P: V3{0, -0.03 * f, -0.18 * f}})
	case "radiator":
		return p.Then(Pose{P: V3{0, 0, -0.12 * f}})
	case "fender_fl":
		// крыло слегка заводит внутрь (не настолько, чтобы закрыть фару)
		return p.Hinge(V3{d.C.X, 0, 0.74}, -0.05*f-0.03*cd.Dent[2], 0)
	case "fender_fr":
		return p.Hinge(V3{d.C.X, 0, 0.74}, 0.05*f+0.03*cd.Dent[3], 0)
	case "bumper_r":
		return p.Hinge(d.C, -0.18*r, 0).Then(Pose{P: V3{0, -0.03 * r, 0.18 * r}})
	}
	return p
}

// dentColor — вмятая краска темнее.
func dentColor(cd *CarData, c color.RGBA) color.RGBA {
	m := math.Max(math.Max(cd.Dent[0], cd.Dent[1]), math.Max(cd.Dent[2], cd.Dent[3]))
	return shade(c, 1-0.25*m)
}
