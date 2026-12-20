package main

import (
	"encoding/json"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// waitServer — крутим игры, пока на экране серверов не появится сервер, у которого в
// названии и строке о нём есть все эти слова.
func waitServer(t *testing.T, gm *Game, others []*Game, words ...string) lanServer {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		for _, o := range others {
			o.netTick(0.05)
		}
		gm.lanTick(0.6)
		for _, s := range gm.serversUI.list {
			text := s.Name + " " + serverLine(s)
			ok := true
			for _, w := range words {
				ok = ok && strings.Contains(text, w)
			}
			if ok {
				return s
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	var rows []string
	for _, s := range gm.serversUI.list {
		rows = append(rows, s.Name+" | "+serverLine(s))
	}
	t.Fatalf("в списке серверов нет сервера со словами %q:\n%s", words, strings.Join(rows, "\n"))
	return lanServer{}
}

// waitNoServers — сервер остановили: список пустеет.
func waitNoServers(t *testing.T, gm *Game) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		gm.lanTick(0.6)
		if len(gm.serversUI.list) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("остановленный сервер должен пропасть из списка")
}

func shortLan(t *testing.T, port int) {
	t.Helper()
	oldPort, oldExp, oldSrv := lanPort, lanExpire, serverPort
	lanPort, lanExpire, serverPort = port, 600*time.Millisecond, 0
	t.Cleanup(func() { lanPort, lanExpire, serverPort = oldPort, oldExp, oldSrv })
}

// Создал сервер, придумал ему название — он сам появляется в списке у друга; друг
// выбирает его и жмёт «Подключиться к серверу» — и он в гостях.
func TestServerAppearsInList(t *testing.T) {
	shortLan(t, 0)
	host := builtGame(t)
	freshAccounts(host)
	t.Cleanup(func() { os.Remove(accountsFile) })
	host.st.Account, host.st.SaveID, host.st.WorldName = devName, "developer", "Мир с папой"
	host.st.Name = "Машина хозяина"
	host.openServers()
	left, _ := host.serverTopButtons()
	if left.label != "+ Создать сервер" || !left.on {
		t.Fatalf("сверху слева — «Создать сервер», а не %q", left.label)
	}
	host.pressServerBtn(left)
	if host.prompt == nil || host.prompt.Text != tr("Сервер ")+devName {
		t.Fatal("создать сервер — сначала придумать ему название (по умолчанию «Сервер <ник>»)")
	}
	if msg := host.createServer("   "); msg == "" {
		t.Fatal("сервер без названия не создаётся")
	}
	if msg := host.createServer("Гараж с папой"); msg != "" {
		t.Fatal(msg)
	}
	defer host.netStop("")
	if !host.netHost() || host.net.lanHost == nil || host.menu != menuNone || host.paused {
		t.Fatal("сервер создан и отвечает на поиск, а хозяин — снова в игре")
	}
	if host.accounts.Server != "Гараж с папой" || loadAccounts().Server != "Гараж с папой" {
		t.Fatal("название сервера запоминается на следующий раз")
	}
	lanPort = host.net.lanHost.port()

	guest := builtGame(t)
	guest.accounts = loadAccounts()
	if msg := guest.registerName("Papa"); msg != "" {
		t.Fatal(msg)
	}
	guest.openServers()
	if guest.lan == nil {
		guest.lanTick(0.01)
	}
	if title, _ := guest.serversEmpty(); title != "Ищу серверы…" || len(guest.serversUI.list) != 0 {
		t.Fatalf("пока ответа нет — «Ищу серверы…», а не %q", title)
	}
	if _, right := guest.serverTopButtons(); right.on {
		t.Fatal("сервер не выбран — подключаться некуда")
	}
	s := waitServer(t, guest, []*Game{host}, "Гараж с папой", tr("хозяин ")+devName, "Мир с папой", tr("гостей нет"))
	if !s.Local {
		t.Fatal("сервер на этом же компьютере помечается")
	}
	if sel := guest.serversUI.selected(); sel == nil || sel.ID != s.ID {
		t.Fatal("появившийся сервер выбирается сам")
	}
	_, right := guest.serverTopButtons()
	if right.label != "Подключиться к серверу" || !right.on {
		t.Fatalf("сверху справа — «Подключиться к серверу» (к выбранному), а не %q", right.label)
	}
	guest.pressServerBtn(right)
	if guest.net == nil || guest.menu != menuNone || guest.net.srvName != "Гараж с папой" {
		t.Fatal("«Подключиться к серверу» — подключаемся к выбранному и возвращаемся в игру")
	}
	guest.lanTick(0.1)
	if guest.lan != nil {
		t.Fatal("экран закрыт — поиск серверов останавливается")
	}
	tickBoth(t, host, guest, 0.02, func() bool {
		return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1 && host.net.peers[0].name == "Papa"
	})
	if guest.st.Name != "Машина хозяина" || guest.net.srvHost != devName {
		t.Fatal("гость должен попасть в мир хозяина")
	}

	// у гостя на экране — сервер, где он в гостях, и кнопка «Отключиться»
	guest.openServers()
	if l, r := guest.serverTopButtons(); l.on || r.label != "Отключиться" || !r.on {
		t.Fatal("в гостях: создать сервер нельзя, справа — «Отключиться»")
	}
	guest.closeServers()

	// третий видит, что у сервера гость
	third := builtGame(t)
	third.openServers()
	waitServer(t, third, []*Game{host, guest}, "Гараж с папой", tr("гостей: 1"))

	// у хозяина на экране — свой сервер, кто в гостях, и что друзья видят его в списке
	host.openServers()
	host.lanTick(0.1)
	if host.lan != nil {
		t.Fatal("хозяин сервера серверы не ищет")
	}
	if l, r := host.serverTopButtons(); l.label != "Остановить сервер" || !l.on || r.on {
		t.Fatal("свой сервер: слева — «Остановить сервер», подключаться к другим нельзя")
	}
	if line := host.myServerLine(); !strings.Contains(line, "Papa") || !strings.Contains(line, "Мир с папой") {
		t.Fatalf("на своём сервере видно мир и гостей: %q", line)
	}
	if info := strings.Join(host.myServerInfo(), "\n"); !strings.Contains(info, "видят его в списке") {
		t.Fatalf("хозяину надо сказать, что друзья видят сервер в списке: %q", info)
	}
	host.closeServers()

	// сервер остановили — из списка он пропадает
	guest.netStop("")
	host.stopServer()
	if host.net != nil {
		t.Fatal("сервер остановлен")
	}
	waitNoServers(t, third)
	third.closeServers()
	third.lanTick(0)
}

// Сервер другой версии виден, но подключиться к нему нельзя; чужие пакеты не считаются.
func TestServerListVersionAndJunk(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			_, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			junk, _ := json.Marshal(lanAd{G: "something-else", Ver: netVersion, ID: "x", Name: "Чужой", Port: 1})
			pc.WriteTo(junk, from)
			pc.WriteTo([]byte("не JSON"), from)
			old, _ := json.Marshal(lanAd{G: lanMagic, Ver: netVersion + 1, ID: "old", Name: "Старая", Host: "Vasya", World: "Мир", Port: 28228})
			pc.WriteTo(old, from)
		}
	}()
	shortLan(t, pc.LocalAddr().(*net.UDPAddr).Port)
	gm := builtGame(t)
	gm.openServers()
	s := waitServer(t, gm, nil, "Старая", "Vasya")
	if _, right := gm.serverTopButtons(); right.on {
		t.Fatal("к серверу другой версии не подключаемся")
	}
	gm.joinServer(s)
	if gm.net != nil || gm.menu != menuServers || gm.serversUI.msg == "" {
		t.Fatal("к серверу другой версии не подключаемся — и говорим почему")
	}
	for _, s := range gm.serversUI.list {
		if strings.Contains(s.Name, "Чужой") {
			t.Fatal("ответ с чужой меткой не должен попадать в список")
		}
	}
	gm.closeServers()
	gm.lanTick(0)
}

// Подключиться по адресу — если сервера нет в списке (друг в другой сети).
func TestServerByAddress(t *testing.T) {
	shortLan(t, 0)
	host := builtGame(t)
	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	host.net.srvName = "Дальний"
	guest := builtGame(t)
	guest.openServers()
	guest.askServerAddr()
	p := guest.prompt
	if p == nil || !p.Addr {
		t.Fatal("«Подключиться по адресу» — окно ввода адреса")
	}
	p.typeText("абв 127.0.0.1")
	if p.Text != "127.0.0.1" {
		t.Fatalf("в адресе только латиница, цифры, точки и двоеточие: %q", p.Text)
	}
	p.Text = host.net.addr
	if _, port, _ := net.SplitHostPort(host.net.addr); port != "" {
		p.Text = "127.0.0.1:" + port
	}
	if !guest.submitPrompt() || guest.net == nil || guest.menu != menuNone {
		t.Fatal("Enter — подключаемся по адресу и возвращаемся в игру")
	}
	tickBoth(t, host, guest, 0.02, func() bool { return guest.net != nil && guest.net.gotFull })
	if guest.net.srvName != "Дальний" {
		t.Fatalf("название сервера гость узнаёт от хозяина: %q", guest.net.srvName)
	}
	guest.netStop("")
}

func TestLanTargets(t *testing.T) {
	ts := lanTargets(28228)
	seen := map[string]bool{}
	for _, a := range ts {
		if seen[a.String()] {
			t.Fatalf("адрес %s дважды", a)
		}
		seen[a.String()] = true
	}
	if !seen["127.0.0.1:28228"] || !seen["255.255.255.255:28228"] {
		t.Fatalf("спрашивать надо и этот компьютер, и всю сеть: %v", ts)
	}
}

// Мир, открытый в другом окне игры, не открывается и не удаляется.
func TestWorldOpenInOtherWindow(t *testing.T) {
	freshWorlds(t)
	other := worldGame(t, "Занятый", 10)
	busyPath := saveFile
	_ = other
	gm := worldGame(t, "Свой", 20)
	ownPath := saveFile
	if !lockWorld(saveFile) {
		t.Fatal("свой мир должен заниматься")
	}
	// «другое окно» держит замок занятого мира
	f, err := os.OpenFile(lockPath(busyPath), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if !worldBusy(busyPath) || worldBusy(saveFile) {
		t.Fatal("занят чужой мир, а не свой")
	}
	gm.openWorlds(true)
	var busy worldInfo
	for _, w := range gm.worldsUI.list {
		if w.Name == "Занятый" {
			busy = w
		}
	}
	if !busy.Busy {
		t.Fatal("в списке мир должен быть помечен: открыт в другом окне")
	}
	gm.playWorld(busy)
	if gm.worldsUI.next != nil || gm.worldsUI.msg != tr(worldBusyMsg) {
		t.Fatal("в мир, открытый в другом окне, не заходим")
	}
	gm.askDeleteWorld(busy)
	if gm.worldsUI.del != nil {
		t.Fatal("мир, открытый в другом окне, не удаляется")
	}
	if msg := gm.deleteWorld(busy); msg == "" {
		t.Fatal("мир, открытый в другом окне, не удаляется")
	}
	// окно закрыли — мир свободен
	f.Close()
	if worldBusy(busyPath) {
		t.Fatal("замок снимается, когда окно закрылось")
	}
	gm.playWorld(busy)
	ng := gm.worldsUI.next
	if ng == nil || ng.st.WorldName != "Занятый" {
		t.Fatal("освободившийся мир открывается")
	}
	if !samePath(worldLock.path, busyPath) || worldBusy(busyPath) {
		t.Fatal("теперь замок держит это окно")
	}
	// прежний мир отпущен: другое окно может его открыть
	g, err := os.OpenFile(lockPath(ownPath), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(g.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal("ушёл из мира — замок с него снят, а он всё ещё занят")
	}
	g.Close()
	if ws := listWorlds(); len(ws) != 2 {
		t.Fatalf("замки — не миры: в списке %d", len(ws))
	}
}
