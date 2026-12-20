package main

import (
	"image/color"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Окно ввода текста поверх игры: описание аккаунта, ник второго аккаунта, сумма взятки.
// Enter — готово, Esc — отмена. Если OK вернул текст ошибки — окно остаётся и показывает её.

type textPrompt struct {
	Title, Hint string
	Text        string
	Digits      bool // только цифры (сумма)
	Nick        bool // буквы, цифры, пробел, _ и - (как при регистрации)
	Addr        bool // адрес сервера: латиница, цифры, точка, двоеточие, дефис
	Max         int
	Err         string
	OK          func(string) string
	fresh       bool
}

// askText — открыть окно ввода.
func (gm *Game) askText(p *textPrompt) {
	if p.Max == 0 {
		p.Max = 40
	}
	p.fresh = true
	gm.prompt = p
}

// promptChar — можно ли напечатать этот символ.
func (p *textPrompt) allowed(r rune) bool {
	switch {
	case p.Digits:
		return r >= '0' && r <= '9'
	case p.Nick:
		return unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '_' || r == '-'
	case p.Addr:
		return r == '.' || r == ':' || r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
	}
	return unicode.IsPrint(r)
}

// typeText — добавить напечатанное (отдельно от raylib, чтобы проверялось тестами).
func (p *textPrompt) typeText(s string) {
	for _, r := range s {
		if len([]rune(p.Text)) < p.Max && p.allowed(r) {
			p.Text += string(r)
		}
	}
}

// submit — Enter: true — окно закрылось.
func (gm *Game) submitPrompt() bool {
	p := gm.prompt
	if p == nil {
		return true
	}
	msg := ""
	if p.OK != nil {
		msg = p.OK(p.Text)
	}
	if msg != "" {
		p.Err = msg
		gm.snd.Click(6)
		return false
	}
	gm.prompt = nil
	if gm.lm != nil {
		gm.lm.Items = gm.lm.Build() // меню под окном — со свежими строчками
		if gm.lm.Sel >= len(gm.lm.Items) {
			gm.lm.Sel = len(gm.lm.Items) - 1
		}
	}
	return true
}

func (gm *Game) updatePrompt() {
	p := gm.prompt
	if p.fresh {
		// буквы, нажатые до открытия окна (R, Enter в меню), не печатаем
		p.fresh = false
		for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		}
		return
	}
	for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		p.typeText(string(rune(r)))
	}
	if (rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace)) && p.Text != "" {
		rs := []rune(p.Text)
		p.Text = string(rs[:len(rs)-1])
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		gm.prompt = nil
		return
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		gm.submitPrompt()
	}
}

func (gm *Game) drawPrompt() {
	p := gm.prompt
	rect(0, 0, ScreenW, ScreenH, color.RGBA{10, 12, 18, 225})
	txtC(p.Title, ScreenW/2, ScreenH/2-130, 32, color.RGBA{240, 210, 120, 255})
	if p.Hint != "" {
		txtC(p.Hint, ScreenW/2, ScreenH/2-80, 18, colInfo)
	}
	w := 620.0
	x, y := ScreenW/2-w/2, ScreenH/2-40
	rect(x, y, w, 54, color.RGBA{40, 44, 54, 255})
	rl.DrawRectangleLines(int32(x), int32(y), int32(w), 54, color.RGBA{200, 180, 100, 255})
	cursor := ""
	if int(rl.GetTime()*2)%2 == 0 {
		cursor = "|"
	}
	txtRaw(p.Text+cursor, x+16, y+12, 28, color.RGBA{250, 250, 250, 255}) // что напечатал — то и видно, без перевода
	txtC("Enter — готово · Esc — отмена", ScreenW/2, y+68, 18, color.RGBA{180, 180, 180, 255})
	if p.Err != "" {
		txtC(p.Err, ScreenW/2, y+98, 20, colBad)
	}
}
