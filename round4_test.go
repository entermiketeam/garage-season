package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

// Тесты четвёртого раунда: аккаунты и достижения, взятка, компьютер, новости, двери,
// паводок, иней и колеи, ржавчина, пешеходы, «Кондор».

// freshAccounts — пустая база аккаунтов (во временной папке — см. TestMain).
func freshAccounts(gm *Game) {
	os.Remove(accountsFile)
	gm.accounts = loadAccounts()
}

func TestDevAccountReserved(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	db := gm.accounts
	if len(db.List) == 0 || db.List[0].Name != devName {
		t.Fatal("аккаунт Mike228 должен быть создан самым первым")
	}
	for _, n := range []string{"Mike228", "mike 228", "Mac 228", "MAC228", "майк228", "Майк 228"} {
		if msg := gm.registerName(n); !strings.Contains(msg, "Занято") {
			t.Fatalf("ник %q должен быть занят, а ответ: %q", n, msg)
		}
	}
	if gm.st.Account != "" {
		t.Fatal("вошёл под ником разработчика")
	}
	if len(gm.pendingAch) != 1 || gm.pendingAch[0] != "thief" {
		t.Fatalf("достижение за попытку украсть аккаунт не запомнено: %v", gm.pendingAch)
	}
	if msg := gm.registerName("Pe"); msg == "" {
		t.Fatal("слишком короткий ник прошёл")
	}
	if msg := gm.registerName("Petya"); msg != "" {
		t.Fatalf("обычный ник не зарегистрировался: %q", msg)
	}
	acc := gm.account()
	if acc == nil || acc.Name != "Petya" || acc.Owner != gm.st.SaveID || gm.st.SaveID == "" {
		t.Fatalf("аккаунт не привязан к сохранению: %+v", acc)
	}
	if _, ok := acc.Ach["thief"]; !ok || len(gm.achPops) == 0 {
		t.Fatal("после регистрации достижение «Угонщик-неудачник» не выдано и не показано в углу")
	}
	// своё — вход, тем же ником в другом регистре — тоже вход
	if msg := gm.registerName("petya"); msg != "" {
		t.Fatalf("свой ник не пускает: %q", msg)
	}
	// аккаунты сохраняются на диск
	again := loadAccounts()
	if a := again.find("Petya"); a == nil || a.Ach["thief"] == "" {
		t.Fatal("аккаунт или достижение не сохранились")
	}
	if again.List[0].Name != devName {
		t.Fatal("после перезагрузки Mike228 не первый")
	}
}

func TestStolenAccount(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	if msg := gm.registerName("Vasya"); msg != "" {
		t.Fatal(msg)
	}
	// другое сохранение (другой игрок) на том же компьютере
	other := builtGame(t)
	other.accounts = loadAccounts()
	vasya := other.accounts.find("Vasya")
	if msg := other.pickAccount(vasya); !strings.Contains(msg, "украден") {
		t.Fatalf("чужой аккаунт открылся: %q", msg)
	}
	if msg := other.registerName("VASYA"); !strings.Contains(msg, "Занято") {
		t.Fatalf("чужой ник заняли второй раз: %q", msg)
	}
	if msg := other.pickAccount(other.accounts.find(devName)); !strings.Contains(msg, "украден") {
		t.Fatalf("аккаунт разработчика открылся: %q", msg)
	}
	if other.st.Account != "" {
		t.Fatal("вошёл в чужой аккаунт")
	}
}

func TestAchievementsUnique(t *testing.T) {
	if len(achievements) < 25 {
		t.Fatalf("достижений мало: %d", len(achievements))
	}
	seen := map[string]bool{}
	for _, a := range achievements {
		if seen[a.ID] || a.Title == "" || a.Desc == "" {
			t.Fatalf("плохое достижение %+v", a)
		}
		seen[a.ID] = true
	}
	for _, id := range []string{"thief", "sawdev", "bribe", "program", "news", "door", "restore", "torval", "trash"} {
		if achByID(id) == nil {
			t.Fatalf("нет достижения %q", id)
		}
	}
}

func TestBribeRepairsAndPaysDev(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Kolya")
	s := gm.st
	s.Money = 12345
	s.P["piston1"].Cond = 0.05
	s.Remove("wheel_fl")
	s.Dent = [4]float64{0.8, 0.5, 0.3, 0.2}
	s.Oil = 0
	if !gm.bribe() {
		t.Fatal("взятка не прошла")
	}
	if s.Money != 12345-1234 {
		t.Fatalf("взяли не 10%%: осталось %d", s.Money)
	}
	if dev := gm.accounts.find(devName); dev.Bribes != 1234 {
		t.Fatalf("деньги не дошли до Mike228: %d", dev.Bribes)
	}
	if again := loadAccounts(); again.find(devName).Bribes != 1234 {
		t.Fatal("взятка не записана в аккаунт разработчика на диске")
	}
	if !s.In("wheel_fl") || s.P["piston1"].Cond < 0.99 || s.Dent[0] != 0 || s.Oil < OilCap*0.9 {
		t.Fatal("машина после взятки не как новая")
	}
	if _, ok := gm.account().Ach["bribe"]; !ok {
		t.Fatal("нет достижения за взятку")
	}
	// сам разработчик чинит бесплатно
	s.Account = devName
	s.Money = 500
	s.Dent[1] = 0.7
	gm.bribe()
	if s.Money != 500 || s.Dent[1] != 0 {
		t.Fatal("разработчик заплатил сам себе или машина не починилась")
	}
}

func TestComputerProgramAndNews(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	s := gm.st
	items := gm.computerItems()
	if len(items) < 4 || !strings.Contains(items[0].Label, "программу") {
		t.Fatalf("меню компьютера не то: %+v", items)
	}
	price := gm.progOffer.Price
	if price < 40000 || price > 500000 {
		t.Fatalf("цена программы странная: %d", price)
	}
	m0 := s.Money
	items[0].Action()
	if s.Money != m0+price {
		t.Fatalf("за программу не заплатили: %d → %d (цена %d)", m0, s.Money, price)
	}
	items = gm.computerItems()
	m1 := s.Money
	items[0].Action()
	if s.Money != m1 {
		t.Fatal("вторая программа сразу же — без ожидания")
	}
	// новости: каждое утро одна, хранятся последние 40
	s.News, s.NewsDay = nil, 0
	s.Day, s.Hour = 3, 6
	gm.newsTick()
	if len(s.News) != 0 {
		t.Fatal("новость пришла до 7 утра")
	}
	s.Hour = 8
	gm.newsTick()
	gm.newsTick()
	if len(s.News) != 1 {
		t.Fatalf("утренних новостей %d, а должна быть одна", len(s.News))
	}
	for i := 0; i < 60; i++ {
		gm.addNews("новость")
	}
	if len(s.News) != 40 {
		t.Fatalf("новостей хранится %d", len(s.News))
	}
	if it := gm.newsItems(); len(it) != 40 {
		t.Fatal("в меню не все новости")
	}
}

func TestDoorsCloseAndBlock(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	gm.inCar = false
	gm.px, gm.pz = w.G.X+8, w.G.Z+8
	for _, id := range []string{"door_garage", "door_house"} {
		d := w.door(id)
		if d == nil {
			t.Fatalf("нет двери %s", id)
		}
		gm.toggleDoor(id)
		if !d.Closed {
			t.Fatalf("%s не закрылась", id)
		}
		for i := 0; i < 200; i++ {
			gm.doorsTick(0.05)
		}
		if d.Shut < 0.99 {
			t.Fatalf("%s не доехала до конца: %.2f", id, d.Shut)
		}
		// закрытая — сквозь не пройти
		x, z := (d.Min.X+d.Max.X)/2, d.Min.Z-0.2
		if !w.pushCircle(&x, &z, 0.3, 1) || z > d.Min.Z-0.29 {
			t.Fatalf("сквозь закрытую %s можно пройти (z %.2f)", id, z)
		}
		if !gm.st.DoorsClosed[id] {
			t.Fatal("состояние двери не попало в сохранение")
		}
		gm.toggleDoor(id)
		for i := 0; i < 200; i++ {
			gm.doorsTick(0.05)
		}
		x, z = (d.Min.X+d.Max.X)/2, (d.Min.Z+d.Max.Z)/2
		if w.doorsBlock(&x, &z, 0.3) {
			t.Fatalf("открытая %s мешает пройти", id)
		}
	}
	// в проёме стоишь — ворота не опускаются
	d := w.door("door_garage")
	gm.px, gm.pz = (d.Min.X+d.Max.X)/2, d.Min.Z
	gm.toggleDoor("door_garage")
	if d.Closed {
		t.Fatal("ворота опустились на голову")
	}
}

// floodSpot — точка на суше у реки, где паводок глубже, чем по колено.
func floodSpot(t *testing.T, w *World) (float64, float64) {
	for _, r := range w.Rivers {
		for _, p := range r.Pts {
			for dx := -80.0; dx <= 80; dx += 2 {
				for dz := -80.0; dz <= 80; dz += 2 {
					x, z := p[0]+dx, p[1]+dz
					if e := w.riverEdge(x, z); e > 3 && e < 12 && w.waterBedAt(x, z) == 0 && !w.inBuilding(x, z, 1) {
						return x, z
					}
				}
			}
		}
	}
	t.Fatal("не нашёл берег")
	return 0, 0
}

func TestFloodFloodsAndHydrolock(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	defer func() { floodNow = 0 }()
	floodNow = 1
	x, z := floodSpot(t, w)
	if d := w.floodDepthAt(x, z); d < 0.62 {
		t.Fatalf("у реки паводок мелкий: %.2f м", d)
	}
	if d := w.floodDepthAt(w.G.X, w.G.Z); d < floodBase*0.99 {
		t.Fatalf("гараж далеко от реки, но затапливать должно всё: %.2f м", d)
	}
	startEngine(t, gm)
	c := &gm.car
	c.X, c.Z, c.V, c.Running = x, z, 6, true
	gm.inCar = true
	gm.waterTick(0.05)
	if c.Running || !gm.wet.Hydro || gm.st.P["piston1"].Cond > 0.5 {
		t.Fatal("на скорости по глубокой воде мотор не хлебнул воды")
	}
	// у «Торвала» воздухозаборник высоко — проходит
	gm2 := builtGame(t)
	gm2.st.Model = "n150"
	startEngine(t, gm2)
	c2 := &gm2.car
	c2.X, c2.Z, c2.V, c2.Running = x, z, 6, true
	gm2.waterTick(0.05)
	if !c2.Running {
		t.Fatal("«Торвал» заглох в паводке")
	}
}

func TestFrostAndRuts(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	defer func() { snowNow = 0 }()
	snowNow = 1
	s := gm.st
	c := &gm.car
	// на улице, мотор заглушен: машину засыпает и покрывает инеем
	c.X, c.Z, c.Running = w.G.X+30, w.G.Z+30, false
	s.Frost = 0
	for i := 0; i < 400; i++ {
		gm.winterTick(0.5)
	}
	if s.Frost < 0.9 {
		t.Fatalf("на улице зимой инея нет: %.2f", s.Frost)
	}
	// печка отогревает
	c.Running = true
	for i := 0; i < 60; i++ {
		gm.winterTick(0.5)
	}
	if s.Frost > 0.1 {
		t.Fatalf("печка не отогрела стёкла: %.2f", s.Frost)
	}
	// в гараже не замерзает
	c.Running = false
	c.X, c.Z = w.G.X, w.G.Z
	s.Frost = 0.5
	gm.winterTick(10)
	if s.Frost >= 0.5 {
		t.Fatal("в гараже иней не тает")
	}
	// колеи: едешь по снегу — остаются, снег сошёл — исчезают
	c.X, c.Z, c.V, c.Air = w.G.X+30, w.G.Z+30, 8, false
	gm.ruts = nil
	for i := 0; i < 20; i++ {
		gm.winterTick(0.05)
		c.Z += 0.4
	}
	if len(gm.ruts) < 8 {
		t.Fatalf("колей нет: %d", len(gm.ruts))
	}
	snowNow = 0
	gm.winterTick(0.05)
	if len(gm.ruts) != 0 {
		t.Fatal("снег сошёл, а колеи остались")
	}
}

func TestRustRestoreAndAge(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Rusty")
	s := gm.st
	s.Money = 5000
	s.Rust = 0.5
	find := func(sub string) *MenuItem {
		for _, it := range gm.workshopItems() {
			if strings.Contains(it.Label, sub) {
				it := it
				return &it
			}
		}
		return nil
	}
	r := find("Реставрация кузова")
	if r == nil {
		t.Fatal("нет пункта реставрации ржавчины")
	}
	r.Action()
	if s.Rust != 0 || s.Money != 5000-(250+350) {
		t.Fatalf("реставрация не та: ржавчина %.2f, деньги %d", s.Rust, s.Money)
	}
	if find("Реставрация кузова") != nil {
		t.Fatal("реставрация предлагается для чистого кузова")
	}
	// покраска не трогает ржавчину — это отдельная услуга
	s.Rust = 0.4
	for _, it := range gm.workshopItems() {
		if strings.HasPrefix(it.Label, "Покрасить") && it.Action != nil {
			it.Action()
			break
		}
	}
	if s.Rust != 0.4 {
		t.Fatalf("покраска убрала ржавчину: %.2f", s.Rust)
	}
	a := find("Состарить кузов")
	if a == nil {
		t.Fatal("нет пункта «ржавчина для красоты»")
	}
	a.Action()
	if s.Rust < 0.79 {
		t.Fatal("кузов не состарился")
	}
}

func TestPedestriansOnSidewalks(t *testing.T) {
	gm := builtGame(t)
	w := gm.world
	gm.car.X, gm.car.Z = w.G.X, w.G.Z // машина в гараже — никому не мешает
	gm.pedTick(0.05)
	if len(gm.peds) < 20 {
		t.Fatalf("пешеходов мало: %d", len(gm.peds))
	}
	check := func(when string) {
		for i, p := range gm.peds {
			if w.roadDist(p.X, p.Z) < roadW/2+2 {
				t.Fatalf("%s: пешеход %d на трассе (%.1f, %.1f)", when, i, p.X, p.Z)
			}
			for _, b := range w.Boxes {
				if b.Solid && b.Min.Y < 1.5 && b.Max.Y > 0.3 && p.X > b.Min.X && p.X < b.Max.X && p.Z > b.Min.Z && p.Z < b.Max.Z {
					t.Fatalf("%s: пешеход %d внутри стены/забора (%.1f, %.1f)", when, i, p.X, p.Z)
				}
			}
			if w.riverEdge(p.X, p.Z) < 0 || w.waterBedAt(p.X, p.Z) > 0 {
				t.Fatalf("%s: пешеход %d в воде", when, i)
			}
			if w.inBuilding(p.X, p.Z, 0) {
				t.Fatalf("%s: пешеход %d в доме", when, i)
			}
			// по тротуару, а не по проезжей части
			s := w.Streets[p.Street]
			d := segDist(p.X, p.Z, s[0], s[1])
			if d < streetHW+0.2 || d > streetHW+2.2 {
				t.Fatalf("%s: пешеход %d в %.2f м от оси улицы", when, i, d)
			}
		}
	}
	check("сначала")
	start := [2]float64{gm.peds[0].X, gm.peds[0].Z}
	for i := 0; i < 2400; i++ { // две минуты
		gm.pedTick(0.05)
	}
	check("через 2 минуты")
	if math.Hypot(gm.peds[0].X-start[0], gm.peds[0].Z-start[1]) < 5 {
		t.Fatal("пешеход стоит на месте")
	}
	// сбил на скорости — падает; медленно — отходит
	p := gm.peds[0]
	gm.inCar = true
	c := &gm.car
	c.X, c.Z, c.V = p.X, p.Z, 1
	gm.pedTick(0.05)
	if p.Down > 0 {
		t.Fatal("пешеход упал от машины, которая еле ползёт")
	}
	c.X, c.Z, c.V = p.X, p.Z, 10
	gm.pedTick(0.05)
	if p.Down <= 0 {
		t.Fatal("сбитый пешеход не упал")
	}
	c.X, c.Z, c.V = w.G.X, w.G.Z, 0 // уехал
	for i := 0; i < 200; i++ {
		gm.pedTick(0.05)
	}
	if p.Down > 0 {
		t.Fatal("сбитый пешеход так и не встал")
	}
}

func TestCondorUte(t *testing.T) {
	gm := newTestGame()
	s := gm.st
	s.CondorSeen = false
	gm.ensureCondor()
	var cd *CarData
	for _, c := range s.Market {
		if isUte(c) {
			cd = c
		}
	}
	if cd == nil {
		t.Fatal("«Кондор» не привезли на рынок")
	}
	if cd.Body != "pickup" || cd.Price < 2000 || cd.Rust <= 0 {
		t.Fatalf("«Кондор» не тот: %s, %d марок, ржавчина %.2f", cd.Body, cd.Price, cd.Rust)
	}
	if bedTop(cd) >= bedTop(&CarData{Body: "pickup"}) || bedTop(cd) > 0.87 {
		t.Fatal("кузов «Кондора» не вровень с линией пояса")
	}
	c, h := tailgateFor(cd)
	if math.Abs(c.Y+h.Y-bedTop(cd)) > 0.005 || math.Abs(c.Y-h.Y-0.56) > 0.005 {
		t.Fatalf("задний борт не по бортам: %.3f..%.3f", c.Y-h.Y, c.Y+h.Y)
	}
	n := len(s.Market)
	gm.ensureCondor()
	if len(s.Market) != n {
		t.Fatal("второй «Кондор» привезли")
	}
}

func TestNoBuildingsOnStreets(t *testing.T) {
	w := NewWorld()
	for _, s := range w.Streets {
		dx, dz := s[1][0]-s[0][0], s[1][1]-s[0][1]
		l := math.Hypot(dx, dz)
		for d := 0.0; d <= l; d += 1 {
			x, z := s[0][0]+dx*d/l, s[0][1]+dz*d/l
			for _, b := range w.Buildings {
				cx, cz := clamp(x, b.Min.X, b.Max.X), clamp(z, b.Min.Z, b.Max.Z)
				if math.Hypot(x-cx, z-cz) < streetHW+0.5 && b.Sign == "" {
					t.Fatalf("дом %+v стоит на улице %v", b.Min, s)
				}
			}
		}
	}
}

// TestEnglishRound4 — всё новое (аккаунты, достижения, компьютер, новости, двери, взятка,
// пешеходы, паводок, «Кондор») переведено на английский.
func TestEnglishRound4(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	s := gm.st
	s.Money = 50000
	var all []string
	msgs := func() {
		for _, m := range gm.msgs {
			all = append(all, m.Text)
		}
		gm.msgs = nil
	}
	for _, a := range achievements {
		all = append(all, a.Title, a.Desc, "Достижение: "+a.Title)
	}
	all = append(all, pauseButtons[:len(pauseButtons)-2]...) // «звук» и «язык» заменяются своими подписями
	all = append(all, "Регистрация", "Придумай ник. Игра запомнит, чей это аккаунт: чужим войти не получится.",
		"Enter — зарегистрироваться", "Аккаунты на этом компьютере:", devName+" — разработчик", "создан 2026-11-26",
		"Ты вошёл как «Petya»", devDesc)
	all = append(all, gm.registerName("Mike228"), gm.registerName("ab"))
	all = append(all, gm.registerName("Petya"))
	other := builtGame(t)
	other.accounts = loadAccounts()
	all = append(all, other.pickAccount(other.accounts.find("Petya")), other.registerName("PETYA"))
	for _, b := range [][]MenuItem{gm.achItems(), gm.bribeItems(), gm.newsItems()} {
		for _, it := range b {
			all = append(all, it.Label, it.Right)
		}
	}
	for _, p := range programs {
		gm.progOffer = &progOffer{p, 123000}
		for _, it := range gm.computerItems() {
			all = append(all, it.Label, it.Right)
		}
	}
	gm.computerItems()[0].Action()
	gm.computerItems()[0].Action()
	msgs()
	for _, n := range dailyNews {
		gm.addNews(n)
	}
	gm.addNews("На авторынок привезли «Торвал N 150 4×4» — ржавый американский пикап, дёшево")
	s.CondorSeen = false
	gm.ensureCondor()
	gm.startWeather(wxFlood)
	gm.startWeather(wxSnow)
	for _, it := range gm.newsItems() {
		all = append(all, it.Label, it.Right)
	}
	all = append(all, condorMarket...)
	all = append(all, condorAbandoned)
	// двери
	w := gm.world
	for _, id := range []string{"door_garage", "door_house"} {
		all = append(all, doorHint(gm, id)...)
		gm.toggleDoor(id)
		all = append(all, doorHint(gm, id)...)
		gm.toggleDoor(id)
	}
	d := w.door("door_garage")
	gm.px, gm.pz = (d.Min.X+d.Max.X)/2, d.Min.Z
	gm.toggleDoor("door_garage")
	msgs()
	// взятка: обычная, без денег, у разработчика
	gm.bribe()
	s.Money = 5
	gm.bribe()
	s.Account = devName
	gm.bribe()
	all = append(all, gm.bribeItems()[0].Label)
	msgs()
	// гидроудар и пешеход
	gm.hydrolock("ГИДРОУДАР! На затопленной дороге мотор хлебнул воды и заглох")
	gm.pedTick(0.05)
	p := gm.peds[0]
	gm.inCar = true
	gm.car.X, gm.car.Z, gm.car.V = p.X, p.Z, 10
	gm.pedTick(0.05)
	msgs()
	all = append(all, "ПОЛИЦИЯ! За тобой погоня: наезд на пешехода. Остановись рядом с полицией — выпишут штраф. Или попробуй оторваться")
	old := lang
	setLang("en")
	defer setLang(old)
	bad := 0
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
			bad++
		}
	}
	if len(all) < 100 {
		t.Fatalf("строк собрано мало: %d", len(all))
	}
}
