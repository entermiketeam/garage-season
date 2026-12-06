package main

import (
	"image/color"
	"math"
)

// Люди: пропорции взрослого человека, суставы (колени, локти), лицо, одежда.

type Look struct {
	Skin, Hair, Shirt, Sleeve, Pants, Shoes color.RGBA
	Hat                                     int // 0 нет, 1 кепка, 2 платок, 3 шлем
	HatCol                                  color.RGBA
	Skirt, Mustache, Overalls, Apron        bool
	ShortSkirt                              bool    // юбка до колена (у пешеходов)
	Hunch                                   float64 // сутулость, градусы
	Height                                  float64 // множитель роста
	SitThigh, SitKnee                       float64 // поза сидя
	RedNose                                 bool
}

var (
	lookNeighbor = Look{
		Skin: color.RGBA{222, 176, 145, 255}, Hair: color.RGBA{120, 115, 110, 255},
		Shirt: color.RGBA{170, 60, 50, 255}, Sleeve: color.RGBA{170, 60, 50, 255},
		Pants: color.RGBA{55, 80, 130, 255}, Shoes: color.RGBA{50, 40, 32, 255},
		Hat: 1, HatCol: color.RGBA{60, 65, 70, 255}, Mustache: true, Overalls: true, Height: 1.02,
	}
	lookGranny = Look{
		Skin: color.RGBA{228, 190, 165, 255}, Hair: color.RGBA{210, 210, 210, 255},
		Shirt: color.RGBA{110, 80, 110, 255}, Sleeve: color.RGBA{110, 80, 110, 255},
		Pants: color.RGBA{70, 60, 85, 255}, Shoes: color.RGBA{40, 35, 30, 255},
		Hat: 2, HatCol: color.RGBA{190, 60, 55, 255}, Skirt: true, Apron: true, Hunch: 14, Height: 0.92,
	}
	lookDrunk = Look{
		Skin: color.RGBA{215, 165, 140, 255}, Hair: color.RGBA{70, 60, 50, 255},
		Shirt: color.RGBA{45, 55, 110, 255}, Sleeve: color.RGBA{45, 55, 110, 255},
		Pants: color.RGBA{45, 55, 110, 255}, Shoes: color.RGBA{60, 55, 50, 255},
		Hat: 1, HatCol: color.RGBA{90, 90, 85, 255}, Mustache: true, RedNose: true, Hunch: 8, Height: 0.98,
	}
	lookPlayer = Look{
		Skin: color.RGBA{225, 185, 155, 255}, Hair: color.RGBA{90, 60, 40, 255},
		Shirt: color.RGBA{80, 100, 70, 255}, Sleeve: color.RGBA{80, 100, 70, 255},
		Pants: color.RGBA{50, 65, 100, 255}, Shoes: color.RGBA{30, 30, 30, 255}, Height: 1,
	}
)

const (
	poseWalk = iota
	poseSit
	poseWork
)

// smoothBody — рисуем человека: шары и «конечности» гладкие, из кэша сеток.
var smoothBody bool

type ellKey struct {
	rx, ry, rz float64
	col        color.RGBA
	mat        int
}

type limbKey struct {
	ra, rb, l float64
	col       color.RGBA
	mat       int
}

// drawSphereS — шар с простым освещением.
func drawSphereS(c V3, rx, ry, rz float64, col color.RGBA) {
	if smoothBody && !lodFar && math.Max(rx, math.Max(ry, rz)) >= 0.008 {
		mPush()
		mTranslate(float32(c.X), float32(c.Y), float32(c.Z))
		drawMesh(ellKey{rx, ry, rz, col, curMat}, func() { ellipsoid(V3{}, rx, ry, rz, col) })
		mPop()
		return
	}
	st, sl := sphereSeg(math.Max(rx, math.Max(ry, rz)))
	ct, cp := circle(2*st), circle(sl)
	pt := func(i, j int) (V3, V3) {
		sth, cth := ct[2*i+1], ct[2*i]
		n := V3{sth * cp[2*j], cth, sth * cp[2*j+1]}
		return V3{c.X + n.X*rx, c.Y + n.Y*ry, c.Z + n.Z*rz}, n
	}
	for i := 0; i < st; i++ {
		for j := 0; j < sl; j++ {
			a, na := pt(i, j)
			b, _ := pt(i+1, j)
			cc, _ := pt(i+1, j+1)
			d, _ := pt(i, j+1)
			k := 0.55 + 0.45*math.Max(0, na.Dot(lightDir))
			quad(a, b, cc, d, shade(col, k))
		}
	}
}

// drawLimb — сужающийся цилиндр от a к b (с освещением).
func drawLimb(a, b V3, ra, rb float64, col color.RGBA) {
	ax := b.Sub(a)
	l := ax.Len()
	if l < 1e-6 {
		return
	}
	ax = ax.Mul(1 / l)
	up := V3{0, 1, 0}
	if math.Abs(ax.Y) > 0.9 {
		up = V3{1, 0, 0}
	}
	u := V3{ax.Y*up.Z - ax.Z*up.Y, ax.Z*up.X - ax.X*up.Z, ax.X*up.Y - ax.Y*up.X}.Norm()
	v := V3{ax.Y*u.Z - ax.Z*u.Y, ax.Z*u.X - ax.X*u.Z, ax.X*u.Y - ax.Y*u.X}
	if smoothBody && !lodFar && math.Max(ra, rb) >= 0.01 {
		// гладкая «капсула» из кэша: строится вдоль +y, поворачивается к b
		lq := math.Round(l*200) / 200
		mPush()
		mTranslate(float32(a.X), float32(a.Y), float32(a.Z))
		curM.mul([9]float64{u.X, ax.X, v.X, u.Y, ax.Y, v.Y, u.Z, ax.Z, v.Z}, V3{})
		drawMesh(limbKey{ra, rb, lq, col, curMat}, func() { capsule(ra, rb, lq, col) })
		mPop()
		return
	}
	n := 10
	r := math.Max(ra, rb)
	switch {
	case r < 0.01 || lodFar:
		n = 5
	case r < 0.03:
		n = 7
	}
	cs := circle(n)
	for i := 0; i < n; i++ {
		d0 := u.Mul(cs[2*i]).Add(v.Mul(cs[2*i+1]))
		d1 := u.Mul(cs[2*i+2]).Add(v.Mul(cs[2*i+3]))
		k := 0.55 + 0.45*math.Max(0, d0.Add(d1).Norm().Dot(lightDir))
		quad(a.Add(d0.Mul(ra)), b.Add(d0.Mul(rb)), b.Add(d1.Mul(rb)), a.Add(d1.Mul(ra)), shade(col, k))
	}
	if r < 0.01 {
		return // у тонких линий (царапины, трещины) скругления не видно
	}
	drawSphereS(a, ra, ra, ra, col)
	drawSphereS(b, rb, rb, rb, col)
}

type skirtKey struct {
	l   float64
	col color.RGBA
	mat int
}

// drawSkirt — юбка: от талии расширяется книзу, ровный подол (не «колокол» с круглым дном).
func drawSkirt(l float64, col color.RGBA) {
	build := func() {
		hem := 0.2 + 0.11*l
		prof := [][2]float64{{0.15, 0.08}, {0.175, 0.02}, {0.19, -0.06}, {(0.19 + hem) / 2, -l * 0.5}, {hem, -l + 0.02}, {hem - 0.01, -l}}
		lathe(V3{}, 'y', prof, 16, col)
	}
	if smoothBody && !lodFar {
		drawMesh(skirtKey{l, col, curMat}, build)
		return
	}
	build()
}

// capsule — сужающаяся «капсула» вдоль +y: от 0 (радиус ra) до l (радиус rb), круглые концы.
func capsule(ra, rb, l float64, col color.RGBA) {
	var prof [][2]float64
	for k := 0; k <= 4; k++ {
		t := -math.Pi/2 + float64(k)/4*math.Pi/2
		prof = append(prof, [2]float64{ra * math.Cos(t), ra * math.Sin(t)})
	}
	for k := 0; k <= 4; k++ {
		t := float64(k) / 4 * math.Pi / 2
		prof = append(prof, [2]float64{rb * math.Cos(t), l + rb*math.Sin(t)})
	}
	sides := 12
	if math.Max(ra, rb) < 0.03 {
		sides = 9
	}
	lathe(V3{}, 'y', prof, sides, col)
}

// legPoints — бедро, колено, стопа для угла бедра и сгиба колена (градусы).
func legPoints(hip V3, thighDeg, kneeDeg float64) (V3, V3) {
	ta := thighDeg * math.Pi / 180
	knee := hip.Add(V3{0, -math.Cos(ta) * 0.44, math.Sin(ta) * 0.44})
	sa := (thighDeg - kneeDeg) * math.Pi / 180
	ankle := knee.Add(V3{0, -math.Cos(sa) * 0.42, math.Sin(sa) * 0.42})
	return knee, ankle
}

func armPoints(sh V3, upDeg, elbowDeg, side float64) (V3, V3) {
	ua := upDeg * math.Pi / 180
	elbow := sh.Add(V3{side * 0.03, -math.Cos(ua) * 0.29, math.Sin(ua) * 0.29})
	fa := (upDeg + elbowDeg) * math.Pi / 180
	hand := elbow.Add(V3{0, -math.Cos(fa) * 0.26, math.Sin(fa) * 0.26})
	return elbow, hand
}

// drawPerson — человек в позе p (локально z — вперёд, y — вверх, стопы на y=0).
func drawPerson(p Pose, lk *Look, phase float64, mode int) {
	if !inView(p.P.Add(V3{0, 0.9, 0}), 1.3) {
		return // за спиной или сбоку от камеры — не видно
	}
	defer func(old bool) { lodFar = old }(lodFar)
	lodFar = lodFar || farFrom(p.P, 30)
	defer func(old bool) { smoothBody = old }(smoothBody)
	smoothBody = !lodFar
	defer restoreMat(setMat(matFabric, 0)) // одежда — ткань (кожа и обувь — ниже свои)
	pushPose(p)
	mPush()
	h := lk.Height
	if h == 0 {
		h = 1
	}
	mScale(float32(h), float32(h), float32(h))
	sw := math.Sin(phase)
	hipY := 0.92
	if mode == poseSit {
		hipY = 0
	}
	// ---------- ноги ----------
	for _, side := range []float64{1, -1} {
		hip := V3{side * 0.1, hipY, 0}
		var knee, ankle V3
		switch mode {
		case poseSit:
			knee, ankle = legPoints(hip, lk.SitThigh, lk.SitKnee)
		default:
			th := sw * 24 * side
			bend := math.Max(0, -math.Sin(phase*1+0.6)*side) * 35
			if math.Abs(sw) < 0.01 {
				th, bend = 0, 4
			}
			knee, ankle = legPoints(hip, th, bend)
		}
		pc := lk.Pants
		if lk.Skirt && mode != poseSit {
			pc = color.RGBA{215, 190, 170, 255} // чулки
		}
		drawLimb(hip, knee, 0.075, 0.058, pc)
		drawLimb(knee, ankle, 0.055, 0.042, pc)
		// ботинок
		mPush()
		mTranslate(float32(ankle.X), float32(ankle.Y), float32(ankle.Z))
		if smoothBody {
			withMat(matVinyl, 0.3, func() {
				drawMesh(ellKey{0.1, 0.08, 0.25, lk.Shoes, -1}, func() {
					rbox(V3{0, -0.04, 0.05}, V3{0.1, 0.07, 0.25}, 0.03, lk.Shoes)
					rbox(V3{0, -0.072, 0.05}, V3{0.105, 0.02, 0.26}, 0.008, shade(lk.Shoes, 0.7)) // подошва
				})
			})
		} else {
			drawBox(V3{0, -0.035, 0.05}, V3{0.1, 0.08, 0.25}, lk.Shoes)
		}
		mPop()
	}
	// ---------- корпус ----------
	mPush()
	mTranslate(0, float32(hipY), 0)
	mRotate(float32(lk.Hunch), 1, 0, 0)
	if lk.Skirt {
		l := 0.6 // длинная юбка (бабушки) — почти до щиколоток
		if lk.ShortSkirt {
			l = 0.42 // до колена
		}
		if mode == poseSit {
			l = math.Max(0.12, l-0.4)
		}
		drawSkirt(l, lk.Pants)
	} else {
		drawSphereS(V3{0, 0.02, 0}, 0.17, 0.1, 0.12, lk.Pants) // таз
	}
	waist := lk.Shirt
	if lk.Overalls {
		waist = lk.Pants
	}
	drawLimb(V3{0, 0.05, 0}, V3{0, 0.3, 0}, 0.15, 0.16, waist) // живот
	drawSphereS(V3{0, 0.41, 0}, 0.19, 0.17, 0.115, lk.Shirt)   // грудь
	drawSphereS(V3{0, 0.5, -0.01}, 0.2, 0.07, 0.1, lk.Shirt)   // плечи — скатом к шее
	if lk.Overalls {
		drawBox(V3{0, 0.36, 0.105}, V3{0.22, 0.2, 0.02}, lk.Pants) // нагрудник комбинезона
		for _, sx := range []float64{-0.08, 0.08} {
			drawBox(V3{sx, 0.5, 0.1}, V3{0.035, 0.18, 0.02}, lk.Pants) // лямки
		}
	}
	if lk.Apron {
		drawBox(V3{0, 0.05, 0.16}, V3{0.3, 0.45, 0.02}, color.RGBA{230, 225, 210, 255})
	}
	// ---------- руки ----------
	for _, side := range []float64{1, -1} {
		sh := V3{side * 0.2, 0.5, 0}
		var up, el float64
		switch mode {
		case poseSit:
			up, el = 40, 35 // руки на руле
		case poseWork:
			up, el = 55+math.Sin(phase*2+side)*15, 40
		default:
			up, el = -sw*side*22, 12
			if math.Abs(sw) < 0.01 {
				up, el = 4, 8
			}
		}
		elbow, hand := armPoints(sh, up, el, side)
		drawSphereS(sh, 0.056, 0.056, 0.056, lk.Shirt)
		drawLimb(sh, elbow, 0.05, 0.042, lk.Sleeve)
		drawLimb(elbow, hand, 0.04, 0.034, lk.Sleeve)
		withMat(matPlastic, 0.15, func() { drawSphereS(hand, 0.04, 0.05, 0.035, lk.Skin) })
	}
	// ---------- голова ----------
	old := setMat(matPlastic, 0.15)                                   // кожа: мягкий матовый блик
	drawLimb(V3{0, 0.56, 0}, V3{0, 0.66, 0.01}, 0.05, 0.048, lk.Skin) // шея
	hc := V3{0, 0.77, 0.02}
	drawSphereS(hc, 0.095, 0.115, 0.105, lk.Skin)
	drawSphereS(hc.Add(V3{0, -0.06, 0.03}), 0.075, 0.06, 0.07, lk.Skin) // подбородок и щёки
	restoreMat(old)
	// глаза, брови, нос, уши, рот
	for _, sx := range []float64{-0.035, 0.035} {
		drawSphereS(hc.Add(V3{sx, 0.02, 0.092}), 0.013, 0.01, 0.006, color.RGBA{245, 245, 240, 255})
		drawSphereS(hc.Add(V3{sx, 0.02, 0.097}), 0.007, 0.007, 0.004, color.RGBA{50, 60, 80, 255})
		drawBox(hc.Add(V3{sx, 0.045, 0.094}), V3{0.03, 0.007, 0.006}, shade(lk.Hair, 0.7))
		drawSphereS(hc.Add(V3{sx * 2.7, 0, 0}), 0.015, 0.028, 0.02, shade(lk.Skin, 0.95))
	}
	nose := shade(lk.Skin, 0.95)
	if lk.RedNose {
		nose = color.RGBA{200, 80, 75, 255}
	}
	drawLimb(hc.Add(V3{0, 0.01, 0.1}), hc.Add(V3{0, -0.025, 0.118}), 0.012, 0.019, nose)
	drawBox(hc.Add(V3{0, -0.055, 0.095}), V3{0.04, 0.008, 0.006}, color.RGBA{150, 80, 75, 255})
	if lk.Mustache {
		drawBox(hc.Add(V3{0, -0.04, 0.1}), V3{0.07, 0.016, 0.012}, lk.Hair)
	}
	switch lk.Hat {
	case 1: // кепка
		drawSphereS(hc.Add(V3{0, 0.05, -0.005}), 0.1, 0.07, 0.11, lk.HatCol)
		drawBox(hc.Add(V3{0, 0.06, 0.11}), V3{0.15, 0.012, 0.09}, shade(lk.HatCol, 0.9))
	case 2: // платок
		drawSphereS(hc.Add(V3{0, 0.025, -0.01}), 0.108, 0.12, 0.115, lk.HatCol)
		drawSphereS(hc.Add(V3{0, -0.09, -0.06}), 0.035, 0.03, 0.03, lk.HatCol) // узелок
		drawSphereS(hc.Add(V3{0, 0.02, 0.06}), 0.085, 0.09, 0.055, lk.Skin)    // лицо из-под платка
	case 3: // шлем
		drawSphereS(hc.Add(V3{0, 0.03, -0.005}), 0.125, 0.12, 0.13, lk.HatCol)
	default:
		drawSphereS(hc.Add(V3{0, 0.045, -0.015}), 0.1, 0.085, 0.1, lk.Hair)
	}
	mPop() // корпус
	mPop() // масштаб
	mPop() // поза
}

// drawHumanoid — NPC в мире.
func drawHumanoid(n *NPC) {
	lk := &lookNeighbor
	switch {
	case n.Look != nil:
		lk = n.Look
	case n.Grandma:
		lk = &lookGranny
	case n.Drunk:
		lk = &lookDrunk
	}
	mode := poseWalk
	if n.State == nbFixing && !n.Grandma && !n.Drunk {
		mode = poseWork
	}
	pose := carPose(n.X, n.Z, n.H)
	body := pose
	phase := n.Walk
	if n.Drunk {
		body = pose.Then(Pose{R: math.Sin(n.Walk) * 0.07, Pt: math.Cos(n.Walk*0.7) * 0.04}) // качается
		phase = 0
	}
	if n.Hit > 0 {
		body = body.Then(Pose{Pt: -n.Hit * 0.35}) // отшатнулся
	}
	drawPerson(body, lk, phase, mode)
	if n.Carry {
		// мешок картошки в руке
		pushPose(pose)
		drawSphereS(V3{-0.27, 0.62, 0.1}, 0.15, 0.2, 0.12, color.RGBA{160, 130, 85, 255})
		mPop()
	}
}

// drawDriver — водитель на сиденье машины (виден при виде со стороны).
func drawDriver(cp Pose, seatX float64) {
	lk := lookPlayer
	lk.SitThigh, lk.SitKnee = 78, 8
	lk.Hunch, lk.Height = -20, 0.92 // откинулся на спинку
	drawPerson(cp.Then(Pose{P: V3{0.36 - seatX, 0.42, -0.36}}), &lk, 0, poseSit)
}

// drawRider — водитель мопеда.
func drawRider(mp Pose) {
	lk := lookPlayer
	lk.Hat, lk.HatCol = 3, color.RGBA{180, 40, 40, 255}
	lk.SitThigh, lk.SitKnee = 70, 50
	drawPerson(mp.Then(Pose{P: V3{0, 0.80, -0.32}}), &lk, 0, poseSit)
}

// drawDrunkInjector — инжектор в руке у Толика (пока не продал).
func drawDrunkInjector(n *NPC) {
	pushPose(carPose(n.X, n.Z, n.H).Then(Pose{R: math.Sin(n.Walk) * 0.07}))
	d := PartByID["injector"]
	drawPartShape(d, V3{-0.27, 0.86, 0.12}, d.Col)
	mPop()
}
