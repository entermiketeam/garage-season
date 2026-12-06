package main

import "math"

// Звук мотора — не ровный гул, а хлопки вспышек в цилиндрах: каждая вспышка толкает
// в выхлопную трубу импульс газа, труба звенит на своих резонансах, глушитель срезает
// верх. Вспышки чуть различаются по силе и времени (особенно на холостых) — поэтому
// мотор «живой», а не пылесос. У каждой машины свой мотор: число цилиндров, порядок
// вспышек по рядам, длина выхлопа, глушитель, стук клапанов или дизеля.

// engineProfile — характер мотора.
type engineProfile struct {
	name    string
	cyl     int       // цилиндров
	twoStr  bool      // двухтактный (вспышка каждый оборот)
	banks   []int     // у V-образного: ряд для каждой вспышки по порядку (0/1) — неровный «бубнёж»
	res     [2]resDef // резонансы выхлопа
	muffle  float64   // срез глушителя, Гц
	rough   float64   // разброс силы вспышек
	jitter  float64   // разброс оборотов от цикла к циклу (неровные холостые)
	bark    float64   // доля шума во вспышке (рык, треск)
	mech    float64   // стук: клапаны, дизель
	mechF   float64   // частота стука
	pulse   float64   // длительность хлопка, мс
	gain    float64   // громкость
	lope    float64   // «распредвал»: провал каждой второй вспышки на холостых (V8)
	intakeF float64   // частота шипения впуска
}

type resDef struct{ f, q, g float64 }

var (
	// «Стриж»: рядная четвёрка 1,3 л — обычный жигулёвский звук
	engStock = engineProfile{name: "i4", cyl: 4, res: [2]resDef{{150, 5, 1}, {420, 3, 0.7}}, muffle: 800,
		rough: 0.14, jitter: 0.022, bark: 0.25, mech: 0.16, mechF: 3300, pulse: 1.7, gain: 1, intakeF: 900}
	// «Юго 45»: маленькая 1,1 л, звонче и злее
	engYugo = engineProfile{name: "yugo", cyl: 4, res: [2]resDef{{220, 6, 1}, {650, 3, 0.8}}, muffle: 1700,
		rough: 0.15, jitter: 0.025, bark: 0.45, mech: 0.08, mechF: 3600, pulse: 1.2, gain: 0.9, intakeF: 1100}
	// «Стоядин»: 1,3 л, чуть ниже и глуше «Юго»
	engZ101 = engineProfile{name: "z101", cyl: 4, res: [2]resDef{{185, 9, 1.4}, {530, 3, 0.12}}, muffle: 1000,
		rough: 0.13, jitter: 0.022, bark: 0.3, mech: 0.03, mechF: 3400, pulse: 1.4, gain: 0.95, intakeF: 1000}
	// «Пассат»: 1,8 л, ровный, тихий, хорошо заглушён
	engPassat = engineProfile{name: "passat", cyl: 4, res: [2]resDef{{115, 3.5, 1}, {330, 2.5, 0.25}}, muffle: 450,
		rough: 0.05, jitter: 0.008, bark: 0.05, mech: 0.02, mechF: 3000, pulse: 2.8, gain: 0.95, intakeF: 800}
	// «Фича»: 0,77 л сзади, тарахтит и жужжит, глушитель маленький
	engFica = engineProfile{name: "fica", cyl: 4, res: [2]resDef{{290, 6, 1}, {870, 3.5, 0.75}}, muffle: 3000,
		rough: 0.2, jitter: 0.035, bark: 0.38, mech: 0.3, mechF: 4200, pulse: 1, gain: 1.15, intakeF: 1300}
	// V8 с крестовым валом: вспышки по рядам неравномерно — фирменный бубнёж
	engV8 = engineProfile{name: "v8", cyl: 8, banks: []int{0, 1, 0, 0, 1, 0, 1, 1}, res: [2]resDef{{85, 3, 1}, {250, 2.5, 0.5}},
		muffle: 600, rough: 0.1, jitter: 0.015, bark: 0.3, mech: 0.03, mechF: 2800, pulse: 2.4, gain: 1.25, lope: 0.35, intakeF: 700}
	// рядная шестёрка: бархатная, ровная
	engI6 = engineProfile{name: "i6", cyl: 6, res: [2]resDef{{130, 3.5, 1}, {390, 3, 0.4}}, muffle: 800,
		rough: 0.07, jitter: 0.01, bark: 0.2, mech: 0.04, mechF: 3000, pulse: 1.9, gain: 1.4, intakeF: 850}
	// дизель (фургон, автобус, грузовик): тупой низ и характерный стук
	engDiesel = engineProfile{name: "diesel", cyl: 4, res: [2]resDef{{100, 2.5, 1}, {300, 2, 0.55}}, muffle: 1200,
		rough: 0.1, jitter: 0.015, bark: 0.12, mech: 1.6, mechF: 1900, pulse: 1.2, gain: 1, intakeF: 700}
	// мопед: одноцилиндровый двухтактник — «ринь-динь-динь»
	engMoped = engineProfile{name: "moped", cyl: 1, twoStr: true, res: [2]resDef{{380, 6, 1}, {1150, 4, 0.5}}, muffle: 2600,
		rough: 0.22, jitter: 0.03, bark: 0.45, mech: 0.05, mechF: 4500, pulse: 0.9, gain: 1.2, intakeF: 1600}
)

// engineProfileFor — какой мотор у машины.
func engineProfileFor(cd *CarData) *engineProfile {
	if cd == nil {
		return &engStock
	}
	if cd.Engine == "v8" {
		return &engV8
	}
	switch cd.Model {
	case "yugo":
		return &engYugo
	case "z101":
		return &engZ101
	case "passat":
		return &engPassat
	case ficaModel:
		return &engFica
	case pinewoodModel, "condor", "n150":
		return &engI6
	}
	if boxy(cd.Body) {
		return &engDiesel
	}
	return &engStock
}

// biquad — фильтр второго порядка (полосовой с усилением 1 на резонансе).
type biquad struct{ b0, b2, a1, a2, x1, x2, y1, y2 float64 }

func bandpass(f, q float64) biquad {
	w := 2 * math.Pi * f / sampleRate
	al := math.Sin(w) / (2 * q)
	a0 := 1 + al
	return biquad{b0: al / a0, b2: -al / a0, a1: -2 * math.Cos(w) / a0, a2: (1 - al) / a0}
}

func (b *biquad) step(x float64) float64 {
	y := b.b0*x + b.b2*b.x2 - b.a1*b.y1 - b.a2*b.y2
	b.x2, b.x1 = b.x1, x
	b.y2, b.y1 = b.y1, y
	return y
}

// engSynth — состояние синтеза мотора (только в потоке звука).
type engSynth struct {
	p       *engineProfile
	cycle   float64 // фаза рабочего цикла 0..1
	next    int     // номер следующей вспышки в цикле
	rpmK    float64 // разброс оборотов этого цикла
	env     [2]float64
	mechEnv float64
	res     [2][2]biquad // [ряд][резонанс]
	mechBP  biquad
	intake  biquad
	muf     [2]float64 // глушитель: два звена фильтра
	lope    bool
}

func (e *engSynth) setProfile(p *engineProfile) {
	if e.p == p {
		return
	}
	e.p = p
	for b := 0; b < 2; b++ {
		for k := 0; k < 2; k++ {
			e.res[b][k] = bandpass(p.res[k].f*(1+0.14*float64(b)), p.res[k].q) // у рядов разные трубы
		}
	}
	e.mechBP = bandpass(p.mechF, 2.5)
	e.intake = bandpass(p.intakeF, 1.2)
	e.rpmK = 1
}

// sample — один отсчёт звука мотора: rpm — обороты, amp — громкость (0 — молчит),
// thr — газ, loud — без глушителя. noise — источник шума.
func (e *engSynth) sample(rpm, amp, thr float64, loud bool, noise func() float64) float64 {
	p := e.p
	if p == nil || amp < 0.0005 {
		e.env = [2]float64{}
		return 0
	}
	n := p.cyl
	cycF := rpm / 60 / 2 // четырёхтакт: цикл — два оборота
	if p.twoStr {
		cycF = rpm / 60
	}
	e.cycle += cycF * e.rpmK / sampleRate
	// вспышки равномерно по циклу; пересекли очередную — хлопок
	for e.next < n && e.cycle >= float64(e.next)/float64(n) {
		bank := 0
		if p.banks != nil {
			bank = p.banks[e.next%len(p.banks)]
		}
		a := 1 + p.rough*noise()
		// на холостых у «злого» распредвала каждая вторая вспышка слабее — ритм «бу-бу-бу»
		idle := clamp(1-(rpm-700)/1500, 0, 1)
		if p.lope > 0 && e.next%2 == 1 {
			a *= 1 - p.lope*idle
		}
		a *= 0.75 + 0.5*thr
		e.env[bank] += a
		e.mechEnv += 0.6 + 0.4*math.Abs(noise())
		e.next++
	}
	if e.cycle >= 1 {
		e.cycle -= 1
		e.next = 0
		// неровность холостых: каждый цикл чуть быстрее или медленнее
		idle := clamp(1-(rpm-700)/2000, 0.2, 1)
		e.rpmK = 1 + p.jitter*idle*noise()
	}
	// хлопок: короткий импульс (нарастание и спад ~ p.pulse мс), в нём доля шума
	dec := math.Exp(-1000 / (p.pulse * sampleRate))
	bark := p.bark * (0.6 + 0.8*thr)
	if loud {
		bark *= 1.6
	}
	out := 0.0
	for b := 0; b < 2; b++ {
		if e.env[b] < 1e-6 && p.banks == nil && b == 1 {
			continue
		}
		x := e.env[b] * ((1 - bark) + bark*noise())
		e.env[b] *= dec
		r := e.res[b][0].step(x)*p.res[0].g + e.res[b][1].step(x)*p.res[1].g
		out += (r + 0.15*x) * (1 - 0.25*float64(b))
	}
	// стук клапанов / дизеля — короткий звон после каждой вспышки
	m := e.mechEnv * noise()
	e.mechEnv *= math.Exp(-1000 / (0.8 * sampleRate))
	out += e.mechBP.step(m) * p.mech * 0.6
	// глушитель: два звена низкой частоты; на газу и без глушителя — звонче
	cut := p.muffle * (1 + 0.8*thr)
	if loud {
		cut *= 2.5
	}
	k := 1 - math.Exp(-2*math.Pi*cut/sampleRate)
	e.muf[0] += (out - e.muf[0]) * k
	e.muf[1] += (e.muf[0] - e.muf[1]) * k
	y := e.muf[1]
	// впуск: шипение воздуха, растёт с газом и оборотами
	y += e.intake.step(noise()) * thr * clamp(rpm/6000, 0, 1) * 0.12
	// на холостых вспышек в секунду мало — каждая громче, иначе мотор почти не слышно
	g := p.gain * amp * 2.2 * clamp(math.Sqrt(2200/math.Max(rpm, 300)), 0.85, 1.7)
	if loud {
		g *= 1.5
	}
	return y * g
}
