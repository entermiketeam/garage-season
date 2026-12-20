package main

import (
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Миры. У каждого мира своё сохранение — файл в папке worlds/: свой гараж и машины, свои
// деньги, затонувшие машины, погода и новости. Миров сколько угодно.
//   - Новый мир начинается с самого начала: выбор сложности, экзамен на права, разобранная
//     машина в гараже, 400 марок… Аккаунт, звук и язык — свои: это настройки игрока, а не мира.
//   - Удалить можно любой мир, кроме того, в котором сейчас играешь, — и только подтвердив.
//   - Экран миров — при запуске игры (первым стоит мир, в который играли последним) и из паузы
//     («Миры»). Перешёл в другой мир — текущий сохраняется, сетевая игра останавливается.
//   - Сохранение из времён, когда мир был один (save.json), становится «Моим первым миром»,
//     а сам файл переименовывается в save_before_worlds.json — на всякий случай.
//   - Один мир — одно окно игры: мир, открытый в другом окне (например, сервер на этом же
//     компьютере), не открывается и не удаляется — иначе окна затирали бы его сохранение.

var (
	worldsDir   = "worlds"    // тесты подменяют пути
	oldSaveFile = "save.json" // сохранение из времён одного мира
)

const (
	menuWorlds     = 101
	worldNameMax   = 24
	firstWorldName = "Мой первый мир"
)

// worldInfo — мир в списке (прочитан из его файла).
type worldInfo struct {
	Path    string
	Name    string
	Started bool
	Money   int
	Day     int
	Diff    int
	Account string
	Played  time.Time // когда последний раз сохранялся
	Busy    bool      // открыт в другом окне игры
	// чей мир и настройки, с которыми в нём играли (по ним узнаётся игрок — ensurePlayer)
	SaveID    string
	Lang      string
	Volume    int
	VolumeSet bool
}

// worldsUI — экран миров.
type worldsUI struct {
	list       []worldInfo
	back       int  // меню, которое было до экрана миров (при запуске — регистрация или сложность)
	fromPause  bool // открыт из паузы: Esc — обратно в паузу
	sel, top   int
	wheel      float64
	del        *worldInfo // ждёт подтверждения удаления
	delAt      time.Time  // когда спросили: первые полсекунды клики не считаются (двойной клик не удалит)
	msg        string
	msgBad     bool
	notEntered bool  // мир загружен фоном экрана при запуске, в него ещё не заходили — не сохранять
	next       *Game // перейти в этот мир (main подменяет игру)
	busyAt     time.Time
}

func worldPath(id string) string { return filepath.Join(worldsDir, id+".json") }

func samePath(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

func worldTitle(name string) string {
	if strings.TrimSpace(name) == "" {
		return tr(firstWorldName)
	}
	return name
}

// Названия миров и ники рисуются как есть, без перевода: словарь переводит кусками,
// и в английской игре «Папин мир» превратился бы в «Rапин mир».
func txtRaw(s string, x, y, size float64, c color.RGBA) {
	rl.DrawTextEx(fontReg, s, rl.NewVector2(float32(x), float32(y)), float32(size), 0, c)
}

func txtRawB(s string, x, y, size float64, c color.RGBA) {
	rl.DrawTextEx(fontBold, s, rl.NewVector2(float32(x), float32(y)), float32(size), 0, c)
}

func txtRawW(s string, size float64) float64 {
	return float64(rl.MeasureTextEx(fontReg, s, float32(size), 0).X)
}

func txtRawC(s string, cx, y, size float64, c color.RGBA) {
	txtRaw(s, cx-txtRawW(s, size)/2, y, size, c)
}

// shortName — не длиннее n букв (длинное название обрезается многоточием).
func shortName(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n-1]) + "…"
}

// groupDigits — 1234567 → «1 234 567».
func groupDigits(n int) string {
	s := fmt.Sprint(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// myWorldName — мир, в котором играешь (в гостях — свой, а не хозяина).
func (gm *Game) myWorldName() string {
	s := gm.st
	if gm.netGuest() && gm.net.own != nil {
		s = gm.net.own
	}
	return worldTitle(s.WorldName)
}

// readWorld — сведения о мире из его файла. Испорченный файл — не мир (и он не трогается).
func readWorld(p string) (worldInfo, bool) {
	data, err := os.ReadFile(p)
	if err != nil {
		return worldInfo{}, false
	}
	var h struct {
		Name      string          `json:"world_name"`
		Started   bool            `json:"started"`
		Money     int             `json:"money"`
		Day       int             `json:"day"`
		Diff      int             `json:"difficulty"`
		Account   string          `json:"account"`
		SaveID    string          `json:"save_id"`
		Lang      string          `json:"lang"`
		Volume    int             `json:"volume"`
		VolumeSet bool            `json:"volume_set"`
		Parts     json.RawMessage `json:"parts"`
	}
	if json.Unmarshal(data, &h) != nil || len(h.Parts) == 0 || string(h.Parts) == "null" {
		return worldInfo{}, false
	}
	w := worldInfo{Path: p, Name: worldTitle(h.Name), Started: h.Started, Money: h.Money, Day: h.Day, Diff: h.Diff, Account: h.Account, Busy: worldBusy(p),
		SaveID: h.SaveID, Lang: h.Lang, Volume: h.Volume, VolumeSet: h.VolumeSet}
	if fi, err := os.Stat(p); err == nil {
		w.Played = fi.ModTime()
	}
	return w, true
}

// listWorlds — все миры; первым — тот, в который играли последним.
func listWorlds() []worldInfo {
	ents, err := os.ReadDir(worldsDir)
	if err != nil {
		return nil
	}
	var out []worldInfo
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if w, ok := readWorld(filepath.Join(worldsDir, e.Name())); ok {
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Played.Equal(out[j].Played) {
			return out[i].Played.After(out[j].Played)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// importOldSave — сохранение из времён одного мира становится миром «Мой первый мир».
// Старый файл не удаляется, а переименовывается — на всякий случай.
func importOldSave() {
	data, err := os.ReadFile(oldSaveFile)
	if err != nil {
		return
	}
	s := &State{}
	if json.Unmarshal(data, s) != nil || s.P == nil {
		return // испорчен — не трогаем
	}
	if os.MkdirAll(worldsDir, 0o755) != nil {
		return
	}
	p := worldPath(newSaveID())
	if os.WriteFile(p, data, 0o644) != nil {
		return
	}
	dir := filepath.Dir(oldSaveFile)
	bak := filepath.Join(dir, "save_before_worlds.json")
	if _, err := os.Stat(bak); err == nil {
		bak = filepath.Join(dir, "save_before_worlds_"+time.Now().Format("20060102_150405")+".json")
	}
	if os.Rename(oldSaveFile, bak) != nil {
		os.Remove(p) // старый файл остался на месте — иначе при следующем запуске мир задвоится
	}
}

// prepareWorlds — при запуске: перенести старое сохранение и открыть последний мир.
// false — миров ещё нет (первый запуск): сразу в новый мир, без экрана миров.
func prepareWorlds() bool {
	os.MkdirAll(worldsDir, 0o755)
	importOldSave()
	if ws := listWorlds(); len(ws) > 0 {
		saveFile = ws[0].Path
		return true
	}
	saveFile = worldPath(newSaveID())
	return false
}

func (gm *Game) isCurrentWorld(w worldInfo) bool { return samePath(w.Path, saveFile) }

// ---------- игрок этого компьютера ----------
// Хозяин аккаунта — save_id сохранения. Пока сохранение было одно, save_id был один на
// компьютер. Миров теперь много, а игрок один: его save_id записан в accounts.json и
// достаётся каждому миру — свои аккаунты открываются в любом мире, даже в новом, когда
// все старые удалены. Язык и громкость — тоже игрока, а не мира.

// ensurePlayer — save_id игрока этого компьютера. Узнаётся по мирам (и по сохранению из
// времён одного мира): есть мир разработчика — это компьютер разработчика. Ещё вернее —
// у аккаунта Mike228 есть достижения: их получает только вошедший аккаунт, а войти в
// Mike228 может только разработчик. Так компьютер остаётся его, даже если все его миры
// удалили. Все остальные аккаунты отсюда — тоже этого игрока (их заводили здесь же).
func (db *AccountDB) ensurePlayer() string {
	if db.Player == "developer" || (db.Player != "" && !db.devPlayedHere()) {
		return db.Player
	}
	worlds := listWorlds() // последний сыгранный — первым, старое сохранение — последним
	if old, ok := readWorld(filepath.Join(filepath.Dir(oldSaveFile), "save_before_worlds.json")); ok {
		worlds = append(worlds, old)
	}
	dev := db.devPlayedHere()
	for _, w := range worlds {
		if w.SaveID == "developer" || (w.SaveID == "" && w.Started && w.Account == "") {
			dev = true // (сохранение, начатое до аккаунтов, — тоже игра самого разработчика)
		}
		if db.Lang == "" && w.Lang != "" {
			db.Lang = w.Lang
		}
		if !db.VolumeSet && w.VolumeSet {
			db.Volume, db.VolumeSet = w.Volume, true
		}
	}
	switch {
	case dev:
		db.Player = "developer"
	case db.Player == "":
		db.Player = newSaveID()
	}
	for _, a := range db.List {
		if a.Name != devName {
			a.Owner = db.Player
		}
	}
	db.save()
	return db.Player
}

// devPlayedHere — в аккаунт разработчика на этом компьютере входили (у него есть достижения).
func (db *AccountDB) devPlayedHere() bool {
	a := db.find(devName)
	return a != nil && a.Owner == "developer" && len(a.Ach) > 0
}

// playerID — save_id игрока этого компьютера.
func (gm *Game) playerID() string {
	if gm.accounts == nil {
		gm.accounts = loadAccounts()
	}
	return gm.accounts.ensurePlayer()
}

// applySettings — язык и громкость игрока — в мир.
func (db *AccountDB) applySettings(s *State) {
	if db.Lang != "" {
		s.Lang = db.Lang
	}
	if db.VolumeSet {
		s.Volume, s.VolumeSet = db.Volume, true
	}
}

// rememberSettings — поменял язык или громкость — запомнить для всех миров.
func (gm *Game) rememberSettings() {
	db, s := gm.accounts, gm.st
	if db == nil || (db.Lang == s.Lang && db.Volume == s.Volume && db.VolumeSet == s.VolumeSet) {
		return
	}
	db.Lang, db.Volume, db.VolumeSet = s.Lang, s.Volume, s.VolumeSet
	db.save()
}

// ---------- замок: один мир — одно окно игры ----------
// Замок — файл «<мир>.json.lock», на который окно, где играют в этом мире, ставит flock.
// Держит его открытый файл, так что замок снимается сам, даже если игра упала.

var worldLock struct {
	f    *os.File
	path string
}

func lockPath(p string) string { return p + ".lock" }

// tryLockWorld — занять мир (прежний замок пока держится). false — мир открыт в другом окне.
func tryLockWorld(p string) (*os.File, bool) {
	if worldLock.f != nil && samePath(worldLock.path, p) {
		return worldLock.f, true
	}
	f, err := os.OpenFile(lockPath(p), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, true // замок не сделать (папка только для чтения?) — играть это не мешает
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err != syscall.EWOULDBLOCK // замки на этом диске не работают — играем без замка
	}
	return f, true
}

// holdWorldLock — теперь окно держит замок этого мира, а прежний отпускает.
func holdWorldLock(f *os.File, p string) {
	if f == worldLock.f {
		return
	}
	if worldLock.f != nil {
		worldLock.f.Close() // flock снимается вместе с файлом
	}
	worldLock.f, worldLock.path = f, p
	if f == nil {
		worldLock.path = ""
	}
}

// lockWorld — занять мир и отпустить прежний. false — он открыт в другом окне.
func lockWorld(p string) bool {
	f, ok := tryLockWorld(p)
	if ok {
		holdWorldLock(f, p)
	}
	return ok
}

// worldBusy — мир открыт в другом окне игры.
func worldBusy(p string) bool {
	if worldLock.f != nil && samePath(worldLock.path, p) {
		return false
	}
	f, err := os.OpenFile(lockPath(p), os.O_RDWR, 0)
	if err != nil {
		return false // замка нет — мир никто не держит
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err == syscall.EWOULDBLOCK
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// ---------- действия ----------

// openWorlds — экран миров (при запуске или из паузы).
func (gm *Game) openWorlds(fromPause bool) {
	u := &gm.worldsUI
	if fromPause {
		gm.save() // в списке — свежие деньги и дни этого мира
		u.back = menuNone
	} else {
		u.back = gm.menu
	}
	u.fromPause = fromPause
	u.del, u.msg = nil, ""
	u.list = listWorlds()
	u.sel, u.top = 0, 0
	gm.lm, gm.help, gm.paused = nil, false, false
	gm.menu = menuWorlds
}

// closeWorlds — назад в паузу.
func (gm *Game) closeWorlds() {
	gm.worldsUI.del = nil
	gm.menu = menuNone
	gm.paused = true
}

// playWorld — играть в этом мире.
func (gm *Game) playWorld(w worldInfo) {
	u := &gm.worldsUI
	if gm.isCurrentWorld(w) {
		if !lockWorld(w.Path) {
			u.msg, u.msgBad = tr(worldBusyMsg), true
			gm.snd.Click(6)
			return
		}
		gm.menu = u.back
		gm.paused = false
		if u.notEntered {
			u.notEntered = false
			gm.Good("Ты в мире «" + w.Name + "»")
		}
		return
	}
	gm.enterWorld(w.Path)
}

const worldBusyMsg = "Этот мир открыт в другом окне игры — сначала закрой его там"

// enterWorld — перейти в мир из файла path: текущий сохраняется, а игра собирается заново
// из сохранения того мира (карта та же — её не пересчитываем). false — мир открыт в другом окне.
func (gm *Game) enterWorld(path string) bool {
	lock, ok := tryLockWorld(path)
	if !ok {
		gm.worldsUI.msg, gm.worldsUI.msgBad = tr(worldBusyMsg), true
		gm.snd.Click(6)
		return false
	}
	gm.lanStop()
	wasNet := gm.net != nil
	if wasNet {
		gm.netStop("") // гость возвращается в свою игру — её и сохраним
	}
	gm.save()
	saveFile = path
	ng := newGameIn(gm.world)
	ng.snd = gm.snd
	ng.applyVolume()
	if rl.IsWindowReady() {
		rl.SetWindowTitle(tr("Гаражный сезон"))
	}
	if wasNet {
		ng.Warn("Сетевая игра остановлена: ты перешёл в другой мир")
	}
	ng.Good("Ты в мире «" + worldTitle(ng.st.WorldName) + "»")
	holdWorldLock(lock, path) // прежний мир сохранён — теперь его можно отпустить
	gm.worldsUI.next = ng
	return true
}

// nextWorldName — «Мир 2», «Мир 3»… (какого ещё нет).
func (gm *Game) nextWorldName() string {
	taken := map[string]bool{}
	for _, w := range gm.worldsUI.list {
		taken[strings.ToLower(w.Name)] = true
	}
	for n := len(gm.worldsUI.list) + 1; ; n++ {
		name := tr(fmt.Sprintf("Мир %d", n))
		if !taken[strings.ToLower(name)] {
			return name
		}
	}
}

func (gm *Game) askNewWorld() {
	gm.askText(&textPrompt{Title: "Новый мир", Hint: "Как назовём? В новом мире всё начнётся с самого начала", Text: gm.nextWorldName(), Max: worldNameMax, OK: gm.createWorld})
}

// createWorld — новый мир с самого начала (выбор сложности, экзамен на права) — и сразу в него.
// Возвращает текст ошибки ("" — готово).
func (gm *Game) createWorld(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Придумай миру название"
	}
	if len([]rune(name)) > worldNameMax {
		return fmt.Sprintf("Название — не длиннее %d букв", worldNameMax)
	}
	for _, w := range listWorlds() {
		if strings.EqualFold(w.Name, name) {
			return "Мир с таким названием уже есть — придумай другое"
		}
	}
	me := gm.st
	if gm.netGuest() && gm.net.own != nil {
		me = gm.net.own
	}
	s := NewState()
	s.WorldName, s.WorldCreated = name, time.Now().Format("2006-01-02")
	// аккаунт, звук и язык — игрока, а не мира
	s.Account, s.SaveID = me.Account, gm.playerID()
	s.Lang, s.Volume, s.VolumeSet = me.Lang, me.Volume, me.VolumeSet
	gm.rememberSettings()
	if err := os.MkdirAll(worldsDir, 0o755); err != nil {
		return "Не получилось создать мир: " + err.Error()
	}
	data, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return "Не получилось создать мир: " + err.Error()
	}
	p := worldPath(newSaveID())
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return "Не получилось создать мир: " + err.Error()
	}
	if !gm.enterWorld(p) {
		return worldBusyMsg // новый мир никто держать не может, но мало ли
	}
	return ""
}

// askDeleteWorld — спросить, точно ли удалить.
func (gm *Game) askDeleteWorld(w worldInfo) {
	u := &gm.worldsUI
	if gm.isCurrentWorld(w) && !u.notEntered {
		u.msg, u.msgBad = tr("В этом мире ты сейчас играешь — сначала зайди в другой"), true
		gm.snd.Click(6)
		return
	}
	if worldBusy(w.Path) {
		u.msg, u.msgBad = tr(worldBusyMsg), true
		gm.snd.Click(6)
		return
	}
	u.del, u.delAt = &w, time.Now()
	gm.snd.Click(1)
}

// deleteWorld — удалить мир насовсем. Возвращает текст ошибки ("" — удалён).
func (gm *Game) deleteWorld(w worldInfo) string {
	u := &gm.worldsUI
	cur := gm.isCurrentWorld(w)
	if cur && !u.notEntered {
		return "В этом мире ты сейчас играешь — сначала зайди в другой"
	}
	if worldBusy(w.Path) {
		return worldBusyMsg
	}
	if err := os.Remove(w.Path); err != nil && !os.IsNotExist(err) {
		return "Не получилось удалить мир: " + err.Error()
	}
	os.Remove(lockPath(w.Path))
	u.del = nil
	u.list = listWorlds()
	u.msg, u.msgBad = tr("Мир «")+w.Name+tr("» удалён"), false
	if u.sel >= len(u.list) {
		u.sel = len(u.list) - 1
	}
	if u.sel < 0 {
		u.sel = 0
	}
	if cur {
		// при запуске фоном был открыт как раз этот мир — открываем фоном другой
		// (или пустой новый, если миров не осталось: он появится, только если в него зайти)
		p := worldPath(newSaveID())
		if len(u.list) > 0 {
			p = u.list[0].Path
		}
		saveFile = p
		ng := newGameIn(gm.world)
		ng.snd = gm.snd
		ng.openWorlds(false)
		ng.worldsUI.notEntered = true
		ng.worldsUI.msg = u.msg
		u.next = ng
	}
	return ""
}

// ---------- экран ----------

func worldsCard(r int) (x, y, w, h float64) {
	w, h = math.Min(900, ScreenW-80), 66
	return ScreenW/2 - w/2, 150 + float64(r)*76, w, h
}

func worldsVisible() int {
	n := int((ScreenH - 150 - 175) / 76)
	if n < 2 {
		n = 2
	}
	return n
}

func worldsPlayBtn(r int) (x, y, w, h float64) {
	cx, cy, cw, _ := worldsCard(r)
	return cx + cw - 262, cy + 13, 136, 40
}

func worldsDelBtn(r int) (x, y, w, h float64) {
	cx, cy, cw, _ := worldsCard(r)
	return cx + cw - 114, cy + 13, 102, 40
}

func (gm *Game) worldsNewBtn() (x, y, w, h float64) {
	w, h = 400, 52
	if gm.worldsUI.fromPause {
		return ScreenW/2 - w - 10, ScreenH - 165, w, h
	}
	return ScreenW/2 - w/2, ScreenH - 165, w, h
}

func (gm *Game) worldsBackBtn() (x, y, w, h float64) {
	return ScreenW/2 + 10, ScreenH - 165, 240, 52
}

func worldsConfirmBtns() (noX, yesX, y, w, h float64) {
	w, h = 240, 50
	return ScreenW/2 - w - 15, ScreenW/2 + 15, ScreenH/2 + 30, w, h
}

// keepVisible — прокрутить к выбранному миру.
func (u *worldsUI) keepVisible() {
	vis := worldsVisible()
	if u.sel < u.top {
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

func (gm *Game) updateWorlds() {
	u := &gm.worldsUI
	click := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	if u.del != nil {
		noX, yesX, y, w, h := worldsConfirmBtns()
		ready := time.Since(u.delAt) > 450*time.Millisecond
		switch {
		case rl.IsKeyPressed(rl.KeyEscape) || (click && ready && mouseIn(noX, y, w, h)):
			u.del = nil
			gm.snd.Click(1)
		case click && ready && mouseIn(yesX, y, w, h):
			if msg := gm.deleteWorld(*u.del); msg != "" {
				u.del = nil
				u.msg, u.msgBad = tr(msg), true
			}
			gm.snd.Click(6)
		}
		return
	}
	if rl.IsKeyPressed(rl.KeyEscape) && u.fromPause {
		gm.closeWorlds()
		return
	}
	if time.Since(u.busyAt) > time.Second {
		u.busyAt = time.Now() // другое окно игры могли открыть или закрыть
		for i := range u.list {
			u.list[i].Busy = worldBusy(u.list[i].Path)
		}
	}
	n := len(u.list)
	if n > 0 {
		if rl.IsKeyPressed(rl.KeyDown) {
			u.sel = (u.sel + 1) % n
			u.keepVisible()
		}
		if rl.IsKeyPressed(rl.KeyUp) {
			u.sel = (u.sel + n - 1) % n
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
		if max := n - worldsVisible(); u.top > max {
			u.top = max
		}
		if u.top < 0 {
			u.top = 0
		}
	}
	md := rl.GetMouseDelta()
	moved := md.X != 0 || md.Y != 0
	for r := 0; r < worldsVisible() && u.top+r < n; r++ {
		i := u.top + r
		if x, y, w, h := worldsCard(r); !mouseIn(x, y, w, h) {
			continue
		}
		if moved || click {
			u.sel = i // мышью выбирается, только когда её двигают: иначе стрелки не работали бы
		}
		if !click {
			continue
		}
		if x, y, w, h := worldsPlayBtn(r); mouseIn(x, y, w, h) {
			gm.snd.Click(2)
			gm.playWorld(u.list[i])
			return
		}
		if x, y, w, h := worldsDelBtn(r); mouseIn(x, y, w, h) {
			gm.askDeleteWorld(u.list[i])
			return
		}
	}
	if (rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter)) && u.sel >= 0 && u.sel < n {
		gm.snd.Click(2)
		gm.playWorld(u.list[u.sel])
		return
	}
	if click {
		if x, y, w, h := gm.worldsNewBtn(); mouseIn(x, y, w, h) {
			gm.snd.Click(2)
			gm.askNewWorld()
			return
		}
		if x, y, w, h := gm.worldsBackBtn(); u.fromPause && mouseIn(x, y, w, h) {
			gm.closeWorlds()
		}
	}
}

// worldLine — что за мир: чей, сложность, деньги, день, когда играли (уже на языке игры;
// ник — как есть).
func worldLine(w worldInfo) string {
	var parts []string
	if w.Account != "" {
		parts = append(parts, w.Account)
	}
	if !w.Started {
		parts = append(parts, tr("ещё не начат: впереди экзамен на права"))
	} else {
		if w.Diff >= 0 && w.Diff < len(difficulties) {
			parts = append(parts, tr("сложность: ")+tr(difficulties[w.Diff].Name))
		}
		parts = append(parts, groupDigits(w.Money)+tr(" марок"), tr(fmt.Sprintf("день %d", w.Day)))
	}
	if !w.Played.IsZero() {
		parts = append(parts, tr("последняя игра: ")+w.Played.Format("02.01, 15:04"))
	}
	return strings.Join(parts, " · ")
}

// worldBtn — кнопка экрана миров.
func worldBtn(x, y, w, h float64, label string, on bool, hot color.RGBA) {
	bg := color.RGBA{48, 50, 58, 245}
	edge := color.RGBA{200, 180, 100, 255}
	fg := color.RGBA{250, 250, 250, 255}
	switch {
	case !on:
		bg, edge, fg = color.RGBA{36, 37, 42, 200}, color.RGBA{80, 80, 84, 255}, color.RGBA{120, 120, 124, 255}
	case mouseIn(x, y, w, h):
		bg = hot
	}
	rect(x, y, w, h, bg)
	rl.DrawRectangleLines(int32(x), int32(y), int32(w), int32(h), edge)
	txtC(label, x+w/2, y+h/2-11, 21, fg)
}

func (gm *Game) drawWorlds() {
	u := &gm.worldsUI
	gold := color.RGBA{240, 210, 120, 255}
	grey := color.RGBA{170, 172, 176, 255}
	hotPlay := color.RGBA{70, 140, 70, 250}
	hotDel := color.RGBA{170, 60, 50, 250}
	rect(0, 0, ScreenW, ScreenH, color.RGBA{10, 12, 16, 228})
	txtC("МИРЫ", ScreenW/2, 44, 46, gold)
	txtC("У каждого мира своё сохранение: свой гараж, свои машины и деньги", ScreenW/2, 104, 18, colInfo)
	n := len(u.list)
	if n == 0 {
		txtC("Миров пока нет — создай новый", ScreenW/2, 200, 24, grey)
	}
	vis := worldsVisible()
	for r := 0; r < vis && u.top+r < n; r++ {
		i := u.top + r
		w := u.list[i]
		x, y, cw, h := worldsCard(r)
		cur := gm.isCurrentWorld(w) && !u.notEntered
		bg := color.RGBA{30, 33, 40, 240}
		if i == u.sel {
			bg = color.RGBA{56, 52, 36, 248}
		}
		rect(x, y, cw, h, bg)
		edge := color.RGBA{90, 90, 96, 255}
		if cur {
			edge = colGood
		} else if i == u.sel {
			edge = color.RGBA{200, 180, 100, 255}
		}
		rl.DrawRectangleLines(int32(x), int32(y), int32(cw), int32(h), edge)
		name := shortName(w.Name, worldNameMax)
		txtRawB(name, x+18, y+8, 25, color.RGBA{250, 250, 250, 255})
		nw := float64(rl.MeasureTextEx(fontBold, name, 25, 0).X)
		if cur {
			txt("· ты сейчас здесь", x+18+nw+12, y+13, 17, colGood)
		} else if w.Busy {
			txt("· открыт в другом окне игры", x+18+nw+12, y+13, 17, colWarn)
		}
		line := worldLine(w)
		for len([]rune(line)) > 8 && txtRawW(line, 15) > cw-300 {
			line = shortName(line, len([]rune(line))-3)
		}
		txtRaw(line, x+18, y+41, 15, grey)
		px, py, pw, ph := worldsPlayBtn(r)
		worldBtn(px, py, pw, ph, "Играть", !w.Busy, hotPlay)
		dx, dy, dw, dh := worldsDelBtn(r)
		worldBtn(dx, dy, dw, dh, "Удалить", !cur && !w.Busy, hotDel)
	}
	if u.top > 0 {
		txtC(fmt.Sprintf("↑ ещё %d", u.top), ScreenW/2, 128, 15, grey)
	}
	if rest := n - u.top - vis; rest > 0 {
		_, y, _, h := worldsCard(vis - 1)
		txtC(fmt.Sprintf("↓ ещё %d", rest), ScreenW/2, y+h+4, 15, grey)
	}
	x, y, w, h := gm.worldsNewBtn()
	worldBtn(x, y, w, h, "+ Создать новый мир", true, color.RGBA{190, 145, 50, 250})
	if u.fromPause {
		x, y, w, h := gm.worldsBackBtn()
		worldBtn(x, y, w, h, "Назад", true, color.RGBA{190, 145, 50, 250})
	}
	if u.msg != "" {
		c := colGood
		if u.msgBad {
			c = colBad
		}
		txtRawC(u.msg, ScreenW/2, ScreenH-100, 19, c) // уже на языке игры, название мира — как есть
	}
	hint := "↑↓ — выбрать · Enter — играть · колесо мыши — прокрутка"
	if u.fromPause {
		hint += " · Esc — назад"
		if gm.net != nil {
			hint = "Перейдёшь в другой мир — сетевая игра остановится. " + hint
		}
	}
	txtC(hint, ScreenW/2, ScreenH-58, 16, grey)
	if u.del != nil {
		gm.drawWorldDelete()
	}
}

// drawWorldDelete — «Точно удалить?»
func (gm *Game) drawWorldDelete() {
	w := gm.worldsUI.del
	rect(0, 0, ScreenW, ScreenH, color.RGBA{0, 0, 0, 170})
	bw, bh := math.Min(760, ScreenW-60), 250.0
	bx, by := ScreenW/2-bw/2, ScreenH/2-150
	rect(bx, by, bw, bh, color.RGBA{36, 22, 22, 250})
	rl.DrawRectangleLines(int32(bx), int32(by), int32(bw), int32(bh), colBad)
	txtRawC(tr("Удалить мир «")+shortName(w.Name, worldNameMax)+"»?", ScreenW/2, by+26, 30, color.RGBA{255, 220, 200, 255})
	txtC("Гараж, машины, деньги — всё, что есть в этом мире, пропадёт навсегда.", ScreenW/2, by+80, 18, colInfo)
	txtC("Вернуть его будет нельзя.", ScreenW/2, by+106, 18, colInfo)
	noX, yesX, y, bw2, bh2 := worldsConfirmBtns()
	worldBtn(noX, y, bw2, bh2, "Нет, оставить", true, color.RGBA{70, 140, 70, 250})
	worldBtn(yesX, y, bw2, bh2, "Да, удалить", true, color.RGBA{190, 60, 50, 250})
}
