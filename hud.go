package main

import (
	"fmt"
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// Размер окна в логических точках (обновляется каждый кадр — окно можно растягивать).
var ScreenW, ScreenH float64 = 1280, 720

var fontReg, fontBold rl.Font

func loadFonts() {
	var cps []rune
	for r := rune(32); r < 127; r++ {
		cps = append(cps, r)
	}
	for r := rune(0x400); r <= 0x45F; r++ {
		cps = append(cps, r)
	}
	cps = append(cps, '°', '·', '—', '–', '−', '«', '»', '…', '←', '↑', '→', '↓', '№', '×', '⌘')
	fontReg = rl.LoadFontFromMemory(".ttf", goregular.TTF, 64, cps)
	fontBold = rl.LoadFontFromMemory(".ttf", gobold.TTF, 64, cps)
	rl.SetTextureFilter(fontReg.Texture, rl.FilterBilinear)
	rl.SetTextureFilter(fontBold.Texture, rl.FilterBilinear)
}

func txt(s string, x, y, size float64, c color.RGBA) {
	s = tr(s)
	rl.DrawTextEx(fontReg, s, rl.NewVector2(float32(x), float32(y)), float32(size), 0, c)
}
func txtB(s string, x, y, size float64, c color.RGBA) {
	s = tr(s)
	rl.DrawTextEx(fontBold, s, rl.NewVector2(float32(x), float32(y)), float32(size), 0, c)
}
func txtW(s string, size float64) float64 {
	return float64(rl.MeasureTextEx(fontReg, tr(s), float32(size), 0).X)
}
func txtC(s string, cx, y, size float64, c color.RGBA) { txt(s, cx-txtW(s, size)/2, y, size, c) }

func rect(x, y, w, h float64, c color.RGBA) {
	rl.DrawRectangle(int32(x), int32(y), int32(w), int32(h), c)
}

func panelText(lines []string, x, y float64, title color.RGBA) {
	w := 0.0
	for _, l := range lines {
		w = math.Max(w, txtW(l, 17))
	}
	rect(x-8, y-4, w+16, float64(len(lines))*21+8, color.RGBA{10, 10, 14, 200})
	for i, l := range lines {
		c := colInfo
		if i == 0 {
			c = title
		}
		txt(l, x, y+float64(i)*21, 17, c)
	}
}

func (gm *Game) drawHUD() {
	s := gm.st
	defer gm.drawRaceHUD()
	defer func() {
		if gm.sleepFade > 0 {
			rect(0, 0, ScreenW, ScreenH, color.RGBA{0, 0, 0, uint8(clamp(gm.sleepFade/2, 0, 1) * 255)})
		}
		// часы
		if gm.menu == menuNone && !gm.paused {
			rect(ScreenW/2-62, 8, 124, 36, color.RGBA{10, 10, 14, 170})
			txtC(clockText(s.Hour), ScreenW/2, 12, 26, color.RGBA{255, 230, 150, 255})
		}
		drawFPS()
		if wt, wc := gm.weatherText(); wt != "" && gm.menu == menuNone {
			rect(ScreenW/2-90, 48, 180, 26, color.RGBA{10, 10, 14, 170})
			txtC(wt, ScreenW/2, 51, 18, wc)
		}
	}()
	gm.drawWaterHUD()
	gm.drawPoliceHUD()
	if gm.menu == menuNone && !gm.paused {
		gm.drawNetNames()
	}
	defer gm.drawAchPops()
	// сообщения
	y := 12.0
	for _, m := range gm.msgs {
		a := uint8(clamp(m.T, 0, 1) * 255)
		w := txtW(m.Text, 18)
		rect(12, y-2, w+16, 24, color.RGBA{0, 0, 0, uint8(float64(a) * 0.6)})
		txt(m.Text, 20, y, 18, withA(m.Col, a))
		y += 27
	}
	if st, _, ok := gm.jobStatus(); ok && gm.menu == menuNone {
		w := txtW(st, 17)
		rect(ScreenW/2-w/2-10, 8, w+20, 26, color.RGBA{60, 50, 10, 210})
		txtC(st, ScreenW/2, 12, 17, color.RGBA{255, 225, 120, 255})
	}
	if gm.lm != nil {
		gm.drawListMenu()
	}
	switch {
	case gm.menu != menuNone:
		gm.drawMenu()
		if gm.prompt != nil {
			gm.drawPrompt() // название нового мира вводится поверх экрана миров
		}
		return
	case gm.passenger:
		gm.drawPassengerHUD()
	case gm.onTruck:
		gm.drawTruckHUD()
	case gm.inCar:
		gm.drawCarHUD()
	case gm.bike != nil:
		gm.drawBikeHUD()
	case gm.onMoped:
		gm.drawMopedHUD()
	default:
		gm.drawFootHUD()
	}
	gm.drawChat() // поверх приборов, но под магазином, справкой и паузой
	if gm.shop {
		gm.drawShop()
	}
	if gm.help {
		gm.drawHelp()
	}
	if gm.dead {
		gm.drawDeath()
		return
	}
	if gm.paused {
		gm.drawPause()
	}
	if gm.prompt != nil {
		gm.drawPrompt()
	}
	_ = s
}

func (gm *Game) drawFootHUD() {
	s := gm.st
	if gm.bench != nil {
		gm.drawBenchHUD()
		return
	}
	cx, cy := float64(ScreenW)/2, float64(ScreenH)/2
	t := gm.target
	cc := color.RGBA{255, 255, 255, 200}
	if t.Kind != TNone {
		cc = color.RGBA{255, 220, 120, 255}
	}
	rl.DrawCircle(int32(cx), int32(cy), 3, cc)
	rl.DrawCircleLines(int32(cx), int32(cy), 9, withA(cc, 120))

	var lines []string
	switch t.Kind {
	case TBolt:
		d := PartByID[t.ID]
		lines = append(lines, "Болт: "+d.Name, fmt.Sprintf("Затянут на %d из %d", s.P[d.ID].Bolts[t.Bolt], d.Turns()))
		lines = append(lines, "Колесо / ЛКМ — затянуть, ПКМ — открутить")
	case TPart:
		d := PartByID[t.ID]
		if t.ID == "block" && !s.In("block") {
			lines = append(lines, "Двигатель на стенде", "ЛКМ — поднять тельфером и перенести в машину")
			switch {
			case s.P["block"].Bare:
				lines = append(lines, "Блок зачищен — чистый металл")
			case s.Hand == "grinder":
				lines = append(lines, "R — зачистить блок от ржавчины")
			}
			break
		}
		lines = append(lines, d.Name)
		if d.Bolts > 0 {
			n, tot := s.BoltsDone(d.ID)
			lines = append(lines, fmt.Sprintf("Болты затянуты: %d из %d", n, tot))
		}
		if isGlass(d.ID) {
			lines = append(lines, glassStateText(s.P[d.ID].Cond))
		} else if c := s.P[d.ID].Cond; c < 0.995 {
			lines = append(lines, fmt.Sprintf("Состояние: %d%%", int(c*100)))
		}
		if Tools[gm.tool].Size == -1 {
			switch d.ID {
			case "carburetor":
				lines = append(lines, fmt.Sprintf("Винт смеси: %.2f об. (колесо мыши)", s.Mixture))
			case "distributor":
				lines = append(lines, fmt.Sprintf("Угол зажигания: %.1f° (колесо мыши)", s.Timing))
			}
		}
		switch d.ID {
		case "rocker_cover":
			lines = append(lines, fmt.Sprintf("Масло: %.1f / %.0f л", s.Oil, OilCap))
		case "radiator":
			lines = append(lines, fmt.Sprintf("Антифриз: %.1f / %.0f л", s.Coolant, CoolantCap))
		case "master_cyl":
			lines = append(lines, fmt.Sprintf("Тормозная жидкость: %.2f / %.1f л", s.Brake, BrakeCap))
		case "fuel_tank":
			lines = append(lines, fmt.Sprintf("Бензин: %.1f / %.0f л", s.Fuel, FuelCap))
		}
		if d.ID == "hood" && s.AnyBoltTurned("hood") > 0 {
			lines = append(lines, "Зажми ЛКМ и тяни мышь вверх — открыть, вниз — закрыть")
		}
		if d.ID == "block" && s.In("block") {
			lines = append(lines, "ЛКМ — снять двигатель целиком (кардан и прочее отсоединится само)")
		} else if deps := s.Dependents(d.ID); len(deps) > 0 {
			lines = append(lines, "На ней держится: "+names(deps))
		} else if isGlass(d.ID) {
			if gm.held == "" && s.P[d.ID].Cond < glassCracked {
				lines = append(lines, "ЛКМ — вынуть стекло из рамы (руками)")
			}
		} else if gm.held == "" && !isCanister(gm.held) {
			lines = append(lines, "ЛКМ — снять (если болты откручены)")
		}
	case TItem:
		lines = append(lines, itemName(t.ID))
		if isPotato(t.ID) || isCarp(t.ID) {
			lines = append(lines, "Потом R — съесть")
		} else if isRod(t.ID) {
			lines = append(lines, "В руках: ЛКМ — забросить в воду (у затонувших машин клюёт лучше)")
		} else if isBucket(t.ID) && gm.spongeInBucket() {
			lines = append(lines, "В ведре губка: ЛКМ — взять её и мыть машину (зажми ЛКМ по кузову)")
			lines = append(lines, "Ведро без губки можно взять и поставить у машины")
		} else if isBucket(t.ID) {
			lines = append(lines, "Возьми и поставь рядом с машиной: R по ведру с губкой в руках — намочить её")
		} else if isSponge(t.ID) {
			lines = append(lines, "В руках: зажми ЛКМ по своей машине — мыть")
		} else if isGarageSign(t.ID) {
			lines = append(lines, "ЛКМ — взять · с ней в руках R по рамке над воротами — повесить обратно")
		} else if isRope(t.ID) {
			lines = append(lines, "С тросом в руках R по своей машине — прицепить к фаркопу фургона")
		} else if isOrder(t.ID) {
			lines = append(lines, "Отнеси к двери нужного дома и нажми R")
		} else if !isLoose(t.ID) {
			d := PartByID[t.ID]
			where := "кузов"
			if d.View == ViewEngine {
				where = "двигатель"
			}
			lines = append(lines, "Ставится на: "+where)
			if len(d.Req) > 0 {
				lines = append(lines, "Нужно: "+names(d.Req))
			}
			if c := s.P[t.ID].Cond; c < 0.995 {
				lines = append(lines, fmt.Sprintf("Износ: %d%%", 100-int(c*100)))
			}
		} else if t.ID == "can_fuel" {
			lines = append(lines, fmt.Sprintf("В канистре %.1f л", s.Canister))
		}
		lines = append(lines, "ЛКМ — взять")
	case TSlot:
		if t.ID == "block" {
			lines = append(lines, "Моторный отсек", "ЛКМ — опустить двигатель")
		} else {
			lines = append(lines, "Место для: "+PartByID[t.ID].Name, "ЛКМ — установить")
		}
	case TFix:
		lines = fixtureHint(gm, t.ID)
	case TCar:
		lines = carHint(gm, t)
	case TWreck:
		lines = gm.wreckHint(t)
	case TNpc:
		switch t.Bolt {
		case 0:
			lines = []string{"Сосед Петрович", "R — поговорить"}
		case 1:
			lines = []string{"Баба Нюра", "R — поговорить"}
		case 3:
			if cd, _ := gm.customerCar(); cd != nil {
				lines = []string{"Клиент: " + cd.Client, "Жалоба: " + cd.Issue, fmt.Sprintf("R — сдать машину (%d марок)", cd.Reward)}
			}
		default:
			if gm.st.DrunkSold {
				lines = []string{"Пьяница Толик", "R — поговорить"}
			} else {
				lines = []string{"Пьяница Толик", fmt.Sprintf("В руке инжектор. R — поговорить / купить (%d марок)", injectorPrice)}
			}
		}
	case TOpen:
		lines = []string{openNameFor(&gm.st.CarData, t.ID), "Зажми ЛКМ и тяни мышь вверх — открыть, вниз — закрыть"}
	case TStand:
		lines = append(lines, "Стенд", "ЛКМ — поставить двигатель на стенд")
	}
	if len(lines) > 0 {
		panelText(lines, cx+24, cy+18, color.RGBA{255, 220, 130, 255})
	}
	gm.drawNeeds()
	gm.drawCarSandHUD()
	gm.drawWashHUD()
	if gm.held != "" && gm.held != "block" {
		o, d := gm.camRay()
		if _, ok := gm.trunkDrop(o, d, itemSize(gm.held), 1e9); ok {
			txtC("ПКМ — положить в багажник", cx, cy+60, 19, color.RGBA{255, 230, 150, 255})
		}
	}
	if gm.nearStand() && !s.In("block") && gm.held != "block" {
		deg := int(math.Round(math.Mod(gm.st.StandRoll*180/math.Pi+720, 360)))
		txtC(fmt.Sprintf("←/→ — вращать двигатель на стенде (%d°)", deg), cx, ScreenH-155, 18, color.RGBA{255, 230, 150, 255})
	}
	if i := gm.nearBike(); i >= 0 && gm.held == "" && !gm.nearMoped() {
		txtC("F — "+bikeKinds[gm.st.Bikes[i].Kind].Name+": поехать", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if gm.nearMoped() && gm.held == "" {
		txtC("F — сесть на мопед", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isPotato(gm.held) {
		txtC("R — съесть картошку · ПКМ — положить", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isCarp(gm.held) {
		txtC("R — съесть карася (сырым!) · ПКМ — положить", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isSponge(gm.held) && gm.washAim == nil {
		txtC(gm.spongeHint(), cx, ScreenH-130, 19, color.RGBA{190, 230, 255, 255})
	} else if isBucket(gm.held) {
		txtC("ПКМ — поставить ведро (лучше рядом с машиной)", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isGarageSign(gm.held) {
		txtC("Вывеска в руках: R по рамке над воротами — повесить · ПКМ — поставить", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isRod(gm.held) && !gm.swim.On {
		txtC(gm.rodHint(), cx, ScreenH-130, 19, color.RGBA{190, 230, 255, 255})
	} else if gm.busBedAim {
		txtC("R — поспать на заднем сиденье (после 19:00)", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if isSpray(gm.held) {
		msg := fmt.Sprintf("Зажми ЛКМ и води по машине: ниже пояса — низ, выше — верх · краски %d%%", int(gm.sprayLeft(gm.held)*100))
		if gm.sprayT > 0 {
			msg = "Красишь " + gm.sprayZone + " машины… · краски " + fmt.Sprint(int(gm.sprayLeft(gm.held)*100)) + "%"
		}
		txtC(msg, cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	} else if gm.swim.On {
		msg := "Плывёшь · W — вперёд, Ctrl — быстрее, Shift — нырнуть, Пробел — всплыть"
		if gm.swim.Dive > 0.3 {
			msg = "Под водой · Пробел — всплыть"
		}
		txtC(msg, cx, ScreenH-130, 19, color.RGBA{190, 230, 255, 255})
	} else if math.Hypot(gm.px-gm.car.X, gm.pz-gm.car.Z) < 3.2 && gm.held == "" {
		txtC("F — сесть в машину", cx, ScreenH-130, 19, color.RGBA{255, 230, 150, 255})
	}

	// инструменты
	for i, tl := range Tools {
		x := 12 + float64(i)*100
		bg := color.RGBA{40, 40, 44, 210}
		if i == gm.tool && s.Hand == "" {
			bg = color.RGBA{190, 145, 50, 235}
		}
		rect(x, ScreenH-62, 96, 26, bg)
		txt(fmt.Sprintf("%d %s", (i+1)%10, tl.Name), x+6, ScreenH-58, 16, color.RGBA{250, 250, 250, 255})
	}
	held := "Руки свободны"
	if s.Hand == "grinder" {
		held = "В руках: болгарка (" + discName(s.Disc) + ")"
	} else if s.Hand == "marker" {
		held = "В руках: маркер"
	}
	if gm.held != "" {
		held = "В руках: " + itemName(gm.held)
		if gm.held == "block" {
			held = "Двигатель на тельфере"
		}
		held += "   (ПКМ — положить)"
	}
	txt(held, math.Min(1020, ScreenW-txtW(held, 16)-12), ScreenH-58-30*b2f(ScreenW < 1500), 16, color.RGBA{255, 230, 150, 255})
	inst, tight := s.InstalledCount()
	info := fmt.Sprintf("Установлено %d/%d, затянуто %d  ·  Масло %.1f л · Антифриз %.1f л · Тормозная %.2f л · Бензин %.1f л · АКБ %d%% · %d марок  ·  H — справка",
		inst, len(Parts)-1, tight, s.Oil, s.Coolant, s.Brake, s.Fuel, int(s.Battery*100), s.Money)
	rect(0, ScreenH-30, ScreenW, 30, color.RGBA{10, 10, 14, 200})
	txt(info, 12, ScreenH-25, 16, colInfo)
}

func gauge(cx, cy, r, val, max float64, label, value string, redFrom float64) {
	rl.DrawCircle(int32(cx), int32(cy), float32(r+5), color.RGBA{16, 16, 18, 235})
	rl.DrawCircleLines(int32(cx), int32(cy), float32(r+5), color.RGBA{130, 130, 130, 255})
	a0, a1 := math.Pi*0.75, math.Pi*2.25
	for i := 0; i <= 10; i++ {
		f := float64(i) / 10
		a := a0 + (a1-a0)*f
		c := color.RGBA{220, 220, 220, 255}
		if f*max >= redFrom {
			c = color.RGBA{230, 60, 50, 255}
		}
		rl.DrawLineEx(rl.NewVector2(float32(cx+math.Cos(a)*(r-10)), float32(cy+math.Sin(a)*(r-10))),
			rl.NewVector2(float32(cx+math.Cos(a)*r), float32(cy+math.Sin(a)*r)), 2, c)
	}
	a := a0 + (a1-a0)*clamp(val/max, 0, 1.05)
	rl.DrawLineEx(rl.NewVector2(float32(cx), float32(cy)), rl.NewVector2(float32(cx+math.Cos(a)*(r-6)), float32(cy+math.Sin(a)*(r-6))), 3, color.RGBA{255, 120, 40, 255})
	rl.DrawCircle(int32(cx), int32(cy), 5, color.RGBA{200, 200, 200, 255})
	txtC(label, cx, cy+r*0.3, 14, color.RGBA{180, 180, 180, 255})
	txtC(value, cx, cy+r*0.52, 18, color.RGBA{255, 255, 255, 255})
}

func bar(x, y, w, f float64, label string, c color.RGBA) {
	txt(label, x, y, 15, colInfo)
	rect(x, y+18, w, 8, color.RGBA{40, 40, 40, 255})
	rect(x, y+18, w*clamp(f, 0, 1), 8, c)
}

func lamp(x, y float64, on bool, label string, c color.RGBA) {
	cl := color.RGBA{50, 50, 50, 255}
	if on {
		cl = c
	}
	rl.DrawCircle(int32(x), int32(y), 7, cl)
	txt(label, x+13, y-9, 15, colInfo)
}

func (gm *Game) drawCarHUD() {
	c := &gm.car
	s := gm.st
	rect(0, ScreenH-120, ScreenW, 120, color.RGBA{10, 10, 12, 200})
	by := float64(ScreenH) - 60
	gauge(80, by, 50, math.Abs(c.V)*3.6, 160, "км/ч", fmt.Sprint(int(math.Abs(c.V)*3.6)), 999)
	gauge(200, by, 50, c.RPM, 7000, "об/мин", fmt.Sprint(int(c.RPM/10)*10), 6000)
	txtB(gearNames[c.Gear], 268, by-32, 40, color.RGBA{255, 220, 120, 255})
	txt("передача", 262, by+12, 14, colInfo)
	tc := color.RGBA{90, 160, 230, 255}
	if s.Temp > 105 {
		tc = color.RGBA{240, 60, 50, 255}
	}
	bar(340, by-50, 150, (s.Temp-40)/90, fmt.Sprintf("Температура %d°C", int(s.Temp)), tc)
	bar(340, by-18, 150, s.Fuel/FuelCap, fmt.Sprintf("Бензин %.1f л", s.Fuel), color.RGBA{220, 170, 50, 255})
	bar(340, by+14, 150, s.Battery, fmt.Sprintf("АКБ %.1f В", 10.5+2.2*s.Battery), color.RGBA{120, 200, 120, 255})
	if s.In("nitro") {
		nc := color.RGBA{60, 140, 255, 255}
		if c.NitroOn {
			nc = color.RGBA{150, 220, 255, 255}
		}
		bar(340, by+46, 150, s.Nitro, fmt.Sprintf("Нитро %d%% · X", int(s.Nitro*100)), nc)
	}
	lamp(530, by-42, c.Ignition && s.Oil < 1.2, "Давление масла", color.RGBA{230, 50, 40, 255})
	lamp(530, by-18, c.Ignition && !(c.Running && s.In("alternator") && s.In("fan_belt")), "Зарядка АКБ", color.RGBA{230, 50, 40, 255})
	lamp(530, by+6, c.Choke, "Подсос", color.RGBA{240, 190, 50, 255})
	lamp(530, by+30, c.Handbrake, "Ручник", color.RGBA{230, 50, 40, 255})
	lamp(700, by-42, c.Ignition, "Зажигание", color.RGBA{90, 200, 90, 255})
	lamp(700, by-18, c.Clutch > 0.5, "Сцепление выжато", color.RGBA{90, 160, 230, 255})
	lamp(700, by+6, !c.onRoad, "Бездорожье", color.RGBA{200, 140, 60, 255})
	lamp(700, by+30, c.scrape, "Нет колеса!", color.RGBA{230, 50, 40, 255})
	state := "Двигатель заглушен"
	switch {
	case c.Running:
		state = "Двигатель работает"
	case c.Cranking:
		state = "Стартер крутит..."
	}
	txt(state, 900, by-48, 18, color.RGBA{255, 230, 150, 255})
	txt(fmt.Sprintf("Деньги: %d марок", s.Money), 900, by-22, 17, colInfo)
	hc := color.RGBA{180, 180, 180, 255}
	txt("W/S газ/тормоз · A/D руль · Shift сцепление · ↑/↓ передачи", 900, by+2, 14, hc)
	txt("I зажигание · N стартер · V подсос · Пробел ручник", 900, by+19, 14, hc)
	txt("C камера · F выйти · Y эвакуатор · ←/→ сдвинуться · H справка", 900, by+36, 14, hc)
	if !gm.thirdPerson {
		cx, cy := ScreenW/2, ScreenH/2
		rl.DrawCircle(int32(cx), int32(cy), 3, color.RGBA{255, 255, 255, 170})
		if gm.carTarget != "" {
			panelText([]string{openNameFor(&gm.st.CarData, gm.carTarget), "Зажми ЛКМ и тяни мышь вверх — открыть, вниз — закрыть"}, cx+24, cy+18, color.RGBA{255, 220, 130, 255})
		}
	}
	if c.Pose().P.Dist2D(gm.world.StationSpot) < 14 {
		txtC("G — заправить бак и канистру (2 марок/л) · B — запчасти · M — мойка · J — подработать", ScreenW/2, ScreenH-150, 19, color.RGBA{255, 230, 150, 255})
	}
	gm.drawMinimapAt(gm.car.X, gm.car.Z)
}

func (gm *Game) drawMinimapAt(px, pz float64) {
	w := gm.world
	size := 200.0
	x0, y0 := float64(ScreenW)-size-12, 12.0
	rect(x0, y0, size, size, color.RGBA{56, 74, 46, 225})
	const span = 2600.0 // метров по ширине карты
	k := size / span
	m := func(x, z float64) rl.Vector2 {
		return rl.NewVector2(float32(x0+size/2+(x-px)*k), float32(y0+size/2+(z-pz)*k))
	}
	in := func(v rl.Vector2) bool {
		return float64(v.X) >= x0 && float64(v.X) <= x0+size && float64(v.Y) >= y0 && float64(v.Y) <= y0+size
	}
	rl.BeginScissorMode(int32(x0), int32(y0), int32(size), int32(size))
	for _, bm := range w.Biomes {
		c := m(bm.C.X, bm.C.Z)
		rl.DrawCircleV(c, float32(bm.R*k), withA(bm.Ground, 200))
		if bm.Kind == BiomeBeach {
			rl.DrawCircleV(m(bm.Sea.X, bm.Sea.Z), float32(bm.R*0.75*k), color.RGBA{40, 110, 170, 230})
		}
	}
	for _, r := range w.Rivers {
		for j := 0; j+1 < len(r.Pts); j++ {
			rl.DrawLineEx(m(r.Pts[j][0], r.Pts[j][1]), m(r.Pts[j+1][0], r.Pts[j+1][1]), float32(math.Max(3, 2*r.HW*k)), color.RGBA{60, 120, 190, 255})
		}
	}
	drawCanyonsOnMap(w, m, k)
	for _, s := range w.Streets {
		rl.DrawLineEx(m(s[0][0], s[0][1]), m(s[1][0], s[1][1]), 1.5, color.RGBA{150, 150, 150, 255})
	}
	n := len(w.Road)
	for i := 0; i < n; i += 3 {
		a, b := w.Road[i], w.Road[(i+3)%n]
		rl.DrawLineEx(m(a[0], a[1]), m(b[0], b[1]), 2, color.RGBA{170, 170, 170, 255})
	}
	for _, h := range w.Highways {
		rl.DrawLineEx(m(h[0][0], h[0][1]), m(h[1][0], h[1][1]), 2, color.RGBA{170, 170, 170, 255})
	}
	for _, j := range w.Junkyards {
		rl.DrawRectangleV(rl.NewVector2(m(j.C.X, j.C.Z).X-3, m(j.C.X, j.C.Z).Y-3), rl.NewVector2(6, 6), color.RGBA{150, 90, 50, 255})
	}
	rl.DrawCircleV(m(w.G.X, w.G.Z), 4, color.RGBA{230, 200, 90, 255})
	rl.DrawCircleV(m(w.StationC.X, w.StationC.Z), 4, color.RGBA{230, 80, 60, 255})
	rl.DrawCircleV(m(w.MarketC.X, w.MarketC.Z), 4, color.RGBA{90, 160, 230, 255})
	if w.HomeShop != (V3{}) {
		rl.DrawCircleV(m(w.HomeShop.X, w.HomeShop.Z), 3, color.RGBA{90, 200, 110, 255}) // мастерская у дома
	}
	if w.DragDir.X != 0 {
		rl.DrawCircleV(m(w.DragA.X+200, w.DragA.Z), 3, color.RGBA{255, 120, 40, 255})
	}
	if _, p, ok := gm.jobStatus(); ok {
		rl.DrawCircleV(m(p.X, p.Z), 5, color.RGBA{255, 220, 40, 255})
	}
	if w.PoliceSpot != ([3]float64{}) {
		rl.DrawRectangleV(rl.NewVector2(m(w.PoliceC.X, w.PoliceC.Z).X-3, m(w.PoliceC.X, w.PoliceC.Z).Y-3), rl.NewVector2(6, 6), color.RGBA{40, 80, 200, 255})
	}
	// полиция: в погоне — мигает красным и синим
	for _, c := range gm.cops {
		col := color.RGBA{60, 100, 230, 255}
		if c.Mode == copChase && math.Sin(flagTime*12) > 0 {
			col = color.RGBA{230, 50, 50, 255}
		}
		rl.DrawCircleV(m(c.X, c.Z), 3, col)
	}
	rl.DrawCircleV(m(px, pz), 4, color.RGBA{255, 255, 255, 255})
	rl.EndScissorMode()
	_ = in
	txt("гараж · заправка · рынок · свалки", x0+4, y0+size+4, 13, color.RGBA{200, 200, 200, 255})
}

func (gm *Game) drawShop() {
	ox := ScreenW/2 - 640
	rect(ScreenW/2-360, 100, 720, 500, color.RGBA{15, 15, 20, 240})
	rl.DrawRectangleLines(int32(ScreenW/2-360), 100, 720, 500, color.RGBA{200, 180, 100, 255})
	txtB("Магазин запчастей", ox+300, 112, 24, color.RGBA{240, 210, 120, 255})
	txt(fmt.Sprintf("Деньги: %d марок · ↑/↓ — выбор · Enter — купить новую взамен изношенной · B — закрыть", gm.st.Money), ox+300, 145, 15, colInfo)
	list := gm.shopList()
	if len(list) == 1 {
		txt("Все детали в порядке — менять нечего.", ox+300, 211, 15, color.RGBA{160, 160, 160, 255})
	}
	for i, id := range list {
		if id == "food" {
			y := 180 + float64(i)*26
			if i == gm.shopSel {
				rect(ox+296, y-2, 690, 24, color.RGBA{255, 255, 255, 30})
			}
			txt(fmt.Sprintf("Продукты в холодильник (+%d порций, сейчас %d)", FoodPortion, gm.st.Food), ox+306, y, 17, colInfo)
			txt(fmt.Sprintf("%d марок", FoodPrice), ox+920, y, 17, color.RGBA{240, 210, 120, 255})
			continue
		}
		d := PartByID[id]
		y := 180 + float64(i)*26
		if i == gm.shopSel {
			rect(ox+296, y-2, 690, 24, color.RGBA{255, 255, 255, 30})
		}
		st := ""
		if gm.st.In(id) {
			st = " (стоит в машине)"
		}
		txt(fmt.Sprintf("%s — износ %d%%%s", d.Name, 100-int(gm.st.P[id].Cond*100), st), ox+306, y, 17, colInfo)
		txt(fmt.Sprintf("%d марок", d.Price), ox+920, y, 17, color.RGBA{240, 210, 120, 255})
	}
}

var helpLines = []string{
	"ГАРАЖНЫЙ СЕЗОН — сборка «Усатсумы»",
	"",
	"ПЕШКОМ: WASD — ходить, мышь/тачпад — смотреть, Shift — присесть, Ctrl — бег, Пробел — прыжок.",
	"ЛКМ по детали на полке/полу — взять. Наведи на подсвеченное место и ЛКМ — установить. ПКМ — положить куда смотришь.",
	"ЛКМ по установленной детали — снять (сначала открути все её болты и сними то, что на ней держится).",
	"Болты появляются сами вместе с деталью. Наведи прицел: прокрутка вверх / клик — затянуть, вниз / правый клик — открутить. Подходит любой инструмент.",
	"Незатянутые детали отваливаются на ходу и остаются лежать на дороге! Отвёртка (0) нужна для настройки карбюратора и трамблёра.",
	"",
	"ДВИГАТЕЛЬ (на красном стенде): коленвал → 4 поршня → поддон, фильтр (руками) → прокладка ГБЦ → ГБЦ → распредвал",
	"  → цепь ГРМ → крышка ГРМ → клапанная крышка; свечи (свечной ключ), трамблёр, провода; впуск → карбюратор → фильтр;",
	"  выпускной коллектор; помпа → шкив; шкив коленвала; генератор → ремень; бензонасос; маховик → диск → корзина → КПП → стартер.",
	"Стрелки ←/→ у стенда — вращать двигатель (переверни, чтобы поставить поддон). ЛКМ по блоку — двигатель повиснет на тельфере. Наведи на моторный отсек машины, ЛКМ, затяни 4 опоры.",
	"КУЗОВ: стойки → рейка → руль; задний мост → амортизаторы; диски → суппорты, барабаны; ГТЦ → тормозные трубки;",
	"  колёса; кардан; приёмная труба → глушитель; радиатор → патрубки; бак → топливный шланг; АКБ → проводка; сиденье.",
	"КАПОТ, БАГАЖНИК, ДВЕРИ: наведи прицел, зажми ЛКМ и тяни мышь вверх — откроется, вниз — закроется. Дверь — и изнутри.",
	"БАГАЖНИК: открой его и ПКМ, глядя внутрь, — положить что угодно, поедет с машиной. В машине ←/→ — сдвинуться на сиденье.",
	"ЖИДКОСТИ: возьми канистру и держи ЛКМ — масло в клапанную крышку, антифриз в радиатор, тормозную в ГТЦ, бензин в бак.",
	"ДОМ (справа от гаража): R у холодильника — поесть, у туалета — справить нужду, в душе — помыться. Туалет и душ сохраняют игру.",
	"  Продукты для холодильника продаются на заправке (B). Голод, нужда и грязь — справа вверху.",
	"НАСТРОЙКА: «Отвёртка» + колесо мыши по карбюратору (смесь, обычно 2–3 оборота) и трамблёру (угол, обычно 10–14°).",
	"",
	"В МАШИНЕ: F — сесть/выйти, I — зажигание, держать N — стартер, V — подсос на холодную, W/S — газ/тормоз, A/D — руль,",
	"  Shift — сцепление, ↑/↓ — передачи (только с выжатым сцеплением), Пробел — ручник (вкл/выкл), C — камера, Y — эвакуатор (40 марок).",
	"  На заправке: G — заправиться, B — магазин (еда, недостающие и новые детали), M — помыть машину, J — подработать. Губка и ведро — в гараже: помыть самому.",
	"СОСЕДИ: гараж Петровича и домик бабы Нюры слева от твоего гаража. Картошку с пола можно съесть (R). Мопед — у дома, F.",
	"АВТОРЫНОК (синяя точка на карте): R — купить развалюху, её привезут во двор; свою машину чинишь сразу — просто подойди к ней.",
	"ЗАРАБОТОК: кафе «Пончик» (доставка), ассенизация (говновоз, F — сесть), автозапчасти (продать деталь), рынок (продать машину),",
	"  компьютер дома (удалённая работа), вывеска у гаража — свой автосервис (R — повесить или аккуратно снять). Мастерская у рынка: ремонт, рихтовка, покраска.",
	"БУКСИРОВКА: у каждой машины фаркоп и трос в багажнике. Открой багажник, возьми трос, наведись на другую машину, R — прицепить к фаркопу той, с которой работаешь. Подгони её задом (до 9 м).",
	"БРОШЕННЫЕ МАШИНЫ: изредка стоят у дорог. R — забрать себе бесплатно, потом тащи на тросе.",
	"СВОИ МАШИНЫ: подошёл к любой своей машине и посмотрел на неё — сразу чинишь её, ничего нажимать не надо.",
	"ГОНКИ: драг-полоса в пустыне (внутри кольца трассы). R у судьи — драг 402 м или уличная гонка, ставка ×2.",
	"ТЮНИНГ: турбина, нагнетатель и обвесы (антикрыло, губа, пороги, диффузор) — в «Автозапчастях».",
	"ПОКРАСКА: баллончики в «Автозапчастях». Зажми ЛКМ на машине: ниже пояса — низ, выше — верх. Есть металлики.",
	"ТРАНСПОРТ: у дома велосипед, самокат, скейтборд и трицикл. F — сесть, W — ехать, F — слезть.",
	"ВРЕМЯ СУТОК: часы вверху экрана, сутки — 24 минуты. Кровать в доме: R после 19:00 — спать до 07:00 (игра сохранится).",
	"ФИЗИКА: трамплины в пустыне и бугры на дороге — машина летает. Мощный разгон и плохая аэродинамика поднимают передок.",
	"ДРАГ-ТЮНИНГ: драгслики (сцепление на асфальте), вилибар из рамы и двух колёсиков (не даёт встать на дыбы), антикрыло.",
	"МИР: от кольцевой дороги шоссе ведут в джунгли, лес, на пляж, в саванну, на болото, в горы и в Россию (снег по крышу — только по дороге).",
	"СВАЛКИ (коричневые квадраты на карте): брошенные машины и микроавтобусы — R, забрать бесплатно. В микроавтобусе R на заднем сиденье — поспать.",
	"АВТОМАСТЕРСКАЯ У ДОМА (к востоку от дома, зелёная точка на карте): R у прилавка — ремонт, рихтовка, покраска, настройка, как у рынка.",
	"ПОЛИЦИЯ (синие точки на карте): превышение скорости или ДТП у неё на глазах — погоня. Встань рядом на 2 с — штраф, уйди дальше 260 м — оторвался.",
	"ВОДА: в реку и море можно заехать — машина плывёт, набирает воду и тонет. F — выбраться и плыть к берегу, Y — эвакуатор с водолазом (150 марок).",
	"ПЛАВАНИЕ: в реку и море можно зайти пешком. Глубже 1,25 м — плывёшь: Ctrl — быстрее, Shift — нырнуть, Пробел — всплыть. Под водой ~20 с воздуха (зимой 10). Течение сносит, купание смывает грязь.",
	"НА ДНЕ РЕК лежат машины: сверху — тёмный силуэт и пузыри, над свежей — пятно масла. Нырни к ней, R — водолаз с краном поднимет (250–350 марок).",
	"ДВЕРИ: R по воротам гаража или по кнопке у ворот — поднять/опустить, R по двери дома — открыть/закрыть. Закрытые — не пройти и не проехать.",
	"КОМПЬЮТЕР: программа на заказ (тему и цену выбирает игра), новости, достижения, взятка разработчику Mike228 — 10% денег, и машина как новая.",
	"ИНСТРУМЕНТЫ — на полке над верстаком у ворот: ключи, отвёртка, свечной ключ, болгарка, маркер (R — взять/положить), круги к болгарке: отрезной и лепестковый.",
	"ТИСКИ на верстаке: деталь в руках — R, зажать; болгарка с лепестковым кругом снимает ржавчину и краску до металла. Лист (R по стопке у стены): маркером рисуешь контур, болгаркой вырезаешь свою деталь.",
	"ЗАЧИСТКА КУЗОВА: болгарка с лепестковым кругом, ЛКМ по своей машине — ржавчина сходит до металла. Зачисти все стороны и покрась — ржавчины нет. Бампер заслоняет панель — сними.",
	"СЕТЕВАЯ ИГРА: пауза → «Серверы» — «Создать сервер», придумай название, и сервер сам появится в списке у друга в той же сети Wi-Fi. Друг выбирает его и жмёт «Подключиться к серверу». Друг ходит пешком и чинит вместе с тобой, а у твоей машины F — садится пассажиром. T — чат.",
	"ПОГОДА — по настоящему месяцу (температура под часами): зимой мороз и метели, весной паводки, летом жара. В снегу колеи и скользко, машина на улице в инее (печка или гараж отогреют).",
	"  За забором рынка пьяница Толик продаёт инжектор: ставится вместо карбюратора, настройка не нужна, мотор мощнее. ЛКМ с пустыми руками — удар.",
	"",
	"Esc — пауза и меню (сохранить / выйти), Cmd+Q — сохранить и выйти. Автосохранение раз в минуту. Новый мир — пауза → «Миры».   H/Esc — закрыть",
}

func (gm *Game) drawHelp() {
	rect(30, 20, ScreenW-60, ScreenH-40, color.RGBA{10, 12, 16, 240})
	rl.DrawRectangleLines(30, 20, int32(ScreenW-60), int32(ScreenH-40), color.RGBA{200, 180, 100, 255})
	y := 36.0
	// строк много: в маленьком окне шаг и шрифт ужимаются, чтобы влезло всё (раньше низ обрезался)
	step := math.Min(19, (ScreenH-40-36-34-14)/float64(len(helpLines)-1))
	size := clamp(step*0.76, 10.5, 14)
	for i, l := range helpLines {
		if i == 0 {
			txtB(l, 50, y, 24, color.RGBA{240, 210, 120, 255})
			y += 34
			continue
		}
		txt(l, 50, y, size, colInfo)
		y += step
	}
}

func (gm *Game) drawPause() {
	if gm.help {
		return
	}
	rect(0, 0, ScreenW, ScreenH, color.RGBA{0, 0, 0, 170})
	txtC("ПАУЗА", ScreenW/2, ScreenH/2-250, 48, color.RGBA{240, 210, 120, 255})
	if ScreenW > 1100 {
		drawLogo(ScreenW/2-390, ScreenH/2-40, 85)
	}
	m := rl.GetMousePosition()
	for i, label := range pauseButtons {
		if i == len(pauseButtons)-1 {
			label = langButton()
		}
		if i == len(pauseButtons)-2 {
			label = gm.volumeButton()
		}
		raw := false
		if label == "Миры" {
			// название мира — как есть, без перевода (worlds.go)
			label, raw = tr("Миры · сейчас «")+shortName(gm.myWorldName(), 16)+"»", true
		}
		x, y, w, h := pauseButtonRect(i)
		bg := color.RGBA{45, 45, 50, 240}
		if float64(m.X) >= x && float64(m.X) <= x+w && float64(m.Y) >= y && float64(m.Y) <= y+h {
			bg = color.RGBA{190, 145, 50, 250}
		}
		rect(x, y, w, h, bg)
		rl.DrawRectangleLines(int32(x), int32(y), int32(w), int32(h), color.RGBA{200, 180, 100, 255})
		if raw {
			txtRawC(label, x+w/2, y+9, 21, color.RGBA{250, 250, 250, 255})
		} else {
			txtC(label, x+w/2, y+9, 21, color.RGBA{250, 250, 250, 255})
		}
	}
	_, ly, _, lh := pauseButtonRect(len(pauseButtons) - 1)
	txtC("Esc — вернуться в игру · Cmd+Q — сохранить и выйти в любой момент", ScreenW/2, ly+lh+12, 17, colInfo)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// drawFPS — кадры в секунду рядом с часами: зелёный — плавно, жёлтый — терпимо, красный — лагает.
func drawFPS() {
	fps := rl.GetFPS()
	col := color.RGBA{120, 220, 120, 255}
	switch {
	case fps < 30:
		col = color.RGBA{255, 100, 90, 255}
	case fps < 50:
		col = color.RGBA{255, 210, 90, 255}
	}
	x := ScreenW/2 + 70
	rect(x, 8, 92, 36, color.RGBA{10, 10, 14, 170})
	txtC(fmt.Sprintf("%d FPS", fps), x+46, 15, 20, col)
}
