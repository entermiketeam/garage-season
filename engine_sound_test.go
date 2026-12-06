package main

import (
	"math"
	"testing"
	"time"
)

// звук мотора на постоянных оборотах (после разгона синтеза)
func engineTone(p *engineProfile, rpm, thr float64, secs float64) []float32 {
	s := &Sound{rng: 9, lastSet: time.Now()}
	s.SetEngine(p)
	buf := make([]float32, 1024)
	var out []float32
	for t := 0.0; t < secs+2; t += float64(len(buf)) / sampleRate {
		s.mu.Lock()
		s.lastSet = time.Now()
		s.mu.Unlock()
		s.Set(rpm, thr, true, false, false)
		s.render(buf)
		if t >= 2 {
			out = append(out, buf...)
		}
	}
	return out
}

// Мотор на холостых — хлопки вспышек, а не ровный гул «пылесоса»: громкость в 5-мс
// окнах заметно скачет.
func TestEngineIdlePulses(t *testing.T) {
	for _, p := range []*engineProfile{&engStock, &engV8, &engFica, &engDiesel, &engMoped, &engPassat} {
		rpm := 800.0
		if p.twoStr {
			rpm = 1800
		}
		x := engineTone(p, rpm, 0, 1)
		var rs []float64
		for i := 0; i+220 < len(x); i += 220 {
			e := 0.0
			for _, v := range x[i : i+220] {
				e += float64(v) * float64(v)
			}
			rs = append(rs, math.Sqrt(e/220))
		}
		m, sd := 0.0, 0.0
		for _, r := range rs {
			m += r
		}
		m /= float64(len(rs))
		for _, r := range rs {
			sd += (r - m) * (r - m)
		}
		if k := math.Sqrt(sd/float64(len(rs))) / m; m < 0.003 || k < 0.25 {
			t.Fatalf("%s: на холостых не хлопки, а гул (пульсация %.2f, громкость %.4f)", p.name, k, m)
		}
	}
}

// У разных машин — разные моторы, и звучат они по-разному.
func TestEngineProfilesPerCar(t *testing.T) {
	mk := func(model, body, engine string) *CarData {
		cd := NewCarData()
		cd.Model, cd.Body, cd.Engine = model, body, engine
		return cd
	}
	cases := []struct {
		cd   *CarData
		want *engineProfile
	}{
		{mk("", "sedan", ""), &engStock}, {mk("yugo", "hatch", ""), &engYugo}, {mk("z101", "hatch5", ""), &engZ101},
		{mk("passat", "sedan4", ""), &engPassat}, {mk(ficaModel, "sedan", ""), &engFica}, {mk("", "muscle", "v8"), &engV8},
		{mk("condor", "pickup", ""), &engI6}, {mk("condor", "pickup", "v8"), &engV8}, {mk("", "van", ""), &engDiesel},
	}
	for _, c := range cases {
		if got := engineProfileFor(c.cd); got != c.want {
			t.Fatalf("%s/%s/%s: мотор %s, а надо %s", c.cd.Model, c.cd.Body, c.cd.Engine, got.name, c.want.name)
		}
	}
	// тембр: огибающая спектра в децибелах на 3000 об/мин (полосы по 100 Гц до 4 кГц) у всех разная
	spectrum := func(x []float32) []float64 {
		var sp []float64
		for lo := 100.0; lo < 4000; lo += 100 { // огибающая: энергия в полосах по 100 Гц
			e := 0.0
			for f := lo; f < lo+100; f += 10 {
				w := 2 * math.Pi * f / sampleRate
				re, im := 0.0, 0.0
				for i, v := range x {
					re += float64(v) * math.Cos(w*float64(i))
					im -= float64(v) * math.Sin(w*float64(i))
				}
				e += re*re + im*im
			}
			sp = append(sp, 10*math.Log10(e+1e-12)) // как слышит ухо — в децибелах
		}
		m := 0.0
		for _, v := range sp {
			m += v
		}
		for i := range sp {
			sp[i] -= m / float64(len(sp)) // громкость не в счёт — только форма
		}
		return sp
	}
	ps := []*engineProfile{&engStock, &engYugo, &engZ101, &engPassat, &engFica, &engV8, &engI6, &engDiesel}
	sps := map[string][]float64{}
	for _, p := range ps {
		sps[p.name] = spectrum(engineTone(p, 3000, 0.5, 0.25))
	}
	// разница огибающих (средняя, в дБ): от 3 дБ тембр на слух явно другой
	worst, wa, wb := math.Inf(1), "", ""
	for i, a := range ps {
		for _, b := range ps[i+1:] {
			x, y := sps[a.name], sps[b.name]
			d := 0.0
			for k := range x {
				d += (x[k] - y[k]) * (x[k] - y[k])
			}
			d = math.Sqrt(d / float64(len(x)))
			if d < worst {
				worst, wa, wb = d, a.name, b.name
			}
		}
	}
	t.Logf("самые похожие: %s и %s (разница тембра %.1f дБ)", wa, wb, worst)
	if worst < 3 {
		t.Fatalf("%s и %s звучат почти одинаково: разница тембра %.1f дБ", wa, wb, worst)
	}
}
