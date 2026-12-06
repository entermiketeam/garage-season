package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Работа у тисков (R по тискам с болгаркой или маркером в руках): камера смотрит на тиски,
// курсор мыши — это инструмент.
//   - Лист в тисках: маркером рисуешь контур детали (ЛКМ — вести линию, замкни её у начала,
//     ПКМ — стереть), потом болгаркой с отрезным кругом ведёшь по линии — пропил идёт вслед за
//     курсором. Когда контур пропилен, деталь готова и ложится на верстак.
//   - Деталь в тисках: болгаркой с лепестковым кругом водишь по детали — краска и ржавчина
//     снимаются до чистого металла, деталь становится целой. Покрасишь вместе с машиной — она
//     так и останется без ржавчины (rust.go). На дереве («Торвал») ржавчины нет и чистить нечего.
//   - Блок двигателя в тиски не влезает — его чистят прямо на стенде (R по блоку с болгаркой).

type FabJob struct {
	Kind    string       `json:"kind"`              // какая своя деталь: c_spoiler, c_lip, c_flaps, c_badge
	Outline [][2]float64 `json:"outline,omitempty"` // контур маркером (координаты на листе, м)
	Cut     float64      `json:"cut,omitempty"`     // сколько пропилено по контуру, м
}

const (
	sheetW, sheetH = 0.5, 0.34 // открытая часть листа над губками тисков
	jawTop         = 0.16      // верх губок над верстаком
	jawFace        = -0.0055   // рабочая плоскость неподвижной губки (в координатах тисков)
)

// viseSandK — насколько зачищена деталь в тисках (для отрисовки по ходу работы).
var viseSandK float64

type spark struct {
	P, V    V3
	T, Life float64
	Dust    bool
	Col     color.RGBA
	PrevP   V3
}

type benchState struct {
	sand      []bool
	wood      []bool // дерево — там ржавчины нет, шлифовать нечего
	hole      []bool // дыра (арка колеса у крыла) — металла нет
	nx, ny    int
	stroke    [][2]float64
	drawing   bool
	spin, rpm float64
	contact   bool
	toolP     V3 // где инструмент касается работы (мир)
	toolOK    bool
	sparks    []spark
	warned    bool
	done      bool
}

// sandable — эту деталь можно шлифовать (металл, а не резина, стекло или электрика).
func sandable(id string) bool {
	if isGlass(id) {
		return false
	}
	for _, p := range []string{"wheel_", "slick_", "spark", "wbar_wheel"} {
		if strings.HasPrefix(id, p) {
			return false
		}
	}
	switch id {
	case "oil_filter", "air_filter", "head_gasket", "fan_belt", "clutch_disc", "battery", "seat",
		"rad_hoses", "wiring", "fuel_line", "steering_wheel", "headlight_l", "headlight_r":
		return false
	}
	return true
}

// fabKinds — что можно вырезать из листа.
var fabKinds = []struct{ ID, Hint string }{
	{"c_spoiler", "рисуешь профиль крыла сбоку — он вытянется на всю ширину багажника"},
	{"c_lip", "рисуешь сплиттер сверху — он встанет под передний бампер"},
	{"c_flaps", "рисуешь брызговик — их будет два, за задними колёсами"},
	{"c_badge", "рисуешь шильдик — он встанет на решётку радиатора"},
}

func (gm *Game) fabKindItems() []MenuItem {
	s := gm.st
	var out []MenuItem
	for _, k := range fabKinds {
		k := k
		d := PartByID[k.ID]
		right := "лист бесплатно"
		if !s.P[k.ID].Missing {
			right = "уже есть"
		}
		out = append(out, MenuItem{d.Name + " — " + k.Hint, right, func() bool {
			if !s.P[k.ID].Missing {
				gm.Warn("«" + d.Name + "» у тебя уже есть. Новую можно вырезать, когда старую выбросишь в мусорку")
				return false
			}
			if s.Vise != "" {
				gm.Warn("Тиски заняты")
				return true
			}
			s.Vise = "sheet"
			s.Fab = &FabJob{Kind: k.ID}
			gm.snd.Click(4)
			gm.Good("Лист зажат в тисках. Возьми маркер с полки и R по тискам — нарисуй контур «" + d.Name + "»")
			return true
		}})
	}
	return out
}

// ---------- геометрия тисков ----------

func (gm *Game) viseOrigin() V3 {
	G := gm.world.G
	return V3{G.X + viseO.X, viseO.Y, G.Z + viseO.Z}
}

// viseGap — раствор губок под то, что зажато.
func (gm *Game) viseGap() float64 {
	s := gm.st
	switch {
	case s.Vise == "sheet":
		return 0.002
	case s.Vise != "":
		_, sz := workAxes(PartByID[s.Vise].S)
		return math.Min(sz.Z, 0.14)
	}
	return 0.03
}

// workAxes — как зажать деталь: самая длинная сторона — поперёк (x), средняя — вверх (y),
// самая тонкая — между губками (z). Возвращает матрицу поворота и размеры в тисках.
func workAxes(s V3) ([9]float64, V3) {
	dims := []float64{s.X, s.Y, s.Z}
	idx := []int{0, 1, 2}
	// сортировка по убыванию
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if dims[idx[j]] > dims[idx[i]] {
				idx[i], idx[j] = idx[j], idx[i]
			}
		}
	}
	// local axis idx[0] → world x, idx[1] → y, idx[2] → z
	var m [9]float64 // строки — мировые оси, столбцы — локальные
	for w, l := range idx {
		m[w*3+l] = 1
	}
	return m, V3{dims[idx[0]], dims[idx[1]], dims[idx[2]]}
}

// workBox — центр и размеры того, что зажато (мир).
func (gm *Game) workBox() (V3, V3) {
	O := gm.viseOrigin()
	s := gm.st
	g := gm.viseGap()
	zc := O.Z + jawFace + g/2
	if s.Vise == "sheet" {
		return V3{O.X, O.Y + jawTop + sheetH/2 - 0.02, zc}, V3{sheetW, sheetH + 0.04, 0.002}
	}
	_, sz := workAxes(PartByID[s.Vise].S)
	grip := math.Min(0.03, sz.Y*0.25)
	return V3{O.X, O.Y + jawTop - grip + sz.Y/2, zc}, sz
}

// workFrame — что шлифуем: центр, оси (вправо, вверх, к камере) и размеры вдоль них.
type workFrame struct {
	C, R, U, N V3
	Sz         V3
}

func (f workFrame) at(x, y, z float64) V3 {
	return f.C.Add(f.R.Mul(x)).Add(f.U.Mul(y)).Add(f.N.Mul(z))
}

// benchFrame — деталь в тисках или блок на стенде.
func (gm *Game) benchFrame() workFrame {
	if gm.benchBlock {
		return gm.blockFrame()
	}
	c, sz := gm.workBox()
	return workFrame{c, V3{1, 0, 0}, V3{0, 1, 0}, V3{0, 0, 1}, sz}
}

// blockFrame — блок на стенде: шлифуем бок, который смотрит в гараж (к −x).
func (gm *Game) blockFrame() workFrame {
	p := gm.standPose()
	cr, sr := math.Abs(math.Cos(p.R)), math.Abs(math.Sin(p.R))
	w := blockS.X*cr + blockS.Y*sr // повёрнут на стенде — ширина и высота меняются местами
	h := blockS.X*sr + blockS.Y*cr
	return workFrame{C: p.ToWorld(blockC), R: V3{0, 0, 1}, U: V3{0, 1, 0}, N: V3{-1, 0, 0}, Sz: V3{blockS.Z, h, w}}
}

// benchID — что сейчас чистим.
func (gm *Game) benchID() string {
	if gm.benchBlock {
		return "block"
	}
	return gm.st.Vise
}

// blockOnStand — двигатель стоит на стенде (не в машине и не на тали).
func (gm *Game) blockOnStand() bool {
	s := gm.st
	return !s.In("block") && !s.P["block"].Missing && gm.held != "block"
}

// viseAxes — как деталь стоит в тисках. Крыло — наружной стороной к себе (поворотом, не
// зеркалом: у «Торвала» на нём дерево и буквы), остальное — как workAxes.
func viseAxes(id string) ([9]float64, V3) {
	d := PartByID[id]
	m, sz := workAxes(d.S)
	if d.Shape == "fender" {
		sx := sign(d.C.X)
		// поворот вокруг y на −90°·sx: длина крыла (z) — поперёк тисков, наружу (sx·x) — к себе
		m = [9]float64{0, 0, -sx, 0, 1, 0, sx, 0, 0}
	}
	return m, sz
}

// workCell — что в клетке зачистки (u, v — доли ширины и высоты детали в тисках):
// есть ли там металл и не дерево ли это.
func (gm *Game) workCell(id string, u, v float64) (metal, wood bool) {
	return workCellFor(&gm.st.CarData, id, u, v)
}

func workCellFor(cd *CarData, id string, u, v float64) (metal, wood bool) {
	d := PartByID[id]
	if d == nil || d.Shape != "fender" {
		return true, false
	}
	sx := sign(d.C.X)
	y := d.C.Y + (v-0.5)*d.S.Y
	z := d.C.Z - sx*(u-0.5)*d.S.Z
	if y < 0.56 && z > 0.92 && z < 1.58 {
		return false, false // арка колеса
	}
	if longBed(cd) && n150FenderWood.has(z, y) {
		return true, true // плёнка «под дерево» в хроме: не ржавеет
	}
	return true, false
}

// sheetPoint — точка листа (u вправо от левого края, v вверх от губок) в мире.
func (gm *Game) sheetPoint(u, v float64) V3 {
	O := gm.viseOrigin()
	return V3{O.X - sheetW/2 + u, O.Y + jawTop + v, O.Z + jawFace + 0.001 + 0.0012}
}

// viseAt — прицел на тиски или на то, что в них.
func (gm *Game) viseAt(o, d V3) (Target, bool) {
	O := gm.viseOrigin()
	best := Target{Dist: reach}
	ok := false
	if t, hit := rayBox(o, d, O.Add(V3{0, 0.09, 0.02}), V3{0.1, 0.09, 0.14}); hit && t < best.Dist {
		best, ok = Target{Kind: TFix, ID: "vise", Dist: t}, true
	}
	if gm.st.Vise != "" {
		c, sz := gm.workBox()
		if t, hit := rayBox(o, d, c, sz.Mul(0.5).Add(V3{0.01, 0.01, 0.01})); hit && t < best.Dist {
			best, ok = Target{Kind: TFix, ID: "vise", Dist: t}, true
		}
	}
	return best, ok
}

// ---------- режим работы у тисков ----------

// startBlockBench — R по блоку на стенде с болгаркой: чистить блок прямо на стенде.
func (gm *Game) startBlockBench() {
	s := gm.st
	switch {
	case s.Hand != "grinder":
		gm.Warn("Блок чистят болгаркой с лепестковым кругом (болгарка — на полке над верстаком)")
		return
	case s.Disc == 0:
		gm.Warn("Отрезным кругом блок только испортишь. Поставь лепестковый круг (висит на полке, R по нему)")
		return
	case !gm.blockOnStand():
		gm.Warn("Блок чистят на стенде — сними двигатель с машины")
		return
	}
	gm.benchBlock = true
	gm.startBench()
}

func (gm *Game) startBench() {
	s := gm.st
	id := gm.benchID()
	defer func() {
		if gm.bench == nil {
			gm.benchBlock = false // не начали — и блок не чистим
		}
	}()
	switch {
	case id == "sheet" && s.Hand == "grinder" && (s.Fab == nil || len(s.Fab.Outline) == 0):
		gm.Warn("Сначала нарисуй на листе контур маркером (маркер — на полке, в стакане)")
		return
	case id != "sheet" && s.Hand == "marker":
		gm.Warn("Маркером рисуют на листе. Деталь зачищают болгаркой с лепестковым кругом")
		return
	case id != "sheet" && !sandable(id):
		gm.Warn("«" + PartByID[id].Name + "» — не металл (резина, ткань, стекло или электрика). Шлифовать нельзя")
		return
	case id != "sheet" && s.Hand == "grinder" && s.Disc == 0:
		gm.Warn("Отрезным кругом деталь только испортишь. Поставь лепестковый круг (висит на полке, R по нему)")
		return
	case id == "sheet" && s.Hand == "grinder" && s.Disc == 1:
		gm.Warn("Лепестковым кругом лист не разрезать — поставь отрезной (висит на полке, R по нему)")
		return
	}
	b := &benchState{}
	if id != "sheet" {
		sz := gm.benchFrame().Sz
		b.nx = int(clamp(math.Round(sz.X/0.03), 6, 40))
		b.ny = int(clamp(math.Round(sz.Y/0.03), 4, 40))
		n := b.nx * b.ny
		b.sand, b.wood, b.hole = make([]bool, n), make([]bool, n), make([]bool, n)
		bare := s.P[id].Bare
		for j := 0; j < b.ny; j++ {
			for i := 0; i < b.nx; i++ {
				k := j*b.nx + i
				metal, wood := gm.workCell(id, (float64(i)+0.5)/float64(b.nx), (float64(j)+0.5)/float64(b.ny))
				b.hole[k], b.wood[k] = !metal, wood
				b.sand[k] = bare || !metal || wood // на дереве и в дыре чистить нечего
			}
		}
	}
	gm.bench = b
	gm.setCursor(false)
	gm.snd.Click(2)
	switch {
	case s.Hand == "marker" && len(s.Fab.Outline) > 0:
		gm.Msg("Контур уже нарисован. ПКМ — стереть и нарисовать заново, R — отойти")
	case s.Hand == "marker":
		gm.Msg("Зажми ЛКМ и веди маркером по листу. Замкни контур у начала линии. ПКМ — стереть, R — отойти")
	case id == "sheet":
		gm.Msg("Зажми ЛКМ и веди болгаркой по линии маркера — от начала контура (зелёная метка). R — отойти")
	case gm.benchBlock:
		gm.Msg("Зажми ЛКМ и води болгаркой по блоку, пока не станет чистым металлом. R — отойти")
	default:
		gm.Msg("Зажми ЛКМ и води болгаркой по детали, пока не станет чистым металлом. R — отойти")
	}
}

func (gm *Game) stopBench() {
	gm.benchBlock = false
	if gm.bench == nil {
		return
	}
	gm.bench = nil
	gm.snd.SetGrinder(0, 0)
	gm.setCursor(true)
}

// benchCamera — камера у тисков.
func (gm *Game) benchCamera() (V3, V3) {
	if gm.st.Vise == "sheet" && !gm.benchBlock {
		c, _ := gm.workBox()
		return c.Add(V3{0.0, 0.2, 0.78}), c
	}
	f := gm.benchFrame()
	dist := math.Max(0.6, math.Max(f.Sz.X, f.Sz.Y)*1.15+0.35)
	return f.C.Add(f.N.Mul(dist)).Add(f.U.Mul(dist * 0.28)), f.C
}

// debugCursor, debugLMB — только для снимков экрана: курсор и зажатая ЛКМ без мыши.
var (
	debugCursor *[2]float64
	debugLMB    bool
)

func mouseDownL() bool { return debugLMB || rl.IsMouseButtonDown(rl.MouseButtonLeft) }

// benchRay — луч из камеры через курсор.
func (gm *Game) benchRay() (V3, V3) {
	mp := rl.GetMousePosition()
	if debugCursor != nil {
		mp = rl.NewVector2(float32(debugCursor[0]), float32(debugCursor[1]))
	}
	ray := rl.GetMouseRay(mp, gm.camera())
	return V3{float64(ray.Position.X), float64(ray.Position.Y), float64(ray.Position.Z)},
		V3{float64(ray.Direction.X), float64(ray.Direction.Y), float64(ray.Direction.Z)}
}

// rayZ — пересечение луча с плоскостью z = const.
func rayZ(o, d V3, z float64) (V3, bool) {
	if math.Abs(d.Z) < 1e-6 {
		return V3{}, false
	}
	t := (z - o.Z) / d.Z
	if t <= 0 {
		return V3{}, false
	}
	return o.Add(d.Mul(t)), true
}

func (gm *Game) updateBench(dt float64) {
	s := gm.st
	b := gm.bench
	gone := s.Vise == ""
	if gm.benchBlock {
		gone = !gm.blockOnStand()
	}
	if rl.IsKeyPressed(rl.KeyR) || rl.IsKeyPressed(rl.KeyTab) || gone || s.Hand == "" {
		gm.stopBench()
		return
	}
	ld := mouseDownL()
	rp := rl.IsMouseButtonPressed(rl.MouseButtonRight)
	o, d := gm.benchRay()
	var p V3
	var ok bool
	if s.Vise == "sheet" && !gm.benchBlock {
		p, ok = rayZ(o, d, gm.sheetPoint(0, 0).Z)
	} else {
		p, ok = gm.benchFrame().hit(o, d)
	}
	b.toolP, b.toolOK = p, ok
	b.contact = false
	// болгарка: раскрутка и звук
	running := s.Hand == "grinder" && ld
	b.rpm = approach(b.rpm, b2f(running), dt*3)
	b.spin += b.rpm * dt * 70
	defer func() {
		load := 0.0
		if b.contact {
			load = 1
		}
		gm.snd.SetGrinder(b.rpm, load)
	}()
	b.sparks = tickSparks(b.sparks, dt)
	if s.Vise == "sheet" && !gm.benchBlock {
		gm.benchSheet(dt, p, ok, ld, rp)
		return
	}
	gm.benchSand(dt, p, ok && running)
}

// hit — где луч касается рабочей стороны (плоскость перед деталью).
func (f workFrame) hit(o, d V3) (V3, bool) {
	q := f.at(0, 0, f.Sz.Z/2)
	dn := d.Dot(f.N)
	if math.Abs(dn) < 1e-6 {
		return V3{}, false
	}
	t := q.Sub(o).Dot(f.N) / dn
	if t <= 0 {
		return V3{}, false
	}
	return o.Add(d.Mul(t)), true
}

// benchSand — зачистка детали лепестковым кругом: круг в точке p (мир), on — крутится и прижат.
func (gm *Game) benchSand(dt float64, p V3, on bool) {
	s := gm.st
	b := gm.bench
	if !on || b.done {
		return
	}
	f := gm.benchFrame()
	sz := f.Sz
	px, py := p.Sub(f.C).Dot(f.R), p.Sub(f.C).Dot(f.U) // точка круга в координатах детали
	u, v := px/sz.X+0.5, py/sz.Y+0.5
	if u < -0.05 || u > 1.05 || v < -0.05 || v > 1.05 {
		return
	}
	b.contact = true
	r := 0.06 // радиус круга с запасом, м
	for j := 0; j < b.ny; j++ {
		for i := 0; i < b.nx; i++ {
			cx := ((float64(i)+0.5)/float64(b.nx) - 0.5) * sz.X
			cy := ((float64(j)+0.5)/float64(b.ny) - 0.5) * sz.Y
			if math.Hypot(cx-px, cy-py) < r {
				b.sand[j*b.nx+i] = true
			}
		}
	}
	b.sparks = emitSparksF(b.sparks, p, f, dt, true)
	gm.addDirt(dt * 0.3)
	if sandCoverage(b) >= 0.92 {
		b.done = true
		id := gm.benchID()
		ps := s.P[id]
		was := ps.Cond
		ps.Cond, ps.Bare, ps.Rust = 1, true, 0 // зачищенная деталь — как новая
		delete(s.Zones, id)                    // начатая на машине зачистка — уже не нужна
		gm.snd.Click(3)
		gm.achieve("sand")
		tail := "Покрасишь вместе с машиной — ржавчины на ней больше не будет"
		if PartByID[id].View == ViewEngine || id == "block" {
			tail = "Мотор не красят — так и останется чистым металлом"
		}
		gm.Good(fmt.Sprintf("«%s»: зачищено до металла — ни краски, ни ржавчины. Состояние %d%% → 100%%. %s", PartByID[id].Name, int(was*100+0.5), tail))
	}
}

func sandCoverage(b *benchState) float64 {
	if len(b.sand) == 0 {
		return 0
	}
	n := 0
	for _, v := range b.sand {
		if v {
			n++
		}
	}
	return float64(n) / float64(len(b.sand))
}

// benchSheet — маркер и пропил по листу.
func (gm *Game) benchSheet(dt float64, p V3, ok, ld, rp bool) {
	s := gm.st
	b := gm.bench
	f := s.Fab
	if f == nil {
		f = &FabJob{Kind: "c_badge"}
		s.Fab = f
	}
	O := gm.viseOrigin()
	u := p.X - (O.X - sheetW/2)
	v := p.Y - (O.Y + jawTop)
	inside := ok && u > 0.015 && u < sheetW-0.015 && v > 0.015 && v < sheetH-0.01
	if s.Hand == "marker" {
		if rp {
			if f.Cut > 0 {
				gm.Warn("Пропил уже начат — контур не стереть")
			} else if len(f.Outline) > 0 || len(b.stroke) > 0 {
				f.Outline, b.stroke, b.drawing = nil, nil, false
				gm.Msg("Контур стёрт")
			}
			return
		}
		if len(f.Outline) > 0 {
			if ld && !b.warned {
				b.warned = true
				gm.Msg("Контур готов. Возьми болгарку с отрезным кругом и режь по линии (ПКМ — стереть)")
			}
			return
		}
		if ld && inside {
			if !b.drawing {
				b.drawing, b.stroke = true, [][2]float64{{u, v}}
			} else if l := b.stroke[len(b.stroke)-1]; math.Hypot(u-l[0], v-l[1]) > 0.005 {
				b.stroke = append(b.stroke, [2]float64{u, v})
			}
			return
		}
		if b.drawing && !ld {
			b.drawing = false
			gm.finishStroke()
		}
		return
	}
	// болгарка с отрезным кругом: пропил идёт за курсором по линии
	if !ld || !inside || len(f.Outline) < 3 {
		return
	}
	path := closedPath(f.Outline)
	L := pathLen(path)
	cur := pathAt(path, f.Cut)
	if math.Hypot(u-cur[0], v-cur[1]) > 0.035 {
		if !b.warned {
			b.warned = true
			gm.Msg("Веди круг по линии от зелёной метки — пропил идёт за курсором")
		}
		return
	}
	b.contact = true
	// куда курсор ближе всего на ближайших 6 см пути
	best, bestD := f.Cut, 1e9
	for s2 := f.Cut; s2 <= math.Min(L, f.Cut+0.06); s2 += 0.002 {
		q := pathAt(path, s2)
		if dd := math.Hypot(u-q[0], v-q[1]); dd < bestD {
			best, bestD = s2, dd
		}
	}
	if bestD < 0.022 && best > f.Cut {
		f.Cut = math.Min(best, f.Cut+0.18*dt)
	}
	b.sparks = emitSparks(b.sparks, gm.sheetPoint(cur[0], cur[1]), dt, false)
	gm.addDirt(dt * 0.2)
	if f.Cut >= L-0.003 {
		gm.finishFab()
	}
}

// finishStroke — линия маркера закончена: замкнута — контур готов.
func (gm *Game) finishStroke() {
	s := gm.st
	b := gm.bench
	st := b.stroke
	b.stroke = nil
	if len(st) < 8 || pathLen(st) < 0.25 {
		gm.Warn("Слишком маленький контур — нарисуй деталь крупнее")
		return
	}
	a, z := st[0], st[len(st)-1]
	if math.Hypot(a[0]-z[0], a[1]-z[1]) > 0.06 {
		gm.Warn("Контур не замкнут — доведи линию обратно к началу (не отпуская ЛКМ)")
		return
	}
	poly := resamplePath(closedPath(st), 64)
	if !simplePoly(poly) {
		gm.Warn("Линия пересекает сама себя — нарисуй контур без петель")
		return
	}
	if math.Abs(polyArea(poly)) < 0.004 {
		gm.Warn("Слишком узкий контур — деталь из него не выйдет")
		return
	}
	s.Fab.Outline = poly
	gm.snd.Click(4)
	gm.Good("Контур готов! Теперь болгарка с отрезным кругом — режь по линии от зелёной метки")
}

// finishFab — контур пропилен: своя деталь готова и ложится на верстак.
func (gm *Game) finishFab() {
	s := gm.st
	f := s.Fab
	d := PartByID[f.Kind]
	if s.Custom == nil {
		s.Custom = map[string][][2]float64{}
	}
	s.Custom[f.Kind] = append([][2]float64(nil), f.Outline...)
	ps := s.P[f.Kind]
	ps.Missing, ps.In, ps.Cond, ps.Bare = false, false, 1, true
	ps.Bolts = make([]int, d.Bolts)
	G := gm.world.G
	s.Items[f.Kind] = &Item{P: V3{G.X + 1.9, 0.9 + d.S.Y/2 + 0.005, G.Z - 4.9}}
	s.Vise, s.Fab = "", nil
	gm.stopBench()
	gm.snd.Click(3)
	gm.achieve("fab")
	gm.Good("Готово! «" + d.Name + "» вырезана и лежит на верстаке. Неси на машину и прикручивай")
}

// ---------- искры ----------

func emitSparks(sp []spark, p V3, dt float64, sanding bool) []spark {
	return emitSparksF(sp, p, workFrame{R: V3{1, 0, 0}, U: V3{0, 1, 0}, N: V3{0, 0, 1}}, dt, sanding)
}

// emitSparksF — искры летят от рабочей стороны (к камере), f — её оси.
func emitSparksF(sp []spark, p V3, f workFrame, dt float64, sanding bool) []spark {
	n := int(dt*260 + rand.Float64())
	if sanding {
		n = int(dt*120 + rand.Float64())
	}
	for i := 0; i < n && len(sp) < 220; i++ {
		a := rand.Float64()*1.4 - 0.7
		v := V3{math.Sin(a) * 1.2, -0.6 + rand.Float64()*1.6, 1.2 + rand.Float64()*1.8}
		col := color.RGBA{255, uint8(150 + rand.Intn(90)), 60, 255}
		life := 0.25 + rand.Float64()*0.35
		dust := false
		if sanding && rand.Float64() < 0.5 {
			col, dust, life = color.RGBA{120, 90, 70, 150}, true, 0.6+rand.Float64()*0.5
			v = v.Mul(0.25)
		}
		v = f.R.Mul(v.X).Add(f.U.Mul(v.Y)).Add(f.N.Mul(v.Z))
		sp = append(sp, spark{P: p, PrevP: p, V: v, Life: life, Dust: dust, Col: col})
	}
	return sp
}

func tickSparks(sp []spark, dt float64) []spark {
	n := 0
	for _, s := range sp {
		s.T += dt
		if s.T >= s.Life {
			continue
		}
		s.PrevP = s.P
		s.P = s.P.Add(s.V.Mul(dt))
		if s.Dust {
			s.V = s.V.Mul(1 - dt*2)
			s.V.Y += dt * 0.15
		} else {
			s.V.Y -= 9.8 * dt
			if s.P.Y < 0.9 && s.V.Y < 0 {
				s.V.Y *= -0.3 // отскок от верстака
			}
		}
		sp[n] = s
		n++
	}
	return sp[:n]
}

func drawSparks(sp []spark) {
	for _, s := range sp {
		k := 1 - s.T/s.Life
		if s.Dust {
			col := s.Col
			col.A = uint8(float64(col.A) * k)
			drawSphereS(s.P, 0.004+0.01*s.T, 0.004+0.01*s.T, 0.004+0.01*s.T, col)
			continue
		}
		tail := s.P.Sub(s.V.Mul(0.012))
		col := mixCol(s.Col, color.RGBA{255, 90, 30, 255}, s.T/s.Life)
		withMat(matLamp, 0, func() { drawLimb(tail, s.P, 0.0012, 0.0008, col) })
	}
}

// ---------- контур ----------

func closedPath(p [][2]float64) [][2]float64 {
	if len(p) == 0 {
		return nil
	}
	out := append([][2]float64(nil), p...)
	a, z := p[0], p[len(p)-1]
	if math.Hypot(a[0]-z[0], a[1]-z[1]) > 1e-6 {
		out = append(out, a)
	}
	return out
}

func pathLen(p [][2]float64) float64 {
	l := 0.0
	for i := 1; i < len(p); i++ {
		l += math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
	}
	return l
}

// pathAt — точка на ломаной на расстоянии s от начала.
func pathAt(p [][2]float64, s float64) [2]float64 {
	if len(p) == 0 {
		return [2]float64{}
	}
	for i := 1; i < len(p); i++ {
		l := math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
		if s <= l || i == len(p)-1 {
			t := 0.0
			if l > 0 {
				t = clamp(s/l, 0, 1)
			}
			return [2]float64{p[i-1][0] + (p[i][0]-p[i-1][0])*t, p[i-1][1] + (p[i][1]-p[i-1][1])*t}
		}
		s -= l
	}
	return p[len(p)-1]
}

// resamplePath — n равномерных точек по замкнутой ломаной (без повтора первой).
func resamplePath(p [][2]float64, n int) [][2]float64 {
	L := pathLen(p)
	out := make([][2]float64, n)
	for i := 0; i < n; i++ {
		out[i] = pathAt(p, L*float64(i)/float64(n))
	}
	return out
}

func polyArea(p [][2]float64) float64 {
	a := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		a += p[i][0]*p[j][1] - p[j][0]*p[i][1]
	}
	return a / 2
}

func segCross(a, b, c, d [2]float64) bool {
	o := func(p, q, r [2]float64) float64 { return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0]) }
	d1, d2 := o(c, d, a), o(c, d, b)
	d3, d4 := o(a, b, c), o(a, b, d)
	return ((d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0)) && ((d3 > 0 && d4 < 0) || (d3 < 0 && d4 > 0))
}

// simplePoly — контур без самопересечений.
func simplePoly(p [][2]float64) bool {
	n := len(p)
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue // соседние через замыкание
			}
			if segCross(a, b, p[j], p[(j+1)%n]) {
				return false
			}
		}
	}
	return true
}

// triangulate — треугольники многоугольника (отрезание «ушей»; контур простой).
func triangulate(p [][2]float64) [][3]int {
	n := len(p)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	if polyArea(p) < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			idx[i], idx[j] = idx[j], idx[i]
		}
	}
	cross := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	inTri := func(q, a, b, c [2]float64) bool {
		return cross(a, b, q) >= 0 && cross(b, c, q) >= 0 && cross(c, a, q) >= 0
	}
	var out [][3]int
	guard := 0
	for len(idx) > 3 && guard < 10000 {
		guard++
		m := len(idx)
		found := false
		for i := 0; i < m; i++ {
			ia, ib, ic := idx[(i+m-1)%m], idx[i], idx[(i+1)%m]
			a, b, c := p[ia], p[ib], p[ic]
			if cross(a, b, c) <= 1e-12 {
				continue
			}
			ear := true
			for _, k := range idx {
				if k == ia || k == ib || k == ic {
					continue
				}
				if inTri(p[k], a, b, c) {
					ear = false
					break
				}
			}
			if ear {
				out = append(out, [3]int{ia, ib, ic})
				idx = append(idx[:i], idx[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			// вырожденный кусок — отрезаем как есть, чтобы не зависнуть
			out = append(out, [3]int{idx[0], idx[1], idx[2]})
			idx = append(idx[:1], idx[2:]...)
		}
	}
	if len(idx) == 3 {
		out = append(out, [3]int{idx[0], idx[1], idx[2]})
	}
	return out
}

// fitOutline — контур, вписанный (с сохранением пропорций) в прямоугольник w×h с центром в 0.
func fitOutline(p [][2]float64, w, h float64) [][2]float64 {
	minX, minY, maxX, maxY := 1e9, 1e9, -1e9, -1e9
	for _, q := range p {
		minX, maxX = math.Min(minX, q[0]), math.Max(maxX, q[0])
		minY, maxY = math.Min(minY, q[1]), math.Max(maxY, q[1])
	}
	sx, sy := maxX-minX, maxY-minY
	if sx < 1e-6 || sy < 1e-6 {
		return nil
	}
	k := math.Min(w/sx, h/sy)
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	out := make([][2]float64, len(p))
	for i, q := range p {
		out[i] = [2]float64{(q[0] - cx) * k, (q[1] - cy) * k}
	}
	return out
}

// extrude — плоская фигура (контур в плоскости u-v) толщиной t вдоль оси:
// axis 'z' — u=x, v=y; 'x' — u=z, v=y; 'y' — u=x, v=z.
func extrude(poly [][2]float64, axis byte, t float64, col color.RGBA) {
	n := len(poly)
	if n < 3 {
		return
	}
	P := func(i int, a float64) V3 {
		u, v := poly[(i+n)%n][0], poly[(i+n)%n][1]
		switch axis {
		case 'x':
			return V3{a, v, u}
		case 'y':
			return V3{u, a, v}
		}
		return V3{u, v, a}
	}
	ax := map[byte]V3{'x': {1, 0, 0}, 'y': {0, 1, 0}, 'z': {0, 0, 1}}[axis]
	h := t / 2
	for _, tr := range triangulate(poly) {
		triN(P(tr[0], h), P(tr[1], h), P(tr[2], h), ax, ax, ax, col)
		triN(P(tr[0], -h), P(tr[2], -h), P(tr[1], -h), ax.Mul(-1), ax.Mul(-1), ax.Mul(-1), col)
	}
	ccw := polyArea(poly) > 0
	edgeN := func(i int) V3 {
		a, b := P(i, 0), P(i+1, 0)
		e := b.Sub(a)
		nrm := V3{e.Y*ax.Z - e.Z*ax.Y, e.Z*ax.X - e.X*ax.Z, e.X*ax.Y - e.Y*ax.X}.Norm()
		if !ccw {
			nrm = nrm.Mul(-1)
		}
		return nrm
	}
	for i := 0; i < n; i++ {
		e0, e1, e2 := edgeN(i-1), edgeN(i), edgeN(i+1)
		na, nb := e1, e1
		if e0.Dot(e1) > 0.85 {
			na = e0.Add(e1).Norm()
		}
		if e1.Dot(e2) > 0.85 {
			nb = e1.Add(e2).Norm()
		}
		quadN(P(i, -h), P(i+1, -h), P(i+1, h), P(i, h), na, nb, nb, na, col)
	}
}

// ---------- свои детали на машине ----------

type customKey struct {
	id   string
	n    int
	h    float64
	col  color.RGBA
	mat  int
	bare bool
}

// drawCustomPart — своя деталь из листа по нарисованному контуру (центр детали — c).
func drawCustomPart(cd *CarData, d *PartDef, c V3) {
	poly := cd.Custom[d.ID]
	if len(poly) < 3 {
		poly = [][2]float64{{-1, -0.4}, {1, -0.4}, {0.8, 0.4}, {-0.8, 0.4}} // контура нет — простая пластина
	}
	ps := cd.P[d.ID]
	col := shade(frostTint(cd, grimeTint(cd, dentColor(cd, cd.BodyColor()), false)), 1)
	m := matPaint
	if cd.Metal {
		m = matMetallic
	}
	bare := ps != nil && ps.Bare
	if bare {
		col, m = bareCol, matSteel
	}
	if d.ID == "c_badge" && bare {
		m = matChrome // шильдик из полированной стали
	}
	h := 0.0
	for _, q := range poly {
		h += q[0]*13 + q[1]*7
	}
	key := customKey{d.ID, len(poly), math.Round(h * 1e4), col, m, bare}
	mPush()
	mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
	drawMesh(key, func() {
		withMat(m, 0, func() {
			switch d.ID {
			case "c_spoiler":
				// профиль крыла (сбоку) вытянут на всю ширину; две стойки к крышке багажника
				pr := fitOutline(poly, d.S.Z, d.S.Y*0.62)
				for i := range pr {
					pr[i][1] += d.S.Y * 0.19
				}
				extrude(pr, 'x', d.S.X-0.04, col)
				for _, sx := range []float64{1, -1} {
					mPush()
					mTranslate(float32(sx*(d.S.X/2-0.01)), 0, 0)
					extrude(fitOutline(poly, d.S.Z*1.05, d.S.Y*0.7), 'x', 0.006, col) // торцевые пластины
					mPop()
					rbox(V3{sx * 0.52, -d.S.Y*0.2 - 0.01, 0}, V3{0.03, d.S.Y * 0.55, 0.05}, 0.008, shade(col, 0.85))
				}
			case "c_lip":
				extrude(fitOutline(poly, d.S.X, d.S.Z), 'y', d.S.Y, col)
			case "c_flaps":
				for _, sx := range []float64{1, -1} {
					mPush()
					mTranslate(float32(sx*0.6), 0, 0)
					pr := fitOutline(poly, 0.3, d.S.Y)
					if sx < 0 {
						for i := range pr {
							pr[i][0] = -pr[i][0] // правый — зеркальный
						}
					}
					extrude(pr, 'z', d.S.Z, col)
					mPop()
				}
			default:
				extrude(fitOutline(poly, d.S.X, d.S.Y), 'z', d.S.Z, col)
			}
		})
	})
	mPop()
}

// ---------- отрисовка тисков и работы ----------

func (gm *Game) drawVise(hl bool) {
	s := gm.st
	O := gm.viseOrigin()
	g := gm.viseGap()
	mPush()
	mTranslate(float32(O.X), float32(O.Y), float32(O.Z))
	drawMesh("vise_fixed", func() {
		withMat(matCast, 0.3, func() {
			rbox(V3{0, 0.012, 0}, V3{0.17, 0.024, 0.17}, 0.006, viseBlue)
			lathe(V3{0, 0.024, 0}, 'y', [][2]float64{{0, 0}, {0.078, 0}, {0.078, 0.014}, {0.07, 0.022}, {0, 0.022}}, 24, viseBlue)
			rbox(V3{0, 0.085, -0.05}, V3{0.1, 0.075, 0.1}, 0.012, viseBlue)
			rbox(V3{0, 0.125, -0.035}, V3{0.17, 0.07, 0.05}, 0.01, viseBlue)
			// наковаленка сзади
			rbox(V3{0, 0.15, -0.09}, V3{0.07, 0.03, 0.06}, 0.006, color.RGBA{70, 72, 76, 255})
		})
		withMat(matSteel, 0.25, func() {
			// губка с насечкой
			rbox(V3{0, 0.135, jawFace - 0.003}, V3{0.15, 0.045, 0.006}, 0.0015, color.RGBA{120, 122, 126, 255})
			for i := 0; i < 9; i++ {
				y := 0.117 + float64(i)*0.0045
				rbox(V3{0, y, jawFace + 0.0002}, V3{0.148, 0.0012, 0.0012}, 0, color.RGBA{80, 82, 86, 255})
			}
			// болты основания
			for _, p := range [][2]float64{{0.07, 0.07}, {-0.07, 0.07}, {0.07, -0.07}, {-0.07, -0.07}} {
				scyl(V3{p[0], 0.027, p[1]}, 'y', 0.008, 0.008, 0.002, cMetal, 6)
			}
		})
	})
	// подвижная губка, винт и вороток — по раствору
	mPush()
	mTranslate(0, 0, float32(g))
	drawMesh("vise_moving", func() {
		withMat(matCast, 0.3, func() {
			rbox(V3{0, 0.125, jawFace + 0.006 + 0.025}, V3{0.17, 0.07, 0.05}, 0.01, viseBlue)
			rbox(V3{0, 0.075, jawFace + 0.03}, V3{0.07, 0.04, 0.09}, 0.008, viseBlue)
		})
		withMat(matSteel, 0.25, func() {
			rbox(V3{0, 0.135, jawFace + 0.003}, V3{0.15, 0.045, 0.006}, 0.0015, color.RGBA{120, 122, 126, 255})
			for i := 0; i < 9; i++ {
				y := 0.117 + float64(i)*0.0045
				rbox(V3{0, y, jawFace - 0.0002}, V3{0.148, 0.0012, 0.0012}, 0, color.RGBA{80, 82, 86, 255})
			}
		})
		withMat(matChrome, 0.2, func() {
			scyl(V3{0, 0.1, jawFace + 0.1}, 'z', 0.01, 0.08, 0.002, cAlu, 12)
			scyl(V3{0, 0.1, jawFace + 0.142}, 'x', 0.0055, 0.2, 0.001, cAlu, 10)
			for _, sx := range []float64{1, -1} {
				ellipsoid(V3{sx * 0.103, 0.1, jawFace + 0.142}, 0.011, 0.011, 0.011, cAlu)
			}
		})
	})
	mPop()
	mPop()
	if hl {
		glDraw(func() { drawWireBox(O.Add(V3{0, 0.09, 0.02}), V3{0.2, 0.18, 0.28}, color.RGBA{255, 230, 120, 200}) })
	}
	// что зажато
	switch {
	case s.Vise == "sheet":
		gm.drawSheetWork()
	case s.Vise != "":
		c, _ := gm.workBox()
		m, _ := viseAxes(s.Vise)
		mPush()
		mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
		curM.mul(m, V3{})
		work := gm.bench != nil && !gm.benchBlock && !s.P[s.Vise].Bare
		if work {
			viseSandK = sandCoverage(gm.bench) // по ходу зачистки ржавчины всё меньше
			// кузовная панель (крыло, капот…): где круг прошёл — уже голый металл, остальное
			// закрыто слоем краски и ржавчины (drawRustLayer)
			forceBare = PartByID[s.Vise].Col == cBody
		}
		gm.drawItem(s.Vise, hl)
		viseSandK, forceBare = 0, false
		mPop()
		if work && len(gm.bench.sand) > 0 {
			gm.drawRustLayer(gm.bench)
		}
	}
	if b := gm.bench; b != nil && !gm.benchBlock {
		drawSparks(b.sparks)
		gm.drawBenchTool()
	}
}

// drawBlockWork — чистка блока на стенде: слой ржавчины, искры, болгарка в руках.
func (gm *Game) drawBlockWork() {
	b := gm.bench
	if b == nil || !gm.benchBlock {
		return
	}
	if !gm.st.P["block"].Bare && len(b.sand) > 0 {
		gm.drawRustLayer(b)
	}
	drawSparks(b.sparks)
	gm.drawBenchTool()
}

// drawSheetWork — лист в тисках: линия маркера, пропил, метка начала.
func (gm *Game) drawSheetWork() {
	s := gm.st
	O := gm.viseOrigin()
	z := O.Z + jawFace + 0.001
	withMat(matSteel, 0.3, func() {
		rboxCached(V3{O.X, O.Y + jawTop + sheetH/2 - 0.02, z}, V3{sheetW, sheetH + 0.04, 0.002}, 0.001, sheetCol)
	})
	f := s.Fab
	ink := color.RGBA{16, 16, 20, 255}
	line := func(a, b [2]float64, w float64, col color.RGBA) {
		pa, pb := gm.sheetPoint(a[0], a[1]), gm.sheetPoint(b[0], b[1])
		dx, dy := pb.X-pa.X, pb.Y-pa.Y
		l := math.Hypot(dx, dy)
		if l < 1e-6 {
			return
		}
		nx, ny := -dy/l*w/2, dx/l*w/2
		quad(V3{pa.X + nx, pa.Y + ny, pa.Z}, V3{pb.X + nx, pb.Y + ny, pb.Z}, V3{pb.X - nx, pb.Y - ny, pb.Z}, V3{pa.X - nx, pa.Y - ny, pa.Z}, col)
	}
	if b := gm.bench; b != nil && len(b.stroke) > 1 {
		for i := 1; i < len(b.stroke); i++ {
			line(b.stroke[i-1], b.stroke[i], 0.004, ink)
		}
	}
	if f == nil || len(f.Outline) < 3 {
		return
	}
	path := closedPath(f.Outline)
	L := pathLen(path)
	acc := 0.0
	for i := 1; i < len(path); i++ {
		seg := math.Hypot(path[i][0]-path[i-1][0], path[i][1]-path[i-1][1])
		col := ink
		w := 0.004
		if acc+seg <= f.Cut {
			col, w = color.RGBA{24, 20, 18, 255}, 0.0028 // пропил — тёмная щель
		}
		line(path[i-1], path[i], w, col)
		acc += seg
	}
	// раскалённый край пропила и метка, откуда резать
	cur := pathAt(path, f.Cut)
	if f.Cut > 0 && f.Cut < L {
		back := pathAt(path, math.Max(0, f.Cut-0.02))
		withMat(matLamp, 0, func() { line(back, cur, 0.004, color.RGBA{255, 150, 50, 255}) })
	}
	if f.Cut < L {
		p := gm.sheetPoint(cur[0], cur[1])
		withMat(matLamp, 0, func() { drawSphereS(p, 0.006, 0.006, 0.003, color.RGBA{60, 220, 80, 255}) })
	}
}

// drawBenchTool — инструмент у курсора: болгарка кругом к работе (режет — круг вдоль линии
// пропила, зачищает — прижат плоско), маркер — кончиком. Кисти держат инструмент за ручки.
func (gm *Game) drawBenchTool() {
	s := gm.st
	b := gm.bench
	if !b.toolOK {
		return
	}
	p := b.toolP
	cam := gm.camera()
	eye := V3{float64(cam.Position.X), float64(cam.Position.Y), float64(cam.Position.Z)}
	toEye := eye.Sub(p).Norm()
	camR := V3{-toEye.Z, 0, toEye.X}.Norm().Mul(-1)
	// кисть с рукавом: предплечье уходит к себе и вниз
	hand := func(grip V3, side float64, curl float64) {
		back := toEye.Mul(0.55).Add(V3{0, -0.65, 0}).Add(camR.Mul(side * 0.35)).Norm()
		lk := &lookPlayer
		withMat(matFabric, 0, func() {
			drawLimb(grip.Add(back.Mul(0.16)), grip.Add(back.Mul(0.035)), 0.04, 0.034, lk.Sleeve)
		})
		up := cross3(camR, back.Mul(-1)).Norm()
		if up.Y < 0 {
			up = up.Mul(-1)
		}
		drawHand(grip, back.Mul(-1), up, side, curl)
	}
	if s.Hand == "marker" {
		dir := toEye.Add(camR.Mul(0.35)).Add(V3{0, -0.25, 0}).Norm() // от кончика к руке
		x := cross3(V3{0, 1, 0}, dir.Mul(-1)).Norm()
		toolFrame(p.Add(dir.Mul(0.118)), x, cross3(dir.Mul(-1), x), dir.Mul(-1), drawMarkerModel)
		hand(p.Add(dir.Mul(0.09)), 1, 0.8)
		return
	}
	var spindle, disc V3
	if s.Disc == 0 {
		// режем: круг в плоскости линии пропила и нормали листа
		t := [2]float64{1, 0}
		if f := s.Fab; f != nil && len(f.Outline) > 2 {
			path := closedPath(f.Outline)
			a, c := pathAt(path, f.Cut), pathAt(path, f.Cut+0.01)
			if l := math.Hypot(c[0]-a[0], c[1]-a[1]); l > 1e-6 {
				t = [2]float64{(c[0] - a[0]) / l, (c[1] - a[1]) / l}
			}
		}
		spindle = V3{t[1], -t[0], 0}
		disc = p.Add(V3{0, 0, 0.058})
	}
	rear := V3{0.6, -0.45, 0.7}
	if s.Disc != 0 {
		// круг прижат к рабочей стороне (деталь в тисках или бок блока на стенде)
		f := gm.benchFrame()
		spindle = f.N
		disc = p.Add(f.N.Mul(0.004))
		rear = f.R.Mul(rear.X).Add(f.U.Mul(rear.Y)).Add(f.N.Mul(rear.Z))
	}
	// корпус уходит к себе, вправо и вниз (в плоскости круга)
	rear = rear.Sub(spindle.Mul(rear.Dot(spindle))).Norm()
	z := rear.Mul(-1)
	y := spindle
	x := cross3(y, z)
	if x.X < 0 && s.Disc == 0 { // режем: боковая ручка (−x) — влево
		y = y.Mul(-1)
		x = cross3(y, z)
	}
	o := disc.Sub(y.Mul(-0.066)).Sub(z.Mul(0.255))
	toolFrame(o, x, y, z, func() { drawGrinderModel(s.Disc, b.spin, 0) })
	at := func(lx, ly, lz float64) V3 { return o.Add(x.Mul(lx)).Add(y.Mul(ly)).Add(z.Mul(lz)) }
	hand(at(0, 0.03, 0.08), 1, 0.85)
	hand(at(-0.12, 0, 0.245), -1, 0.85)
}

// drawBenchHUD — подсказки у тисков: что делать, прогресс, карта зачистки.
func (gm *Game) drawBenchHUD() {
	s := gm.st
	b := gm.bench
	cx := ScreenW / 2
	var line1, line2 string
	switch {
	case s.Vise == "sheet" && s.Hand == "marker" && !gm.benchBlock:
		line1 = "Маркер: зажми ЛКМ и веди по листу, замкни контур у начала"
		if f := s.Fab; f != nil {
			line1 = "Маркер: рисуешь «" + PartByID[f.Kind].Name + "» — зажми ЛКМ и веди, замкни у начала"
			if len(f.Outline) > 0 {
				line1 = "Контур готов — режь болгаркой с отрезным кругом"
			}
		}
		line2 = "ПКМ — стереть · R — отойти от тисков"
	case s.Vise == "sheet" && !gm.benchBlock:
		f := s.Fab
		L := pathLen(closedPath(f.Outline))
		line1 = fmt.Sprintf("Болгарка: веди круг по линии от зелёной метки · пропилено %d%%", int(100*f.Cut/math.Max(L, 1e-6)))
		line2 = "ЛКМ — пилить · R — отойти от тисков"
	default:
		line1 = fmt.Sprintf("Зачистка «%s» лепестковым кругом · %d%%", PartByID[gm.benchID()].Name, int(sandCoverage(b)*100))
		if b.done {
			line1 = "Готово: чистый металл! Забери деталь из тисков (R — отойти, потом R по тискам)"
			if gm.benchBlock {
				line1 = "Готово: блок — чистый металл! R — отойти от стенда"
			}
		}
		line2 = "ЛКМ — шлифовать (води по всей детали) · R — отойти"
		if hasTrue(b.wood) {
			line2 = "ЛКМ — шлифовать металл (дерево не ржавеет — его не трогай) · R — отойти"
		}
	}
	w := math.Max(txtW(line1, 20), txtW(line2, 16)) + 40
	rect(cx-w/2, ScreenH-150, w, 56, color.RGBA{20, 22, 28, 220})
	txtC(line1, cx, ScreenH-145, 20, color.RGBA{255, 230, 150, 255})
	txtC(line2, cx, ScreenH-119, 16, colInfo)
	// карта зачистки
	if len(b.sand) > 0 {
		cell := math.Min(150/float64(b.nx), 110/float64(b.ny))
		x0, y0 := ScreenW-20-cell*float64(b.nx), 120.0
		rect(x0-6, y0-26, cell*float64(b.nx)+12, cell*float64(b.ny)+32, color.RGBA{20, 22, 28, 200})
		txt("Зачищено", x0, y0-22, 15, colInfo)
		for j := 0; j < b.ny; j++ {
			for i := 0; i < b.nx; i++ {
				k := j*b.nx + i
				col := color.RGBA{120, 70, 45, 255}
				switch {
				case len(b.hole) > k && b.hole[k]:
					continue // дыра (арка колеса)
				case len(b.wood) > k && b.wood[k]:
					col = color.RGBA{150, 100, 56, 255} // дерево
				case b.sand[k]:
					col = color.RGBA{190, 194, 200, 255}
				}
				rect(x0+float64(i)*cell, y0+float64(b.ny-1-j)*cell, cell-1, cell-1, col)
			}
		}
	}
}

// paintBare — машину покрасили: зачищенные до металла детали на ней тоже в краске — целые
// и без ржавчины, даже если кузов вокруг ржавый (rust.go).
// Зачищенные стороны кузова — тоже; если так покрашен весь кузов, у машины ржавчины больше
// нет (restoreBody) — тогда возвращает true.
func (s *CarData) paintBare() bool {
	for id, ps := range s.P {
		if ps.In && ps.Bare && PartByID[id] != nil && PartByID[id].View == ViewCar {
			ps.Bare, ps.Fresh, ps.Cond, ps.Rust = false, true, 1, 0
		}
	}
	for _, z := range s.Zones {
		if z.Bare {
			z.Bare, z.Fresh, z.Sand = false, true, nil
		}
	}
	if s.Rust > 0 && s.bodyRestored() {
		s.restoreBody()
		return true
	}
	return false
}

// демонстрационные контуры (для снимков экрана и тестов): профиль крыла, сплиттер, брызговик, шильдик
func demoWing() [][2]float64 {
	var p [][2]float64
	for i := 0; i < 32; i++ {
		t := float64(i) / 32 * 2 * math.Pi
		x := 0.25 + 0.2*math.Cos(t)
		th := 0.05 * (1 - math.Cos(t)) * (0.6 + 0.4*math.Sin(t/2))
		y := 0.17 + 0.25*th*math.Sin(t)/math.Max(0.25, math.Abs(math.Sin(t))) + 0.02*math.Sin(t)
		p = append(p, [2]float64{x, y})
	}
	return p
}

func demoLip() [][2]float64 {
	return [][2]float64{{0.03, 0.1}, {0.47, 0.1}, {0.45, 0.16}, {0.38, 0.2}, {0.12, 0.2}, {0.05, 0.16}}
}

func demoFlap() [][2]float64 {
	return [][2]float64{{0.15, 0.04}, {0.35, 0.04}, {0.37, 0.1}, {0.33, 0.3}, {0.17, 0.3}, {0.13, 0.1}}
}

func demoBadge() [][2]float64 {
	var p [][2]float64
	for i := 0; i < 10; i++ {
		a := float64(i)/10*2*math.Pi + math.Pi/2
		r := 0.1
		if i%2 == 1 {
			r = 0.045
		}
		p = append(p, [2]float64{0.25 + math.Cos(a)*r*1.6, 0.16 + math.Sin(a)*r})
	}
	return p
}

// drawRustLayer — слой ржавчины и старой краски на ещё не зачищенных местах (видно, где пройтись).
func (gm *Game) drawRustLayer(b *benchState) {
	f := gm.benchFrame()
	sz := f.Sz
	z := sz.Z/2 + 0.003
	cw, ch := sz.X/float64(b.nx), sz.Y/float64(b.ny)
	// что снимаем: ржавчину (если деталь ржавая) или краску
	cd := &gm.st.CarData
	d := PartByID[gm.benchID()]
	rk := clamp(partRust(cd, d)*1.6, 0, 1)
	paint := d.Col
	if d.View == ViewCar && d.Col == cBody {
		paint = cd.BodyColor()
	}
	mat := matPaint
	if rk > 0.5 {
		mat = matRust
	}
	withMat(mat, rk, func() {
		for j := 0; j < b.ny; j++ {
			for i := 0; i < b.nx; i++ {
				if b.sand[j*b.nx+i] {
					continue
				}
				x0 := -sz.X/2 + float64(i)*cw
				y0 := -sz.Y/2 + float64(j)*ch
				h := uint32(i*73856093 ^ j*19349663)
				k := 0.8 + 0.25*float64(h%100)/100
				rust := color.RGBA{uint8(128 * k), uint8(70 * k), uint8(42 * k), 235}
				col := mixCol(shade(paint, 0.9+0.1*k), rust, rk*k)
				col.A = 235
				quad(f.at(x0, y0, z), f.at(x0+cw, y0, z), f.at(x0+cw, y0+ch, z), f.at(x0, y0+ch, z), col)
			}
		}
	})
}

func hasTrue(v []bool) bool {
	for _, x := range v {
		if x {
			return true
		}
	}
	return false
}
