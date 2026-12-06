package main

import "image/color"

// Морда машины: решётка радиатора и фары — отдельные детали (снимаются ключом, продаются в
// магазине). Но у каждой модели они свои, поэтому рисует их тот же код, что и морду:
//   - кузов (drawBody) рисует морду без решётки и фар, а на месте снятых — пустые гнёзда;
//   - деталь (drawPartFor) рисует только свой кусок морды — на машине, на полу, в руках.

// frontOnly — что сейчас рисуем: "" — кузов, иначе id детали морды (grille, headlight_l/r).
var frontOnly string

// lampID — фара на стороне sx (+x — левая сторона машины).
func lampID(sx float64) string {
	if sx > 0 {
		return "headlight_l"
	}
	return "headlight_r"
}

// isFrontPart — деталь морды (рисуется кодом морды своей модели).
func isFrontPart(d *PartDef) bool { return d.Shape == "grille" || d.Shape == "headlight" }

// frontGroup — кусок морды, принадлежащий детали id: рисуется, только когда рисуем саму эту
// деталь; у кузова на месте снятой детали — hole (пустое гнездо, может быть nil).
func frontGroup(cd *CarData, id string, f, hole func()) {
	switch {
	case frontOnly == id:
		f()
	case frontOnly == "" && hole != nil && !cd.In(id):
		hole()
	}
}

// frontLamp — фара на стороне sx.
func frontLamp(cd *CarData, sx float64, f, hole func()) { frontGroup(cd, lampID(sx), f, hole) }

// frontBody — кусок морды, который остаётся на кузове (рамки, поворотники, значки).
func frontBody(f func()) {
	if frontOnly == "" {
		f()
	}
}

// frontWear — ржавчина хрома морды: у кузова — как у машины, у детали — своя (новая или
// снятая с другой машины может быть чище).
func frontWear(cd *CarData, k float64) float64 {
	if frontOnly != "" {
		return curPartWear * k / 0.8 // partRust уже ×0.8
	}
	return cd.Rust * k
}

var cSocket = color.RGBA{14, 14, 16, 255} // пустое гнездо снятой фары

// socketBox — гнездо прямоугольной фары: тёмная ниша в панели.
func socketBox(min, max V3) {
	drawBoxMM(V3{min.X, min.Y, 2.022}, V3{max.X, max.Y, 2.034}, cSocket)
}

// socketRound — гнездо круглой фары.
func socketRound(c V3, r float64) {
	drawCyl(V3{c.X, c.Y, 2.028}, 'z', r, 0.012, cSocket, 18)
}

// drawFrontFor — морда модели (в координатах машины): решётка с тёмной подложкой, фары,
// поворотники. Что именно — решает frontOnly.
func drawFrontFor(cd *CarData) {
	// подложка решётки: без решётки — проём, за ним виден радиатор
	if !rearEngine(cd) { // у «Фичи» спереди нет радиатора — нет и проёма
		frontGroup(cd, "grille", func() {
			drawBoxMM(V3{-0.36, 0.45, 2.01}, V3{0.36, 0.78, 2.03}, color.RGBA{30, 30, 30, 255})
		}, nil)
	}
	switch {
	case cd.Body == "muscle":
		drawMuscleFront(cd)
	case longBed(cd):
		drawN150Front(cd)
	case isUte(cd):
		drawCondorFront(cd)
	case cd.Model != "":
		drawModelFront(cd) // «Юго», «Стоядин», «Пассат», «Пайнвуд»
	default:
		// фары стоят на передней панели и при ударе уходят назад вместе с ней;
		// у каждого кузова свои: круглые, прямоугольные, квадратные, сдвоенные
		drawStockFront(cd)
	}
}

// drawFrontPart — деталь морды d (в координатах машины).
func drawFrontPart(cd *CarData, d *PartDef) {
	frontOnly = d.ID
	defer func() { frontOnly = "" }()
	drawFrontFor(cd)
}
