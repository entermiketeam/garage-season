package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Погода Белграда — по настоящему месяцу (climate.go): от месяца температура, от температуры
// погода. Мороз — снег (зимой бывают метели: ветер, ничего не видно), около нуля — мокрый снег,
// тепло — дождь, весной Сава и Дунав выходят из берегов и топят низины (вода по колено, машина
// еле едет, грязь). Снег лежит (белые крыши и поля, скользкие дороги, сугробы), пока не потеплеет.

const (
	wxClear = iota
	wxFlood
	wxSnow
	wxRain
)

const (
	floodMaxDepth = 0.85 // м — в пик у рек вода по колено и выше
	floodBase     = 0.22 // м — а по всей округе (и в гараже) — по щиколотку
	blizzardK     = 0.8  // снегопад сильнее этого — метель
)

// уровни для отрисовки и физики (0..1); обновляются каждый кадр
var snowNow, floodNow, gloomNow, precipNow float64

var (
	precipSnow   bool    // осадки — снег (иначе дождь); помнится, пока последние снежинки тают в воздухе
	hazeNow      float64 // мгла: метель, ливень — видно недалеко (0..1)
	windNow      float64 // ветер, м/с
	windDirNow   = V3{1, 0, 0}
	windOffX     float64 // куда ветер унёс снег и капли (м)
	windOffZ     float64
	airTempNow   float64 // температура воздуха, °C
	waterColdNow bool    // месяц холодный — в реке ледяная вода
)

func floodDepthMax() float64 { return floodNow * floodMaxDepth }

// floodDepthAt — глубина разлившейся воды в точке (0 — сухо): у рек — по колено и выше,
// дальше мельче, но затапливает всё — улицы, дворы, гараж.
func (w *World) floodDepthAt(x, z float64) float64 {
	if floodNow <= 0 || len(w.Rivers) == 0 {
		return 0
	}
	near := clamp(1-w.riverEdge(x, z)/350, 0, 1)
	return floodNow * (floodBase + (floodMaxDepth-floodBase)*near*near)
}

// iceWater — вода ледяная: зимний месяц или вокруг всё в снегу.
func iceWater() bool { return snowNow > 0.3 || waterColdNow }

func (gm *Game) weatherTick(dt float64) {
	s := gm.st
	h := dt * gameMinutePerSec / 60 // игровых часов за кадр
	host := !gm.netGuest()          // у гостя погода — от хозяина
	if host {
		gm.seasonTick()
	}
	t := gm.airTemp()
	c := climateOf(s)
	airTempNow, waterColdNow = t, (c.Max+c.Min)/2 < 6
	// старое сохранение: снегопад уже кончился (снег тает сам) или идёт без силы
	if s.Wx == wxSnow && s.WxPhase == 2 {
		s.Wx, s.WxPhase = wxClear, 0
	}
	if (s.Wx == wxSnow || s.Wx == wxRain) && s.WxK <= 0 {
		s.WxK = 0.5
	}
	if host {
		// кубик — раз в 6 игровых часов
		if slot := s.Day*4 + int(s.Hour/6) + 1; s.WxDay != slot {
			s.WxDay = slot
			if s.Wx == wxClear {
				gm.rollWeather(t)
			}
		}
		switch {
		case s.Wx == wxSnow && t > 2.5:
			s.Wx = wxRain
			gm.Msg("Потеплело — снег перешёл в дождь")
		case s.Wx == wxRain && t < 0:
			s.Wx = wxSnow
			gm.Msg("Похолодало — дождь перешёл в снег")
		}
		if s.Wx == wxSnow || s.Wx == wxRain {
			s.WxT -= h
			if s.WxT <= 0 {
				gm.precipEnds()
			}
		}
	}
	if s.Wx == wxFlood {
		s.Flood = gm.wxPhase(s.Flood, h, 2, 5)
	}
	// снег на земле: идёт — прибывает (чем гуще, тем быстрее), в мороз лежит, в оттепель тает
	if s.Wx == wxSnow {
		wet := clamp(1-t/2.5, 0.15, 1) // мокрый снег около нуля почти весь тает на земле
		s.Snow = math.Min(1, s.Snow+h*(0.25+s.WxK)/1.2*wet)
	}
	if t > 0 && s.Snow > 0 && s.Wx != wxSnow {
		melt := h * t / 30
		if s.Wx == wxRain {
			melt *= 2
		}
		if s.Snow = math.Max(0, s.Snow-melt); s.Snow == 0 && host {
			gm.Msg("Снег растаял")
		}
	}
	// тучи, осадки, ветер, мгла
	k := 0.0
	switch {
	case s.Wx == wxSnow || s.Wx == wxRain:
		k = s.WxK
	case s.Wx == wxFlood && s.WxPhase < 2:
		k = 0.75 // пока вода прибывает — льёт
	}
	if k > 0 {
		precipSnow = s.Wx == wxSnow
	}
	cloud := 0.0
	if k > 0 {
		cloud = 0.6 + 0.4*k
	}
	gloomNow = approach(gloomNow, cloud, dt/20)
	precipNow = approach(precipNow, k, dt/12)
	haze, wind := 0.3*precipNow, 1+3*precipNow
	if precipSnow {
		haze = math.Pow(clamp((precipNow-0.3)/0.6, 0, 1), 1.3)
		wind = 1.5 + 9*clamp((precipNow-0.6)/0.4, 0, 1)
	}
	hazeNow = approach(hazeNow, haze, dt/10)
	windNow = approach(windNow, wind, dt*2)
	// ветер: у каждого дня своё направление, за сутки плавно поворачивает к завтрашнему
	a0, a1 := hash01(s.Day, 61)*2*math.Pi, hash01(s.Day+1, 61)*2*math.Pi
	da := math.Remainder(a1-a0, 2*math.Pi)
	a := a0 + da*clamp(s.Hour/24, 0, 1) + 0.5*math.Sin(s.Hour*0.8)
	windDirNow = V3{math.Cos(a), 0, math.Sin(a)}
	windOffX += windDirNow.X * windNow * dt
	windOffZ += windDirNow.Z * windNow * dt
	floodNow, snowNow = s.Flood, s.Snow
}

// rollWeather — бросок кубика: будут ли осадки и какие — по температуре и месяцу.
func (gm *Game) rollWeather(t float64) {
	c := climateOf(gm.st)
	if rand.Float64() >= c.P {
		return
	}
	switch {
	case t <= 2.5:
		gm.startWeather(wxSnow)
	case rand.Float64() < c.Flood:
		gm.startWeather(wxFlood)
	default:
		gm.startWeather(wxRain)
	}
}

// precipEnds — снегопад или дождь кончился (снег остаётся лежать).
func (gm *Game) precipEnds() {
	s := gm.st
	switch {
	case s.Wx == wxSnow && s.WxK >= blizzardK:
		gm.Msg("Метель стихла")
	case s.Wx == wxSnow:
		gm.Msg("Снегопад закончился")
	default:
		gm.Msg("Дождь закончился")
	}
	s.Wx, s.WxPhase, s.WxT = wxClear, 0, 0
}

// wxPhase — разлив: вода прибывает за rise часов, держится, уходит за fall часов.
func (gm *Game) wxPhase(lvl, h, rise, fall float64) float64 {
	s := gm.st
	switch s.WxPhase {
	case 0:
		lvl += h / rise
		if lvl >= 1 {
			lvl, s.WxPhase = 1, 1
		}
	case 1:
		s.WxT -= h
		if s.WxT <= 0 {
			s.WxPhase = 2
		}
	default:
		lvl -= h / fall
		if lvl <= 0 {
			lvl = 0
			gm.Msg("Вода ушла — Сава и Дунав вернулись в берега")
			s.Wx, s.WxPhase = wxClear, 0
		}
	}
	return lvl
}

func (gm *Game) startWeather(kind int) {
	s := gm.st
	switch kind {
	case wxFlood:
		s.Wx, s.WxPhase, s.WxK = wxFlood, 0, 0.75
		s.WxT = 4 + rand.Float64()*4
		gm.addNews("НАВОДНЕНИЕ: Сава и Дунай вышли из берегов, вода идёт по улицам городка и окраинам. Машины — на возвышенности!")
		gm.Warn("Сава и Дунав вышли из берегов! Низины Белграда затоплены — по воде езжай медленно")
	case wxSnow:
		gm.startSnow(rand.Float64() < climateOf(s).Blizzard)
	case wxRain:
		gm.startRain()
	}
}

// startSnow — пошёл снег: чем холоднее, тем гуще. Метель — ветер несёт снег, видно на сотню
// метров. Около нуля — мокрый снег, слабый.
func (gm *Game) startSnow(blizzard bool) {
	s := gm.st
	t := gm.airTemp()
	first := s.Snow < 0.3
	s.Wx, s.WxPhase = wxSnow, 0
	s.WxT = 4 + rand.Float64()*6
	s.WxK = 0.35 + 0.4*rand.Float64()
	if t < -5 {
		s.WxK += 0.05
	}
	switch {
	case blizzard:
		s.WxK = 0.85 + 0.15*rand.Float64()
		gm.addNews("МЕТЕЛЬ: Белград заметает, видно на сотню метров, на дорогах заносы. Без нужды из дома не выезжайте")
		gm.Warn("Метель! Ничего не видно, дороги заметает — езжай медленно")
	case t > 0.5:
		s.WxK = math.Min(s.WxK, 0.45)
		gm.Msg("Пошёл мокрый снег")
	case first:
		gm.addNews("СНЕГОПАД: город заносит снегом, на дорогах колеи. Машины на улице покрываются снегом и инеем")
		gm.Warn("На Белград обрушился снегопад — дороги скользкие, город в сугробах")
	default:
		gm.Msg("Снова пошёл снег")
	}
}

// startRain — пошёл дождь (сильный — ливень).
func (gm *Game) startRain() {
	s := gm.st
	s.Wx, s.WxPhase = wxRain, 0
	s.WxT = 2 + rand.Float64()*4
	s.WxK = 0.3 + 0.7*rand.Float64()
	if s.WxK > 0.75 {
		gm.Msg("Ливень! Видно плохо — не гони")
		return
	}
	gm.Msg("Пошёл дождь")
}

// weatherText — строка под часами: температура и что за погода.
func (gm *Game) weatherText() (string, color.RGBA) {
	s := gm.st
	t := gm.airTemp()
	deg := degC(t)
	col := color.RGBA{230, 232, 236, 255}
	switch {
	case t < 0:
		col = color.RGBA{190, 220, 255, 255}
	case t >= 25:
		col = color.RGBA{255, 205, 130, 255}
	}
	switch {
	case s.Wx == wxFlood && s.WxPhase < 2:
		return deg + " · " + fmt.Sprintf("наводнение %d%%", int(s.Flood*100+0.5)), color.RGBA{120, 180, 240, 255}
	case s.Wx == wxFlood:
		return deg + " · вода уходит", color.RGBA{120, 180, 240, 255}
	case s.Wx == wxSnow && s.WxK >= blizzardK:
		return deg + " · метель", color.RGBA{235, 240, 250, 255}
	case s.Wx == wxSnow && t > 0.5:
		return deg + " · мокрый снег", color.RGBA{235, 240, 250, 255}
	case s.Wx == wxSnow:
		return deg + " · снегопад", color.RGBA{235, 240, 250, 255}
	case s.Wx == wxRain && s.WxK > 0.75:
		return deg + " · ливень", color.RGBA{170, 200, 230, 255}
	case s.Wx == wxRain:
		return deg + " · дождь", color.RGBA{170, 200, 230, 255}
	case s.Snow > 0.02 && t > 0:
		return deg + " · снег тает", col
	case t <= -15:
		return deg + " · трескучий мороз", col
	}
	return deg, col
}

// ---------- отрисовка ----------

// drawFlood — разлившаяся вода: гладь по всей округе, у рек глубже. Сетка 10 м вокруг камеры,
// у каждой вершины своя глубина; полупрозрачная, отражает небо. Строится один раз на квартал.
func (gm *Game) drawFlood(camP V3) {
	if floodNow <= 0.01 {
		return
	}
	const cell, R = 10.0, 26 // клеток в каждую сторону
	bx, bz := int(math.Floor(camP.X/40)), int(math.Floor(camP.Z/40))
	key := floodKey{bx, bz, int(floodNow * 50), snowQ()}
	col := withA(shade(riverCol(), 1.04), 178)
	cachedGeom(key, func() {
		w := gm.world
		cx, cz := float64(bx)*40+20, float64(bz)*40+20
		x0, z0 := math.Floor(cx/cell)*cell-R*cell, math.Floor(cz/cell)*cell-R*cell
		n := 2*R + 1
		ys := make([]float64, n*n)
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				ys[i*n+j] = math.Max(0.02, w.floodDepthAt(x0+float64(i)*cell, z0+float64(j)*cell))
			}
		}
		withMat(matGlass, 0, func() {
			for i := 0; i+1 < n; i++ {
				for j := 0; j+1 < n; j++ {
					xa, xb := x0+float64(i)*cell, x0+float64(i+1)*cell
					za, zb := z0+float64(j)*cell, z0+float64(j+1)*cell
					quad(V3{xa, ys[i*n+j], za}, V3{xa, ys[i*n+j+1], zb}, V3{xb, ys[(i+1)*n+j+1], zb}, V3{xb, ys[(i+1)*n+j], za}, col)
				}
			}
		})
	})
}

type floodKey struct{ bx, bz, lvl, snow int }

// drawPrecip — снежинки или капли дождя вокруг камеры (неподвижны относительно мира, их несёт
// ветер). Чем сильнее снегопад, тем гуще снег; в метель ветер несёт его почти вдоль земли.
// Под крышей гаража и мастерской и в салоне машины, где сидишь, не идёт.
func (gm *Game) drawPrecip(camP V3, t float64) {
	if precipNow < 0.03 {
		return
	}
	w := gm.world
	cab, cabP, roof := gm.inCar, Pose{}, 1.35
	if cab {
		cabP = gm.car.Pose()
		if boxy(gm.st.Body) {
			roof = 1.85 // фургон, микроавтобус
		}
	}
	sheltered := func(p V3) bool {
		if p.Y < w.roofOver(p.X, p.Z) {
			return true
		}
		if !cab || math.Abs(p.X-cabP.P.X) > 2.6 || math.Abs(p.Z-cabP.P.Z) > 2.6 {
			return false
		}
		// салон: от середины лобового стекла (вперёд — +Z) до заднего, под крышей
		l := cabP.ToLocal(p)
		return math.Abs(l.X) < 0.8 && l.Y < roof && l.Z > -2.0 && l.Z < 0.5
	}
	const size, height = 44.0, 22.0
	floor := 0.0
	if d := w.canyonDepth(camP.X, camP.Z); d > 0 {
		floor = -d - 0.5 // в каньоне снег идёт до самого дна
	}
	wd := windDirNow
	snow := precipSnow
	n, col := int(1400*precipNow), color.RGBA{170, 186, 204, 255}
	near := 0 // в метель снег густой у самого лица: ещё столько снежинок в кубе 16 м
	if snow {
		n, col = int(4000*precipNow), color.RGBA{246, 248, 252, 255}
		near = int(2200 * clamp((precipNow-0.5)/0.5, 0, 1))
	}
	for i := 0; i < n+near; i++ {
		fi := float64(i)
		box, hgt, keep := size, height, 2.5
		if i >= n {
			box, hgt, keep = 16, 10, 0.7
		}
		wrap := func(v, base float64) float64 {
			m := math.Mod(v-base, box)
			if m < 0 {
				m += box
			}
			return base - box/2 + m
		}
		gust := 0.75 + 0.5*hash01(i, 41) // одни снежинки ветер несёт быстрее других
		x, z := hash01(i, 11)*box*7+windOffX*gust, hash01(i, 23)*box*7+windOffZ*gust
		fall := 14.0
		if snow {
			fall = 1.1 + hash01(i, 31)*0.6
			x += math.Sin(t*0.8+fi) * 0.3 // кружится
			z += math.Cos(t*0.7+fi*1.3) * 0.3
		}
		x, z = wrap(x, camP.X), wrap(z, camP.Z)
		if math.Hypot(x-camP.X, z-camP.Z) < keep {
			continue
		}
		y := math.Mod(hash01(i, 37)*hgt-t*fall, hgt)
		if y < 0 {
			y += hgt
		}
		y += camP.Y - hgt*0.36
		if y < floor || !inView(V3{x, y, z}, 0.4) || sheltered(V3{x, y, z}) { // за спиной и сбоку не рисуем
			continue
		}
		v := V3{wd.X * windNow * gust, -fall, wd.Z * windNow * gust}
		if snow {
			drawFlake(V3{x, y, z}, v, camP, 0.05, col)
			continue
		}
		drawStreak(V3{x, y, z}, v, 0.008, 0.225, col) // капля: штрих, ветер его наклоняет
	}
}

// drawFlake — снежинка: мягкое пятнышко лицом к камере (в середине плотное, к краю тает
// без всякой кромки) радиусом r. На ветру вытягивается в штрих вдоль полёта — насколько
// полёт виден с камеры: летящая прямо в лицо остаётся круглой.
func drawFlake(c, v, camP V3, r float64, col color.RGBA) {
	f := c.Sub(camP)
	fl := f.Len()
	if fl < 0.05 {
		return
	}
	f = f.Mul(1 / fl)
	d := v.Sub(f.Mul(v.Dot(f))) // полёт, как его видно с камеры
	sp := d.Len()
	if sp < 1e-3 {
		d = cross3(f, V3{0, 1, 0})
		if d.Len() < 1e-3 {
			d = V3{1, 0, 0}
		}
		d, sp = d.Norm(), 0
	} else {
		d = d.Mul(1 / sp)
	}
	s := cross3(f, d)
	// дальние — крупнее, чем по правде: иначе за 20 м снег тает в точках мельче пикселя
	r *= clamp(0.8+0.035*fl, 0.8, 2.2)
	l := r * (1 + 0.12*math.Max(0, sp-2))
	edge := withA(col, 0)
	cs := circle(6)
	for k := 0; k < 6; k++ {
		p := c.Add(d.Mul(cs[2*k] * l)).Add(s.Mul(cs[2*k+1] * r))
		q := c.Add(d.Mul(cs[2*k+2] * l)).Add(s.Mul(cs[2*k+3] * r))
		triC(c, p, q, col, edge, edge)
	}
}

// drawStreak — капля дождя: два скрещённых прямоугольника полушириной w и полудлиной l,
// вытянутых вдоль скорости v.
func drawStreak(c, v V3, w, l float64, col color.RGBA) {
	d := v.Norm()
	p1 := cross3(d, V3{0, 1, 0})
	if p1.Len() < 1e-3 {
		p1 = V3{1, 0, 0}
	}
	p1 = p1.Norm()
	p2 := cross3(d, p1).Norm().Mul(w)
	p1 = p1.Mul(w)
	a, b := c.Sub(d.Mul(l)), c.Add(d.Mul(l))
	quad(a.Sub(p1), b.Sub(p1), b.Add(p1), a.Add(p1), col)
	quad(a.Sub(p2), b.Sub(p2), b.Add(p2), a.Add(p2), col)
}

// drawSplash — брызги из-под колёс, когда едешь по воде.
func (gm *Game) drawSplash(t float64) {
	c := &gm.car
	depth := gm.world.floodDepthAt(c.X, c.Z)
	if depth < 0.05 || math.Abs(c.V) < 1.5 {
		return
	}
	cp := c.Pose()
	spray := color.RGBA{214, 216, 210, 255}
	k := math.Min(1, math.Abs(c.V)/12)
	for _, wpos := range []V3{{0.75, 0, 1.25}, {-0.75, 0, 1.25}, {0.75, 0, -1.2}, {-0.75, 0, -1.2}} {
		for i := 0; i < 5; i++ {
			ph := math.Mod(t*3+float64(i)*0.2, 1)
			side := 0.2 + 0.9*ph
			if wpos.X < 0 {
				side = -side
			}
			p := cp.ToWorld(V3{wpos.X + side, depth + 0.5*ph*k*(1-ph)*4, wpos.Z - 0.3*ph})
			s := 0.06 + 0.1*ph
			quad(V3{p.X - s, p.Y - s, p.Z}, V3{p.X + s, p.Y - s, p.Z}, V3{p.X + s, p.Y + s, p.Z}, V3{p.X - s, p.Y + s, p.Z}, spray)
		}
	}
}

// snowOnCar — шапка снега на крыше, капоте и багажнике стоящей машины.
func snowOnCar(cd *CarData) {
	amt := snowAmount(cd)
	if amt < 0.2 {
		return
	}
	h := 0.02 + 0.1*amt
	cp := cd.Pose()
	pushPose(cp)
	roofY, z0, z1 := 1.32, -0.97, 0.27
	switch {
	case boxy(cd.Body):
		roofY, z0, z1 = 1.89, -2.05, 0.32
	case cd.Body == "wagon":
		z0 = -2.04
	case cd.Body == "pickup":
		z0 = cabBackZ(cd)
	case hatchBody(cd.Body):
		z0 = -1.55
	}
	drawBoxMM(V3{-0.7, roofY, z0 + 0.05}, V3{0.7, roofY + h, z1 - 0.05}, snowCol)
	if !boxy(cd.Body) && cd.In("hood") && cd.HoodOpen < 0.05 {
		drawBoxMM(V3{-0.72, 0.9, 0.85}, V3{0.72, 0.9 + h*0.8, 2.0}, snowCol) // капот
	}
	mPop()
}
