package main

import "os"

// debugFica — снимки «Фичи» (только для проверок): своя машина становится «Фичей».
// fica — спереди сбоку, ficaback — сзади, ficaopen — открыт моторный отсек,
// ficaunder — снизу, ficafront — открыт передний багажник. GARAGE_LID=1 — открыть крышку.
func debugFica(gm *Game, mode string, look func(x, y, z, tx, ty, tz float64)) {
	s := gm.st
	s.Model, s.Body = ficaModel, "sedan"
	s.Color = [3]uint8{196, 40, 36}
	s.CarData.fixup()
	if os.Getenv("GARAGE_LID") != "" {
		s.TrunkOpen = 1
	}
	cp := gm.car.Pose()
	at := func(e, t V3) {
		a, b := cp.ToWorld(e), cp.ToWorld(t)
		look(a.X, a.Y, a.Z, b.X, b.Y, b.Z)
	}
	switch mode {
	case "fica":
		at(V3{2.6, 1.4, 3.6}, V3{0, 0.7, 0})
	case "ficaback":
		at(V3{-2.4, 1.5, -4.0}, V3{0, 0.7, -0.6})
	case "ficaopen":
		s.TrunkOpen = 1
		at(V3{0.5, 1.9, -3.1}, V3{0, 0.5, -1.45})
	case "ficaside":
		s.TrunkOpen = 1
		at(V3{1.9, 1.3, -1.5}, V3{0, 0.45, -1.45})
	case "ficaunder":
		at(V3{0.3, 0.05, -2.45}, V3{0, 0.27, -1.1})
	case "ficafront":
		s.HoodOpen = 1
		at(V3{0.4, 1.9, 3.3}, V3{0, 0.6, 1.4})
	}
}
