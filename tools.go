package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Инструменты на полке над верстаком в гараже: перфорированная панель с ключами, отвёрткой
// и свечным ключом на крючках, полочка с болгаркой и маркером, два круга для болгарки
// (отрезной и лепестковый — для зачистки), стопка стальных листов у стены и тиски на краю
// верстака. Болгарку и маркер берут с полки (R) — это отдельные инструменты в руках, а не
// кнопка на панели. Ключи тоже можно снять с крючка (или по-прежнему выбрать цифрой).

var (
	rackPanelC = color.RGBA{150, 112, 72, 255} // оргалит
	grinderCol = color.RGBA{52, 58, 64, 255}   // графитовый корпус
	grinderAcc = color.RGBA{226, 112, 32, 255} // оранжевые вставки
	viseBlue   = color.RGBA{52, 78, 112, 255}  // крашеный чугун тисков
	sheetCol   = color.RGBA{150, 154, 158, 255}
	markerBody = color.RGBA{236, 236, 232, 255}
)

// места на полке (относительно гаража G)
const (
	rackX0, rackX1 = 1.15, 3.30
	rackY0, rackY1 = 1.05, 1.95
	rackZ          = -5.485 // лицевая сторона панели (стена — -5.5)
)

// wrenchSlot — где на панели висит инструмент с панели (индекс в Tools, с 1).
func wrenchSlot(i int) V3 {
	switch {
	case i <= 7:
		return V3{1.28 + float64(i-1)*0.075, 1.64, rackZ + 0.012}
	case i == 8:
		return V3{1.86, 1.62, rackZ + 0.03}
	}
	return V3{1.99, 1.62, rackZ + 0.02}
}

var (
	grinderSpot  = V3{2.40, 1.185, -5.37} // болгарка лежит на полочке
	markerSpot   = V3{2.72, 1.14, -5.36}  // стакан с маркером
	discCutSpot  = V3{2.98, 1.66, rackZ + 0.012}
	discFlapSpot = V3{3.17, 1.66, rackZ + 0.012}
	viseO        = V3{3.10, 0.90, -4.95} // основание тисков на правом краю верстака
)

// buildToolRack — крючки, полка, листы и тиски (фикстуры для R).
func (w *World) buildToolRack() {
	G := w.G
	at := func(v V3) V3 { return V3{G.X + v.X, v.Y, G.Z + v.Z} }
	fix := func(id, name string, min, max V3) {
		w.Fixtures = append(w.Fixtures, Fixture{id, name, at(min), at(max)})
	}
	for i := 1; i < len(Tools); i++ {
		p := wrenchSlot(i)
		fix(fmt.Sprintf("rack_tool_%d", i), Tools[i].Name, V3{p.X - 0.032, p.Y - 0.16, rackZ}, V3{p.X + 0.032, p.Y + 0.14, rackZ + 0.07})
	}
	fix("rack_grinder", "Болгарка", V3{2.16, 1.14, -5.48}, V3{2.64, 1.26, -5.25})
	fix("rack_marker", "Маркер", V3{2.66, 1.14, -5.42}, V3{2.78, 1.32, -5.30})
	fix("rack_disc_cut", "Отрезной круг", V3{2.91, 1.59, rackZ}, V3{3.05, 1.73, rackZ + 0.05})
	fix("rack_disc_flap", "Лепестковый круг", V3{3.10, 1.59, rackZ}, V3{3.24, 1.73, rackZ + 0.05})
	fix("sheets", "Стальные листы", V3{3.50, 0, -5.48}, V3{4.30, 0.64, -5.28})
	// полочка под болгарку — на неё можно класть вещи
	w.Boxes = append(w.Boxes, box(at(V3{2.10, 1.11, -5.49}), at(V3{2.82, 1.135, -5.25}), color.RGBA{}, false, true))
}

// ---------- взаимодействие ----------

func handName(h string) string {
	switch h {
	case "grinder":
		return "Болгарка"
	case "marker":
		return "Маркер"
	}
	return ""
}

func discName(d int) string {
	if d == 1 {
		return "лепестковый круг"
	}
	return "отрезной круг"
}

// isToolFixture — фикстура полки с инструментами или тисков.
func isToolFixture(id string) bool {
	return strings.HasPrefix(id, "rack_") || id == "sheets" || id == "vise"
}

// putHandBack — положить инструмент из рук на полку.
func (gm *Game) putHandBack(quiet bool) {
	s := gm.st
	if s.Hand == "" {
		return
	}
	if !quiet {
		gm.Msg("«" + handName(s.Hand) + "» — на полку")
	}
	s.Hand = ""
	gm.snd.Click(2)
}

// useToolFixture — R по полке, листам или тискам.
func (gm *Game) useToolFixture(id string) {
	s := gm.st
	switch {
	case strings.HasPrefix(id, "rack_tool_"):
		var i int
		fmt.Sscanf(id, "rack_tool_%d", &i)
		if i <= 0 || i >= len(Tools) {
			return
		}
		gm.putHandBack(true)
		gm.tool = i
		gm.snd.Click(2)
		gm.Msg("В руке: " + Tools[i].Name + " (ключи можно брать и цифрами 1–0)")
	case id == "rack_grinder" || id == "rack_marker":
		want := "grinder"
		if id == "rack_marker" {
			want = "marker"
		}
		if s.Hand == want {
			gm.putHandBack(false)
			return
		}
		if gm.held != "" {
			gm.Warn("Руки заняты — сначала положи «" + itemName(gm.held) + "» (ПКМ)")
			return
		}
		gm.putHandBack(true)
		s.Hand = want
		gm.tool = 0
		gm.snd.Click(2)
		if want == "grinder" {
			gm.Msg("Болгарка в руках (на ней " + discName(s.Disc) + "). Круги меняются на полке (R по кругу). У тисков — R, чтобы работать")
		} else {
			gm.Msg("Маркер в руках. Зажми лист в тисках и нарисуй контур детали: R по тискам")
		}
	case id == "rack_disc_cut" || id == "rack_disc_flap":
		want := 0
		if id == "rack_disc_flap" {
			want = 1
		}
		if s.Hand != "grinder" {
			gm.Warn("Сначала возьми болгарку с полки — потом сменишь круг")
			return
		}
		if s.Disc == want {
			gm.Msg("На болгарке уже " + discName(want))
			return
		}
		s.Disc = want
		gm.snd.Click(4)
		if want == 1 {
			gm.Good("Поставил лепестковый круг: снимает краску и ржавчину до чистого металла")
		} else {
			gm.Good("Поставил отрезной круг: режет лист по контуру")
		}
	case id == "sheets":
		if s.Vise != "" {
			gm.Warn("Тиски заняты: там «" + viseName(s.Vise) + "». Сначала освободи их (R по тискам)")
			return
		}
		gm.openMenu("Что вырезать из листа?", "Лист зажмут в тисках. Потом маркером рисуешь контур, болгаркой с отрезным кругом вырезаешь", gm.fabKindItems)
	case id == "vise":
		gm.useVise()
	}
}

// useVise — R по тискам: зажать деталь из рук, забрать деталь, начать работу инструментом.
func (gm *Game) useVise() {
	s := gm.st
	switch {
	case gm.held != "" && gm.held != "block" && !isLoose(gm.held):
		if s.Vise != "" {
			gm.Warn("Тиски заняты: там «" + viseName(s.Vise) + "»")
			return
		}
		s.Vise = gm.held
		gm.held = ""
		gm.snd.Click(4)
		gm.Good("«" + PartByID[s.Vise].Name + "» зажата в тисках. Возьми болгарку с лепестковым кругом и R по тискам — зачистка")
	case gm.held != "":
		gm.Warn("Это в тиски не зажать")
	case s.Vise == "":
		gm.Msg("Тиски пустые: зажми деталь (возьми её в руки и R) или лист (R по стопке листов у стены)")
	case s.Hand != "":
		gm.startBench()
	case s.Vise == "sheet":
		if s.Fab != nil && len(s.Fab.Outline) > 0 {
			gm.Warn("На листе уже нарисован контур — вырежи его болгаркой (или сотри маркером: ПКМ у тисков)")
			return
		}
		s.Vise, s.Fab = "", nil
		gm.snd.Click(2)
		gm.Msg("Лист вернул в стопку")
	default:
		id := s.Vise
		s.Vise = ""
		gm.held = id
		gm.snd.Click(2)
		gm.Msg("«" + PartByID[id].Name + "» снята с тисков — в руках")
	}
}

func viseName(id string) string {
	if id == "sheet" {
		return "стальной лист"
	}
	if d := PartByID[id]; d != nil {
		return d.Name
	}
	return id
}

// toolHint — подсказка при наведении на полку, листы или тиски.
func toolHint(gm *Game, id string) []string {
	s := gm.st
	switch {
	case strings.HasPrefix(id, "rack_tool_"):
		var i int
		fmt.Sscanf(id, "rack_tool_%d", &i)
		if i <= 0 || i >= len(Tools) {
			return nil
		}
		return []string{Tools[i].Name, "R — взять в руку"}
	case id == "rack_grinder":
		if s.Hand == "grinder" {
			return []string{"Полка для болгарки", "R — положить болгарку"}
		}
		return []string{"Болгарка (" + discName(s.Disc) + ")", "R — взять"}
	case id == "rack_marker":
		if s.Hand == "marker" {
			return []string{"Стакан для маркера", "R — положить маркер"}
		}
		return []string{"Маркер", "R — взять"}
	case id == "rack_disc_cut", id == "rack_disc_flap":
		d := 0
		if id == "rack_disc_flap" {
			d = 1
		}
		name := "Отрезной круг — режет металл"
		if d == 1 {
			name = "Лепестковый круг — снимает краску и ржавчину"
		}
		if s.Hand == "grinder" && s.Disc != d {
			return []string{name, "R — поставить на болгарку"}
		}
		return []string{name, "Возьми болгарку — тогда R поставит круг"}
	case id == "sheets":
		return []string{"Стальные листы 1 мм", "R — зажать лист в тисках и выбрать деталь"}
	case id == "vise":
		return viseHint(gm)
	}
	return nil
}

func viseHint(gm *Game) []string {
	s := gm.st
	if gm.held != "" && gm.held != "block" && !isLoose(gm.held) {
		return []string{"Тиски", "R — зажать «" + itemName(gm.held) + "»"}
	}
	if s.Vise == "" {
		return []string{"Тиски (пустые)", "Деталь в руках — R, зажать · лист — R по стопке у стены"}
	}
	lines := []string{"Тиски: " + viseName(s.Vise)}
	switch {
	case s.Hand == "grinder" && s.Vise == "sheet":
		lines = append(lines, "R — резать лист болгаркой")
	case s.Hand == "grinder":
		lines = append(lines, "R — зачищать деталь болгаркой")
	case s.Hand == "marker" && s.Vise == "sheet":
		lines = append(lines, "R — рисовать контур маркером")
	case s.Hand == "marker":
		lines = append(lines, "Маркером по детали рисовать незачем")
	case s.Vise == "sheet":
		lines = append(lines, "Возьми маркер или болгарку с полки · R — вернуть лист")
	default:
		lines = append(lines, "R — забрать в руки · болгарка с лепестковым кругом — зачистка")
	}
	return lines
}

// ---------- модели ----------

// drawGrinderModel — болгарка в своих координатах: корпус вдоль +z (сзади z=0), редуктор спереди,
// круг под ним (плоскость x-z), боковая ручка влево (−x). spin — угол круга, рад.
func drawGrinderModel(disc int, spin float64, wear float64) {
	drawMesh("grinder_body", func() {
		withMat(matPlastic, 0.1, func() {
			// корпус мотора: чуть сужается к хвосту, талия под хват
			lathe(V3{}, 'z', [][2]float64{{0, -0.012}, {0.022, -0.012}, {0.03, 0.0}, {0.033, 0.03}, {0.031, 0.09}, {0.034, 0.15}, {0.036, 0.19}, {0.03, 0.205}, {0, 0.205}}, 20, grinderCol)
		})
		withMat(matRubber, 0.1, func() {
			// резиновая накладка хвата и хвостик кабеля
			lathe(V3{}, 'z', [][2]float64{{0.0328, 0.035}, {0.0335, 0.04}, {0.0318, 0.09}, {0.0335, 0.13}, {0.0328, 0.135}}, 20, color.RGBA{30, 30, 32, 255})
			lathe(V3{}, 'z', [][2]float64{{0, -0.06}, {0.007, -0.06}, {0.011, -0.03}, {0.016, -0.012}, {0, -0.012}}, 10, color.RGBA{24, 24, 26, 255})
		})
		withMat(matPlastic, 0.1, func() {
			// оранжевый ползунок выключателя и пояс
			rbox(V3{0, 0.035, 0.155}, V3{0.018, 0.008, 0.04}, 0.003, grinderAcc)
			lathe(V3{}, 'z', [][2]float64{{0.0362, 0.175}, {0.037, 0.178}, {0.037, 0.186}, {0.0362, 0.189}}, 20, grinderAcc)
			// вентиляционные щели сзади
			for i := 0; i < 6; i++ {
				a := float64(i)/6*2*math.Pi + 0.3
				c := V3{math.Cos(a) * 0.0305, math.Sin(a) * 0.0305, 0.012}
				rbox(c, V3{0.006, 0.006, 0.02}, 0.002, color.RGBA{14, 14, 16, 255})
			}
		})
		withMat(matCast, 0.15, func() {
			// редуктор: литой алюминий
			rbox(V3{0, -0.004, 0.245}, V3{0.068, 0.062, 0.078}, 0.016, color.RGBA{172, 174, 176, 255})
			scyl(V3{0, -0.042, 0.255}, 'y', 0.022, 0.02, 0.004, color.RGBA{160, 162, 166, 255}, 18)
			// кнопка блокировки шпинделя
			scyl(V3{0, 0.03, 0.255}, 'y', 0.007, 0.008, 0.002, color.RGBA{30, 30, 32, 255}, 10)
		})
		withMat(matRubber, 0.1, func() {
			// боковая ручка — влево
			lathe(V3{-0.034, 0, 0.245}, 'x', [][2]float64{{0, 0}, {0.008, 0}, {0.008, -0.012}, {0.015, -0.02}, {0.016, -0.08}, {0.013, -0.1}, {0, -0.1}}, 14, color.RGBA{30, 30, 32, 255})
		})
		withMat(matSteel, 0.1, func() {
			// защитный кожух круга — задняя половина
			for k := 0; k < 12; k++ {
				a0 := math.Pi + float64(k)/12*math.Pi // задняя половина — к корпусу и к рукам
				a1 := math.Pi + float64(k+1)/12*math.Pi
				p := func(a, r, y float64) V3 { return V3{math.Cos(a) * r, y, 0.255 + math.Sin(a)*r} }
				up := V3{0, 1, 0}
				quadN(p(a0, 0.02, -0.058), p(a1, 0.02, -0.058), p(a1, 0.071, -0.058), p(a0, 0.071, -0.058), up, up, up, up, color.RGBA{150, 152, 156, 255})
				n0, n1 := V3{math.Cos(a0), 0, math.Sin(a0)}, V3{math.Cos(a1), 0, math.Sin(a1)}
				quadN(p(a0, 0.071, -0.058), p(a1, 0.071, -0.058), p(a1, 0.071, -0.075), p(a0, 0.071, -0.075), n0, n1, n1, n0, color.RGBA{150, 152, 156, 255})
			}
		})
	})
	// круг крутится отдельно
	mPush()
	mTranslate(0, -0.066, 0.255)
	mRotate(float32(spin*180/math.Pi), 0, 1, 0)
	drawDiscModel(disc, wear)
	mPop()
}

// drawDiscModel — круг для болгарки (125 мм) в плоскости x-z, центр в 0.
func drawDiscModel(disc int, wear float64) {
	if disc == 1 {
		drawMesh("disc_flap", func() {
			withMat(matPlastic, 0.2, func() {
				scyl(V3{}, 'y', 0.0625, 0.003, 0.001, color.RGBA{48, 44, 40, 255}, 28) // основа из стеклоткани
			})
			withMat(matFabric, 0.2, func() {
				// лепестки наждачки внахлёст
				n := 30
				for i := 0; i < n; i++ {
					a := float64(i) / float64(n) * 2 * math.Pi
					mPush()
					mRotate(float32(-a*180/math.Pi), 0, 1, 0)
					mTranslate(0.043, -0.004, 0)
					mRotate(12, 1, 0, 0)
					col := color.RGBA{172, 116, 62, 255}
					if i%2 == 1 {
						col = color.RGBA{160, 106, 56, 255}
					}
					rbox(V3{}, V3{0.04, 0.003, 0.0135}, 0.001, col)
					mPop()
				}
			})
			withMat(matSteel, 0.1, func() { scyl(V3{0, -0.004, 0}, 'y', 0.015, 0.004, 0.001, cMetal, 14) })
		})
		return
	}
	drawMesh("disc_cut", func() {
		withMat(matCast, 0.2, func() {
			scyl(V3{}, 'y', 0.0625, 0.0025, 0.0008, color.RGBA{62, 58, 56, 255}, 28)
		})
		withMat(matPlastic, 0.1, func() {
			// этикетка в центре
			scyl(V3{0, -0.0015, 0}, 'y', 0.032, 0.0006, 0, color.RGBA{40, 80, 160, 255}, 22)
			scyl(V3{0, -0.0019, 0}, 'y', 0.02, 0.0004, 0, color.RGBA{220, 220, 210, 255}, 18)
		})
		withMat(matSteel, 0.1, func() { scyl(V3{0, -0.003, 0}, 'y', 0.012, 0.003, 0.001, cMetal, 14) })
	})
}

// drawMarkerModel — маркер вдоль +z (наконечник спереди), без колпачка.
func drawMarkerModel() {
	drawMesh("marker", func() {
		withMat(matPlastic, 0.1, func() {
			lathe(V3{}, 'z', [][2]float64{{0, 0}, {0.008, 0}, {0.0095, 0.008}, {0.0095, 0.1}, {0.0075, 0.11}, {0.004, 0.118}, {0, 0.118}}, 14, markerBody)
			lathe(V3{}, 'z', [][2]float64{{0.0097, 0.004}, {0.0099, 0.006}, {0.0099, 0.026}, {0.0097, 0.028}}, 14, color.RGBA{20, 20, 22, 255})
			lathe(V3{}, 'z', [][2]float64{{0.0097, 0.06}, {0.0099, 0.062}, {0.0099, 0.08}, {0.0097, 0.082}}, 14, color.RGBA{20, 20, 22, 255})
		})
		withMat(matFabric, 0.3, func() {
			lathe(V3{0, 0, 0.118}, 'z', [][2]float64{{0, 0}, {0.003, 0}, {0.0026, 0.01}, {0.0012, 0.016}, {0, 0.017}}, 10, color.RGBA{18, 18, 20, 255})
		})
	})
}

// drawWrenchModel — рожково-накидной ключ вдоль +y (накидной конец сверху), плоскость x-y.
func drawWrenchModel(size int) {
	drawMesh(fmt.Sprintf("wrench_%d", size), func() {
		L := 0.11 + float64(size)*0.0065
		r := 0.006 + float64(size)*0.0007
		withMat(matChrome, 0.15, func() {
			rbox(V3{0, 0, 0}, V3{0.012 + r*0.4, L - 2*r, 0.005}, 0.002, cAlu)
			// накидной конец — кольцо
			torus(V3{0, L/2 - r*0.2, 0}, 'z', r*1.35, r*0.55, 18, 8, cAlu)
			// рожковый конец — две губки
			for _, sx := range []float64{1, -1} {
				mPush()
				mTranslate(float32(sx*r*0.95), float32(-L/2-r*0.2), 0)
				mRotate(float32(sx*-12), 0, 0, 1)
				rbox(V3{}, V3{r * 0.7, r * 2.4, 0.0055}, 0.0018, cAlu)
				mPop()
			}
		})
	})
}

// drawScrewdriverModel — отвёртка вдоль +y (жало вниз, к −y).
func drawScrewdriverModel() {
	drawMesh("screwdriver", func() {
		withMat(matPlastic, 0.1, func() {
			lathe(V3{}, 'y', [][2]float64{{0, 0}, {0.008, 0}, {0.013, 0.012}, {0.014, 0.07}, {0.012, 0.095}, {0.008, 0.1}, {0, 0.1}}, 8, color.RGBA{200, 40, 36, 255})
		})
		withMat(matChrome, 0.1, func() {
			scyl(V3{0, -0.06, 0}, 'y', 0.0035, 0.12, 0, cAlu, 10)
			rbox(V3{0, -0.122, 0}, V3{0.006, 0.008, 0.0015}, 0.0005, cAlu)
		})
	})
}

// drawPlugSocketModel — свечной ключ: длинная головка и Т-образный вороток.
func drawPlugSocketModel() {
	drawMesh("plugsocket", func() {
		withMat(matChrome, 0.15, func() {
			scyl(V3{0, -0.06, 0}, 'y', 0.012, 0.09, 0.002, cAlu, 14)
			scyl(V3{0, 0.03, 0}, 'y', 0.005, 0.1, 0, cAlu, 10)
			scyl(V3{0, 0.08, 0}, 'x', 0.005, 0.12, 0.001, cAlu, 10)
		})
	})
}

// drawHandTool — инструмент с панели (индекс в Tools) в своих координатах.
func drawHandTool(i int) {
	switch {
	case i >= 1 && i <= 7:
		drawWrenchModel(Tools[i].Size)
	case i == 8:
		drawPlugSocketModel()
	case i == 9:
		drawScrewdriverModel()
	}
}

// drawToolRack — панель с инструментами, полочка, листы, тиски.
func (gm *Game) drawToolRack(camP V3) {
	G := gm.world.G
	if math.Hypot(camP.X-G.X, camP.Z-G.Z) > 40 {
		return
	}
	s := gm.st
	hl := ""
	if gm.target.Kind == TFix {
		hl = gm.target.ID
	}
	mPush()
	mTranslate(float32(G.X), 0, float32(G.Z))
	// перфорированная панель из оргалита с дырочками
	drawMesh("pegboard", func() {
		withMat(matPlaster, 0, func() {
			rbox(V3{(rackX0 + rackX1) / 2, (rackY0 + rackY1) / 2, rackZ - 0.008}, V3{rackX1 - rackX0, rackY1 - rackY0, 0.015}, 0.004, rackPanelC)
		})
		hole := color.RGBA{40, 30, 22, 255}
		for x := rackX0 + 0.05; x < rackX1-0.03; x += 0.05 {
			for y := rackY0 + 0.05; y < rackY1-0.03; y += 0.05 {
				quad(V3{x - 0.004, y - 0.004, rackZ + 0.0005}, V3{x + 0.004, y - 0.004, rackZ + 0.0005}, V3{x + 0.004, y + 0.004, rackZ + 0.0005}, V3{x - 0.004, y + 0.004, rackZ + 0.0005}, hole)
			}
		}
		// полочка на двух уголках
		withMat(matWood, 0.3, func() { rbox(V3{2.46, 1.122, -5.37}, V3{0.72, 0.025, 0.23}, 0.004, color.RGBA{130, 96, 62, 255}) })
		withMat(matSteel, 0.3, func() {
			for _, x := range []float64{2.16, 2.76} {
				rbox(V3{x, 1.06, -5.47}, V3{0.012, 0.1, 0.02}, 0.002, cDark)
				rbox(V3{x, 1.1, -5.38}, V3{0.012, 0.012, 0.2}, 0.002, cDark)
			}
		})
		// стакан для маркера
		withMat(matPlastic, 0.2, func() {
			lathe(V3{2.72, 1.135, -5.36}, 'y', [][2]float64{{0, 0}, {0.025, 0}, {0.028, 0.09}, {0.025, 0.09}, {0.022, 0.006}, {0, 0.006}}, 14, color.RGBA{60, 110, 160, 255})
		})
		// крючки
		withMat(matSteel, 0.2, func() {
			for i := 1; i < len(Tools); i++ {
				p := wrenchSlot(i)
				tube([]V3{{p.X, p.Y + 0.1, rackZ}, {p.X, p.Y + 0.1, rackZ + 0.035}, {p.X, p.Y + 0.112, rackZ + 0.045}}, 0.0025, 6, cMetal, true)
			}
			for _, p := range []V3{discCutSpot, discFlapSpot} {
				tube([]V3{{p.X, p.Y + 0.03, rackZ}, {p.X, p.Y + 0.03, rackZ + 0.03}, {p.X, p.Y + 0.04, rackZ + 0.036}}, 0.0025, 6, cMetal, true)
			}
		})
	})
	// ключи на крючках (взятый — в руке, на крючке пусто)
	for i := 1; i < len(Tools); i++ {
		if i == gm.tool && s.Hand == "" {
			continue
		}
		p := wrenchSlot(i)
		mPush()
		mTranslate(float32(p.X), float32(p.Y), float32(p.Z))
		if hl == fmt.Sprintf("rack_tool_%d", i) {
			meshTint = [3]float64{1.4, 1.4, 1.2}
		}
		drawHandTool(i)
		meshTint = [3]float64{1, 1, 1}
		mPop()
	}
	// круги на крючках (тот, что на болгарке, — не висит)
	for d, p := range []V3{discCutSpot, discFlapSpot} {
		if d == s.Disc {
			continue
		}
		mPush()
		mTranslate(float32(p.X), float32(p.Y), float32(p.Z))
		mRotate(-90, 1, 0, 0) // рабочей стороной к нам
		if hl == []string{"rack_disc_cut", "rack_disc_flap"}[d] {
			meshTint = [3]float64{1.4, 1.4, 1.2}
		}
		drawDiscModel(d, 0)
		meshTint = [3]float64{1, 1, 1}
		mPop()
	}
	// болгарка на полочке
	if s.Hand != "grinder" {
		mPush()
		mTranslate(float32(grinderSpot.X), float32(grinderSpot.Y), float32(grinderSpot.Z))
		mRotate(-90, 0, 1, 0) // корпус вдоль +x, круг справа
		mRotate(180, 0, 0, 1)
		mTranslate(0, 0.0, -0.12)
		if hl == "rack_grinder" {
			meshTint = [3]float64{1.35, 1.35, 1.2}
		}
		drawGrinderModel(s.Disc, 0, 0)
		meshTint = [3]float64{1, 1, 1}
		mPop()
	}
	if s.Hand != "marker" {
		mPush()
		mTranslate(float32(markerSpot.X+0.005), float32(markerSpot.Y+0.01), float32(markerSpot.Z))
		mRotate(-80, 1, 0, 0)
		mRotate(8, 0, 0, 1)
		if hl == "rack_marker" {
			meshTint = [3]float64{1.4, 1.4, 1.2}
		}
		drawMarkerModel()
		meshTint = [3]float64{1, 1, 1}
		mPop()
	}
	// стопка стальных листов у стены
	drawMesh("sheets", func() {
		withMat(matSteel, 0.35, func() {
			for i := 0; i < 6; i++ {
				mPush()
				mTranslate(float32(3.9-float64(i)*0.012), 0, float32(-5.44+float64(i)*0.018))
				mRotate(-11, 1, 0, 0)
				rbox(V3{0, 0.3, 0}, V3{0.7, 0.6, 0.004}, 0.0015, shade(sheetCol, 0.92+0.03*float64(i%3)))
				mPop()
			}
		})
	})
	if hl == "sheets" {
		glDraw(func() {
			drawWireBox(V3{G.X + 3.9, 0.31, G.Z - 5.38}, V3{0.82, 0.64, 0.2}, color.RGBA{255, 230, 120, 200})
		})
	}
	mPop()
	gm.drawVise(hl == "vise")
}

// drawWireBox — рамка выделения.
func drawWireBox(c, s V3, col color.RGBA) {
	rl.DrawCubeWires(rv(c), float32(s.X), float32(s.Y), float32(s.Z), col)
}
