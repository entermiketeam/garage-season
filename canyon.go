package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Каньоны — редкие глубокие провалы в полях за городом (четыре на всю карту). Стены уступами,
// как слои известняка: осыпь у подножия, скала, полка, скала, полка, скала. С одного конца —
// того, что ближе к дороге, — пологий спуск по дну: по нему можно съехать вниз и выбраться.
// С обрыва машина срывается и падает (с такой высоты — насмерть), пешком — тоже.

type Canyon struct {
	Name     string
	Pts      [][2]float64 // ось через ~4 м: от въезда (Pts[0]) к глухому концу
	Cum      []float64    // длина оси до каждой точки
	Len      float64
	D        float64 // глубина
	Floor    float64 // полуширина дна (в среднем)
	Mouth    float64 // длина спуска на въезде
	Seed     int
	HWMax    float64      // дальше этого от оси края обрыва не бывает
	Min, Max [2]float64   // габарит провала (с краем)
	C0, C1   [2]int       // клетки земли (24 м) вокруг каньона
	zone     []bool       // клетка — «степь» у каньона: её рисует каньон, а не сетка земли
	chunks   [][3]float64 // куски оси по canyonChunk отрезков: центр и радиус (быстрый поиск)
}

const canyonChunk = 8

// canyonWall — стена от края дна наружу: ширина уступа (м) и доля глубины, на которую он поднимается.
var canyonWall = [6]struct{ w, h float64 }{
	{3.0, 0.06}, // осыпь у подножия
	{2.2, 0.34}, // нижняя скала
	{5.5, 0.05}, // полка
	{2.0, 0.28}, // средняя скала
	{4.5, 0.04}, // полка
	{1.8, 0.23}, // верхняя скала — край обрыва
}

const (
	canyonCell     = 24.0   // клетка земли (как в drawDesertGround)
	canyonMargin   = 4.0    // полоса поля у края обрыва, которую рисует сам каньон (стык с клетками)
	canyonZone     = 30.0   // «степь» вокруг каньона: клетки одного цвета ещё на столько дальше края
	canyonDrawDist = 2200.0 // дальше каньон не рисуется (там уже сплошная дымка)
)

var canyonNames = [4]string{"ЛАЗАРЕВ КАЊОН", "КАЊОН УВЦА", "КАЊОН ТРЕШЊИЦЕ", "СИЋЕВАЧКА КЛИСУРА"}

// canyonAreas — глухие поля между шоссе, где ищется место для каждого каньона.
var canyonAreas = [4][2]float64{{-150, 880}, {550, 1750}, {-1000, 560}, {1750, -800}}

// curWorld — мир игры (он один и тот же): нужен там, где мира под рукой нет (поза машины).
var curWorld *World

// cnoise — плавный шум 0..1 вдоль оси (свой у каждого каньона, уступа и стороны).
func cnoise(seed, k int, x float64) float64 {
	i := math.Floor(x)
	f := x - i
	a := hash01(int(i)*31+k*977+seed, seed*7+k*131)
	b := hash01(int(i+1)*31+k*977+seed, seed*7+k*131)
	f = f * f * (3 - 2*f)
	return a + (b-a)*f
}

// floorDepth — глубина дна на расстоянии s от въезда (спуск — плавный, без ступенек).
func (c *Canyon) floorDepth(s float64) float64 {
	if s <= 0 {
		return 0
	}
	if s >= c.Mouth {
		return c.D
	}
	t := s / c.Mouth
	return c.D * t * t * (3 - 2*t)
}

// edges — сечение каньона на расстоянии s от въезда: расстояния от оси до краёв уступов (us)
// и глубины на них (ds); us[1] — край дна, us[7] — край обрыва. wl — доля левой стороны
// (1 — левая, 0 — правая, на закруглении глухого конца — смесь).
func (c *Canyon) edges(s, wl float64) (us, ds [8]float64) {
	fd := c.floorDepth(s)
	sc := math.Max(0, s)
	us[1] = c.Floor * (0.8 + 0.4*cnoise(c.Seed, 40, sc/90))
	ds[0], ds[1] = fd, fd
	h := 0.0
	for i, sg := range canyonWall {
		kl := 0.75 + 0.5*cnoise(c.Seed, 2*i, sc/70)
		kr := 0.75 + 0.5*cnoise(c.Seed, 2*i+1, sc/70)
		us[i+2] = us[i+1] + sg.w*(kr+(kl-kr)*wl)
		h += sg.h
		ds[i+2] = fd * (1 - h)
	}
	ds[7] = 0
	return
}

// axisAt — где точка относительно оси: s — длина вдоль оси до ближайшей точки (перед въездом —
// отрицательная), u — расстояние до оси, wl — доля левой стороны (за глухим концом — по углу).
func (c *Canyon) axisAt(x, z float64) (s, u, wl float64) {
	best, bj, bt := math.Inf(1), 0, 0.0
	seg := func(j int) {
		a, b := c.Pts[j], c.Pts[j+1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		t := clamp(((x-a[0])*dx+(z-a[1])*dz)/(dx*dx+dz*dz), 0, 1)
		px, pz := a[0]+dx*t-x, a[1]+dz*t-z
		if d := px*px + pz*pz; d < best {
			best, bj, bt = d, j, t
		}
	}
	if c.chunks == nil {
		for j := 0; j+1 < len(c.Pts); j++ {
			seg(j)
		}
	} else {
		// сначала кусок оси с ближайшим центром, потом — те, что могут оказаться ближе
		first, fd := 0, math.Inf(1)
		for k, ch := range c.chunks {
			if d := math.Hypot(x-ch[0], z-ch[1]) - ch[2]; d < fd {
				first, fd = k, d
			}
		}
		order := append([]int{first}, make([]int, 0, len(c.chunks))...)
		for k := range c.chunks {
			if k != first {
				order = append(order, k)
			}
		}
		for _, k := range order {
			ch := c.chunks[k]
			if lb := math.Hypot(x-ch[0], z-ch[1]) - ch[2]; lb > 0 && lb*lb >= best {
				continue
			}
			for j := k * canyonChunk; j < min((k+1)*canyonChunk, len(c.Pts)-1); j++ {
				seg(j)
			}
		}
	}
	u = math.Sqrt(best)
	a, b := c.Pts[bj], c.Pts[bj+1]
	tx, tz := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(tx, tz)
	tx, tz = tx/l, tz/l
	nx, nz := -tz, tx // «лево»
	switch {
	case bj == 0 && bt == 0: // перед въездом
		rx, rz := x-a[0], z-a[1]
		s = rx*tx + rz*tz
		if rx*nx+rz*nz >= 0 {
			wl = 1
		}
	case bj == len(c.Pts)-2 && bt == 1: // за глухим концом — закругление
		rx, rz := x-b[0], z-b[1]
		s = c.Len
		wl = 1 - math.Atan2(math.Max(0, rx*tx+rz*tz), rx*nx+rz*nz)/math.Pi
	default:
		s = c.Cum[bj] + bt*l
		if (x-a[0])*nx+(z-a[1])*nz >= 0 {
			wl = 1
		}
	}
	return
}

// depthAt — на сколько земля здесь ниже поля.
func (c *Canyon) depthAt(x, z float64) float64 {
	if x < c.Min[0] || x > c.Max[0] || z < c.Min[1] || z > c.Max[1] {
		return 0
	}
	s, u, wl := c.axisAt(x, z)
	if s <= 0 || u >= c.HWMax {
		return 0
	}
	us, ds := c.edges(s, wl)
	for k := 1; k < 8; k++ {
		if u < us[k] {
			return ds[k-1] + (ds[k]-ds[k-1])*(u-us[k-1])/(us[k]-us[k-1])
		}
	}
	return 0
}

// rimDist — сколько от точки до края обрыва (отрицательное — точка над провалом).
// Перед въездом провала нет — там считается расстояние до самого въезда.
func (c *Canyon) rimDist(x, z float64) float64 {
	s, u, wl := c.axisAt(x, z)
	if s <= 0 {
		return u
	}
	us, _ := c.edges(s, wl)
	return u - us[7]
}

// canyonDepth — на сколько земля здесь ниже поля (0 — не в каньоне).
func (w *World) canyonDepth(x, z float64) float64 {
	for i := range w.Canyons {
		if d := w.Canyons[i].depthAt(x, z); d > 0 {
			return d
		}
	}
	return 0
}

// nearCanyon — точка в габарите каньона (с запасом m): тут земля может быть не плоской.
func (w *World) nearCanyon(x, z, m float64) bool {
	for i := range w.Canyons {
		c := &w.Canyons[i]
		if x > c.Min[0]-m && x < c.Max[0]+m && z > c.Min[1]-m && z < c.Max[1]+m {
			return true
		}
	}
	return false
}

// ---------- где каньоны ----------

// hills — холмы Шумадии на горизонте (не на шоссе и не в регионах).
func (w *World) hills() []Mesa {
	var out []Mesa
	for _, m := range genMesas(rand.New(rand.NewSource(7))) {
		ok := w.highwayDist(m.X, m.Z) > m.R+40
		for _, b := range w.Biomes {
			if math.Hypot(m.X-b.C.X, m.Z-b.C.Z) < b.R+m.R+80 {
				ok = false
			}
		}
		if ok {
			out = append(out, m)
		}
	}
	return out
}

// buildCanyons — каньоны в глухих полях между шоссе: подальше от дорог, рек, сёл, регионов и холмов.
func (w *World) buildCanyons() {
	hills := w.hills()
	for i, a := range canyonAreas {
		rng := rand.New(rand.NewSource(int64(1389 + 101*i))) // у каждого места свой: один не сдвигает другой
		for try := 0; try < 600; try++ {
			c := makeCanyon(rng, i, a[0]+(rng.Float64()*2-1)*240, a[1]+(rng.Float64()*2-1)*240)
			if !w.canyonFits(c, hills) {
				continue
			}
			w.orientMouth(c)
			c.measure()
			w.Canyons = append(w.Canyons, *c)
			break
		}
	}
	// у края и на въезде деревьев нет (в провале — тем более)
	kept := w.Trees[:0]
	for _, t := range w.Trees {
		clear := true
		for i := range w.Canyons {
			c := &w.Canyons[i]
			if t.X > c.Min[0]-8 && t.X < c.Max[0]+8 && t.Z > c.Min[1]-8 && t.Z < c.Max[1]+8 {
				if _, u, _ := c.axisAt(t.X, t.Z); u < c.HWMax+3 {
					clear = false
				}
			}
		}
		if clear {
			kept = append(kept, t)
		}
	}
	w.Trees = kept
	// название — над въездом
	for _, c := range w.Canyons {
		a, b := c.Pts[0], c.Pts[1]
		l := math.Hypot(b[0]-a[0], b[1]-a[1])
		w.Labels = append(w.Labels, Label{V3{a[0] - (b[0]-a[0])/l*12, 5, a[1] - (b[1]-a[1])/l*12}, c.Name, color.RGBA{150, 90, 50, 255}})
	}
}

// makeCanyon — каньон с центром около (cx, cz): длина, глубина, извилистость — от rng.
func makeCanyon(rng *rand.Rand, i int, cx, cz float64) *Canyon {
	c := &Canyon{Name: canyonNames[i], Seed: 1 + i*7919 + rng.Intn(5000)}
	c.D = 30 + rng.Float64()*10
	c.Floor = 11 + rng.Float64()*4
	c.Mouth = 6 * c.D // уклон спуска не круче 25%
	L := 480 + rng.Float64()*170
	h := rng.Float64() * 2 * math.Pi
	dx, dz := math.Cos(h), math.Sin(h)
	A := 25 + rng.Float64()*30
	k := 1 + rng.Float64()*0.6
	ph := rng.Float64() * 2 * math.Pi
	n := int(L / 4)
	for j := 0; j <= n; j++ {
		t := float64(j) / float64(n)
		lat := A * (math.Sin(math.Pi*k*t+ph) - math.Sin(math.Pi*k*0.5+ph))
		along := (t - 0.5) * L
		c.Pts = append(c.Pts, [2]float64{cx + dx*along - dz*lat, cz + dz*along + dx*lat})
	}
	c.HWMax = 1.2 * c.Floor
	for _, sg := range canyonWall {
		c.HWMax += sg.w * 1.25
	}
	return c
}

// ringDist — расстояние до кольцевой дороги (полный перебор: roadDist видит только ближние 60 м).
func (w *World) ringDist(x, z float64) float64 {
	best := 1e9
	for i := range w.Road {
		best = math.Min(best, segDist(x, z, w.Road[i], w.Road[(i+1)%len(w.Road)]))
	}
	return best
}

// canyonFits — каньону тут ничто не мешает и он никому не мешает.
func (w *World) canyonFits(c *Canyon, hills []Mesa) bool {
	r := c.HWMax
	var spots []V3 // сёла, дворы, мастерские
	for _, v := range []V3{w.NG, w.NH, w.BH, w.MarketC, w.Depot, w.Workshop, w.StationC, w.HomeShop, w.House, w.G, w.Avala} {
		if v != (V3{}) {
			spots = append(spots, v)
		}
	}
	spots = append(spots, w.Village...)
	for _, j := range w.Junkyards {
		spots = append(spots, j.C)
	}
	minX, maxX, minZ, maxZ := 1e9, -1e9, 1e9, -1e9
	for j := 0; j < len(c.Pts); j += 3 {
		x, z := c.Pts[j][0], c.Pts[j][1]
		minX, maxX, minZ, maxZ = math.Min(minX, x), math.Max(maxX, x), math.Min(minZ, z), math.Max(maxZ, z)
		if math.Abs(x) > 2040-r || math.Abs(z) > 2040-r {
			return false
		}
		if w.highwayDist(x, z) < r+70 || w.wayDist(x, z) < r+60 || w.streetDist(x, z) < r+90 ||
			w.dragDist(x, z) < r+90 || w.riverEdge(x, z) < r+70 || w.inBuilding(x, z, r+60) {
			return false
		}
		for _, b := range w.Biomes {
			if math.Hypot(x-b.C.X, z-b.C.Z) < b.R+140+r+20 {
				return false
			}
		}
		for _, m := range append(hills, w.Peaks...) {
			if math.Hypot(x-m.X, z-m.Z) < m.R*1.3+r+40 {
				return false
			}
		}
		for _, v := range spots {
			if math.Hypot(x-v.X, z-v.Z) < r+250 {
				return false
			}
		}
		for i := range w.Canyons {
			o := &w.Canyons[i]
			for q := 0; q < len(o.Pts); q += 5 {
				if math.Hypot(x-o.Pts[q][0], z-o.Pts[q][1]) < r+o.HWMax+200 {
					return false
				}
			}
		}
	}
	for j := 0; j < len(c.Pts); j += 3 {
		if w.ringDist(c.Pts[j][0], c.Pts[j][1]) < r+90 {
			return false
		}
	}
	// всё, что стоит на земле, — далеко от края
	m := r + 50
	for _, b := range w.Boxes {
		if b.Max.X < minX-m || b.Min.X > maxX+m || b.Max.Z < minZ-m || b.Min.Z > maxZ+m {
			continue
		}
		for j := 0; j < len(c.Pts); j += 3 {
			x, z := c.Pts[j][0], c.Pts[j][1]
			dx := math.Max(0, math.Max(b.Min.X-x, x-b.Max.X))
			dz := math.Max(0, math.Max(b.Min.Z-z, z-b.Max.Z))
			if math.Hypot(dx, dz) < m {
				return false
			}
		}
	}
	return true
}

// orientMouth — въезд (пологий спуск) — с того конца, что ближе к дороге.
func (w *World) orientMouth(c *Canyon) {
	road := func(p [2]float64) float64 {
		return math.Min(w.ringDist(p[0], p[1]), w.highwayDist(p[0], p[1]))
	}
	if road(c.Pts[len(c.Pts)-1]) < road(c.Pts[0]) {
		for i, j := 0, len(c.Pts)-1; i < j; i, j = i+1, j-1 {
			c.Pts[i], c.Pts[j] = c.Pts[j], c.Pts[i]
		}
	}
}

// measure — длины вдоль оси, габарит провала и клетки «степи» вокруг.
func (c *Canyon) measure() {
	c.chunks = nil
	for k := 0; k*canyonChunk < len(c.Pts)-1; k++ {
		j0, j1 := k*canyonChunk, min((k+1)*canyonChunk, len(c.Pts)-1)
		mx, mz := (c.Pts[j0][0]+c.Pts[j1][0])/2, (c.Pts[j0][1]+c.Pts[j1][1])/2
		r := 0.0
		for j := j0; j <= j1; j++ {
			r = math.Max(r, math.Hypot(c.Pts[j][0]-mx, c.Pts[j][1]-mz))
		}
		c.chunks = append(c.chunks, [3]float64{mx, mz, r + 0.01})
	}
	c.Cum = make([]float64, len(c.Pts))
	for j := 1; j < len(c.Pts); j++ {
		c.Cum[j] = c.Cum[j-1] + math.Hypot(c.Pts[j][0]-c.Pts[j-1][0], c.Pts[j][1]-c.Pts[j-1][1])
	}
	c.Len = c.Cum[len(c.Pts)-1]
	lo, hi := [2]float64{1e9, 1e9}, [2]float64{-1e9, -1e9}
	for _, p := range c.Pts {
		for k := 0; k < 2; k++ {
			lo[k], hi[k] = math.Min(lo[k], p[k]), math.Max(hi[k], p[k])
		}
	}
	for k := 0; k < 2; k++ {
		c.Min[k], c.Max[k] = lo[k]-c.HWMax-1, hi[k]+c.HWMax+1
		reach := c.HWMax + canyonMargin + canyonZone + canyonCell
		c.C0[k] = int(math.Floor((lo[k] - reach) / canyonCell))
		c.C1[k] = int(math.Floor((hi[k] + reach) / canyonCell))
	}
	nx, nz := c.C1[0]-c.C0[0]+1, c.C1[1]-c.C0[1]+1
	c.zone = make([]bool, nx*nz)
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			x, z := (float64(c.C0[0]+ix)+0.5)*canyonCell, (float64(c.C0[1]+iz)+0.5)*canyonCell
			_, u, _ := c.axisAt(x, z)
			c.zone[ix*nz+iz] = u < c.HWMax+canyonMargin+canyonZone
		}
	}
}

// inZone — клетка земли (x, z) — «степь» каньона (её рисует каньон).
func (c *Canyon) inZone(x, z int) bool {
	if x < c.C0[0] || x > c.C1[0] || z < c.C0[1] || z > c.C1[1] {
		return false
	}
	nz := c.C1[1] - c.C0[1] + 1
	return c.zone[(x-c.C0[0])*nz+z-c.C0[1]]
}

// ---------- машина, люди и вещи у каньона ----------

// restOn — машина стоит на земле в точке (x, z) с курсом h: высота и наклон по рельефу.
func (w *World) restOn(x, z, h float64) (y, pitch float64) {
	fx, fz := math.Sin(h), -math.Cos(h)
	yf := w.groundY(x+fx*1.25, z+fz*1.25)
	yr := w.groundY(x-fx*1.2, z-fz*1.2)
	return (yf + yr) / 2, math.Atan2(yf-yr, 2.45)
}

// carPt — точка машины (x вбок, z вперёд) в мире.
func carPt(x, z, h, lx, lz float64) (float64, float64) {
	fx, fz := math.Sin(h), -math.Cos(h)
	return x + fx*lz - fz*lx, z + fz*lz + fx*lx
}

// canyonWalls — в каньоне на скалу не заехать: машина упирается в стену (удар), а в полёте
// врезается в неё и падает дальше вниз. x0, z0, h0 — где машина была до этого шага.
func (gm *Game) canyonWalls(x0, z0, h0 float64) {
	c := &gm.car
	w := gm.world
	if !w.nearCanyon(c.X, c.Z, 6) {
		return
	}
	hl := carHalfLen(&gm.st.CarData) - 0.1
	front, back := false, false
	for _, q := range [][2]float64{{0.8, hl}, {-0.8, hl}, {0, hl + 0.1}, {0.8, -hl}, {-0.8, -hl}, {0, -hl - 0.1}} {
		nx, nz := carPt(c.X, c.Z, c.H, q[0], q[1])
		ox, oz := carPt(x0, z0, h0, q[0], q[1])
		gn, g0 := w.groundY(nx, nz), w.groundY(ox, oz)
		climb := gn - g0
		hit := false
		if c.Air {
			hit = climb > 0.02 && gn > c.Y+0.3 // летит в скалу ниже её края
		} else {
			hit = climb > 0.04 && climb > 1.1*math.Hypot(nx-ox, nz-oz) // круче 48° колёса не берут
		}
		if hit && q[1] > 0 {
			front = true
		} else if hit {
			back = true
		}
	}
	if !front && !back {
		return
	}
	c.X, c.Z, c.H = x0, z0, h0
	impact := math.Abs(c.V)
	dir := 0
	if back && !front {
		dir = 1
	}
	c.V = -c.V * 0.15
	if impact > 2.5 {
		gm.crash(impact, dir)
	}
}

// canyonFoot — пешком: на скалу не залезть, с обрыва — падаешь. ox, oz — где стоял до шага.
func (gm *Game) canyonFoot(ox, oz float64) {
	w := gm.world
	if !w.nearCanyon(gm.px, gm.pz, 2) && !w.nearCanyon(ox, oz, 2) {
		return
	}
	g0, g1 := w.groundY(ox, oz), w.groundY(gm.px, gm.pz)
	d := math.Hypot(gm.px-ox, gm.pz-oz)
	air := gm.py > 0 || gm.vy > 0
	if g1 > g0+gm.py+0.45 || (!air && g1-g0 > 0.04 && g1-g0 > 1.3*d) {
		gm.px, gm.pz = ox, oz // в скалу не залезть
		return
	}
	switch {
	case air:
		gm.py = math.Max(0, g0+gm.py-g1) // в прыжке высота над новой землёй
	case g0-g1 > 0.05+1.3*d || w.steep(gm.px, gm.pz):
		// сорвался: на отвесной скале не устоять — летишь к её подножию
		top := math.Max(g0, g1)
		for i := 0; i < 40 && w.steep(gm.px, gm.pz); i++ {
			gx, gz := w.slope(gm.px, gm.pz)
			l := math.Hypot(gx, gz)
			gm.px, gm.pz = gm.px-gx/l*0.25, gm.pz-gz/l*0.25
		}
		gm.py = math.Max(0, top-w.groundY(gm.px, gm.pz))
	}
}

// slope — уклон земли (рост высоты на метр по x и по z).
func (w *World) slope(x, z float64) (float64, float64) {
	const e = 0.2
	return (w.groundY(x+e, z) - w.groundY(x-e, z)) / (2 * e), (w.groundY(x, z+e) - w.groundY(x, z-e)) / (2 * e)
}

// steep — здесь скала: круче 56°, не устоять.
func (w *World) steep(x, z float64) bool {
	gx, gz := w.slope(x, z)
	return math.Hypot(gx, gz) > 1.5
}

// footLanded — герой приземлился со скоростью v (м/с): с высоты больше ~5 м — насмерть.
func (gm *Game) footLanded(v float64) {
	switch {
	case v > 11:
		gm.die(fmt.Sprintf("Сорвался с обрыва: упал с высоты %d м", int(v*v/26+0.5)))
	case v > 7.5:
		gm.Bad("Больно приземлился — чуть ноги не сломал")
	}
}

// canyonTick — у края обрыва предупреждение (раз на подход) и трос, который не выдержал.
func (gm *Game) canyonTick() {
	w := gm.world
	x, z := gm.px, gm.pz
	if gm.inCar {
		x, z = gm.car.X, gm.car.Z
	}
	for i := range w.Canyons {
		c := &w.Canyons[i]
		near := false
		if w.nearCanyon(x, z, 30) && x > c.Min[0]-30 && x < c.Max[0]+30 && z > c.Min[1]-30 && z < c.Max[1]+30 {
			s, _, _ := c.axisAt(x, z)
			near = s > c.Mouth*0.25 && c.rimDist(x, z) < 22 && gm.groundAt(x, z) > -1
		}
		gm.once(fmt.Sprintf("canyon%d", i), near, func() {
			gm.Warn(fmt.Sprintf("Осторожно: обрыв! «%s», глубина %d м. Съехать на дно можно у таблички с названием", c.Name, int(c.D)))
		})
	}
}

// groundAt — высота земли (короче, чем через мир).
func (gm *Game) groundAt(x, z float64) float64 { return gm.world.groundY(x, z) }

// canyonBlocked — туда не проехать мопеду, велосипеду, говновозу и полиции: в каньон они не спускаются.
func (w *World) canyonBlocked(x, z float64) bool {
	return w.nearCanyon(x, z, 1) && w.canyonDepth(x, z) > 0.3
}

// stopAtRim — мопед или велосипед у края обрыва: дальше не едет. ox, oz — где был до шага.
func (gm *Game) stopAtRim(x, z *float64, ox, oz float64, v *float64, msg string) {
	if !gm.world.canyonBlocked(*x, *z) {
		return
	}
	*x, *z, *v = ox, oz, 0
	gm.Warn(msg)
}

// canyonCliff — между точками (x0, z0) и (x1, z1) обрыв или скала (земля меняется больше чем на 1,5 м).
func (w *World) canyonCliff(x0, z0, x1, z1 float64) bool {
	if !w.nearCanyon(x1, z1, 3) {
		return false
	}
	return math.Abs(w.canyonDepth(x1, z1)-w.canyonDepth(x0, z0)) > 1.5
}
