package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"time"
)

// Отладка звука без звуковой карты: GARAGE_HIDDEN=1 GARAGE_AUDIOREC=файл.wav — игра сама
// проезжает сценарий (холостые, разгон с переключениями, торможение, погоня с сиреной,
// съезд в реку), звук пишется в файл и проверяется: провалы, щелчки, удары подряд.

// debugNoPause — отладка в скрытом окне: игра не ставится на паузу без фокуса.
var debugNoPause bool

type audioRec struct {
	path    string
	t       float64
	samples []float32
	buf     []float32
	slow    int     // кадров дольше 0.25 с
	worst   float64 // самый долгий кадр
	quiet   float64 // сколько секунд звук был «приглушён» (игра будто зависла)
	phase   int
}

func newAudioRec(gm *Game, path string) *audioRec {
	gm.snd = &Sound{rng: 12345, lastSet: time.Now()}
	return &audioRec{path: path, buf: make([]float32, 4096)}
}

// tick — сценарий и запись звука за кадр. true — запись окончена.
func (a *audioRec) tick(gm *Game, dt float64) bool {
	a.t += dt
	if dt > 0.25 {
		a.slow++
	}
	a.worst = math.Max(a.worst, dt)
	s := gm.st
	c := &gm.car
	stage := func(t0 float64) bool { return a.t >= t0 }
	switch {
	case a.phase == 0:
		// машина собрана, жидкости залиты, мотор работает, на дороге
		for pass := 0; pass < 100; pass++ {
			for _, d := range Parts {
				if !s.In(d.ID) && len(s.MissingReq(d.ID)) == 0 && !d.Optional {
					s.Install(d.ID)
				}
				if s.In(d.ID) {
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
					s.P[d.ID].Cond = 1
				}
			}
		}
		s.Oil, s.Coolant, s.Brake, s.Fuel, s.Battery = OilCap, CoolantCap, BrakeCap, 30, 1
		s.Mixture, s.Timing = 2.5, 12
		rd := gm.world.Road[300]
		c.X, c.Z, c.H = rd[0], rd[1], 0
		c.resetVertical()
		gm.inCar, gm.thirdPerson = true, true
		c.Ignition, c.Running, c.RPM, c.Gear, c.Handbrake = true, true, 900, 1, false
		a.phase = 1
	case !stage(2):
		// холостые
	case !stage(14):
		// разгон: передачи 1→4
		gears := []int{2, 3, 4, 5}
		g := gears[int(math.Min(3, (a.t-2)/3))]
		if c.Gear != g {
			c.Gear = g
		}
		c.Throttle, c.Brake, c.Clutch = 0.75, 0, 0
		a.steerToRoad(gm)
	case !stage(18):
		c.Throttle, c.Brake, c.Clutch = 0, 1, 1 // тормоз с выжатым сцеплением — мотор не глохнет
		a.steerToRoad(gm)
	case !stage(28):
		if a.phase == 1 {
			gm.addWanted("тест звука", 50)
			if len(gm.cops) > 0 {
				// полиция в 25 м позади — сирену должно быть хорошо слышно
				cp := c.Pose().ToWorld(V3{0, 0, -25})
				k := gm.cops[0]
				k.X, k.Z, k.H, k.Mode = cp.X, cp.Z, c.H, copChase
			}
			c.Clutch, c.Gear = 1, 2
			c.Running, c.RPM = true, 1500
			a.phase = 2
		}
		c.Throttle, c.Brake, c.Clutch = 0.4, 0, 0
		a.steerToRoad(gm)
	case !stage(40):
		if a.phase == 2 {
			gm.endChase()
			// в реку: глубокое место у берега
			for _, r := range gm.world.Rivers {
				for j := 0; j+1 < len(r.Pts) && a.phase == 2; j++ {
					x, z := (r.Pts[j][0]+r.Pts[j+1][0])/2, (r.Pts[j][1]+r.Pts[j+1][1])/2
					if math.Hypot(x, z) < 900 && gm.world.waterBedAt(x, z) > 2 && !gm.world.onBridgeSpan(x, z) {
						c.X, c.Z = x, z
						a.phase = 3
					}
				}
			}
			c.Running, c.RPM, c.Gear = true, 1200, 1
		}
		c.Throttle = 0.3
	default:
		a.finish(gm)
		return true
	}
	// звук за этот кадр — как будто его попросила звуковая карта
	n := int(dt*sampleRate + 0.5)
	for n > 0 {
		k := n
		if k > len(a.buf) {
			k = len(a.buf)
		}
		gm.snd.render(a.buf[:k])
		a.samples = append(a.samples, a.buf[:k]...)
		n -= k
	}
	if gm.snd.gain < 0.5 && a.t > 0.5 {
		a.quiet += dt
	}
	return false
}

// steerToRoad — рулить к точке дороги впереди.
func (a *audioRec) steerToRoad(gm *Game) {
	c := &gm.car
	w := gm.world
	s := w.roadSAt(c.X, c.Z)
	p, _ := w.roadAt(s + 25)
	want := math.Atan2(p.X-c.X, -(p.Z - c.Z))
	c.Steer = clamp(math.Remainder(want-c.H, 2*math.Pi)*2, -1, 1)
}

func (a *audioRec) finish(gm *Game) {
	// разбор: громкость по кускам в 20 мс, резкие скачки, NaN
	const win = sampleRate / 10 // 100 мс: низкий тон мотора (15 Гц) не даёт ложных «провалов»
	nan, maxJump, prev := 0, 0.0, 0.0
	var rms []float64
	for i := 0; i+win <= len(a.samples); i += win {
		e := 0.0
		for _, v := range a.samples[i : i+win] {
			x := float64(v)
			if math.IsNaN(x) || math.IsInf(x, 0) {
				nan++
				continue
			}
			e += x * x
			maxJump = math.Max(maxJump, math.Abs(x-prev))
			prev = x
		}
		rms = append(rms, math.Sqrt(e/win))
	}
	drops := 0
	for i := 1; i+1 < len(rms); i++ {
		if rms[i-1] > 0.02 && rms[i] < rms[i-1]*0.3 && rms[i+1] < rms[i-1]*0.5 {
			drops++ // громкость вдруг провалилась
			if drops <= 12 {
				fmt.Printf("drop@%.1fs %.3f→%.3f ", float64(i)*0.1, rms[i-1], rms[i])
			}
		}
	}
	fmt.Printf("AUDIO seconds=%.1f samples=%d nan=%d maxjump=%.4f drops=%d quiet=%.2fs slowframes=%d worstframe=%.0fms clicks=%d\n",
		a.t, len(a.samples), nan, maxJump, drops, a.quiet, a.slow, a.worst*1000, gm.snd.Clicks)
	for i := 0; i < len(rms); i += 5 { // каждые полсекунды
		fmt.Printf("%.1f:%.3f ", float64(i)*0.1, rms[i])
	}
	fmt.Println()
	f, err := os.Create(a.path)
	if err != nil {
		return
	}
	defer f.Close()
	pcm := make([]int16, len(a.samples))
	for i, v := range a.samples {
		pcm[i] = int16(clamp(float64(v), -1, 1) * 32767)
	}
	hdr := []any{[4]byte{'R', 'I', 'F', 'F'}, uint32(36 + len(pcm)*2), [4]byte{'W', 'A', 'V', 'E'}, [4]byte{'f', 'm', 't', ' '},
		uint32(16), uint16(1), uint16(1), uint32(sampleRate), uint32(sampleRate * 2), uint16(2), uint16(16),
		[4]byte{'d', 'a', 't', 'a'}, uint32(len(pcm) * 2)}
	for _, h := range hdr {
		binary.Write(f, binary.LittleEndian, h)
	}
	binary.Write(f, binary.LittleEndian, pcm)
}
