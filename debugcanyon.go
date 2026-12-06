package main

import (
	"math"
	"os"
	"strconv"
)

// debugCanyon — снимки каньона (только для проверок): GARAGE_CANYON=номер.
// canyon — с края поперёк, canyonfloor — со дна вдоль, canyonmouth — спуск с въезда,
// canyonfar — издалека, canyoncar — машина срывается с обрыва.
func debugCanyon(gm *Game, mode string) {
	w := gm.world
	i, _ := strconv.Atoi(os.Getenv("GARAGE_CANYON"))
	if i < 0 || i >= len(w.Canyons) {
		i = 0
	}
	c := &w.Canyons[i]
	at := func(s float64) (V3, V3) { // точка оси и «лево» на расстоянии s от въезда
		j := 0
		for j+2 < len(c.Pts) && c.Cum[j+1] < s {
			j++
		}
		a, b := c.Pts[j], c.Pts[j+1]
		t := V3{b[0] - a[0], 0, b[1] - a[1]}.Norm()
		return V3{a[0], 0, a[1]}, V3{-t.Z, 0, t.X}
	}
	look := func(x, y, z, tx, ty, tz float64) { // y — над уровнем поля, а не над землёй
		gm.px, gm.pz = x, z
		gm.eye = y - w.groundY(x, z)
		dx, dy, dz := tx-x, ty-y, tz-z
		gm.yaw = math.Atan2(dx, -dz)
		gm.pitch = math.Atan2(dy, math.Hypot(dx, dz))
	}
	gm.st.Hour = 13
	switch mode {
	case "canyon":
		p, n := at(c.Len * 0.6)
		us, _ := c.edges(c.Len*0.6, 1)
		e := p.Add(n.Mul(us[7] + 1))
		f := p.Sub(n.Mul(us[7] * 0.2))
		look(e.X, 1.7, e.Z, f.X, -c.D, f.Z)
	case "canyontop":
		p, n := at(c.Len * 0.5)
		e := p.Add(n.Mul(60))
		look(e.X, 260, e.Z, p.X+n.X*10, 0, p.Z+n.Z*10)
	case "canyonfloor":
		p, _ := at(c.Len * 0.55)
		q, _ := at(c.Len * 0.9)
		look(p.X, 1.7-c.D, p.Z, q.X, -c.D*0.6, q.Z)
	case "canyonmouth":
		p, _ := at(-15)
		a, b := c.Pts[0], c.Pts[1]
		t := V3{a[0] - b[0], 0, a[1] - b[1]}.Norm()
		p = V3{a[0], 0, a[1]}.Add(t.Mul(15))
		q, _ := at(c.Mouth * 1.2)
		look(p.X, 2.2, p.Z, q.X, -c.D*0.7, q.Z)
	case "canyonfar":
		p, n := at(c.Len * 0.5)
		d := 450.0
		if v, err := strconv.ParseFloat(os.Getenv("GARAGE_DIST"), 64); err == nil {
			d = v
		}
		e := p.Add(n.Mul(d))
		look(e.X, 45, e.Z, p.X, -10, p.Z)
	case "canyoncar":
		p, n := at(c.Len * 0.6)
		us, _ := c.edges(c.Len*0.6, 1)
		car := &gm.car
		cp := p.Add(n.Mul(us[7] - 3))
		car.X, car.Z, car.H = cp.X, cp.Z, math.Atan2(-n.X, n.Z)
		car.Y, car.Air, car.AirPitch, car.Pitch = -6, true, -0.45, -0.45
		ur, _ := c.edges(c.Len*0.6, 0)
		e := p.Sub(n.Mul(ur[7] + 2))
		look(e.X+n.Z*12, 2.0, e.Z-n.X*12, cp.X, -6, cp.Z)
	}
}
