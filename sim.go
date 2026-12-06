package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"
)

// ---------- сообщения ----------

type Msg struct {
	Text string
	T    float64
	Col  color.RGBA
}

var (
	colInfo = color.RGBA{230, 230, 220, 255}
	colWarn = color.RGBA{255, 190, 70, 255}
	colBad  = color.RGBA{255, 95, 80, 255}
	colGood = color.RGBA{120, 230, 120, 255}
)

func (gm *Game) say(s string, c color.RGBA) {
	if n := len(gm.msgs); n > 0 && gm.msgs[n-1].Text == s {
		gm.msgs[n-1].T = 5
		return
	}
	gm.msgs = append(gm.msgs, Msg{s, 5, c})
	if len(gm.msgs) > 5 {
		gm.msgs = gm.msgs[len(gm.msgs)-5:]
	}
}
func (gm *Game) Msg(s string)  { gm.say(s, colInfo) }
func (gm *Game) Warn(s string) { gm.say(s, colWarn) }
func (gm *Game) Bad(s string)  { gm.say(s, colBad) }
func (gm *Game) Good(s string) { gm.say(s, colGood) }

func (gm *Game) once(key string, cond bool, f func()) {
	if cond && !gm.flags[key] {
		gm.flags[key] = true
		f()
	} else if !cond {
		gm.flags[key] = false
	}
}

// ---------- машина ----------

type Car struct {
	X, Z, H, V      float64
	RPM             float64
	Running         bool
	Ignition, Choke bool
	Cranking        bool
	Gear            int // 0=R 1=N 2..5
	Throttle, Brake float64
	Clutch, Steer   float64
	Handbrake       bool
	thrEff          float64
	Boost           float64 // давление турбины 0..1 (раскручивается с запаздыванием)
	delta, spin     float64 // для анимации: угол поворота колёс и вращение
	Y, VY           float64 // высота над землёй (трамплины, бугры) и вертикальная скорость
	Pitch, AirPitch float64 // наклон по рельефу (нос вверх > 0)
	Wheelie         float64 // подъём передка, рад
	Air             bool    // в полёте
	FallTop         float64 // с какой высоты начался полёт (для сообщения о падении в каньон)
	NitroOn         bool    // идёт впрыск закиси азота
	onRoad          bool
	scrape          bool
}

var gearRatios = []float64{-3.55, 0, 3.6, 2.15, 1.42, 1.0}
var gearNames = []string{"R", "N", "1", "2", "3", "4"}

const (
	finalDrive = 3.9
	wheelR     = 0.29
	carMass    = 960.0
	engInertia = 0.18
)

func (c *Car) Pose() Pose {
	p := carPose(c.X, c.Z, c.H)
	p.P.Y = c.Y + 1.2*math.Sin(c.Wheelie) // задние колёса остаются на земле
	p.Pt = -(c.Pitch + c.Wheelie)
	return p
}

// resetVertical — машину поставили на землю (эвакуатор, смена машины). В каньоне земля
// ниже поля: машина встаёт на неё, а не повисает над провалом.
func (c *Car) resetVertical() {
	c.Y, c.VY, c.Pitch, c.AirPitch, c.Wheelie, c.Air = 0, 0, 0, 0, 0, false
	if curWorld != nil && curWorld.nearCanyon(c.X, c.Z, 4) {
		c.Y, c.Pitch = curWorld.restOn(c.X, c.Z, c.H)
	}
}

func (gm *Game) parkInGarage() {
	c := &gm.car
	c.X, c.Z, c.H, c.V = gm.world.ParkX, gm.world.ParkZ, 0, 0
	c.resetVertical()
	// место в гараже занято другой машиной — ставим на свободное место во дворе
	for _, o := range gm.otherCars() {
		if math.Hypot(o.CarX-c.X, o.CarZ-c.Z) < 4.5 {
			c.X, c.Z = 1e6, 1e6
			sp := gm.freeYardSpot()
			c.X, c.Z, c.H = sp[0], sp[1], sp[2]
			break
		}
	}
	c.Handbrake = true
	c.Gear = 1
}

// clutchK — сцепление рассчитано на мощность мотора: с V8, турбиной и нагнетателем
// оно «под стать» мотору и не проскальзывает на полном газу.
func (gm *Game) clutchK() float64 {
	s := gm.st
	k := 1.0
	if s.Engine == "v8" {
		k *= 1.65
	}
	if s.In("injector") {
		k *= 1.15
	}
	if s.Tight("turbo") {
		k *= 1.5
	}
	if s.Tight("supercharger") {
		k *= 1.3
	}
	if s.Tight("whirlwind") {
		k *= 1.3
	}
	if s.Tight("nitro") {
		k *= 1.8
	}
	return math.Max(1, k*1.1)
}

func torqueShape(rpm float64) float64 {
	x := (rpm - 3500) / 4200
	return math.Max(0.25, 1-x*x)
}

func (gm *Game) engineQuality() float64 {
	s := gm.st
	c := &gm.car
	coldLean := clamp((45-s.Temp)/45, 0, 1) * 0.7 // в пустыне тепло: холодный мотор лишь чуть беднее
	mix := s.Mixture - coldLean
	if c.Choke {
		mix += coldLean + 0.25 // подсос обогащает ровно на холод (на горячем — чуть богаче)
	}
	mixQ := math.Exp(-math.Pow((mix-2.5)/1.1, 2))
	if s.In("injector") {
		mixQ = 1 // инжектор сам дозирует топливо — подсос и винт смеси не нужны
	}
	timQ := math.Exp(-math.Pow((s.Timing-12)/8, 2))
	q := mixQ * timQ
	if !s.In("air_filter") {
		q *= 0.95
	}
	if !s.In("exhaust_mani") {
		q *= 0.8
	} else if !s.In("exhaust_pipe") {
		q *= 0.92
	}
	if s.P["head_gasket"].Cond < 0.3 {
		q *= 0.6
	}
	pc := 0.0
	for _, p := range pistons {
		pc += s.P[p].Cond
	}
	return q * (0.4 + 0.6*pc/4)
}

func (gm *Game) engineCanRun() (bool, string) {
	s := gm.st
	c := &gm.car
	if !s.In("block") {
		return false, "в машине нет двигателя"
	}
	for _, id := range append([]string{"crankshaft", "head_gasket", "cyl_head", "camshaft", "timing_chain", "flywheel"}, pistons...) {
		if !s.In(id) {
			return false, "нет детали «" + PartByID[id].Name + "»"
		}
	}
	if s.P["crankshaft"].Cond <= 0 {
		return false, "двигатель заклинило"
	}
	if !c.Ignition {
		return false, "зажигание выключено"
	}
	if !s.In("wiring") || !s.In("battery") {
		return false, "нет электропроводки или аккумулятора"
	}
	if s.Battery < 0.08 && !(c.Running && s.In("fan_belt")) {
		return false, "аккумулятор разряжен"
	}
	if !s.In("distributor") || !s.In("spark_wires") {
		return false, "нет искры (трамблёр, провода)"
	}
	for _, p := range plugs {
		if !s.In(p) {
			return false, "нет искры (свечи)"
		}
	}
	for _, id := range []string{"fuel_tank", "fuel_line", "fuel_pump", s.fuelHead(), "intake"} {
		if !s.In(id) {
			return false, "нет подачи топлива («" + PartByID[id].Name + "»)"
		}
	}
	if s.Fuel <= 0 {
		return false, "кончился бензин"
	}
	return true, ""
}

func (gm *Game) canCrank() (bool, string) {
	s := gm.st
	switch {
	case !s.In("block"):
		return false, "Нет двигателя"
	case !s.In("starter") || !s.In("wiring") || !s.In("battery"):
		var miss []string
		for _, id := range []string{"starter", "wiring", "battery"} {
			if !s.In(id) {
				miss = append(miss, "«"+PartByID[id].Name+"»")
			}
		}
		return false, "Тишина... нет: " + strings.Join(miss, ", ")
	case s.Battery < 0.2:
		return false, "Щёлк-щёлк... аккумулятор сел"
	case !s.In("flywheel"):
		return false, "Стартер воет вхолостую — нет маховика"
	case s.P["crankshaft"].Cond <= 0:
		return false, "Стартер не может провернуть — мотор заклинило"
	}
	return true, ""
}

func (gm *Game) drivetrainOK() bool {
	for _, id := range []string{"block", "flywheel", "clutch_disc", "clutch_plate", "gearbox", "driveshaft", "rear_axle"} {
		if !gm.st.In(id) {
			return false
		}
	}
	return true
}

func (gm *Game) wheelsOK() (front, rear bool) {
	s := gm.st
	rl := s.In("wheel_rl") || s.In("slick_rl")
	rr := s.In("wheel_rr") || s.In("slick_rr")
	return s.In("wheel_fl") && s.In("wheel_fr"), rl && rr
}

// engineTick — проверка работы мотора, стартер, запуск.
func (gm *Game) engineTick(dt float64, crankHeld bool) {
	c := &gm.car
	canRun, why := gm.engineCanRun()
	if c.Running && !canRun {
		c.Running = false
		gm.Bad("Двигатель заглох: " + why)
	}
	c.Cranking = false
	if crankHeld && c.Ignition && !c.Running {
		if ok, _ := gm.canCrank(); ok {
			c.Cranking = true
		}
	}
	q := gm.engineQuality()
	if !c.Running && canRun && c.RPM > 120 && q > 0.2 {
		chance := 2.5 * q * q * dt
		if !c.Cranking {
			chance *= 0.6
		}
		if rand.Float64() < chance {
			c.Running = true
			c.RPM = math.Max(c.RPM, 750)
			gm.Good("Двигатель завёлся!")
		}
	}
	if c.Cranking && !canRun && rand.Float64() < dt*0.5 {
		gm.Warn("Крутит, но не схватывает: " + why)
	}
	if c.Cranking && canRun && q < 0.25 {
		gm.crankFail += dt
		if gm.crankFail > 2.5 && !c.Choke && gm.st.Temp < 40 {
			gm.crankFail = 0
			gm.Warn("Не схватывает — двигатель холодный. Включи подсос (V) и крути стартер снова (держи N)")
		} else if gm.crankFail > 2.5 {
			gm.crankFail = 0
			gm.Warn("Не схватывает — не настроены карбюратор и зажигание. Возьми отвёртку (0), наведись на карбюратор и крути колесо мыши: смесь 2–3 оборота. Трамблёр: угол 10–14°.")
		}
	}
}

// physStep — трансмиссия, движение, температура, расход.
func (gm *Game) physStep(dt float64) {
	c := &gm.car
	s := gm.st
	w := gm.world
	q := gm.engineQuality()
	front, rear := gm.wheelsOK()
	dtOK := gm.drivetrainOK()
	c.onRoad = w.onRoad(c.X, c.Z)
	c.scrape = !front || !rear

	brakeOK := s.In("master_cyl") && s.In("brake_lines") && s.Brake > 0.15
	bf := 0.0
	if brakeOK {
		for id, wgt := range map[string]float64{"caliper_fl": 0.32, "caliper_fr": 0.32, "drum_rl": 0.18, "drum_rr": 0.18} {
			if s.In(id) {
				bf += wgt
			}
		}
	}
	brakeForce := c.Brake * 7500 * bf
	if c.Handbrake && s.In("drum_rl") && s.In("drum_rr") {
		brakeForce += 3000
	}
	if c.Handbrake && c.scrape {
		brakeForce += 3000
	}
	roll := 0.015
	if !c.onRoad {
		roll = 0.07
		if s.Body == "pickup" {
			roll = 0.032 // пикап по песку идёт легче
			if isUte(&s.CarData) {
				roll = 0.05 // «Кондор» — легковой: низкий и заднеприводный
			}
			if longBed(&s.CarData) {
				roll = 0.019 // полный привод и большие колёса — по бездорожью почти как по асфальту
			}
		}
		roll = w.offroadRoll(c.X, c.Z, roll)
		if gm.hasSlicks() {
			roll = 0.09
		}
	}
	if c.Air {
		roll, brakeForce = 0, 0 // в полёте колёса не касаются земли
	}
	tractionMax := gm.traction(c.onRoad)
	// разлившаяся вода: машина еле едет (но не глохнет)
	water := 0.0
	if d := w.floodDepthAt(c.X, c.Z); d > 0.02 {
		water = d / floodMaxDepth
	}
	gm.once("floodwater", water > 0.2 && math.Abs(c.V) > 1, func() {
		gm.Warn("Дорогу затопило — машина еле едет, держи газ ровно")
	})
	if c.onRoad && snowNow > 0.3 {
		roll += 0.008 * snowNow // по снежной каше
	}
	if !c.onRoad && snowNow > 0.2 {
		// по снежной целине: снег мнётся под колёсами, ехать тяжело (полному приводу — полегче)
		k := 0.035
		if longBed(&s.CarData) {
			k = 0.012
		}
		roll += k * snowNow
	}
	// мотор работает, но плохо настроен — скажем прямо, почему не едет
	if c.Running && q < 0.65 && s.Temp > 50 && !s.In("injector") {
		gm.once("weaktune", true, func() {
			gm.Warn(fmt.Sprintf("Мотор не тянет: смесь %.1f об. (норма 2–3), зажигание %.0f° (норма 10–14). Настрой отвёрткой (0) или в мастерской", s.Mixture, s.Timing))
		})
	} else if q > 0.8 {
		gm.flags["weaktune"] = false
	}
	v0 := c.V
	clutchCond := s.P["clutch_disc"].Cond

	// мелкий шаг расчёта при любом FPS: при крупном шаге жёсткое сцепление «раскачивается»
	// и машина упирается в ~5 км/ч (так было на 20 кадрах в секунду)
	sub := int(math.Ceil(dt * 480))
	if sub < 1 {
		sub = 1
	}
	h := dt / float64(sub)
	we := c.RPM * 2 * math.Pi / 60
	for i := 0; i < sub; i++ {
		rpm := we * 60 / (2 * math.Pi)
		Te := 0.0
		c.thrEff = 0
		if c.Running {
			idle := clamp(0.07+(900-rpm)*0.0008, 0, 0.55)
			thr := math.Max(c.Throttle, idle)
			c.thrEff = thr
			if rpm > 6600 {
				thr = 0
			}
			mis := 1.0
			if q < 0.7 {
				mis = 1 - rand.Float64()*(0.7-q)*1.4
			}
			Te = 128 * torqueShape(rpm) * thr * q * mis
			if s.Engine == "v8" {
				Te *= 1.65 // V-образная восьмёрка
			}
			if c.NitroOn {
				Te *= 1.8 // закись азота
			}
			if s.In("injector") {
				Te *= 1.15
			}
			if s.Tight("turbo") {
				// турбояма: давление растёт от 2200 об/мин и с запаздыванием
				want := thr * clamp((rpm-2200)/2600, 0, 1)
				c.Boost = approach(c.Boost, want, 0.9*dt)
				Te *= 1 + 0.5*c.Boost*s.P["turbo"].Cond
			}
			if s.Tight("supercharger") {
				// приводной нагнетатель — тянет сразу, с низов
				Te *= 1 + 0.3*clamp(rpm/2500, 0.4, 1)*s.P["supercharger"].Cond
			}
			if s.Tight("whirlwind") {
				// «Вихрь» раскручивается позже, зато наверху злее
				Te *= 1 + 0.36*clamp((rpm-1500)/3500, 0.1, 1)*s.P["whirlwind"].Cond
			}
		}
		if c.Cranking && rpm < 280 {
			Te += 55
		}
		fric := 5 + 0.0025*rpm
		if !c.Running {
			fric += 12
		}
		ratio := gearRatios[c.Gear] * finalDrive
		Tc := 0.0
		if dtOK && c.Gear != 1 {
			eng := 1 - c.Clutch
			slip := we - c.V/wheelR*ratio
			cp := 240 * gm.clutchK() * eng * (0.3 + 0.7*clutchCond)
			if c.Running && rpm < 1100 {
				// мягкое трогание: сцепление «придерживается», чтобы мотор не глох
				cp *= clamp((rpm-450)/650, 0.03, 1)
			}
			Tc = clamp(60*slip, -cp, cp)
			if math.Abs(slip) > 15 && eng > 0.1 && eng < 0.95 {
				s.P["clutch_disc"].Cond = math.Max(0, clutchCond-0.000004*math.Abs(slip)*h*60)
			}
		}
		net := Te - Tc
		if we > 0.01 {
			net -= fric
		} else if net < 0 {
			net = 0
		}
		we += net / engInertia * h
		if we < 0 {
			we = 0
		}
		Fdrive := Tc * ratio / wheelR
		if !rear || c.Air || gm.floating() {
			Fdrive = 0 // колёса в воздухе или машина плывёт
		}
		// шины не передадут больше, чем позволяет сцепление (иначе пробуксовка)
		Fdrive = clamp(Fdrive, -tractionMax, tractionMax)
		v := c.V + Fdrive/carMass*h
		res := roll*carMass*9.81 + 0.42*v*v + brakeForce + water*(0.16*carMass*9.81+5*v*v)
		if c.scrape {
			res += 5000
		}
		dv := res / carMass * h
		if math.Abs(v) <= dv {
			v = 0
		} else {
			v -= sign(v) * dv
		}
		c.V = v
	}
	c.RPM = we * 60 / (2 * math.Pi)
	if c.Running && c.RPM < 350 {
		c.Running = false
		gm.Bad("Двигатель заглох")
	}

	// руль и движение
	c.delta = c.Steer * 0.6 / (1 + c.V*c.V/300)
	c.spin = math.Mod(c.spin+c.V/wheelR*dt, 2*math.Pi)
	steerOK := front && s.In("steering_rack") && s.In("steering_wheel") && !gm.floating()
	delta := 0.0
	if steerOK {
		delta = c.Steer * 0.6 / (1 + c.V*c.V/300)
	}
	yaw := c.V * math.Tan(delta) / 2.45
	grip := 8.0
	if !c.onRoad {
		grip = 5
		if s.Body == "pickup" {
			grip = 7.5
			if isUte(&s.CarData) {
				grip = 6
			}
			if longBed(&s.CarData) {
				grip = 9.5
			}
		}
	}
	if c.Air {
		yaw = 0
	}
	if la := math.Abs(yaw * c.V); la > grip {
		yaw *= grip / la
	}
	x0, z0, h0 := c.X, c.Z, c.H
	c.H += yaw * dt
	c.X += math.Sin(c.H) * c.V * dt
	c.Z += -math.Cos(c.H) * c.V * dt
	s.Odo += math.Abs(c.V) * dt
	gm.collide(dt)
	gm.canyonWalls(x0, z0, h0) // в каньоне на скалу не заехать (canyon.go)
	if dt > 0 {
		gm.verticalTick(dt, (c.V-v0)/dt)
	}

	// температура, масло, топливо, АКБ
	heat := 0.0
	if c.Running {
		heat = 0.25 + c.RPM/6000*(0.6+1.8*c.thrEff)
	}
	air := gm.airTemp() // мотор остывает до температуры воздуха (зимой — в мороз)
	cool := (s.Temp - air) * 0.004
	coolOK := s.Coolant > 2 && s.In("radiator") && s.In("rad_hoses") && s.In("water_pump") && s.In("fan_belt") && s.In("pump_pulley")
	if coolOK && c.Running && s.Temp > 85 {
		cool += (s.Temp - 85) * 0.25 * (1 + math.Abs(c.V)/15) * (0.3 + 0.7*s.P["radiator"].Cond)
	}
	s.Temp += (heat - cool) * dt
	if c.Running {
		if s.Temp > 115 {
			s.P["head_gasket"].Cond = math.Max(0, s.P["head_gasket"].Cond-(s.Temp-115)*0.002*dt)
			gm.once("hot", true, func() { gm.Bad("ПЕРЕГРЕВ! Стрелка температуры в красной зоне!") })
		} else {
			gm.flags["hot"] = false
		}
		if s.Temp > 120 && s.Coolant > 0 {
			s.Coolant -= 0.05 * dt
		}
		if s.Temp > 135 {
			for _, p := range pistons {
				s.P[p].Cond = math.Max(0, s.P[p].Cond-0.01*dt)
			}
		}
		if s.P["head_gasket"].Cond < 0.3 && s.Coolant > 0 {
			s.Coolant -= 0.03 * dt
			gm.once("gasket", true, func() { gm.Bad("Из выхлопа белый дым — пробило прокладку ГБЦ!") })
		}
		if s.Temp > 150 {
			s.P["crankshaft"].Cond = 0
		}
		s.Oil -= 0.00005 * c.RPM / 1000 * dt
		if !s.In("rocker_cover") {
			s.Oil -= 0.04 * dt
			gm.once("rocker", true, func() {
				gm.Bad("Масло брызжет во все стороны — нет клапанной крышки!")
			})
		}
		if !s.In("timing_cover") {
			s.Oil -= 0.02 * dt
		}
		if s.Oil < 1.2 {
			wear := 0.004 * dt * c.RPM / 2000
			if s.Oil <= 0.01 {
				wear *= 6
			}
			s.P["crankshaft"].Cond = math.Max(0, s.P["crankshaft"].Cond-wear)
			for _, p := range pistons {
				s.P[p].Cond = math.Max(0, s.P[p].Cond-wear*0.5)
			}
		}
		if s.P["crankshaft"].Cond <= 0 {
			c.Running = false
			gm.Bad("БАМ! Двигатель заклинило. Коленвал под замену.")
		}
		fuelK := 1.0
		if s.Engine == "v8" {
			fuelK = 1.6
		}
		s.Fuel -= (0.00025 + c.RPM/6000*c.thrEff*0.003) * dt * fuelK
		if s.In("alternator") && s.In("fan_belt") {
			s.Battery = math.Min(1, s.Battery+0.004*dt)
		} else {
			s.Battery -= 0.0012 * dt
		}
	} else if c.Ignition {
		s.Battery -= 0.0005 * dt
	}
	if c.Cranking {
		s.Battery -= 0.012 * dt
	}
	s.Battery = clamp(s.Battery, 0, 1)
}

// vibration — незатянутые детали отваливаются и падают на землю.
func (gm *Game) vibration(dt float64) {
	c := &gm.car
	s := gm.st
	vib := c.RPM/6000*0.5 + math.Abs(c.V)/25
	if !c.Running && math.Abs(c.V) < 1 {
		return
	}
	for _, d := range Parts {
		if !s.In(d.ID) || d.Bolts == 0 {
			continue
		}
		l := s.Loose(d.ID)
		if l <= 0 {
			continue
		}
		k := 0.05
		if d.Shape == "wheel" {
			k = 0.15
		}
		if rand.Float64() < l*l*k*vib*dt*gm.looseRate() {
			if d.ID == "block" {
				continue // двигатель на опорах не выпадет, но пусть будет стыдно
			}
			lost := s.DetachTree(d.ID)
			if math.Abs(c.V) > 1 {
				gm.broke = true
			}
			gm.dropNearCar(lost)
			gm.Bad(fmt.Sprintf("Отвалилось: %s! Детали валяются рядом с машиной.", names(lost)))
			gm.snd.Click(6)
		}
	}
}

// dropNearCar кладёт отвалившиеся детали на землю у машины.
func (gm *Game) dropNearCar(ids []string) {
	p := gm.car.Pose()
	for i, id := range ids {
		sz := itemSize(id)
		off := V3{1.3 + 0.3*float64(i%3), 0, -1.5 + 0.6*float64(i)}
		w := p.ToWorld(off)
		w.Y = sz.Y / 2
		gm.st.Items[id] = &Item{P: w, Yaw: p.A}
	}
}

func (gm *Game) collide(dt float64) {
	c := &gm.car
	if gm.ghostT > 0 {
		// выбирается из застревания: столкновения выключены, пока машина целиком не выедет
		fx, fz := math.Sin(c.H), -math.Cos(c.H)
		for _, off := range []float64{1.2, -1.2} {
			x, z := c.X+fx*off, c.Z+fz*off
			if gm.world.pushCircle(&x, &z, 0.85, 2) {
				gm.ghostT = math.Max(gm.ghostT, 0.3)
			}
		}
		return
	}
	// сколько препятствия выталкивают машину за этот кадр
	px, pz := 0.0, 0.0
	push := func(dx, dz float64) {
		c.X += dx
		c.Z += dz
		px += dx
		pz += dz
	}
	// два круга вдоль машины (у длинного кузова — три)
	fx, fz := math.Sin(c.H), -math.Cos(c.H)
	offs := []float64{1.2, -1.2}
	if longBed(&gm.st.CarData) {
		offs = append(offs, -1.75)
	}
	for _, off := range offs {
		x, z := c.X+fx*off, c.Z+fz*off
		ox, oz := x, z
		if gm.world.pushCircle(&x, &z, 0.85, 2) {
			push(x-ox, z-oz)
		}
		// в реку и море заехать можно (и утонуть), а вот с моста не съехать — перила
		ox, oz = x, z
		if gm.world.bridgeRails(&x, &z, 0.85) {
			push(x-ox, z-oz)
		}
		for _, t := range gm.world.Trees {
			dx, dz := x-t.X, z-t.Z
			if math.Abs(dx) > 5 || math.Abs(dz) > 5 {
				continue
			}
			d := math.Hypot(dx, dz)
			min := 0.35 + 0.85
			if d < min && d > 0 {
				push(dx/d*(min-d), dz/d*(min-d))
			}
		}
		// другие машины (по два круга) и мопед
		var obst [][3]float64
		for _, o := range gm.otherCars() {
			for _, cc := range carCirclesFor(o) {
				obst = append(obst, [3]float64{cc[0], cc[1], 0.85})
			}
		}
		if !gm.onMoped {
			obst = append(obst, [3]float64{gm.moped.X, gm.moped.Z, 0.5})
		}
		for _, cc := range carCircles(gm.truck.X, gm.truck.Z, gm.truck.H) {
			obst = append(obst, [3]float64{cc[0], cc[1], 1.3})
		}
		for _, o := range obst {
			dx, dz := x-o[0], z-o[1]
			d := math.Hypot(dx, dz)
			min := o[2] + 0.85
			if d < min && d > 0 {
				push(dx/d*(min-d), dz/d*(min-d))
			}
		}
	}
	c.X = clamp(c.X, -2200, 2200)
	c.Z = clamp(c.Z, -2200, 2200)
	if px == 0 && pz == 0 {
		gm.stuckT = 0
		return
	}
	// жмёшь газ, а машина стоит, зажатая в стене или между машинами, — даём ей выбраться
	if math.Abs(c.V) < 0.6 && math.Abs(c.Throttle) > 0.3 && c.Running {
		gm.stuckT += dt
		if gm.stuckT > 1.5 {
			gm.stuckT, gm.ghostT = 0, 1.2
			gm.Msg("Машина застряла — выбираемся…")
		}
	} else {
		gm.stuckT = 0
	}
	// удар — только если машина едет В препятствие; выезжать из него можно свободно
	into := (fx*px + fz*pz) * c.V
	if into < 0 {
		impact := math.Abs(c.V)
		dir := 0 // перед
		if c.V < 0 {
			dir = 1 // зад
		}
		c.V = -c.V * 0.15
		gm.crash(impact, dir)
	}
}

// simCommon — утечки жидкостей и остывание, работает всегда.
func (gm *Game) simCommon(dt float64) {
	s := gm.st
	if s.Oil > 0 {
		switch {
		case !s.In("oil_pan"):
			gm.once("oilpan", true, func() { gm.Bad("Масло вытекло на пол — нет масляного поддона!") })
			s.Oil = 0
		case !s.In("oil_filter"):
			s.Oil -= 0.25 * dt
			gm.once("oilfilter", true, func() {
				gm.Bad("Масло льётся из-под масляного фильтра — его нет!")
			})
		default:
			gm.flags["oilpan"], gm.flags["oilfilter"] = false, false
			if l := s.Loose("oil_pan")*0.05 + s.Loose("oil_filter")*0.08; l > 0 {
				s.Oil -= l * dt
				gm.once("oilloose", true, func() { gm.Warn("Капает масло — поддон или фильтр не затянуты") })
			}
		}
	}
	if s.Coolant > 0 {
		switch {
		case !s.In("radiator"):
			s.Coolant = 0
		case !s.In("rad_hoses"):
			s.Coolant -= 0.6 * dt
			gm.once("hoses", true, func() { gm.Bad("Антифриз хлещет из радиатора — нет патрубков!") })
		default:
			gm.flags["hoses"] = false
			l := s.Loose("rad_hoses")*0.05 + s.Loose("radiator")*0.03 + s.Loose("water_pump")*0.04
			if !s.In("water_pump") {
				l += 0.4
			}
			if c := s.P["radiator"].Cond; c < 0.6 {
				l += (0.6 - c) * 0.05
			}
			if l > 0 {
				s.Coolant -= l * dt
				gm.once("coolloose", true, func() {
					gm.Warn("Подтекает антифриз — проверь патрубки, помпу и радиатор")
				})
			}
		}
	}
	if s.Brake > 0 {
		switch {
		case !s.In("master_cyl"):
			s.Brake = 0
		case !s.In("brake_lines"):
			s.Brake -= 0.05 * dt
			gm.once("brakelines", true, func() {
				gm.Bad("Тормозная жидкость вытекает — нет тормозных трубок!")
			})
		default:
			gm.flags["brakelines"] = false
			if l := s.Loose("brake_lines")*0.01 + s.Loose("master_cyl")*0.01; l > 0 {
				s.Brake -= l * dt
			}
		}
	}
	if !s.In("fuel_tank") {
		s.Fuel = 0
	}
	s.Oil = clamp(s.Oil, 0, OilCap)
	s.Coolant = clamp(s.Coolant, 0, CoolantCap)
	s.Brake = clamp(s.Brake, 0, BrakeCap)
	s.Fuel = clamp(s.Fuel, 0, FuelCap)
	if !gm.car.Running {
		s.Temp += (gm.airTemp() - s.Temp) * 0.004 * dt // заглушенный — остывает до температуры воздуха
	}
}
