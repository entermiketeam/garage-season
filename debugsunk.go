package main

import (
	"math"
	"math/rand"
	"os"
	"strconv"
)

// debugSunk — снимки для проверки (GARAGE_SHOT_MODE): машины на дне, авария у моста, губка,
// вывеска автосервиса.
//   - sunkup — плывёшь по реке: над машиной на дне темнеет силуэт, поднимаются пузыри;
//   - sunkold — под водой у давней машины (ил, водоросли);
//   - sunkfresh — свежая машина на дне у моста: сверху пятно масла и пузыри;
//   - plunge — машина трафика свернула не туда и съезжает в реку (GARAGE_T — секунд от поворота);
//   - spongewash — губка в руках, левый борт помыт наполовину, пена;
//   - bucket — ведро с губкой в гараже;
//   - signup / signheld / signground — вывеска висит, в руках, прислонена к стене.
func debugSunk(gm *Game, mode string, look func(x, y, z, tx, ty, tz float64)) {
	s := gm.st
	w := gm.world
	G := w.G
	// dive — герой в реке: глаза в точке e (на поверхности — e.Y = swimEye), смотрит на tg
	dive := func(e, tg V3) {
		gm.px, gm.pz = e.X, e.Z
		sw := &gm.swim
		sw.Depth = w.waterBedAt(e.X, e.Z)
		sw.On = true
		sw.Breath = swimBreathCap() * 0.7
		sw.Dive = math.Max(0, swimEye-e.Y)
		sw.Off = swimEye - sw.Dive - gm.eye
		d := tg.Sub(V3{e.X, swimEye - sw.Dive, e.Z})
		gm.yaw = math.Atan2(d.X, -d.Z)
		gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
	}
	secs := func(def float64) float64 {
		if v, err := strconv.ParseFloat(os.Getenv("GARAGE_T"), 64); err == nil {
			return v
		}
		return def
	}
	// approach — машина трафика у моста i, которая может свернуть не туда
	approach := func(i int) *TrafficCar {
		gm.traffic = newTraffic(w)
		tc := gm.traffic[0]
		total := w.roadLength()[len(w.Road)]
		for _, dir := range []float64{1, -1} {
			for x := 0.0; x < total; x += 1 {
				tc.S, tc.Dir, tc.V, tc.Sink = x, dir, 14, nil
				tc.place(w)
				if gm.startPlunge(tc) && tc.Sink.Span == i {
					return tc
				}
				tc.Sink = nil
			}
		}
		return nil
	}
	switch mode {
	case "sunkup", "sunkold":
		gm.sunkInit(rand.New(rand.NewSource(3)))
		sc := s.Sunk[0]
		if v, err := strconv.Atoi(os.Getenv("GARAGE_N")); err == nil && v < len(s.Sunk) {
			sc = s.Sunk[v]
		}
		pose := gm.wreckPose(sc.CD, sc.Tilt)
		if mode == "sunkup" {
			e := pose.ToWorld(V3{-4.5, 0, -9})
			if y, err := strconv.ParseFloat(os.Getenv("GARAGE_EYEY"), 64); err == nil {
				look(e.X, y, e.Z, pose.P.X, 0, pose.P.Z) // смотреть сверху (с моста, с лодки)
				return
			}
			e.Y = swimEye
			dive(e, V3{pose.P.X, -1.6, pose.P.Z})
			return
		}
		e := pose.ToWorld(V3{2.6, 1.7, -4.2})
		dive(e, pose.ToWorld(V3{0, 0.6, 0}))
	case "sunkfresh":
		s.Day = 3
		tc := approach(0)
		if tc == nil {
			return
		}
		for k := 0; k < 30*120 && !tc.Sink.Done; k++ {
			gm.plungeStep(tc, 1.0/30)
		}
		x, z, ok := gm.sunkSpotNear(tc.Sink.X, tc.Sink.Z)
		if !ok {
			return
		}
		cd := tc.CD
		cd.CarX, cd.CarZ = x, z
		soak(cd)
		gm.addSunk(&SunkCar{CD: cd, Day: 2, Seed: 99, Tilt: [2]float64{0.02, 0.05}})
		gm.traffic = nil
		if y, err := strconv.ParseFloat(os.Getenv("GARAGE_EYEY"), 64); err == nil {
			look(x-7, y, z-6, x, 0, z) // сверху: масло и силуэт
			return
		}
		e := V3{x - 7, swimEye, z - 6}
		dive(e, V3{x, -1.2, z})
	case "plunge":
		tc := approach(0)
		if tc == nil {
			return
		}
		f := V3{math.Sin(tc.CD.CarH), 0, -math.Cos(tc.CD.CarH)}
		start := V3{tc.CD.CarX, 0, tc.CD.CarZ}
		for t := 0.0; t < secs(5.2); t += 1.0 / 30 {
			gm.plungeStep(tc, 1.0/30)
		}
		// смотришь с берега: метрах в 10–25 от машины, сзади и сбоку, не из воды
		p := tc.pose().P
		dir := p.Sub(start)
		dir.Y = 0
		if dir.Len() < 1 {
			dir = f
		}
		dir = dir.Norm()
		side := V3{-dir.Z, 0, dir.X}
		e := start.Sub(f.Mul(12))
		func() {
			for _, k := range []float64{12, 16, 20, 26, 32} {
				for _, sd := range []float64{1, -1} {
					q := p.Sub(dir.Mul(k * 0.8)).Add(side.Mul(sd * k * 0.6))
					if w.waterBedAt(q.X, q.Z) <= 0 {
						e = q
						return
					}
				}
			}
		}()
		look(e.X, 1.68, e.Z, p.X, p.Y+0.6, p.Z)
	case "spongewash", "bucket":
		gm.giveSponge()
		if mode == "bucket" {
			b := s.Items[bucketID]
			look(G.X+2.6, 1.45, G.Z-2.9, b.P.X, b.P.Y, b.P.Z)
			return
		}
		gm.car.X, gm.car.Z, gm.car.H = G.X+1.5, G.Z-12, 0.3
		s.CarX, s.CarZ, s.CarH = gm.car.X, gm.car.Z, gm.car.H
		s.Grime = 0.85
		cp := gm.car.Pose()
		sf, _ := surfFor(&s.CarData, "left")
		cells := make([]byte, sf.nx*sf.ny)
		for j := 0; j < sf.ny; j++ {
			for i := 0; i < sf.nx; i++ {
				if float64(i)/float64(sf.nx)+0.25*float64(j)/float64(sf.ny) < 0.55 {
					cells[j*sf.nx+i] = 1
				}
			}
		}
		s.Washed = map[string][]byte{"left": cells}
		delete(s.Items, spongeID)
		gm.held = spongeID
		s.SpongeWet = 0.7
		e := cp.ToWorld(V3{1.55, 1.6, 0.6})
		tg := cp.ToWorld(V3{0.85, 0.62, -0.15})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		if h, ok := gm.carWashHit(); ok {
			gm.washAim = &h
			n := dirTo(h.pose, h.s.f.N)
			for i := 0; i < 60; i++ {
				gm.foam = addFoam(gm.foam, h.p.Add(V3{(rand.Float64() - 0.5) * 0.3, (rand.Float64() - 0.5) * 0.2, 0}), n)
				gm.foam[len(gm.foam)-1].age = rand.Float64() * 5
			}
			gm.washRub = 0.35
			debugLMB = true
		}
	case "signup":
		s.SignUp, s.SignName = true, "Чарлисон"
		look(G.X-2.5, 1.68, G.Z-15, G.X-1.0, 2.2, G.Z-5.9)
	case "signheld":
		gm.held = signID
		look(G.X-1.0, 1.68, G.Z-9.5, G.X-1.0, 2.6, G.Z-5.9)
	case "signground":
		s.Items[signID] = &Item{P: w.signRestSpot(), Yaw: math.Pi}
		look(G.X-1.5, 1.68, G.Z-10.5, G.X-3.6, 0.5, G.Z-5.8)
	}
}
