package main

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Пассажир: в сетевой игре гость подходит к машине хозяина и жмёт F — садится справа,
// на пассажирское место, и едет вместе с хозяином (мышью смотрит по сторонам). F — выйти
// (на ходу не выпрыгнешь: сначала пусть машина остановится). Хозяин видит гостя сидящим
// рядом с собой.

const passSeatX = -0.36 // пассажирское сиденье (водительское — +0.36)

// nearHostCar — гость стоит у машины хозяина.
func (gm *Game) nearHostCar() bool {
	n := gm.net
	if n == nil || n.host || !n.gotFull {
		return false
	}
	return math.Hypot(gm.px-gm.car.X, gm.pz-gm.car.Z) < 3.2
}

// sitPassenger — сесть пассажиром. Возвращает текст, почему нельзя ("" — сел).
func (gm *Game) sitPassenger() string {
	if !gm.nearHostCar() {
		return "Подойди к машине хозяина"
	}
	if gm.held != "" {
		return "Руки заняты — сначала положи то, что держишь"
	}
	gm.passenger = true
	gm.lookYaw, gm.lookP = 0, -0.1
	gm.passPrev, gm.passSpeed = gm.car.Pose().P, 0
	gm.passengerSeat()
	gm.Msg("Ты пассажир: едешь с хозяином. Мышь — смотреть по сторонам, F — выйти")
	return ""
}

// leavePassenger — выйти (справа, у пассажирской двери). Возвращает текст, почему нельзя.
func (gm *Game) leavePassenger() string {
	if gm.passSpeed > 2.5 {
		return "На ходу не выпрыгнешь — подожди, пока машина остановится"
	}
	c := &gm.car
	p := c.Pose().ToWorld(V3{-1.4, 0, 0.2})
	gm.px, gm.pz = p.X, p.Z
	gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
	gm.yaw = c.H + gm.lookYaw
	gm.pitch = 0
	gm.passenger = false
	gm.Msg("Ты вышел из машины")
	return ""
}

// updatePassenger — едешь пассажиром: смотришь мышью, F — выйти.
func (gm *Game) updatePassenger(dt float64) {
	if gm.net == nil || gm.net.host {
		gm.passenger = false
		return
	}
	mdx, mdy := gm.mouseDelta()
	gm.lookYaw = clamp(gm.lookYaw+mdx*0.0028, -2.3, 2.3)
	gm.lookP = clamp(gm.lookP-mdy*0.0028, -1.0, 0.9)
	if rl.IsKeyPressed(rl.KeyF) {
		if msg := gm.leavePassenger(); msg != "" {
			gm.Warn(msg)
		}
	}
}

// passengerSeat — после того как машина хозяина сдвинулась: ты на своём сиденье,
// и известно, быстро ли едем.
func (gm *Game) passengerSeat() {
	if !gm.passenger {
		return
	}
	cp := gm.car.Pose()
	if rl.IsWindowReady() {
		if dt := float64(rl.GetFrameTime()); dt > 0 {
			gm.passSpeed = gm.passSpeed*0.8 + 0.2*cp.P.Dist2D(gm.passPrev)/dt
		}
	}
	gm.passPrev = cp.P
	seat := cp.ToWorld(V3{passSeatX, 0, -0.36})
	gm.px, gm.pz = seat.X, seat.Z
	gm.yaw = gm.car.H + gm.lookYaw
}

// passengerRay — взгляд с пассажирского сиденья.
func (gm *Game) passengerRay() (V3, V3) {
	c := &gm.car
	eye := c.Pose().ToWorld(V3{passSeatX, 1.19, -0.40})
	a := c.H + gm.lookYaw
	return eye, V3{math.Sin(a) * math.Cos(gm.lookP), math.Sin(gm.lookP), -math.Cos(a) * math.Cos(gm.lookP)}
}

// drawPassenger — гость на пассажирском сиденье (видит хозяин).
func drawPassenger(cp Pose, look *Look) {
	lk := *look
	lk.SitThigh, lk.SitKnee = 78, 8
	lk.Hunch, lk.Height = -20, 0.92 // откинулся на спинку
	drawPerson(cp.Then(Pose{P: V3{passSeatX, 0.42, -0.36}}), &lk, 0, poseSit)
}

func (gm *Game) drawPassengerHUD() {
	txtC("Ты пассажир — едешь с хозяином · мышь — смотреть по сторонам · F — выйти", ScreenW/2, ScreenH-60, 19, color.RGBA{255, 230, 150, 255})
}
