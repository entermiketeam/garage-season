package main

import "math"

// Ржавчина деталей.
//   - Кузов ржавеет целиком (cd.Rust), и детали кузова на ржавой машине тоже ржавые.
//   - Но новая деталь и деталь, зачищенная до металла и покрашенная вместе с машиной,
//     ржавчину кузова не перенимают (PartState.Fresh): почистил — она такой и остаётся.
//   - Зачищенная (Bare) — чистый металл, ни краски, ни ржавчины.
//   - Детали двигателя ржавеют только от своего износа (Cond).
//   - Дерево (плёнка «под дерево» у «Торвала») не ржавеет вовсе.

// forceBare — рисовать деталь чистым металлом (идёт зачистка: остаток краски и ржавчины —
// отдельным слоем поверх).
var forceBare bool

// panelRust — ржавчина краски рисуемой детали кузова (paintPanel); меньше нуля — как у всей
// машины (cd.Rust).
var panelRust = -1.0

// paintRust — ржавчина краски детали d на машине cd: у новой и у покрашенной после зачистки её
// нет, у остальных — как у кузова (или своя, если кузов вокруг уже восстановили).
func paintRust(cd *CarData, d *PartDef) float64 {
	ps := cd.P[d.ID]
	switch {
	case ps == nil:
		return -1
	case ps.Fresh || ps.Bare:
		return 0
	}
	return math.Max(cd.Rust, ps.Rust)
}

// partRust — насколько ржавой выглядит деталь машины cd (0 — чистая, 1 — убитая).
func partRust(cd *CarData, d *PartDef) float64 {
	ps := cd.P[d.ID]
	if ps == nil {
		return 0
	}
	if ps.Bare {
		return 0
	}
	w := condWear(ps.Cond)
	if d.View == ViewCar && d.ID != "block" && !ps.Fresh {
		// у ржавой машины и детали кузова ржавые; своя ржавчина — с машины, кузов которой
		// зачистили и покрасили без этой детали
		if r := math.Max(cd.Rust, ps.Rust); r > 0 {
			w = math.Max(w, r*0.8)
		}
	}
	return w
}

// blockWear — ржавчина блока цилиндров: только от его износа; зачищенный — чистый металл,
// а пока его чистят на стенде, ржавчины всё меньше.
func (gm *Game) blockWear() float64 {
	ps := gm.st.P["block"]
	if ps == nil || ps.Bare {
		return 0
	}
	w := condWear(ps.Cond)
	if b := gm.bench; b != nil && gm.benchBlock {
		w *= 1 - sandCoverage(b)
	}
	return w
}

// ageParts — кузов «состарили» в мастерской: поставленные детали кузова ржавеют вместе с ним.
func (s *CarData) ageParts() {
	for id, ps := range s.P {
		if d := PartByID[id]; d != nil && d.View == ViewCar && ps.In {
			ps.Fresh = false
		}
	}
	s.Zones = nil // зачищенные и покрашенные стороны кузова — тоже ржавые
}
