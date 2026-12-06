package main

import (
	"fmt"
	"image/color"
	"math"
)

// Зачистка кузова болгаркой прямо на машине.
//   - Кузов поделён на стороны: левый и правый борт (с дверями), передняя и задняя панели,
//     крыша, крышка багажника. Крылья и капот зачищаются на машине так же (или в тисках).
//   - Болгарка с лепестковым кругом, зажать ЛКМ и водить по кузову: где круг прошёл —
//     голый металл (пятна видно сразу). Зачистил сторону почти целиком — она вся металл.
//   - Покрасил машину — зачищенные стороны в краске и без ржавчины. Зачищен и покрашен
//     весь кузов — у машины ржавчины больше нет; незачищенные снятые детали остаются ржавыми
//     (PartState.Rust).

// BodyZone — сторона кузова (или деталь на машине) при зачистке.
type BodyZone struct {
	Sand  []byte `json:"sand,omitempty"`  // клетки: 1 — зачищено (пока не зачищена вся сторона)
	Bare  bool   `json:"bare,omitempty"`  // вся сторона — голый металл (до покраски)
	Fresh bool   `json:"fresh,omitempty"` // покрашена после зачистки: ржавчины нет
}

// sandSurf — поверхность, которую зачищают на машине: рамка (в координатах машины; у детали —
// в её позе, координаты те же), сетка клеток, где там металл и где дерево.
type sandSurf struct {
	key    string // сторона кузова или id детали
	f      workFrame
	nx, ny int
	metal  func(u, v float64) bool
	wood   func(u, v float64) bool // дерево: не ржавеет, шлифовать нечего (nil — его нет)
}

const (
	sandCell   = 0.1  // клетка зачистки кузова, м
	sandRadius = 0.09 // пятно лепесткового круга (с запасом), м
	sandDone   = 0.92 // зачищено столько — сторона целиком металл
)

var bodyZoneNames = map[string]string{
	"left": "Левый борт", "right": "Правый борт", "front": "Передняя панель",
	"rear": "Задняя панель", "roof": "Крыша", "deck": "Крышка багажника",
}

// onCarParts — детали кузова, которые зачищают, не снимая с машины.
var onCarParts = []string{"fender_fl", "fender_fr", "hood"}

// hasDeck — у кузова есть крышка багажника сверху (седан, купе).
func hasDeck(cd *CarData) bool {
	return !boxy(cd.Body) && !hatchBody(cd.Body) && cd.Body != "wagon" && cd.Body != "pickup"
}

// bodyZones — стороны кузова машины cd. Крыша фургона выше головы — её не достать
// (она очистится, когда зачистишь и покрасишь весь кузов).
func bodyZones(cd *CarData) []string {
	z := []string{"left", "right", "front", "rear"}
	if !boxy(cd.Body) {
		z = append(z, "roof")
	}
	if hasDeck(cd) {
		z = append(z, "deck")
	}
	return z
}

func sandName(key string) string {
	if n, ok := bodyZoneNames[key]; ok {
		return n
	}
	if d := PartByID[key]; d != nil {
		return d.Name
	}
	return key
}

func newSurf(key string, c, r, u, n V3, w, h float64, metal func(u, v float64) bool) sandSurf {
	nx := int(clamp(math.Round(w/sandCell), 4, 40))
	ny := int(clamp(math.Round(h/sandCell), 3, 24))
	return sandSurf{key: key, f: workFrame{C: c, R: r, U: u, N: n, Sz: V3{w, h, 0}}, nx: nx, ny: ny, metal: metal}
}

// sideWood — на борту машины cd в точке (z, y) дерево: у «Торвала» — плёнка на бортах кузова и
// дверях, у «Пайнвуда» — доски на дверях и задних крыльях.
func sideWood(cd *CarData, z, y float64) bool {
	var areas []woodArea
	switch {
	case longBed(cd):
		areas = []woodArea{n150BedWood, n150DoorWood}
	case isPinewood(cd):
		areas = append([]woodArea{pinewoodDoorF, pinewoodDoorR}, pinewoodQuarter...)
	}
	for _, a := range areas {
		if a.has(z, y) {
			return true
		}
	}
	return false
}

// surfFor — сторона кузова или деталь key машины cd.
func surfFor(cd *CarData, key string) (sandSurf, bool) {
	all := func(u, v float64) bool { return true }
	up := V3{0, 1, 0}
	if d := PartByID[key]; d != nil {
		h := d.S.Half()
		switch {
		case key == "hood":
			fw := V3{0, 0, 1}
			return newSurf(key, d.C.Add(V3{0, h.Y + 0.004, 0}), cross(fw, up), fw, up, d.S.X, d.S.Z, all), true
		case d.Shape == "fender":
			n := V3{sign(d.C.X), 0, 0}
			s := newSurf(key, d.C.Add(n.Mul(h.X)), cross(up, n), up, n, d.S.Z, d.S.Y, func(u, v float64) bool {
				m, w := workCellFor(cd, key, u, v)
				return m && !w // дерево не ржавеет — его не шлифуют
			})
			s.wood = func(u, v float64) bool { _, w := workCellFor(cd, key, u, v); return w }
			return s, true
		}
		return sandSurf{}, false
	}
	switch key {
	case "left", "right":
		sx := 1.0
		if key == "right" {
			sx = -1
		}
		z0, z1 := rearZ(cd), 0.72 // спереди — крыло (отдельная деталь)
		y0, y1 := 0.20, 0.85
		if boxy(cd.Body) {
			y1 = 1.85
		} else if cd.Body == "pickup" {
			y1 = math.Max(0.85, bedTop(cd))
		}
		n := V3{sx, 0, 0}
		r := cross(up, n)
		at := func(u, v float64) (z, y float64) { return (z0+z1)/2 + (u-0.5)*(z1-z0)*r.Z, y0 + v*(y1-y0) }
		metal := func(u, v float64) bool {
			z, y := at(u, v)
			if z > -1.53 && z < -0.86 && y < 0.56 {
				return false // задняя арка
			}
			if sideWood(cd, z, y) {
				return false // дерево не ржавеет
			}
			top := 0.85 // выше — стёкла
			switch {
			case boxy(cd.Body):
				if z < -0.30 || (y > 1.30 && z < 0.30) {
					top = 1.85
				}
			case cd.Body == "pickup" && z < cabBackZ(cd):
				top = bedTop(cd)
			}
			return y < top
		}
		s := newSurf(key, V3{sx * 0.81, (y0 + y1) / 2, (z0 + z1) / 2}, r, up, n, z1-z0, y1-y0, metal)
		if longBed(cd) || isPinewood(cd) {
			s.wood = func(u, v float64) bool { z, y := at(u, v); return sideWood(cd, z, y) }
		}
		return s, true
	case "front":
		// под фарами и решёткой (они — детали): нижняя полоса и края
		metal := func(u, v float64) bool {
			x, y := -0.78+u*1.56, 0.22+v*0.33
			return !(y > 0.45 && math.Abs(x) < 0.36)
		}
		return newSurf(key, V3{0, 0.385, 2.04}, V3{1, 0, 0}, up, V3{0, 0, 1}, 1.56, 0.33, metal), true
	case "rear":
		n := V3{0, 0, -1}
		wood := func(u, v float64) bool { return isPinewood(cd) && pinewoodTail.has((u-0.5)*1.56, 0.22+v*0.63) }
		metal := func(u, v float64) bool {
			x, y := math.Abs((u-0.5)*1.56), 0.22+v*0.63
			return !(x > 0.40 && x < 0.76 && y > 0.65 && y < 0.83) && !wood(u, v) // фонари, дерево
		}
		s := newSurf(key, V3{0, 0.535, rearZ(cd) + 0.01}, cross(up, n), up, n, 1.56, 0.63, metal)
		if isPinewood(cd) {
			s.wood = wood
		}
		return s, true
	case "roof":
		y, hw, z0, z1 := 1.32, 0.72, -0.97, 0.27
		switch {
		case boxy(cd.Body):
			y, hw, z0, z1 = 1.89, 0.80, -2.05, 0.32
		case cd.Body == "pickup":
			z0 = cabBackZ(cd)
		case cd.Body == "wagon":
			hw, z0 = 0.76, -2.04
		case hatchBody(cd.Body):
			hw, z0 = 0.74, -1.55
		}
		fw := V3{0, 0, 1}
		return newSurf(key, V3{0, y, (z0 + z1) / 2}, cross(fw, up), fw, up, 2*hw, z1-z0, all), true
	case "deck":
		if !hasDeck(cd) {
			return sandSurf{}, false
		}
		fw := V3{0, 0, 1}
		return newSurf(key, V3{0, 0.86, -1.575}, cross(fw, up), fw, up, 1.56, 0.85, all), true
	}
	return sandSurf{}, false
}

// cellAt — центр клетки (i, j) в долях (u, v).
func (s sandSurf) cellAt(i, j int) (float64, float64) {
	return (float64(i) + 0.5) / float64(s.nx), (float64(j) + 0.5) / float64(s.ny)
}

// coverage — сколько металла на поверхности уже зачищено (0..1).
func (s sandSurf) coverage(sand []byte) float64 {
	if len(sand) != s.nx*s.ny {
		return 0
	}
	n, done := 0, 0
	for j := 0; j < s.ny; j++ {
		for i := 0; i < s.nx; i++ {
			if !s.metal(s.cellAt(i, j)) {
				continue
			}
			n++
			if sand[j*s.nx+i] != 0 {
				done++
			}
		}
	}
	if n == 0 {
		return 1
	}
	return float64(done) / float64(n)
}

// zone — состояние стороны (создаётся при первой зачистке).
func (s *CarData) zone(key string) *BodyZone {
	if s.Zones == nil {
		s.Zones = map[string]*BodyZone{}
	}
	z := s.Zones[key]
	if z == nil {
		z = &BodyZone{}
		s.Zones[key] = z
	}
	return z
}

// zoneDone — сторона уже зачищена или покрашена по металлу.
func (s *CarData) zoneDone(key string) bool {
	z := s.Zones[key]
	return z != nil && (z.Bare || z.Fresh)
}

// bodyRestored — все стороны кузова зачищены и покрашены.
func (s *CarData) bodyRestored() bool {
	for _, k := range bodyZones(s) {
		if z := s.Zones[k]; z == nil || !z.Fresh {
			return false
		}
	}
	return true
}

// restoreBody — весь кузов зачищен и покрашен: у машины ржавчины нет. Детали, которые не
// чистили (сняты или стоят), остаются такими же ржавыми — каждую надо зачистить отдельно.
func (s *CarData) restoreBody() {
	for id, ps := range s.P {
		d := PartByID[id]
		if d == nil || d.View != ViewCar || id == "block" || ps.Fresh || ps.Bare {
			continue
		}
		ps.Rust = math.Max(ps.Rust, s.Rust)
	}
	s.Rust = 0
	s.Zones = nil
}

// ---------- работа болгаркой ----------

// sandHit — куда приходится круг болгарки на машине.
type sandHit struct {
	s     sandSurf
	pose  Pose // мировая поза рамки (машина, смятый передок или деталь)
	u, v  float64
	p     V3 // точка в мире
	dist  float64
	part  string // деталь (пусто — сторона кузова)
	block string // деталь, которая заслоняет это место (бампер): сначала снять её
	wood  bool   // круг на дереве: оно не ржавеет, шлифовать нечего
}

// openAt — точка p (в координатах машины) на стороне key — на открытой двери или крышке:
// там шлифовать нечего (открытая дверь — в стороне).
func openAt(cd *CarData, key string, p V3) bool {
	switch key {
	case "left", "right":
		door, rear := cd.DoorL, cd.DoorRL
		if key == "right" {
			door, rear = cd.DoorR, cd.DoorRR
		}
		if door > 0.03 && p.Z > -0.30 && p.Z < 0.70 && p.Y < 0.86 {
			return true
		}
		return fourDoor(cd.Body) && rear > 0.03 && p.Z > -0.90 && p.Z < -0.32 && p.Y < 0.86
	case "deck":
		return cd.TrunkOpen > 0.03
	case "rear":
		return cd.TrunkOpen > 0.03 && !hasDeck(cd) && p.Y > 0.6
	}
	return false
}

// dirTo — направление v из координат позы в мир.
func dirTo(p Pose, v V3) V3 { return p.ToWorld(v).Sub(p.ToWorld(V3{})) }

// carSandHit — что на своей машине под прицелом болгарки (в пределах вытянутой руки).
func (gm *Game) carSandHit() (sandHit, bool) {
	cd := &gm.st.CarData
	o, d := gm.camRay()
	best := sandHit{dist: 1.6}
	ok := false
	try := func(s sandSurf, pose Pose, part string) {
		lo := pose.ToLocal(o)
		ld := pose.ToLocal(o.Add(d)).Sub(lo)
		dn := ld.Dot(s.f.N)
		if dn > -1e-4 {
			return // смотрим на сторону изнутри или вдоль
		}
		t := s.f.C.Sub(lo).Dot(s.f.N) / dn
		if t <= 0 || t >= best.dist {
			return
		}
		p := lo.Add(ld.Mul(t))
		q := p.Sub(s.f.C)
		u, v := q.Dot(s.f.R)/s.f.Sz.X+0.5, q.Dot(s.f.U)/s.f.Sz.Y+0.5
		if u < 0 || u > 1 || v < 0 || v > 1 || (part == "" && openAt(cd, s.key, p)) {
			return
		}
		wood := false
		if !s.metal(u, v) {
			if s.wood == nil || !s.wood(u, v) {
				return // дыра (проём, арка, стекло) — круг проходит мимо
			}
			wood = true
		}
		best = sandHit{s: s, pose: pose, u: u, v: v, p: pose.ToWorld(p), dist: t, part: part, wood: wood}
		ok = true
	}
	cp := gm.car.Pose()
	for _, k := range bodyZones(cd) {
		s, _ := surfFor(cd, k)
		pose := cp
		if k == "front" {
			f := cd.Dent[0]
			pose = cp.Then(Pose{P: V3{0, -0.02 * f, -0.15 * f}}) // передок смят вместе с панелью
		}
		try(s, pose, "")
	}
	for _, id := range onCarParts {
		if !cd.In(id) {
			continue
		}
		if s, ok2 := surfFor(cd, id); ok2 {
			pose, _ := gm.partPose(PartByID[id])
			try(s, pose, id)
		}
	}
	if !ok {
		return best, false
	}
	// ближе к глазам другая деталь (бампер, фара), болт или вещь — до кузова не достать
	if t := gm.target; (t.Kind == TPart || t.Kind == TBolt || t.Kind == TItem) && t.ID != best.part && t.Dist < best.dist-0.03 {
		if t.Kind == TItem || PartByID[t.ID] == nil {
			return best, false
		}
		best.block = t.ID // подсказка: сними деталь — под ней тоже кузов
	}
	return best, true
}

// sandStatus — можно ли зачищать то, что под кругом; иначе — почему нет.
func (gm *Game) sandStatus(h sandHit) string {
	cd := &gm.st.CarData
	if h.part != "" {
		ps := cd.P[h.part]
		switch {
		case ps.Bare:
			return "уже чистый металл — покрась машину"
		case ps.Fresh:
			return "уже без ржавчины — зачищена и покрашена"
		}
		return ""
	}
	z := cd.Zones[h.s.key]
	switch {
	case z != nil && z.Bare:
		return "уже чистый металл — покрась машину"
	case z != nil && z.Fresh:
		return "уже без ржавчины — зачищена и покрашена"
	case cd.Rust < 0.01:
		return "кузов не ржавый — чистить нечего"
	}
	return ""
}

// carSandTick — болгарка в руках: ЛКМ по своей машине — зачистка. Возвращает, касается ли
// круг металла (для звука).
func (gm *Game) carSandTick(dt float64) bool {
	s := gm.st
	cd := &s.CarData
	gm.sandAim = nil
	gm.bodySparks = tickSparks(gm.bodySparks, dt)
	gm.sandShow = math.Max(0, gm.sandShow-dt)
	if s.Hand != "grinder" || gm.inCar {
		return false
	}
	h, ok := gm.carSandHit()
	if !ok {
		return false
	}
	gm.sandAim = &h
	if h.block != "" || h.wood || !mouseDownL() {
		return false
	}
	if s.Disc != 1 {
		gm.sandNote("Отрезным кругом кузов только испортишь. Поставь лепестковый круг (висит на полке, R по нему)")
		return false
	}
	if st := gm.sandStatus(h); st != "" {
		return false
	}
	z := cd.zone(h.s.key)
	if len(z.Sand) != h.s.nx*h.s.ny {
		z.Sand = make([]byte, h.s.nx*h.s.ny)
	}
	px, py := (h.u-0.5)*h.s.f.Sz.X, (h.v-0.5)*h.s.f.Sz.Y
	for j := 0; j < h.s.ny; j++ {
		for i := 0; i < h.s.nx; i++ {
			u, v := h.s.cellAt(i, j)
			if math.Hypot((u-0.5)*h.s.f.Sz.X-px, (v-0.5)*h.s.f.Sz.Y-py) < sandRadius && h.s.metal(u, v) {
				z.Sand[j*h.s.nx+i] = 1
			}
		}
	}
	fw := workFrame{C: h.p, R: dirTo(h.pose, h.s.f.R), U: dirTo(h.pose, h.s.f.U), N: dirTo(h.pose, h.s.f.N)}
	gm.bodySparks = emitSparksF(gm.bodySparks, h.p, fw, dt, true)
	gm.addDirt(dt * 0.3)
	gm.sandShow = 1.5
	if h.s.coverage(z.Sand) >= sandDone {
		gm.finishCarSand(h)
	}
	return true
}

// finishCarSand — сторона (деталь) зачищена до металла целиком.
func (gm *Game) finishCarSand(h sandHit) {
	cd := &gm.st.CarData
	gm.snd.Click(3)
	gm.achieve("sand")
	if h.part != "" {
		ps := cd.P[h.part]
		ps.Bare, ps.Cond, ps.Rust = true, 1, 0
		delete(cd.Zones, h.part)
		gm.Good("«" + sandName(h.part) + "»: зачищено до металла прямо на машине. Покрасишь машину — ржавчины на ней больше не будет")
		return
	}
	z := cd.zone(h.s.key)
	z.Bare, z.Fresh, z.Sand = true, false, nil
	done, all := 0, bodyZones(cd)
	for _, k := range all {
		if cd.zoneDone(k) {
			done++
		}
	}
	msg := fmt.Sprintf("«%s»: зачищено до металла. Кузов: %d из %d. ", sandName(h.s.key), done, len(all))
	if done == len(all) {
		msg += "Весь кузов — металл! Покрась машину (мастерская или баллончик) — и ржавчины больше не будет"
	} else {
		msg += "Зачисти весь кузов и покрась — ржавчины больше не будет"
	}
	gm.Good(msg)
}

// sandNote — подсказка при зачистке не чаще раза в несколько секунд.
func (gm *Game) sandNote(msg string) {
	if gm.sandNoteMsg == msg && gm.frame-gm.sandNoteAt < 240 {
		return
	}
	gm.sandNoteMsg, gm.sandNoteAt = msg, gm.frame
	gm.Warn(msg)
}

// ---------- отрисовка ----------

// curSandPart — деталь, которую сейчас рисует drawPartFor ("" — кузов).
var curSandPart string

// bodyZoneOf — к какой стороне кузова относится панель min..max (в координатах машины).
func bodyZoneOf(cd *CarData, min, max V3) string {
	c, sz := min.Add(max).Mul(0.5), max.Sub(min)
	switch {
	case sz.X <= 0.07 && c.X > 0.6:
		return "left"
	case sz.X <= 0.07 && c.X < -0.6:
		return "right"
	case sz.Z <= 0.07 && c.Z > 1.9:
		return "front"
	case sz.Z <= 0.08 && c.Z < rearZ(cd)+0.15:
		return "rear"
	case sz.Y <= 0.07 && c.Y > 1.2:
		return "roof"
	case sz.Y <= 0.07 && c.Y > 0.8 && c.Z < -1.0:
		return "deck"
	}
	return ""
}

func axisOf(v V3) (int, float64) {
	switch {
	case math.Abs(v.X) > 0.5:
		return 0, sign(v.X)
	case math.Abs(v.Y) > 0.5:
		return 1, sign(v.Y)
	}
	return 2, sign(v.Z)
}

func comp(v V3, i int) float64 {
	switch i {
	case 0:
		return v.X
	case 1:
		return v.Y
	}
	return v.Z
}

func setComp(v *V3, i int, x float64) {
	switch i {
	case 0:
		v.X = x
	case 1:
		v.Y = x
	default:
		v.Z = x
	}
}

// drawSandPatches — зачищенные места на панели min..max: голый металл поверх краски.
func drawSandPatches(cd *CarData, key string, min, max V3) {
	if key == "" || !lodHi || bareMetal || viseSandK > 0 {
		return
	}
	z := cd.Zones[key]
	if z == nil || len(z.Sand) == 0 {
		return
	}
	s, ok := surfFor(cd, key)
	if !ok || len(z.Sand) != s.nx*s.ny {
		return
	}
	col := shade(bareCol, 1.05)
	withMat(matSteel, 0, func() {
		cellQuads(s, z.Sand, min, max, 0.0015, func(a, b, c, d V3) { quad(a, b, c, d, col) })
	})
}

// cellQuads — отмеченные клетки поверхности s на панели min..max: по четырёхугольнику на
// клетку (обрезанному по панели), на out над гранью.
func cellQuads(s sandSurf, cells []byte, min, max V3, out float64, emit func(a, b, c, d V3)) {
	f := s.f
	an, sn := axisOf(f.N)
	ar, sr := axisOf(f.R)
	au, su := axisOf(f.U)
	face := comp(max, an) + out
	if sn < 0 {
		face = comp(min, an) - out
	}
	// клетка (доли) → отрезок вдоль оси панели, обрезанный по панели → снова доли
	clip := func(a0, a1 float64, ax int, sg, size, c float64) (float64, float64, bool) {
		x0, x1 := c+sg*(a0-0.5)*size, c+sg*(a1-0.5)*size
		lo, hi := math.Max(math.Min(x0, x1), comp(min, ax)), math.Min(math.Max(x0, x1), comp(max, ax))
		if hi-lo < 1e-4 {
			return 0, 0, false
		}
		b0, b1 := (lo-c)/(sg*size)+0.5, (hi-c)/(sg*size)+0.5
		return math.Min(b0, b1), math.Max(b0, b1), true
	}
	at := func(u, v float64) V3 {
		p := f.C.Add(f.R.Mul((u - 0.5) * f.Sz.X)).Add(f.U.Mul((v - 0.5) * f.Sz.Y))
		setComp(&p, an, face)
		return p
	}
	for j := 0; j < s.ny; j++ {
		for i := 0; i < s.nx; i++ {
			if cells[j*s.nx+i] == 0 {
				continue
			}
			u0, u1, ok1 := clip(float64(i)/float64(s.nx), float64(i+1)/float64(s.nx), ar, sr, f.Sz.X, comp(f.C, ar))
			v0, v1, ok2 := clip(float64(j)/float64(s.ny), float64(j+1)/float64(s.ny), au, su, f.Sz.Y, comp(f.C, au))
			if !ok1 || !ok2 {
				continue
			}
			emit(at(u0, v0), at(u1, v0), at(u1, v1), at(u0, v1))
		}
	}
}

// drawCarSandHUD — болгарка наведена на машину: что зачищаем, сколько, карта зачистки.
func (gm *Game) drawCarSandHUD() {
	h := gm.sandAim
	if h == nil || gm.st.Hand != "grinder" {
		return
	}
	cd := &gm.st.CarData
	key := h.s.key
	var sand []byte
	if z := cd.Zones[key]; z != nil {
		sand = z.Sand
	}
	done := 0
	all := bodyZones(cd)
	for _, k := range all {
		if cd.zoneDone(k) {
			done++
		}
	}
	line1 := fmt.Sprintf("Зачистка «%s» · %d%%", sandName(key), int(h.s.coverage(sand)*100))
	line2 := fmt.Sprintf("Зажми ЛКМ и води болгаркой · кузов зачищен: %d из %d", done, len(all))
	if h.block != "" {
		line1 = "«" + sandName(key) + "»: мешает «" + sandName(h.block) + "»"
		line2 = "Сними эту деталь ключом — под ней тоже надо зачистить"
	} else if h.wood {
		line1 = "«" + sandName(key) + "»: дерево — оно не ржавеет"
		line2 = "Шлифуй только металл вокруг"
	} else if st := gm.sandStatus(*h); st != "" {
		line1 = "«" + sandName(key) + "»: " + st
	} else if gm.st.Disc != 1 {
		line2 = "Нужен лепестковый круг (на полке, R по нему)"
	}
	cx := ScreenW / 2
	w := math.Max(txtW(line1, 20), txtW(line2, 16)) + 40
	// выше подсказок «F — сесть в машину» и стенда
	rect(cx-w/2, ScreenH-226, w, 56, color.RGBA{20, 22, 28, 220})
	txtC(line1, cx, ScreenH-221, 20, color.RGBA{255, 230, 150, 255})
	txtC(line2, cx, ScreenH-195, 16, colInfo)
	if gm.sandShow <= 0 || len(sand) != h.s.nx*h.s.ny {
		return
	}
	// карта зачистки стороны
	s := h.s
	cell := math.Min(150/float64(s.nx), 110/float64(s.ny))
	x0, y0 := ScreenW-20-cell*float64(s.nx), 150.0 // под голодом и нуждой
	rect(x0-6, y0-26, cell*float64(s.nx)+12, cell*float64(s.ny)+32, color.RGBA{20, 22, 28, 200})
	txt("Зачищено", x0, y0-22, 15, colInfo)
	for j := 0; j < s.ny; j++ {
		for i := 0; i < s.nx; i++ {
			if !s.metal(s.cellAt(i, j)) {
				if s.wood != nil && s.wood(s.cellAt(i, j)) {
					rect(x0+float64(i)*cell, y0+float64(s.ny-1-j)*cell, cell-1, cell-1, color.RGBA{150, 100, 56, 255}) // дерево
				}
				continue
			}
			col := color.RGBA{120, 70, 45, 255}
			if sand[j*s.nx+i] != 0 {
				col = color.RGBA{190, 194, 200, 255}
			}
			rect(x0+float64(i)*cell, y0+float64(s.ny-1-j)*cell, cell-1, cell-1, col)
		}
	}
}
