package main

import (
	"math"
	"testing"
	"time"
)

// звук никогда не громче безопасного уровня и не «залипает», если игра зависла
func TestSoundSafe(t *testing.T) {
	s := &Sound{rng: 1, lastSet: time.Now()}
	buf := make([]float32, 512)
	peak := 0.0
	check := func() {
		for _, v := range buf {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatal("в звуке NaN")
			}
			peak = math.Max(peak, math.Abs(float64(v)))
		}
	}
	// худший случай: полный газ, без глушителя, V8, стартер и все щелчки разом
	s.SetEngine(&engV8)
	for i := 0; i < 400; i++ {
		s.Set(7000, 1, true, true, true)
		for k := 1; k <= 7; k++ {
			s.Click(k)
		}
		s.render(buf)
		check()
	}
	if peak > 0.46 {
		t.Fatalf("звук громче безопасного: пик %.2f", peak)
	}
	// игра «зависла» — звук затухает до тишины
	s.mu.Lock()
	s.lastSet = time.Now().Add(-time.Second)
	s.mu.Unlock()
	for i := 0; i < 200; i++ {
		s.render(buf)
	}
	last := 0.0
	for _, v := range buf {
		last = math.Max(last, math.Abs(float64(v)))
	}
	if last > 0.01 {
		t.Fatalf("после зависания звук не затих: %.3f", last)
	}
}

// Сигнал колеблется вокруг нуля (нет постоянного смещения): если звуковая карта не
// дождётся данных, обрыв к нулю даёт тихий щелчок, а не удар мембраны динамика.
func TestSoundNoDCOffset(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(s *Sound)
	}{
		{"холостые", func(s *Sound) { s.Set(800, 0, true, false, false) }},
		{"полный газ без глушителя", func(s *Sound) { s.Set(6500, 1, true, false, true) }},
		{"стартер", func(s *Sound) { s.Set(200, 0, false, true, false) }},
		{"сирена", func(s *Sound) { s.Set(0, 0, false, false, false); s.SetSiren(1) }},
		{"болгарка", func(s *Sound) { s.Set(0, 0, false, false, false); s.SetGrinder(1, 1) }},
	} {
		s := &Sound{rng: 7, lastSet: time.Now()}
		buf := make([]float32, sampleRate/2)
		for i := 0; i < 8; i++ { // 4 с: звук разгорелся и установился
			s.mu.Lock()
			s.lastSet = time.Now()
			s.mu.Unlock()
			c.set(s)
			s.render(buf)
		}
		sum := 0.0
		for _, v := range buf {
			sum += float64(v)
		}
		if m := math.Abs(sum / float64(len(buf))); m > 0.01 {
			t.Fatalf("%s: постоянное смещение %.3f", c.name, m)
		}
	}
}

// Мотор не гудит ниже 90 Гц: такие частоты маленькие динамики (макбук) не играют, а
// дребезжат и хрустят.
func TestSoundNoSubBass(t *testing.T) {
	band := func(x []float32, lo, hi float64) float64 {
		e := 0.0
		for f := lo; f < hi; f += 5 {
			w := 2 * math.Pi * f / sampleRate
			re, im := 0.0, 0.0
			for i, v := range x {
				re += float64(v) * math.Cos(w*float64(i))
				im -= float64(v) * math.Sin(w*float64(i))
			}
			e += re*re + im*im
		}
		return e
	}
	for _, c := range []struct {
		name     string
		rpm, thr float64
	}{{"средние обороты", 3000, 0.6}, {"полный газ", 6500, 1}} {
		s := &Sound{rng: 7, lastSet: time.Now()}
		buf := make([]float32, sampleRate/4)
		for i := 0; i < 12; i++ {
			s.mu.Lock()
			s.lastSet = time.Now()
			s.mu.Unlock()
			s.Set(c.rpm, c.thr, true, false, false)
			s.render(buf)
		}
		low, hi := band(buf, 5, 90), band(buf, 90, 1500)
		if f := low / (low + hi); f > 0.05 {
			t.Fatalf("%s: ниже 90 Гц %.0f%% звука", c.name, 100*f)
		}
	}
}
