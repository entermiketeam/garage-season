package main

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"math"
)

// Грязь на машине и видимые повреждения кузова.
//   - Машина пачкается от езды: по пустыне быстро, по асфальту медленно, в болоте,
//     джунглях и снегу ещё быстрее. Снизу кузов в брызгах грязи, стёкла в пыли.
//     Помыть — на заправке (M), 15 марок.
//   - Вмятины видны: на смятой стороне заломы, впадины, царапины до металла,
//     при сильном ударе — грунт и ржавчина, разбитые фары и фонари, трещины на лобовом.

var mudCol = color.RGBA{112, 88, 62, 255}

// grimeTint — краска с налётом пыли (low — нижняя часть кузова, ей достаётся больше).
func grimeTint(cd *CarData, c color.RGBA, low bool) color.RGBA {
	g := grimeOf(cd) // у стороны, помытой губкой, — 0
	if g <= 0 {
		return c
	}
	k := g * 0.3
	if low {
		k = g * 0.6
	}
	return mixCol(c, mudCol, k)
}

// glassColor — стекло, пыльное у грязной машины.
func glassColor(cd *CarData) color.RGBA {
	g := color.RGBA{150, 190, 210, 70}
	if gr := glassGrime(cd); gr > 0 {
		g = mixCol(g, color.RGBA{170, 150, 115, 255}, gr*0.7)
		g.A = uint8(70 + 110*gr)
	}
	if cd.Frost > 0.01 {
		// иней: стёкла белеют и перестают быть прозрачными
		g = mixCol(g, color.RGBA{228, 236, 242, 255}, cd.Frost*0.85)
		g.A = uint8(math.Max(float64(g.A), 70+150*cd.Frost))
	}
	return g
}

// carSeed — у каждой машины свой рисунок вмятин и грязи (не мигает от кадра к кадру).
func carSeed(cd *CarData) uint32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%s|%d|%d", cd.Name, cd.Price, cd.Color)
	return h.Sum32()
}

// rnd01 — детерминированное «случайное» число 0..1.
type rnd01 struct{ s uint32 }

func (r *rnd01) f() float64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 17
	r.s ^= r.s << 5
	return float64(r.s%100000) / 100000
}

func newRnd(cd *CarData, min, max V3) *rnd01 {
	s := carSeed(cd)
	for _, v := range []float64{min.X, min.Y, min.Z, max.X, max.Y, max.Z} {
		s = s*16777619 ^ uint32(int32(v*1000))
	}
	if s == 0 {
		s = 1
	}
	r := &rnd01{s}
	r.f()
	return r
}

// panelFace — наружная грань панели кузова: ось нормали, знак, координата и сила вмятины.
type panelFace struct {
	axis byte
	sign float64
	pos  float64
	dent float64
}

func outerFaces(cd *CarData, min, max V3) []panelFace {
	var out []panelFace
	cz := (min.Z + max.Z) / 2
	side := func(d float64) float64 {
		if cz > 0.9 {
			d = math.Max(d, cd.Dent[0]*0.6)
		}
		if cz < -1.2 {
			d = math.Max(d, cd.Dent[1]*0.6)
		}
		return d
	}
	if max.X-min.X < 0.1 {
		if max.X >= 0.77 {
			out = append(out, panelFace{'x', 1, max.X, side(cd.Dent[2])})
		}
		if min.X <= -0.77 {
			out = append(out, panelFace{'x', -1, min.X, side(cd.Dent[3])})
		}
	}
	if max.Z-min.Z < 0.1 {
		if max.Z >= 1.98 {
			out = append(out, panelFace{'z', 1, max.Z, cd.Dent[0]})
		}
		if min.Z <= -1.98 {
			out = append(out, panelFace{'z', -1, min.Z, cd.Dent[1]})
		}
	}
	if max.Y-min.Y < 0.06 && max.Y > 0.8 && min.Z > 0.75 {
		out = append(out, panelFace{'y', 1, max.Y, cd.Dent[0] * 0.8}) // капот
	}
	return out
}

// facePoint — точка на грани по координатам (u, v) в её плоскости, чуть снаружи.
func facePoint(f panelFace, u, v, out float64) V3 {
	p := f.pos + f.sign*out
	switch f.axis {
	case 'x':
		return V3{p, v, u}
	case 'z':
		return V3{u, v, p}
	}
	return V3{u, p, v}
}

// faceRange — пределы грани по u и v.
func faceRange(f panelFace, min, max V3) (u0, u1, v0, v1 float64) {
	switch f.axis {
	case 'x':
		return min.Z, max.Z, min.Y, max.Y
	case 'z':
		return min.X, max.X, min.Y, max.Y
	}
	return min.X, max.X, min.Z, max.Z
}

// facePatch — тонкая заплатка на грани (впадина, грязь, грунт).
func facePatch(f panelFace, u, v, hu, hv, out float64, col color.RGBA) {
	a := facePoint(f, u-hu, v-hv, out)
	b := facePoint(f, u+hu, v+hv, out+0.003)
	drawBoxMM(V3{math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Min(a.Z, b.Z)},
		V3{math.Max(a.X, b.X), math.Max(a.Y, b.Y), math.Max(a.Z, b.Z)}, col)
}

// panelMarks — вмятины и грязь на панели кузова (вызывается из paintBox).
func panelMarks(cd *CarData, min, max V3) {
	maxDent := math.Max(math.Max(cd.Dent[0], cd.Dent[1]), math.Max(cd.Dent[2], cd.Dent[3]))
	if maxDent < 0.05 && grimeOf(cd) < 0.06 {
		return
	}
	if lodFar {
		return // издалека царапины и брызги меньше пикселя
	}
	faces := outerFaces(cd, min, max)
	if len(faces) == 0 {
		return
	}
	r := newRnd(cd, min, max)
	for _, f := range faces {
		u0, u1, v0, v1 := faceRange(f, min, max)
		du, dv := u1-u0, v1-v0
		if du < 0.04 || dv < 0.04 {
			continue
		}
		area := du * dv
		base := grimeTint(cd, cd.BodyColor(), (v0+v1)/2 < beltY)
		if (v0+v1)/2 < beltY {
			base = grimeTint(cd, cd.LowerColor(), true)
		}
		if f.axis == 'y' {
			base = grimeTint(cd, cd.BodyColor(), false)
		}
		// ---- вмятины ----
		if d := f.dent; d > 0.05 {
			n := int(math.Min(3, d*area*7+0.6))
			for i := 0; i < n; i++ {
				s := 0.05 + 0.13*d*r.f()
				u := u0 + s + r.f()*math.Max(0, du-2*s)
				v := v0 + s*0.6 + r.f()*math.Max(0, dv-1.2*s)
				hu, hv := math.Min(s, du/2), math.Min(s*0.6, dv/2)
				if hu < 0.03 || hv < 0.02 {
					continue
				}
				// впадина — в тени темнее, верхний край ловит свет
				facePatch(f, u, v, hu, hv, 0.001, shade(base, 0.7))
				facePatch(f, u, v+hv*0.75, hu*0.9, hv*0.22, 0.002, shade(base, 1.22))
				// залом металла
				a := r.f() * math.Pi
				cu, cv := math.Cos(a)*hu, math.Sin(a)*hv
				drawLimb(facePoint(f, u-cu, v-cv, 0.005), facePoint(f, u+cu, v+cv, 0.005), 0.004, 0.004, shade(base, 0.5))
			}
			if d > 0.3 {
				// царапины до металла
				m := int(math.Min(3, d*area*6+0.3))
				for i := 0; i < m; i++ {
					l := 0.08 + 0.22*r.f()
					u := u0 + r.f()*du
					v := v0 + r.f()*dv
					a := (r.f() - 0.5) * 0.5
					p1 := facePoint(f, clamp(u-l/2, u0, u1), clamp(v-math.Sin(a)*l/2, v0, v1), 0.005)
					p2 := facePoint(f, clamp(u+l/2, u0, u1), clamp(v+math.Sin(a)*l/2, v0, v1), 0.005)
					drawLimb(p1, p2, 0.0028, 0.0028, color.RGBA{190, 188, 180, 255})
				}
			}
			if d > 0.65 {
				// краска облетела: грунт и рыжая ржавчина по краю
				u := u0 + du*(0.2+0.6*r.f())
				v := v0 + dv*(0.2+0.6*r.f())
				hu, hv := math.Min(0.09, du/3), math.Min(0.06, dv/3)
				facePatch(f, u, v, hu, hv, 0.003, color.RGBA{150, 140, 128, 255})
				facePatch(f, u+hu*0.5, v-hv*0.3, hu*0.45, hv*0.45, 0.005, cRust)
			}
		}
		// ---- грязь: брызги снизу, особенно у колёс ----
		if g := grimeOf(cd); g > 0.06 && f.axis != 'y' && v0 < 0.75 {
			top := math.Min(v1, 0.78)
			n := int(math.Min(5, g*du*5+0.5))
			for i := 0; i < n; i++ {
				s := (0.025 + 0.07*r.f()) * (0.6 + g)
				u := u0 + s + r.f()*math.Max(0, du-2*s)
				h := r.f() * r.f() // гуще внизу
				v := v0 + s*0.5 + h*math.Max(0, top-v0-s)
				if v > top {
					continue
				}
				col := mixCol(base, mudCol, 0.55+0.25*g)
				facePatch(f, u, v, math.Min(s, du/2), math.Min(s*0.7, (top-v0)/2+0.001), 0.004, col)
			}
			// сплошной налёт по низу панели
			if g > 0.35 && v0 < 0.4 {
				hv := math.Min(0.06+0.1*g, (top-v0)/2)
				facePatch(f, (u0+u1)/2, v0+hv, du/2, hv, 0.0025, mixCol(base, mudCol, 0.75))
			}
		}
	}
}

// ---------- фары и фонари: целые, треснувшие, разбитые ----------

const (
	lightOK = iota
	lightCracked
	lightBroken
)

// lightState — что стало с фарой (rear — с задним фонарём) на стороне sx после ударов.
// extra поднимает порог: внутренние фары «Грозы» бьются чуть позже наружных.
func lightState(cd *CarData, sx float64, rear bool, extra float64) int {
	if !rear {
		// фара — отдельная деталь: бьётся в авариях (её состояние), а заводская — ещё и
		// по вмятине передка (как раньше); новая из магазина вмятину не помнит
		if ps := cd.P[lampID(sx)]; ps != nil {
			switch {
			case ps.Cond < 0.1-extra*0.5:
				return lightBroken
			case ps.Cond < 0.3-extra*0.5:
				return lightCracked
			}
			if ps.Fresh {
				return lightOK
			}
		}
	}
	d := cd.Dent[0]
	if rear {
		d = cd.Dent[1]
	}
	sideD, other := cd.Dent[2], cd.Dent[3]
	if sx < 0 {
		sideD, other = other, sideD
	}
	switch {
	case d > 0.85+extra || (d > 0.5+extra && sideD >= other):
		return lightBroken
	case d > 0.3+extra:
		return lightCracked
	}
	return lightOK
}

var (
	cReflector = color.RGBA{214, 216, 222, 255} // хромированный отражатель
	cCrack     = color.RGBA{252, 252, 246, 255} // трещина и скол на стекле
	cHousing   = color.RGBA{104, 106, 112, 255} // корпус фары
	cBulb      = color.RGBA{250, 246, 226, 255}
)

// drawRoundLight — круглая фара: цилиндр с центром c, смотрит вперёд (+z).
// Треснувшая — целое стекло с паутинкой трещин. Разбитая — как в жизни: стекло
// высыпалось, в ободе торчат осколки, внутри блестит отражатель и видна лампочка.
func drawRoundLight(cd *CarData, c V3, r, depth float64, lens color.RGBA, sides int, state int) {
	face := c.Z + depth/2
	rn := newRnd(cd, c, V3{r, depth, 0})
	if state != lightBroken {
		drawCyl(c, 'z', r, depth, lens, sides)
		if state == lightCracked && !lodFar {
			ix, iy := (rn.f()-0.5)*r*0.8, (rn.f()-0.5)*r*0.8
			n := 4 + int(rn.f()*3)
			for i := 0; i < n; i++ {
				a := float64(i)/float64(n)*2*math.Pi + rn.f()*0.6
				l := r * (0.55 + 0.4*rn.f())
				ex, ey := ix+math.Cos(a)*l, iy+math.Sin(a)*l
				if d := math.Hypot(ex, ey); d > r*0.95 {
					ex, ey = ex*r*0.95/d, ey*r*0.95/d
				}
				drawLimb(V3{c.X + ix, c.Y + iy, face + 0.002}, V3{c.X + ex, c.Y + ey, face + 0.002}, 0.0016, 0.0012, cCrack)
			}
		}
		return
	}
	back := c.Z - depth/2
	in := face - math.Min(0.012, depth*0.45) // стекла нет — видно углубление
	cs := circle(sides)
	pt := func(j int, rr, z float64) V3 { return V3{c.X + cs[2*j]*rr, c.Y + cs[2*j+1]*rr, z} }
	// корпус: дно и стенки, спереди — ободок
	drawCyl(V3{c.X, c.Y, (back + in) / 2}, 'z', r, in-back, cHousing, sides)
	for i := 0; i < sides; i++ {
		quad(pt(i, r, in), pt(i+1, r, in), pt(i+1, r, face), pt(i, r, face), cHousing)
		quad(pt(i, r, face), pt(i+1, r, face), pt(i+1, r*0.9, face), pt(i, r*0.9, face), shade(cHousing, 1.2))
	}
	// отражатель-чаша: к середине глубже и темнее
	drawCyl(V3{c.X, c.Y, in + 0.001}, 'z', r*0.9, 0.002, cReflector, sides)
	drawCyl(V3{c.X, c.Y, in + 0.0025}, 'z', r*0.62, 0.002, shade(cReflector, 0.84), sides)
	drawCyl(V3{c.X, c.Y, in + 0.004}, 'z', r*0.34, 0.002, shade(cReflector, 0.7), sides)
	// цоколь и лампочка
	drawCyl(V3{c.X, c.Y, in + 0.006}, 'z', r*0.2, 0.004, color.RGBA{86, 86, 92, 255}, 10)
	sphere(rv(V3{c.X, c.Y, in + 0.009}), float32(r*0.16), cBulb)
	// осколки стекла, оставшиеся в ободе (часть высыпалась целиком)
	glass := mixCol(lens, color.RGBA{255, 255, 255, 255}, 0.15)
	z := face - 0.002
	const slots = 4
	for k := 0; k < slots; k++ {
		if rn.f() < 0.25 {
			continue
		}
		a0 := (float64(k) + rn.f()*0.3) / slots * 2 * math.Pi
		span := (0.45 + 0.5*rn.f()) / slots * 2 * math.Pi
		m := 2 + int(span/0.3)
		col := shade(glass, 0.93+0.12*rn.f())
		var po, pi V3
		for i := 0; i <= m; i++ {
			a := a0 + span*float64(i)/float64(m)
			rin := r * (0.42 + 0.38*rn.f()) // острый неровный край
			if i == 0 || i == m {
				rin = r * 0.86 // концы куска сходятся к ободу
			}
			o := V3{c.X + math.Cos(a)*r*0.9, c.Y + math.Sin(a)*r*0.9, z}
			p := V3{c.X + math.Cos(a)*rin, c.Y + math.Sin(a)*rin, z}
			if i > 0 {
				quad(po, o, p, pi, col)
				if !lodFar {
					drawLimb(pi, p, 0.0013, 0.0013, cCrack) // скол блестит
				}
			}
			po, pi = o, p
		}
		if !lodFar {
			am := a0 + span*(0.3+0.4*rn.f())
			drawLimb(V3{c.X + math.Cos(am)*r*0.6, c.Y + math.Sin(am)*r*0.6, z + 0.001},
				V3{c.X + math.Cos(am+0.2)*r*0.88, c.Y + math.Sin(am+0.2)*r*0.88, z + 0.001}, 0.0012, 0.0012, cCrack)
		}
	}
}

// drawTailLight — задний фонарь-коробка от min до max; наружная грань — min.Z (смотрит назад).
// Разбитый: красное стекло осталось по краям, посередине дыра с острыми краями,
// за ней отражатель и лампочки.
func drawTailLight(cd *CarData, min, max V3, lens color.RGBA, state int) {
	rn := newRnd(cd, min, max)
	w, h := max.X-min.X, max.Y-min.Y
	crack := mixCol(lens, color.RGBA{255, 240, 235, 255}, 0.75)
	if state != lightBroken {
		drawBoxMM(min, max, lens)
		if state == lightCracked && !lodFar {
			ix, iy := min.X+w*(0.3+0.4*rn.f()), min.Y+h*(0.3+0.4*rn.f())
			for i := 0; i < 4; i++ {
				a := float64(i)*1.6 + rn.f()
				ex := clamp(ix+math.Cos(a)*w*0.45, min.X+0.004, max.X-0.004)
				ey := clamp(iy+math.Sin(a)*h*0.6, min.Y+0.004, max.Y-0.004)
				drawLimb(V3{ix, iy, min.Z - 0.002}, V3{ex, ey, min.Z - 0.002}, 0.0015, 0.0012, crack)
			}
		}
		return
	}
	// корпус с отражателем в глубине
	drawBoxMM(V3{min.X, min.Y, min.Z + 0.008}, max, cHousing)
	drawBoxMM(V3{min.X + w*0.05, min.Y + h*0.1, min.Z + 0.006}, V3{max.X - w*0.05, max.Y - h*0.1, min.Z + 0.008}, cReflector)
	cy := (min.Y + max.Y) / 2
	for _, fx := range []float64{0.3, 0.7} {
		sphere(rv(V3{min.X + w*fx, cy, min.Z + 0.007}), float32(math.Min(h*0.12, w*0.08)), cBulb)
	}
	// красное стекло: по низу и по верху неровные куски, с одного бока — целый кусок
	const n = 6
	var bot, top [n + 1]float64
	for j := 0; j <= n; j++ {
		bot[j] = h * (0.14 + 0.3*rn.f())
		top[j] = h * (0.1 + 0.25*rn.f())
	}
	keep := int(rn.f() * 2)
	z := min.Z
	for j := 0; j < n; j++ {
		x0, x1 := min.X+w*float64(j)/n, min.X+w*float64(j+1)/n
		if (keep == 0 && j == 0) || (keep == 1 && j == n-1) {
			quad(V3{x0, min.Y, z}, V3{x1, min.Y, z}, V3{x1, max.Y, z}, V3{x0, max.Y, z}, lens)
			continue
		}
		quad(V3{x0, min.Y, z}, V3{x1, min.Y, z}, V3{x1, min.Y + bot[j+1], z}, V3{x0, min.Y + bot[j], z}, lens)
		quad(V3{x0, max.Y - top[j], z}, V3{x1, max.Y - top[j+1], z}, V3{x1, max.Y, z}, V3{x0, max.Y, z}, lens)
		if !lodFar {
			drawLimb(V3{x0, min.Y + bot[j], z - 0.001}, V3{x1, min.Y + bot[j+1], z - 0.001}, 0.0012, 0.0012, crack)
			drawLimb(V3{x0, max.Y - top[j], z - 0.001}, V3{x1, max.Y - top[j+1], z - 0.001}, 0.0012, 0.0012, crack)
		}
	}
}

// ---------- как машина пачкается ----------

// grimeTick — едем — пачкаемся.
func (gm *Game) grimeTick(dt float64) {
	c := &gm.car
	s := gm.st
	if !gm.inCar && math.Abs(c.V) < 0.1 {
		return
	}
	dist := math.Abs(c.V) * dt
	if dist <= 0 || c.Air {
		return
	}
	if math.Abs(c.V) > 1 {
		s.flattenWash() // поехал на недомытой машине: помытые места снова в пыли (толкнул — нет)
	}
	rate := 0.00012 // асфальт: ~8 км до полной грязи
	if !c.onRoad {
		rate = 0.0012 // пустыня: ~800 м
		if b, k := gm.world.biomeAt(c.X, c.Z); b != nil {
			switch b.Kind {
			case BiomeSwamp, BiomeJungle:
				rate *= 1 + 2.5*k // грязь летит из-под колёс
			case BiomeRussia, BiomeForest:
				rate *= 1 + 1.2*k
			}
		}
		rate *= 1 + math.Abs(c.V)/20 // на скорости брызги летят выше
	}
	if d := gm.world.floodDepthAt(c.X, c.Z); d > 0.02 {
		rate += 0.004 * d / floodMaxDepth // по разлившейся воде — грязь летит во все стороны
	}
	old := s.Grime
	s.Grime = math.Min(1, s.Grime+dist*rate)
	if old < 0.6 && s.Grime >= 0.6 {
		gm.Msg("Машина вся в грязи. Помыть можно на заправке (M)")
	}
}

const washPrice = 15

// washCar — мойка на заправке.
func (gm *Game) washCar() {
	s := gm.st
	if s.Grime < 0.03 {
		gm.Msg("Машина и так чистая")
		return
	}
	if s.Money < washPrice {
		gm.Warn(fmt.Sprintf("Мойка стоит %d марок — не хватает денег", washPrice))
		return
	}
	s.Money -= washPrice
	s.Grime, s.Washed = 0, nil
	gm.achieve("wash")
	gm.snd.Click(5)
	gm.Good(fmt.Sprintf("Машину помыли (-%d марок). Блестит!", washPrice))
}
