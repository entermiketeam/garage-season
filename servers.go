package main

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"strings"
	"syscall"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Экран «Серверы» (пауза → «Серверы — игра с другом») — как экран миров. Сверху две
// кнопки: «Создать сервер» (придумываешь название — его увидят друзья) и «Подключиться к
// серверу» (к тому, что выбран в списке). Внизу — список серверов в твоей сети: он
// обновляется сам, пока экран открыт (lan.go). Создал сервер или подключился к другу —
// внизу он сам (кто в гостях, адрес), а кнопки сверху — «Остановить сервер» / «Отключиться».

const (
	menuServers   = 102
	serverNameMax = 24
)

var serverPort = netPort // на каком порту создаётся сервер (тесты подменяют: 0 — любой свободный)

type serversUI struct {
	list    []lanServer
	sel     int    // выбранный сервер
	selID   string // он же по ID: список обновляется сам, а выбор остаётся на своём сервере
	top     int
	wheel   float64
	msg     string // уже на языке игры
	msgBad  bool
	clickID string // двойной клик по серверу — подключиться
	clickAt time.Time
}

// ---------- действия ----------

// openServers — экран серверов (из паузы).
func (gm *Game) openServers() {
	gm.serversUI = serversUI{sel: -1}
	gm.lm, gm.help, gm.paused = nil, false, false
	gm.menu = menuServers
	gm.lanT = 0
	gm.refreshServers()
}

// closeServers — назад в паузу.
func (gm *Game) closeServers() {
	gm.menu = menuNone
	gm.paused = true
}

// leaveServers — сразу в игру (сервер создан, подключаемся).
func (gm *Game) leaveServers() {
	gm.menu = menuNone
	gm.paused = false
}

// refreshServers — свежий список; выбор остаётся на том же сервере, а первый
// появившийся сервер выбирается сам — остаётся нажать «Подключиться к серверу».
func (gm *Game) refreshServers() {
	u := &gm.serversUI
	u.list = nil
	if gm.lan != nil && gm.net == nil {
		u.list = gm.lan.servers()
	}
	u.sel = -1
	for i, s := range u.list {
		if s.ID == u.selID {
			u.sel = i
		}
	}
	if u.sel < 0 && len(u.list) > 0 {
		u.pick(0)
	}
	u.keepVisible()
}

func (u *serversUI) pick(i int) {
	if i >= 0 && i < len(u.list) {
		u.sel, u.selID = i, u.list[i].ID
	}
}

// selected — выбранный сервер (nil — не выбран).
func (u *serversUI) selected() *lanServer {
	if u.sel < 0 || u.sel >= len(u.list) {
		return nil
	}
	return &u.list[u.sel]
}

func (u *serversUI) keepVisible() {
	vis := serversVisible()
	if u.sel >= 0 && u.sel < u.top {
		u.top = u.sel
	}
	if u.sel >= u.top+vis {
		u.top = u.sel - vis + 1
	}
	if max := len(u.list) - vis; u.top > max {
		u.top = max
	}
	if u.top < 0 {
		u.top = 0
	}
}

// defaultServerName — прошлое название сервера или «Сервер <ник>».
func (gm *Game) defaultServerName() string {
	if gm.accounts != nil && gm.accounts.Server != "" {
		return gm.accounts.Server
	}
	if gm.myNick() == "Игрок" { // ещё без аккаунта
		return tr("Мой сервер")
	}
	return shortName(tr("Сервер ")+gm.myNick(), serverNameMax)
}

// askNewServer — придумать серверу название.
func (gm *Game) askNewServer() {
	if gm.net != nil {
		return
	}
	gm.askText(&textPrompt{Title: "Новый сервер", Hint: "Как назовём? Это название друзья увидят в списке серверов", Text: gm.defaultServerName(), Max: serverNameMax, OK: gm.createServer})
}

// createServer — создать сервер с этим названием и вернуться в игру.
// Возвращает текст ошибки ("" — готово).
func (gm *Game) createServer(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Придумай серверу название"
	}
	if len([]rune(name)) > serverNameMax {
		return fmt.Sprintf("Название — не длиннее %d букв", serverNameMax)
	}
	if gm.net != nil {
		return "Ты уже в сетевой игре"
	}
	gm.lanStop() // хозяин сервера чужие серверы не ищет
	if err := gm.netStartHost(serverPort); err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return "Порт 28228 занят — может, сервер уже создан в другом окне игры"
		}
		return "Сервер не запустился: " + err.Error()
	}
	n := gm.net
	n.srvName = name
	if n.lanHost != nil {
		n.lanHost.setAd(gm.lanAdvert()) // в списке у друзей — сразу с названием
	}
	if db := gm.accounts; db != nil && db.Server != name {
		db.Server = name // в следующий раз — то же название
		db.save()
	}
	gm.leaveServers()
	if n.lanHost != nil {
		gm.Good("Сервер создан! Друг увидит его в списке: пауза → «Серверы»")
	} else {
		gm.Good("Сервер создан! Скажи другу свой адрес — он на экране серверов")
	}
	return ""
}

// joinServer — подключиться к серверу из списка.
func (gm *Game) joinServer(s lanServer) {
	u := &gm.serversUI
	if s.Ver != netVersion {
		u.msg, u.msgBad = tr("У этого сервера другая версия игры — обновитесь оба"), true
		gm.snd.Click(6)
		return
	}
	if gm.net != nil {
		return
	}
	gm.lanStop()
	gm.netConnectTo(s.Addr, s.Name, s.Host)
	gm.leaveServers()
}

// askServerAddr — подключиться по адресу (сервер в другой сети, его нет в списке).
func (gm *Game) askServerAddr() {
	if gm.net != nil {
		return
	}
	gm.askText(&textPrompt{Title: "Подключиться по адресу", Hint: "Адрес сервера — он есть у друга на экране серверов (например 192.168.1.5)", Text: gm.netLastAddr, Max: 60, Addr: true, OK: func(a string) string {
		a = strings.TrimSpace(a)
		if a == "" {
			return "Введи адрес сервера"
		}
		if gm.net != nil {
			return "Ты уже в сетевой игре"
		}
		gm.netLastAddr = a
		gm.lanStop()
		gm.netConnect(a)
		gm.leaveServers()
		return ""
	}})
}

func (gm *Game) stopServer() {
	if gm.netHost() {
		gm.netStop("")
		gm.Msg("Сервер остановлен")
	}
}

func (gm *Game) disconnectServer() {
	if gm.netGuest() {
		gm.netStop("")
		gm.Msg("Ты снова в своей игре")
	}
}

// srvBtn — большая кнопка сверху экрана.
type srvBtn struct {
	label string
	on    bool
	why   string // нажали, а она выключена — почему
	hot   color.RGBA
	do    func()
}

var (
	hotGold  = color.RGBA{190, 145, 50, 250}
	hotGreen = color.RGBA{70, 140, 70, 250}
	hotRed   = color.RGBA{170, 60, 50, 250}
)

// serverTopButtons — что делают две кнопки сверху: не в сетевой игре — создать сервер и
// подключиться к выбранному; свой сервер — остановить; в гостях — отключиться.
func (gm *Game) serverTopButtons() (left, right srvBtn) {
	u := &gm.serversUI
	switch {
	case gm.netHost():
		left = srvBtn{"Остановить сервер", true, "", hotRed, gm.stopServer}
		right = srvBtn{"Подключиться к серверу", false, "Сначала останови свой сервер", hotGreen, nil}
	case gm.netGuest():
		left = srvBtn{"+ Создать сервер", false, "Сначала отключись от сервера", hotGold, nil}
		right = srvBtn{"Отключиться", true, "", hotRed, gm.disconnectServer}
	default:
		left = srvBtn{"+ Создать сервер", true, "", hotGold, gm.askNewServer}
		s := u.selected()
		why := "Сначала выбери сервер в списке внизу"
		if s != nil && s.Ver != netVersion {
			why = "У этого сервера другая версия игры — обновитесь оба"
		}
		right = srvBtn{"Подключиться к серверу", s != nil && s.Ver == netVersion, why, hotGreen, func() {
			if s := u.selected(); s != nil {
				gm.joinServer(*s)
			}
		}}
	}
	return
}

func (gm *Game) pressServerBtn(b srvBtn) {
	u := &gm.serversUI
	if !b.on {
		u.msg, u.msgBad = tr(b.why), true
		gm.snd.Click(6)
		return
	}
	u.msg = ""
	gm.snd.Click(2)
	b.do()
}

// serverLine — чей сервер, какой мир, сколько гостей (уже на языке игры; ники и
// названия — как есть).
func serverLine(s lanServer) string {
	var parts []string
	if s.Host != "" {
		parts = append(parts, tr("хозяин ")+s.Host)
	}
	if s.World != "" {
		parts = append(parts, tr("мир «")+s.World+"»")
	}
	parts = append(parts, tr(guestsText(s.Guests)))
	return strings.Join(parts, " · ")
}

// serversEmpty — что написать, пока в списке пусто (заголовок и подсказка).
func (gm *Game) serversEmpty() (string, string) {
	switch {
	case gm.lan != nil && gm.lan.err != nil:
		return "Искать серверы не получается", "Подключайся по адресу — кнопка внизу"
	case gm.lan != nil && time.Since(gm.lan.started) > 5*time.Second:
		return "Пока никого", "Пусть друг создаст сервер — он сразу появится здесь. Компьютеры — в одной сети Wi-Fi"
	}
	return "Ищу серверы…", "Созданный сервер сам появится в этом списке"
}

// myServerLine — свой сервер: мир и кто в гостях (уже на языке игры).
func (gm *Game) myServerLine() string {
	var names []string
	for _, p := range gm.net.peers {
		if p.name != "" {
			names = append(names, p.name)
		}
	}
	who := tr("гостей пока нет")
	if len(names) > 0 {
		who = tr("в гостях: ") + strings.Join(names, ", ")
	}
	return tr("мир «") + shortName(gm.myWorldName(), worldNameMax) + "» · " + who
}

// myServerInfo — как друзья найдут свой сервер.
func (gm *Game) myServerInfo() []string {
	var out []string
	if gm.net.lanHost != nil {
		out = append(out, "Друзья в твоей сети видят его в списке серверов — адрес им вводить не надо")
	} else {
		out = append(out, "В списке у друзей его не видно — пусть подключаются по адресу")
	}
	if ips := localIPs(); len(ips) > 0 {
		out = append(out, "Твой адрес (если друг подключается по адресу): "+strings.Join(ips, ", "))
	}
	return out
}

// serverName — название сервера, на котором сейчас играешь.
func (gm *Game) serverName() string {
	if n := gm.net; n != nil && n.srvName != "" {
		return n.srvName
	}
	return tr("Сервер")
}

// ---------- экран ----------

const serversListY = 262

func serversTopBtn(i int) (x, y, w, h float64) {
	w, h = 380, 58
	if i == 0 {
		return ScreenW/2 - w - 12, 132, w, h
	}
	return ScreenW/2 + 12, 132, w, h
}

func serversCard(r int) (x, y, w, h float64) {
	w, h = math.Min(900, ScreenW-80), 66
	return ScreenW/2 - w/2, serversListY + float64(r)*76, w, h
}

func serversVisible() int {
	n := int((ScreenH - serversListY - 190) / 76)
	if n < 1 {
		n = 1
	}
	return n
}

func serversJoinBtn(r int) (x, y, w, h float64) {
	cx, cy, cw, _ := serversCard(r)
	return cx + cw - 150, cy + 13, 136, 40
}

func serversAddrBtn() (x, y, w, h float64) { return ScreenW/2 - 330, ScreenH - 136, 320, 50 }
func serversBackBtn() (x, y, w, h float64) { return ScreenW/2 + 10, ScreenH - 136, 240, 50 }

func (gm *Game) updateServers() {
	u := &gm.serversUI
	if rl.IsKeyPressed(rl.KeyEscape) {
		gm.closeServers()
		return
	}
	click := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	if click {
		l, r := gm.serverTopButtons()
		for i, b := range []srvBtn{l, r} {
			if x, y, w, h := serversTopBtn(i); mouseIn(x, y, w, h) {
				gm.pressServerBtn(b)
				return
			}
		}
		if x, y, w, h := serversAddrBtn(); mouseIn(x, y, w, h) {
			gm.pressServerBtn(srvBtn{on: gm.net == nil, why: "Ты уже в сетевой игре", do: gm.askServerAddr})
			return
		}
		if x, y, w, h := serversBackBtn(); mouseIn(x, y, w, h) {
			gm.snd.Click(1)
			gm.closeServers()
			return
		}
	}
	if gm.net != nil {
		return // свой сервер или в гостях — списка нет
	}
	n := len(u.list)
	if n > 0 {
		if rl.IsKeyPressed(rl.KeyDown) {
			u.pick((u.sel + 1) % n)
			u.keepVisible()
		}
		if rl.IsKeyPressed(rl.KeyUp) {
			u.pick((u.sel + n - 1) % n)
			u.keepVisible()
		}
	}
	if wh := rl.GetMouseWheelMove(); wh != 0 {
		u.wheel += float64(wh)
		for u.wheel >= 1 {
			u.wheel--
			u.top--
		}
		for u.wheel <= -1 {
			u.wheel++
			u.top++
		}
		if max := n - serversVisible(); u.top > max {
			u.top = max
		}
		if u.top < 0 {
			u.top = 0
		}
	}
	md := rl.GetMouseDelta()
	moved := md.X != 0 || md.Y != 0
	for r := 0; r < serversVisible() && u.top+r < n; r++ {
		i := u.top + r
		if x, y, w, h := serversCard(r); !mouseIn(x, y, w, h) {
			continue
		}
		if moved || click {
			u.pick(i) // мышью выбирается, только когда её двигают: иначе стрелки не работали бы
		}
		if !click {
			continue
		}
		s := u.list[i]
		x, y, w, h := serversJoinBtn(r)
		join := mouseIn(x, y, w, h) || (u.clickID == s.ID && time.Since(u.clickAt) < 400*time.Millisecond)
		u.clickID, u.clickAt = s.ID, time.Now()
		if join {
			gm.snd.Click(2)
			gm.joinServer(s)
		}
		return
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		_, r := gm.serverTopButtons()
		gm.pressServerBtn(r)
	}
}

func (gm *Game) drawServers() {
	u := &gm.serversUI
	gold := color.RGBA{240, 210, 120, 255}
	grey := color.RGBA{170, 172, 176, 255}
	rect(0, 0, ScreenW, ScreenH, color.RGBA{10, 12, 16, 228})
	txtC("СЕРВЕРЫ", ScreenW/2, 40, 46, gold)
	txtC("Играй вместе с другом: он приходит в твой мир и чинит вместе с тобой", ScreenW/2, 98, 18, colInfo)
	l, r := gm.serverTopButtons()
	for i, b := range []srvBtn{l, r} {
		x, y, w, h := serversTopBtn(i)
		worldBtn(x, y, w, h, b.label, b.on, b.hot)
	}
	x, _, cw, _ := serversCard(0)
	hy := float64(serversListY) - 36
	switch {
	case gm.netHost():
		gm.drawMyServer(x, hy, cw)
	case gm.netGuest():
		gm.drawGuestServer(x, hy, cw)
	default:
		gm.drawServerList(x, hy, cw)
	}
	ax, ay, aw, ah := serversAddrBtn()
	worldBtn(ax, ay, aw, ah, "Подключиться по адресу", gm.net == nil, hotGold)
	bx, by, bw, bh := serversBackBtn()
	worldBtn(bx, by, bw, bh, "Назад", true, hotGold)
	if u.msg != "" {
		c := colGood
		if u.msgBad {
			c = colBad
		}
		txtRawC(u.msg, ScreenW/2, ay-36, 19, c)
	}
	txtC("Друг должен быть в той же сети Wi-Fi — или открой порт 28228 на роутере", ScreenW/2, ScreenH-74, 15, grey)
	txtC("↑↓ — выбрать сервер · Enter — подключиться · Esc — назад", ScreenW/2, ScreenH-48, 16, grey)
}

// serverCard — карточка сервера: название крупно, за ним пометка, ниже — строка о нём.
func serverCard(x, y, w, h float64, name, tag string, tagCol color.RGBA, line string, bg, edge color.RGBA, lineMax float64) {
	rect(x, y, w, h, bg)
	rl.DrawRectangleLines(int32(x), int32(y), int32(w), int32(h), edge)
	name = shortName(name, serverNameMax)
	txtRawB(name, x+18, y+8, 25, color.RGBA{250, 250, 250, 255})
	if tag != "" {
		nw := float64(rl.MeasureTextEx(fontBold, name, 25, 0).X)
		txt(tag, x+18+nw+12, y+13, 17, tagCol)
	}
	for len([]rune(line)) > 8 && txtRawW(line, 15) > lineMax {
		line = shortName(line, len([]rune(line))-3)
	}
	txtRaw(line, x+18, y+41, 15, color.RGBA{170, 172, 176, 255})
}

func (gm *Game) drawServerList(x, hy, cw float64) {
	u := &gm.serversUI
	grey := color.RGBA{170, 172, 176, 255}
	txtB("Серверы в твоей сети", x, hy, 22, color.RGBA{240, 210, 120, 255})
	if gm.lan != nil && gm.lan.err == nil {
		dots := strings.Repeat("·", 1+int(rl.GetTime()*2)%3) // поиск идёт всё время, пока экран открыт
		st := tr("список обновляется сам ") + dots
		txtRaw(st, x+cw-txtRawW(st, 15)-4, hy+6, 15, grey)
	}
	n := len(u.list)
	if n == 0 {
		ex, ey, ew, _ := serversCard(0)
		rect(ex, ey, ew, 84, color.RGBA{24, 26, 32, 230})
		rl.DrawRectangleLines(int32(ex), int32(ey), int32(ew), 84, color.RGBA{70, 72, 78, 255})
		title, hint := gm.serversEmpty()
		txtC(title, ScreenW/2, ey+14, 24, color.RGBA{220, 220, 224, 255})
		txtC(hint, ScreenW/2, ey+50, 16, grey)
		return
	}
	vis := serversVisible()
	for r := 0; r < vis && u.top+r < n; r++ {
		i := u.top + r
		s := u.list[i]
		cx, cy, w, h := serversCard(r)
		bg, edge := color.RGBA{30, 33, 40, 240}, color.RGBA{90, 90, 96, 255}
		if i == u.sel {
			bg, edge = color.RGBA{56, 52, 36, 248}, color.RGBA{200, 180, 100, 255}
		}
		tag, tagCol := "", grey
		switch {
		case s.Ver != netVersion:
			tag, tagCol = "· другая версия игры", colWarn
		case s.Local:
			tag = "· на этом компьютере"
		}
		serverCard(cx, cy, w, h, s.Name, tag, tagCol, serverLine(s), bg, edge, w-190)
		jx, jy, jw, jh := serversJoinBtn(r)
		worldBtn(jx, jy, jw, jh, "Зайти", s.Ver == netVersion, hotGreen)
	}
	if u.top > 0 {
		txtC(fmt.Sprintf("↑ ещё %d", u.top), ScreenW/2, serversListY-14, 14, grey)
	}
	if rest := n - u.top - vis; rest > 0 {
		_, y, _, h := serversCard(vis - 1)
		txtC(fmt.Sprintf("↓ ещё %d", rest), ScreenW/2, y+h+3, 14, grey)
	}
}

// drawMyServer — свой сервер работает: название, мир, гости, как его найдут друзья.
func (gm *Game) drawMyServer(x, hy, cw float64) {
	txtB("Твой сервер", x, hy, 22, colGood)
	_, y, _, h := serversCard(0)
	serverCard(x, y, cw, h, gm.serverName(), "· работает", colGood, gm.myServerLine(), color.RGBA{26, 40, 30, 245}, colGood, cw-40)
	ly := y + h + 16
	for _, l := range gm.myServerInfo() {
		txt(l, x+4, ly, 17, colInfo)
		ly += 27
	}
}

// drawGuestServer — ты в гостях: на каком сервере, у кого.
func (gm *Game) drawGuestServer(x, hy, cw float64) {
	n := gm.net
	txtB("Ты в гостях", x, hy, 22, colGood)
	_, y, _, h := serversCard(0)
	tag, tagCol := "· подключаюсь…", colWarn
	if n.gotFull {
		tag, tagCol = "· ты здесь", colGood
	}
	var parts []string
	if n.srvHost != "" {
		parts = append(parts, tr("хозяин ")+n.srvHost)
	}
	parts = append(parts, tr("адрес ")+n.addr)
	serverCard(x, y, cw, h, gm.serverName(), tag, tagCol, strings.Join(parts, " · "), color.RGBA{26, 40, 30, 245}, colGood, cw-40)
	txt("Отключишься — вернёшься в свою игру. Твоё сохранение не трогается", x+4, y+h+16, 17, colInfo)
}
