package main

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Стёкла — детали машины: лобовое, заднее и стёкла передних дверей.
//   - От удара стекло трескается: от точки удара расходится паутинка, чем сильнее удар — тем
//     она гуще. От сильного удара бьётся: лобовое (триплекс) держится на плёнке и остаётся
//     в раме белой паутиной, прогнувшись внутрь; заднее и дверные (закалёнка) высыпаются —
//     в раме торчат острые края.
//   - Само не срастается, ремонт кузова его не трогает: битое стекло вынимают руками, новое
//     покупают в «Автозапчастях» (привезут к воротам гаража) и вставляют. Или меняет мастерская.
//   - С разбитым лобовым (или без него) на скорости в лицо летят ветер, пыль и мошки.
// Остальные стёкла (форточки, окна задних дверей и салона микроавтобуса) — часть кузова.

var glassIDs = []string{"glass_ws", "glass_rear", "glass_dl", "glass_dr"}

const (
	glassCracked = 0.75 // ниже — стекло треснуло
	glassBroken  = 0.3  // ниже — разбито
)

func isGlass(id string) bool {
	switch id {
	case "glass_ws", "glass_rear", "glass_dl", "glass_dr":
		return true
	}
	return false
}

// glassState — 0 целое, 1 треснуло, 2 разбито.
func glassState(cond float64) int {
	switch {
	case cond < glassBroken:
		return 2
	case cond < glassCracked:
		return 1
	}
	return 0
}

// glassStateText — как выглядит стекло (для подсказки под прицелом).
func glassStateText(cond float64) string {
	switch glassState(cond) {
	case 2:
		return "Разбито — вынь его и купи новое в «Автозапчастях»"
	case 1:
		return "Треснуло — трещины сами не пропадут, лучше заменить"
	}
	return "Целое"
}

// paneBase — к чему крепится стекло.
type paneBase int

const (
	paneCar   paneBase = iota // к кузову
	paneTrunk                 // к пятой двери (задней двери фургона)
	paneDoor                  // к передней двери
)

// pane — стекло в проёме: углы в координатах своей базы. q0→q1 — нижний край, q3→q2 — верхний
// (в ту же сторону). Обход такой, что нормаль cross(q1-q0, вверх по стеклу) смотрит наружу.
type pane struct {
	base paneBase
	side float64 // дверь: +1 — левая, -1 — правая
	q    [4]V3
}

func lerp3(a, b V3, t float64) V3 { return a.Add(b.Sub(a).Mul(t)) }

// at — точка стекла: u — вдоль нижнего края (0 — у q0), v — снизу (0) вверх (1).
func (pn pane) at(u, v float64) V3 {
	return lerp3(lerp3(pn.q[0], pn.q[1], u), lerp3(pn.q[3], pn.q[2], u), v)
}

// frame — середина стекла, оси (e1 — вдоль низа, e2 — вверх по стеклу, n — наружу) и
// полуразмеры вдоль e1 и e2.
func (pn pane) frame() (c, e1, e2, n V3, hw, hh float64) {
	c = pn.at(0.5, 0.5)
	e1 = pn.q[1].Sub(pn.q[0]).Norm()
	n = cross3(e1, pn.at(0.5, 1).Sub(pn.at(0.5, 0))).Norm()
	e2 = cross3(n, e1)
	for _, p := range pn.q {
		d := p.Sub(c)
		hw = math.Max(hw, math.Abs(d.Dot(e1)))
		hh = math.Max(hh, math.Abs(d.Dot(e2)))
	}
	return
}

// Стекло в задних дверях универсала и фургона (вертикальное, в толще двери).
const rearGlassZ = -2.035

var (
	wagonWin = [3]float64{0.65, 0.89, 1.27}   // полуширина, низ, верх
	vanWin   = [3]float64{0.60, 1.225, 1.675} // у фургона и микроавтобуса
)

// paneFor — где у этого кузова стоит стекло id.
func paneFor(cd *CarData, id string) (pane, bool) {
	switch id {
	case "glass_ws":
		xt, top, zt := 0.68, 1.29, 0.26
		if boxy(cd.Body) {
			xt, top, zt = 0.70, 1.80, 0.31 // у фургона лобовое выше
		}
		return pane{base: paneCar, q: [4]V3{{-0.74, 0.86, 0.72}, {0.74, 0.86, 0.72}, {xt, top, zt}, {-xt, top, zt}}}, true
	case "glass_rear":
		vert := func(w [3]float64, z float64, b paneBase) pane {
			return pane{base: b, q: [4]V3{{w[0], w[1], z}, {-w[0], w[1], z}, {-w[0], w[2], z}, {w[0], w[2], z}}}
		}
		switch {
		case cd.Body == "pickup":
			return vert([3]float64{0.7, 0.90, 1.25}, cabBackZ(cd)+0.01, paneCar), true // в задней стенке кабины
		case boxy(cd.Body):
			return vert(vanWin, rearGlassZ, paneTrunk), true
		case cd.Body == "wagon":
			return vert(wagonWin, rearGlassZ, paneTrunk), true
		case hatchBody(cd.Body):
			o := hatchGlassOut
			return pane{base: paneTrunk, q: [4]V3{hatchAt(0.66, 0.86).Add(o), hatchAt(-0.66, 0.86).Add(o), hatchAt(-0.66, 0.1).Add(o), hatchAt(0.66, 0.1).Add(o)}}, true
		}
		return pane{base: paneCar, q: [4]V3{{0.74, 0.86, -1.15}, {-0.74, 0.86, -1.15}, {-0.68, 1.29, -0.96}, {0.68, 1.29, -0.96}}}, true
	case "glass_dl":
		return pane{base: paneDoor, side: 1, q: [4]V3{{0.79, 0.86, 0.66}, {0.79, 0.86, -0.28}, {0.776, 1.26, -0.28}, {0.776, 1.26, 0.27}}}, true
	case "glass_dr":
		return pane{base: paneDoor, side: -1, q: [4]V3{{-0.79, 0.86, -0.28}, {-0.79, 0.86, 0.66}, {-0.776, 1.26, 0.27}, {-0.776, 1.26, -0.28}}}, true
	}
	return pane{}, false
}

// basePose — поза того, к чему крепится стекло (дверь и пятая дверь открываются вместе с ним).
func (pn pane) basePose(cd *CarData, cp Pose) Pose {
	switch pn.base {
	case paneTrunk:
		return trunkPoseFor(cd, cp)
	case paneDoor:
		return doorPoseFor(cd, cp, pn.side)
	}
	return cp
}

// rayPane — луч (в мире) против стекла толщиной 2·thick в позе base.
func rayPane(o, d V3, base Pose, pn pane, thick float64) (float64, bool) {
	c, e1, e2, n, hw, hh := pn.frame()
	lo, ld := base.ToLocal(o).Sub(c), base.InvRot(d)
	return rayBox(V3{lo.Dot(e1), lo.Dot(e2), lo.Dot(n)}, V3{ld.Dot(e1), ld.Dot(e2), ld.Dot(n)}, V3{}, V3{hw, hh, thick})
}

// glassAt — стекло машины игрока под лучом (стоящее или проём, куда его вставить).
func (gm *Game) glassAt(o, d V3, id string, thick float64) (float64, bool) {
	cd := &gm.st.CarData
	pn, ok := paneFor(cd, id)
	if !ok {
		return 0, false
	}
	return rayPane(o, d, pn.basePose(cd, gm.car.Pose()), pn, thick)
}

// ---------- отрисовка ----------

var cSeal = color.RGBA{30, 30, 32, 255} // резиновый уплотнитель стекла

// drawCarGlass — все стёкла машины в позе cp: часть кузова и стёкла-детали. Рисуется в конце
// кадра материалом стекла. gm — для машины игрока (подсветка под прицелом, стекло садится на место).
func drawCarGlass(cd *CarData, cp Pose, gm *Game) {
	g := glassColor(cd)
	pushPose(cp)
	drawFixedGlass(cd, g)
	mPop()
	if fourDoor(cd.Body) {
		drawRearDoorGlassFor(cd, cp)
	}
	drawGlassParts(cd, cp, gm)
}

// drawGlassParts — лобовое, заднее и стёкла передних дверей (стоящие — целые, треснувшие или
// разбитые; снятые — пустой проём с уплотнителем).
func drawGlassParts(cd *CarData, cp Pose, gm *Game) {
	g := glassColor(cd)
	for _, id := range glassIDs {
		pn, ok := paneFor(cd, id)
		ps := cd.P[id]
		if !ok || ps == nil {
			continue
		}
		bp := pn.basePose(cd, cp)
		hl := false
		if gm != nil {
			bp = gm.installSlide(PartByID[id], bp)
			hl = gm.target.Kind == TPart && gm.target.ID == id
		}
		pushPose(bp)
		if ps.In {
			drawPane(cd, id, pn, ps.Cond, g, hl)
		} else {
			drawPaneSeal(pn) // стекла нет — по краю проёма остался уплотнитель
		}
		mPop()
	}
}

// drawFixedGlass — стёкла, которые не снимаются (в позе машины): форточки, окна багажного
// отсека универсала и салона микроавтобуса.
func drawFixedGlass(cd *CarData, g color.RGBA) {
	switch {
	case cd.Body == "bus":
		for _, sx := range []float64{0.815, -0.815} {
			for _, z := range [][2]float64{{-0.55, -0.15}, {-1.15, -0.65}, {-1.85, -1.25}} {
				quad(V3{sx, 1.0, z[0]}, V3{sx, 1.0, z[1]}, V3{sx, 1.65, z[1]}, V3{sx, 1.65, z[0]}, g)
			}
		}
	case boxy(cd.Body), cd.Body == "pickup":
	case hatchBody(cd.Body):
		for _, sx := range []float64{1, -1} {
			z0 := -0.30 // у трёхдверного «Юго» окно сразу за дверью
			if cd.Body == "hatch5" {
				z0 = -0.93 // у «Стоядина» — маленькая форточка за задней дверью
			}
			quad(V3{sx * 0.79, 0.86, z0}, V3{sx * 0.79, 0.86, -1.96}, V3{sx * 0.735, 1.29, -1.56}, V3{sx * 0.71, 1.29, z0}, g)
		}
	case cd.Body == "wagon":
		for _, sx := range []float64{1, -1} {
			// большие боковые окна багажного отсека
			quad(V3{sx * 0.79, 0.86, -0.99}, V3{sx * 0.79, 0.86, -1.96}, V3{sx * 0.75, 1.29, -1.96}, V3{sx * 0.75, 1.29, -0.99}, g)
		}
	default:
		for _, sx := range []float64{1, -1} {
			if cd.Body == "sedan4" {
				// за задней дверью — маленькая форточка
				quad(V3{sx * 0.79, 0.86, -0.93}, V3{sx * 0.79, 0.86, -1.13}, V3{sx * 0.71, 1.29, -0.95}, V3{sx * 0.71, 1.29, -0.93}, g)
				continue
			}
			quad(V3{sx * 0.79, 0.86, -0.30}, V3{sx * 0.79, 0.86, -1.13}, V3{sx * 0.71, 1.29, -0.95}, V3{sx * 0.71, 1.29, -0.30}, g)
		}
	}
}

// drawPane — стекло (в текущей матрице — в позе его базы).
func drawPane(cd *CarData, id string, pn pane, cond float64, g color.RGBA, hl bool) {
	if hl {
		g = shade(g, 1.3)
		g.A = uint8(math.Min(255, float64(g.A)+50))
	}
	q := pn.q
	switch glassState(cond) {
	case 0:
		quad(q[0], q[1], q[2], q[3], g)
	case 1:
		// трещины — до стекла и чуть снаружи: изнутри их видно сквозь него
		drawGlassCracks(cd, pn, (glassCracked-cond)/(glassCracked-glassBroken), false)
		quad(q[0], q[1], q[2], q[3], g)
	default:
		if id == "glass_ws" {
			drawGlassCracks(cd, pn, 1, true)
			drawSaggedPane(cd, pn, mixCol(g, color.RGBA{226, 230, 234, 255}, 0.35))
			return
		}
		drawShardRim(cd, pn, g)
	}
}

// impactUV — куда пришёлся удар (у каждого стекла каждой машины — своё место).
func impactUV(cd *CarData, pn pane) (float64, float64) {
	rn := newRnd(cd, pn.q[0], pn.q[2])
	return 0.22 + 0.56*rn.f(), 0.3 + 0.35*rn.f()
}

// sagAt — насколько разбитое лобовое прогнулось внутрь в точке (u, v): у места удара — сильнее.
func sagAt(u0, v0, u, v float64) float64 {
	l := 0.0
	if u > u0 {
		l = (u - u0) / (1 - u0)
	} else if u < u0 {
		l = (u0 - u) / u0
	}
	if v > v0 {
		l = math.Max(l, (v-v0)/(1-v0))
	} else if v < v0 {
		l = math.Max(l, (v0-v)/v0)
	}
	return 0.022 * (1 - clamp(l, 0, 1))
}

// drawGlassCracks — трещины от точки удара. k — сила (0..1): сколько лучей, какие длинные,
// есть ли кольца вокруг удара. web — разбитое лобовое: сплошная паутина до самой рамы.
func drawGlassCracks(cd *CarData, pn pane, k float64, web bool) {
	_, _, _, n, hw, hh := pn.frame()
	W, H := 2*hw, 2*hh
	u0, v0 := impactUV(cd, pn)
	rn := newRnd(cd, pn.q[1], pn.q[3])
	off := n.Mul(0.0016)
	pt := func(u, v float64) V3 {
		u, v = clamp(u, 0.008, 0.992), clamp(v, 0.008, 0.992)
		p := pn.at(u, v).Add(off)
		if web {
			p = p.Sub(n.Mul(sagAt(u0, v0, u, v)))
		}
		return p
	}
	w := 0.0017
	if lodFar {
		w = 0.003 // издалека тонкая линия рябит — чуть толще
	}
	line := func(a, b V3, w float64) {
		s := cross3(b.Sub(a), n).Norm().Mul(w)
		quad(a.Sub(s), b.Sub(s), b.Add(s), a.Add(s), cCrack)
	}
	nr := 3 + int(k*6)
	if web {
		nr = 16
	}
	type ray struct{ a, l float64 }
	rays := make([]ray, nr)
	for i := range rays {
		a := (float64(i) + 0.15 + 0.7*rn.f()) / float64(nr) * 2 * math.Pi
		l := (0.07 + 0.4*k) * (0.55 + 0.9*rn.f())
		if web {
			l = 3 // до рамы
		}
		rays[i] = ray{a, l}
	}
	defer restoreMat(setMat(matDefault, 0)) // трещина белая, небо в ней не отражается
	// лучи — ломаные, к концу тоньше; от некоторых отходят ветки
	for i, r := range rays {
		prev := pt(u0, v0)
		const seg = 5
		for s := 1; s <= seg; s++ {
			t := float64(s) / seg
			a := r.a + (rn.f()-0.5)*0.3
			d := math.Min(r.l, 1.2) * t
			if web {
				d = 1.6 * t // всё равно упрётся в раму
			}
			u, v := u0+math.Cos(a)*d/W, v0+math.Sin(a)*d/H
			p := pt(u, v)
			line(prev, p, w*(1.15-0.5*t))
			if s == 2 && (web || k > 0.4) && i%2 == 0 {
				// ветка
				ba := a + 0.5*(rn.f()-0.5) + 0.45*float64(1-2*(i/2%2))
				bl := d * (0.5 + 0.5*rn.f())
				line(p, pt(u+math.Cos(ba)*bl/W, v+math.Sin(ba)*bl/H), w*0.7)
			}
			prev = p
			if u <= 0.008 || u >= 0.992 || v <= 0.008 || v >= 0.992 {
				break
			}
		}
	}
	// кольца вокруг удара — кусками, от луча к лучу
	rings := 0
	switch {
	case web:
		rings = 4
	case k > 0.6:
		rings = 2
	case k > 0.25:
		rings = 1
	}
	for j := 0; j < rings; j++ {
		rr := 0.03 * math.Pow(2.2, float64(j)) * (0.85 + 0.3*rn.f())
		for i := range rays {
			r1, r2 := rays[i], rays[(i+1)%nr]
			if rr > r1.l || rr > r2.l || rn.f() < 0.22 {
				continue
			}
			line(pt(u0+math.Cos(r1.a)*rr/W, v0+math.Sin(r1.a)*rr/H), pt(u0+math.Cos(r2.a)*rr/W, v0+math.Sin(r2.a)*rr/H), w*0.85)
		}
	}
	// в точке удара стекло раскрошено — белое пятнышко
	if k > 0.3 || web {
		r := 0.012 + 0.012*k
		if web {
			r = 0.035
		}
		c := pt(u0, v0)
		cs := circle(8)
		for i := 0; i < 8; i++ {
			a := pt(u0+cs[2*i]*r/W, v0+cs[2*i+1]*r/H)
			b := pt(u0+cs[2*i+2]*r/W, v0+cs[2*i+3]*r/H)
			tri(c, a, b, withA(cCrack, 235))
		}
	}
}

// drawSaggedPane — разбитое лобовое держится на плёнке и прогибается внутрь (веер от места удара).
func drawSaggedPane(cd *CarData, pn pane, g color.RGBA) {
	_, _, _, n, _, _ := pn.frame()
	u0, v0 := impactUV(cd, pn)
	g.A = uint8(math.Max(float64(g.A), 150)) // мутное: сквозь паутину почти не видно
	c := pn.at(u0, v0).Sub(n.Mul(sagAt(u0, v0, u0, v0)))
	var ring []V3
	const m = 5
	for s := 0; s < m; s++ {
		ring = append(ring, pn.at(float64(s)/m, 0))
	}
	for s := 0; s < m; s++ {
		ring = append(ring, pn.at(1, float64(s)/m))
	}
	for s := 0; s < m; s++ {
		ring = append(ring, pn.at(1-float64(s)/m, 1))
	}
	for s := 0; s < m; s++ {
		ring = append(ring, pn.at(0, 1-float64(s)/m))
	}
	for i := range ring {
		tri(c, ring[i], ring[(i+1)%len(ring)], g)
	}
	drawPaneSeal(pn)
}

// drawShardRim — закалённое стекло высыпалось: по краям рамы торчат острые осколки.
func drawShardRim(cd *CarData, pn pane, g color.RGBA) {
	_, _, _, n, hw, hh := pn.frame()
	W, H := 2*hw, 2*hh
	rn := newRnd(cd, pn.q[2], pn.q[0])
	col := mixCol(g, color.RGBA{232, 238, 242, 255}, 0.3) // в крошке — мутное
	col.A = uint8(math.Max(float64(col.A), 120))
	off := n.Mul(0.0016)
	var glints [][2]V3
	// полоса осколков вдоль края: along(t) — точка на краю, in(t, h) — на h метров внутрь
	strip := func(along func(t float64) (float64, float64), du, dv float64, big, steps int) {
		var pa, pi V3
		for j := 0; j <= steps; j++ {
			t := float64(j) / float64(steps)
			u, v := along(t)
			h := 0.008
			if j > 0 && j < steps {
				if j%2 == 1 {
					h = 0.02 + float64(big)*0.012*rn.f() // острый зуб
				} else {
					h = 0.006 + 0.012*rn.f()
				}
			}
			a := pn.at(u, v)
			in := pn.at(clamp(u+du*h/W, 0, 1), clamp(v+dv*h/H, 0, 1))
			if j > 0 {
				quad(pa, a, in, pi, col)
				glints = append(glints, [2]V3{pi.Add(off), in.Add(off)})
			}
			pa, pi = a, in
		}
	}
	strip(func(t float64) (float64, float64) { return t, 0 }, 0, 1, 6, 9) // снизу осколки крупнее
	strip(func(t float64) (float64, float64) { return t, 1 }, 0, -1, 2, 9)
	strip(func(t float64) (float64, float64) { return 0, t }, 1, 0, 3, 5)
	strip(func(t float64) (float64, float64) { return 1, t }, -1, 0, 3, 5)
	drawPaneSeal(pn)
	if lodFar {
		return
	}
	defer restoreMat(setMat(matDefault, 0))
	for _, gl := range glints {
		s := cross3(gl[1].Sub(gl[0]), n).Norm().Mul(0.0011)
		quad(gl[0].Sub(s), gl[1].Sub(s), gl[1].Add(s), gl[0].Add(s), cCrack) // скол блестит
	}
}

// drawPaneSeal — чёрный резиновый уплотнитель по краю стекла (или пустого проёма).
func drawPaneSeal(pn pane) {
	_, _, _, n, hw, hh := pn.frame()
	off := n.Mul(0.002)
	wu, wv := 0.014/(2*hw), 0.014/(2*hh)
	out := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	in := [4][2]float64{{wu, wv}, {1 - wu, wv}, {1 - wu, 1 - wv}, {wu, 1 - wv}}
	defer restoreMat(setMat(matRubber, 0))
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		quad(pn.at(out[i][0], out[i][1]).Add(off), pn.at(out[j][0], out[j][1]).Add(off),
			pn.at(in[j][0], in[j][1]).Add(off), pn.at(in[i][0], in[i][1]).Add(off), cSeal)
	}
}

// drawGlassItem — снятое стекло лежит плашмя (в координатах детали: середина — d.C).
func drawGlassItem(cd *CarData, d *PartDef, hl bool) {
	pn, ok := paneFor(cd, d.ID)
	if !ok {
		return
	}
	c, e1, e2, _, _, _ := pn.frame()
	var flat pane
	for i, p := range pn.q {
		r := p.Sub(c)
		flat.q[i] = V3{d.C.X + r.Dot(e1), d.C.Y, d.C.Z - r.Dot(e2)}
	}
	cond := 1.0
	if ps := cd.P[d.ID]; ps != nil {
		cond = ps.Cond
	}
	if glassState(cond) < 2 {
		drawPaneSeal(flat) // у разбитого уплотнитель рисуется вместе с ним
	}
	withMat(matGlass, 0, func() {
		drawPane(cd, d.ID, flat, cond, color.RGBA{150, 190, 210, 105}, hl)
	})
}

// ---------- удары ----------

// glassHit — удар машины игрока по стёклам. dir: 0 перед, 1 зад, 2 левый бок, 3 правый бок.
// Больше всего достаётся стеклу с той стороны, сильный удар ведёт весь кузов — трескаются и другие.
func (gm *Game) glassHit(impact float64, dir int) {
	if impact < 4.5 {
		return
	}
	s := gm.st
	main := glassIDs[clampInt(dir, 0, 3)]
	var cracked, broken []string
	for _, id := range glassIDs {
		ps := s.P[id]
		if ps == nil || !ps.In {
			continue
		}
		k := 1.0
		if id != main {
			if impact < 9 {
				continue
			}
			k = 0.3
		}
		was := glassState(ps.Cond)
		ps.Cond = math.Max(0, ps.Cond-(impact-4.5)*0.085*k*(0.6+0.8*rand.Float64()))
		switch now := glassState(ps.Cond); {
		case now == 2 && was < 2:
			broken = append(broken, id)
		case now == 1 && was == 0:
			cracked = append(cracked, id)
		}
	}
	if len(broken) > 0 {
		gm.snd.Click(10)
		gm.Bad("Разбилось: " + names(broken) + " — само не срастётся: вынь и поставь новое (купить — «Автозапчасти»)")
	}
	if len(cracked) > 0 {
		if len(broken) == 0 {
			gm.snd.Click(11)
		}
		gm.Warn("Треснуло: " + names(cracked))
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// glassTick — разбитое лобовое или пустой проём: на скорости в лицо летят ветер, пыль и мошки.
func (gm *Game) glassTick(dt float64) {
	s := gm.st
	ps := s.P["glass_ws"]
	open := ps != nil && (!ps.In || ps.Cond < glassBroken)
	fast := gm.inCar && math.Abs(gm.car.V) > 11
	if !open {
		gm.flags["ws_wind"] = false
	} else if fast && !gm.flags["ws_wind"] {
		gm.flags["ws_wind"] = true // одно предупреждение, пока стекло не заменят
		if ps.In {
			gm.Warn("Лобовое разбито — сквозь дыры свистит ветер и летит пыль. Замени стекло")
		} else {
			gm.Warn("Без лобового стекла ветер и мошки летят прямо в лицо. Купи стекло в «Автозапчастях»")
		}
	}
	if open && fast {
		gm.addDirt(dt * (math.Abs(gm.car.V) - 11) * 0.012)
	}
}

// ---------- новые машины, старые сохранения ----------

// rollWreckGlass — стёкла развалюхи: у ухоженной почти всегда целые, у донора на запчасти — в
// трещинах, а то и выбиты. Случайность — своя (от машины), чтобы не сбивать остальную генерацию.
func rollWreckGlass(cd *CarData, keep float64) {
	h := fnv.New64a()
	fmt.Fprintf(h, "glass|%s|%d|%v|%s", cd.Name, cd.Price, cd.Color, cd.Body)
	rng := rand.New(rand.NewSource(int64(h.Sum64())))
	bad := clamp(1-keep, 0, 1)
	for _, id := range glassIDs {
		ps := cd.P[id]
		if ps == nil {
			continue
		}
		r := rng.Float64()
		switch {
		case r < bad*0.35:
			ps.In, ps.Missing = false, true // выбито — стекла нет совсем
		case r < bad*0.6:
			ps.In, ps.Cond = true, 0.08+0.2*rng.Float64() // разбито, торчит в раме
		case r < 0.08+bad*1.2:
			ps.In, ps.Cond = true, 0.32+0.4*rng.Float64() // в трещинах
		default:
			ps.In, ps.Cond = true, 0.8+0.2*rng.Float64()
		}
	}
}

// knockOutGlass — машина пролежала на дне: боковые и заднее выбиты (туда и заплывают караси),
// лобовое держится, но в трещинах.
func knockOutGlass(cd *CarData) {
	for _, id := range []string{"glass_rear", "glass_dl", "glass_dr"} {
		if ps := cd.P[id]; ps != nil {
			ps.In, ps.Missing = false, true
		}
	}
	if ps := cd.P["glass_ws"]; ps != nil && ps.In {
		ps.Cond = math.Min(ps.Cond, 0.42)
	}
}

// hasGlassID — есть ли среди id стекло.
func hasGlassID(ids []string) bool {
	for _, id := range ids {
		if isGlass(id) {
			return true
		}
	}
	return false
}

// brokenGlassOver — дверь или пятая дверь под прицелом, но луч попал и в её треснувшее или
// разбитое стекло: тогда целимся в стекло (его надо вынуть), а дверь открывают ниже окна.
func (gm *Game) brokenGlassOver(ot Target) bool {
	t := gm.target
	if t.Kind != TPart || !isGlass(t.ID) || gm.st.P[t.ID].Cond >= glassCracked {
		return false
	}
	return t.Dist-ot.Dist < 0.6
}

// drawLooseGlass — снятые стёкла (в конце кадра, вместе со всеми стёклами, иначе за ними
// пропадали бы снег и стёкла машин): на полу, на полках, в багажнике и в руках.
func (gm *Game) drawLooseGlass(camP V3) {
	s := gm.st
	for id, it := range s.Items {
		if !isGlass(id) {
			continue
		}
		ip := gm.itemPose(it)
		if ip.P.Dist2D(camP) > 120 {
			continue
		}
		pushPose(ip)
		gm.drawItem(id, gm.target.Kind == TItem && gm.target.ID == id)
		mPop()
	}
	for _, c := range s.Owned {
		for id, it := range c.Items {
			if !isGlass(id) {
				continue
			}
			ip := otherItemPose(c, it)
			if ip.P.Dist2D(camP) > 120 {
				continue
			}
			pushPose(ip)
			gm.drawItemFor(c, id, false)
			mPop()
		}
	}
	if isGlass(gm.held) && !gm.inCar && !gm.onMoped && gm.bike == nil && !gm.dead {
		pushPose(gm.heldGlassPose())
		gm.drawItem(gm.held, false)
		mPop()
	}
}

// heldGlassPose — стекло несут перед собой ниже груди, чуть наклонив к себе: верхний край —
// под прицелом, сквозь стекло видно, куда идёшь.
func (gm *Game) heldGlassPose() Pose {
	fwd := V3{math.Sin(gm.yaw), 0, -math.Cos(gm.yaw)}
	p := V3{gm.px, gm.eyeY() - 0.66, gm.pz}.Add(fwd.Mul(0.92))
	return Pose{P: p, A: -gm.yaw, Pt: 1.2}
}

// drawGlassGhost — проём, куда встанет стекло из рук: контур по краю стекла.
func (gm *Game) drawGlassGhost(pulse uint8) {
	cd := &gm.st.CarData
	pn, ok := paneFor(cd, gm.held)
	if !ok {
		return
	}
	c := color.RGBA{90, 230, 90, 255}
	if cd.In(gm.held) || len(cd.MissingReq(gm.held)) > 0 {
		c = color.RGBA{230, 90, 70, 255}
	}
	if gm.target.Kind != TSlot {
		c = shade(c, 0.6)
	}
	c = withA(c, pulse)
	pushPose(pn.basePose(cd, gm.car.Pose()))
	glDraw(func() {
		for i := 0; i < 4; i++ {
			rl.DrawLine3D(rv(pn.q[i]), rv(pn.q[(i+1)%4]), c)
		}
		rl.DrawLine3D(rv(pn.q[0]), rv(pn.q[2]), c)
		rl.DrawLine3D(rv(pn.q[1]), rv(pn.q[3]), c)
	})
	mPop()
}
