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
	gm.st.Account, gm.st.SaveID, gm.st.Lang = "Petya", "petya-save", "ru"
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
	if s.Account != "Petya" || s.SaveID != "petya-save" || s.Lang != "ru" {
		t.Fatal("аккаунт и язык — игрока: в новом мире те же")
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
