package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"
)

// View — к чему крепится деталь: кузов или двигатель.
type View int

const (
	ViewCar View = iota
	ViewEngine
)

// PartDef — описание детали (координаты локальные: x — влево, y — вверх, z — вперёд).
type PartDef struct {
	ID, Name string
	View     View
	C, S     V3     // центр и размер
	Shape    string // box, cylX, cylY, cylZ, wheel, belt, ring, plug, engine, hood, pulley
	Bolts    int
	Size     int    // размер ключа; 0 — руками; 16 — свечной
	Layout   string // top, bottom, front, back, side+, side-, wheel, ends, base, mounts, line
	Req      []string
	Col      color.RGBA
	Price    int
	Optional bool // по желанию (тюнинг): изначально у машины нет
	Kit      bool // элемент обвеса — красится в цвет кузова
	Custom   bool // своя деталь: вырезается из листа на верстаке, в магазине её нет
}

func (d *PartDef) Turns() int {
	if d.Size == 0 {
		return 4
	}
	return 8
}

var (
	Parts    []*PartDef
	PartByID = map[string]*PartDef{}
)

func add(id, name string, v View, c, s V3, shape string, bolts, size int, layout string, col color.RGBA, price int, req ...string) {
	d := &PartDef{ID: id, Name: name, View: v, C: c, S: s, Shape: shape, Bolts: bolts, Size: size, Layout: layout, Req: req, Col: col, Price: price}
	Parts = append(Parts, d)
	PartByID[id] = d
}

var (
	pistons = []string{"piston1", "piston2", "piston3", "piston4"}
	plugs   = []string{"spark1", "spark2", "spark3", "spark4"}
	// блок цилиндров в координатах двигателя
	blockC = V3{0, 0, 0}
	blockS = V3{0.36, 0.34, 0.52}
	// где двигатель стоит в машине
	engineInCar = Pose{P: V3{0, 0.445, 1.25}} // ниже на 5,5 см: клапанная крышка и фильтр не торчат сквозь закрытый капот
)

var (
	cMetal  = color.RGBA{150, 152, 158, 255}
	cDark   = color.RGBA{70, 72, 78, 255}
	cBlack  = color.RGBA{34, 34, 36, 255}
	cCast   = color.RGBA{118, 116, 110, 255}
	cAlu    = color.RGBA{190, 192, 196, 255}
	cRed    = color.RGBA{158, 44, 38, 255}
	cCopper = color.RGBA{182, 112, 62, 255}
	cBlue   = color.RGBA{52, 80, 150, 255}
	cBody   = color.RGBA{56, 104, 80, 255}
	cCream  = color.RGBA{220, 218, 205, 255}
	cYellow = color.RGBA{200, 168, 60, 255}
	cRust   = color.RGBA{122, 74, 50, 255}
	cBrown  = color.RGBA{110, 74, 52, 255}
)

func init() {
	E, C := ViewEngine, ViewCar
	L, R := 1.0, -1.0 // +x — левая сторона машины

	// ---------- ДВИГАТЕЛЬ ----------
	add("crankshaft", "Коленвал", E, v3(0, -0.11, 0), v3(0.08, 0.08, 0.50), "cylZ", 2, 13, "zends", cMetal, 180)
	for i := 0; i < 4; i++ {
		z := -0.18 + float64(i)*0.12
		add(pistons[i], fmt.Sprintf("Поршень с шатуном %d", i+1), E, v3(0, 0.07, z), v3(0.085, 0.12, 0.085), "cylY", 2, 10, "top", cAlu, 60, "crankshaft")
	}
	add("oil_pan", "Масляный поддон", E, v3(0, -0.22, 0), v3(0.32, 0.10, 0.48), "box", 6, 8, "underside", cDark, 45, "crankshaft", "piston1", "piston2", "piston3", "piston4")
	add("oil_filter", "Масляный фильтр", E, v3(0.22, -0.05, 0.05), v3(0.08, 0.10, 0.08), "cylY", 1, 0, "side+", cBlue, 15)
	add("fuel_pump", "Бензонасос", E, v3(0.21, 0.03, 0.17), v3(0.06, 0.07, 0.07), "box", 2, 10, "side+", cCast, 40)
	add("head_gasket", "Прокладка ГБЦ", E, v3(0, 0.175, 0), v3(0.36, 0.012, 0.52), "box", 0, 0, "", cCopper, 30, "piston1", "piston2", "piston3", "piston4")
	add("cyl_head", "Головка блока (ГБЦ)", E, v3(0, 0.24, 0), v3(0.34, 0.12, 0.52), "box", 8, 12, "top", cAlu, 220, "head_gasket")
	for i := 0; i < 4; i++ {
		z := -0.18 + float64(i)*0.12
		add(plugs[i], fmt.Sprintf("Свеча зажигания %d", i+1), E, v3(0.195, 0.25, z), v3(0.05, 0.025, 0.025), "plug", 1, 16, "side+", cCream, 6, "cyl_head")
	}
	add("camshaft", "Распредвал", E, v3(0, 0.32, 0), v3(0.06, 0.04, 0.50), "cylZ", 4, 10, "top", cMetal, 120, "cyl_head")
	add("timing_chain", "Цепь ГРМ с натяжителем", E, v3(0, 0.05, 0.275), v3(0.10, 0.40, 0.025), "box", 2, 8, "front", cDark, 50, "camshaft", "crankshaft")
	add("timing_cover", "Крышка ГРМ", E, v3(0, 0.05, 0.302), v3(0.26, 0.44, 0.03), "box", 4, 8, "front", cCast, 35, "timing_chain")
	add("rocker_cover", "Клапанная крышка", E, v3(0, 0.375, 0), v3(0.30, 0.07, 0.50), "box", 4, 8, "top", cRed, 40, "camshaft")
	add("distributor", "Трамблёр", E, v3(0.17, 0.33, -0.22), v3(0.06, 0.10, 0.06), "cylY", 1, 10, "top", cDark, 70, "camshaft")
	add("spark_wires", "Высоковольтные провода", E, v3(0.215, 0.30, -0.04), v3(0.025, 0.02, 0.40), "box", 0, 0, "", cBlack, 25, "spark1", "spark2", "spark3", "spark4", "distributor")
	add("water_pump", "Помпа", E, v3(0.08, 0.06, 0.335), v3(0.10, 0.10, 0.04), "box", 3, 10, "front", cCast, 55, "timing_cover")
	add("pump_pulley", "Шкив помпы с вентилятором", E, v3(0.08, 0.06, 0.375), v3(0.13, 0.13, 0.03), "pulley", 3, 8, "front", cDark, 25, "water_pump")
	add("crank_pulley", "Шкив коленвала", E, v3(0, -0.11, 0.335), v3(0.12, 0.12, 0.03), "cylZ", 1, 15, "front", cDark, 25, "timing_cover", "crankshaft")
	add("alternator", "Генератор", E, v3(-0.19, 0.02, 0.24), v3(0.11, 0.11, 0.13), "cylZ", 2, 13, "side-", cAlu, 90)
	add("fan_belt", "Ремень генератора", E, v3(-0.04, -0.02, 0.385), v3(0.36, 0.30, 0.015), "belt", 0, 0, "", cBlack, 15, "alternator", "pump_pulley", "crank_pulley")
	add("intake", "Впускной коллектор", E, v3(-0.21, 0.24, 0), v3(0.09, 0.06, 0.40), "box", 4, 10, "top", cAlu, 50, "cyl_head")
	add("carburetor", "Карбюратор", E, v3(-0.27, 0.315, 0), v3(0.10, 0.09, 0.10), "box", 4, 8, "top", cAlu, 110, "intake")
	add("injector", "Инжектор (от Толика)", E, v3(-0.27, 0.315, 0), v3(0.10, 0.09, 0.10), "injector", 4, 8, "top", color.RGBA{60, 62, 70, 255}, 0, "intake")
	add("air_filter", "Воздушный фильтр", E, v3(-0.27, 0.395, 0), v3(0.22, 0.07, 0.22), "cylY", 1, 0, "top", cBlack, 20, "carburetor")
	add("exhaust_mani", "Выпускной коллектор", E, v3(0.22, 0.165, 0), v3(0.07, 0.06, 0.42), "box", 4, 13, "side+", cRust, 60, "cyl_head")
	add("flywheel", "Маховик", E, v3(0, -0.05, -0.285), v3(0.30, 0.30, 0.04), "cylZ", 6, 12, "back", cMetal, 80, "crankshaft")
	add("clutch_disc", "Диск сцепления", E, v3(0, -0.05, -0.318), v3(0.22, 0.22, 0.02), "cylZ", 0, 0, "", cCopper, 45, "flywheel")
	add("clutch_plate", "Корзина сцепления", E, v3(0, -0.05, -0.345), v3(0.26, 0.26, 0.03), "cylZ", 6, 10, "back", cMetal, 60, "clutch_disc")
	add("gearbox", "Коробка передач", E, v3(0, -0.07, -0.56), v3(0.24, 0.24, 0.40), "box", 4, 13, "bell", cCast, 250, "clutch_plate")
	add("starter", "Стартер", E, v3(-0.17, -0.16, -0.56), v3(0.08, 0.08, 0.16), "cylZ", 2, 13, "side-", cDark, 75, "gearbox")

	// ---------- КУЗОВ ----------
	add("bumper_f", "Передний бампер", C, v3(0, 0.38, 2.09), v3(1.66, 0.10, 0.07), "box", 2, 10, "front", cAlu, 40)
	add("bumper_r", "Задний бампер", C, v3(0, 0.38, -2.09), v3(1.66, 0.10, 0.07), "box", 2, 10, "back", cAlu, 40)
	add("radiator", "Радиатор", C, v3(0, 0.55, 1.88), v3(0.60, 0.40, 0.06), "box", 4, 10, "top", cCopper, 90)
	// морда: решётка и фары снимаются (у каждой модели свои — рисует frontparts.go)
	add("grille", "Решётка радиатора", C, v3(0, 0.63, 2.04), v3(0.80, 0.34, 0.04), "grille", 4, 8, "front", cAlu, 45)
	add("headlight_l", "Фара левая", C, v3(L*0.57, 0.665, 2.04), v3(0.42, 0.25, 0.05), "headlight", 2, 8, "front", cCream, 35)
	add("headlight_r", "Фара правая", C, v3(R*0.57, 0.665, 2.04), v3(0.42, 0.25, 0.05), "headlight", 2, 8, "front", cCream, 35)
	add("battery", "Аккумулятор", C, v3(R*0.55, 0.55, 1.55), v3(0.22, 0.18, 0.16), "box", 2, 10, "top", cBlack, 60)
	for _, sd := range []struct {
		s    float64
		k, n string
	}{{L, "l", "левая"}, {R, "r", "правая"}} {
		side := map[string]string{"l": "Л", "r": "П"}[sd.k]
		inner := map[float64]string{L: "side-", R: "side+"}[sd.s]
		add("strut_f"+sd.k, "Стойка передняя "+sd.n, C, v3(sd.s*0.60, 0.55, 1.25), v3(0.10, 0.45, 0.10), "cylY", 3, 13, "top", cYellow, 55)
		add("arm_f"+sd.k, "Нижний рычаг П"+side, C, v3(sd.s*0.42, 0.24, 1.25), v3(0.40, 0.05, 0.14), "arm", 2, 14, "top", cDark, 60)
		add("knuckle_f"+sd.k, "Поворотный кулак П"+side, C, v3(sd.s*0.625, 0.30, 1.25), v3(0.05, 0.22, 0.10), "box", 2, 13, inner, cCast, 70, "strut_f"+sd.k, "arm_f"+sd.k)
		add("disc_f"+sd.k, "Тормозной диск П"+side, C, v3(sd.s*0.66, 0.29, 1.25), v3(0.03, 0.25, 0.25), "cylX", 2, 12, "wheel", cMetal, 30, "knuckle_f"+sd.k)
		add("fender_f"+sd.k, "Переднее крыло "+map[string]string{"l": "левое", "r": "правое"}[sd.k], C, v3(sd.s*0.795, 0.55, 1.385), v3(0.03, 0.60, 1.33), "fender", 4, 10, "top", cBody, 90)
		add("caliper_f"+sd.k, "Суппорт П"+side, C, v3(sd.s*0.66, 0.38, 1.13), v3(0.06, 0.08, 0.07), "box", 2, 13, map[float64]string{L: "side+", R: "side-"}[sd.s], cRed, 35, "disc_f"+sd.k)
		add("wheel_f"+sd.k, "Колесо переднее "+map[string]string{"l": "левое", "r": "правое"}[sd.k], C, v3(sd.s*0.73, 0.29, 1.25), v3(0.18, 0.58, 0.58), "wheel", 4, 14, "wheel", cBlack, 45, "disc_f"+sd.k)
	}
	add("rear_axle", "Задний мост", C, v3(0, 0.29, -1.20), v3(1.24, 0.13, 0.13), "cylX", 4, 14, "top", cDark, 200)
	for _, sd := range []struct {
		s    float64
		k, n string
	}{{L, "l", "левый"}, {R, "r", "правый"}} {
		side := map[string]string{"l": "Л", "r": "П"}[sd.k]
		nm := map[string]string{"l": "левое", "r": "правое"}[sd.k]
		add("shock_r"+sd.k, "Амортизатор задний "+sd.n, C, v3(sd.s*0.56, 0.44, -1.35), v3(0.07, 0.30, 0.07), "cylY", 2, 13, "top", cYellow, 35, "rear_axle")
		add("drum_r"+sd.k, "Тормозной барабан З"+side, C, v3(sd.s*0.66, 0.29, -1.20), v3(0.06, 0.23, 0.23), "cylX", 2, 12, "wheel", cMetal, 30, "rear_axle")
		add("wheel_r"+sd.k, "Колесо заднее "+nm, C, v3(sd.s*0.73, 0.29, -1.20), v3(0.18, 0.58, 0.58), "wheel", 4, 14, "wheel", cBlack, 45, "drum_r"+sd.k)
	}
	add("master_cyl", "Главный тормозной цилиндр", C, v3(L*0.45, 0.72, 0.86), v3(0.14, 0.10, 0.14), "box", 2, 10, "top", cMetal, 50)
	add("steering_rack", "Рулевая рейка", C, v3(0, 0.36, 1.72), v3(1.0, 0.06, 0.06), "cylX", 2, 13, "top", cDark, 110, "strut_fl", "strut_fr")
	add("steering_wheel", "Руль", C, v3(L*0.36, 0.92, 0.34), v3(0.36, 0.36, 0.03), "ring", 1, 15, "back", cBlack, 30, "steering_rack")
	add("seat", "Сиденье водителя", C, v3(L*0.36, 0.725, -0.25), v3(0.50, 0.95, 0.56), "seat", 4, 12, "base", cBrown, 40)
	add("fuel_tank", "Бензобак", C, v3(0, 0.50, -1.65), v3(0.90, 0.25, 0.48), "box", 4, 10, "top", cDark, 70)
	add("block", "Двигатель в сборе", C, engineInCar.P, blockS, "engine", 4, 14, "mounts", cCast, 900, "gearbox")
	add("rad_hoses", "Патрубки радиатора", C, v3(R*0.10, 0.60, 1.73), v3(0.06, 0.06, 0.24), "box", 2, 7, "ends", cBlack, 20, "radiator", "block", "water_pump")
	add("wiring", "Электропроводка", C, v3(R*0.36, 0.74, 1.30), v3(0.05, 0.04, 0.50), "box", 0, 0, "", cRed, 60, "battery", "block", "starter", "alternator", "distributor")
	add("driveshaft", "Карданный вал", C, v3(0, 0.33, -0.38), v3(0.07, 0.07, 1.62), "cylZ", 4, 12, "ends", cMetal, 80, "block", "rear_axle")
	add("exhaust_pipe", "Приёмная труба", C, v3(L*0.30, 0.25, -0.10), v3(0.06, 0.06, 2.0), "cylZ", 2, 12, "ends", cRust, 40, "block", "exhaust_mani")
	add("muffler", "Глушитель", C, v3(L*0.40, 0.24, -1.55), v3(0.22, 0.14, 0.50), "cylZ", 2, 12, "ends", cRust, 50, "exhaust_pipe")
	add("fuel_line", "Топливный шланг", C, v3(R*0.30, 0.30, -0.40), v3(0.025, 0.025, 2.0), "cylZ", 2, 7, "ends", cBlack, 15, "fuel_tank", "fuel_pump", "carburetor")
	add("brake_lines", "Тормозные трубки", C, v3(0, 0.76, 0.80), v3(1.2, 0.02, 0.02), "cylX", 4, 10, "line", cCopper, 35, "master_cyl", "caliper_fl", "caliper_fr", "drum_rl", "drum_rr")
	add("hood", "Капот", C, v3(0, 0.87, 1.40), v3(1.54, 0.03, 1.24), "hood", 4, 10, "top", cBody, 80)
	// стёкла (glass.go): вынимаются руками; C и S — середина стекла седана и размер снятого
	// (лежит плашмя), где оно стоит у каждого кузова — paneFor
	cGlass := color.RGBA{150, 190, 210, 255}
	add("glass_ws", "Лобовое стекло", C, v3(0, 1.075, 0.49), v3(1.48, 0.03, 0.63), "glass", 0, 0, "", cGlass, 120)
	add("glass_rear", "Заднее стекло", C, v3(0, 1.075, -1.055), v3(1.48, 0.03, 0.47), "glass", 0, 0, "", cGlass, 80)
	add("glass_dl", "Стекло левой двери", C, v3(L*0.785, 1.06, 0.19), v3(0.94, 0.03, 0.40), "glass", 0, 0, "", cGlass, 45)
	add("glass_dr", "Стекло правой двери", C, v3(R*0.785, 1.06, 0.19), v3(0.94, 0.03, 0.40), "glass", 0, 0, "", cGlass, 45)

	// ---------- ТЮНИНГ (по желанию, покупается в магазине) ----------
	opt := func(id string, kit bool) {
		PartByID[id].Optional = true
		PartByID[id].Kit = kit
	}
	PartByID["injector"].Optional = true
	add("turbo", "Турбина", E, v3(0.34, 0.17, 0.10), v3(0.16, 0.16, 0.16), "turbo", 3, 13, "top", cMetal, 1800, "exhaust_mani")
	opt("turbo", false)
	add("supercharger", "Нагнетатель (суперчарджер)", E, v3(0, 0.49, 0), v3(0.26, 0.16, 0.38), "blower", 4, 12, "top", cAlu, 2500, "rocker_cover", "intake")
	opt("supercharger", false)
	add("whirlwind", "Нагнетатель «Вихрь»", E, v3(0, 0.49, 0), v3(0.26, 0.16, 0.38), "blower", 4, 12, "top", color.RGBA{150, 154, 162, 255}, 2200, "rocker_cover", "intake")
	opt("whirlwind", false)
	add("spoiler", "Антикрыло (обвес)", C, v3(0, 0.99, -1.86), v3(1.50, 0.03, 0.24), "spoiler", 2, 10, "top", cBody, 400)
	opt("spoiler", true)
	add("lip_f", "Передняя губа (обвес)", C, v3(0, 0.24, 2.12), v3(1.60, 0.04, 0.16), "box", 2, 10, "top", cBody, 250, "bumper_f")
	opt("lip_f", true)
	add("skirt_l", "Порог левый (обвес)", C, v3(L*0.83, 0.22, 0.03), v3(0.05, 0.10, 1.76), "box", 3, 10, "side+", cBody, 200)
	opt("skirt_l", true)
	add("skirt_r", "Порог правый (обвес)", C, v3(R*0.83, 0.22, 0.03), v3(0.05, 0.10, 1.76), "box", 3, 10, "side-", cBody, 200)
	opt("skirt_r", true)
	add("diffuser", "Задний диффузор (обвес)", C, v3(0, 0.24, -2.14), v3(1.20, 0.06, 0.16), "diffuser", 2, 10, "back", cBody, 300, "bumper_r")
	opt("diffuser", true)
	// вилибар: рама и два колёсика — не дают машине встать на дыбы
	add("wbar_frame", "Рама вилибара", C, v3(0, 0.30, -2.55), v3(0.9, 0.07, 0.62), "wbar", 4, 13, "top", cMetal, 350, "rear_axle")
	opt("wbar_frame", false)
	add("wbar_wheel_l", "Колёсико вилибара левое", C, v3(L*0.38, 0.17, -2.82), v3(0.05, 0.15, 0.15), "cylX", 1, 13, "wheel", cBlack, 60, "wbar_frame")
	opt("wbar_wheel_l", false)
	add("wbar_wheel_r", "Колёсико вилибара правое", C, v3(R*0.38, 0.17, -2.82), v3(0.05, 0.15, 0.15), "cylX", 1, 13, "wheel", cBlack, 60, "wbar_frame")
	opt("wbar_wheel_r", false)
	// драгслики: широкие мягкие шины на задние колёса — отличное сцепление на асфальте
	add("slick_rl", "Драгслик задний левый", C, v3(L*0.75, 0.29, -1.20), v3(0.26, 0.62, 0.62), "slick", 4, 14, "wheel", cBlack, 300, "drum_rl")
	opt("slick_rl", false)
	add("slick_rr", "Драгслик задний правый", C, v3(R*0.75, 0.29, -1.20), v3(0.26, 0.62, 0.62), "slick", 4, 14, "wheel", cBlack, 300, "drum_rr")
	opt("slick_rr", false)
	// свои детали: рисуешь контур маркером на листе в тисках и вырезаешь болгаркой
	custom := func(id string) {
		opt(id, true)
		PartByID[id].Custom = true
	}
	add("c_spoiler", "Своё антикрыло (из листа)", C, v3(0, 1.06, -1.84), v3(1.44, 0.16, 0.42), "custom", 2, 10, "top", cBody, 0)
	custom("c_spoiler")
	add("c_lip", "Свой сплиттер (из листа)", C, v3(0, 0.205, 2.17), v3(1.60, 0.015, 0.26), "custom", 2, 10, "top", cBody, 0, "bumper_f")
	custom("c_lip")
	add("c_flaps", "Свои брызговики (из листа)", C, v3(0, 0.27, -1.64), v3(1.50, 0.34, 0.012), "custom", 2, 8, "back", cBody, 0)
	custom("c_flaps")
	add("c_badge", "Свой шильдик (из листа)", C, v3(0, 0.66, 2.072), v3(0.30, 0.12, 0.008), "custom", 2, 8, "front", cBody, 0, "grille")
	custom("c_badge")
	// нитро: баллон закиси азота в багажнике, X — впрыск
	add("nitro", "Баллон нитро (закись азота)", C, v3(R*0.28, 0.72, -1.78), v3(0.62, 0.15, 0.15), "nitro", 2, 10, "ends", color.RGBA{40, 90, 200, 255}, 900)
	opt("nitro", false)
}

// ---------- болты ----------

type BoltPos struct{ P, N V3 }

var boltCache = map[string][]BoltPos{}

func perim(n int, u, v float64) [][2]float64 {
	out := make([][2]float64, n)
	if n == 1 {
		return out
	}
	if u < 0.005 || v < 0.005 {
		// тонкая деталь: болты в один ряд вдоль длинной стороны
		for i := 0; i < n; i++ {
			k := -1 + 2*(float64(i)+0.5)/float64(n)
			if u >= v {
				out[i] = [2]float64{k * u, 0}
			} else {
				out[i] = [2]float64{0, k * v}
			}
		}
		return out
	}
	per := 4 * (u + v)
	for i := 0; i < n; i++ {
		t := (float64(i) + 0.5) / float64(n) * per
		var a, b float64
		switch {
		case t < 2*u:
			a, b = -u+t, -v
		case t < 2*u+2*v:
			a, b = u, -v+(t-2*u)
		case t < 4*u+2*v:
			a, b = u-(t-2*u-2*v), v
		default:
			a, b = -u, v-(t-4*u-2*v)
		}
		out[i] = [2]float64{a, b}
	}
	return out
}

// Bolts — позиции болтов в локальных координатах (вида, к которому крепится деталь).
func (d *PartDef) BoltList() []BoltPos {
	if b, ok := boltCache[d.ID]; ok {
		return b
	}
	n := d.Bolts
	c, h := d.C, d.S.Half()
	in := 0.018
	iu := func(x float64) float64 { return math.Max(0, x-in) }
	var out []BoltPos
	switch d.Layout {
	case "top", "base":
		y := c.Y + h.Y + 0.005
		if d.Layout == "base" {
			y = c.Y - h.Y + 0.01
		}
		for _, p := range perim(n, iu(h.X), iu(h.Z)) {
			out = append(out, BoltPos{v3(c.X+p[0], y, c.Z+p[1]), v3(0, 1, 0)})
		}
	case "underside":
		// болты по периметру нижней стороны (видны, если перевернуть двигатель)
		y := c.Y - h.Y - 0.005
		for _, p := range perim(n, iu(h.X), iu(h.Z)) {
			out = append(out, BoltPos{v3(c.X+p[0], y, c.Z+p[1]), v3(0, -1, 0)})
		}
	case "bottom":
		for i := 0; i < n; i++ {
			z := c.Z - h.Z + (float64(i)+0.5)/float64(n)*2*h.Z
			x := 0.05
			if i%2 == 1 {
				x = -0.05
			}
			out = append(out, BoltPos{v3(c.X+x, c.Y-h.Y-0.025, z), v3(0, -1, 0)})
		}
	case "front", "back":
		s := 1.0
		if d.Layout == "back" {
			s = -1
		}
		for _, p := range perim(n, iu(h.X), iu(h.Y)) {
			out = append(out, BoltPos{v3(c.X+p[0], c.Y+p[1], c.Z+s*(h.Z+0.005)), v3(0, 0, s)})
		}
	case "side+", "side-":
		s := 1.0
		if d.Layout == "side-" {
			s = -1
		}
		for _, p := range perim(n, iu(h.Z), iu(h.Y)) {
			out = append(out, BoltPos{v3(c.X+s*(h.X+0.005), c.Y+p[1], c.Z+p[0]), v3(s, 0, 0)})
		}
	case "wheel":
		s := sign(c.X)
		r := math.Min(h.Y, h.Z) * 0.45
		if d.Shape == "wheel" {
			r = math.Min(h.Y, h.Z) * 0.22
		}
		for i := 0; i < n; i++ {
			a := float64(i)/float64(n)*2*math.Pi + math.Pi/4
			out = append(out, BoltPos{v3(c.X+s*(h.X+0.005), c.Y+math.Sin(a)*r, c.Z+math.Cos(a)*r), v3(s, 0, 0)})
		}
	case "ends":
		for i := 0; i < n; i++ {
			s := 1.0
			if i%2 == 1 {
				s = -1
			}
			x, inset := 0.0, 0.03
			if n > 2 {
				if h.X < 0.06 {
					// тонкая деталь (кардан): вторая пара — чуть дальше вдоль, чтобы было куда навестись
					if i/2 == 1 {
						inset = 0.11
					}
				} else {
					x = h.X * 0.7
					if i/2 == 1 {
						x = -x
					}
				}
			}
			out = append(out, BoltPos{v3(c.X+x, c.Y+h.Y+0.005, c.Z+s*(h.Z-inset)), v3(0, 1, 0)})
		}
	case "bell":
		// болты «колокола» КПП: по бокам у самого стыка с двигателем, торчат наружу
		for i := 0; i < n; i++ {
			sx := 1.0
			if i%2 == 1 {
				sx = -1
			}
			y := c.Y + 0.07
			if i >= 2 {
				y = c.Y - 0.07
			}
			out = append(out, BoltPos{v3(c.X+sx*(h.X+0.005), y, c.Z+h.Z-0.04), v3(sx, 0, 0)})
		}
	case "zends":
		// болты спереди и сзади блока цилиндров
		for i := 0; i < n; i++ {
			s := 1.0
			if i%2 == 1 {
				s = -1
			}
			out = append(out, BoltPos{v3(c.X, c.Y, c.Z+s*(h.Z+0.02)), v3(0, 0, s)})
		}
	case "line":
		for i := 0; i < n; i++ {
			x := c.X - h.X + (float64(i)+0.5)/float64(n)*2*h.X
			out = append(out, BoltPos{v3(x, c.Y+h.Y+0.005, c.Z), v3(0, 1, 0)})
		}
	case "mounts":
		for i := 0; i < n; i++ {
			sx := 1.0
			if i%2 == 1 {
				sx = -1
			}
			sz := 1.0
			if i >= 2 {
				sz = -1
			}
			out = append(out, BoltPos{v3(c.X+sx*(h.X+0.03), c.Y-0.08, c.Z+sz*0.15), v3(sx, 0, 0)})
		}
	}
	if n == 1 && len(out) == 1 {
		// один болт — по центру выбранной грани
		b := out[0]
		switch d.Layout {
		case "top":
			b.P.X, b.P.Z = c.X, c.Z
		case "front", "back":
			b.P.X, b.P.Y = c.X, c.Y
		case "side+", "side-":
			b.P.Y, b.P.Z = c.Y, c.Z
		}
		out[0] = b
	}
	boltCache[d.ID] = out
	return out
}

// ---------- состояние ----------

type Item struct {
	P   V3      `json:"p"`
	Yaw float64 `json:"yaw"`
	Car bool    `json:"car,omitempty"` // лежит в багажнике: P и Yaw — относительно машины
}

type PartState struct {
	In      bool    `json:"in"`
	Bolts   []int   `json:"bolts"`
	Cond    float64 `json:"cond"`
	Missing bool    `json:"missing,omitempty"` // детали нет — её надо купить
	Bare    bool    `json:"bare,omitempty"`    // зачищена болгаркой до металла: ни краски, ни ржавчины
	Fresh   bool    `json:"fresh,omitempty"`   // новая или покрашена по чистому металлу: ржавчина кузова на неё не ложится
	Rust    float64 `json:"rust,omitempty"`    // своя ржавчина: осталась, когда кузов вокруг зачистили и покрасили (rust.go)
}

// CarData — всё, что относится к одной машине (проекту).
type CarData struct {
	P         map[string]*PartState   `json:"parts"`
	Items     map[string]*Item        `json:"items"`
	Oil       float64                 `json:"oil"`
	Coolant   float64                 `json:"coolant"`
	Brake     float64                 `json:"brake"`
	Fuel      float64                 `json:"fuel"`
	Battery   float64                 `json:"battery"`
	Mixture   float64                 `json:"mixture"`
	Timing    float64                 `json:"timing"`
	Temp      float64                 `json:"temp"`
	CarX      float64                 `json:"car_x"`
	CarZ      float64                 `json:"car_z"`
	CarH      float64                 `json:"car_h"`
	StandRoll float64                 `json:"stand_roll"`
	HoodOpen  float64                 `json:"hood_open"`
	TrunkOpen float64                 `json:"trunk_open"`
	DoorL     float64                 `json:"door_l"`
	DoorRL    float64                 `json:"door_rl,omitempty"` // задние двери седана
	DoorRR    float64                 `json:"door_rr,omitempty"`
	DoorR     float64                 `json:"door_r"`
	Body      string                  `json:"body"`  // sedan / pickup
	Color     [3]uint8                `json:"color"` // цвет кузова
	Name      string                  `json:"name"`
	Price     int                     `json:"price"`
	Odo       float64                 `json:"odo"`                // пробег, м
	Dent      [4]float64              `json:"dent"`               // вмятины: перед, зад, лево, право (0..1)
	Grime     float64                 `json:"grime,omitempty"`    // грязь на кузове (0..1)
	Model     string                  `json:"model,omitempty"`    // «Застава Юго», «Стоядин», «Пассат» (внешность поверх кузова)
	Customer  bool                    `json:"customer,omitempty"` // машина клиента автосервиса
	Client    string                  `json:"client,omitempty"`
	Reward    int                     `json:"reward,omitempty"`
	Issue     string                  `json:"issue,omitempty"`
	Towed     bool                    `json:"towed,omitempty"` // едет на тросе за текущей машиной
	RopeGiven bool                    `json:"rope_given,omitempty"`
	TowRear   bool                    `json:"tow_rear,omitempty"`  // трос привязан к её фаркопу (едет задом)
	Engine    string                  `json:"engine,omitempty"`    // "" — рядная четвёрка, "v8" — V-образная восьмёрка
	Nitro     float64                 `json:"nitro,omitempty"`     // сколько закиси азота в баллоне (0..1)
	VX, VZ    float64                 `json:"-"`                   // катится после толчка или удара
	Abandoned bool                    `json:"abandoned,omitempty"` // брошена у дороги, ничья
	Color2    [3]uint8                `json:"color2,omitempty"`    // цвет низа (двухцветная покраска)
	TwoTone   bool                    `json:"two_tone,omitempty"`
	Metal     bool                    `json:"metal,omitempty"`  // верх — металлик
	Metal2    bool                    `json:"metal2,omitempty"` // низ — металлик
	Simple    bool                    `json:"-"`                // упрощённая отрисовка (трафик)
	Rust      float64                 `json:"rust,omitempty"`   // ржавчина кузова (0..1)
	Frost     float64                 `json:"frost,omitempty"`  // снег и иней на машине, оставленной зимой на улице
	RustInit  bool                    `json:"rust_init,omitempty"`
	Police    bool                    `json:"-"`                // полицейская машина
	Siren     bool                    `json:"-"`                // мигалка включена
	Vise      string                  `json:"vise,omitempty"`   // что зажато в тисках: деталь или "sheet" — лист металла
	Fab       *FabJob                 `json:"fab,omitempty"`    // лист в тисках: что из него делаешь, контур маркером, пропил
	Custom    map[string][][2]float64 `json:"custom,omitempty"` // свои детали из листа: контур (нормированный)
	Zones     map[string]*BodyZone    `json:"zones,omitempty"`  // зачистка кузова болгаркой по сторонам и крыльев/капота на машине (bodysand.go)
	Washed    map[string][]byte       `json:"washed,omitempty"` // помыто губкой: клетки сторон кузова, пока машина не помыта целиком (sponge.go)
}

type State struct {
	CarData             // текущий проект
	Owned    []*CarData `json:"owned"`  // другие свои машины (во дворе)
	Market   []*CarData `json:"market"` // развалюхи на авторынке
	Canister float64    `json:"canister"`
	Money    int        `json:"money"`
	PX, PZ   float64
	PYaw     float64
	Placed   bool    `json:"placed"`
	Hunger   float64 `json:"hunger"`
	Bladder  float64 `json:"bladder"`
	Dirt     float64 `json:"dirt"`
	Food     int     `json:"food"`
	HomeInit bool    `json:"home_init"`

	Started        bool               `json:"started"`    // прошёл меню начала игры
	Difficulty     int                `json:"difficulty"` // 0 лёгкая, 1 средняя, 2 сложная
	License        bool               `json:"license"`
	NeighborHelped bool               `json:"neighbor_helped"`
	PotatoN        int                `json:"potato_n"`
	MopedX         float64            `json:"moped_x"`
	MopedZ         float64            `json:"moped_z"`
	MopedH         float64            `json:"moped_h"`
	MopedInit      bool               `json:"moped_init"`
	DrunkSold      bool               `json:"drunk_sold"`
	InjHanded      bool               `json:"inj_handed"`
	SignUp         bool               `json:"sign_up"`
	SignName       string             `json:"sign_name"`
	VanGiven       bool               `json:"van_given"`
	Abandoned      []*CarData         `json:"abandoned_cars"` // брошенные машины у дорог
	AbandonInit    bool               `json:"abandon_init"`
	MuscleSeen     bool               `json:"muscle_seen"`
	Sedan4Seen     bool               `json:"sedan4_seen"`
	WagonSeen      bool               `json:"wagon_seen"`
	SerbiaSeen     bool               `json:"serbia_seen,omitempty"` // на рынок уже привезли «Юго» и «Пассат»
	FicaSeen       bool               `json:"fica_seen,omitempty"`   // на рынок уже привезли «Фичу» (мотор сзади)
	N150Seen       bool               `json:"n150_seen,omitempty"`   // на рынок уже привезли «Торвал N 150»
	Hand           string             `json:"hand,omitempty"`        // инструмент с полки в руках: "grinder" — болгарка, "marker" — маркер
	Disc           int                `json:"disc,omitempty"`        // круг на болгарке: 0 — отрезной, 1 — лепестковый (зачистка)
	CondorSeen     bool               `json:"condor_seen,omitempty"` // на рынок уже привезли «Кондор 350»
	RepairGift     bool               `json:"repair_gift,omitempty"` // Михалыч уже починил все машины (разово)
	Account        string             `json:"account,omitempty"`     // ник игрока (аккаунт)
	SaveID         string             `json:"save_id,omitempty"`     // чьё это сохранение (хозяин аккаунта)
	News           []News             `json:"news,omitempty"`        // новости (читаются на компьютере)
	NewsDay        int                `json:"news_day,omitempty"`
	DoorsClosed    map[string]bool    `json:"doors_closed,omitempty"` // закрытые двери (ворота гаража, дом)
	Wx             int                `json:"wx,omitempty"`           // непогода: 1 — наводнение, 2 — снегопад, 3 — дождь
	WxPhase        int                `json:"wx_phase,omitempty"`     // разлив: 0 — прибывает, 1 — держится, 2 — уходит
	WxT            float64            `json:"wx_t,omitempty"`         // сколько игровых часов ещё идёт снег или дождь (держится вода)
	WxK            float64            `json:"wx_k,omitempty"`         // сила снегопада или дождя (0..1; метель — от 0.8)
	WxDay          int                `json:"wx_day,omitempty"`       // какую четверть суток уже бросали кубик (день×4 + четверть + 1)
	Month          int                `json:"month,omitempty"`        // месяц в реальной жизни, по которому идёт погода (climate.go)
	Flood          float64            `json:"flood,omitempty"`        // уровень воды (0..1)
	Snow           float64            `json:"snow,omitempty"`         // снег на земле (0..1)
	Volume         int                `json:"volume"`                 // громкость в %, по умолчанию 50
	VolumeSet      bool               `json:"volume_set"`
	JunkInit       bool               `json:"junk_init"`
	Hour           float64            `json:"hour"` // время суток, часы
	Day            int                `json:"day"`
	ClockInit      bool               `json:"clock_init"`
	Lang           string             `json:"lang,omitempty"`        // язык интерфейса: en / ru
	Bikes          []*Bike            `json:"bikes"`                 // велосипед, самокат, скейт, трицикл
	Spray          map[string]float64 `json:"spray,omitempty"`       // сколько краски осталось в баллончиках
	Wreck          *RiverWreck        `json:"river_wreck,omitempty"` // затонувшие машины на дне реки
	WreckInit      bool               `json:"wreck_init,omitempty"`
	Sunk           []*SunkCar         `json:"sunk,omitempty"`         // другие машины на дне рек (sunk.go)
	SunkInit       bool               `json:"sunk_init,omitempty"`    // давние машины уже раскиданы по дну
	SunkFound      int                `json:"sunk_found,omitempty"`   // сколько машин на дне нашёл
	SpongeWet      float64            `json:"sponge_wet,omitempty"`   // сколько воды в губке (0..1)
	SpongeGiven    bool               `json:"sponge_given,omitempty"` // ведро с губкой уже поставили в гараж
	CarpN          int                `json:"carp_n,omitempty"`       // сколько карасей поймано (для имён)
	WorldName      string             `json:"world_name,omitempty"`   // название мира (worlds.go); пусто — «Мой первый мир»
	WorldCreated   string             `json:"world_created,omitempty"`
}

const (
	OilCap     = 4.0
	CoolantCap = 6.0
	BrakeCap   = 0.5
	FuelCap    = 40.0
	CanCap     = 10.0
)

var defaultColor = [3]uint8{56, 104, 80}

func NewCarData() *CarData {
	c := &CarData{P: map[string]*PartState{}, Items: map[string]*Item{}, Battery: 0.7, Mixture: 2.0, Timing: 9, Temp: 18,
		Body: "sedan", Color: defaultColor, Name: "Усатсума"}
	c.fixup()
	return c
}

func NewState() *State {
	s := &State{CarData: *NewCarData(), Money: 400, Canister: CanCap, RepairGift: true}
	s.fixup()
	return s
}

// migrateSlicks — раньше слик ставился поверх колеса и был без болтов.
func (c *CarData) migrateSlicks() {
	for _, sd := range []string{"rl", "rr"} {
		if sl, wh := c.P["slick_"+sd], c.P["wheel_"+sd]; sl != nil && wh != nil && sl.In && wh.In {
			wh.In = false
			for i := range wh.Bolts {
				wh.Bolts[i] = 0
			}
			c.Items["wheel_"+sd] = &Item{P: c.Pose().ToWorld(V3{1.6, 0.29, -1.2})}
		}
		if sl := c.P["slick_"+sd]; sl != nil && sl.In && len(sl.Bolts) == 4 && sl.Bolts[0] == 0 && sl.Bolts[1] == 0 && sl.Bolts[2] == 0 && sl.Bolts[3] == 0 {
			for i := range sl.Bolts {
				sl.Bolts[i] = 8 // раньше у слика не было болтов — стоял «на месте»
			}
		}
	}
}

// fixup — сохранение старой версии: недостающие детали и прочее. Возвращает добавленные детали.
func (c *CarData) fixup() []string {
	defer c.migrateSlicks()
	if c.P == nil {
		c.P = map[string]*PartState{}
	}
	if c.Items == nil {
		c.Items = map[string]*Item{}
	}
	ficaStowFront(c)
	if c.Body == "" {
		c.Body = "sedan"
	}
	if c.Color == [3]uint8{} {
		c.Color = defaultColor
	}
	if c.Body == "muscle" && c.Engine == "" {
		c.Engine = "v8" // у каждой «Грозы GT» по умолчанию V8
	}
	if c.Body == "sedan" || c.Body == "muscle" || fourDoor(c.Body) || hatchBody(c.Body) {
		// вещи в багажнике лежат на коврике, а не в бензобаке
		for id, it := range c.Items {
			if it.Car && it.P.Z < -1.1 {
				if h := itemSize(id).Y / 2; it.P.Y-h < trunkFloorY {
					it.P.Y = trunkFloorY + h
				}
			}
		}
	}
	if c.Name == "" || c.Name == "Стриж 1600" {
		c.Name = "Усатсума" // главная машина игрока
	}
	installed := 0
	for id, ps := range c.P {
		if ps.In && !isGlass(id) { // стёкла стоят и у разобранной машины — по ним не судим
			installed++
		}
	}
	var added []string
	for _, d := range Parts {
		ps, ok := c.P[d.ID]
		if !ok {
			ps = &PartState{Cond: 1, Missing: d.Optional} // тюнинг и инжектор изначально не стоят
			c.P[d.ID] = ps
			added = append(added, d.ID)
		}
		if len(ps.Bolts) != d.Bolts {
			ps.Bolts = make([]int, d.Bolts)
		}
	}
	// стёкла стоят у любой машины, и у новой, и у машины из старого сохранения (раньше они
	// были частью кузова); лобовое, треснувшее от удара спереди, так и осталось в трещинах
	for _, id := range added {
		if isGlass(id) {
			c.P[id].In = true
			if id == "glass_ws" && c.Dent[0] >= 0.6 {
				c.P[id].Cond = 0.55
			}
		}
	}
	// старые сохранения: новые детали (рычаги, кулаки, крылья) уже стоят на собранной машине
	if installed > 0 {
		for _, id := range added {
			d := PartByID[id]
			side := id[len(id)-1:]
			if d.Optional {
				continue
			}
			front := d.Shape == "grille" || d.Shape == "headlight" // раньше фары и решётка были частью кузова
			if (d.Shape == "fender" && installed > 10) || front || ((strings.HasPrefix(id, "arm") || strings.HasPrefix(id, "knuckle")) && c.P["disc_f"+side] != nil && c.P["disc_f"+side].In) {
				c.P[id].In = true
				for i := range c.P[id].Bolts {
					c.P[id].Bolts[i] = d.Turns()
				}
			}
		}
	} else if len(added) < len(Parts) {
		// машина из старого сохранения разобрана целиком: фар и решётки на полках нет (их не
		// раскладывали) — пусть будут в магазине, а не потеряются невидимыми. Новая машина
		// (деталей ещё не было вовсе) сюда не попадает
		for _, id := range added {
			if d := PartByID[id]; d.Shape == "grille" || d.Shape == "headlight" {
				c.P[id].Missing = true
			}
		}
	}
	return added
}

func (s *State) fixup() {
	s.CarData.fixup()
	s.Towed = false // старые сохранения: у текущей машины мог остаться флаг троса
	ensureRope(&s.CarData)
	for _, c := range append(append(append([]*CarData{}, s.Owned...), s.Market...), s.Abandoned...) {
		c.fixup()
		ensureRope(c)
	}
	if w := s.Wreck; w != nil {
		// затонувшие машины: новые детали (фары, решётка) — на месте; стёкла — как у машины со дна
		for _, c := range []*CarData{w.Woody, w.Cop} {
			if c != nil && hasGlassID(c.fixup()) {
				knockOutGlass(c)
			}
		}
	}
	sunk := s.Sunk[:0]
	for _, sc := range s.Sunk {
		if sc != nil && sc.CD != nil { // испорченная запись в сохранении — пропускаем
			if hasGlassID(sc.CD.fixup()) {
				knockOutGlass(sc.CD)
			}
			sunk = append(sunk, sc)
		}
	}
	s.Sunk = sunk
	for _, c := range append(append([]*CarData{}, s.Market...), s.Abandoned...) {
		migrateRust(c) // ржавчина у развалюх из старых сохранений (свои машины не трогаем)
	}
	if !s.HomeInit {
		s.HomeInit = true
		s.Food = 6
		s.Hunger, s.Bladder = 20, 10
	}
	// старые сохранения: игра уже шла — меню начала не показываем
	if s.Placed && !s.Started {
		s.Started, s.License, s.Difficulty = true, true, 1
	}
}

func (c *CarData) BodyColor() color.RGBA { return color.RGBA{c.Color[0], c.Color[1], c.Color[2], 255} }

// LowerColor — цвет нижней части кузова (при двухцветной покраске).
func (c *CarData) LowerColor() color.RGBA {
	if c.TwoTone {
		return color.RGBA{c.Color2[0], c.Color2[1], c.Color2[2], 255}
	}
	return c.BodyColor()
}

func (c *CarData) LowerMetal() bool {
	if c.TwoTone {
		return c.Metal2
	}
	return c.Metal
}

func (s *CarData) In(id string) bool { ps := s.P[id]; return ps != nil && ps.In }

func (s *CarData) Tight(id string) bool {
	ps := s.P[id]
	if !ps.In {
		return false
	}
	t := PartByID[id].Turns()
	for _, b := range ps.Bolts {
		if b < t {
			return false
		}
	}
	return true
}

// Loose — 0 если затянута, 1 если все болты откручены.
func (s *CarData) Loose(id string) float64 {
	d := PartByID[id]
	ps := s.P[id]
	if !ps.In || d.Bolts == 0 {
		return 0
	}
	tot := 0
	for _, b := range ps.Bolts {
		tot += b
	}
	return 1 - float64(tot)/float64(d.Turns()*d.Bolts)
}

func (s *CarData) BoltsDone(id string) (int, int) {
	d := PartByID[id]
	n := 0
	for _, b := range s.P[id].Bolts {
		if b >= d.Turns() {
			n++
		}
	}
	return n, d.Bolts
}

func (s *CarData) AnyBoltTurned(id string) int {
	n := 0
	for _, b := range s.P[id].Bolts {
		if b > 0 {
			n++
		}
	}
	return n
}

// fuelHead — карбюратор или инжектор: стоят на одном месте, одно вместо другого.
func (s *CarData) fuelHead() string {
	if s.In("injector") {
		return "injector"
	}
	return "carburetor"
}

// Conflict — что мешает поставить деталь (карбюратор и инжектор взаимоисключают друг друга).
func (s *CarData) Conflict(id string) string {
	switch {
	case id == "injector" && s.In("carburetor"):
		return "carburetor"
	case id == "carburetor" && s.In("injector"):
		return "injector"
	// на впуске помещается один нагнетатель: классический или «Вихрь»
	case id == "supercharger" && s.In("whirlwind"):
		return "whirlwind"
	case id == "whirlwind" && s.In("supercharger"):
		return "supercharger"
	// своё антикрыло и сплиттер — вместо магазинных
	case id == "c_spoiler" && s.In("spoiler"):
		return "spoiler"
	case id == "spoiler" && s.In("c_spoiler"):
		return "c_spoiler"
	case id == "c_lip" && s.In("lip_f"):
		return "lip_f"
	case id == "lip_f" && s.In("c_lip"):
		return "c_lip"
	// драгслик ставится вместо заднего колеса
	case id == "slick_rl" && s.In("wheel_rl"):
		return "wheel_rl"
	case id == "wheel_rl" && s.In("slick_rl"):
		return "slick_rl"
	case id == "slick_rr" && s.In("wheel_rr"):
		return "wheel_rr"
	case id == "wheel_rr" && s.In("slick_rr"):
		return "slick_rr"
	}
	return ""
}

func (s *CarData) reqOK(r string) bool {
	if r == "carburetor" {
		return s.Tight("carburetor") || s.Tight("injector")
	}
	return s.Tight(r)
}

func (s *CarData) Dependents(id string) []string {
	var out []string
	for _, d := range Parts {
		if !s.P[d.ID].In {
			continue
		}
		for _, r := range d.Req {
			if r == "carburetor" && (id == "carburetor" || id == "injector") && s.fuelHead() == id {
				out = append(out, d.ID)
				break
			}
			if r == id {
				out = append(out, d.ID)
				break
			}
		}
	}
	return out
}

func (s *CarData) MissingReq(id string) []string {
	if s.P[id].Missing || s.Conflict(id) != "" {
		return []string{id} // детали нет или место занято
	}
	var out []string
	for _, r := range PartByID[id].Req {
		if !s.reqOK(r) {
			out = append(out, r)
		}
	}
	return out
}

func (s *CarData) Install(id string) {
	ps := s.P[id]
	ps.In = true
	for i := range ps.Bolts {
		ps.Bolts[i] = 0
	}
	delete(s.Items, id)
}

func (s *CarData) Remove(id string) {
	ps := s.P[id]
	ps.In = false
	for i := range ps.Bolts {
		ps.Bolts[i] = 0
	}
}

// DetachTree снимает деталь и всё, что на ней держится. Возвращает id.
func (s *CarData) DetachTree(id string) []string {
	var ids []string
	for _, dep := range s.Dependents(id) {
		ids = append(ids, s.DetachTree(dep)...)
	}
	if s.P[id].In {
		s.Remove(id)
		ids = append(ids, id)
	}
	return ids
}

func (s *CarData) InstalledCount() (inst, tight int) {
	for _, d := range Parts {
		if s.P[d.ID].In {
			inst++
			if s.Tight(d.ID) {
				tight++
			}
		}
	}
	return
}

func names(ids []string) string {
	var n []string
	for _, id := range ids {
		n = append(n, "«"+PartByID[id].Name+"»")
	}
	return strings.Join(n, ", ")
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func sign(v float64) float64 {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

func approach(v, target, step float64) float64 {
	if v < target {
		return math.Min(v+step, target)
	}
	return math.Max(v-step, target)
}

// boltScale — во сколько раз крупнее рисовать болты детали (КПП — очень заметные).
func boltScale(id string) float64 {
	if id == "gearbox" {
		return 2.0
	}
	return 1
}
