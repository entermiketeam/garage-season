package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// ===================== меню-список (магазины, мастерская, работы) =====================

type MenuItem struct {
	Label, Right string
	Action       func() bool // true — закрыть меню
}

type ListMenu struct {
	Title, Hint string
	Build       func() []MenuItem
	Items       []MenuItem
	Sel         int
	Top         int // первая видимая строка (прокрутка)
	wheel       float64
}

func (gm *Game) openMenu(title, hint string, build func() []MenuItem) {
	gm.lm = &ListMenu{Title: title, Hint: hint, Build: build}
	gm.lm.Items = build()
}

func listRow(i int) (x, y, w, h float64) {
	return ScreenW/2 - 380, 170 + float64(i)*28, 760, 26
}

// listVisible — сколько строк помещается в окне.
func listVisible() int {
	n := int((ScreenH - 290) / 28)
	if n < 5 {
		n = 5
	}
	return n
}

// keepVisible — прокрутить так, чтобы выбранная строка была видна.
func (m *ListMenu) keepVisible() {
	vis := listVisible()
	if m.Sel < m.Top {
		m.Top = m.Sel
	}
	if m.Sel >= m.Top+vis {
		m.Top = m.Sel - vis + 1
	}
	if max := len(m.Items) - vis; m.Top > max {
		m.Top = max
	}
	if m.Top < 0 {
		m.Top = 0
	}
}

func (gm *Game) updateListMenu() {
	m := gm.lm
	if rl.IsKeyPressed(rl.KeyEscape) || rl.IsKeyPressed(rl.KeyR) || rl.IsKeyPressed(rl.KeyB) {
		gm.lm = nil
		return
	}
	if len(m.Items) == 0 {
		return
	}
	if rl.IsKeyPressed(rl.KeyDown) {
		m.Sel = (m.Sel + 1) % len(m.Items)
		m.keepVisible()
	}
	if rl.IsKeyPressed(rl.KeyUp) {
		m.Sel = (m.Sel + len(m.Items) - 1) % len(m.Items)
		m.keepVisible()
	}
	if wh := rl.GetMouseWheelMove(); wh != 0 {
		m.wheel += float64(wh)
		for m.wheel >= 1 {
			m.wheel--
			m.Top--
		}
		for m.wheel <= -1 {
			m.wheel++
			m.Top++
		}
		vis := listVisible()
		if max := len(m.Items) - vis; m.Top > max {
			m.Top = max
		}
		if m.Top < 0 {
			m.Top = 0
		}
	}
	act := rl.IsKeyPressed(rl.KeyEnter)
	vis := listVisible()
	for r := 0; r < vis && m.Top+r < len(m.Items); r++ {
		x, y, w, h := listRow(r)
		if mouseIn(x, y, w, h) {
			m.Sel = m.Top + r
			if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
				act = true
			}
		}
	}
	if act && m.Sel < len(m.Items) && m.Items[m.Sel].Action != nil {
		if m.Items[m.Sel].Action() {
			gm.lm = nil
			return
		}
		m.Items = m.Build()
		if m.Sel >= len(m.Items) {
			m.Sel = len(m.Items) - 1
		}
		m.keepVisible()
	}
}

func (gm *Game) drawListMenu() {
	m := gm.lm
	vis := listVisible()
	n := len(m.Items)
	if n > vis {
		n = vis
	}
	hgt := 120 + float64(n)*28
	x0 := ScreenW/2 - 400
	rect(x0, 100, 800, hgt, color.RGBA{15, 15, 20, 242})
	rl.DrawRectangleLines(int32(x0), 100, 800, int32(hgt), color.RGBA{200, 180, 100, 255})
	txtB(m.Title, x0+20, 112, 24, color.RGBA{240, 210, 120, 255})
	txt(fmt.Sprintf("Деньги: %d марок · ↑/↓, колесо мыши — листать · Enter/клик — выбрать · Esc/R — закрыть", gm.st.Money), x0+20, 142, 15, colInfo)
	if len(m.Items) > vis {
		// полоса прокрутки
		sx, sy, sh := x0+786, 168.0, float64(vis)*28
		rect(sx, sy, 6, sh, color.RGBA{60, 60, 65, 255})
		th := sh * float64(vis) / float64(len(m.Items))
		ty := sy + (sh-th)*float64(m.Top)/float64(len(m.Items)-vis)
		rect(sx, ty, 6, th, color.RGBA{200, 180, 100, 255})
		txt(fmt.Sprintf("%d–%d из %d", m.Top+1, m.Top+vis, len(m.Items)), x0+640, 112, 15, color.RGBA{180, 180, 180, 255})
	}
	if m.Hint != "" {
		txt(m.Hint, x0+20, 100+hgt-28, 15, color.RGBA{180, 180, 180, 255})
	}
	for r := 0; r < vis && m.Top+r < len(m.Items); r++ {
		i := m.Top + r
		it := m.Items[i]
		x, y, w, h := listRow(r)
		if i == m.Sel {
			rect(x-4, y-2, w+8, h, color.RGBA{255, 255, 255, 30})
		}
		c := colInfo
		if it.Action == nil {
			c = color.RGBA{150, 150, 150, 255}
		}
		rw := txtW(it.Right, 17)
		txt(fitW(tr(it.Label), w-rw-24, 17), x+6, y+2, 17, c) // длинное — с «…», не наезжая на правую надпись
		txt(it.Right, x+w-rw-6, y+2, 17, color.RGBA{240, 210, 120, 255})
	}
}

// fitW — обрезать (уже переведённый) текст с «…», чтобы влез в ширину maxW.
func fitW(s string, maxW, size float64) string {
	if txtW(s, size) <= maxW {
		return s
	}
	rs := []rune(s)
	lo, hi := 0, len(rs) // самая длинная влезающая часть — двоичным поиском
	for lo < hi {
		m := (lo + hi + 1) / 2
		if txtW(string(rs[:m])+"…", size) <= maxW {
			lo = m
		} else {
			hi = m - 1
		}
	}
	return strings.TrimRight(string(rs[:lo]), " ,.·—") + "…"
}

// ===================== фикстуры-работы =====================

func (gm *Game) carNear(p V3, r float64) bool { return gm.car.Pose().P.Dist2D(p) < r }

func (gm *Game) useJobFixture(id string) bool {
	s := gm.st
	w := gm.world
	switch id {
	case "drag":
		gm.openMenu("Гонки в пустыне", "Выбери соперника и ставку. Победа — ставка ×2. Тюнинг (турбина, нагнетатель, инжектор) помогает!", gm.dragItems)
	case "pump":
		if isCanister(gm.held) && gm.held == "can_fuel" {
			need := CanCap - s.Canister
			cost := int(math.Ceil(need * 2))
			if need < 0.05 || s.Money < cost {
				gm.Msg("Канистра полная (или нет денег)")
			} else {
				s.Canister, s.Money = CanCap, s.Money-cost
				gm.Good(fmt.Sprintf("Канистра заправлена (-%d марок)", cost))
			}
			return true
		}
		if !gm.carNear(w.StationSpot, 10) {
			gm.Warn("Подгони машину к колонке (ближе 10 м)")
			return true
		}
		gm.refuel()
	case "partsstore":
		gm.openMenu("Автозапчасти для любых машин", "Новые детали привезут в гараж к воротам. Можно продать деталь, которую держишь в руках.", gm.storeItems)
	case "workshop":
		gm.openMenu("Мастерская «Гаечный ключ» — мастер Михалыч", "Работы выполняются над текущей машиной: "+s.Name, gm.workshopItems)
	case "bin":
		gm.throwAway()
	case "door_garage", "door_house":
		gm.toggleDoor(id)
	case "workshop_home":
		gm.openMenu("Автомастерская у дома — Михалыч открыл здесь вторую мастерскую", "Работы выполняются над текущей машиной: "+s.Name, gm.workshopItems)
	case "market_booth":
		gm.openMenu("Авторынок: продать машину", "Продать можно свои машины со двора (кроме той, с которой сейчас работаешь, и машин клиентов).", gm.sellCarItems)
	case "cafe":
		gm.openMenu("Кафе «Пончик» — доставка заказов", "Возьми заказ в руки, довези и отдай у двери (R). Быстро — чаевые.", gm.cafeItems)
	case "depot":
		gm.openMenu("Ассенизация «Чистый двор»", "Грузовик стоит у базы (F — сесть). У дома: остановись и нажми R — откачка.", gm.depotItems)
	case "computer":
		gm.openMenu("Компьютер", "Программу и цену за неё выбирает игра. Новости, достижения, аккаунт", gm.computerItems)
	case "sign":
		gm.useSign() // повесить или аккуратно снять (sign.go)
	default:
		return false
	}
	return true
}

func jobFixtureHint(gm *Game, id string) []string {
	switch id {
	case "pump":
		return []string{"Бензоколонка (2 марок/л)", "R — заправить машину рядом (с канистрой в руках — канистру)"}
	case "partsstore":
		return []string{"Автозапчасти", "R — капитальный ремонт машины, каталог деталей, продажа детали из рук"}
	case "workshop":
		return []string{"Мастерская «Гаечный ключ»", "R — капитальный ремонт, ремонт корпуса, покраска, настройка"}
	case "bin":
		if r := throwReason(gm.held); r != "" {
			return []string{"Мусорный бак", r}
		}
		return []string{"Мусорный бак", "R — выбросить «" + itemName(gm.held) + "»"}
	case "workshop_home":
		return []string{"Автомастерская у дома", "R — капитальный ремонт, ремонт корпуса, покраска, настройка"}
	case "market_booth":
		return []string{"Продавец авторынка", "R — продать свою машину"}
	case "drag":
		return []string{"Судья гонок", "R — драг-рейсинг 402 м или уличная гонка, на ставку"}
	case "cafe":
		return []string{"Кафе «Пончик»", "R — взять заказ на доставку"}
	case "depot":
		return []string{"Диспетчер ассенизаторов", "R — взять смену на говновозе"}
	case "computer":
		return []string{"Компьютер", "R — поработать удалённо (очень много денег)"}
	case "sign":
		return gm.signHint()
	}
	return nil
}

func (gm *Game) refuel() {
	s := gm.st
	need := FuelCap - s.Fuel
	liters := math.Min(need, float64(s.Money)/2)
	if liters <= 0.05 {
		gm.Msg("Бак полный (или нет денег)")
		return
	}
	s.Fuel += liters
	s.Money -= int(math.Ceil(liters * 2))
	gm.snd.Click(5)
	gm.Good(fmt.Sprintf("Заправлено %.1f л (-%d марок)", liters, int(math.Ceil(liters*2))))
}

// ---------- магазин запчастей ----------

func (gm *Game) storeItems() []MenuItem {
	s := gm.st
	out := []MenuItem{gm.capitalRepairItem()}
	if gm.held != "" && !isLoose(gm.held) && gm.held != "block" {
		id := gm.held
		d := PartByID[id]
		price := int(float64(d.Price) * 0.35 * s.P[id].Cond)
		out = append(out, MenuItem{"Продать «" + d.Name + "» (в руках)", fmt.Sprintf("+%d марок", price), func() bool {
			s.Money += price
			s.P[id].Missing = true
			gm.held = ""
			gm.Good(fmt.Sprintf("Продал «%s» за %d марок", d.Name, price))
			return false
		}})
	}
	out = append(out, gm.batteryItem())
	if s.Engine != "v8" {
		out = append(out, MenuItem{"Переделать двигатель «" + s.Name + "» в V8 (поставят сразу)", "6000 марок", func() bool {
			if s.Money < 6000 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 6000
			s.Engine = "v8"
			gm.Good("На «" + s.Name + "» теперь V8! Турбина и нагнетатель остались на месте. (-6000 марок)")
			return false
		}})
	}
	if s.In("nitro") || s.Items["nitro"] != nil {
		need := 1 - s.Nitro
		cost := int(math.Ceil(need * 150))
		out = append(out, MenuItem{fmt.Sprintf("Заправить баллон нитро (сейчас %d%%)", int(s.Nitro*100)), fmt.Sprintf("%d марок", cost), func() bool {
			if s.Money < cost {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= cost
			s.Nitro = 1
			gm.Good("Баллон нитро полный")
			return false
		}})
	}
	out = append(out, gm.sprayStoreItems()...)
	out = append(out, MenuItem{"Губка и ведро для мытья машины", fmt.Sprintf("%d марок", spongePrice), func() bool {
		gm.buySponge()
		return false
	}})
	for _, d := range Parts {
		d := d
		if d.ID == "injector" || d.Custom {
			continue // свои детали не продаются — их вырезают из листа
		}
		ps := s.P[d.ID]
		status := ""
		var act func() bool
		buy := func() bool {
			if s.Money < d.Price {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= d.Price
			ps.Missing, ps.Cond, ps.Bare, ps.Fresh, ps.Rust = false, 1, false, true, 0 // новая — без ржавчины
			if s.Vise == d.ID {
				s.Vise = "" // старая из тисков — в утиль, новая едет к воротам
			}
			if gm.held == d.ID && !ps.In {
				gm.held = "" // старая из рук — тоже в утиль (иначе в руках оставалась «вторая»)
			}
			if d.ID == "nitro" {
				s.Nitro = 1 // новый баллон — полный
			}
			if d.ID != "block" {
				s.Items[d.ID] = &Item{P: gm.deliverySpot(d.S)}
			}
			gm.Good(fmt.Sprintf("Куплено: «%s» (-%d марок) — у ворот гаража", d.Name, d.Price))
			return false
		}
		switch {
		case ps.Missing:
			status, act = "нет — купить", buy
		case ps.In && isGlass(d.ID) && ps.Cond >= glassCracked:
			status = "стоит, целое"
		case ps.In && ps.Cond < 0.95:
			status = fmt.Sprintf("стоит, износ %d%% — сначала сними", 100-int(ps.Cond*100))
		case ps.In:
			status = "стоит в машине"
		case ps.Cond < 0.95:
			status, act = fmt.Sprintf("износ %d%% — заменить", 100-int(ps.Cond*100)), buy
		default:
			status = "есть, новая"
		}
		out = append(out, MenuItem{d.Name + " · " + status, fmt.Sprintf("%d марок", d.Price), act})
	}
	return out
}

// ---------- мастерская ----------

type paintColor struct {
	Name string
	C    [3]uint8
}

func (p paintColor) C3() color.RGBA { return color.RGBA{p.C[0], p.C[1], p.C[2], 255} }

var paintColors = []paintColor{
	{"зелёный", [3]uint8{56, 104, 80}}, {"красный", [3]uint8{160, 40, 35}}, {"синий", [3]uint8{45, 70, 140}},
	{"белый", [3]uint8{215, 215, 210}}, {"чёрный", [3]uint8{30, 30, 32}}, {"жёлтый", [3]uint8{215, 175, 40}},
	{"оранжевый", [3]uint8{220, 110, 40}}, {"вишнёвый", [3]uint8{110, 20, 40}},
}

func (gm *Game) workshopItems() []MenuItem {
	s := gm.st
	repair := 20
	for _, d := range Parts {
		if s.In(d.ID) {
			repair += int((1 - s.P[d.ID].Cond) * float64(d.Price) * 0.6)
		}
	}
	dent := math.Max(math.Max(s.Dent[0], s.Dent[1]), math.Max(s.Dent[2], s.Dent[3]))
	capItem := gm.capitalRepairItem()
	bodyItem := MenuItem{"Ремонт корпуса", "кузов целый", nil}
	if dent > 0.01 {
		bodyItem = MenuItem{fmt.Sprintf("Ремонт корпуса (смят на %d%%)", int(dent*100)), "180 марок", func() bool {
			if s.Money < 180 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 180
			s.Dent = [4]float64{}
			gm.Good("Михалыч выправил кузов — ни одной вмятины (-180 марок)")
			return false
		}}
	}
	out := gm.fluidItems()
	out = append(out, []MenuItem{
		capItem,
		bodyItem,
		{"Настроить двигатель (смесь и зажигание)", "60 марок", func() bool {
			if s.Money < 60 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 60
			s.Mixture, s.Timing = 2.5, 12
			gm.Good("Михалыч настроил карбюратор и зажигание")
			return false
		}},
		{"Протянуть все болты", "120 марок", func() bool {
			if s.Money < 120 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 120
			for _, d := range Parts {
				if s.In(d.ID) {
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
				}
			}
			gm.Good("Все болты протянуты")
			return false
		}},
	}...)
	for _, pc := range paintColors {
		pc := pc
		out = append(out, MenuItem{"Покрасить в " + pc.Name + " цвет (ржавчина останется)", "300 марок", func() bool {
			if s.Money < 300 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 300
			s.Color, s.TwoTone, s.Metal, s.Metal2 = pc.C, false, false, false
			if s.paintBare() {
				gm.Good("Машина покрашена в " + pc.Name + " цвет. Кузов зачищен и покрашен целиком — ржавчины больше нет!")
				return false
			}
			gm.Good("Машина покрашена в " + pc.Name + " цвет")
			return false
		}})
	}
	// ржавчина — отдельно: кому-то нравятся ржавые машины
	if s.Rust > 0.03 {
		cost := 250 + int(s.Rust*700)
		out = append(out, MenuItem{fmt.Sprintf("Реставрация кузова: убрать ржавчину (%d%%)", int(s.Rust*100+0.5)), fmt.Sprintf("%d марок", cost), func() bool {
			if s.Money < cost {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= cost
			s.Rust = 0
			s.Zones = nil
			for _, ps := range s.P {
				ps.Rust = 0 // и все детали — без ржавчины
			}
			gm.achieve("restore")
			gm.Good("Михалыч вырезал ржавчину, вварил латки и загрунтовал — кузов как с завода")
			return false
		}})
	}
	if s.Rust < 0.7 {
		out = append(out, MenuItem{"Состарить кузов: ржавчина «для красоты»", "150 марок", func() bool {
			if s.Money < 150 {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= 150
			s.Rust = 0.8
			s.ageParts() // и восстановленные детали кузова, и зачищенные стороны — тоже
			gm.Good("Готово: кузов в благородной ржавчине — механику не мешает")
			return false
		}})
	}
	return out
}

// batteryItem — новый заряженный аккумулятор для машины, с которой работаешь.
func (gm *Game) batteryItem() MenuItem {
	s := gm.st
	const price = 60
	right := fmt.Sprintf("%d марок", price)
	label := fmt.Sprintf("Новый аккумулятор, заряженный — для «%s» (сейчас заряд %d%%)", s.Name, int(s.Battery*100))
	return MenuItem{label, right, func() bool {
		if s.Money < price {
			gm.Warn("Не хватает денег")
			return false
		}
		s.Money -= price
		s.Battery = 1
		ps := s.P["battery"]
		ps.Cond, ps.Missing = 1, false
		if ps.In {
			gm.Good(fmt.Sprintf("Продавец сразу поставил новый аккумулятор — заряд 100%% (-%d марок)", price))
		} else {
			s.Items["battery"] = &Item{P: gm.deliverySpot(PartByID["battery"].S)}
			gm.Good(fmt.Sprintf("Новый аккумулятор — у ворот гаража, заряд 100%% (-%d марок)", price))
		}
		return false
	}}
}

// fluidItems — первые пункты мастерской: залить жидкости в машину до полного.
func (gm *Game) fluidItems() []MenuItem {
	s := gm.st
	type fl struct {
		name     string
		v        *float64
		cap, per float64
	}
	var out []MenuItem
	for _, f := range []fl{
		{"Масло", &s.Oil, OilCap, 8},
		{"Тормозная жидкость", &s.Brake, BrakeCap, 40},
		{"Антифриз", &s.Coolant, CoolantCap, 5},
		{"Бензин", &s.Fuel, FuelCap, 2},
	} {
		f := f
		need := f.cap - *f.v
		if need < 0.01 {
			out = append(out, MenuItem{"Залить: " + f.name, "полный", nil})
			continue
		}
		cost := int(math.Ceil(need * f.per))
		out = append(out, MenuItem{fmt.Sprintf("Залить: %s до полного (+%.1f л)", f.name, need), fmt.Sprintf("%d марок", cost), func() bool {
			if s.Money < cost {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= cost
			*f.v = f.cap
			gm.Good(fmt.Sprintf("Михалыч залил: %s до полного (-%d марок)", f.name, cost))
			return false
		}})
	}
	return out
}

// ---------- продажа машин ----------

func carValue(cd *CarData) int {
	v := 100.0
	for _, d := range Parts {
		if cd.In(d.ID) {
			v += float64(d.Price) * cd.P[d.ID].Cond * 0.35
		}
	}
	dent := math.Max(math.Max(cd.Dent[0], cd.Dent[1]), math.Max(cd.Dent[2], cd.Dent[3]))
	return int(v * (1 - 0.4*dent))
}

// sellCurrentCar — продать машину, с которой работаешь: рабочей становится другая своя.
func (gm *Game) sellCurrentCar() (int, bool) {
	s := gm.st
	next := -1
	for i, c := range s.Owned {
		if !c.Customer {
			next = i
			break
		}
	}
	if next < 0 || s.Customer {
		return 0, false
	}
	gm.detachTow(false)
	price := carValue(&s.CarData)
	gm.quietSwap = true
	gm.swapProject(next)
	gm.quietSwap = false
	s.Owned = append(s.Owned[:next], s.Owned[next+1:]...) // проданная — та, что встала на это место
	s.Money += price
	return price, true
}

func (gm *Game) sellCarItems() []MenuItem {
	s := gm.st
	var out []MenuItem
	if !s.Customer && len(s.Owned) > 0 && !gm.inCar {
		name, price := s.Name, carValue(&s.CarData)
		out = append(out, MenuItem{"Продать «" + name + "» (на которой работаешь сейчас)", fmt.Sprintf("+%d марок", price), func() bool {
			if p, ok := gm.sellCurrentCar(); ok {
				gm.Good(fmt.Sprintf("Продал «%s» за %d марок. Теперь работаешь с «%s»", name, p, s.Name))
			}
			return false
		}})
	}
	for i, c := range s.Owned {
		i, c := i, c
		if c.Customer {
			continue
		}
		price := carValue(c)
		out = append(out, MenuItem{"Продать «" + c.Name + "»", fmt.Sprintf("+%d марок", price), func() bool {
			s.Money += price
			s.Owned = append(s.Owned[:i], s.Owned[i+1:]...)
			gm.Good(fmt.Sprintf("Продал «%s» за %d марок", c.Name, price))
			return false
		}})
	}
	if len(out) == 0 {
		out = append(out, MenuItem{"Нечего продавать: во дворе нет твоих машин (машину, с которой сейчас работаешь, продать нельзя)", "", nil})
	}
	return out
}

// ===================== доставка из кафе =====================

type Order struct {
	ID, What string
	Dest     int
	Reward   int
	Deadline float64
}

var orderGoods = []string{"пицца", "шаурма", "суши", "пакет продуктов", "посылка", "букет цветов", "лекарства", "горячий кофе", "торт", "запчасть для трактора"}

func isOrder(id string) bool { return strings.HasPrefix(id, "order_") }

var orderSize = V3{0.34, 0.12, 0.34}

func (gm *Game) cafeItems() []MenuItem {
	if gm.order != nil {
		o := gm.order
		return []MenuItem{
			{fmt.Sprintf("Текущий заказ: %s → дом №%d", o.What, o.Dest+1), fmt.Sprintf("%d марок", o.Reward), nil},
			{"Отменить заказ", "", func() bool {
				delete(gm.st.Items, o.ID)
				if gm.held == o.ID {
					gm.held = ""
				}
				gm.order = nil
				gm.Warn("Заказ отменён")
				return true
			}},
		}
	}
	if len(gm.offers) == 0 {
		for i := 0; i < 3; i++ {
			dest := rand.Intn(len(gm.world.Village))
			dist := gm.world.Village[dest].Dist2D(gm.playerPos())
			gm.offers = append(gm.offers, Order{What: orderGoods[rand.Intn(len(orderGoods))], Dest: dest,
				Reward: 40 + int(dist/8), Deadline: dist/6 + 60})
		}
	}
	var out []MenuItem
	for _, of := range gm.offers {
		of := of
		dist := gm.world.Village[of.Dest].Dist2D(gm.playerPos())
		out = append(out, MenuItem{fmt.Sprintf("%s → дом №%d (%d м, успеть за %d с)", of.What, of.Dest+1, int(dist), int(of.Deadline)), fmt.Sprintf("%d марок", of.Reward), func() bool {
			if gm.held == "block" {
				return true
			}
			gm.st.PotatoN++
			of.ID = fmt.Sprintf("order_%d", gm.st.PotatoN)
			gm.order = &of
			gm.orderName = "Заказ: " + of.What
			gm.giveToHands(of.ID)
			gm.offers = nil
			gm.Good(fmt.Sprintf("Заказ «%s» у тебя в руках. Вези к дому №%d (жёлтая точка на карте). У двери — R.", of.What, of.Dest+1))
			return true
		}})
	}
	return out
}

func (gm *Game) tryDeliver() bool {
	o := gm.order
	if o == nil || gm.held != o.ID {
		return false
	}
	door := gm.world.Village[o.Dest]
	if door.Dist2D(V3{gm.px, 0, gm.pz}) > 4 {
		gm.Warn(fmt.Sprintf("Это не тот дом. Заказ — в дом №%d (%d м)", o.Dest+1, int(door.Dist2D(V3{gm.px, 0, gm.pz}))))
		return true
	}
	pay := o.Reward
	tip := 0
	if o.Deadline > 0 {
		tip = 10 + rand.Intn(40)
	}
	gm.st.Money += pay + tip
	delete(gm.st.Items, o.ID)
	gm.held = ""
	gm.order = nil
	gm.snd.Click(4)
	if tip > 0 {
		gm.Good(fmt.Sprintf("Заказ доставлен! +%d марок и %d марок чаевых", pay, tip))
	} else {
		gm.Good(fmt.Sprintf("Доставлено, но с опозданием. +%d марок, без чаевых", pay))
	}
	return true
}

// ===================== говновоз =====================

type SepticJob struct {
	Houses  []int
	Pumping float64
}

func (gm *Game) depotItems() []MenuItem {
	if gm.septic != nil {
		j := gm.septic
		if len(j.Houses) == 0 {
			return []MenuItem{{"Сдать смену и получить деньги", "450 марок", func() bool {
				if !gm.onTruck && gm.truck.Pose().P.Dist2D(gm.world.Depot) > 25 {
					gm.Warn("Сначала пригони говновоз на базу")
					return false
				}
				gm.st.Money += 450
				gm.septic = nil
				gm.Good("Смена сдана: +450 марок. Пахнет деньгами!")
				gm.addDirt(30)
				return true
			}}}
		}
		return []MenuItem{{fmt.Sprintf("Смена идёт: осталось домов — %d", len(j.Houses)), "", nil},
			{"Бросить смену", "", func() bool { gm.septic = nil; gm.Warn("Смена брошена"); return true }}}
	}
	return []MenuItem{{"Взять смену: откачать 3 дома и вернуться", "450 марок", func() bool {
		perm := rand.Perm(len(gm.world.Village))
		gm.septic = &SepticJob{Houses: perm[:3]}
		gm.Good("Смена взята! Садись в говновоз (F) и езжай по жёлтым точкам на карте.")
		return true
	}}}
}

func (gm *Game) septicTick(dt float64) {
	j := gm.septic
	if j == nil || len(j.Houses) == 0 {
		return
	}
	if j.Pumping > 0 {
		j.Pumping -= dt
		gm.truck.V = 0
		if j.Pumping <= 0 {
			j.Houses = j.Houses[1:]
			gm.snd.Click(4)
			if len(j.Houses) == 0 {
				gm.Good("Все дома откачаны! Возвращайся на базу и сдай смену (R у диспетчера)")
			} else {
				gm.Good(fmt.Sprintf("Откачано! Следующий — дом №%d", j.Houses[0]+1))
			}
		}
	}
}

func (gm *Game) trySeptic() bool {
	j := gm.septic
	if j == nil || len(j.Houses) == 0 || !gm.onTruck || j.Pumping > 0 {
		return false
	}
	door := gm.world.Village[j.Houses[0]]
	if gm.truck.Pose().P.Dist2D(door) > 14 {
		gm.Warn(fmt.Sprintf("До дома №%d ещё %d м", j.Houses[0]+1, int(gm.truck.Pose().P.Dist2D(door))))
		return true
	}
	if math.Abs(gm.truck.V) > 0.5 {
		gm.Warn("Остановись для откачки")
		return true
	}
	j.Pumping = 4
	gm.snd.Click(5)
	gm.Msg("Откачиваем... (4 секунды)")
	return true
}

// ===================== свой автосервис: клиенты =====================

var clientNames = []string{"Василий", "Гена", "тётя Валя", "Серёга", "Палыч", "Лёха", "Марина", "дед Егор"}

func makeCustomerCar(rng *rand.Rand) *CarData {
	cd := NewCarData()
	bodies := []string{"sedan", "pickup"}
	cd.Body = bodies[rng.Intn(2)]
	cd.Color = paintColors[rng.Intn(len(paintColors))].C
	for pass := 0; pass < 60; pass++ {
		for _, d := range Parts {
			if !cd.In(d.ID) && len(cd.MissingReq(d.ID)) == 0 {
				cd.Install(d.ID)
				for i := range cd.P[d.ID].Bolts {
					cd.P[d.ID].Bolts[i] = d.Turns()
				}
			}
		}
	}
	cd.Oil, cd.Coolant, cd.Brake, cd.Fuel, cd.Battery = OilCap, CoolantCap, BrakeCap, 10, 0.8
	cd.Mixture, cd.Timing = 2.5, 12
	cd.Customer = true
	cd.Client = clientNames[rng.Intn(len(clientNames))]
	reward := 150
	var issues []string
	// разболтанные детали
	var withBolts []string
	for _, d := range Parts {
		if cd.In(d.ID) && d.Bolts > 0 {
			withBolts = append(withBolts, d.ID)
		}
	}
	for i := 0; i < 3+rng.Intn(4); i++ {
		id := withBolts[rng.Intn(len(withBolts))]
		for b := range cd.P[id].Bolts {
			cd.P[id].Bolts[b] = rng.Intn(4)
		}
	}
	issues = append(issues, "что-то болтается и стучит")
	switch rng.Intn(3) {
	case 1:
		cd.P["radiator"].Cond = 0.2
		reward += 200
		issues = append(issues, "течёт радиатор")
	case 2:
		leaf := []string{"muffler", "air_filter", "wheel_rl", "bumper_f", "battery"}[rng.Intn(5)]
		if len(cd.Dependents(leaf)) == 0 {
			cd.Remove(leaf)
			cd.P[leaf].Missing = true
			reward += 120 + PartByID[leaf].Price
			issues = append(issues, "нет детали: "+PartByID[leaf].Name)
		}
	}
	cd.Reward = reward
	cd.Name = "Машина клиента (" + cd.Client + ")"
	cd.Issue = strings.Join(issues, ", ")
	return cd
}

// customerIssues — что ещё не сделано на машине клиента.
func customerIssues(cd *CarData) []string {
	var out []string
	for _, d := range Parts {
		if d.Optional || (d.ID == "carburetor" && cd.In("injector")) {
			continue
		}
		ps := cd.P[d.ID]
		switch {
		case !ps.In:
			out = append(out, "нет «"+d.Name+"»")
		case !cd.Tight(d.ID):
			out = append(out, "не затянута «"+d.Name+"»")
		case isGlass(d.ID) && ps.Cond < glassCracked:
			out = append(out, "треснуло «"+d.Name+"»")
		case isGlass(d.ID):
			// целое стекло (с царапинами) — не повод для ремонта: его и не снять
		case ps.Cond < 0.8:
			out = append(out, "изношена «"+d.Name+"»")
		}
	}
	return out
}

func (gm *Game) customerCar() (*CarData, int) {
	if gm.st.Customer {
		return &gm.st.CarData, -1
	}
	for i, c := range gm.st.Owned {
		if c.Customer {
			return c, i
		}
	}
	return nil, -2
}

func (gm *Game) clientTick(dt float64) {
	s := gm.st
	if !s.SignUp {
		return
	}
	cd, _ := gm.customerCar()
	if cd != nil {
		if gm.client == nil {
			gm.client = gm.spawnClientNPC(cd)
		}
		return
	}
	gm.client = nil
	gm.clientT -= dt
	if gm.clientT > 0 {
		return
	}
	gm.clientT = 180 + rand.Float64()*180
	rng := rand.New(rand.NewSource(rand.Int63()))
	c := makeCustomerCar(rng)
	sp := gm.freeYardSpot()
	c.CarX, c.CarZ, c.CarH = sp[0], sp[1], sp[2]
	s.Owned = append(s.Owned, c)
	gm.client = gm.spawnClientNPC(c)
	gm.Good(fmt.Sprintf("В автосервис «%s» приехал клиент — %s! Жалоба: %s. Награда %d марок.", s.SignName, c.Client, c.Issue, c.Reward))
}

func (gm *Game) spawnClientNPC(cd *CarData) *NPC {
	p := cd.Pose().ToWorld(V3{-1.6, 0, 0.8})
	lk := lookPlayer
	lk.Shirt = paintColors[rand.Intn(len(paintColors))].C3()
	lk.Sleeve = lk.Shirt
	lk.Hat = rand.Intn(2)
	lk.HatCol = color.RGBA{70, 70, 75, 255}
	return &NPC{Name: cd.Client, X: p.X, Z: p.Z, H: cd.CarH + math.Pi/2, Look: &lk}
}

func (gm *Game) talkClient() {
	s := gm.st
	cd, idx := gm.customerCar()
	if cd == nil {
		return
	}
	issues := customerIssues(cd)
	if len(issues) > 0 {
		if len(issues) > 3 {
			issues = append(issues[:3], fmt.Sprintf("и ещё %d", len(issues)-3))
		}
		gm.Msg(cd.Client + ": «Ну что, готово? Вижу, ещё: " + strings.Join(issues, "; ") + "». Подойди к машине и почини.")
		return
	}
	reward := cd.Reward
	if idx == -1 {
		// клиентская машина — текущий проект: возвращаемся к своей
		for i, c := range s.Owned {
			if !c.Customer {
				gm.swapProject(i)
				break
			}
		}
		for i, c := range s.Owned {
			if c.Customer {
				idx = i
				break
			}
		}
	}
	if idx >= 0 {
		s.Owned = append(s.Owned[:idx], s.Owned[idx+1:]...)
	}
	s.Money += reward
	gm.client = nil
	gm.clientT = 150 + rand.Float64()*150
	gm.snd.Click(4)
	gm.Good(fmt.Sprintf("%s: «Вот это сервис! Спасибо!» — +%d марок. Автосервис «%s» набирает славу.", cd.Client, reward, s.SignName))
}

// ===================== надписи над зданиями =====================

var labelTex = map[string]rl.RenderTexture2D{}

func labelTexture(text string, bg color.RGBA) rl.RenderTexture2D {
	if t, ok := labelTex[text]; ok {
		return t
	}
	size := 40.0
	w := int32(txtW(text, size) + 40)
	h := int32(64)
	t := rl.LoadRenderTexture(w, h)
	rl.BeginTextureMode(t)
	rl.ClearBackground(bg)
	rl.DrawRectangleLines(2, 2, w-4, h-4, color.RGBA{255, 255, 255, 200})
	txtB(text, 20, 10, size, color.RGBA{255, 255, 255, 255})
	rl.EndTextureMode()
	labelTex[text] = t
	return t
}

func (gm *Game) drawLabels(cam rl.Camera3D, camP V3) {
	labels := gm.world.Labels // вывеска автосервиса — настоящая доска над воротами (sign.go)
	for _, l := range labels {
		if l.P.Dist2D(camP) > 160 {
			continue
		}
		t := labelTexture(tr(l.Text), l.Col)
		w := float64(t.Texture.Width) / 64 * 0.8
		src := rl.NewRectangle(0, 0, float32(t.Texture.Width), -float32(t.Texture.Height))
		glDraw(func() { rl.DrawBillboardRec(cam, t.Texture, src, rv(l.P), rl.NewVector2(float32(w), 0.8), rl.White) })
	}
}

// drawJobFixtures — прилавки, компьютер, рамка под вывеску.
func (gm *Game) drawJobFixtures() {
	for _, f := range gm.world.Fixtures {
		hl := gm.target.Kind == TFix && gm.target.ID == f.ID
		k := 1.0
		if hl {
			k = 1.25
		}
		switch f.ID {
		case "cafe", "partsstore", "workshop", "depot", "market_booth", "drag":
			drawBoxMM(f.Min, f.Max, shade(color.RGBA{150, 115, 80, 255}, k))
			drawBoxMM(V3{f.Min.X - 0.05, f.Max.Y, f.Min.Z - 0.05}, V3{f.Max.X + 0.05, f.Max.Y + 0.04, f.Max.Z + 0.05}, shade(color.RGBA{200, 190, 170, 255}, k))
			// продавец за прилавком
			c := f.Min.Add(f.Max).Mul(0.5)
			drawPerson(Pose{P: V3{c.X, 0, f.Max.Z + 0.45}, A: math.Pi}, &lookSeller, 0, poseWalk)
		case "workshop_home":
			// прилавок-верстак и мастер в синем комбинезоне
			drawBoxMM(f.Min, f.Max, shade(color.RGBA{120, 120, 126, 255}, k))
			drawBoxMM(V3{f.Min.X - 0.05, f.Max.Y, f.Min.Z - 0.05}, V3{f.Max.X + 0.05, f.Max.Y + 0.04, f.Max.Z + 0.05}, shade(color.RGBA{150, 112, 72, 255}, k))
			c := f.Min.Add(f.Max).Mul(0.5)
			drawPerson(Pose{P: V3{c.X, 0, f.Max.Z + 0.45}, A: math.Pi}, &lookMechanic, 0, poseWalk)
		case "computer":
			c := f.Min.Add(f.Max).Mul(0.5)
			drawBox(V3{c.X, f.Min.Y + 0.2, c.Z - 0.05}, V3{0.5, 0.32, 0.04}, shade(color.RGBA{30, 30, 35, 255}, k))
			drawBox(V3{c.X, f.Min.Y + 0.2, c.Z - 0.027}, V3{0.44, 0.26, 0.005}, color.RGBA{60, 130, 200, 255})
			drawBox(V3{c.X, f.Min.Y + 0.02, c.Z + 0.12}, V3{0.4, 0.02, 0.13}, color.RGBA{50, 50, 55, 255})
		case "sign":
			gm.drawSignOnWall(f, hl)
		}
	}
}

var lookSeller = Look{
	Skin: color.RGBA{225, 185, 155, 255}, Hair: color.RGBA{60, 45, 35, 255},
	Shirt: color.RGBA{200, 200, 195, 255}, Sleeve: color.RGBA{200, 200, 195, 255},
	Pants: color.RGBA{60, 60, 70, 255}, Shoes: color.RGBA{30, 30, 30, 255}, Apron: true, Height: 0.98,
}

// jobStatus — строка о текущей работе и точка на карте.
func (gm *Game) jobStatus() (string, V3, bool) {
	if o := gm.order; o != nil {
		d := gm.world.Village[o.Dest]
		t := "чаевые сгорели"
		if o.Deadline > 0 {
			t = fmt.Sprintf("осталось %d с", int(o.Deadline))
		}
		return fmt.Sprintf("Доставка: %s → дом №%d, %d м (%s)", o.What, o.Dest+1, int(d.Dist2D(gm.playerPos())), t), d, true
	}
	if j := gm.septic; j != nil {
		if len(j.Houses) == 0 {
			return "Говновоз: вернись на базу и сдай смену", gm.world.Depot, true
		}
		d := gm.world.Village[j.Houses[0]]
		return fmt.Sprintf("Говновоз: откачать дом №%d (%d м), осталось домов: %d", j.Houses[0]+1, int(d.Dist2D(gm.playerPos())), len(j.Houses)), d, true
	}
	if cd, _ := gm.customerCar(); cd != nil {
		return fmt.Sprintf("Автосервис: клиент %s ждёт ремонта (%d марок)", cd.Client, cd.Reward), cd.Pose().P, true
	}
	return "", V3{}, false
}

// capitalRepairPrice — 180 марок за кузов; если изношено или разболтано что-то ещё — дороже.
func capitalRepairPrice(cd *CarData) int {
	price := 0.0
	if math.Max(math.Max(cd.Dent[0], cd.Dent[1]), math.Max(cd.Dent[2], cd.Dent[3])) > 0.01 {
		price += 180 // корпус
	}
	loose := false
	for _, d := range Parts {
		if !cd.In(d.ID) {
			continue
		}
		price += (1 - cd.P[d.ID].Cond) * float64(d.Price) * 0.6
		if !cd.Tight(d.ID) {
			loose = true
		}
	}
	if loose {
		price += 60
	}
	return int(price)
}

// capitalRepairItem — «Капитальный ремонт всего автомобиля» (текущая машина).
func (gm *Game) capitalRepairItem() MenuItem {
	s := gm.st
	capital := capitalRepairPrice(&s.CarData)
	capItem := MenuItem{"Капитальный ремонт всего автомобиля", "ремонт не нужен", nil}
	if capital > 0 {
		capItem = MenuItem{"Капитальный ремонт всего автомобиля (кузов, износ, болты)", fmt.Sprintf("%d марок", capital), func() bool {
			if s.Money < capital {
				gm.Warn("Не хватает денег")
				return false
			}
			s.Money -= capital
			s.Dent = [4]float64{}
			for _, d := range Parts {
				if s.In(d.ID) {
					s.P[d.ID].Cond = 1
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
				}
			}
			gm.broke = false
			gm.Good(fmt.Sprintf("Михалыч: «Капиталка готова! Машина как новая» (-%d марок)", capital))
			return false
		}}
	}
	return capItem
}
