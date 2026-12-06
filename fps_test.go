package main

import (
	"math"
	"testing"
)

// При низком FPS машина должна разгоняться так же, как при 60 кадрах
// (раньше мощный пикап на 20 кадрах упирался в ~5 км/ч из-за «раскачки» сцепления).
func TestAccelSameAtLowFPS(t *testing.T) {
	speed := func(fps float64) float64 {
		gm := builtGame(t)
		s := gm.st
		s.Engine = "v8"
		for _, id := range []string{"turbo", "supercharger"} {
			ps := s.P[id]
			ps.Missing, ps.In, ps.Cond = false, true, 1
			for i := range ps.Bolts {
				ps.Bolts[i] = 8
			}
		}
		startEngine(t, gm)
		c := &gm.car
		w := gm.world
		c.X, c.Z = w.DragA.X, w.DragA.Z
		c.H = math.Atan2(w.DragDir.X, -w.DragDir.Z)
		c.Handbrake, c.Gear, c.Clutch, c.Throttle = false, 2, 0, 1
		s.Temp = 85
		for i := 0; i < int(3*fps); i++ {
			c.Throttle, c.Clutch = 1, 0
			gm.engineTick(1/fps, false)
			gm.physStep(1 / fps)
		}
		return c.V * 3.6
	}
	v60, v20 := speed(60), speed(20)
	if v20 < 25 || math.Abs(v20-v60) > 6 {
		t.Fatalf("за 3 с на первой: 60 FPS — %.1f км/ч, 20 FPS — %.1f км/ч", v60, v20)
	}
}
