package main

import (
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Руки героя от первого лица: пустые — внизу по краям экрана (покачиваются при ходьбе),
// с ключом, отвёрткой, болгаркой или маркером — держат инструмент, с деталью — держат её
// за бока. Рисуются поверх всего (не проваливаются в стены).

// handTick — болгарка в руках: ЛКМ — раскрутить, звук (contact — круг шлифует кузов).
func (gm *Game) handTick(dt float64, contact bool) {
	on := gm.st.Hand == "grinder" && mouseDownL()
	gm.grinderRPM = approach(gm.grinderRPM, b2f(on), dt*3)
	gm.grinderSpin += gm.grinderRPM * dt * 70
	gm.snd.SetGrinder(gm.grinderRPM, b2f(contact))
}

// camBasis — глаз, вперёд, вправо, вверх.
func (gm *Game) camBasis() (o, f, r, u V3) {
	o, f = gm.camRay()
	r = V3{math.Cos(gm.yaw), 0, math.Sin(gm.yaw)}
	u = V3{r.Y*f.Z - r.Z*f.Y, r.Z*f.X - r.X*f.Z, r.X*f.Y - r.Y*f.X}.Norm()
	return
}

// drawArm — рука от плеча до кисти: плечо, предплечье в рукаве, кисть.
// side: +1 правая, −1 левая; curl — насколько сжаты пальцы (0 — раскрыта, 1 — кулак);
// roll — поворот кисти: 0 — тыльной стороной вверх, ~1.3 — большим пальцем вверх.
func drawArm(sh, wrist, fwd, right V3, side, curl float64, roll ...float64) {
	lk := &lookPlayer
	up := cross3(right, fwd).Norm()
	// локоть — ниже и чуть наружу от середины
	el := sh.Add(wrist).Mul(0.5).Add(up.Mul(-0.09)).Add(right.Mul(side * 0.05))
	withMat(matFabric, 0, func() {
		drawLimb(sh, el, 0.05, 0.043, lk.Sleeve)
		cuff := wrist.Add(el.Sub(wrist).Norm().Mul(0.035))
		drawLimb(el, cuff, 0.043, 0.037, lk.Sleeve)
	})
	// кисть смотрит туда, куда велели (fwd), чуть следуя предплечью
	dir := fwd.Mul(0.75).Add(wrist.Sub(el).Norm().Mul(0.25)).Norm()
	back := up
	if len(roll) > 0 {
		back = up.Mul(math.Cos(roll[0])).Add(right.Mul(side * math.Sin(roll[0])))
	}
	drawHand(wrist, dir, back, side, curl)
}

type handKey struct {
	side float64
	curl int
}

// drawHand — кисть (из кэша): ладонь, четыре пальца по две фаланги, большой палец.
// fz — к пальцам, back — тыльная сторона.
func drawHand(w, fz, back V3, side, curl float64) {
	fy := back.Sub(fz.Mul(back.Dot(fz))).Norm()
	fx := cross3(fy, fz)
	q := int(math.Round(clamp(curl, 0, 1) * 8))
	toolFrame(w, fx.Mul(side), fy, fz, func() {
		withMat(matPlastic, 0.15, func() {
			drawMesh(handKey{1, q}, func() { buildHand(float64(q) / 8) })
		})
	})
}

// buildHand — правая кисть в своих координатах: x — к большому пальцу, y — тыл, z — к пальцам.
func buildHand(curl float64) {
	skin := lookPlayer.Skin
	old := smoothBody
	smoothBody = true
	defer func() { smoothBody = old }()
	drawLimb(V3{0, 0, -0.035}, V3{0, 0, 0.005}, 0.025, 0.027, skin) // запястье
	rbox(V3{0, 0.001, 0.045}, V3{0.074, 0.025, 0.08}, 0.011, skin)  // ладонь
	c := curl * 1.3
	for i := 0; i < 4; i++ {
		x := -0.026 + float64(i)*0.0175 // от мизинца к указательному
		r := 0.0074 + float64(i)*0.0004
		l1 := 0.03 + 0.006*math.Min(float64(i), 2)/2
		if i == 0 {
			l1 = 0.024
		}
		base := V3{x, 0.002, 0.08}
		d1 := V3{0, -math.Sin(c), math.Cos(c)}
		mid := base.Add(d1.Mul(l1))
		d2 := V3{0, -math.Sin(c * 1.9), math.Cos(c * 1.9)}
		tip := mid.Add(d2.Mul(l1 * 0.9))
		drawLimb(base, mid, r, r*0.94, skin)
		drawLimb(mid, tip, r*0.94, r*0.85, skin)
	}
	// большой палец
	tb := V3{0.033, -0.006, 0.03}
	td := V3{0.5, -0.25 - 0.3*curl, 0.8}.Norm()
	tm := tb.Add(td.Mul(0.03))
	td2 := V3{0.15 - 0.4*curl, -0.45 * curl, 0.9}.Norm()
	drawLimb(tb, tm, 0.0115, 0.0102, skin)
	drawLimb(tm, tm.Add(td2.Mul(0.027)), 0.0102, 0.0088, skin)
}

// toolFrame — нарисовать модель инструмента в базисе (x, y, z) с началом в p.
func toolFrame(p, x, y, z V3, draw func()) {
	mPush()
	mTranslate(float32(p.X), float32(p.Y), float32(p.Z))
	curM.mul([9]float64{x.X, y.X, z.X, x.Y, y.Y, z.Y, x.Z, y.Z, z.Z}, V3{})
	draw()
	mPop()
}

func cross3(a, b V3) V3 {
	return V3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}

// drawViewModel — руки и инструмент в руках (вид от первого лица).
func (gm *Game) drawViewModel() {
	if gm.inCar || gm.passenger || gm.onMoped || gm.bike != nil || gm.onTruck || gm.bench != nil || gm.dead || gm.held == "block" {
		return
	}
	s := gm.st
	o, f, r, u := gm.camBasis()
	V := func(x, y, z float64) V3 { return o.Add(r.Mul(x)).Add(u.Mul(y)).Add(f.Mul(z)) }
	moving := rl.IsKeyDown(rl.KeyW) || rl.IsKeyDown(rl.KeyS) || rl.IsKeyDown(rl.KeyA) || rl.IsKeyDown(rl.KeyD)
	bob := 0.0
	if moving {
		bob = math.Sin(gm.stepT/0.75*2*math.Pi) * 0.008
	}
	shR, shL := V(0.24, -0.42, 0.0), V(-0.24, -0.42, 0.0)
	defer func(old bool) { smoothBody = old }(smoothBody)
	smoothBody = true
	defer func(old bool) { lodFar = old }(lodFar)
	lodFar = false
	idleL := func() {
		drawArm(shL, V(-0.19, -0.225-bob, 0.34), f.Mul(0.9).Add(u.Mul(-0.2)).Add(r.Mul(0.12)).Norm(), r, -1, 0.35, 1.25)
	}

	// удар кулаком
	if gm.punchT > 0 && gm.held == "" && s.Hand == "" {
		p := 1 - gm.punchT/0.3
		ext := math.Sin(p * math.Pi)
		fist := V(0.1-0.05*ext, -0.13+0.05*ext, 0.36+0.3*ext)
		drawArm(shR, fist, f, r, 1, 1)
		idleL()
		return
	}
	switch {
	case gm.swim.On && gm.held == "" && s.Hand == "":
		gm.drawSwimHands(o, f, r, u)
	case isRod(gm.held):
		gm.drawRodHands(shR, shL)
	case isSponge(gm.held):
		gm.drawSpongeHand(o, f, r, u, shR, bob)
		idleL()
	case isGarageSign(gm.held):
		gm.drawSignHands(o, f, r, u, shR, bob)
		idleL()
	case gm.held != "":
		gm.drawHeldHands(o, f, r, u, shR, shL)
	case s.Hand == "grinder":
		// болгарка двумя руками: корпус вперёд, круг внизу спереди
		tilt := 0.18
		fz := f.Mul(math.Cos(tilt)).Add(u.Mul(-math.Sin(tilt)))
		fy := cross3(fz, r).Mul(-1).Norm()
		if fy.Dot(u) < 0 {
			fy = fy.Mul(-1)
		}
		base := V(0.09, -0.165-bob, 0.24)
		toolFrame(base, r, fy, fz, func() { drawGrinderModel(s.Disc, gm.grinderSpin, 0) })
		at := func(x, y, z float64) V3 { return base.Add(r.Mul(x)).Add(fy.Mul(y)).Add(fz.Mul(z)) }
		drawArm(shR, at(0.0, -0.035, 0.05), fz, r, 1, 0.85)
		drawArm(shL, at(-0.11, -0.02, 0.245), r.Mul(-1).Add(fz.Mul(0.3)).Norm(), r, -1, 0.85)
	case s.Hand == "marker":
		w := V(0.15, -0.2-bob, 0.34)
		dir := f.Mul(0.75).Add(u.Mul(0.5)).Add(r.Mul(-0.3)).Norm()
		x := cross3(u, dir).Norm()
		toolFrame(w.Add(dir.Mul(0.035)), x, cross3(dir, x), dir, drawMarkerModel)
		drawArm(shR, w, dir, r, 1, 0.8, 1.1)
		idleL()
	case gm.tool >= 1 && gm.tool <= 9:
		w := V(0.17, -0.21-bob, 0.35)
		switch {
		case gm.tool == 9: // отвёртка — жалом вперёд
			ax := f.Mul(0.9).Add(u.Mul(0.25)).Add(r.Mul(-0.15)).Norm()
			y := ax.Mul(-1)
			x := cross3(u, ax).Norm()
			toolFrame(w.Add(ax.Mul(0.095)), x, y, cross3(x, y), func() { drawHandTool(9) })
			drawArm(shR, w.Sub(ax.Mul(0.04)), ax, r, 1, 0.8, 1.3)
		default: // ключ или свечной ключ — вперёд-вверх
			ax := f.Mul(0.55).Add(u.Mul(0.8)).Add(r.Mul(-0.15)).Norm()
			x := cross3(ax, f).Norm()
			if x.Dot(r) < 0 {
				x = x.Mul(-1)
			}
			toolFrame(w.Add(ax.Mul(0.03)).Add(f.Mul(0.06)), x, ax, cross3(x, ax), func() { drawHandTool(gm.tool) })
			drawArm(shR, w, f.Mul(0.9).Add(u.Mul(0.1)).Norm(), r, 1, 0.85, 1.35)
		}
		idleL()
	default:
		drawArm(shR, V(0.19, -0.225+bob, 0.34), f.Mul(0.9).Add(u.Mul(-0.2)).Add(r.Mul(-0.12)).Norm(), r, 1, 0.35, 1.25)
		idleL()
	}
}

// drawHeldHands — руки держат предмет за бока (как drawHeld расположил его перед глазами).
func (gm *Game) drawHeldHands(o, f, r, u, shR, shL V3) {
	sz := itemSize(gm.held)
	dist := 0.45 + math.Max(sz.X, math.Max(sz.Y, sz.Z))*0.6
	pos := o.Add(f.Mul(dist)).Add(r.Mul(0.18)).Add(V3{0, -0.12, 0})
	right := V3{math.Cos(gm.yaw), 0, math.Sin(gm.yaw)}
	fwd := V3{-right.Z, 0, right.X}.Mul(-1)
	if fwd.Dot(f) < 0 {
		fwd = fwd.Mul(-1)
	}
	up := V3{0, 1, 0}
	switch {
	case isSpray(gm.held) || sz.X < 0.14:
		// маленькое — одной рукой снизу-сбоку
		w := pos.Add(right.Mul(sz.X/2 + 0.012)).Add(up.Mul(-sz.Y * 0.2)).Add(fwd.Mul(-0.03))
		drawArm(shR, w, fwd.Add(right.Mul(-0.6)).Norm(), r, 1, 0.75)
	default:
		half := math.Min(sz.X/2+0.012, 0.32)
		y := -sz.Y * 0.15
		if sz.X > 0.7 {
			y = -sz.Y/2 - 0.01 // большое держим снизу
		}
		wr := pos.Add(right.Mul(half)).Add(up.Mul(y)).Add(fwd.Mul(-0.02))
		wl := pos.Add(right.Mul(-half)).Add(up.Mul(y)).Add(fwd.Mul(-0.02))
		drawArm(shR, wr, fwd.Add(right.Mul(-0.5)).Norm(), r, 1, 0.7)
		drawArm(shL, wl, fwd.Add(right.Mul(0.5)).Norm(), r, -1, 0.7)
	}
}
