package main

import (
	"fmt"
	"math"
	"net"
	"strings"
	"testing"
	"time"
)

// climateGame — игра в месяце m (как будто на часах компьютера этот месяц).
func climateGame(t *testing.T, m int) *Game {
	t.Helper()
	t.Setenv("GARAGE_MONTH", fmt.Sprint(m))
	t.Cleanup(resetWeatherNow)
	gm := builtGame(t)
	return gm
}

// resetWeatherNow — погода «на экране» общая для всех проверок: после своей — убрать.
func resetWeatherNow() {
	floodNow, snowNow, gloomNow, precipNow, hazeNow, windNow, airTempNow = 0, 0, 0, 0, 0, 0, 0
	waterColdNow, precipSnow = false, false
}

// weatherDays — n игровых суток по минуте: часы и погода. f — после каждой минуты.
func weatherDays(gm *Game, n int, f func()) {
	for i := 0; i < n*24*60; i++ {
		gm.clockTick(1)
		gm.weatherTick(1)
		if f != nil {
			f()
		}
	}
}

func TestRealMonth(t *testing.T) {
	t.Setenv("GARAGE_MONTH", "")
	if m := realMonth(); m != int(time.Now().Month()) {
		t.Fatalf("месяц не с часов компьютера: %d, а сейчас %d", m, time.Now().Month())
	}
	t.Setenv("GARAGE_MONTH", "13")
	if realMonth() != int(time.Now().Month()) {
		t.Fatal("кривая подмена месяца сломала календарь")
	}
	t.Setenv("GARAGE_MONTH", "3")
	if realMonth() != 3 {
		t.Fatal("GARAGE_MONTH не подменяет месяц")
	}
	gm := climateGame(t, 5)
	gm.weatherTick(0.01)
	if gm.st.Month != 5 {
		t.Fatalf("в сохранении месяц %d, а на часах май", gm.st.Month)
	}
}

// Температура: зимой мороз, летом жара, днём теплее, чем ночью, в полночь без скачков.
func TestClimateTemperatures(t *testing.T) {
	s := &State{CarData: CarData{}}
	mean := func(m int) (avg, lo, hi float64) {
		s.Month = m
		lo, hi = 1e9, -1e9
		n := 0
		for d := 1; d <= 60; d++ {
			for h := 0.0; h < 24; h += 0.5 {
				s.Day, s.Hour = d, h
				x := airTempAt(s)
				avg += x
				n++
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
		}
		return avg / float64(n), lo, hi
	}
	dec, _, decHi := mean(12)
	jan, _, _ := mean(1)
	mar, _, _ := mean(3)
	may, _, _ := mean(5)
	jul, julLo, _ := mean(7)
	if decHi > 0.01 {
		t.Fatalf("в декабре бывает оттепель: до %.1f°C (а должно мести)", decHi)
	}
	if !(jan < mar && mar < may && may < jul) || dec > 0 || jul < 20 || julLo < 10 {
		t.Fatalf("климат не тот: декабрь %.1f, январь %.1f, март %.1f, май %.1f, июль %.1f (мин %.1f)", dec, jan, mar, may, jul, julLo)
	}
	// днём теплее, чем ночью
	s.Month, s.Day = 7, 10
	s.Hour = 15
	day := airTempAt(s)
	s.Hour = 3
	if night := airTempAt(s); day-night < 8 {
		t.Fatalf("днём %.1f, ночью %.1f — нет суточного хода", day, night)
	}
	// в полночь температура не прыгает
	for d := 1; d < 40; d++ {
		s.Day, s.Hour = d, 23.999
		a := airTempAt(s)
		s.Day, s.Hour = d+1, 0
		if b := airTempAt(s); math.Abs(a-b) > 0.05 {
			t.Fatalf("в полночь дня %d скачок %.2f → %.2f", d, a, b)
		}
	}
	if degC(-8.6) != "−9°C" || degC(4.4) != "+4°C" || degC(-0.3) != "0°C" {
		t.Fatalf("температура пишется не так: %q %q %q", degC(-8.6), degC(4.4), degC(-0.3))
	}
}

// Декабрь (как сейчас у пользователя): сразу город в снегу и метель; потом метёт большую
// часть времени, метели часто, снег не тает, ни дождя, ни паводка.
func TestDecemberSnowsHard(t *testing.T) {
	gm := climateGame(t, 12)
	s := gm.st
	s.Snow, s.Wx = 0, wxClear
	gm.weatherTick(0.01) // первая минута игры в декабре
	if s.Month != 12 || s.Snow < 0.85 || s.Wx != wxSnow || s.WxK < blizzardK {
		t.Fatalf("пришла зима, а город не в снегу или не метёт: снег %.2f, погода %d, сила %.2f", s.Snow, s.Wx, s.WxK)
	}
	if !strings.HasPrefix(s.News[len(s.News)-1].Text, "МЕТЕЛЬ") {
		t.Fatalf("в новостях нет метели: %q", s.News[len(s.News)-1].Text)
	}
	if txt, _ := gm.weatherText(); !strings.HasSuffix(txt, "· метель") || !strings.HasPrefix(txt, "−") {
		t.Fatalf("под часами: %q", txt)
	}
	snowing, blizzards, minutes := 0, 0, 0
	minSnow, wasBlizzard := 1.0, true
	weatherDays(gm, 30, func() {
		minutes++
		if s.Wx == wxSnow {
			snowing++
		}
		bl := s.Wx == wxSnow && s.WxK >= blizzardK
		if bl && !wasBlizzard {
			blizzards++
		}
		wasBlizzard = bl
		if s.Wx == wxRain || s.Wx == wxFlood {
			t.Fatalf("в декабре %s", map[int]string{wxRain: "дождь", wxFlood: "паводок"}[s.Wx])
		}
		minSnow = math.Min(minSnow, s.Snow)
	})
	frac := float64(snowing) / float64(minutes)
	t.Logf("декабрь: метёт %.0f%% времени, метелей %d за 30 дней, снег не меньше %.2f", frac*100, blizzards, minSnow)
	if frac < 0.4 || blizzards < 5 || minSnow < 0.85 {
		t.Fatalf("декабрь не снежный: метёт %.0f%% времени, метелей %d, снег опускался до %.2f", frac*100, blizzards, minSnow)
	}
	// метель — на экране: густой снег, ветер, мгла
	s.Wx, s.WxK, s.WxT = wxSnow, 0.95, 5
	for i := 0; i < 120; i++ {
		gm.weatherTick(0.5)
	}
	if !precipSnow || precipNow < 0.9 || hazeNow < 0.8 || windNow < 7 {
		t.Fatalf("метель не видно: снег %v, осадки %.2f, мгла %.2f, ветер %.1f", precipSnow, precipNow, hazeNow, windNow)
	}
}

// Лето: снега нет (оставшийся с зимы тает за пару часов), бывают дожди.
func TestSummerNoSnow(t *testing.T) {
	gm := climateGame(t, 7)
	s := gm.st
	s.Month, s.Snow, s.Wx, s.WxK, s.WxT = 12, 1, wxSnow, 0.9, 8 // сохранение с зимы
	rains := 0
	wasRain := false
	weatherDays(gm, 1, nil)
	if s.Snow != 0 || s.Wx == wxSnow {
		t.Fatalf("июль, а снег лежит или идёт: %.2f, погода %d", s.Snow, s.Wx)
	}
	weatherDays(gm, 30, func() {
		if s.Wx == wxSnow || s.Snow > 0 {
			t.Fatalf("в июле снег (%d, %.2f) в %.1f ч при %.1f°C", s.Wx, s.Snow, s.Hour, gm.airTemp())
		}
		if s.Wx == wxRain && !wasRain {
			rains++
		}
		wasRain = s.Wx == wxRain
	})
	if rains == 0 {
		t.Fatal("за месяц лета ни одного дождя")
	}
	// дождь — капли, без мглы
	s.Wx, s.WxK, s.WxT = wxRain, 0.6, 3
	for i := 0; i < 120; i++ {
		gm.weatherTick(0.5)
	}
	if precipSnow || precipNow < 0.5 || hazeNow > 0.35 {
		t.Fatalf("дождь не такой: снег %v, осадки %.2f, мгла %.2f", precipSnow, precipNow, hazeNow)
	}
	if txt, _ := gm.weatherText(); !strings.HasPrefix(txt, "+") || !strings.HasSuffix(txt, "· дождь") {
		t.Fatalf("под часами: %q", txt)
	}
}

// Весна: реки выходят из берегов.
func TestSpringFloods(t *testing.T) {
	gm := climateGame(t, 4)
	s := gm.st
	floods := 0
	was := false
	weatherDays(gm, 30, func() {
		if s.Wx == wxFlood && !was {
			floods++
		}
		was = s.Wx == wxFlood
	})
	if floods == 0 {
		t.Fatal("за весенний месяц ни одного паводка")
	}
}

// Погода следует за температурой: потеплело посреди снегопада — дождь, похолодало — снег.
func TestPrecipFollowsTemperature(t *testing.T) {
	gm := climateGame(t, 3)
	s := gm.st
	s.Month = 3
	gm.weatherTick(0.01)
	s.Hour = 15 // в марте днём выше нуля
	s.Wx, s.WxK, s.WxT = wxSnow, 0.5, 5
	gm.weatherTick(0.01)
	if s.Wx != wxRain || !strings.Contains(lastMsg(gm), "снег перешёл в дождь") {
		t.Fatalf("в %.1f°C снег не перешёл в дождь: погода %d, %q", gm.airTemp(), s.Wx, lastMsg(gm))
	}
	// ночь холодного дня: мороз
	for d := 1; d < 400; d++ {
		if tempFront(d) < 0 && tempFront(d+1) < 0 {
			s.Day = d
			break
		}
	}
	s.Hour = 3
	gm.weatherTick(0.01)
	if gm.airTemp() >= 0 || s.Wx != wxSnow || !strings.Contains(lastMsg(gm), "дождь перешёл в снег") {
		t.Fatalf("в %.1f°C дождь не перешёл в снег: погода %d, %q", gm.airTemp(), s.Wx, lastMsg(gm))
	}
}

// Мотор остывает до температуры воздуха: зимой — в мороз, но заводится (с подсосом быстрее).
func TestEngineFollowsAirTemp(t *testing.T) {
	cool := func(m int) (*Game, float64) {
		gm := climateGame(t, m)
		gm.st.Month, gm.st.Hour = m, 15 // днём: в декабре всё равно мороз, в июле жара
		gm.st.Temp = 85
		for i := 0; i < 30*60*10; i++ { // 10 минут заглушенный
			gm.physStep(1.0 / 30)
			gm.simCommon(1.0 / 30)
		}
		return gm, gm.st.Temp
	}
	gm, winter := cool(12)
	if air := gm.airTemp(); winter > 2 || winter < air-1 {
		t.Fatalf("в декабре (%.1f°C на улице) мотор остыл только до %.1f°C", air, winter)
	}
	if _, summer := cool(7); summer < 20 {
		t.Fatalf("в июле мотор остыл до %.1f°C", summer)
	}
	gm.st.Hour = 3 // ночью мороз крепче
	for _, choke := range []bool{true, false} {
		c := &gm.car
		c.Running, c.Ignition, c.Choke = false, true, choke
		gm.st.Temp = gm.airTemp()
		secs := 0.0
		for ; secs < 20 && !c.Running; secs += 1.0 / 60 {
			gm.engineTick(1.0/60, true)
			gm.physStep(1.0 / 60)
		}
		if !c.Running {
			t.Fatalf("в мороз %.0f°C мотор не завёлся за 20 с (подсос %v)", gm.st.Temp, choke)
		}
	}
}

// Зимой вода ледяная и без снега, на машине на улице — иней и без снегопада.
func TestWinterColdWaterAndFrost(t *testing.T) {
	gm := climateGame(t, 1)
	s := gm.st
	s.Month, s.Snow, s.Wx = 1, 0, wxClear
	s.WxDay = s.Day*4 + int(s.Hour/6) + 1 // кубик уже брошен — снега нет
	gm.weatherTick(0.01)
	if snowNow != 0 || !iceWater() || swimBreathCap() >= swimBreathMax {
		t.Fatalf("в январе вода не ледяная: снег %.2f, лёд %v", snowNow, iceWater())
	}
	G := gm.world.G
	gm.car.X, gm.car.Z, gm.car.Running = G.X+2, G.Z-25, false // во дворе, не в гараже
	s.Frost = 0
	airTempNow = -10
	for i := 0; i < 60*30; i++ {
		gm.winterTick(1)
	}
	if s.Frost < 0.3 {
		t.Fatalf("в мороз без снега машина на улице не покрылась инеем: %.2f", s.Frost)
	}
	gm2 := climateGame(t, 7)
	gm2.st.Month, gm2.st.Snow = 7, 0
	gm2.weatherTick(0.01)
	if iceWater() {
		t.Fatal("в июле вода ледяная")
	}
}

// Гость в сетевой игре: погода и месяц — от хозяина (у гостя на часах может быть другой).
func TestMultiplayerWeatherFromHost(t *testing.T) {
	t.Setenv("GARAGE_MONTH", "7")
	defer resetWeatherNow()
	host := builtGame(t)
	freshAccounts(host)
	host.st.Account, host.st.SaveID = devName, "developer"
	guest := builtGame(t)
	guest.accounts = loadAccounts()
	if msg := guest.registerName("Friend"); msg != "" {
		t.Fatal(msg)
	}
	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	port := host.net.ln.Addr().(*net.TCPAddr).Port
	guest.netConnect(fmt.Sprintf("127.0.0.1:%d", port))
	defer guest.netStop("")
	tickBoth(t, host, guest, 0.02, func() bool {
		return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1
	})
	hs := host.st
	hs.Month, hs.Snow = 12, 1
	host.startSnow(true)
	tickBoth(t, host, guest, 0.05, func() bool {
		gs := guest.st
		return gs.Month == 12 && gs.Wx == wxSnow && gs.WxK >= blizzardK && gs.Snow == 1
	})
	if guest.airTemp() >= 0.01 {
		t.Fatalf("у хозяина декабрь, а у гостя %.1f°C", guest.airTemp())
	}
	guest.weatherTick(0.01)
	if guest.st.Month != 12 {
		t.Fatal("гость перевёл погоду на свой месяц")
	}
	if txt, _ := guest.weatherText(); !strings.HasSuffix(txt, "· метель") {
		t.Fatalf("у гостя под часами: %q", txt)
	}
}

func TestWeatherTextsTranslated(t *testing.T) {
	old := lang
	setLang("en")
	defer setLang(old)
	var all []string
	for m := 1; m <= 12; m++ {
		gm := climateGame(t, m)
		gm.st.Month = 0
		gm.weatherTick(0.01) // новости о погоде на месяц (зимой — метель)
		for _, n := range gm.st.News {
			all = append(all, n.Text)
		}
		for _, m := range gm.msgs {
			all = append(all, m.Text)
		}
	}
	gm := climateGame(t, 3)
	s := gm.st
	s.Month = 3
	for _, h := range []float64{3, 15} {
		s.Hour = h
		for _, wx := range []int{wxClear, wxSnow, wxRain, wxFlood} {
			for _, k := range []float64{0.4, 0.9} {
				s.Wx, s.WxK, s.WxPhase, s.Snow = wx, k, 0, 0.5
				txt, _ := gm.weatherText()
				all = append(all, txt)
				s.WxPhase = 2
				txt, _ = gm.weatherText()
				all = append(all, txt)
			}
		}
	}
	s.Month, s.Hour, s.Snow = 1, 4, 0
	for d := 0; d < 50; d++ {
		s.Day = d
		txt, _ := gm.weatherText() // трескучий мороз
		all = append(all, txt)
	}
	gm.msgs = nil
	s.Wx = wxClear
	gm.startSnow(true)
	gm.precipEnds()
	gm.startSnow(false)
	gm.precipEnds()
	s.Snow = 0
	gm.startSnow(false)
	s.Month, s.Hour = 3, 15
	gm.startSnow(false) // мокрый снег: в марте днём выше нуля
	gm.startRain()
	gm.precipEnds()
	s.Month, s.Hour, s.Wx, s.WxT, s.Snow = 3, 15, wxSnow, 5, 0.5
	gm.weatherTick(0.01) // снег → дождь
	for _, m := range gm.msgs {
		all = append(all, m.Text)
	}
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
	if out := tr("ПОГОДА в декабре: днём около −4°C, ночью около −13°C — морозы, сильные снегопады и метели — снег лежит до оттепели"); out != "WEATHER in December: about −4°C by day, about −13°C at night — frosts, heavy snowfalls and blizzards — the snow stays until a thaw" {
		t.Fatalf("новость о погоде: %q", out)
	}
}
