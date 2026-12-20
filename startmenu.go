package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Меню начала игры: выбор сложности и экзамен на права.

const (
	menuNone = iota
	menuDifficulty
	menuExam
	menuExamResult
)

type examQ struct {
	Q       string
	Answers []string
	Right   int
}

var examQuestions = []examQ{
	{"Что нужно выжать перед переключением передачи?", []string{"Педаль тормоза", "Педаль сцепления", "Педаль газа"}, 1},
	{"Какая скорость разрешена в населённом пункте?", []string{"60 км/ч", "90 км/ч", "110 км/ч"}, 0},
	{"Что означает красный сигнал светофора?", []string{"Можно ехать быстрее", "Движение запрещено", "Можно повернуть направо"}, 1},
	{"Загорелась лампа давления масла. Что делать?", []string{"Ехать дальше", "Включить радио погромче", "Остановиться, заглушить мотор и проверить масло"}, 2},
	{"Можно ли садиться за руль нетрезвым?", []string{"Нельзя", "Можно, если недалеко", "Только ночью"}, 0},
	{"Зачем нужен ручной тормоз?", []string{"Чтобы машина не укатилась на стоянке", "Чтобы быстрее разгоняться", "Он ни для чего не нужен"}, 0},
	{"Кто уступает на нерегулируемом перекрёстке равнозначных дорог?", []string{"Тот, у кого помеха справа", "Тот, кто едет медленнее", "Никто"}, 0},
}

var difficulties = []struct {
	Name, Desc string
}{
	{"Лёгкая", "Двигатель уже собран на стенде. 1200 марок. Голод и нужда растут медленнее, детали реже отваливаются."},
	{"Средняя", "Всю машину надо собрать самому, все детали в гараже. 400 марок."},
	{"Сложная", "Многих деталей нет — их придётся покупать на заправке. 250 марок. Голод растёт быстрее."},
}

func (gm *Game) menuButton(i int, y0 float64) (x, y, w, h float64) {
	w, h = 820, 64
	return ScreenW/2 - w/2, y0 + float64(i)*78, w, h
}

func mouseIn(x, y, w, h float64) bool {
	m := rl.GetMousePosition()
	return float64(m.X) >= x && float64(m.X) <= x+w && float64(m.Y) >= y && float64(m.Y) <= y+h
}

func (gm *Game) updateMenu() {
	click := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	numKey := -1
	for i, k := range []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree} {
		if rl.IsKeyPressed(k) {
			numKey = i
		}
	}
	switch gm.menu {
	case menuWorlds:
		gm.updateWorlds()
	case menuServers:
		gm.updateServers()
	case menuRegister:
		gm.updateRegister()
	case menuDifficulty:
		for i := range difficulties {
			x, y, w, h := gm.menuButton(i, ScreenH/2-90)
			if (click && mouseIn(x, y, w, h)) || numKey == i {
				gm.diffChoice = i
				gm.menu = menuExam
				gm.examOrder = rand.Perm(len(examQuestions))[:5]
				gm.examIdx, gm.examRight = 0, 0
				gm.snd.Click(2)
			}
		}
	case menuExam:
		q := examQuestions[gm.examOrder[gm.examIdx]]
		for i := range q.Answers {
			x, y, w, h := gm.menuButton(i, ScreenH/2-70)
			if (click && mouseIn(x, y, w, h)) || numKey == i {
				if i == q.Right {
					gm.examRight++
				}
				gm.examIdx++
				gm.snd.Click(1)
				if gm.examIdx >= len(gm.examOrder) {
					gm.menu = menuExamResult
				}
				return
			}
		}
	case menuExamResult:
		x, y, w, h := gm.menuButton(0, ScreenH/2+40)
		if (click && mouseIn(x, y, w, h)) || rl.IsKeyPressed(rl.KeyEnter) {
			if gm.examRight >= 4 {
				gm.startNewGame(gm.diffChoice)
				gm.menu = menuNone
			} else {
				gm.examOrder = rand.Perm(len(examQuestions))[:5]
				gm.examIdx, gm.examRight = 0, 0
				gm.menu = menuExam
			}
		}
	}
}

func (gm *Game) drawMenu() {
	if gm.menu == menuRegister {
		gm.drawRegister()
		return
	}
	if gm.menu == menuWorlds {
		gm.drawWorlds()
		return
	}
	if gm.menu == menuServers {
		gm.drawServers()
		return
	}
	rect(0, 0, ScreenW, ScreenH, color.RGBA{8, 10, 14, 215})
	title := color.RGBA{240, 210, 120, 255}
	drawBtn := func(i int, y0 float64, label string, sub string) {
		x, y, w, h := gm.menuButton(i, y0)
		bg := color.RGBA{40, 42, 48, 240}
		if mouseIn(x, y, w, h) {
			bg = color.RGBA{180, 140, 50, 250}
		}
		rect(x, y, w, h, bg)
		rl.DrawRectangleLines(int32(x), int32(y), int32(w), int32(h), color.RGBA{200, 180, 100, 255})
		if sub == "" {
			txtC(label, x+w/2, y+20, 22, color.RGBA{250, 250, 250, 255})
		} else {
			txt(label, x+16, y+8, 22, color.RGBA{250, 250, 250, 255})
			txt(sub, x+16, y+38, 14, color.RGBA{215, 215, 205, 255})
		}
	}
	switch gm.menu {
	case menuDifficulty:
		lr := math.Min(62, ScreenH*0.07)
		drawLogo(ScreenW/2, ScreenH/2-200-lr*1.3, lr)
		txtC("Новая игра. Выбери сложность:", ScreenW/2, ScreenH/2-150, 22, colInfo)
		for i, d := range difficulties {
			drawBtn(i, ScreenH/2-90, fmt.Sprintf("%d. %s", i+1, d.Name), d.Desc)
		}
	case menuExam:
		q := examQuestions[gm.examOrder[gm.examIdx]]
		txtC("ЭКЗАМЕН НА ПРАВА", ScreenW/2, ScreenH/2-230, 40, title)
		txtC(fmt.Sprintf("Вопрос %d из %d", gm.examIdx+1, len(gm.examOrder)), ScreenW/2, ScreenH/2-170, 18, colInfo)
		txtC(q.Q, ScreenW/2, ScreenH/2-130, 24, color.RGBA{255, 255, 255, 255})
		for i, a := range q.Answers {
			drawBtn(i, ScreenH/2-70, fmt.Sprintf("%d. %s", i+1, a), "")
		}
		txtC("Кликни ответ или нажми 1 / 2 / 3", ScreenW/2, ScreenH/2+180, 16, color.RGBA{170, 170, 170, 255})
	case menuExamResult:
		if gm.examRight >= 4 {
			txtC("ЭКЗАМЕН СДАН!", ScreenW/2, ScreenH/2-150, 44, colGood)
			txtC(fmt.Sprintf("Правильных ответов: %d из %d. Права категории B получены.", gm.examRight, len(gm.examOrder)), ScreenW/2, ScreenH/2-70, 22, colInfo)
			drawBtn(0, ScreenH/2+40, "Начать игру", "")
		} else {
			txtC("НЕ СДАЛ", ScreenW/2, ScreenH/2-150, 44, colBad)
			txtC(fmt.Sprintf("Правильных ответов: %d из %d, а нужно хотя бы 4.", gm.examRight, len(gm.examOrder)), ScreenW/2, ScreenH/2-70, 22, colInfo)
			drawBtn(0, ScreenH/2+40, "Пересдать", "")
		}
	}
}

// startNewGame — раскладка гаража по выбранной сложности.
func (gm *Game) startNewGame(diff int) {
	s := gm.st
	w := gm.world
	s.Difficulty = diff
	s.License = true
	s.Money = []int{1200, 400, 250}[diff]
	rng := rand.New(rand.NewSource(rand.Int63()))
	switch diff {
	case 0: // двигатель уже собран на стенде
		for pass := 0; pass < 60; pass++ {
			for _, d := range Parts {
				if d.View == ViewEngine && !s.In(d.ID) && len(s.MissingReq(d.ID)) == 0 {
					s.Install(d.ID)
					for i := range s.P[d.ID].Bolts {
						s.P[d.ID].Bolts[i] = d.Turns()
					}
				}
			}
		}
	case 2: // многих деталей нет
		var pool []string
		for _, d := range Parts {
			if d.ID != "block" && !d.Optional && !isGlass(d.ID) { // стёкла на месте
				pool = append(pool, d.ID)
			}
		}
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		for _, id := range pool[:16] {
			s.P[id].Missing = true
		}
		s.Battery = 0.4
	}
	w.LayoutItems(s)
	gm.parkInGarage()
	s.CarX, s.CarZ, s.CarH = gm.car.X, gm.car.Z, gm.car.H
	s.PX, s.PZ, s.PYaw = w.G.X+1.5, w.G.Z-2.5, math.Pi
	gm.px, gm.pz, gm.yaw = s.PX, s.PZ, s.PYaw
	s.Market = genMarket(w, rng.Int63())
	s.Placed, s.Started = true, true
	gm.giveVan()
	gm.Good("Права получены! Сложность: " + difficulties[diff].Name + ". H — справка.")
	if diff == 2 {
		gm.Msg("Каких-то деталей в гараже нет — смотри магазин на заправке (B)")
	}
	gm.save()
}

func (gm *Game) needsRate() float64 { return []float64{0.6, 1, 1.3}[gm.st.Difficulty] }
func (gm *Game) looseRate() float64 { return []float64{0.5, 1, 1.2}[gm.st.Difficulty] }
