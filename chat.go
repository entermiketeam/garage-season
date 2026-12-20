package main

import (
	"image/color"
	"math"
	"strings"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Чат в сетевой игре. T — открыть строку ввода, Enter — отправить, Esc — закрыть (пока
// пишешь, ты стоишь на месте — как в паузе). Сообщение гостя идёт хозяину сервера, хозяин
// показывает его у себя и рассылает остальным гостям; сообщение хозяина — всем гостям.
// Подпись (ник) ставит хозяин — по тому, кто подключился, так что чужим ником (Mike228)
// не подпишешься. Новые сообщения висят слева внизу и через несколько секунд гаснут;
// открыл чат — видна вся недавняя переписка. Эвакуатор, который был на T, теперь на Y
// (в одиночной игре T по старой памяти тоже его вызывает).

const (
	chatMax  = 100  // букв в сообщении
	chatKeep = 50   // сколько сообщений помнить
	chatShow = 10.0 // секунд висит новое сообщение, пока чат закрыт
)

type chatLine struct {
	Name, Text string
	Mine       bool    // своё
	At         float64 // gm.chatClock, когда пришло
}

// chatRune — такую букву можно напечатать в чате (её есть чем нарисовать).
func chatRune(r rune) bool {
	if (r >= 32 && r < 127) || (r >= 0x400 && r <= 0x45F) {
		return true
	}
	return strings.ContainsRune("°·—–−«»…←↑→↓№×", r)
}

// cleanChat — текст сообщения: без непечатаемого и лишних пробелов, не длиннее chatMax.
func cleanChat(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsSpace(r) {
			r = ' '
		}
		if !chatRune(r) {
			continue
		}
		if n >= chatMax {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// towPressed — вызвать эвакуатор: Y (в одиночной игре по старой памяти и T; в сетевой T — чат).
func (gm *Game) towPressed() bool {
	return rl.IsKeyPressed(rl.KeyY) || (gm.net == nil && rl.IsKeyPressed(rl.KeyT))
}

// openChat — T в сетевой игре.
func (gm *Game) openChat() {
	if gm.net == nil {
		return
	}
	gm.chatOn, gm.chatInput, gm.chatFresh = true, "", true
}

func (gm *Game) closeChat() { gm.chatOn, gm.chatInput = false, "" }

// addChat — сообщение в переписку.
func (gm *Game) addChat(name, text string, mine bool) {
	gm.chat = append(gm.chat, chatLine{Name: name, Text: text, Mine: mine, At: gm.chatClock})
	if len(gm.chat) > chatKeep {
		gm.chat = gm.chat[len(gm.chat)-chatKeep:]
	}
	if !mine {
		gm.snd.Click(1)
	}
}

// sendChat — своё сообщение всем на сервере. false — отправлять нечего или некому.
func (gm *Game) sendChat(text string) bool {
	n := gm.net
	text = cleanChat(text)
	if n == nil || text == "" {
		return false
	}
	name := gm.myNick()
	if n.host {
		m := &netMsg{T: "chat", Name: name, Text: text}
		for _, p := range n.peers {
			p.send(m)
		}
	} else {
		if len(n.peers) == 0 {
			gm.Warn("Ещё не подключились к серверу — сообщение не отправлено")
			return false
		}
		n.peers[0].send(&netMsg{T: "chat", Text: text}) // подпишет хозяин
	}
	gm.addChat(name, text, true)
	return true
}

// netChat — пришло сообщение чата. Хозяин подписывает его ником гостя и рассылает
// остальным; гость просто показывает.
func (gm *Game) netChat(p *peer, m *netMsg) {
	n := gm.net
	text := cleanChat(m.Text)
	if text == "" {
		return
	}
	if n.host {
		if p.name == "" {
			return // ещё не представился
		}
		gm.addChat(p.name, text, false)
		relay := &netMsg{T: "chat", Name: p.name, Text: text}
		for _, o := range n.peers {
			if o != p {
				o.send(relay)
			}
		}
		return
	}
	name := shortName(cleanChat(m.Name), 16)
	if name == "" {
		name = "?"
	}
	gm.addChat(name, text, false)
}

// chatType — напечатанное в строке чата (отдельно от raylib, чтобы проверялось тестами).
func (gm *Game) chatType(s string) {
	for _, r := range s {
		if len([]rune(gm.chatInput)) < chatMax && chatRune(r) {
			gm.chatInput += string(r)
		}
	}
}

func (gm *Game) updateChat() {
	if gm.net == nil {
		gm.closeChat() // сетевая игра закончилась
		return
	}
	if gm.chatFresh {
		// буква T, которой открыли чат, в сообщение не попадает
		gm.chatFresh = false
		for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		}
		return
	}
	for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		gm.chatType(string(rune(r)))
	}
	if (rl.IsKeyPressed(rl.KeyBackspace) || rl.IsKeyPressedRepeat(rl.KeyBackspace)) && gm.chatInput != "" {
		rs := []rune(gm.chatInput)
		gm.chatInput = string(rs[:len(rs)-1])
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		gm.closeChat()
		return
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		gm.sendChat(gm.chatInput)
		gm.closeChat()
	}
}

// ---------- экран ----------

// chatBox — строка ввода (над подсказками внизу слева, чтобы не лезть на приборы машины).
func chatBox() (x, y, w, h float64) {
	return 16, ScreenH - 186, math.Min(720, ScreenW-32), 36
}

// wrapRaw — разбить текст на строки не шире w (по словам; слишком длинное слово — по буквам).
func wrapRaw(s string, size, w float64) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		try := word
		if line != "" {
			try = line + " " + word
		}
		if txtRawW(try, size) <= w {
			line = try
			continue
		}
		if line != "" {
			out = append(out, line)
		}
		for txtRawW(word, size) > w {
			rs := []rune(word)
			k := len(rs) - 1
			for k > 1 && txtRawW(string(rs[:k]), size) > w {
				k--
			}
			out = append(out, string(rs[:k]))
			word = string(rs[k:])
		}
		line = word
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// chatNameCol — ник разработчика золотой (как над головой), свой — зелёный, чужой — голубой.
func chatNameCol(l chatLine) color.RGBA {
	switch {
	case isDevName(l.Name):
		return color.RGBA{255, 215, 90, 255}
	case l.Mine:
		return color.RGBA{150, 230, 150, 255}
	}
	return color.RGBA{140, 200, 255, 255}
}

func (gm *Game) drawChat() {
	if !gm.chatOn && len(gm.chat) == 0 {
		return
	}
	bx, by, bw, bh := chatBox()
	const size, lh = 18.0, 23.0
	type row struct {
		name, text string
		col        color.RGBA
		a          float64
		indent     float64
	}
	var rows []row
	from := len(gm.chat) - 12
	if from < 0 {
		from = 0
	}
	for _, l := range gm.chat[from:] {
		age := gm.chatClock - l.At
		if !gm.chatOn && age >= chatShow {
			continue
		}
		a := 1.0
		if !gm.chatOn {
			a = clamp((chatShow-age)/1.5, 0, 1) // последние полторы секунды — гаснет
		}
		name := l.Name + ": "
		nw := txtRawW(name, size)
		for i, t := range wrapRaw(l.Text, size, bw-24-nw) {
			r := row{text: t, col: chatNameCol(l), a: a, indent: nw}
			if i == 0 {
				r.name = name
			}
			rows = append(rows, r)
		}
	}
	keep := 8
	if gm.chatOn {
		keep = 14
	}
	if len(rows) > keep {
		rows = rows[len(rows)-keep:]
	}
	y := by - 6 - lh*float64(len(rows))
	if gm.chatOn && len(rows) > 0 {
		rect(bx, y-4, bw, lh*float64(len(rows))+6, color.RGBA{0, 0, 0, 120})
	}
	for _, r := range rows {
		if !gm.chatOn {
			rect(bx, y-1, r.indent+txtRawW(r.text, size)+16, lh-1, color.RGBA{0, 0, 0, uint8(130 * r.a)})
		}
		if r.name != "" {
			txtRaw(r.name, bx+8, y+1, size, withA(r.col, uint8(255*r.a)))
		}
		txtRaw(r.text, bx+8+r.indent, y+1, size, withA(color.RGBA{240, 240, 240, 255}, uint8(255*r.a)))
		y += lh
	}
	if !gm.chatOn {
		return
	}
	gold := color.RGBA{240, 210, 120, 255}
	rect(bx, by, bw, bh, color.RGBA{14, 16, 22, 235})
	rl.DrawRectangleLines(int32(bx), int32(by), int32(bw), int32(bh), color.RGBA{200, 180, 100, 255})
	txtB("Чат:", bx+10, by+7, 20, gold)
	tx := bx + 10 + float64(rl.MeasureTextEx(fontBold, tr("Чат:"), 20, 0).X) + 10
	maxW := bw - (tx - bx) - 12
	cursor := ""
	if int(rl.GetTime()*2)%2 == 0 {
		cursor = "|"
	}
	if gm.chatInput == "" {
		txtRaw(cursor, tx, by+7, 20, color.RGBA{250, 250, 250, 255})
		txt("напиши — увидят все на сервере", tx+10, by+9, 17, color.RGBA{120, 122, 128, 255})
	} else {
		shown := gm.chatInput
		for txtRawW(shown+"|", 20) > maxW && len([]rune(shown)) > 1 {
			shown = string([]rune(shown)[1:]) // длинное — видно конец, который сейчас пишешь
		}
		txtRaw(shown+cursor, tx, by+7, 20, color.RGBA{250, 250, 250, 255}) // что напечатал — то и видно, без перевода
	}
	if ScreenW > 1100 {
		txt("Enter — отправить · Esc — закрыть", bx+bw+12, by+10, 15, color.RGBA{200, 200, 204, 255})
	}
}
