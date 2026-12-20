package main

import (
	"fmt"
	"math"
	"os"
	"runtime/pprof"
	"strconv"
	"strings"
	"syscall"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func main() {
	flags := uint32(rl.FlagMsaa4xHint | rl.FlagVsyncHint | rl.FlagWindowResizable)
	if os.Getenv("GARAGE_NOVSYNC") != "" {
		flags &^= rl.FlagVsyncHint
	}
	if os.Getenv("GARAGE_NOMSAA") != "" {
		flags &^= rl.FlagMsaa4xHint
	}
	// снимок в скрытом окне: кадр рисуется в память, окно не выскакивает и не забирает фокус
	// (любые мои проверки — только так: без окна поверх игры и без звука)
	hidden := os.Getenv("GARAGE_HIDDEN") != ""
	if hidden {
		flags |= rl.FlagWindowHidden
	}
	rl.SetConfigFlags(flags)
	rl.SetTraceLogLevel(rl.LogWarning)
	if os.Getenv("GARAGE_AUDIO_DEBUG") != "" {
		rl.SetTraceLogLevel(rl.LogInfo)
	}
	rl.InitWindow(int32(ScreenW), int32(ScreenH), "Гаражный сезон")
	rl.SetExitKey(0)
	rl.SetTargetFPS(60)
	if os.Getenv("GARAGE_NOVSYNC") != "" {
		rl.SetTargetFPS(0)
	}
	loadFonts()

	shot := os.Getenv("GARAGE_SHOT")
	pickWorld := false
	if shot == "" {
		// миры (worlds.go): старое сохранение — в «Мой первый мир», открывается последний мир
		pickWorld = prepareWorlds() && !hidden
		if !pickWorld && !hidden {
			lockWorld(saveFile) // первый запуск — сразу в новый мир: он занят этим окном
		}
	}
	gm := NewGame()
	rl.SetWindowTitle(tr("Гаражный сезон"))
	setWindowLogo(os.Getenv("GARAGE_SHOT_MODE") == "logo")
	if os.Getenv("GARAGE_SHOT_MODE") == "logo" {
		exportIcon("icon_1024.png", 1024)
	}
	setDockIcon("icon_1024.png")
	if shot != "" {
		gm.st = NewState()
		gm.st.Placed = false
		gm.world.LayoutItems(gm.st)
		gm.parkInGarage()
		gm.st.Market = genMarket(gm.world, 5)
		gm.st.Started = true
		gm.menu = menuNone
		debugSetup(gm, os.Getenv("GARAGE_SHOT_MODE"))
		if h, err := strconv.ParseFloat(os.Getenv("GARAGE_HOUR"), 64); err == nil {
			gm.st.Hour = h
		}
		// погода для снимка: GARAGE_WX=flood|snow|blizzard|rain (месяц — GARAGE_MONTH)
		airTempNow = gm.airTemp()
		switch os.Getenv("GARAGE_WX") {
		case "flood":
			gm.st.Wx, gm.st.Flood, gm.st.WxK = wxFlood, 1, 0.75
			floodNow, gloomNow, precipNow, hazeNow = 1, 1, 0.75, 0.22
		case "snow", "blizzard":
			k := 0.55
			if os.Getenv("GARAGE_WX") == "blizzard" {
				k = 1
			}
			gm.st.Wx, gm.st.Snow, gm.st.WxK = wxSnow, 1, k
			snowNow, gloomNow, precipNow, precipSnow = 1, 0.6+0.4*k, k, true
			hazeNow = math.Pow(clamp((k-0.3)/0.6, 0, 1), 1.3)
			windNow = 1.5 + 9*clamp((k-0.6)/0.4, 0, 1)
		case "rain":
			gm.st.Wx, gm.st.WxK = wxRain, 0.8
			gloomNow, precipNow, hazeNow, windNow = 0.92, 0.8, 0.24, 3.4
		}
	} else if !hidden {
		gm.snd = NewSound()
		gm.applyVolume() // громкость из сохранения (звук только что создан)
	}
	var arec *audioRec
	if p := os.Getenv("GARAGE_AUDIOREC"); p != "" && hidden && shot == "" {
		arec = newAudioRec(gm, p) // запись звука по сценарию (без звуковой карты)
		debugNoPause = true
	}
	gm.Msg("Добро пожаловать в гараж! H — справка, мышь — осмотреться.")
	if pickWorld {
		gm.openWorlds(false) // при запуске — экран миров: последний мир виден за ним
		gm.worldsUI.notEntered = true
	}
	rl.SetWindowMinSize(1100, 640)

	// замер скорости (только для отладки): GARAGE_BENCH=кадров, GARAGE_PROFILE=файл
	benchN, _ := strconv.Atoi(os.Getenv("GARAGE_BENCH"))
	var benchWork, benchUpd, benchMax time.Duration
	benchFrames := 0
	var ru0 syscall.Rusage
	if benchN > 0 {
		if pf := os.Getenv("GARAGE_PROFILE"); pf != "" {
			if f, err := os.Create(pf); err == nil {
				pprof.StartCPUProfile(f)
				defer f.Close()
			}
		}
	}
	var shotRT rl.RenderTexture2D
	if hidden {
		shotRT = rl.LoadRenderTexture(int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight()))
	}
	for !rl.WindowShouldClose() && !gm.quit {
		frameStart := time.Now()
		dt := math.Min(float64(rl.GetFrameTime()), 1.0/20)
		ScreenW, ScreenH = float64(rl.GetScreenWidth()), float64(rl.GetScreenHeight())
		if shot == "" {
			gm.Update(dt)
			if ng := gm.worldsUI.next; ng != nil {
				gm = ng // перешли в другой мир
			}
			if arec != nil && arec.tick(gm, dt) {
				gm.quit = true
			}
			if os.Getenv("GARAGE_AUDIO_DEBUG") != "" && gm.frame > 300 {
				gm.quit = true
			}
		} else {
			gm.frame++
			gm.target = gm.raycast()
			if os.Getenv("GARAGE_CHURN") != "" {
				// замер: машина пачкается и изнашивается каждый кадр (как при езде)
				gm.st.Grime = math.Mod(gm.st.Grime+0.002, 1)
				for _, ps := range gm.st.P {
					ps.Cond = math.Max(0.05, ps.Cond-0.0005)
				}
			}
		}
		updDone := time.Now()
		gm.warmSignTexture() // надпись вывески рисуется в свою текстуру до кадра
		rl.BeginDrawing()
		if hidden {
			rl.BeginTextureMode(shotRT)
		}
		if gm.camUnderwater() {
			rl.ClearBackground(underCol(gm.st.Hour)) // под водой вместо неба — мутная вода
		} else {
			_, hor := skyColors(gm.st.Hour)
			rl.ClearBackground(hor)
			drawSky(gm.st.Hour)
		}
		gm.draw3D()
		drawVignette()
		gm.drawHUD()
		if benchN > 0 {
			benchFrames++
			if benchFrames == 30 {
				syscall.Getrusage(syscall.RUSAGE_SELF, &ru0)
			}
			if benchFrames > 30 { // первые кадры — прогрев
				benchWork += time.Since(frameStart)
				benchUpd += updDone.Sub(frameStart)
				if d := time.Since(frameStart); d > benchMax {
					benchMax = d
				}
			}
			if benchFrames >= benchN+30 {
				pprof.StopCPUProfile()
				var ru1 syscall.Rusage
				syscall.Getrusage(syscall.RUSAGE_SELF, &ru1)
				cpu := time.Duration(ru1.Utime.Nano()+ru1.Stime.Nano()-ru0.Utime.Nano()-ru0.Stime.Nano()) / time.Duration(benchN)
				fmt.Printf("BENCH cpu/frame=%.2fms worst=%.1fms\n", float64(cpu)/1e6, float64(benchMax)/1e6)
				cb, gb := memStats()
				fmt.Printf("BENCH geomcache=%.1fMB (%d entries) gpubuffers=%.1fMB meshes=%d gpumeshes=%.1fMB\n", float64(cb)/1e6, len(geomCacheMap), float64(gb)/1e6, len(meshCache), float64(gpuMeshBytes)/1e6)
				n := time.Duration(benchN)
				fmt.Printf("BENCH frames=%d work=%.2fms update=%.2fms draw=%.2fms fps=%d tris/frame=%d flushes/frame=%d\n", benchN,
					float64(benchWork/n)/1e6, float64(benchUpd/n)/1e6, float64((benchWork-benchUpd)/n)/1e6, rl.GetFPS(),
					triCount/benchFrames, flushCount/benchFrames)
				gm.quit = true
			}
		}
		flushTris()
		if hidden {
			rl.EndTextureMode()
		}
		rl.EndDrawing()
		if shot != "" && gm.frame == 10 && benchN == 0 {
			if hidden {
				img := rl.LoadImageFromTexture(shotRT.Texture)
				rl.ImageFlipVertical(img)
				rl.ExportImage(*img, shot)
				rl.UnloadImage(img)
			} else {
				rl.TakeScreenshot(shot)
			}
			break
		}
	}
	if shot == "" && !hidden {
		gm.save()
	}
	if os.Getenv("GARAGE_AUDIO_DEBUG") != "" && gm.snd != nil {
		println("audio buffers processed:", gm.snd.Processed, "frames:", gm.frame)
	}
	rl.CloseWindow()
}

// debugSetup — режим снимков экрана для отладки (GARAGE_SHOT=имя.png).
func debugSetup(gm *Game, mode string) {
	s := gm.st
	assemble := func(stop int) {
		n := 0
		for pass := 0; pass < 100; pass++ {
			for _, d := range Parts {
				if n >= stop {
					return
				}
				if !s.In(d.ID) && len(s.MissingReq(d.ID)) == 0 {
					s.Install(d.ID)
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
					n++
				}
			}
		}
	}
	look := func(x, y, z, tx, ty, tz float64) {
		gm.px, gm.pz, gm.eye = x, z, y
		dx, dy, dz := tx-x, ty-y, tz-z
		gm.yaw = math.Atan2(dx, -dz)
		gm.pitch = math.Atan2(dy, math.Hypot(dx, dz))
	}
	G := gm.world.G
	gm.help = os.Getenv("GARAGE_HELP") != "" // снимок экрана справки
	switch mode {
	case "muscle", "muscleback":
		for _, id := range []string{"turbo", "supercharger", "spoiler", "lip_f", "skirt_l", "skirt_r", "diffuser"} {
			s.P[id].Missing = false
		}
		assemble(999)
		s.Body, s.Metal = "muscle", true
		s.Color = [3]uint8{160, 18, 28}
		s.TwoTone, s.Color2 = true, [3]uint8{236, 236, 232}
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{2.6, 1.6, 4.6})
		if mode == "muscleback" {
			e = cp.ToWorld(V3{-2.6, 1.7, -4.8})
		}
		tg := cp.ToWorld(V3{0, 0.7, 0})
		if v := os.Getenv("GARAGE_CAM"); v != "" {
			var a, b V3
			fmt.Sscanf(v, "%f,%f,%f,%f,%f,%f", &a.X, &a.Y, &a.Z, &b.X, &b.Y, &b.Z)
			e, tg = cp.ToWorld(a), cp.ToWorld(b)
		}
		if os.Getenv("GARAGE_WHIRL") != "" {
			s.Remove("supercharger")
			s.P["whirlwind"].Missing = false
			s.Install("whirlwind")
		}
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "dragstrip":
		assemble(999)
		a := gm.world.DragA
		gm.car.X, gm.car.Z, gm.car.H = a.X-2, a.Z-2.6, math.Pi/2
		gm.startRace(RaceDrag, dragRivals[2])
		look(a.X-14, 3.2, a.Z+9, a.X+30, 0.5, a.Z-1)
	case "bikes":
		H := gm.world.House
		look(H.X+8, 2.2, H.Z-11, H.X+8, 0.3, H.Z-6)
	case "russia", "jungle", "beach", "savanna":
		s.Hour = 13
		kind := map[string]int{"russia": BiomeRussia, "jungle": BiomeJungle, "beach": BiomeBeach, "savanna": BiomeSavanna}[mode]
		for i, b := range gm.world.Biomes {
			if b.Kind != kind {
				continue
			}
			h := gm.world.Highways[i]
			dx, dz := h[1][0]-h[0][0], h[1][1]-h[0][1]
			l := math.Hypot(dx, dz)
			p := V3{b.C.X - dx/l*(b.R-30), 0, b.C.Z - dz/l*(b.R-30)}
			look(p.X-dx/l*12+3, 2.2, p.Z-dz/l*12, p.X+dx/l*60, 1.5, p.Z+dz/l*60)
		}
	case "junk", "bus":
		s.Hour = 13
		s.Started = true
		gm.junkTick()
		j := gm.world.Junkyards[0]
		if mode == "bus" {
			assemble(999)
			s.Body, s.TwoTone, s.Color2, s.Color = "bus", true, [3]uint8{60, 90, 150}, [3]uint8{226, 220, 200}
			s.TrunkOpen = 1
			rd := gm.world.Road[300]
			gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
			cp := gm.car.Pose()
			e := cp.ToWorld(V3{-2.6, 2.4, -5.2})
			tg := cp.ToWorld(V3{0, 1.0, -1.0})
			look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		} else {
			look(j.C.X-34, 6, j.C.Z+10, j.C.X, 0.5, j.C.Z)
		}
	case "v8stand", "v8car":
		assemble(999)
		s.Engine, s.Hour = "v8", 13
		if mode == "v8stand" {
			s.P["block"].In = false
			for _, id := range []string{"spark_wires", "distributor", "rocker_cover", "camshaft", "timing_chain", "timing_cover", "spark1", "spark2", "spark3", "spark4", "intake", "carburetor", "air_filter", "exhaust_mani", "cyl_head", "head_gasket"} {
				s.P[id].In = false
			}
			sp := gm.world.StandPose
			look(sp.P.X-1.1, 1.45, sp.P.Z-1.0, sp.P.X, 0.85, sp.P.Z)
		} else {
			s.HoodOpen = 1
			cp := gm.car.Pose()
			e := cp.ToWorld(V3{0.9, 1.75, 2.9})
			tg := cp.ToWorld(V3{0, 0.75, 1.25})
			look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		}
	case "wheelclose":
		assemble(999)
		s.Hour = 13
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{2.0, 0.7, 1.9})
		tg := cp.ToWorld(V3{0.73, 0.3, 1.25})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "look":
		// произвольный вид: GARAGE_LOOK="x,y,z,tx,ty,tz" в мировых координатах
		var a, b V3
		fmt.Sscanf(os.Getenv("GARAGE_LOOK"), "%f,%f,%f,%f,%f,%f", &a.X, &a.Y, &a.Z, &b.X, &b.Y, &b.Z)
		look(a.X, a.Y, a.Z, b.X, b.Y, b.Z)
	case "fronts":
		// все кузова в ряд мордой к камере (проверка, что ничего не висит в воздухе)
		assemble(999)
		s.Hour = 13
		type bm struct{ body, model string }
		list := []bm{{"sedan4", ""}, {"wagon", ""}, {"pickup", ""}, {"van", ""}, {"bus", ""}, {"muscle", ""}, {"hatch", "yugo"}, {"hatch5", "z101"}, {"sedan4", "passat"}, {"pickup", "n150"}, {"wagon", "pinewood"}, {"pickup", "condor"}}
		rd := gm.world.Road[300]
		base := V3{rd[0], 0, rd[1]}
		gm.car.X, gm.car.Z, gm.car.H = base.X-30, base.Z, 0
		gm.st.Market = nil
		for i, b := range list {
			cd := makeFullCar(b.body, [3]uint8{60, 110, 160})
			cd.Simple, cd.Model = false, b.model
			cd.CarX, cd.CarZ, cd.CarH = base.X+float64(i)*2.4, base.Z, math.Pi
			if b.model == "n150" {
				cd.Rust = 0.8
			}
			// GARAGE_STRIP="headlight_l,grille" — эти детали сняты
			for _, id := range strings.Split(os.Getenv("GARAGE_STRIP"), ",") {
				if ps := cd.P[id]; ps != nil {
					ps.In = false
				}
			}
			gm.st.Market = append(gm.st.Market, cd)
		}
		back := os.Getenv("GARAGE_BACK") != ""
		k := 0
		fmt.Sscanf(os.Getenv("GARAGE_PICK"), "%d", &k)
		c := gm.st.Market[k]
		cp := c.Pose()
		e := cp.ToWorld(V3{1.3, 0.85, 3.4})
		tg := cp.ToWorld(V3{0, 0.6, 1.6})
		if back {
			e, tg = cp.ToWorld(V3{1.3, 0.85, -3.6}), cp.ToWorld(V3{0, 0.6, -1.6})
		}
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "dirty", "dirtyback":
		assemble(999)
		s.Hour = 13
		s.Dent = [4]float64{0.9, 0.6, 0.75, 0.1}
		s.Grime = 0.8
		if v := os.Getenv("GARAGE_DENT"); v != "" {
			fmt.Sscanf(v, "%f,%f,%f,%f", &s.Dent[0], &s.Dent[1], &s.Dent[2], &s.Dent[3])
		}
		if v := os.Getenv("GARAGE_GRIME"); v != "" {
			fmt.Sscanf(v, "%f", &s.Grime)
		}
		if v := os.Getenv("GARAGE_BODY"); v != "" {
			s.Body = v
		}
		s.Model = os.Getenv("GARAGE_MODEL")
		if v := os.Getenv("GARAGE_RUST"); v != "" {
			fmt.Sscanf(v, "%f", &s.Rust)
		}
		s.TrunkOpen = float64(len(os.Getenv("GARAGE_TRUNK")))
		// GARAGE_FRESH="fender_fr,hood" — эти детали зачищены и покрашены (не ржавеют с кузовом)
		for _, id := range strings.Split(os.Getenv("GARAGE_FRESH"), ",") {
			if ps := s.P[id]; ps != nil {
				ps.Fresh, ps.Cond = true, 1
			}
		}
		if v := os.Getenv("GARAGE_COLOR"); v != "" {
			fmt.Sscanf(v, "%d,%d,%d", &s.Color[0], &s.Color[1], &s.Color[2])
		}
		cp := gm.car.Pose()
		// GARAGE_DROP="headlight_l,grille,fender_fl" — сняты и лежат на полу перед машиной
		for i, id := range strings.Split(os.Getenv("GARAGE_DROP"), ",") {
			if PartByID[id] == nil {
				continue
			}
			s.Remove(id)
			sz := itemSize(id)
			s.Items[id] = &Item{P: cp.ToWorld(V3{-1.2 + float64(i)*0.9, sz.Y / 2, 3.1}), Yaw: cp.A} // лицом вперёд машины
		}
		e := cp.ToWorld(V3{3.0, 1.5, 4.2})
		if mode == "dirtyback" {
			e = cp.ToWorld(V3{3.2, 1.4, -4.4})
		}
		tg := cp.ToWorld(V3{0, 0.6, 0})
		if v := os.Getenv("GARAGE_CAM"); v != "" {
			var a, b V3
			fmt.Sscanf(v, "%f,%f,%f,%f,%f,%f", &a.X, &a.Y, &a.Z, &b.X, &b.Y, &b.Z)
			e, tg = cp.ToWorld(a), cp.ToWorld(b)
		}
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "bodysand":
		// зачистка кузова болгаркой: GARAGE_ZONE — сторона (наполовину зачищена), GARAGE_BARE —
		// стороны целиком металл, GARAGE_FRESHZ — покрашены после зачистки, GARAGE_PARTSAND —
		// деталь на машине наполовину (fender_fl, hood)
		assemble(999)
		s.Hour = 13
		s.Rust = 0.8
		if v := os.Getenv("GARAGE_BODY"); v != "" {
			s.Body = v
		}
		s.Model = os.Getenv("GARAGE_MODEL")
		s.Hand, s.Disc = "grinder", 1
		half := func(key string) {
			sf, ok := surfFor(&s.CarData, key)
			if !ok {
				return
			}
			z := s.zone(key)
			z.Sand = make([]byte, sf.nx*sf.ny)
			for j := 0; j < sf.ny; j++ {
				for i := 0; i < sf.nx; i++ {
					if u, v := sf.cellAt(i, j); sf.metal(u, v) && (u < 0.45 || (u < 0.6 && v < 0.5)) {
						z.Sand[j*sf.nx+i] = 1
					}
				}
			}
		}
		zone := os.Getenv("GARAGE_ZONE")
		if zone == "" {
			zone = "left"
		}
		half(zone)
		if v := os.Getenv("GARAGE_PARTSAND"); v != "" {
			half(v)
		}
		for _, k := range strings.Split(os.Getenv("GARAGE_BARE"), ",") {
			if k != "" {
				s.zone(k).Bare = true
			}
		}
		for _, k := range strings.Split(os.Getenv("GARAGE_FRESHZ"), ",") {
			if k != "" {
				s.zone(k).Fresh = true
			}
		}
		cp := gm.car.Pose()
		e, tg := V3{2.0, 1.45, -0.2}, V3{0.81, 0.55, -0.5}
		if v := os.Getenv("GARAGE_CAM"); v != "" {
			fmt.Sscanf(v, "%f,%f,%f,%f,%f,%f", &e.X, &e.Y, &e.Z, &tg.X, &tg.Y, &tg.Z)
		}
		e, tg = cp.ToWorld(e), cp.ToWorld(tg)
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		debugLMB = true
		gm.target = gm.raycast() // заслоняет ли кузов деталь (бампер)
		if h, ok := gm.carSandHit(); ok && h.block == "" && !h.wood {
			gm.sandAim, gm.sandShow = &h, 1.5
			fw := workFrame{C: h.p, R: dirTo(h.pose, h.s.f.R), U: dirTo(h.pose, h.s.f.U), N: dirTo(h.pose, h.s.f.N)}
			for i := 0; i < 12; i++ {
				gm.bodySparks = emitSparksF(gm.bodySparks, h.p, fw, 0.03, true)
				gm.bodySparks = tickSparks(gm.bodySparks, 0.03)
			}
			gm.grinderRPM = 1
		} else if ok {
			gm.sandAim = &h
		}
	case "wagon":
		assemble(999)
		s.Body, s.Hour = "wagon", 13
		s.DoorRL, s.TrunkOpen = 0.6, float64(len(os.Getenv("GARAGE_TRUNK")))
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{3.4, 1.8, -4.2})
		tg := cp.ToWorld(V3{0, 0.8, -0.8})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "sedan4":
		assemble(999)
		s.Body, s.Hour = "sedan4", 13
		s.DoorRL, s.DoorL = 0.8, 0.3
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{3.6, 1.7, -0.6})
		tg := cp.ToWorld(V3{0, 0.7, -0.3})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "logo":
		gm.menu = menuDifficulty
	case "wheelview":
		assemble(999)
		s.Hour = 13
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		gm.inCar, gm.lookYaw, gm.lookP = true, 0, -0.32
		gm.car.Steer = 0.35
	case "wbar":
		for _, id := range []string{"slick_rl", "slick_rr", "wbar_frame", "wbar_wheel_l", "wbar_wheel_r", "spoiler"} {
			s.P[id].Missing = false
		}
		assemble(999)
		s.Hour = 13
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{-2.8, 1.4, -5.0})
		tg := cp.ToWorld(V3{0, 0.4, -1.8})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "ramp":
		assemble(999)
		s.Hour = 13
		r := gm.world.Ramps[len(gm.world.Ramps)-1]
		f := V3{math.Sin(r.H), 0, -math.Cos(r.H)}
		p := V3{r.X, 0, r.Z}.Add(f.Mul(r.L/2 + 4))
		gm.car.X, gm.car.Z, gm.car.H = p.X, p.Z, r.H
		gm.car.Y, gm.car.Pitch = r.Top+0.6, 0.15
		side := V3{-f.Z, 0, f.X}
		e := V3{r.X, 0, r.Z}.Add(side.Mul(12)).Add(V3{0, 3, 0})
		look(e.X, e.Y, e.Z, r.X+f.X*2, 1.2, r.Z+f.Z*2)
	case "night", "sunset":
		s.Hour = 23
		if mode == "sunset" {
			s.Hour = 19.6
		}
		look(G.X+30, 6, G.Z-60, G.X+120, 4, G.Z-250)
	case "desert":
		look(G.X+30, 6, G.Z-60, G.X+120, 4, G.Z-250)
	case "built":
		assemble(999)
		for _, d := range Parts {
			if d.ID == "hood" {
				s.Remove("hood")
				s.Items["hood"] = &Item{P: V3{G.X - 3.5, 0.02, G.Z + 3}}
			}
		}
		look(G.X+1.2, 1.9, G.Z+3.6, G.X-1.0, 0.5, G.Z+1.4)
	case "engine":
		assemble(20)
		look(G.X+1.2, 1.5, G.Z+0.2, G.X+2.6, 0.9, G.Z+1.3)
	case "drive":
		assemble(999)
		rd := gm.world.Road[200]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 2.6
		gm.inCar = true
		gm.car.Running, gm.car.RPM, gm.car.Ignition = true, 2600, true
		gm.lookP = -0.1
		if n, err := strconv.Atoi(os.Getenv("GARAGE_TP")); err == nil && n == 1 {
			gm.thirdPerson = true
		}
	case "house":
		H := gm.world.House
		look(H.X-1.5, 1.68, H.Z-3.0, H.X+2.5, 0.8, H.Z+2.0)
	case "kitchen":
		H := gm.world.House
		look(H.X-0.5, 1.68, H.Z+0.5, H.X-3.6, 1.0, H.Z-3.1)
	case "outside":
		H := gm.world.House
		look(G.X+2, 1.68, G.Z-14, H.X, 1.5, H.Z)
	case "gearbox":
		for pass := 0; pass < 40; pass++ {
			for _, d := range Parts {
				if d.View == ViewEngine && !s.In(d.ID) && len(s.MissingReq(d.ID)) == 0 && d.ID != "starter" {
					s.Install(d.ID)
					if d.ID != "gearbox" {
						for i := range s.P[d.ID].Bolts {
							s.P[d.ID].Bolts[i] = d.Turns()
						}
					}
				}
			}
		}
		s.P["gearbox"].Bolts[0] = 8
		s.P["gearbox"].Bolts[2] = 3
		sp := gm.standPose()
		gb := sp.ToWorld(V3{0, -0.07, -0.45})
		look(sp.P.X+1.3, 1.35, sp.P.Z-1.0, gb.X, gb.Y, gb.Z)
	case "people":
		NG := gm.world.NG
		gm.neighbor.X, gm.neighbor.Z, gm.neighbor.H, gm.neighbor.Walk = NG.X+0.6, NG.Z-7, 2.6, 0.9
		gm.granny.X, gm.granny.Z, gm.granny.H, gm.granny.Carry, gm.granny.Walk = NG.X-0.9, NG.Z-7.4, 2.9, true, 2.2
		look(NG.X+0.1, 1.55, NG.Z-10.2, NG.X, 1.0, NG.Z-7.2)
	case "peds":
		// пешеходы на тротуаре: первый и ещё трое рядом с ним
		gm.peds = newPeds(gm.world)
		p0 := gm.peds[0]
		for i, p := range gm.peds[1:4] {
			p.Street, p.Side, p.Dir = p0.Street, p0.Side, float64(1-2*(i%2))
			p.T = p0.T + float64(i+1)*0.012
			p.place(gm.world)
		}
		if len(gm.peds) > 4 {
			gm.peds[4].Street, gm.peds[4].T, gm.peds[4].Side, gm.peds[4].Down = p0.Street, p0.T-0.01, p0.Side, 5
			gm.peds[4].place(gm.world)
		}
		f := V3{math.Sin(p0.H), 0, -math.Cos(p0.H)}
		look(p0.X+f.X*4.5+f.Z*2.5, 1.6, p0.Z+f.Z*4.5-f.X*2.5, p0.X+f.X*1.5, 1.0, p0.Z+f.Z*1.5)
	case "steer":
		assemble(999)
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		gm.car.Steer, gm.car.delta = 1, 0.6
		gm.inCar, gm.thirdPerson, gm.lookYaw = true, true, 2.5
	case "drunk":
		dr := gm.drunk
		dr.Walk = 1.1
		look(dr.X-2.2, 1.6, dr.Z+0.4, dr.X, 1.1, dr.Z)
		gm.punchT = 0.15
	case "cabin":
		assemble(999)
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		gm.inCar, gm.lookYaw, gm.lookP = true, -1.0, -0.2
		s.DoorL = 0.45
		gm.carTarget = "door_l"
	case "trunkitems":
		assemble(999)
		s.TrunkOpen = 1
		s.Items["can_oil"] = &Item{P: V3{-0.3, trunkFloorY + canSize.Y/2, -1.6}, Car: true}
		s.Items["potato_99"] = &Item{P: V3{0.2, trunkFloorY + potatoSize.Y/2, -1.5}, Car: true}
		s.Items["piston1"] = &Item{P: V3{0.35, 0.63 + 0.06, -1.75}, Car: true}
		delete(s.Items, "piston1")
		s.Items["oil_filter"] = &Item{P: V3{0.4, trunkFloorY + 0.05, -1.75}, Car: true}
		s.Items["rope_2"] = &Item{P: V3{-0.15, trunkFloorY + 0.05, -1.6}, Car: true}
		s.Items["rope_3"] = &Item{P: V3{-0.6, trunkFloorY + 0.05, -1.6}, Car: true}
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{0.2, 1.8, -3.0})
		tg := cp.ToWorld(V3{0, 0.6, -1.5})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "wreck":
		assemble(999)
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		s.Dent = [4]float64{0.9, 0.3, 0.5, 0}
		gm.dropNearCar(s.DetachTree("fender_fr"))
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{-3.5, 2.0, 5.0})
		tg := cp.ToWorld(V3{0, 0.5, 1.2})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "trafficview":
		for i := 0; i < 600; i++ {
			gm.trafficTick(1.0 / 60)
		}
		tc := gm.traffic[0]
		f := V3{math.Sin(tc.CD.CarH), 0, -math.Cos(tc.CD.CarH)}
		e := V3{tc.CD.CarX + f.X*14 + 6, 2.5, tc.CD.CarZ + f.Z*14}
		look(e.X, e.Y, e.Z, tc.CD.CarX, 0.8, tc.CD.CarZ)
	case "police":
		// полицейская машина с мигалкой у участка
		gm.cops = newCops(gm.world)
		s.Hour = 13
		if v := os.Getenv("GARAGE_HOUR"); v != "" {
			fmt.Sscanf(v, "%f", &s.Hour)
		}
		c := gm.cops[len(gm.cops)-1]
		c.Mode = copChase
		c.sync()
		cp := c.CD.Pose()
		e := cp.ToWorld(V3{3.2, 1.8, 4.4})
		tg := cp.ToWorld(V3{0, 0.8, 0})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "chase":
		// погоня: игрок в машине, сзади полиция с мигалкой
		assemble(999)
		s.Hour = 13
		gm.cops = newCops(gm.world)
		c := gm.cops[0]
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		cp := gm.car.Pose()
		bp := cp.ToWorld(V3{0.4, 0, -9})
		c.X, c.Z, c.H, c.Mode = bp.X, bp.Z, gm.car.H, copChase
		c.sync()
		gm.wanted, gm.wantFine, gm.wantWhy = 2, 230, []string{"превышение скорости (124 км/ч при 110)", "ДТП"}
		gm.inCar, gm.thirdPerson, gm.lookYaw = true, true, math.Pi
		gm.stopT = 1.2
	case "sinkin", "sink":
		// машина тонет в Саве у берега
		assemble(999)
		s.Hour = 13
		r := gm.world.Rivers[0]
		a, b := r.Pts[len(r.Pts)-2], r.Pts[len(r.Pts)-1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dz)
		m := V3{(a[0] + b[0]) / 2, 0, (a[1] + b[1]) / 2}
		nx, nz := -dz/l, dx/l
		p := m.Add(V3{nx * (r.HW - 6), 0, nz * (r.HW - 6)})
		gm.car.X, gm.car.Z, gm.car.H = p.X, p.Z, math.Atan2(nx, -nz)
		gm.wet.In, gm.wet.Fill = true, 0.45
		gm.wet.Depth = gm.world.waterBedAt(p.X, p.Z)
		gm.car.Y = math.Max(-gm.wet.Depth, -0.42-1.1*gm.wet.Fill)
		gm.car.Pitch = -0.08
		e := m.Add(V3{nx * (r.HW + 9), 2.2, nz * (r.HW + 9)}).Add(V3{dx / l * 6, 0, dz / l * 6})
		look(e.X, e.Y, e.Z, p.X, -0.2, p.Z)
		if mode == "sinkin" {
			// изнутри: вода выше головы, воздух кончается
			gm.wet.Fill = 0.85
			gm.car.Y = -1.9
			gm.wet.Breath = 4
			gm.inCar, gm.lookP = true, 0.1
		}
	case "town":
		sc := gm.world.StationC
		look(sc.X+4, 2.0, sc.Z+22, sc.X+10, 2.5, sc.Z)
	case "depotview":
		d := gm.world.Depot
		look(d.X+12, 3, d.Z-10, d.X-2, 1.5, d.Z+2)
	case "suspension":
		assemble(999)
		s.Hour = 13
		s.Remove("wheel_fl")
		s.Remove("fender_fl")
		s.Remove("hood")
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{2.0, 1.3, 2.2})
		tg := cp.ToWorld(V3{0.6, 0.35, 1.25})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "van", "tow":
		assemble(999)
		gm.giveVan()
		vi := len(s.Owned) - 1
		gm.swapProject(vi)
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		s.TrunkOpen = 1
		cp := gm.car.Pose()
		if mode == "tow" {
			s.TrunkOpen = 0
			us := s.Owned[vi]
			back := cp.ToWorld(V3{0, 0, -8.6})
			us.CarX, us.CarZ, us.CarH = back.X, back.Z, gm.car.H+0.2
			us.Towed = true
			us.Dent = [4]float64{0.8, 0, 0.4, 0}
			e := cp.ToWorld(V3{7, 3.5, -4})
			tg := cp.ToWorld(V3{0, 0.6, -4.5})
			look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		} else {
			e := cp.ToWorld(V3{-2.5, 2.1, -5.2})
			tg := cp.ToWorld(V3{0, 0.9, -1.2})
			look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
		}
	case "ropeaim":
		G := gm.world.G
		s.Items["rope"] = &Item{P: V3{G.X + 1.5, ropeSize.Y / 2, G.Z - 3}}
		look(G.X+1.5, 1.6, G.Z-4.3, G.X+1.5, 0.05, G.Z-3)
	case "workshopmenu", "storemenu2":
		assemble(999)
		s.Dent[0] = 1
		if mode == "workshopmenu" {
			gm.openMenu("Мастерская «Гаечный ключ» — мастер Михалыч", "Работы выполняются над текущей машиной: "+s.Name, gm.workshopItems)
		} else {
			gm.openMenu("Автозапчасти для любых машин", "Новые детали привезут в гараж к воротам.", gm.storeItems)
		}
	case "storemenu":
		gm.openMenu("Автозапчасти для любых машин", "Новые детали привезут в гараж к воротам.", gm.storeItems)
		gm.lm.Sel = 30
		gm.lm.keepVisible()
	case "menu":
		gm.menu = menuDifficulty
	case "exam":
		gm.menu, gm.examOrder = menuExam, []int{3, 1, 2, 0, 4}
	case "neighbors":
		gm.neighbor.X, gm.neighbor.Z = gm.world.NG.X+1, gm.world.NG.Z-6
		gm.granny.X, gm.granny.Z, gm.granny.Carry, gm.granny.Walk = gm.world.NG.X-2, gm.world.NG.Z-7.5, true, 1
		gm.granny.H = 0.6
		gm.dropPotatoes(3)
		NG := gm.world.NG
		look(NG.X+9, 1.7, NG.Z-15, NG.X-6, 1.0, NG.Z)
	case "market":
		if os.Getenv("GARAGE_CONDOR") != "" {
			s.CondorSeen = false
			gm.ensureCondor()
			for _, c := range s.Market {
				if !isUte(c) {
					continue
				}
				if os.Getenv("GARAGE_RUST") != "" {
					c.Rust = 0.8
				}
				cp := c.Pose()
				e := cp.ToWorld(V3{2.8, 1.5, 4.2})
				if os.Getenv("GARAGE_BACK") != "" {
					e = cp.ToWorld(V3{-2.6, 1.9, -4.4})
				}
				tg := cp.ToWorld(V3{0, 0.75, 0})
				look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
			}
			break
		}
		if os.Getenv("GARAGE_N150") != "" {
			s.N150Seen = false
			gm.ensureN150()
			c := s.Market[len(s.Market)-1]
			cp := c.Pose()
			e := cp.ToWorld(V3{2.8, 1.5, 4.0})
			tg := cp.ToWorld(V3{0, 0.7, 0})
			look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
			break
		}
		M := gm.world.MarketC
		look(M.X-18, 2.2, M.Z-12, M.X+2, 0.6, M.Z)
	case "moped":
		ms := gm.world.MopedSpawn
		look(ms[0]+2.5, 1.6, ms[1]-2.0, ms[0], 0.5, ms[1])
	case "open":
		assemble(999)
		s.HoodOpen, s.TrunkOpen, s.DoorL, s.DoorR = 1, 1, 1, 0.6
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{3.2, 2.2, 3.6})
		tg := cp.ToWorld(V3{0, 0.7, 0})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "trunk":
		assemble(999)
		s.TrunkOpen = 1
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{0.2, 1.8, -3.0})
		tg := cp.ToWorld(V3{0, 0.4, -1.4})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "flip":
		assemble(5)
		s.StandRoll = math.Pi * 0.75
		s.Install("oil_pan")
		delete(s.Items, "oil_pan")
		sp := gm.standPose()
		b := sp.ToWorld(PartByID["oil_pan"].BoltList()[0].P)
		look(sp.P.X+1.0, 1.5, sp.P.Z+0.7, b.X, b.Y, b.Z)
	case "crank":
		assemble(1)
		sp := gm.standPose()
		look(sp.P.X+0.9, 1.25, sp.P.Z+0.9, sp.P.X, 0.75, sp.P.Z)
	case "seat":
		assemble(999)
		s.Remove("hood")
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{1.6, 1.7, -0.4})
		tgt := cp.ToWorld(V3{0.1, 0.7, -0.3})
		look(e.X, e.Y, e.Z, tgt.X, tgt.Y, tgt.Z)
	case "rack":
		look(G.X+2.3, 1.6, G.Z-3.7, G.X+2.4, 1.3, G.Z-5.5)
	case "vise_sheet", "vise_mark", "vise_part", "stand_sand":
		// работа у тисков: лист с контуром крыла и пропилом / маркер / зачистка детали;
		// stand_sand — зачистка блока на стенде (GARAGE_ROLL=90 — повёрнут)
		gm.px, gm.pz = G.X+3.1, G.Z-4.0
		switch mode {
		case "stand_sand":
			s.Hour = 13
			bp := s.P["block"]
			bp.In, bp.Missing, bp.Bare, bp.Cond = false, false, false, 0.25
			var deg float64
			fmt.Sscanf(os.Getenv("GARAGE_ROLL"), "%g", &deg)
			s.StandRoll = deg * math.Pi / 180
			sp := gm.world.StandPose.P
			gm.px, gm.pz = sp.X-1.2, sp.Z
			s.Hand, s.Disc = "grinder", 1
			gm.benchBlock = true
		case "vise_sheet", "vise_mark":
			s.Vise = "sheet"
			s.Fab = &FabJob{Kind: "c_spoiler", Outline: demoWing()}
			s.Hand, s.Disc = "grinder", 0
			if mode == "vise_mark" {
				s.Hand, s.Fab.Outline = "marker", nil
			}
		default:
			s.Rust = 0.8
			id := "oil_pan"
			if v := os.Getenv("GARAGE_VPART"); v != "" && PartByID[v] != nil {
				id = v // какую деталь зажать (GARAGE_VPART=fender_fl)
			}
			if os.Getenv("GARAGE_MODEL") == "n150" {
				s.Model, s.Body = "n150", "pickup"
			}
			if s.In(id) {
				s.Remove(id)
			}
			delete(s.Items, id)
			s.P[id].Cond = 0.25
			s.Vise = id
			s.Hand, s.Disc = "grinder", 1
		}
		gm.startBench()
		if b := gm.bench; b != nil {
			var p V3
			switch mode {
			case "vise_sheet":
				path := closedPath(s.Fab.Outline)
				s.Fab.Cut = pathLen(path) * 0.45
				q := pathAt(path, s.Fab.Cut)
				p = gm.sheetPoint(q[0], q[1])
			case "vise_mark":
				w := demoWing()
				b.stroke = append(b.stroke, w[:24]...)
				b.drawing = true
				p = gm.sheetPoint(w[23][0], w[23][1])
			default:
				for i := range b.sand {
					if i%b.nx < b.nx/2 {
						b.sand[i] = true
					}
				}
				f := gm.benchFrame()
				p = f.at(0, 0, f.Sz.Z/2)
			}
			sc := rl.GetWorldToScreen(rv(p), gm.camera())
			debugCursor = &[2]float64{float64(sc.X), float64(sc.Y)}
			debugLMB = mode != "vise_mark"
			// снимок делается без кадров игры — инструмент и искры ставим сразу
			b.toolP, b.toolOK, b.rpm = p, true, b2f(debugLMB)
			for i := 0; i < 12 && debugLMB; i++ {
				if mode == "vise_sheet" {
					b.sparks = emitSparks(b.sparks, p, 0.03, false)
				} else {
					b.sparks = emitSparksF(b.sparks, p, gm.benchFrame(), 0.03, true)
				}
				b.sparks = tickSparks(b.sparks, 0.03)
			}
		}
	case "hands_empty", "hands_grinder", "hands_wrench", "hands_marker", "hands_part", "hands_screw":
		look(G.X+2.0, 1.68, G.Z-3.6, G.X+2.0, 1.0, G.Z-5.3)
		switch mode {
		case "hands_grinder":
			s.Hand = "grinder"
			debugLMB = true
		case "hands_wrench":
			gm.tool = 6
		case "hands_screw":
			gm.tool = 9
		case "hands_marker":
			s.Hand = "marker"
		case "hands_part":
			gm.held = "alternator"
			delete(s.Items, "alternator")
		}
	case "custom", "customfront":
		// своя деталь из листа на машине
		assemble(999)
		s.Custom = map[string][][2]float64{"c_spoiler": demoWing(), "c_lip": demoLip(), "c_flaps": demoFlap(), "c_badge": demoBadge()}
		for _, id := range []string{"spoiler", "lip_f"} {
			if s.In(id) {
				s.Remove(id)
			}
		}
		for _, id := range []string{"c_spoiler", "c_lip", "c_flaps", "c_badge"} {
			ps := s.P[id]
			ps.Missing = false
			s.Install(id)
			for i := range ps.Bolts {
				ps.Bolts[i] = PartByID[id].Turns()
			}
			ps.Bare = os.Getenv("GARAGE_BARE") != ""
		}
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{-1.7, 1.45, -3.4})
		if mode == "customfront" {
			e = cp.ToWorld(V3{1.4, 0.9, 3.4})
		}
		tg := cp.ToWorld(V3{0, 0.6, 0})
		gm.inCar = false
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "netview":
		// сетевая игра: рядом друг с ником (и разработчик Mike228 с болгаркой)
		gm.net = &Net{host: true}
		gm.net.peers = []*peer{
			{name: devName, id: 1, pose: netPose{X: G.X + 1.2, Z: G.Z - 8.5, Yaw: math.Pi * 0.9, Hand: "grinder"}},
			{name: "Friend", id: 2, pose: netPose{X: G.X - 1.4, Z: G.Z - 9.5, Yaw: math.Pi * 1.1, Held: "alternator"}},
		}
		look(G.X+0.2, 1.68, G.Z-14, G.X, 1.2, G.Z-8.5)
	case "swim", "underwater", "wade":
		// плавание: в реке вплавь, под водой, по грудь
		var p V3
		for _, r := range gm.world.Rivers {
			for j := 0; j+1 < len(r.Pts) && p == (V3{}); j++ {
				x, z := (r.Pts[j][0]+r.Pts[j+1][0])/2, (r.Pts[j][1]+r.Pts[j+1][1])/2
				if math.Hypot(x, z) < 900 && gm.world.waterBedAt(x, z) > 2.5 && !gm.world.onBridgeSpan(x, z) {
					p = V3{x, 0, z}
					dir := nrm(V3{r.Pts[j+1][0] - r.Pts[j][0], 0, r.Pts[j+1][1] - r.Pts[j][1]})
					gm.yaw = math.Atan2(dir.X, -dir.Z) + 0.5
				}
			}
		}
		if mode == "wade" {
			x, z := gm.world.nearestDry(p.X, p.Z)
			d := nrm(V3{p.X - x, 0, p.Z - z})
			p = V3{x + d.X*3.5, 0, z + d.Z*3.5}
			gm.yaw = math.Atan2(d.X, -d.Z)
		}
		gm.px, gm.pz = p.X, p.Z
		sw := &gm.swim
		sw.Depth = gm.world.waterBedAt(p.X, p.Z)
		sw.On = sw.Depth >= wadeMax
		sw.Phase, sw.Breath = 0.5, swimBreathCap()
		sw.Off = swimEye - gm.eye
		gm.pitch = -0.05
		if mode == "underwater" {
			sw.Dive = 1.2
			sw.Off -= sw.Dive
			sw.Breath = 9
			gm.pitch = -0.2
		}
		if !sw.On {
			sw.Off = -sw.Depth
		}
	case "register":
		// регистрация: попытка взять ник разработчика
		if gm.accounts == nil {
			gm.accounts = loadAccounts()
		}
		gm.menu = menuRegister
		gm.regInput = "Mac 228"
		gm.regMsg = gm.registerName(gm.regInput)
	case "ach":
		// выскочившие достижения в углу и список на компьютере
		if gm.accounts == nil {
			gm.accounts = loadAccounts()
		}
		gm.achPops = []achPop{{achByID("thief"), 5}, {achByID("door"), 5.5}}
		gm.useJobFixture("computer")
	case "doors":
		// закрытые ворота гаража и дверь дома — снаружи
		for _, id := range []string{"door_garage", "door_house"} {
			if d := gm.world.door(id); d != nil {
				d.Closed, d.Shut = true, 1
			}
		}
		look(G.X+6, 1.8, G.Z-14, G.X-1, 1.2, G.Z-5)
	case "frost":
		// зима: машина на улице в снегу и инее, за ней — колеи
		assemble(999)
		rd := gm.world.Road[300]
		gm.car.X, gm.car.Z, gm.car.H = rd[0], rd[1], 0.4
		s.Frost = 1
		snowNow = 1
		dir := V3{math.Sin(0.4), 0, -math.Cos(0.4)}
		for k := 1; k < 40; k++ {
			gm.car.X -= dir.X * 0.5
			gm.car.Z -= dir.Z * 0.5
			cp := gm.car.Pose()
			for _, x := range []float64{0.73, -0.73} {
				for _, z := range []float64{1.25, -1.2} {
					p := cp.ToWorld(V3{x, 0, z})
					p.Y = 0
					gm.ruts = append(gm.ruts, rut{p, dir})
				}
			}
		}
		gm.car.X, gm.car.Z = rd[0], rd[1]
		cp := gm.car.Pose()
		e := cp.ToWorld(V3{-3.2, 2.0, -7})
		tg := cp.ToWorld(V3{0, 0.6, -1})
		look(e.X, e.Y, e.Z, tg.X, tg.Y, tg.Z)
	case "riverwreck", "riverwreckcop", "riverwrecktrunk", "riverwreckup", "woody", "woodyrust", "rodhand", "carpitem", "accmenu", "selfbribe", "addacc":
		debugRiver(gm, mode, look)
	case "sunkup", "sunkold", "sunkfresh", "plunge", "spongewash", "bucket", "signup", "signheld", "signground":
		debugSunk(gm, mode, look)
	case "canyon", "canyonfloor", "canyonmouth", "canyonfar", "canyoncar", "canyontop":
		assemble(999)
		debugCanyon(gm, mode)
	case "fica", "ficaback", "ficaopen", "ficaside", "ficaunder", "ficafront":
		assemble(999)
		debugFica(gm, mode, look)
	case "pause":
		gm.paused = true
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
	case "netlist", "netempty", "netnew", "nethost", "netguest", "netaddr":
		// экран серверов (без сети: найденные серверы — выдуманные); netnew — название нового
		// сервера, nethost — свой сервер работает, netguest — в гостях, netaddr — ввод адреса
		if l := os.Getenv("GARAGE_LANG"); l != "" {
			setLang(l)
		}
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
		gm.openServers()
		gm.lan = &lanBrowser{found: map[string]*lanServer{}, started: time.Now().Add(-10 * time.Second), done: make(chan struct{})}
		if mode != "netempty" {
			for i, ad := range []lanAd{
				{ID: "a", Ver: netVersion, Name: "Гараж с папой", Host: devName, World: "Мир с папой", Port: netPort},
				{ID: "b", Ver: netVersion, Name: "Папин сервер", Host: "Papa", World: "Мой первый мир", Port: netPort, Guests: 1},
				{ID: "c", Ver: netVersion + 1, Name: "Сервер Vasya", Host: "Vasya", World: "Мир 2", Port: netPort},
			} {
				gm.lan.found[ad.ID] = &lanServer{lanAd: ad, Addr: fmt.Sprintf("192.168.0.%d:%d", 10+i, netPort), Local: i == 0, Seen: time.Now()}
			}
		}
		gm.refreshServers()
		switch mode {
		case "netnew":
			gm.askNewServer()
		case "netaddr":
			gm.askServerAddr()
		case "nethost":
			gm.lanStop()
			if err := gm.netStartHost(0); err == nil {
				gm.net.srvName = "Гараж с папой"
				gm.net.peers = append(gm.net.peers, &peer{name: "Papa"})
			}
		case "netguest":
			gm.lanStop()
			gm.net = &Net{in: make(chan netIn, 1), done: make(chan struct{}), addr: "192.168.0.11:28228", srvName: "Папин сервер", srvHost: "Papa", gotFull: true}
		}
	case "netchat", "netchatlog", "netchatcar":
		// чат в сетевой игре (без сети: гость у выдуманного сервера); netchat — пишешь,
		// netchatlog — свежие сообщения при закрытом чате, netchatcar — пишешь из машины
		if l := os.Getenv("GARAGE_LANG"); l != "" {
			setLang(l)
		}
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
		if mode == "netchatcar" {
			gm.inCar = true
		}
		gm.st.Account = devName
		gm.net = &Net{in: make(chan netIn, 1), done: make(chan struct{}), addr: "192.168.0.11:28228", srvName: "Папин сервер", srvHost: "Papa", gotFull: true}
		for _, l := range []chatLine{
			{Name: "Papa", Text: "Привет! Я у гаража"},
			{Name: devName, Text: "Иду, неси ключ на 13", Mine: true},
			{Name: "Papa", Text: "Какой ещё ключ? Тут целая коробка ключей, и вообще почему машина стоит без колёс, ты что с ней делал всю неделю?"},
			{Name: "Vasya", Text: "я тоже тут, жду у заправки"},
		} {
			gm.chat = append(gm.chat, l)
		}
		if mode != "netchatlog" {
			gm.chatOn, gm.chatInput = true, "сейчас приду, грею мотор"
		}
	case "netpass", "netpasshost":
		// пассажир: netpass — гость на пассажирском месте (хозяин за рулём), netpasshost —
		// хозяин за рулём смотрит на гостя рядом
		if l := os.Getenv("GARAGE_LANG"); l != "" {
			setLang(l)
		}
		assemble(999)
		host := mode == "netpasshost"
		gm.net = &Net{host: host, in: make(chan netIn, 1), done: make(chan struct{}), addr: "192.168.0.11:28228", srvName: "Гараж с папой", srvHost: devName, gotFull: true}
		pr := &peer{name: devName, id: 1, pose: netPose{InCar: true}}
		if host {
			pr = &peer{name: "Papa", id: 1, pose: netPose{Pass: true}}
			gm.inCar, gm.lookYaw, gm.lookP = true, 1.15, -0.2
		} else {
			gm.passenger, gm.lookYaw, gm.lookP = true, -0.95, -0.2
		}
		gm.net.peers = append(gm.net.peers, pr)
	case "worlds", "worldsdel", "worldsnew", "worldsstart":
		// экран миров (без файлов: список выдуманный); worldsstart — как при запуске;
		// GARAGE_LANG=ru — по-русски
		if l := os.Getenv("GARAGE_LANG"); l != "" {
			setLang(l)
		}
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
		now := time.Now()
		u := &gm.worldsUI
		u.list = []worldInfo{
			{Path: saveFile, Name: worldTitle(""), Started: true, Money: 143070799, Day: 52, Diff: 1, Account: devName, Played: now},
			{Path: "b", Name: "Папин мир", Started: true, Money: 1850, Day: 3, Diff: 0, Account: "Papa", Played: now.Add(-26 * time.Hour)},
			{Path: "c", Name: "Мир 3", Account: devName, Played: now.Add(-50 * time.Hour), Busy: true},
			{Path: "d", Name: "Сложный, без машины", Started: true, Money: 90, Day: 11, Diff: 2, Account: devName, Played: now.Add(-300 * time.Hour)},
			{Path: "e", Name: "Пятый", Started: true, Money: 400, Day: 0, Diff: 1, Account: devName, Played: now.Add(-400 * time.Hour)},
			{Path: "f", Name: "Шестой", Started: true, Money: 400, Day: 1, Diff: 1, Account: devName, Played: now.Add(-500 * time.Hour)},
		}
		u.fromPause = mode != "worldsstart"
		u.notEntered = mode == "worldsstart"
		gm.menu = menuWorlds
		switch mode {
		case "worldsdel":
			w := u.list[1]
			u.del, u.delAt = &w, now
		case "worldsnew":
			gm.askNewWorld()
		}
	default:
		look(G.X+3.0, 1.68, G.Z-4.0, G.X-1.0, 0.6, G.Z+1.5)
	}
	// GARAGE_GLASS="ws:0.5,rear:0.1,dl:-1" — состояние стёкол (-1 — стекла нет); GARAGE_HELD —
	// деталь в руках (снята с машины)
	for _, kv := range strings.Split(os.Getenv("GARAGE_GLASS"), ",") {
		if i := strings.Index(kv, ":"); i > 0 {
			id, v := "glass_"+kv[:i], 0.0
			fmt.Sscanf(kv[i+1:], "%g", &v)
			if ps := s.P[id]; ps != nil {
				if v < 0 {
					s.Remove(id)
				} else {
					ps.In, ps.Missing, ps.Cond = true, false, v
				}
			}
		}
	}
	if v := os.Getenv("GARAGE_HELD"); v != "" && PartByID[v] != nil {
		s.Remove(v)
		delete(s.Items, v)
		gm.held = v
	}
}
