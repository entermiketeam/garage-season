package main

import (
	"image/color"
	"math"
	"os"
)

// Гладкие формы и материалы.
//
// Раньше всё собиралось из коробок с затенением граней — детали выглядели «кубиками».
// Здесь — скруглённые коробки, тела вращения, изогнутые трубки, пружины и торы
// с нормалями в вершинах (свет переливается плавно, без резких граней), и материалы:
// шейдер рисует по ним узор (зерно литья, шлифовку металла, дерево, ткань, ржавчину).

// ---------- материалы ----------

const (
	matDefault  = iota // как раньше: только свет
	matPaint           // краска кузова: блик лака, отражение неба, ржавчина от износа
	matMetallic        // металлик: ещё и блёстки
	matChrome          // хром: зеркальный
	matSteel           // сталь/алюминий с шлифовкой
	matCast            // литьё: шероховатое зерно
	matRubber          // резина
	matPlastic         // пластик
	matWood            // дерево (и «дерево» на кузове)
	matFabric          // ткань сидений
	matGlass           // стекло: отражение по краям
	matRust            // ржавое железо
	matAsphalt         // асфальт: щебёнка и трещины
	matPlaster         // штукатурка стен: потёки
	matVinyl           // винил и кожзам: складки, трещины
	matLamp            // светящееся стекло фар и мигалок
)

var curMat, curWear int

// matCode — код материала для вершины: материал (4 бита) + износ 0..6 (3 бита).
// Отрицательный код — «сырая» геометрия с гладкими нормалями (свет считает шейдер целиком),
// положительный — старая геометрия с уже затенёнными гранями.
func matCode(raw bool) int8 {
	c := curMat | curWear<<4
	if raw {
		return int8(-(c + 1))
	}
	return int8(c)
}

// setMat — материал для всего, что рисуется дальше; возвращает прежний (для restoreMat).
func setMat(m int, wear float64) [2]int {
	old := [2]int{curMat, curWear}
	if noMat {
		m = 0
	}
	curMat = m
	curWear = int(clamp(math.Round(wear*6), 0, 6))
	return old
}

func restoreMat(old [2]int) { curMat, curWear = old[0], old[1] }

// withMat — нарисовать f материалом m.
func withMat(m int, wear float64, f func()) {
	old := setMat(m, wear)
	f()
	restoreMat(old)
}

// ---------- запись сеток (кэш) ----------

// meshBuf — записанные треугольники в системе координат детали.
type meshBuf struct {
	p, n     []V3
	col      []color.RGBA // по цвету на треугольник
	code     []int8
	vao, vbo uint32 // сетка в видеокарте (0 — ещё не загружена)
	verts    int
}

// gpuMeshOK — шейдер умеет переносить сетку сам (матрица модели): детали лежат в видеокарте.
var gpuMeshOK bool

// pack — вершины сетки в формате видеокарты (8 слов: позиция, цвет, нормаль+материал, локальная точка).
func (m *meshBuf) pack() []uint32 {
	d := make([]uint32, 0, len(m.p)*8)
	for t := 0; t < len(m.col); t++ {
		cc := packC(m.col[t])
		for k := 0; k < 3; k++ {
			p, n := m.p[3*t+k], m.n[3*t+k]
			d = append(d, f32(p.X), f32(p.Y), f32(p.Z), cc, packN(n, m.code[t]), f32(p.X), f32(p.Y), f32(p.Z))
		}
	}
	return d
}

func (m *meshBuf) add(a, b, c, na, nb, nc V3, col color.RGBA, code int8) {
	m.p = append(m.p, a, b, c)
	m.n = append(m.n, na, nb, nc)
	m.col = append(m.col, col)
	m.code = append(m.code, code)
}

// rec — сейчас идёт запись сетки (треугольники копятся в ней, а не уходят на экран).
var rec *meshBuf

var (
	meshCache      = map[any]*meshBuf{}
	meshCacheVerts int
)

// meshTint — во сколько раз светлее/темнее (по каналам) выводить сетку: износ, грязь,
// подсветка под прицелом меняют цвет без перестройки сетки.
var meshTint = [3]float64{1, 1, 1}

// tintOf — подкраска, превращающая цвет base в col.
func tintOf(base, col color.RGBA) [3]float64 {
	f := func(b, c uint8) float64 {
		if b == 0 {
			return 1
		}
		return float64(c) / float64(b)
	}
	return [3]float64{f(base.R, col.R), f(base.G, col.G), f(base.B, col.B)}
}

// drawMeshTint — сетка построена в цвете base, выводится в цвете col.
func drawMeshTint(key any, base, col color.RGBA, build func()) {
	old := meshTint
	meshTint = tintOf(base, col)
	drawMesh(key, build)
	meshTint = old
}

// drawMesh — построить один раз (build рисует в координатах детали), дальше только выводить.
func drawMesh(key any, build func()) {
	m, ok := meshCache[key]
	if !ok {
		outer, outerRec := curM, rec
		curM = affine{r: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, id: true}
		rec = &meshBuf{}
		depth := len(mStack)
		build()
		mStack = mStack[:depth] // build обязан сам сбалансировать push/pop — на всякий случай
		m = rec
		curM, rec = outer, outerRec
		if meshCacheVerts > 3_000_000 {
			flushTris() // в очереди не должно остаться сеток, которые сейчас выгрузим
			for _, old := range meshCache {
				gpuMeshFree(old)
			}
			meshCache = map[any]*meshBuf{}
			meshCacheVerts = 0
		}
		meshCache[key] = m
		meshCacheVerts += len(m.p)
	}
	emitMesh(m)
}

// emitMesh — вывести записанную сетку в текущей матрице.
func emitMesh(m *meshBuf) {
	if rec == nil && gpuMeshOK && curShader != 0 && decal == 0 && len(m.col) > 0 {
		gpuMeshDraw(m) // сетка уже в видеокарте — передаём только положение
		return
	}
	tinted := meshTint != [3]float64{1, 1, 1}
	for t := 0; t < len(m.col); t++ {
		a, b, c := m.p[3*t], m.p[3*t+1], m.p[3*t+2]
		na, nb, nc := m.n[3*t], m.n[3*t+1], m.n[3*t+2]
		col := m.col[t]
		if tinted {
			k := func(v uint8, f float64) uint8 { return uint8(clamp(float64(v)*f, 0, 255)) }
			col = color.RGBA{k(col.R, meshTint[0]), k(col.G, meshTint[1]), k(col.B, meshTint[2]), col.A}
		}
		if rec != nil {
			rec.add(curM.apply(a), curM.apply(b), curM.apply(c), curM.applyN(na), curM.applyN(nb), curM.applyN(nc), col, m.code[t])
			continue
		}
		wa, wb, wc := a, b, c
		if !curM.id {
			wa, wb, wc = curM.apply(a), curM.apply(b), curM.apply(c)
			na, nb, nc = curM.applyN(na), curM.applyN(nb), curM.applyN(nc)
		}
		pushTri(wa, wb, wc, na, nb, nc, a, b, c, col, m.code[t])
	}
}

// ---------- уровень детализации ----------

// lodHi — вблизи рисуем подробные гладкие модели, вдали — прежние простые.
var lodHi = true

// noHi — только для проверок: подробные модели выключены (GARAGE_NOHI=1).
var noHi = os.Getenv("GARAGE_NOHI") != ""

// noMat — только для замеров: все материалы как раньше (GARAGE_NOMAT=1).
var noMat = os.Getenv("GARAGE_NOMAT") != ""

// hiAt — подробная модель для точки p (в мировых координатах).
func hiAt(p V3, d float64) bool {
	if noHi {
		return false
	}
	return !view.ok || p.Sub(view.P).Len() < d
}

// ---------- примитивы ----------

// quadN — четырёхугольник с нормалями в вершинах.
func quadN(a, b, c, d, na, nb, nc, nd V3, col color.RGBA) {
	triN(a, b, c, na, nb, nc, col)
	triN(a, c, d, na, nc, nd, col)
}

func nrm(v V3) V3 {
	l := v.Len()
	if l < 1e-12 {
		return V3{0, 1, 0}
	}
	return v.Mul(1 / l)
}

func cross(a, b V3) V3 { return V3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X} }

// arcSteps — значения координаты от -(a+r) до a+r: скругление r по краям, плоская середина.
func arcSteps(a, r float64, seg int) []float64 {
	var out []float64
	for j := seg; j >= 1; j-- {
		out = append(out, -a-r*math.Sin(float64(j)/float64(seg)*math.Pi/2))
	}
	out = append(out, -a)
	if a > 1e-6 {
		out = append(out, a)
	}
	for j := 1; j <= seg; j++ {
		out = append(out, a+r*math.Sin(float64(j)/float64(seg)*math.Pi/2))
	}
	return out
}

// rbox — коробка со скруглёнными рёбрами радиуса r: свет перетекает через рёбра плавно.
func rbox(c, s V3, r float64, col color.RGBA) {
	h := s.Half()
	r = math.Min(r, math.Min(h.X, math.Min(h.Y, h.Z)))
	if r < 0.0025 {
		drawBox(c, s, col) // скругление меньше пары миллиметров не видно — простой брусок
		return
	}
	seg := 2
	if lodFar || r < 0.012 {
		seg = 1 // маленькое скругление: одного шага с гладкими нормалями хватает
	}
	in := [3]float64{h.X - r, h.Y - r, h.Z - r}
	steps := [3][]float64{arcSteps(in[0], r, seg), arcSteps(in[1], r, seg), arcSteps(in[2], r, seg)}
	get := func(v V3, i int) float64 { return [3]float64{v.X, v.Y, v.Z}[i] }
	vtx := func(p [3]float64) (V3, V3) {
		var inner, d [3]float64
		for i := 0; i < 3; i++ {
			inner[i] = clamp(p[i], -in[i], in[i])
			d[i] = p[i] - inner[i]
		}
		n := nrm(V3{d[0], d[1], d[2]})
		return V3{c.X + inner[0] + n.X*r, c.Y + inner[1] + n.Y*r, c.Z + inner[2] + n.Z*r}, n
	}
	_ = get
	for k := 0; k < 3; k++ {
		u, v := (k+1)%3, (k+2)%3
		for _, sg := range []float64{1, -1} {
			su, sv := steps[u], steps[v]
			for i := 0; i+1 < len(su); i++ {
				for j := 0; j+1 < len(sv); j++ {
					var p [4][3]float64
					uv := [4][2]float64{{su[i], sv[j]}, {su[i+1], sv[j]}, {su[i+1], sv[j+1]}, {su[i], sv[j+1]}}
					for q := 0; q < 4; q++ {
						p[q][k] = sg * (in[k] + r)
						p[q][u] = uv[q][0]
						p[q][v] = uv[q][1]
					}
					a, na := vtx(p[0])
					b, nb := vtx(p[1])
					cc, nc := vtx(p[2])
					d, nd := vtx(p[3])
					if a.Sub(cc).Len() < 1e-7 {
						continue
					}
					quadN(a, b, cc, d, na, nb, nc, nd, col)
				}
			}
		}
	}
}

func rboxMM(min, max V3, r float64, col color.RGBA) {
	rbox(min.Add(max).Mul(0.5), max.Sub(min), r, col)
}

// axisPt — точка: a — вдоль оси, (u, v) — поперёк.
func axisPt(c V3, axis byte, a, u, v float64) V3 {
	switch axis {
	case 'x':
		return V3{c.X + a, c.Y + u, c.Z + v}
	case 'y':
		return V3{c.X + u, c.Y + a, c.Z + v}
	}
	return V3{c.X + u, c.Y + v, c.Z + a}
}

// lathe — тело вращения вокруг оси через c. prof — точки (радиус, положение вдоль оси)
// по порядку от одного торца к другому. Острые изломы профиля (больше 40°) остаются гранью,
// плавные — сглаживаются.
func lathe(c V3, axis byte, prof [][2]float64, sides int, col color.RGBA) {
	maxR := 0.0
	for _, p := range prof {
		maxR = math.Max(maxR, p[0])
	}
	// мелкому — меньше граней: на глаз круг тот же
	if lim := 8 + int(maxR*200); sides > lim {
		sides = lim
	}
	if lodFar && sides > 12 {
		sides = 12
	}
	// нормали отрезков профиля (в плоскости радиус-ось)
	type seg struct {
		a, b [2]float64
		n    [2]float64
	}
	var sg []seg
	for i := 0; i+1 < len(prof); i++ {
		a, b := prof[i], prof[i+1]
		dr, da := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dr, da)
		if l < 1e-9 {
			continue
		}
		sg = append(sg, seg{a, b, [2]float64{da / l, -dr / l}})
	}
	if len(sg) == 0 {
		return
	}
	// если профиль идёт «вниз» по оси, нормали смотрят внутрь — разворачиваем
	flip := 0.0
	for _, s := range sg {
		flip += s.n[0] * (s.a[0] + s.b[0])
	}
	if flip < 0 {
		for i := range sg {
			sg[i].n = [2]float64{-sg[i].n[0], -sg[i].n[1]}
		}
	}
	smooth := func(n0, n1 [2]float64) ([2]float64, bool) {
		if n0[0]*n1[0]+n0[1]*n1[1] < 0.766 {
			return n0, false
		}
		x, y := n0[0]+n1[0], n0[1]+n1[1]
		l := math.Hypot(x, y)
		return [2]float64{x / l, y / l}, true
	}
	cs := circle(sides)
	for i, s := range sg {
		n0, n1 := s.n, s.n
		if i > 0 {
			if m, ok := smooth(sg[i-1].n, s.n); ok {
				n0 = m
			}
		}
		if i+1 < len(sg) {
			if m, ok := smooth(s.n, sg[i+1].n); ok {
				n1 = m
			}
		}
		for k := 0; k < sides; k++ {
			c0, s0, c1, s1 := cs[2*k], cs[2*k+1], cs[2*k+2], cs[2*k+3]
			p := func(pr [2]float64, cc, ss float64) V3 { return axisPt(c, axis, pr[1], cc*pr[0], ss*pr[0]) }
			nn := func(n [2]float64, cc, ss float64) V3 { return axisPt(V3{}, axis, n[1], cc*n[0], ss*n[0]) }
			quadN(p(s.a, c0, s0), p(s.a, c1, s1), p(s.b, c1, s1), p(s.b, c0, s0),
				nn(n0, c0, s0), nn(n0, c1, s1), nn(n1, c1, s1), nn(n1, c0, s0), col)
		}
	}
}

// scyl — цилиндр с фаской-скруглением торцов (bevel), гладкий по окружности.
func scyl(c V3, axis byte, r, l, bevel float64, col color.RGBA, sides int) {
	h := l / 2
	b := math.Min(bevel, math.Min(r*0.5, h*0.9))
	if b <= 0 {
		lathe(c, axis, [][2]float64{{0, -h}, {r, -h}, {r, h}, {0, h}}, sides, col)
		return
	}
	k := 0.2929 // 1 - cos45
	lathe(c, axis, [][2]float64{{0, -h}, {r - b, -h}, {r - b*k, -h + b*k}, {r, -h + b}, {r, h - b}, {r - b*k, h - b*k}, {r - b, h}, {0, h}}, sides, col)
}

// tube — трубка радиуса r по ломаной (гладкие нормали, рамки без перекручивания), с торцами.
func tube(pts []V3, r float64, sides int, col color.RGBA, caps bool) {
	if len(pts) < 2 {
		return
	}
	if lim := 6 + int(r*220); sides > lim {
		sides = lim
	}
	if lodFar && sides > 6 {
		sides = 6
	}
	n := len(pts)
	tan := make([]V3, n)
	for i := 0; i < n; i++ {
		var t V3
		switch {
		case i == 0:
			t = pts[1].Sub(pts[0])
		case i == n-1:
			t = pts[n-1].Sub(pts[n-2])
		default:
			t = nrm(pts[i+1].Sub(pts[i])).Add(nrm(pts[i].Sub(pts[i-1])))
		}
		tan[i] = nrm(t)
	}
	up := V3{0, 1, 0}
	if math.Abs(tan[0].Y) > 0.9 {
		up = V3{1, 0, 0}
	}
	u := nrm(cross(tan[0], up))
	cs := circle(sides)
	prev := make([]V3, sides+1)
	prevN := make([]V3, sides+1)
	ring := func(i int, u V3) ([]V3, []V3) {
		v := cross(tan[i], u)
		p := make([]V3, sides+1)
		nn := make([]V3, sides+1)
		for k := 0; k <= sides; k++ {
			d := u.Mul(cs[2*k]).Add(v.Mul(cs[2*k+1]))
			p[k], nn[k] = pts[i].Add(d.Mul(r)), d
		}
		return p, nn
	}
	prev, prevN = ring(0, u)
	if caps {
		for k := 0; k < sides; k++ {
			triN(pts[0], prev[k+1], prev[k], tan[0].Mul(-1), tan[0].Mul(-1), tan[0].Mul(-1), col)
		}
	}
	for i := 1; i < n; i++ {
		// перенос рамки вдоль трубки (без скручивания)
		u = nrm(u.Sub(tan[i].Mul(u.Dot(tan[i]))))
		cur, curN := ring(i, u)
		for k := 0; k < sides; k++ {
			quadN(prev[k], prev[k+1], cur[k+1], cur[k], prevN[k], prevN[k+1], curN[k+1], curN[k], col)
		}
		prev, prevN = cur, curN
	}
	if caps {
		for k := 0; k < sides; k++ {
			triN(pts[n-1], prev[k], prev[k+1], tan[n-1], tan[n-1], tan[n-1], col)
		}
	}
}

// bez — кривая Безье через четыре точки (n отрезков).
func bez(a, b, c, d V3, n int) []V3 {
	out := make([]V3, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		m := 1 - t
		out = append(out, a.Mul(m*m*m).Add(b.Mul(3*m*m*t)).Add(c.Mul(3*m*t*t)).Add(d.Mul(t*t*t)))
	}
	return out
}

// hose — изогнутый шланг от a до b: выходит из a по направлению da, входит в b по db.
func hose(a, da, b, db V3, r float64, col color.RGBA) {
	l := b.Sub(a).Len() * 0.4
	tube(bez(a, a.Add(nrm(da).Mul(l)), b.Sub(nrm(db).Mul(l)), b, 12), r, 10, col, true)
}

// ellipsoid — гладкий эллипсоид.
func ellipsoid(c V3, rx, ry, rz float64, col color.RGBA) {
	st, sl := 8, 14
	if lodFar {
		st, sl = 5, 8
	}
	ct, cp := circle(2*st), circle(sl)
	pt := func(i, j int) (V3, V3) {
		sth, cth := ct[2*i+1], ct[2*i]
		u := V3{sth * cp[2*j], cth, sth * cp[2*j+1]}
		return V3{c.X + u.X*rx, c.Y + u.Y*ry, c.Z + u.Z*rz}, nrm(V3{u.X / rx, u.Y / ry, u.Z / rz})
	}
	for i := 0; i < st; i++ {
		for j := 0; j < sl; j++ {
			a, na := pt(i, j)
			b, nb := pt(i+1, j)
			cc, nc := pt(i+1, j+1)
			d, nd := pt(i, j+1)
			quadN(a, b, cc, d, na, nb, nc, nd, col)
		}
	}
}

// torus — тор вокруг оси axis: R — радиус кольца, r — толщина.
func torus(c V3, axis byte, R, r float64, segR, segr int, col color.RGBA) {
	if lim := 10 + int(R*220); segR > lim {
		segR = lim
	}
	if lim := 4 + int(r*300); segr > lim {
		segr = lim
	}
	if lodFar {
		segR, segr = segR/2+3, 5
	}
	cR, cr := circle(segR), circle(segr)
	pt := func(i, j int) (V3, V3) {
		ca, sa := cR[2*i], cR[2*i+1]
		cb, sb := cr[2*j], cr[2*j+1]
		n := axisPt(V3{}, axis, sb, ca*cb, sa*cb)
		p := axisPt(c, axis, r*sb, ca*(R+r*cb), sa*(R+r*cb))
		return p, n
	}
	for i := 0; i < segR; i++ {
		for j := 0; j < segr; j++ {
			a, na := pt(i, j)
			b, nb := pt(i+1, j)
			cc, nc := pt(i+1, j+1)
			d, nd := pt(i, j+1)
			quadN(a, b, cc, d, na, nb, nc, nd, col)
		}
	}
}

// coil — пружина: виток за витком вокруг оси y от y0 до y1.
func coil(c V3, R, r, y0, y1, turns float64, col color.RGBA) {
	n := int(turns * 14)
	if lodFar {
		n = int(turns * 7)
	}
	pts := make([]V3, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		a := t * turns * 2 * math.Pi
		pts = append(pts, V3{c.X + math.Cos(a)*R, c.Y + y0 + (y1-y0)*t, c.Z + math.Sin(a)*R})
	}
	tube(pts, r, 7, col, true)
}

// prism — плоская фигура (выпуклый многоугольник в плоскости uv) толщиной l вдоль оси;
// боковые стенки со сглаженными нормалями там, где угол мягкий.
func prism(c V3, axis byte, poly [][2]float64, l float64, col color.RGBA) {
	n := len(poly)
	if n < 3 {
		return
	}
	h := l / 2
	P := func(i int, a float64) V3 { return axisPt(c, axis, a, poly[(i+n)%n][0], poly[(i+n)%n][1]) }
	fwd := axisPt(V3{}, axis, 1, 0, 0)
	for i := 1; i+1 < n; i++ {
		triN(P(0, h), P(i, h), P(i+1, h), fwd, fwd, fwd, col)
		triN(P(0, -h), P(i+1, -h), P(i, -h), fwd.Mul(-1), fwd.Mul(-1), fwd.Mul(-1), col)
	}
	en := func(i int) V3 { // нормаль ребра i→i+1 (наружу)
		a, b := poly[(i+n)%n], poly[(i+1+n)%n]
		du, dv := b[0]-a[0], b[1]-a[1]
		cx, cy := 0.0, 0.0
		for _, p := range poly {
			cx += p[0]
			cy += p[1]
		}
		cx, cy = cx/float64(n), cy/float64(n)
		nu, nv := dv, -du
		if nu*(a[0]-cx)+nv*(a[1]-cy) < 0 {
			nu, nv = -nu, -nv
		}
		return nrm(axisPt(V3{}, axis, 0, nu, nv))
	}
	vn := func(i, edge int) V3 { // нормаль вершины i для ребра edge
		e0, e1 := en(i-1), en(i)
		if e0.Dot(e1) > 0.8 {
			return nrm(e0.Add(e1))
		}
		return en(edge)
	}
	for i := 0; i < n; i++ {
		na, nb := vn(i, i), vn(i+1, i)
		quadN(P(i, -h), P(i+1, -h), P(i+1, h), P(i, h), na, nb, nb, na, col)
	}
}

// roundPoly — многоугольник-«пилюля»: прямоугольник w×h со скруглёнными углами (для prism).
func roundPoly(w, h, r float64, seg int) [][2]float64 {
	r = math.Min(r, math.Min(w, h)/2)
	var out [][2]float64
	cs := [][2]float64{{w/2 - r, h/2 - r}, {-w/2 + r, h/2 - r}, {-w/2 + r, -h/2 + r}, {w/2 - r, -h/2 + r}}
	for k, c := range cs {
		for j := 0; j <= seg; j++ {
			a := (float64(k) + float64(j)/float64(seg)) * math.Pi / 2
			out = append(out, [2]float64{c[0] + math.Cos(a)*r, c[1] + math.Sin(a)*r})
		}
	}
	return out
}

// hexNut — шестигранная гайка/головка болта вдоль оси.
func hexNut(c V3, axis byte, r, l float64, col color.RGBA) {
	var poly [][2]float64
	for i := 0; i < 6; i++ {
		a := float64(i)*math.Pi/3 + math.Pi/6
		poly = append(poly, [2]float64{math.Cos(a) * r, math.Sin(a) * r})
	}
	prism(c, axis, poly, l, col)
}
