package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Губка и ведро с мыльной водой — помыть машину самому (на заправке моют за деньги).
//   - Ведро с губкой стоят в гараже у правой стены. ЛКМ по ведру — взять губку; ведро без
//     губки можно взять (ЛКМ) и поставить рядом с машиной (ПКМ).
//   - Губка в руках: зажми ЛКМ и три свою машину (текущую или любую свою во дворе) — где
//     прошла губка, краска чистая, вокруг пена. Сторона помыта почти вся — она чистая целиком.
//     Помыл все стороны (и крылья с капотом) — машина чистая вся, стёкла тоже.
//   - Губка высыхает: R по ведру — намочить, ПКМ по ведру — положить губку в ведро.
//     В реке, в море и в луже по колено губка намокает сама.
//   - Поехал на недомытой машине — помытые места снова в пыли, но грязи на машине меньше.

const (
	spongeID    = "sponge"
	bucketID    = "bucket"
	washDone    = 0.9       // помыто столько — сторона чистая целиком
	washRadius  = 0.13      // пятно губки, м
	washUse     = 1.0 / 800 // воды в губке на клетку: хватает примерно на две стороны
	spongePrice = 20
)

var (
	spongeSize = V3{0.14, 0.048, 0.09}
	bucketSize = V3{0.3, 0.3, 0.3}
	spongeCol  = color.RGBA{238, 200, 70, 255}
	spongePad  = color.RGBA{44, 118, 70, 255}
	bucketCol  = color.RGBA{56, 108, 188, 255}
	soapCol    = color.RGBA{168, 200, 204, 255}
	foamCol    = color.RGBA{248, 250, 252, 255}
)

func isSponge(id string) bool { return id == spongeID }
func isBucket(id string) bool { return id == bucketID }

// panelGrime — грязь рисуемой панели: у стороны, помытой губкой, её нет (-1 — как у машины).
var panelGrime = -1.0

// grimeOf — сколько грязи на том, что сейчас рисуется.
func grimeOf(cd *CarData) float64 {
	if panelGrime >= 0 {
		return panelGrime
	}
	return cd.Grime
}

// washKeys — что моется у машины cd: стороны кузова, крылья и капот (если стоят).
func washKeys(cd *CarData) []string {
	keys := bodyZones(cd)
	for _, id := range onCarParts {
		if cd.In(id) {
			keys = append(keys, id)
		}
	}
	return keys
}

// washedZone — сторона key машины помыта целиком (клетки уже не нужны: метка {2}).
func (c *CarData) washedZone(key string) bool {
	w := c.Washed[key]
	return len(w) == 1 && w[0] == 2
}

// washedCount — сколько сторон помыто целиком и сколько их всего.
func (c *CarData) washedCount() (int, int) {
	keys := washKeys(c)
	n := 0
	for _, k := range keys {
		if c.washedZone(k) {
			n++
		}
	}
	return n, len(keys)
}

// washedFrac — какая часть машины помыта (0..1).
func (c *CarData) washedFrac() float64 {
	if c.Washed == nil {
		return 0
	}
	keys := washKeys(c)
	sum := 0.0
	for _, k := range keys {
		w := c.Washed[k]
		switch {
		case c.washedZone(k):
			sum++
		case len(w) > 1:
			if s, ok := surfFor(c, k); ok {
				sum += s.coverage(w)
			}
		}
	}
	return sum / float64(len(keys))
}

// flattenWash — машина поехала (или её облило водой): помытые места снова пылятся, но грязи
// на машине в целом меньше — сколько было на непомытом.
func (c *CarData) flattenWash() {
	if c.Washed == nil {
		return
	}
	c.Grime *= 1 - c.washedFrac()
	c.Washed = nil
}

// glassGrime — пыль на стёклах: чем больше сторон помыто, тем стёкла чище.
func glassGrime(cd *CarData) float64 {
	if cd.Washed == nil || cd.Grime <= 0 {
		return cd.Grime
	}
	n, all := cd.washedCount()
	return cd.Grime * (1 - float64(n)/float64(all))
}

// ---------- губка в руках ----------

type washHit struct {
	cd   *CarData
	key  string
	s    sandSurf
	pose Pose
	u, v float64
	p    V3 // точка в мире
	dist float64
}

// carWashHit — какое место своей машины под губкой (в пределах вытянутой руки). Моется
// текущая машина и любая своя во дворе; бампер и фары губке не мешают (они не пачкаются).
func (gm *Game) carWashHit() (washHit, bool) {
	o, d := gm.camRay()
	best := washHit{dist: 1.7}
	ok := false
	try := func(cd *CarData, key string, s sandSurf, pose Pose, part bool) {
		lo := pose.ToLocal(o)
		ld := pose.ToLocal(o.Add(d)).Sub(lo)
		dn := ld.Dot(s.f.N)
		if dn > -1e-4 {
			return
		}
		t := s.f.C.Sub(lo).Dot(s.f.N) / dn
		if t <= 0 || t >= best.dist {
			return
		}
		p := lo.Add(ld.Mul(t))
		q := p.Sub(s.f.C)
		u, v := q.Dot(s.f.R)/s.f.Sz.X+0.5, q.Dot(s.f.U)/s.f.Sz.Y+0.5
		if u < 0 || u > 1 || v < 0 || v > 1 || (!part && openAt(cd, key, p)) || !s.metal(u, v) {
			return // мимо: проём, стекло, арка, открытая дверь, дерево
		}
		best = washHit{cd: cd, key: key, s: s, pose: pose, u: u, v: v, p: pose.ToWorld(p), dist: t}
		ok = true
	}
	cars := append([]*CarData{&gm.st.CarData}, gm.st.Owned...)
	for ci, cd := range cars {
		cp := cd.Pose()
		if ci == 0 {
			cp = gm.car.Pose()
		}
		if cp.P.Dist2D(o) > 6 {
			continue
		}
		for _, k := range bodyZones(cd) {
			s, _ := surfFor(cd, k)
			pose := cp
			if k == "front" {
				f := cd.Dent[0]
				pose = cp.Then(Pose{P: V3{0, -0.02 * f, -0.15 * f}}) // передок смят вместе с панелью
			}
			try(cd, k, s, pose, false)
		}
		for _, id := range onCarParts {
			if !cd.In(id) {
				continue
			}
			s, ok2 := surfFor(cd, id)
			if !ok2 {
				continue
			}
			pd := PartByID[id]
			var pose Pose
			if ci == 0 {
				pose, _ = gm.partPose(pd)
			} else {
				pose = cp
				if id == "hood" {
					pose = hoodPoseFor(cd, cp)
				}
				pose = dentPose(cd, pd, pose)
			}
			try(cd, id, s, pose, true)
		}
	}
	return best, ok
}

// bucketAim — смотришь на ведро (с губкой в руках вещи под прицел не попадают).
func (gm *Game) bucketAim() bool {
	it := gm.st.Items[bucketID]
	if it == nil {
		return false
	}
	o, d := gm.camRay()
	t, ok := rayPoseBox(o, d, gm.itemPose(it), V3{}, bucketSize.Half().Add(V3{0.04, 0.04, 0.04}))
	return ok && t < reach
}

// spongeInBucket — губка лежит в ведре.
func (gm *Game) spongeInBucket() bool {
	sp, b := gm.st.Items[spongeID], gm.st.Items[bucketID]
	if sp == nil || b == nil || sp.Car != b.Car {
		return false
	}
	return math.Hypot(sp.P.X-b.P.X, sp.P.Z-b.P.Z) < 0.12 && sp.P.Y < b.P.Y+bucketSize.Y/2+0.03
}

// wetSponge — R по ведру с губкой в руках: намочить.
func (gm *Game) wetSponge() {
	gm.st.SpongeWet = 1
	gm.snd.Click(9)
	gm.Msg("Губка в мыльной воде — можно мыть (зажми ЛКМ по машине)")
}

// spongeToBucket — ПКМ по ведру: губку — в ведро (там она и намокнет).
func (gm *Game) spongeToBucket() {
	b := gm.st.Items[bucketID]
	if b == nil {
		return
	}
	gm.st.Items[spongeID] = &Item{P: b.P.Add(V3{0, 0.07 + spongeSize.Y/2, 0}), Yaw: b.Yaw + 0.4, Car: b.Car}
	gm.held = ""
	gm.st.SpongeWet = 1
	gm.snd.Click(9)
}

// washTick — губка в руках: ЛКМ по своей машине — мыть.
func (gm *Game) washTick(dt float64) {
	s := gm.st
	gm.washAim = nil
	gm.washT = math.Max(0, gm.washT-dt)
	gm.foam = tickFoam(gm.foam, dt)
	if s.Started && !s.SpongeGiven && !gm.netGuest() {
		gm.giveSponge()
	}
	if !isSponge(gm.held) || gm.inCar {
		return
	}
	// в реке, в море и в луже по колено губка намокает сама
	if (gm.swim.Depth > 0.3 || gm.world.floodDepthAt(gm.px, gm.pz) > 0.15) && s.SpongeWet < 0.99 {
		s.SpongeWet = 1
		gm.Msg("Губка намокла")
	}
	h, ok := gm.carWashHit()
	if !ok {
		return
	}
	gm.washAim = &h
	if !mouseDownL() {
		return
	}
	cd := h.cd
	switch {
	case cd.Grime < 0.03:
		gm.sandNote("Машина и так чистая")
		return
	case cd.washedZone(h.key):
		return
	case s.SpongeWet <= 0:
		gm.sandNote("Губка сухая — намочи её в ведре (R по ведру) или в реке")
		return
	}
	if cd.Washed == nil {
		cd.Washed = map[string][]byte{}
	}
	w := cd.Washed[h.key]
	if len(w) != h.s.nx*h.s.ny {
		w = make([]byte, h.s.nx*h.s.ny)
		cd.Washed[h.key] = w
	}
	n := 0
	px, py := (h.u-0.5)*h.s.f.Sz.X, (h.v-0.5)*h.s.f.Sz.Y
	for j := 0; j < h.s.ny; j++ {
		for i := 0; i < h.s.nx; i++ {
			u, v := h.s.cellAt(i, j)
			if w[j*h.s.nx+i] == 0 && math.Hypot((u-0.5)*h.s.f.Sz.X-px, (v-0.5)*h.s.f.Sz.Y-py) < washRadius && h.s.metal(u, v) {
				w[j*h.s.nx+i] = 1
				n++
			}
		}
	}
	s.SpongeWet = math.Max(0, s.SpongeWet-float64(n)*washUse-dt*0.003)
	if gm.washT <= 0.1 {
		gm.snd.Click(9) // шорк-шорк
		gm.washT = 0.45
	}
	gm.washRub += dt
	nrmW := dirTo(h.pose, h.s.f.N)
	if rand.Float64() < dt*14 {
		gm.foam = addFoam(gm.foam, h.p, nrmW)
	}
	if h.s.coverage(w) >= washDone {
		gm.finishWash(h)
	}
}

// finishWash — сторона помыта целиком; все стороны — машина чистая.
func (gm *Game) finishWash(h washHit) {
	cd := h.cd
	cd.Washed[h.key] = []byte{2}
	gm.snd.Click(5)
	n, all := cd.washedCount()
	if n >= all {
		cd.Grime, cd.Washed = 0, nil
		gm.achieve("wash")
		gm.Good("Машина помыта губкой — блестит! Стёкла тоже чистые")
		return
	}
	gm.Msg(fmt.Sprintf("«%s»: помыто. Чистых сторон: %d из %d", sandName(h.key), n, all))
}

// giveSponge — один раз: ведро с губкой в гараже у правой стены (и в старых сохранениях).
func (gm *Game) giveSponge() {
	s := gm.st
	s.SpongeGiven = true
	if s.Items[bucketID] != nil || s.Items[spongeID] != nil {
		return
	}
	G := gm.world.G
	spot := V3{G.X + 3.95, bucketSize.Y / 2, G.Z - 1.6}
	for _, c := range []V3{{3.95, 0, -1.6}, {3.95, 0, -2.3}, {0.3, 0, 4.3}, {-1.4, 0, 4.3}, {-4.2, 0, 4.2}} {
		p := V3{G.X + c.X, bucketSize.Y / 2, G.Z + c.Z}
		free := true
		for _, it := range s.Items {
			if !it.Car && it.P.Y < 0.45 && math.Hypot(it.P.X-p.X, it.P.Z-p.Z) < 0.45 {
				free = false
			}
		}
		if free {
			spot = p
			break
		}
	}
	s.Items[bucketID] = &Item{P: spot, Yaw: 0.3}
	s.Items[spongeID] = &Item{P: spot.Add(V3{0, 0.07 + spongeSize.Y/2, 0}), Yaw: 0.7}
	s.SpongeWet = 1
}

// buySponge — в магазине: новая губка (и ведро, если его нет) — у ворот гаража.
func (gm *Game) buySponge() {
	s := gm.st
	haveSponge := s.Items[spongeID] != nil || gm.held == spongeID
	haveBucket := s.Items[bucketID] != nil || gm.held == bucketID
	if haveSponge && haveBucket {
		gm.Msg("Губка и ведро у тебя уже есть")
		return
	}
	if s.Money < spongePrice {
		gm.Warn("Не хватает денег")
		return
	}
	s.Money -= spongePrice
	if s.Items[bucketID] == nil && gm.held != bucketID {
		s.Items[bucketID] = &Item{P: gm.deliverySpot(bucketSize)}
	}
	if s.Items[spongeID] == nil && gm.held != spongeID {
		s.Items[spongeID] = &Item{P: gm.deliverySpot(spongeSize)}
	}
	s.SpongeWet = 1
	gm.Good("Губка и ведро с мыльной водой — у ворот гаража")
}

// ---------- пена ----------

type foamBlob struct {
	p, n V3
	age  float64
	r    float64
}

func addFoam(f []foamBlob, p, n V3) []foamBlob {
	if len(f) > 140 {
		f = f[1:]
	}
	j := V3{(rand.Float64() - 0.5) * 0.16, (rand.Float64() - 0.5) * 0.12, (rand.Float64() - 0.5) * 0.16}
	j = j.Sub(n.Mul(j.Dot(n))) // по поверхности
	return append(f, foamBlob{p: p.Add(j), n: n, r: 0.012 + rand.Float64()*0.022})
}

func tickFoam(f []foamBlob, dt float64) []foamBlob {
	out := f[:0]
	for _, b := range f {
		b.age += dt
		if b.age < 7 {
			b.p.Y -= dt * 0.004 // пена медленно сползает
			out = append(out, b)
		}
	}
	return out
}

// drawFoam — мыльная пена на кузове (тает за несколько секунд).
func (gm *Game) drawFoam() {
	for _, b := range gm.foam {
		k := 1 - b.age/7
		r := b.r * (0.6 + 0.4*k)
		c := b.p.Add(b.n.Mul(0.008 + r*0.4))
		sphere(rv(c), float32(r), withA(foamCol, uint8(230*k)))
	}
}

// ---------- отрисовка ----------

// drawWashPatches — помытые места на панели min..max: чистая краска поверх пыли.
func drawWashPatches(cd *CarData, key string, min, max V3, k float64) {
	if key == "" || !lodHi || bareMetal || cd.Washed == nil || panelGrime == 0 || cd.Grime < 0.03 {
		return
	}
	w := cd.Washed[key]
	if len(w) < 2 {
		return
	}
	s, ok := surfFor(cd, key)
	if !ok || len(w) != s.nx*s.ny {
		return
	}
	up := shade(frostTint(cd, dentColor(cd, cd.BodyColor())), k)
	lo := shade(frostTint(cd, dentColor(cd, cd.LowerColor())), k)
	rust := cd.Rust
	if panelRust >= 0 {
		rust = panelRust
	}
	for _, low := range []bool{true, false} {
		col, metal := up, cd.Metal
		if low {
			col, metal = lo, cd.LowerMetal()
		}
		m := matPaint
		if metal {
			m = matMetallic
		}
		withMat(m, rust, func() {
			cellQuads(s, w, min, max, 0.009, func(a, b, c, d V3) {
				if ((a.Y+c.Y)/2 < beltY) == low {
					quad(a, b, c, d, col)
				}
			})
		})
	}
}

// drawSpongeModel — губка: мягкая жёлтая, сверху зелёный жёсткий слой; мокрая — темнее.
func drawSpongeModel(wet float64, hl bool) {
	y := mixCol(spongeCol, color.RGBA{190, 146, 36, 255}, 0.55*clamp(wet, 0, 1))
	pad := spongePad
	if hl {
		y, pad = shade(y, 1.2), shade(pad, 1.25)
	}
	withMat(matFabric, 0, func() {
		rbox(V3{0, -0.006, 0}, V3{0.14, 0.036, 0.09}, 0.013, y)
	})
	withMat(matFabric, 0.2, func() {
		rbox(V3{0, 0.0175, 0}, V3{0.136, 0.011, 0.086}, 0.004, pad)
	})
	// поры по бокам
	pore := shade(y, 0.72)
	for i := 0; i < 9; i++ {
		x := -0.055 + float64(i)*0.0138
		yy := -0.012 + 0.012*hash2(float64(i), 1.3)
		ellipsoid(V3{x, yy, 0.0445}, 0.0035, 0.0028, 0.0012, pore)
		ellipsoid(V3{x + 0.006, yy + 0.006*hash2(2.1, float64(i)), -0.0445}, 0.0032, 0.0026, 0.0012, pore)
	}
}

// drawBucketModel — пластиковое ведро с мыльной водой и пеной, ручка из проволоки.
func drawBucketModel(hl, foam bool) {
	col := bucketCol
	if hl {
		col = shade(col, 1.25)
	}
	h := bucketSize.Y / 2
	withMat(matPlastic, 0.05, func() {
		// стенки: снаружи от дна к ободу, потом внутрь и вниз до дна изнутри
		lathe(V3{0, -h, 0}, 'y', [][2]float64{{0, 0}, {0.108, 0}, {0.114, 0.008}, {0.138, 0.262}, {0.148, 0.272}, {0.149, 0.285}, {0.141, 0.29}, {0.133, 0.28}, {0.106, 0.018}, {0, 0.018}}, 30, col)
		// ушки ручки
		for _, sx := range []float64{1, -1} {
			ellipsoid(V3{sx * 0.146, h - 0.04, 0}, 0.01, 0.018, 0.016, shade(col, 0.9))
		}
	})
	withMat(matSteel, 0.2, func() {
		// ручка лежит, откинутая на бок ведра
		var pts []V3
		for i := 0; i <= 12; i++ {
			a := float64(i) / 12 * math.Pi
			pts = append(pts, V3{math.Cos(a) * 0.15, h - 0.04 + math.Sin(a)*0.05, -math.Sin(a) * 0.09})
		}
		tube(pts, 0.0035, 6, color.RGBA{170, 172, 176, 255}, true)
	})
	// мыльная вода и пена
	wy := -h + 0.22
	withMat(matDefault, 0, func() {
		lathe(V3{0, wy, 0}, 'y', [][2]float64{{0, 0}, {0.129, 0}}, 26, soapCol)
	})
	if foam {
		for i := 0; i < 14; i++ {
			a := float64(i) * 2.4
			r := 0.03 + 0.085*hash2(float64(i), 4.1)
			ellipsoid(V3{math.Cos(a) * r, wy + 0.006, math.Sin(a) * r}, 0.028, 0.012, 0.024, shade(foamCol, 0.96+0.04*hash2(float64(i), 1)))
		}
	}
}

// drawSpongeHand — губка в правой руке; когда моешь — рука трёт кругами.
func (gm *Game) drawSpongeHand(o, f, r, u, shR V3, bob float64) {
	V := func(x, y, z float64) V3 { return o.Add(r.Mul(x)).Add(u.Mul(y)).Add(f.Mul(z)) }
	w := V(0.17, -0.2-bob, 0.36)
	if h := gm.washAim; h != nil && mouseDownL() {
		// рука тянется к кузову и трёт кругами
		to := h.p.Sub(o)
		reachK := clamp(to.Len()-0.25, 0, 0.35)
		w = o.Add(nrm(to).Mul(0.3 + reachK)).Add(r.Mul(0.06)).Add(u.Mul(-0.06))
		a := gm.washRub * 11
		w = w.Add(r.Mul(math.Cos(a) * 0.035)).Add(u.Mul(math.Sin(a) * 0.03))
	}
	dir := f.Mul(0.8).Add(u.Mul(-0.35)).Norm()
	x := cross3(u, dir).Norm()
	toolFrame(w.Add(dir.Mul(0.06)).Add(u.Mul(-0.02)), x, cross3(dir, x), dir, func() {
		mPush()
		mRotate(-90, 1, 0, 0)
		drawSpongeModel(gm.st.SpongeWet, false)
		mPop()
	})
	drawArm(shR, w, dir, r, 1, 0.8)
}

// drawWashHUD — губка наведена на машину: что моем, сколько, вода в губке.
func (gm *Game) drawWashHUD() {
	h := gm.washAim
	if h == nil || !isSponge(gm.held) {
		return
	}
	cd := h.cd
	n, all := cd.washedCount()
	pct := 100
	if !cd.washedZone(h.key) {
		var w []byte
		if cd.Washed != nil {
			w = cd.Washed[h.key]
		}
		pct = int(h.s.coverage(w) * 100)
	}
	line1 := fmt.Sprintf("Мойка «%s» · %d%%", sandName(h.key), pct)
	line2 := fmt.Sprintf("Зажми ЛКМ и три губкой · чистых сторон: %d из %d · вода в губке %d%%", n, all, int(gm.st.SpongeWet*100))
	switch {
	case cd.Grime < 0.03:
		line1 = "Машина и так чистая"
	case gm.st.SpongeWet <= 0:
		line2 = "Губка сухая — R по ведру (или зайди в воду)"
	}
	cx := ScreenW / 2
	wd := math.Max(txtW(line1, 20), txtW(line2, 16)) + 40
	rect(cx-wd/2, ScreenH-226, wd, 56, color.RGBA{20, 22, 28, 220})
	txtC(line1, cx, ScreenH-221, 20, color.RGBA{190, 230, 255, 255})
	txtC(line2, cx, ScreenH-195, 16, colInfo)
}

// spongeHint — нижняя подсказка, когда губка в руках.
func (gm *Game) spongeHint() string {
	if gm.bucketAim() {
		return "R — намочить губку · ПКМ — положить губку в ведро"
	}
	return fmt.Sprintf("Губка (вода %d%%): ЛКМ по своей машине — мыть · R по ведру — намочить · ПКМ — положить", int(gm.st.SpongeWet*100))
}
