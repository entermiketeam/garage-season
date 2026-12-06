package main

import (
	"math"
	"math/rand"
	"sync"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Звук игры, переписан с нуля так, чтобы он не мог «сорваться» в громкий треск или гул:
//   - звук считается заранее в своём потоке (pump) и отдаётся карте готовыми буферами,
//     поэтому подвисание игры и паузы Go не рвут звук (раньше от этого хрустели динамики);
//   - всё ниже ~100 Гц срезается: маленькие динамики такое не играют, а дребезжат;
//   - мотор — хлопки вспышек через выхлоп (engine_sound.go), у каждой машины свой;
//   - если игра перестала обновлять звук (зависла, свёрнута), он плавно затихает;
//   - у каждого звука плавное нарастание и затухание — без щелчков;
//   - на выходе стоит мягкий ограничитель и фильтр постоянной составляющей: громче
//     безопасного уровня звук стать не может.

const sampleRate = 44100

type voice struct {
	f, f2       float64 // частота и конечная частота (для «бульканья»)
	t, dur, amp float64
	tau         float64   // время затухания
	noise       float64   // доля мягкого шума (удар)
	bright      bool      // звонкий (стекло): мимо мягкого фильтра, иначе от звона остаётся глухой стук
	modes       []float64 // призвуки (кратные f, негармонические — металл, дерево)
	nb          float64   // полоса шума, Гц (0 — мягкий шум как раньше)
	lp, bp      float64   // фильтр шума
}

// Sound — процедурный звук двигателя, стартера и действий.
type Sound struct {
	mu sync.Mutex // параметры приходят из игрового потока, звук считается в потоке подачи (pump)
	// параметры (под mu)
	rpm, thr                float64
	running, cranking, loud bool
	prof                    *engineProfile // какой мотор звучит
	siren                   float64        // громкость сирены полиции (0..1)
	grinder, grLoad         float64        // болгарка: обороты и нагрузка
	pending                 []voice
	lastSet                 time.Time
	// состояние синтезатора (только в звуковом потоке)
	stream                rl.AudioStream
	eng                   engSynth
	voices                []voice
	phase, crankPh        float64
	smRPM, smAmp, smCrank float64
	gain                  float64
	hp                    [4]float64 // срез низа для динамиков ноутбука: x1, x2, y1, y2
	lp1, lp2, nlp         float64
	dcX, dcY              float64
	rng                   uint32
	smSiren, sirenPh      float64
	smGr, smLoad, grPh    float64 // болгарка
	grPh2, grLP, grHP     float64
	sirenT, sirenLP       float64
	Outdoor               bool
	Processed             int
	Clicks                int // сколько коротких звуков заказано (для отладки)
}

// Срез низа: фильтр Баттерворта 2-го порядка, 100 Гц при 44,1 кГц.
var hpB0, hpB1, hpB2, hpA1, hpA2 = func() (float64, float64, float64, float64, float64) {
	w := 2 * math.Pi * 100 / sampleRate
	c, sn := math.Cos(w), math.Sin(w)
	al := sn / math.Sqrt2
	a0 := 1 + al
	return (1 + c) / 2 / a0, -(1 + c) / a0, (1 + c) / 2 / a0, -2 * c / a0, (1 - al) / a0
}()

func NewSound() *Sound {
	rl.InitAudioDevice()
	if !rl.IsAudioDeviceReady() {
		return nil
	}
	s := &Sound{rng: 12345, lastSet: time.Now()}
	// Звук считается заранее в своём потоке и кладётся в два буфера по ~46 мс; звуковая
	// карта только забирает готовое. Раньше он считался прямо по её запросу (обратным
	// вызовом из её потока в Go) — любая задержка Go (сборка мусора, нагрузка игрой)
	// оставляла карту без данных, и динамики хрустели.
	rl.SetAudioStreamBufferSizeDefault(audioChunk)
	s.stream = rl.LoadAudioStream(sampleRate, 32, 1)
	rl.SetAudioStreamVolume(s.stream, 1)
	rl.PlayAudioStream(s.stream)
	go s.pump()
	return s
}

// audioChunk — размер одного буфера потока в кадрах (2048 — ~46 мс при 44,1 кГц).
const audioChunk = 2048

// pump — поток подачи звука: каждые 4 мс доливает освободившиеся буферы. От кадров
// игры не зависит — подвисание отрисовки звук не рвёт.
func (s *Sound) pump() {
	buf := make([]float32, audioChunk)
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		for rl.IsAudioStreamProcessed(s.stream) {
			s.render(buf)
			rl.UpdateAudioStream(s.stream, buf)
		}
	}
}

// SetSiren — сирена полиции (0 — не слышно).
func (s *Sound) SetSiren(level float64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.siren = clamp(level, 0, 1)
	s.mu.Unlock()
}

// SetGrinder — болгарка: обороты (0..1) и нагрузка (режет или шлифует — 1).
func (s *Sound) SetGrinder(rpm, load float64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.grinder, s.grLoad = clamp(rpm, 0, 1), clamp(load, 0, 1)
	s.mu.Unlock()
}

// SetEngine — какой мотор звучит (у каждой машины свой, у мопеда и грузовика — тоже).
func (s *Sound) SetEngine(p *engineProfile) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.prof = p
	s.mu.Unlock()
}

func (s *Sound) Set(rpm, thr float64, running, cranking, loud bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.rpm, s.thr, s.running, s.cranking, s.loud = rpm, thr, running, cranking, loud
	s.lastSet = time.Now()
	s.mu.Unlock()
}

// Click: 1 — трещотка, 2 — взял/положил, 3 — дотянул, 4 — установил, 5 — буль, 6 — удар, 7 — шаг,
// 8 — плюх в воду, 9 — гребок, 10 — разбилось стекло, 11 — треснуло стекло
func (s *Sound) Click(kind int) {
	if s == nil {
		return
	}
	// у каждого повтора чуть другой тон и сила — шаги и щелчки ключа не одинаковые
	vr := func(v voice) voice {
		k := 1 + 0.07*(rand.Float64()*2-1)
		v.f, v.f2 = v.f*k, v.f2*k
		v.amp *= 0.85 + 0.3*rand.Float64()
		return v
	}
	metal := []float64{1, 2.32, 3.41, 4.86} // как у стального стержня
	wood := []float64{1, 2.6, 4.1}          // глухой предмет
	var v voice
	switch kind {
	case 1: // трещотка: сухой стальной щелчок собачки
		v = voice{f: 2300, f2: 2250, dur: 0.035, amp: 0.05, tau: 0.007, noise: 0.5, nb: 4200, modes: metal, bright: true}
	case 2: // взял/положил: глухой стук о верстак
		v = voice{f: 210, f2: 190, dur: 0.11, amp: 0.08, tau: 0.025, noise: 0.45, nb: 700, modes: wood}
	case 3: // дотянул: звонкий «дзынь» ключа о гайку
		v = voice{f: 1250, f2: 1240, dur: 0.22, amp: 0.045, tau: 0.045, noise: 0.25, nb: 3200, modes: metal, bright: true}
	case 4: // установил: тяжёлый металлический «клац»
		s.queue(vr(voice{f: 160, f2: 140, dur: 0.25, amp: 0.1, tau: 0.05, noise: 0.4, nb: 900, modes: wood}),
			vr(voice{f: 820, f2: 810, dur: 0.15, amp: 0.03, tau: 0.03, noise: 0.2, nb: 2500, modes: metal, bright: true}))
		return
	case 5: // буль: пузырь — тон уходит вверх
		v = voice{f: 280, f2: 520, dur: 0.12, amp: 0.05, tau: 0.04}
	case 6: // удар: глухой бум с дребезгом железа
		s.queue(vr(voice{f: 85, f2: 60, dur: 0.45, amp: 0.13, tau: 0.12, noise: 0.5, nb: 380, modes: wood}),
			vr(voice{f: 640, f2: 600, dur: 0.3, amp: 0.025, tau: 0.07, noise: 0.5, nb: 1800, modes: metal, t: -0.01}))
		return
	case 7: // шаг: хруст подошвы
		v = voice{f: 120, f2: 100, dur: 0.09, amp: 0.035, tau: 0.028, noise: 0.85, nb: 900}
	case 8: // плюх в воду и пузыри
		vs := []voice{vr(voice{f: 140, f2: 55, dur: 0.7, amp: 0.11, tau: 0.2, noise: 0.85, nb: 600})}
		for i := 0; i < 3; i++ {
			vs = append(vs, vr(voice{f: 300 + 300*rand.Float64(), f2: 700, dur: 0.08, amp: 0.025, tau: 0.03, t: -0.12 - 0.3*rand.Float64()}))
		}
		s.queue(vs...)
		return
	case 9: // гребок, шлёп по воде
		v = voice{f: 230, f2: 110, dur: 0.35, amp: 0.04, tau: 0.11, noise: 0.9, nb: 1000}
	case 10: // стекло разбилось: хруст, потом звон осыпающихся осколков
		vs := []voice{{f: 2600, f2: 1500, dur: 0.4, amp: 0.07, tau: 0.09, noise: 0.85, nb: 5000, bright: true}}
		for i := 0; i < 6; i++ {
			vs = append(vs, voice{f: 2900 + 2600*rand.Float64(), dur: 0.14, amp: 0.025, tau: 0.035, modes: metal,
				bright: true, t: -0.04 - 0.45*rand.Float64()}) // осколки звенят вразнобой
		}
		s.queue(vs...)
		return
	case 11: // треснуло: короткий сухой щелчок
		v = voice{f: 1900, f2: 1100, dur: 0.09, amp: 0.05, tau: 0.02, noise: 0.6, nb: 4500, bright: true}
	default:
		return
	}
	s.queue(vr(v))
}

// queue — заказать короткие звуки (из игрового потока).
func (s *Sound) queue(vs ...voice) {
	s.mu.Lock()
	s.Clicks++
	for _, v := range vs {
		if len(s.pending) < 12 {
			s.pending = append(s.pending, v)
		}
	}
	s.mu.Unlock()
}

// Pump — раньше дозаполнял буфер каждый кадр; теперь звук сам берёт данные, это просто «я жив».
func (s *Sound) Pump() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if time.Since(s.lastSet) > 100*time.Millisecond {
		s.lastSet = time.Now() // меню и пауза тоже держат звук живым
	}
	s.mu.Unlock()
	s.Processed++
}

func (s *Sound) noise() float64 {
	s.rng ^= s.rng << 13
	s.rng ^= s.rng >> 17
	s.rng ^= s.rng << 5
	return float64(s.rng)/float64(math.MaxUint32)*2 - 1
}

// render — посчитать кусок звука (вызывается из потока подачи pump).
func (s *Sound) render(out []float32) {
	s.mu.Lock()
	rpm, thr, running, cranking, loud, prof := s.rpm, s.thr, s.running, s.cranking, s.loud, s.prof
	siren := s.siren
	grinder, grLoad := s.grinder, s.grLoad
	alive := time.Since(s.lastSet) < 800*time.Millisecond // короткое подвисание кадра звук не глушит
	if len(s.pending) > 0 && len(s.voices) < 8 {
		s.voices = append(s.voices, s.pending...)
		s.pending = s.pending[:0]
	}
	s.mu.Unlock()

	// громкость мотора
	targetAmp := 0.0
	if running {
		targetAmp = 0.16 + 0.2*thr
		if loud {
			targetAmp *= 1.4 // без глушителя громче, но в пределах
		}
	} else if rpm > 30 {
		targetAmp = 0.05
	}
	crankAmp := 0.0
	if cranking {
		crankAmp = 0.1
	}
	targetGain := 1.0
	if !alive {
		targetGain = 0 // игра зависла или свёрнута — плавно глушим
	}
	if prof == nil {
		prof = &engStock
	}
	s.eng.setProfile(prof)
	cut := 0.04 + 0.1*thr // чем больше газа, тем звонче (но мягко)
	dt := 1.0 / sampleRate

	for i := range out {
		s.gain += (targetGain - s.gain) * 0.0004
		s.smRPM += (rpm - s.smRPM) * 0.0006
		s.smAmp += (targetAmp - s.smAmp) * 0.0004
		s.smCrank += (crankAmp - s.smCrank) * 0.001

		x := 0.0
		// мотор: хлопки вспышек через выхлоп и глушитель (engine_sound.go)
		motor := s.eng.sample(s.smRPM, s.smAmp, thr, loud, s.noise)
		// стартер: мягкое жужжание с дрожанием
		if s.smCrank > 0.0005 {
			s.crankPh += (60 + s.smRPM*0.25) * dt
			cp := 2 * math.Pi * s.crankPh
			x += (math.Sin(cp) + 0.3*math.Sin(2*cp)) * (0.75 + 0.25*math.Sin(cp*0.12)) * s.smCrank
		}
		// короткие звуки действий: плавное нарастание (4 мс) и затухание — без щелчков
		bright := 0.0
		for k := range s.voices {
			v := &s.voices[k]
			if v.t >= v.dur {
				continue
			}
			if v.t < 0 { // ещё не прозвучал (отложенный)
				v.t += dt
				continue
			}
			r := v.t / v.dur
			f := v.f + (v.f2-v.f)*r
			env := math.Min(1, v.t/0.004) * math.Exp(-v.t/v.tau)
			if v.dur-v.t < 0.01 {
				env *= (v.dur - v.t) / 0.01
			}
			w := 0.0
			if v.modes == nil {
				w = math.Sin(2 * math.Pi * f * v.t)
			} else {
				// призвуки: верхние гаснут быстрее — сначала звон, потом основной тон
				for mi, m := range v.modes {
					w += math.Sin(2*math.Pi*f*m*v.t+float64(mi)) * math.Exp(-v.t*float64(mi)/v.tau*0.6) / float64(mi+1)
				}
				w *= 0.6
			}
			nz := s.noise()
			if v.nb > 0 {
				// шум в своей полосе: хруст, шорох, шипение (фильтр Чемберлина)
				fc := 2 * math.Sin(math.Pi*math.Min(v.nb, 9000)/sampleRate)
				v.lp += fc * v.bp
				hp := nz - v.lp - 0.9*v.bp
				v.bp += fc * hp
				nz = v.bp * 1.6
			}
			w = w*(1-v.noise) + nz*v.noise
			if v.bright {
				bright += w * env * v.amp
			} else {
				x += w * env * v.amp
			}
			v.t += dt
		}
		// фильтры: срезаем верх (мягкость), убираем постоянную составляющую
		s.lp1 += (x - s.lp1) * cut
		s.lp2 += (s.lp1 - s.lp2) * 0.25
		y := s.lp2 - s.dcX + 0.995*s.dcY
		s.dcX, s.dcY = s.lp2, y
		y += bright // звон стекла — мимо мягкого фильтра (только через ограничитель)
		y += motor  // у мотора свой глушитель — мимо мягкого фильтра
		// сирена: «вой», как у настоящей — тон медленно ползёт вверх-вниз (620–1380 Гц,
		// период 3.4 с), звук рупора с обертонами; вдали — глуше
		s.smSiren += (siren - s.smSiren) * 0.0002
		if s.smSiren > 0.0005 {
			s.sirenT += dt
			sweep := 0.5 - 0.5*math.Cos(2*math.Pi*math.Mod(s.sirenT/3.4, 1))
			f := 620 + 760*sweep
			s.sirenPh += f * dt
			if s.sirenPh > 1000 {
				s.sirenPh -= 1000
			}
			p := 2 * math.Pi * s.sirenPh
			sv := math.Sin(p) + 0.5*math.Sin(2*p) + 0.33*math.Sin(3*p) + 0.2*math.Sin(4*p) + 0.12*math.Sin(5*p)
			sv = math.Tanh(sv * 0.9)
			s.sirenLP += (sv - s.sirenLP) * (0.12 + 0.3*s.smSiren)
			y += s.sirenLP * s.smSiren * 0.09
		}
		// болгарка: вой мотора (~190 Гц с обертонами) и свист редуктора, под нагрузкой —
		// тон проседает, сверху шипит визг металла
		s.smGr += (grinder - s.smGr) * 0.00012
		s.smLoad += (grLoad - s.smLoad) * 0.0004
		if s.smGr > 0.002 {
			f := 190 * s.smGr * (1 - 0.12*s.smLoad)
			s.grPh += f * dt
			s.grPh2 += f * 11.7 * dt
			if s.grPh > 1000 {
				s.grPh -= 1000
			}
			if s.grPh2 > 1000 {
				s.grPh2 -= 1000
			}
			p := 2 * math.Pi * s.grPh
			g := math.Sin(p) + 0.6*math.Sin(2*p) + 0.35*math.Sin(3*p) + 0.25*math.Sin(5*p)
			g += 0.35 * math.Sin(2*math.Pi*s.grPh2)
			nz := s.noise()
			s.grLP += (nz - s.grLP) * 0.55
			hiss := nz - s.grLP // верхние частоты шума — визг и шипение искр
			s.grHP += (hiss - s.grHP) * 0.3
			g = math.Tanh(g*0.6) + s.smLoad*(1.6*s.grHP+0.5*math.Sin(2*math.Pi*s.grPh2*1.31))
			y += g * s.smGr * 0.05
		}
		// срез ниже ~100 Гц: такие частоты маленькие динамики (макбук) не играют, а только
		// дребезжат и хрустят — мембрана упирается в предел хода
		h := &s.hp
		z := hpB0*y + hpB1*h[0] + hpB2*h[1] - hpA1*h[2] - hpA2*h[3]
		h[1], h[0], h[3], h[2] = h[0], y, h[2], z
		// мягкий ограничитель: выше 0.45 звук не поднимется никогда
		out[i] = float32(0.45 * math.Tanh(z*1.6) * s.gain)
	}
	// закончившиеся звуки убираем
	n := 0
	for _, v := range s.voices {
		if v.t < v.dur {
			s.voices[n] = v
			n++
		}
	}
	s.voices = s.voices[:n]
}
