package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
)

// debugRiver — снимки для проверки (GARAGE_SHOT_MODE): затонувшие машины, «Пайнвуд»,
// удочка с карасём, настройки аккаунта и взятка самому себе.
//   - riverwreck / riverwreckcop / riverwrecktrunk — под водой у «Пайнвуда», у милицейской, у открытой пятой двери;
//   - riverwreckup — с поверхности (пузыри над местом);
//   - woody — «Пайнвуд» на дороге (GARAGE_ANGLE=side|back|front|rear3|front3, GARAGE_RUST=0..1, GARAGE_DOORS=1);
//   - rodhand — удочка в руках, поплавок в воде (GARAGE_BITE=1 — клюёт);
//   - carpitem — карась и удочка на земле;
//   - accmenu / selfbribe / addacc — меню «Аккаунт и настройки» и окна ввода.
//
// GARAGE_EYE="x y z" и GARAGE_AT="x y z" — свои точки камеры в координатах машины.
func debugRiver(gm *Game, mode string, look func(x, y, z, tx, ty, tz float64)) {
	s := gm.st
	w := gm.world
	vec := func(env string, def V3) V3 {
		v := def
		if e := os.Getenv(env); e != "" {
			fmt.Sscanf(e, "%g %g %g", &v.X, &v.Y, &v.Z)
		}
		return v
	}
	wreck := func() *RiverWreck {
		s.WreckInit = true
		s.Wreck = newRiverWreck(w, rand.New(rand.NewSource(3)))
		// день, когда караси есть в обеих машинах
		for d := 1; d < 60; d++ {
			s.Day = d
			n := [2]int{}
			for _, k := range gm.carpsToday() {
				n[k.car]++
			}
			if n[0] >= 2 && n[1] >= 1 {
				break
			}
		}
		return s.Wreck
	}
	// dive — герой под водой (или на поверхности) с глазами в точке e, смотрит на tg
	dive := func(e, tg V3) {
		gm.px, gm.pz = e.X, e.Z
		sw := &gm.swim
		sw.Depth = w.waterBedAt(e.X, e.Z)
		sw.On = true
		sw.Breath = swimBreathCap() * 0.6
		sw.Dive = math.Max(0, swimEye-e.Y)
		sw.Off = swimEye - sw.Dive - gm.eye
		d := tg.Sub(V3{e.X, swimEye - sw.Dive, e.Z})
		gm.yaw = math.Atan2(d.X, -d.Z)
		gm.pitch = math.Atan2(d.Y, math.Hypot(d.X, d.Z))
	}
	// shore — стоишь у реки лицом к воде
	shore := func() (V3, V3) {
		for _, r := range w.Rivers {
			for j := 0; j+1 < len(r.Pts); j++ {
				x, z := (r.Pts[j][0]+r.Pts[j+1][0])/2, (r.Pts[j][1]+r.Pts[j+1][1])/2
				if math.Hypot(x, z) < 900 && w.waterBedAt(x, z) > 2.5 && !w.onBridgeSpan(x, z) {
					bx, bz := w.nearestDry(x, z)
					d := nrm(V3{x - bx, 0, z - bz})
					return V3{bx - d.X*0.4, 0, bz - d.Z*0.4}, d
				}
			}
		}
		return V3{}, V3{0, 0, -1}
	}
	switch mode {
	case "riverwreck", "riverwreckcop", "riverwrecktrunk":
		wr := wreck()
		cd, tilt := wr.Woody, wr.WTilt
		if mode == "riverwreckcop" {
			cd, tilt = wr.Cop, wr.CTilt
		}
		e, tg := V3{-3.4, 1.5, 3.6}, V3{0, 0.6, 0}
		if mode == "riverwrecktrunk" {
			cd.TrunkOpen = 1
			gm.wreckTrunkOpen, gm.wreckTrunkSet = true, true
			e, tg = V3{0.4, 1.45, -3.3}, V3{0, 0.55, -1.7}
		}
		pose := gm.wreckPose(cd, tilt)
		dive(pose.ToWorld(vec("GARAGE_EYE", e)), pose.ToWorld(vec("GARAGE_AT", tg)))
	case "riverwreckup":
		wr := wreck()
		pose := gm.wreckPose(wr.Woody, wr.WTilt)
		e := pose.ToWorld(V3{-5, 0, 7})
		e.Y = swimEye
		tg := pose.ToWorld(V3{0, 0, 0})
		tg.Y = -0.6
		dive(e, tg)
	case "woody", "woodyrust":
		s.Hour = 13
		rd := w.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0]-30, rd[1], 0
		k := 0
		fmt.Sscanf(os.Getenv("GARAGE_COL"), "%d", &k)
		cd := makeFullCar("wagon", pinewoodCols[k%len(pinewoodCols)])
		cd.Simple, cd.Model = false, pinewoodModel
		if mode == "woodyrust" {
			cd = makePinewood(rand.New(rand.NewSource(4)), "Пайнвуд", 300)
			cd.Simple = false
		}
		cd.Rust = 0.05
		fmt.Sscanf(os.Getenv("GARAGE_RUST"), "%g", &cd.Rust)
		cd.CarX, cd.CarZ, cd.CarH = rd[0], rd[1], math.Pi
		if os.Getenv("GARAGE_DOORS") != "" {
			cd.DoorL, cd.DoorRL, cd.TrunkOpen = 0.8, 0.8, 1
		}
		s.Market = []*CarData{cd}
		cp := cd.Pose()
		e, tg := V3{3.9, 1.1, -0.5}, V3{0, 0.6, -0.5}
		switch os.Getenv("GARAGE_ANGLE") {
		case "back":
			e, tg = V3{0.9, 1.0, -5.6}, V3{0, 0.65, -1.8}
		case "front":
			e, tg = V3{0.9, 1.0, 5.4}, V3{0, 0.6, 1.8}
		case "rear3":
			e, tg = V3{3.6, 1.4, -4.6}, V3{0, 0.6, -1.2}
		case "front3":
			e, tg = V3{3.6, 1.4, 4.6}, V3{0, 0.6, 0.8}
		}
		e, tg = cp.ToWorld(vec("GARAGE_EYE", e)), cp.ToWorld(vec("GARAGE_AT", tg))
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "rodhand":
		p, d := shore()
		gm.px, gm.pz = p.X, p.Z
		gm.yaw = math.Atan2(d.X, -d.Z)
		gm.pitch = -0.12
		gm.held = rodID
		bob := V3{p.X + d.X*7, waterY(), p.Z + d.Z*7}
		gm.fish = fishState{On: true, Bob: bob, Bite: 99}
		if os.Getenv("GARAGE_BITE") != "" {
			gm.fish.Biting = 1
		}
		if os.Getenv("GARAGE_IDLE") != "" {
			gm.fish = fishState{}
		}
	case "carpitem":
		p, d := shore()
		r := V3{-d.Z, 0, d.X}
		at := p.Sub(d.Mul(1.2))
		s.Items["carp_0"] = &Item{P: at.Add(r.Mul(0.25)).Add(V3{0, carpSize.Y / 2, 0}), Yaw: 0.6}
		s.Items["carp_1"] = &Item{P: at.Add(r.Mul(-0.15)).Add(d.Mul(0.25)).Add(V3{0, carpSize.Y / 2, 0}), Yaw: 2.2}
		s.Items[rodID] = &Item{P: at.Add(d.Mul(-0.45)).Add(V3{0, rodSize.Y / 2, 0}), Yaw: 0.3}
		e := at.Add(d.Mul(-1.1)).Add(r.Mul(0.5))
		look(e.X, 1.05, e.Z, at.X, 0.05, at.Z)
	case "accmenu", "selfbribe", "addacc":
		if gm.accounts == nil {
			gm.accounts = loadAccounts()
		}
		s.Account, s.SaveID = devName, "developer"
		G := w.G
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
		gm.openAccountMenu()
		switch mode {
		case "selfbribe":
			gm.askSelfBribe()
			gm.prompt.fresh = false
			gm.prompt.typeText("1000000000")
		case "addacc":
			for _, it := range gm.lm.Items {
				if it.Right == "новый ник" {
					it.Action() // «Завести второй аккаунт»
				}
			}
			gm.prompt.fresh = false
			gm.prompt.typeText("Mike 228")
			if p := gm.prompt; p.OK != nil {
				p.Err = p.OK(p.Text) // «Занято!» — ничего не создаётся
			}
		}
	}
}
