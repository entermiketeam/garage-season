package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// freshWorlds — пустая папка миров; saveFile после проверки — как был.
func freshWorlds(t *testing.T) {
	t.Helper()
	old, oldLang := saveFile, lang
	t.Cleanup(func() { saveFile = old; setLang(oldLang) }) // в мире свой язык — после проверки как был
	os.RemoveAll(worldsDir)
	if err := os.MkdirAll(worldsDir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func readSaved(t *testing.T, p string) *State {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := &State{}
	if err := json.Unmarshal(data, s); err != nil {
		t.Fatal(err)
	}
	return s
}

// worldGame — начатая игра в мире-файле (как будто в него уже зашли).
func worldGame(t *testing.T, name string, money int) *Game {
	t.Helper()
	gm := builtGame(t)
	gm.st.WorldName, gm.st.Money = name, money
	gm.st.Account, gm.st.SaveID, gm.st.Lang = "Petya", gm.playerID(), "ru"
	// Petya — аккаунт игрока этого компьютера (мир с аккаунтом, которого здесь нет, в него не входит)
	a := gm.accounts.find("Petya")
	if a == nil {
		a = &Account{Name: "Petya", Created: "2026-12-20"}
		gm.accounts.List = append(gm.accounts.List, a)
	}
	a.Owner = gm.st.SaveID
	gm.accounts.save()
	saveFile = worldPath(newSaveID())
	gm.save()
	return gm
}

func TestImportOldSave(t *testing.T) {
	freshWorlds(t)
	os.MkdirAll(filepath.Dir(oldSaveFile), 0o755)
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(oldSaveFile)) })
	s := NewState()
	s.Started, s.Money, s.Account = true, 143070799, devName
	data, _ := json.Marshal(s)
	if err := os.WriteFile(oldSaveFile, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if !prepareWorlds() {
		t.Fatal("старое сохранение должно стать миром — тогда при запуске показывается экран миров")
	}
	ws := listWorlds()
	if len(ws) != 1 || ws[0].Name != tr(firstWorldName) || ws[0].Money != 143070799 || !ws[0].Started {
		t.Fatalf("старое сохранение не перенеслось: %+v", ws)
	}
	if !samePath(saveFile, ws[0].Path) {
		t.Fatalf("при запуске должен открыться перенесённый мир, а открыт %s", saveFile)
	}
	if _, err := os.Stat(oldSaveFile); !os.IsNotExist(err) {
		t.Fatal("save.json должен переименоваться, иначе мир задвоится при следующем запуске")
	}
	if bak, err := os.ReadFile(filepath.Join(filepath.Dir(oldSaveFile), "save_before_worlds.json")); err != nil || string(bak) != string(data) {
		t.Fatal("копия старого сохранения должна остаться на всякий случай")
	}
	prepareWorlds()
	if n := len(listWorlds()); n != 1 {
		t.Fatalf("второй запуск не должен ничего добавлять: миров %d", n)
	}
}

func TestFirstLaunchNoWorlds(t *testing.T) {
	freshWorlds(t)
	if prepareWorlds() {
		t.Fatal("миров нет — экран миров не нужен, сразу в новую игру")
	}
	if !strings.HasPrefix(filepath.Clean(saveFile), filepath.Clean(worldsDir)) {
		t.Fatalf("новая игра должна сохраняться в папку миров, а не в %s", saveFile)
	}
	if n := len(listWorlds()); n != 0 {
		t.Fatalf("пустой мир не должен появляться в списке, пока в него не зашли: %d", n)
	}
}

func TestCreateWorldStartsFromScratch(t *testing.T) {
	freshWorlds(t)
	freshAccounts(builtGame(t))
	gm := worldGame(t, "Мой первый мир", 99999)
	oldPath := saveFile
	gm.st.P["air_filter"].Bolts[0] = 0
	gm.openWorlds(true)
	if gm.menu != menuWorlds || len(gm.worldsUI.list) != 1 || !gm.isCurrentWorld(gm.worldsUI.list[0]) {
		t.Fatal("из паузы открывается экран миров, текущий мир — в списке")
	}
	if name := gm.nextWorldName(); name != tr("Мир 2") { // на языке игры: «Мир 2» / «World 2»
		t.Fatalf("название по умолчанию: %q", name)
	}
	if msg := gm.createWorld("  Папин мир "); msg != "" {
		t.Fatal(msg)
	}
	ng := gm.worldsUI.next
	if ng == nil {
		t.Fatal("после создания игра должна перейти в новый мир")
	}
	s := ng.st
	if s.Started || s.License || s.Money != 400 || s.WorldName != "Папин мир" || s.WorldCreated == "" {
		t.Fatalf("новый мир должен начинаться с самого начала: started=%v license=%v money=%d name=%q", s.Started, s.License, s.Money, s.WorldName)
	}
	if ng.menu != menuDifficulty {
		t.Fatalf("новый мир начинается с выбора сложности и экзамена, а меню %d", ng.menu)
	}
	if s.Account != "Petya" || s.SaveID != ng.accounts.Player || s.SaveID == "" || s.Lang != "ru" {
		t.Fatal("аккаунт и язык — игрока: в новом мире те же, мир — игрока этого компьютера")
	}
	if samePath(saveFile, oldPath) {
		t.Fatal("новый мир сохраняется в свой файл")
	}
	// старый мир сохранился как был
	if old := readSaved(t, oldPath); old.Money != 99999 || old.P["air_filter"].Bolts[0] != 0 || !old.Started {
		t.Fatal("при переходе в новый мир старый должен сохраниться")
	}
	if n := len(listWorlds()); n != 2 {
		t.Fatalf("миров должно быть 2, а их %d", n)
	}
	// в новом мире проходим экзамен — игра начинается
	ng.startNewGame(1)
	if !ng.st.Started || ng.st.Money != 400 {
		t.Fatal("в новом мире не началась игра")
	}
	if w, ok := readWorld(saveFile); !ok || !w.Started || w.Name != "Папин мир" {
		t.Fatal("начатый новый мир должен сохраниться")
	}
	// название занято
	if msg := ng.createWorld("папин МИР"); !strings.Contains(msg, "уже есть") {
		t.Fatalf("два мира с одним названием путают: %q", msg)
	}
	if msg := ng.createWorld("   "); msg == "" {
		t.Fatal("мир без названия создаваться не должен")
	}
}

func TestSwitchWorldsKeepsEach(t *testing.T) {
	freshWorlds(t)
	a := worldGame(t, "Мир А", 1000)
	pathA := saveFile
	time.Sleep(20 * time.Millisecond)
	b := worldGame(t, "Мир Б", 2000)
	pathB := saveFile
	_ = b
	saveFile = pathA
	a.st.Money = 1111 // поиграли в мире А
	a.openWorlds(true)
	var wb worldInfo
	for _, w := range a.worldsUI.list {
		if w.Name == "Мир Б" {
			wb = w
		}
	}
	if a.worldsUI.list[0].Name != "Мир А" {
		t.Fatal("первым в списке — мир, в который играли последним")
	}
	a.playWorld(wb)
	nb := a.worldsUI.next
	if nb == nil || nb.st.Money != 2000 || nb.st.WorldName != "Мир Б" || !samePath(saveFile, pathB) {
		t.Fatal("не перешли в мир Б")
	}
	if readSaved(t, pathA).Money != 1111 {
		t.Fatal("мир А не сохранился при переходе")
	}
	// играть в текущем — просто закрыть экран
	nb.openWorlds(true)
	for _, w := range nb.worldsUI.list {
		if w.Name == "Мир Б" {
			nb.playWorld(w)
		}
	}
	if nb.worldsUI.next != nil || nb.menu != menuNone || nb.paused {
		t.Fatal("«Играть» по текущему миру — обратно в игру, без перезагрузки")
	}
}

func TestDeleteWorld(t *testing.T) {
	freshWorlds(t)
	other := worldGame(t, "Лишний", 5)
	otherPath := saveFile
	_ = other
	gm := worldGame(t, "Главный", 7)
	gm.openWorlds(true)
	var cur, del worldInfo
	for _, w := range gm.worldsUI.list {
		if w.Name == "Главный" {
			cur = w
		} else {
			del = w
		}
	}
	gm.askDeleteWorld(cur)
	if gm.worldsUI.del != nil || !gm.worldsUI.msgBad {
		t.Fatal("мир, в котором играешь, удалить нельзя")
	}
	if msg := gm.deleteWorld(cur); msg == "" {
		t.Fatal("мир, в котором играешь, удалить нельзя")
	}
	gm.askDeleteWorld(del)
	if gm.worldsUI.del == nil {
		t.Fatal("перед удалением спрашивается подтверждение")
	}
	if msg := gm.deleteWorld(*gm.worldsUI.del); msg != "" {
		t.Fatal(msg)
	}
	if _, err := os.Stat(otherPath); !os.IsNotExist(err) {
		t.Fatal("файл удалённого мира должен пропасть")
	}
	if ws := listWorlds(); len(ws) != 1 || ws[0].Name != "Главный" || len(gm.worldsUI.list) != 1 {
		t.Fatal("в списке должен остаться один мир")
	}
	if gm.worldsUI.next != nil {
		t.Fatal("удаление другого мира не перезагружает игру")
	}
}

// При запуске фоном открыт последний мир: пока в него не зашли, он не сохраняется,
// а удалить можно и его — тогда фоном открывается другой.
func TestStartupBackgroundWorld(t *testing.T) {
	freshWorlds(t)
	keep := worldGame(t, "Второй", 3)
	keepPath := saveFile
	_ = keep
	time.Sleep(20 * time.Millisecond)
	gm := worldGame(t, "Последний", 4)
	gmPath := saveFile
	gm.openWorlds(false)
	gm.worldsUI.notEntered = true
	gm.st.Money = 1 // при запуске ничего не меняется, но если бы — не записалось бы
	gm.save()
	if readSaved(t, gmPath).Money != 4 {
		t.Fatal("мир, в который не заходили, сохраняться не должен")
	}
	var last worldInfo
	for _, w := range gm.worldsUI.list {
		if w.Name == "Последний" {
			last = w
		}
	}
	gm.askDeleteWorld(last)
	if gm.worldsUI.del == nil {
		t.Fatal("при запуске можно удалить и мир, открытый фоном")
	}
	if msg := gm.deleteWorld(last); msg != "" {
		t.Fatal(msg)
	}
	ng := gm.worldsUI.next
	if ng == nil || ng.menu != menuWorlds || !ng.worldsUI.notEntered || !samePath(saveFile, keepPath) || ng.st.WorldName != "Второй" {
		t.Fatal("после удаления фонового мира фоном открывается оставшийся, экран миров — на месте")
	}
	if _, err := os.Stat(gmPath); !os.IsNotExist(err) {
		t.Fatal("удалённый мир не должен воскреснуть")
	}
	// заходим в оставшийся — экран закрывается, теперь мир сохраняется
	ng.playWorld(ng.worldsUI.list[0])
	if ng.menu != menuNone || ng.worldsUI.notEntered {
		t.Fatal("«Играть» — в игру")
	}
	ng.st.Money = 33
	ng.save()
	if readSaved(t, keepPath).Money != 33 {
		t.Fatal("мир, в который зашли, сохраняется")
	}
}

func TestGroupDigits(t *testing.T) {
	for n, want := range map[int]string{0: "0", 400: "400", 1200: "1 200", 143070799: "143 070 799", -5000: "-5 000"} {
		if got := groupDigits(n); got != want {
			t.Errorf("%d → %q, а надо %q", n, got, want)
		}
	}
}

// В гостях по сети: экран миров показывает свой мир, а переход в другой мир
// останавливает сетевую игру и сохраняет своё, а не мир хозяина.
func TestWorldsWhileGuest(t *testing.T) {
	freshWorlds(t)
	host := builtGame(t)
	freshAccounts(host)
	host.st.Account, host.st.SaveID, host.st.WorldName = devName, "developer", "Мир хозяина"
	host.st.Name = "Машина хозяина"

	other := worldGame(t, "Второй мир гостя", 50)
	otherPath := saveFile
	_ = other
	guest := worldGame(t, "Мир гостя", 777)
	guestPath := saveFile
	guest.st.Name = "Своя машина друга"

	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	port := host.net.ln.Addr().(*net.TCPAddr).Port
	guest.netConnect(fmt.Sprintf("127.0.0.1:%d", port))
	tickBoth(t, host, guest, 0.02, func() bool { return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1 })
	if guest.st.Name != "Машина хозяина" {
		t.Fatal("гость не в мире хозяина")
	}
	if guest.myWorldName() != "Мир гостя" {
		t.Fatalf("в гостях «сейчас» — свой мир, а не %q", guest.myWorldName())
	}
	guest.openWorlds(true)
	var target worldInfo
	for _, w := range guest.worldsUI.list {
		if samePath(w.Path, otherPath) {
			target = w
		}
	}
	guest.playWorld(target)
	ng := guest.worldsUI.next
	if ng == nil || guest.net != nil || ng.net != nil {
		t.Fatal("переход в другой мир останавливает сетевую игру")
	}
	if ng.st.WorldName != "Второй мир гостя" || ng.st.Money != 50 {
		t.Fatal("гость должен попасть в свой второй мир")
	}
	if s := readSaved(t, guestPath); s.Name != "Своя машина друга" || s.Money != 777 {
		t.Fatalf("сохраниться должен свой мир гостя, а не мир хозяина: %q", s.Name)
	}
	tickBoth(t, host, host, 0.05, func() bool { return len(host.net.peers) == 0 })
}

// writeWorld — мир-файл как с диска (без игры).
func writeWorld(t *testing.T, name, saveID, account, lang string, money int) string {
	t.Helper()
	s := NewState()
	s.WorldName, s.SaveID, s.Account, s.Lang, s.Money, s.Started = name, saveID, account, lang, money, true
	data, _ := json.Marshal(s)
	p := worldPath(newSaveID())
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Как было у разработчика: его мир удалили при запуске, создали новый — и аккаунт Mike228
// оказался «чужим». Аккаунты — игрока компьютера, а не мира: свои открываются в любом мире.
func TestDeveloperKeepsAccountInEveryWorld(t *testing.T) {
	freshWorlds(t)
	os.Remove(accountsFile)
	t.Cleanup(func() { os.Remove(accountsFile) })
	devWorld := writeWorld(t, "", "developer", devName, "ru", 143070799)
	time.Sleep(20 * time.Millisecond)
	// потом в новом мире завели ещё аккаунт — под случайным save_id
	db := loadAccounts()
	db.List = append(db.List, &Account{Name: "i hate this game", Owner: "f3a0e8890c25697d", Created: "2026-12-20"})
	db.save()
	other := writeWorld(t, "World 1", "f3a0e8890c25697d", "i hate this game", "", 1200)

	saveFile = other // при запуске фоном — последний мир
	gm := newGameIn(NewWorld())
	if gm.st.SaveID != "developer" || gm.accounts.Player != "developer" {
		t.Fatalf("на компьютере есть мир разработчика — игрок здесь разработчик, а не %q", gm.st.SaveID)
	}
	if n := len(gm.myAccounts()); n != 2 {
		t.Fatalf("оба аккаунта этого компьютера — свои, а своих %d", n)
	}
	if gm.st.Lang != "ru" {
		t.Fatalf("язык игрока — во всех мирах, а тут %q", gm.st.Lang)
	}
	// при запуске удаляем оба мира — остаётся пустой экран миров — создаём новый
	gm.openWorlds(false)
	gm.worldsUI.notEntered = true
	for _, p := range []string{devWorld, other} {
		for _, w := range gm.worldsUI.list {
			if samePath(w.Path, p) {
				if msg := gm.deleteWorld(w); msg != "" {
					t.Fatal(msg)
				}
				if gm.worldsUI.next != nil {
					gm = gm.worldsUI.next
				}
			}
		}
	}
	if len(listWorlds()) != 0 || gm.menu != menuWorlds {
		t.Fatal("все миры удалены — экран миров пустой")
	}
	if msg := gm.createWorld("Новый"); msg != "" {
		t.Fatal(msg)
	}
	ng := gm.worldsUI.next
	if ng.menu != menuRegister || ng.st.Lang != "ru" {
		t.Fatalf("новый мир: вход в аккаунт и язык игрока (меню %d, язык %q)", ng.menu, ng.st.Lang)
	}
	if msg := ng.registerName("mike228"); msg != "" || ng.st.Account != devName {
		t.Fatalf("разработчик входит в свой аккаунт в любом мире: %q", msg)
	}
	if msg := ng.pickAccount(ng.accounts.find("i hate this game")); msg != "" {
		t.Fatalf("и в другой свой аккаунт: %q", msg)
	}
}

// На чужом компьютере (мира разработчика нет) Mike228 по-прежнему не взять.
func TestFriendCannotTakeDevAccount(t *testing.T) {
	freshWorlds(t)
	os.Remove(accountsFile)
	t.Cleanup(func() { os.Remove(accountsFile) })
	saveFile = worldPath(newSaveID()) // первый запуск: миров нет
	gm := newGameIn(NewWorld())
	if gm.st.SaveID == "" || gm.st.SaveID == "developer" {
		t.Fatalf("у нового игрока свой save_id, а не %q", gm.st.SaveID)
	}
	if msg := gm.registerName("mike228"); !strings.Contains(msg, "Занято") {
		t.Fatalf("Mike228 занят: %q", msg)
	}
	if msg := gm.pickAccount(gm.accounts.find(devName)); msg == "" {
		t.Fatal("аккаунт разработчика у друга не открывается")
	}
	if msg := gm.registerName("Papa"); msg != "" {
		t.Fatal(msg)
	}
	// свой аккаунт открывается и в другом мире этого компьютера
	gm.st.Started = true
	gm.save()
	if msg := gm.createWorld("Второй"); msg != "" {
		t.Fatal(msg)
	}
	ng := gm.worldsUI.next
	ng.st.Account = ""
	if msg := ng.pickAccount(ng.accounts.find("Papa")); msg != "" {
		t.Fatalf("свой аккаунт — в любом мире: %q", msg)
	}
}

// Как вышло у разработчика на самом деле: миры удалены, новые созданы под случайным
// save_id, и компьютер записался за случайным игроком. Но у Mike228 есть достижения —
// значит, в него здесь входили: компьютер разработчика, и это чинится при запуске.
func TestDeveloperRecognizedByAchievements(t *testing.T) {
	freshWorlds(t)
	os.Remove(accountsFile)
	t.Cleanup(func() { os.Remove(accountsFile) })
	db := loadAccounts()
	db.Player = "0bcfe912289e218a"
	db.find(devName).Ach = map[string]string{"first_part": "2026-12-01 10:00"}
	db.List = append(db.List, &Account{Name: "i hate this game", Owner: "0bcfe912289e218a", Created: "2026-12-20"})
	db.save()
	writeWorld(t, "World 1", "f3a0e8890c25697d", "i hate this game", "", 1200)
	time.Sleep(20 * time.Millisecond)
	saveFile = writeWorld(t, "World 2", "f3a0e8890c25697d", "", "", 400)

	gm := newGameIn(NewWorld())
	if gm.st.SaveID != "developer" || gm.accounts.Player != "developer" {
		t.Fatalf("в Mike228 входили на этом компьютере — игрок здесь разработчик, а не %q", gm.st.SaveID)
	}
	if gm.st.Account != devName {
		t.Fatalf("начатый мир без аккаунта у разработчика — под Mike228, а не %q", gm.st.Account)
	}
	if n := len(gm.myAccounts()); n != 2 {
		t.Fatalf("оба аккаунта этого компьютера — свои, а своих %d", n)
	}
	gm.st.Account = ""
	if msg := gm.registerName("mike228"); msg != "" || gm.st.Account != devName {
		t.Fatalf("разработчик входит в Mike228: %q", msg)
	}
	if p := loadAccounts().Player; p != "developer" {
		t.Fatalf("починка записана в accounts.json, а там игрок %q", p)
	}
}

// Мир с чужим аккаунтом (скопирован с другого компьютера) в этот аккаунт не входит:
// иначе у друга достижения писались бы в Mike228, и его компьютер стал бы «разработчиком».
func TestCopiedWorldDoesNotLogIn(t *testing.T) {
	freshWorlds(t)
	os.Remove(accountsFile)
	t.Cleanup(func() { os.Remove(accountsFile) })
	saveFile = writeWorld(t, "Копия", "f3a0e8890c25697d", devName, "ru", 5000)
	gm := newGameIn(NewWorld())
	if gm.accounts.Player == "developer" || gm.st.Account != "" {
		t.Fatalf("чужой мир: игрок %q, аккаунт %q", gm.accounts.Player, gm.st.Account)
	}
	gm.achieve("first_part")
	if gm.accounts.devPlayedHere() {
		t.Fatal("достижение досталось Mike228 на чужом компьютере")
	}
	if msg := gm.registerName("mike228"); !strings.Contains(msg, "Занято") {
		t.Fatalf("Mike228 у друга занят: %q", msg)
	}
}
