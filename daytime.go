package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
)

// Время суток (сутки — 24 минуты игры), кровать и обновление авторынка.

const gameMinutePerSec = 1.0 // 1 секунда = 1 игровая минута

const nightMin = 0.45 // ночью светло ровно настолько, чтобы можно было играть

// clockTick — идут часы.
func (gm *Game) clockTick(dt float64) {
	s := gm.st
	if !s.ClockInit {
		s.ClockInit, s.Hour = true, 9
	}
	s.Hour += dt * gameMinutePerSec / 60
	for s.Hour >= 24 {
		s.Hour -= 24
		s.Day++
	}
}

// daylight — освещённость: 1 днём, ~0.3 глубокой ночью, плавные рассвет и закат.
func daylight(h float64) float64 {
	// солнце: восход 6:00, закат 20:00
	sun := math.Sin((h - 6) / 14 * math.Pi)
	if h < 6 || h > 20 {
		sun = -0.3
	}
	return clamp(nightMin+(1-nightMin)*clamp(sun*2.2, 0, 1), nightMin, 1)
}

// skyColors — небо и горизонт в зависимости от часа (закат — оранжевый).
func skyColors(h float64) (top, horizon color.RGBA) {
	day := daylight(h)
	nightTop := color.RGBA{10, 14, 40, 255}
	nightHor := color.RGBA{30, 34, 60, 255}
	top = mixCol(nightTop, skyTopCol, (day-nightMin)/(1-nightMin))
	horizon = mixCol(nightHor, horizonCol, (day-nightMin)/(1-nightMin))
	// закат и рассвет — тёплый горизонт
	for _, t := range []float64{6.3, 19.6} {
		if d := math.Abs(h - t); d < 1.2 {
			horizon = mixCol(horizon, color.RGBA{240, 130, 70, 255}, (1.2-d)/1.2*0.7)
		}
	}
	// непогода: серые тучи (снеговые — светлее, в метель небо сливается со снегом)
	if gloomNow > 0 {
		cloud := color.RGBA{132, 138, 146, 255}
		if precipSnow {
			cloud = color.RGBA{172, 177, 184, 255}
		}
		grey := mixCol(cloud, nightTop, 1-(day-nightMin)/(1-nightMin))
		top = mixCol(top, grey, gloomNow*0.9)
		horizon = mixCol(horizon, shade(grey, 1.15), gloomNow*0.85)
	}
	return
}

func clockText(h float64) string {
	hh := int(h)
	mm := int((h - float64(hh)) * 60)
	return fmt.Sprintf("%02d:%02d", hh, mm)
}

// sleep — лечь на кровать: можно вечером и ночью, проснёшься в 7 утра.
func (gm *Game) sleep() {
	s := gm.st
	if gm.netGuest() {
		gm.Msg("В гостях не поспишь — время идёт у хозяина")
		return
	}
	if s.Hour >= 6 && s.Hour < 19 {
		gm.Msg("Ещё рано спать — ложиться можно после 19:00. Сейчас " + clockText(s.Hour))
		return
	}
	slept := 7 - s.Hour
	if slept < 0 {
		slept += 24
		s.Day++
	}
	s.Hour = 7
	s.Hunger = math.Min(100, s.Hunger+slept*2.5)
	s.Bladder = math.Min(100, s.Bladder+slept*4)
	gm.sleepFade = 2
	gm.snd.Click(5)
	gm.save()
	gm.Good(fmt.Sprintf("Ты выспался (%.0f ч). Утро, 07:00. Игра сохранена.", slept))
}

// ---------- авторынок: иногда завозят новые машины ----------

var marketNames = []struct {
	body, name string
	price      int
	engine     bool
	keep       float64
}{
	{"sedan", "Стриж 1600 седан — бабушкин, на ходу", 1400, true, 0.95},
	{"sedan", "Стриж 1600 седан — битый, но целый мотор", 700, true, 0.7},
	{"pickup", "Стриж-Пикап — рабочая лошадка", 1100, true, 0.85},
	{"pickup", "Стриж-Пикап — без мотора, кузов хороший", 450, false, 0.75},
	{"sedan", "Стриж 1600 седан — донор, на запчасти", 280, true, 0.45},
	{"van", "Фургон — из службы доставки", 1800, true, 0.9},
	{"sedan4", "Стриж-4 седан — четыре двери, семейный", 1600, true, 0.92},
	{"sedan4", "Стриж-4 седан — после такси, но на ходу", 900, true, 0.75},
	{"wagon", "Стриж-Универсал — квадратный, багажник огромный", 1500, true, 0.9},
	{"wagon", "Стриж-Универсал — дачный, всё повидал", 750, true, 0.7},
}

// marketTick — в случайное время (раз в 10–25 минут) часть машин на рынке меняется.
func (gm *Game) marketTick(dt float64) {
	s := gm.st
	if !s.Started {
		return
	}
	if gm.marketT == 0 {
		gm.marketT = 600 + rand.Float64()*900
	}
	gm.marketT -= dt
	if gm.marketT > 0 {
		return
	}
	gm.marketT = 600 + rand.Float64()*900
	gm.refreshMarket(rand.New(rand.NewSource(rand.Int63())))
	gm.Msg("На авторынок завезли новые б/у машины!")
}

func (gm *Game) refreshMarket(rng *rand.Rand) {
	s := gm.st
	spots := gm.world.MarketSpots
	// одну-две старые машины увозят
	for n := 0; n < 1+rng.Intn(2) && len(s.Market) > 0; n++ {
		i := rng.Intn(len(s.Market))
		s.Market = append(s.Market[:i], s.Market[i+1:]...)
	}
	// на свободные места ставят новые
	for _, sp := range spots {
		busy := false
		for _, c := range s.Market {
			if math.Hypot(c.CarX-sp[0], c.CarZ-sp[1]) < 2 {
				busy = true
			}
		}
		if busy {
			continue
		}
		var cd *CarData
		if rng.Float64() < 0.2 {
			cd = makeMuscle(rng, "Гроза GT — купе в металлике", 3500+rng.Intn(3000), 0.75+rng.Float64()*0.2)
		} else {
			if rng.Float64() < 0.2 {
				cd = makeBus(rng, "Микроавтобус — можно жить внутри", 1300+rng.Intn(700), true, 0.85)
				ensureRope(cd)
				cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
				s.Market = append(s.Market, cd)
				continue
			}
			if rng.Float64() < 0.12 {
				// «Торвал N 150» — только убитый, дёшево
				cd = makeN150(rng, n150Market[rng.Intn(len(n150Market))], 500+rng.Intn(400))
			} else if rng.Float64() < 0.1 {
				// «Кондор 350» — легковой пикап, бывает с V8
				cd = makeCondor(rng, condorMarket[rng.Intn(len(condorMarket))], 2000+rng.Intn(1200), 0.65+rng.Float64()*0.25)
			} else if rng.Float64() < 0.45 {
				// «Заставы» и «Пассаты» — частые гости сербского авторынка
				all := append(append([]carModel{}, serbianMarket...), ficaMarket...)
				m := all[rng.Intn(len(all))]
				cd = makeModel(rng, m, true, m.keep)
			} else {
				m := marketNames[rng.Intn(len(marketNames))]
				col := paintColors[rng.Intn(len(paintColors))].C
				cd = makeWreck(rng, m.body, m.name, col, m.price+rng.Intn(m.price/3+1), m.engine, m.keep)
			}
		}
		ensureRope(cd)
		cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
		s.Market = append(s.Market, cd)
	}
}
