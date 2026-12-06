package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Открывающиеся части кузова: капот (деталь на петлях), багажник и двери.
// Открываются так: навести прицел, зажать ЛКМ и тянуть мышь вверх (вниз — закрыть).

const TOpen = 7

const (
	hoodMaxDeg  = 70.0
	trunkMaxDeg = 75.0
	doorMaxDeg  = 68.0
)

func deg(d float64) float64 { return d * math.Pi / 180 }

func (gm *Game) openRef(id string) *float64 {
	s := gm.st
	switch id {
	case "hood":
		return &s.HoodOpen
	case "trunk":
		return &s.TrunkOpen
	case "door_l":
		return &s.DoorL
	case "door_r":
		return &s.DoorR
	case "door_rl":
		return &s.DoorRL
	case "door_rr":
		return &s.DoorRR
	}
	return nil
}

// openNameFor — название того, что открывают (у «Фичи» сзади — моторный отсек).
func openNameFor(cd *CarData, id string) string {
	if id == "trunk" && rearEngine(cd) {
		return "Крышка моторного отсека"
	}
	if id == "hood" && rearEngine(cd) {
		return "Капот багажника"
	}
	return openName(id)
}

func openName(id string) string {
	switch id {
	case "hood":
		return "Капот"
	case "trunk":
		return "Крышка багажника"
	case "door_l":
		return "Дверь водителя"
	case "door_r":
		return "Дверь пассажира"
	case "door_rl":
		return "Задняя левая дверь"
	case "door_rr":
		return "Задняя правая дверь"
	}
	return id
}

// Позы для любой машины (cd — её данные, cp — поза кузова).

// Капот на петлях у лобового стекла: передний край поднимается вверх.
func hoodPoseFor(cd *CarData, cp Pose) Pose {
	return cp.Hinge(V3{0, 0.885, 0.78}, 0, -deg(hoodMaxDeg)*cd.HoodOpen-0.1*cd.Dent[0])
}

// Крышка багажника (седан) — задний край вверх; задний борт (пикап) — откидывается вниз.
func trunkPoseFor(cd *CarData, cp Pose) Pose {
	if cd.Body == "pickup" {
		return cp.Hinge(V3{0, 0.56, rearZ(cd) + 0.01}, 0, -deg(90)*cd.TrunkOpen)
	}
	if boxy(cd.Body) {
		return cp.Hinge(V3{0, 1.86, -2.04}, 0, deg(85)*cd.TrunkOpen) // задняя дверь фургона — вверх
	}
	if cd.Body == "wagon" {
		return cp.Hinge(V3{0, 1.31, -2.04}, 0, deg(85)*cd.TrunkOpen) // пятая дверь универсала — вверх
	}
	if hatchBody(cd.Body) {
		return cp.Hinge(V3{0, 1.31, -1.55}, 0, deg(80)*cd.TrunkOpen) // пятая дверь хэтчбека — вверх
	}
	return cp.Hinge(V3{0, 0.85, -1.15}, 0, deg(trunkMaxDeg)*cd.TrunkOpen)
}

// spoilerPoseFor — антикрыло стоит на крышке багажника (у фургона — на крыше).
func spoilerPoseFor(cd *CarData, cp Pose) Pose {
	switch cd.Body {
	case "van", "bus":
		return cp.Then(Pose{P: V3{0, 0.92, -0.12}})
	case "pickup":
		return cp
	case "wagon":
		return cp.Then(Pose{P: V3{0, 0.33, -0.13}}) // на крыше над пятой дверью
	case "hatch", "hatch5":
		return cp.Then(Pose{P: V3{0, 0.33, 0.31}}) // на краю крыши
	}
	return trunkPoseFor(cd, cp)
}

func doorPoseFor(cd *CarData, cp Pose, side float64) Pose {
	open := cd.DoorL
	if side < 0 {
		open = cd.DoorR
	}
	return cp.Hinge(V3{side * 0.795, 0, 0.70}, -side*deg(doorMaxDeg)*open, 0)
}

func (gm *Game) hoodPose() Pose             { return hoodPoseFor(&gm.st.CarData, gm.car.Pose()) }
func (gm *Game) trunkPose() Pose            { return trunkPoseFor(&gm.st.CarData, gm.car.Pose()) }
func (gm *Game) doorPose(side float64) Pose { return doorPoseFor(&gm.st.CarData, gm.car.Pose(), side) }

var (
	trunkC    = V3{0, 0.835, -1.575}
	trunkH    = V3{0.78, 0.025, 0.425}
	tailgateC = V3{0, 0.76, -2.03}
	tailgateH = V3{0.78, 0.20, 0.025}
	vanDoorC  = V3{0, 1.26, -2.03}
	vanDoorH  = V3{0.78, 0.60, 0.025}
	wagonC    = V3{0, 0.965, -2.03}
	wagonH    = V3{0.78, 0.345, 0.025}
)

func trunkBox(cd *CarData) (V3, V3) {
	if cd.Body == "pickup" {
		return tailgateFor(cd)
	}
	if boxy(cd.Body) {
		return vanDoorC, vanDoorH
	}
	if cd.Body == "wagon" {
		return wagonC, wagonH
	}
	if hatchBody(cd.Body) {
		return V3{0, 0.98, -1.80}, V3{0.78, 0.36, 0.28}
	}
	return trunkC, trunkH
}

func doorBox(side float64) (V3, V3) {
	return V3{side * 0.795, 0.73, 0.20}, V3{0.03, 0.53, 0.50}
}

// openAt — багажник или дверь под прицелом.
func (gm *Game) openAt(o, d V3) (Target, bool) {
	best := Target{Dist: reach}
	ok := false
	tc, th := trunkBox(&gm.st.CarData)
	if t, hit := rayPoseBox(o, d, gm.trunkPose(), tc, th); hit && t < best.Dist {
		best, ok = Target{Kind: TOpen, ID: "trunk", Dist: t}, true
	}
	for _, sd := range []struct {
		s  float64
		id string
	}{{1, "door_l"}, {-1, "door_r"}} {
		c, h := doorBox(sd.s)
		if t, hit := rayPoseBox(o, d, gm.doorPose(sd.s), c, h); hit && t < best.Dist {
			best, ok = Target{Kind: TOpen, ID: sd.id, Dist: t}, true
		}
	}
	if fourDoor(gm.st.Body) {
		for _, sd := range []struct {
			s  float64
			id string
		}{{1, "door_rl"}, {-1, "door_rr"}} {
			c, h := rearDoorBox(sd.s)
			if t, hit := rayPoseBox(o, d, rearDoorPoseFor(&gm.st.CarData, gm.car.Pose(), sd.s), c, h); hit && t < best.Dist {
				best, ok = Target{Kind: TOpen, ID: sd.id, Dist: t}, true
			}
		}
	}
	return best, ok
}

// dragUpdate — тянем ручку мышью. Возвращает true, пока идёт перетаскивание (камера стоит).
func (gm *Game) dragUpdate() bool {
	if gm.dragging == "" {
		return false
	}
	if !rl.IsMouseButtonDown(rl.MouseButtonLeft) || (gm.dragging == "hood" && !gm.st.In("hood")) {
		gm.dragging = ""
		return false
	}
	v := gm.openRef(gm.dragging)
	dx, dy := gm.mouseDelta()
	_ = dx
	old := *v
	*v = clamp(*v-dy*0.006, 0, 1)
	if (old > 0 && *v == 0) || (old < 1 && *v == 1) {
		gm.snd.Click(4) // хлопнуло / упёрлось
	} else if math.Abs(*v-old) > 0.02 {
		gm.snd.Click(1)
	}
	return true
}

func (gm *Game) startDrag(id string) {
	gm.dragging = id
	gm.skipLook = 1
}

// ---------- отрисовка ----------

func (gm *Game) drawOpenings() { drawOpeningsFor(&gm.st.CarData, gm.car.Pose()) }

func drawOpeningsFor(cd *CarData, cp Pose) {
	if fourDoor(cd.Body) {
		drawRearDoorsFor(cd, cp)
	}
	b := cd.BodyColor()
	pushPose(trunkPoseFor(cd, cp))
	if boxy(cd.Body) {
		panelWithWindow(cd, vanDoorC, vanDoorH, vanWin) // в проёме — заднее стекло (деталь, glass.go)
		drawBox(V3{0, 0.95, -2.06}, V3{0.3, 0.04, 0.03}, cAlu)
	} else if hatchBody(cd.Body) {
		drawHatchDoor(cd)
	} else if cd.Body == "wagon" {
		panelWithWindow(cd, wagonC, wagonH, wagonWin) // в проёме — заднее стекло (деталь, glass.go)
		drawBox(V3{0, 0.80, -2.06}, V3{0.3, 0.04, 0.03}, cAlu)
		for _, sx := range []float64{0.6, -0.6} {
			drawTailLight(cd, V3{sx - 0.12, 0.70, -2.07}, V3{sx + 0.12, 0.84, -2.04}, color.RGBA{150, 30, 25, 255}, lightState(cd, sign(sx), true, 0)) // фонари
		}
		if isPinewood(cd) {
			drawPinewoodTailgate(cd)
		}
	} else if longBed(cd) {
		drawN150Tailgate(cd)
	} else if isUte(cd) {
		drawCondorTailgate(cd)
	} else if cd.Body == "pickup" {
		paintBoxC(cd, tailgateC, tailgateH.Mul(2), 1)
		drawBox(V3{0, 0.90, -2.05}, V3{0.3, 0.03, 0.02}, cAlu)
	} else if rearEngine(cd) {
		drawFicaLid(cd)
	} else {
		paintBoxC(cd, trunkC, trunkH.Mul(2), 1)
		drawBox(V3{0, 0.82, -1.98}, V3{0.3, 0.03, 0.03}, cAlu) // ручка-замок
	}
	mPop()
	for _, s := range []float64{1, -1} {
		pushPose(doorPoseFor(cd, cp, s))
		x0, x1 := s*0.78, s*0.81
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		paintBox(cd, V3{x0, 0.20, -0.30}, V3{x1, 0.85, 0.70}, 1)
		drawBoxMM(V3{x0 - s*0.015, 0.30, -0.27}, V3{x1 - s*0.015, 0.80, 0.66}, color.RGBA{80, 60, 45, 255}) // обшивка
		drawBox(V3{s * 0.82, 0.72, -0.15}, V3{0.02, 0.025, 0.12}, cAlu)                                     // ручка
		if longBed(cd) {
			drawN150Door(cd, s)
		}
		if isPinewood(cd) {
			drawPinewoodDoor(cd, s)
		}
		cylEx(rv(V3{s * 0.785, 0.85, -0.28}), rv(V3{s * 0.775, 1.27, -0.28}), 0.015, 0.015, 6, b)
		cylEx(rv(V3{s * 0.775, 1.27, -0.28}), rv(V3{s * 0.775, 1.27, 0.27}), 0.015, 0.015, 6, b)
		cylEx(rv(V3{s * 0.775, 1.27, 0.27}), rv(V3{s * 0.79, 0.86, 0.68}), 0.015, 0.015, 6, b)
		mPop()
	}
}

// panelWithWindow — задняя дверь-панель (центр c, полуразмеры h) с проёмом под стекло:
// win — полуширина проёма, его низ и верх.
func panelWithWindow(cd *CarData, c, h V3, win [3]float64) {
	x0, x1, z0, z1 := c.X-h.X, c.X+h.X, c.Z-h.Z, c.Z+h.Z
	paintBox(cd, V3{x0, c.Y - h.Y, z0}, V3{x1, win[1], z1}, 1) // под окном
	paintBox(cd, V3{x0, win[2], z0}, V3{x1, c.Y + h.Y, z1}, 1) // над окном
	paintBox(cd, V3{x0, win[1], z0}, V3{-win[0], win[2], z1}, 1)
	paintBox(cd, V3{win[0], win[1], z0}, V3{x1, win[2], z1}, 1)
}

// ---------- задние двери седана ----------

func rearDoorPoseFor(cd *CarData, cp Pose, side float64) Pose {
	open := cd.DoorRL
	if side < 0 {
		open = cd.DoorRR
	}
	return cp.Hinge(V3{side * 0.795, 0, -0.30}, -side*deg(doorMaxDeg)*open, 0)
}

func rearDoorBox(side float64) (V3, V3) {
	return V3{side * 0.795, 0.6, -0.61}, V3{0.03, 0.4, 0.29}
}

func drawRearDoorsFor(cd *CarData, cp Pose) {
	b := dentColor(cd, cd.BodyColor())
	for _, s := range []float64{1, -1} {
		pushPose(rearDoorPoseFor(cd, cp, s))
		x0, x1 := s*0.78, s*0.81
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		paintBox(cd, V3{x0, 0.25, -0.90}, V3{x1, 0.85, -0.32}, 1)
		drawBoxMM(V3{x0 - s*0.015, 0.32, -0.87}, V3{x1 - s*0.015, 0.80, -0.35}, color.RGBA{80, 60, 45, 255}) // обшивка
		drawBox(V3{s * 0.82, 0.72, -0.78}, V3{0.02, 0.025, 0.1}, cAlu)                                       // ручка — у заднего края, петли спереди
		if isPinewood(cd) {
			drawPinewoodRearDoor(cd, s)
		}
		cylEx(rv(V3{s * 0.785, 0.85, -0.89}), rv(V3{s * 0.77, 1.27, -0.92}), 0.015, 0.015, 6, b)
		cylEx(rv(V3{s * 0.77, 1.27, -0.92}), rv(V3{s * 0.775, 1.27, -0.33}), 0.015, 0.015, 6, b)
		mPop()
	}
}

func drawRearDoorGlassFor(cd *CarData, cp Pose) {
	g := glassColor(cd)
	for _, s := range []float64{1, -1} {
		pushPose(rearDoorPoseFor(cd, cp, s))
		quad(V3{s * 0.79, 0.86, -0.34}, V3{s * 0.79, 0.86, -0.88}, V3{s * 0.771, 1.26, -0.91}, V3{s * 0.776, 1.26, -0.34}, g)
		mPop()
	}
}
