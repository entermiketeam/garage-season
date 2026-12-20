package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"strings"
	"time"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Аккаунты и достижения.
//   - Файл accounts.json рядом с сохранением: кто какой аккаунт завёл (у каждого сохранения свой).
//   - Самый первый аккаунт — Mike228, разработчик игры. Ник занят: если его ввести, игра скажет
//     «занято» и выдаст достижение «Угонщик-неудачник».
//   - Выбрать чужой аккаунт из списка нельзя: «этот аккаунт украден».
//   - Достижения выскакивают в углу экрана; список — в паузе и на компьютере.
//   - Взятка разработчику (10% денег) — и разбитая машина снова как новая.

var accountsFile = "accounts.json" // тесты подменяют путь

const devName = "Mike228"

const devDesc = "Разработчик игры «Гаражный сезон». Аккаунт создан самым первым. Взятки принимает, машины чинит."

type Account struct {
	Name    string            `json:"name"`
	Desc    string            `json:"desc"`
	Owner   string            `json:"owner"` // какое сохранение хозяин аккаунта
	Created string            `json:"created"`
	Bribes  int               `json:"bribes,omitempty"` // сколько марок получено взятками
	Ach     map[string]string `json:"ach,omitempty"`    // достижение → когда получено
}

type AccountDB struct {
	// Игрок этого компьютера (worlds.go, ensurePlayer): все миры здесь — его, и аккаунты
	// открываются в любом мире. Язык и громкость — тоже его, а не мира.
	Player    string     `json:"player,omitempty"`
	Lang      string     `json:"lang,omitempty"`
	Volume    int        `json:"volume,omitempty"`
	VolumeSet bool       `json:"volume_set,omitempty"`
	Server    string     `json:"server,omitempty"` // как назвал свой сервер в прошлый раз (servers.go)
	List      []*Account `json:"accounts"`
}

func loadAccounts() *AccountDB {
	db := &AccountDB{}
	if data, err := os.ReadFile(accountsFile); err == nil {
		json.Unmarshal(data, db)
	}
	if db.find(devName) == nil {
		// разработчик — всегда первым в списке
		dev := &Account{Name: devName, Desc: devDesc, Owner: "developer", Created: "2026-11-26"}
		db.List = append([]*Account{dev}, db.List...)
		db.save()
	}
	return db
}

func (db *AccountDB) save() {
	data, err := json.MarshalIndent(db, "", "  ")
	if err == nil {
		os.WriteFile(accountsFile, data, 0o644)
	}
}

// normName — ник без пробелов и регистра, кириллица похожими латинскими (Майк → maik).
func normName(s string) string {
	repl := strings.NewReplacer("м", "m", "а", "a", "й", "i", "к", "k", "и", "i", "с", "s", "е", "e", "о", "o")
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return repl.Replace(b.String())
}

// isDevName — похоже на ник разработчика (Mike228, «Mac 228», «майк228»…).
func isDevName(s string) bool {
	switch normName(s) {
	case "mike228", "mik228", "maik228", "mac228", "mak228", "maike228", "mikle228":
		return true
	}
	return false
}

func (db *AccountDB) find(name string) *Account {
	n := normName(name)
	for _, a := range db.List {
		if normName(a.Name) == n || (isDevName(name) && a.Name == devName) {
			return a
		}
	}
	return nil
}

func newSaveID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- достижения ----------

type Achievement struct {
	ID, Title, Desc string
}

var achievements = []Achievement{
	{"thief", "Угонщик-неудачник", "Я нашёл разработчика игры, но не получилось украсть его аккаунт"},
	{"sawdev", "Я увидел разраба", "Встреть в сетевой игре самого разработчика — Mike228 (ник у него над головой)"},
	{"first_part", "Первый винтик", "Поставь на машину первую деталь"},
	{"alive", "Оно живое!", "Заведи двигатель"},
	{"kmh100", "Сотка", "Разгонись до 100 км/ч"},
	{"kmh160", "Ракета", "Разгонись до 160 км/ч"},
	{"airtime", "Полёт", "Подпрыгни на трамплине"},
	{"escape", "Оторвался", "Уйди от полицейской погони"},
	{"fined", "Законопослушный", "Заплати штраф полиции"},
	{"sunk", "Подводная лодка", "Утопи машину"},
	{"swam", "Морж", "Выберись из утонувшей машины и доплыви до берега"},
	{"torval", "Ржавый американец", "Купи «Торвал N 150 4×4»"},
	{"trash", "Чистый двор", "Выброси что-нибудь в мусорку"},
	{"bribe", "Взяточник", "Дай взятку разработчику — и машина снова целая"},
	{"rich", "Миллионер", "Накопи миллион марок"},
	{"fleet", "Автопарк", "Собери во дворе пять своих машин"},
	{"blower", "Наддув", "Поставь нагнетатель — классический или «Вихрь»"},
	{"v8", "Восьмёрка", "Сделай двигатель V8"},
	{"program", "Программист", "Сделай программу на компьютере"},
	{"news", "В курсе событий", "Почитай новости на компьютере"},
	{"wash", "Чистюля", "Помой машину"},
	{"night", "Ночной гонщик", "Разгонись ночью больше 100 км/ч"},
	{"crash", "Живучий", "Переживи аварию на скорости больше 50 км/ч"},
	{"restore", "Как с завода", "Отреставрируй кузов от ржавчины"},
	{"door", "Хозяин", "Закрой ворота гаража"},
	{"sand", "Как новенькая", "Зачисти деталь болгаркой с лепестковым кругом до чистого металла"},
	{"fab", "Золотые руки", "Нарисуй деталь маркером на листе и вырежи её болгаркой"},
	{"lan", "Вдвоём веселее", "Сыграй по сети с другом"},
	{"swimmer", "Пловец", "Проплыви 50 метров"},
	{"diver", "Ныряльщик", "Пробудь под водой 10 секунд"},
	{"treasure", "Кладоискатель", "Найди на дне реки затонувший универсал с деревянными бортами"},
	{"wreckhunt", "Подводный поисковик", "Найди на дне рек пять затонувших машин"},
	{"salvage", "Со дна — во двор", "Подними машину со дна реки водолазом с краном"},
	{"fisher", "Рыбак", "Поймай карася на удочку"},
}

func achByID(id string) *Achievement {
	for i := range achievements {
		if achievements[i].ID == id {
			return &achievements[i]
		}
	}
	return nil
}

type achPop struct {
	a *Achievement
	t float64
}

// account — аккаунт этого сохранения (nil — ещё не зарегистрирован).
func (gm *Game) account() *Account {
	if gm.accounts == nil || gm.st.Account == "" {
		return nil
	}
	return gm.accounts.find(gm.st.Account)
}

// achieve — получить достижение (один раз на аккаунт). До регистрации — запоминается.
func (gm *Game) achieve(id string) {
	a := achByID(id)
	if a == nil || gm.accounts == nil {
		return
	}
	acc := gm.account()
	if acc == nil {
		for _, p := range gm.pendingAch {
			if p == id {
				return
			}
		}
		gm.pendingAch = append(gm.pendingAch, id)
		return
	}
	if acc.Ach == nil {
		acc.Ach = map[string]string{}
	}
	if _, ok := acc.Ach[id]; ok {
		return
	}
	acc.Ach[id] = time.Now().Format("2006-01-02 15:04")
	gm.accounts.save()
	gm.achPops = append(gm.achPops, achPop{a, 6})
	gm.snd.Click(3)
}

// achTick — достижения, которые проверяются по состоянию игры.
func (gm *Game) achTick(dt float64) {
	if gm.accounts == nil {
		return
	}
	for i := range gm.achPops {
		gm.achPops[i].t -= dt
	}
	for len(gm.achPops) > 0 && gm.achPops[0].t <= 0 {
		gm.achPops = gm.achPops[1:]
	}
	gm.achCD -= dt
	if gm.achCD > 0 {
		return
	}
	gm.achCD = 0.5
	s := gm.st
	c := &gm.car
	kmh := math.Abs(c.V) * 3.6
	if gm.inCar && c.Running {
		gm.achieve("alive")
	}
	if gm.inCar && kmh >= 100 {
		gm.achieve("kmh100")
		if daylight(s.Hour) < 0.6 {
			gm.achieve("night")
		}
	}
	if gm.inCar && kmh >= 160 {
		gm.achieve("kmh160")
	}
	if c.Air && gm.inCar {
		gm.achieve("airtime")
	}
	if s.Money >= 1000000 {
		gm.achieve("rich")
	}
	if len(s.Owned)+1 >= 5 {
		gm.achieve("fleet")
	}
	if s.In("supercharger") || s.In("whirlwind") {
		gm.achieve("blower")
	}
	if s.Engine == "v8" {
		gm.achieve("v8")
	}
	if longBed(&s.CarData) {
		gm.achieve("torval")
	}
	if gm.wet.Sunk {
		gm.achieve("sunk")
	}
}

// ---------- регистрация ----------

const menuRegister = 100

// registerName — попытаться войти под ником (новый — создаётся, свой — входишь, чужой — нельзя).
// Возвращает текст ошибки ("" — вошёл).
func (gm *Game) registerName(name string) string {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 3 || len([]rune(name)) > 16 {
		return "Ник — от 3 до 16 символов"
	}
	s := gm.st
	if s.SaveID == "" {
		s.SaveID = newSaveID()
	}
	db := gm.accounts
	if a := db.find(name); a != nil {
		if a.Owner == s.SaveID {
			s.Account = a.Name
			gm.flushPendingAch()
			return ""
		}
		if a.Name == devName {
			gm.achieve("thief")
			return "Занято! Это аккаунт разработчика игры — Mike228. Его не украсть"
		}
		return "Занято! Ник «" + a.Name + "» уже есть у другого игрока"
	}
	if isDevName(name) {
		gm.achieve("thief")
		return "Занято! Это аккаунт разработчика игры — Mike228. Его не украсть"
	}
	acc := &Account{Name: name, Desc: "Механик-любитель", Owner: s.SaveID, Created: time.Now().Format("2006-01-02")}
	db.List = append(db.List, acc)
	db.save()
	s.Account = acc.Name
	gm.flushPendingAch()
	return ""
}

// pickAccount — выбрать аккаунт из списка: свой — вход, чужой — «украден».
func (gm *Game) pickAccount(a *Account) string {
	s := gm.st
	if a.Owner == s.SaveID && s.SaveID != "" {
		s.Account = a.Name
		gm.flushPendingAch()
		return ""
	}
	if a.Name == devName {
		gm.achieve("thief")
	}
	return "Этот аккаунт украден! Он принадлежит другому игроку — войти нельзя"
}

func (gm *Game) flushPendingAch() {
	p := gm.pendingAch
	gm.pendingAch = nil
	for _, id := range p {
		gm.achieve(id)
	}
}

// updateRegister — ввод ника с клавиатуры, Enter — регистрация, клик по нику из списка — вход.
func (gm *Game) updateRegister() {
	for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		if len([]rune(gm.regInput)) < 16 && (unicode.IsLetter(rune(r)) || unicode.IsDigit(rune(r)) || r == ' ' || r == '_' || r == '-') {
			gm.regInput += string(rune(r))
		}
	}
	if rl.IsKeyPressed(rl.KeyBackspace) && len(gm.regInput) > 0 {
		rs := []rune(gm.regInput)
		gm.regInput = string(rs[:len(rs)-1])
	}
	done := func(msg string) {
		gm.regMsg = msg
		if msg == "" {
			gm.snd.Click(4)
			gm.menu = menuDifficulty
			if gm.st.Started {
				gm.menu = menuNone
			}
			gm.Good("Ты вошёл как «" + gm.st.Account + "»")
		} else {
			gm.snd.Click(6)
		}
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		done(gm.registerName(gm.regInput))
		return
	}
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		for i, a := range gm.accounts.List {
			if i >= 8 {
				break
			}
			x, y, w, h := regRow(i)
			if mouseIn(x, y, w, h) {
				done(gm.pickAccount(a))
				return
			}
		}
	}
}

func regRow(i int) (x, y, w, h float64) {
	return ScreenW/2 - 300, ScreenH/2 + 40 + float64(i)*34, 600, 30
}

func (gm *Game) drawRegister() {
	rect(0, 0, ScreenW, ScreenH, color.RGBA{14, 16, 22, 245})
	txtC("Регистрация", ScreenW/2, ScreenH/2-250, 40, color.RGBA{240, 210, 120, 255})
	txtC("Придумай ник. Игра запомнит, чей это аккаунт: чужим войти не получится.", ScreenW/2, ScreenH/2-195, 18, colInfo)
	x, y := ScreenW/2-300, ScreenH/2-150
	rect(x, y, 600, 54, color.RGBA{40, 44, 54, 255})
	rl.DrawRectangleLines(int32(x), int32(y), 600, 54, color.RGBA{200, 180, 100, 255})
	cursor := ""
	if int(rl.GetTime()*2)%2 == 0 {
		cursor = "|"
	}
	txt(gm.regInput+cursor, x+16, y+12, 28, color.RGBA{250, 250, 250, 255})
	txtC("Enter — зарегистрироваться", ScreenW/2, y+66, 18, color.RGBA{180, 180, 180, 255})
	if gm.regMsg != "" {
		txtC(gm.regMsg, ScreenW/2, y+96, 20, colBad)
	}
	txtC("Аккаунты на этом компьютере:", ScreenW/2, ScreenH/2+10, 17, color.RGBA{180, 180, 180, 255})
	for i, a := range gm.accounts.List {
		if i >= 8 {
			break
		}
		rx, ry, rw, rh := regRow(i)
		bg := color.RGBA{36, 38, 46, 240}
		if mouseIn(rx, ry, rw, rh) {
			bg = color.RGBA{70, 64, 40, 250}
		}
		rect(rx, ry, rw, rh, bg)
		label := a.Name
		if a.Name == devName {
			label += " — разработчик"
		}
		txt(label, rx+12, ry+5, 18, colInfo)
		when := "создан " + a.Created
		txt(when, rx+rw-txtW(when, 15)-12, ry+7, 15, color.RGBA{150, 150, 150, 255})
	}
}

// drawStar2D — пятиконечная звезда (в шрифте игры такого символа нет).
func drawStar2D(cx, cy, r float64, col color.RGBA) {
	pt := func(i int, rr float64) rl.Vector2 {
		a := -math.Pi/2 + float64(i)*math.Pi/5
		return v2(cx+math.Cos(a)*rr, cy+math.Sin(a)*rr)
	}
	c := v2(cx, cy)
	for i := 0; i < 10; i++ {
		ra, rb := r, r*0.42
		if i%2 == 1 {
			ra, rb = rb, ra
		}
		// обход против часовой стрелки на экране — иначе raylib треугольник не рисует
		rl.DrawTriangle(c, pt(i+1, rb), pt(i, ra), col)
	}
}

// drawAchPops — выскочившие достижения в правом верхнем углу (под шкалами голода).
func (gm *Game) drawAchPops() {
	y := 110.0
	for _, p := range gm.achPops {
		a := clamp(p.t, 0, 1)
		w := math.Max(txtW(tr(p.a.Title), 20), txtW(tr(p.a.Desc), 15)) + 70
		x := ScreenW - w - 12 + (1-clamp(6-p.t, 0, 1))*(w+20) // въезжает справа
		rect(x, y, w, 62, color.RGBA{30, 26, 14, uint8(230 * a)})
		rl.DrawRectangleLines(int32(x), int32(y), int32(w), 62, withA(color.RGBA{230, 190, 80, 255}, uint8(255*a)))
		rl.DrawCircle(int32(x+30), int32(y+31), 18, withA(color.RGBA{230, 190, 80, 255}, uint8(255*a)))
		drawStar2D(x+30, y+31, 12, withA(color.RGBA{60, 40, 10, 255}, uint8(255*a))) // символа «звезда» в шрифте нет — рисуем
		txt("Достижение: "+p.a.Title, x+58, y+9, 20, withA(color.RGBA{255, 225, 140, 255}, uint8(255*a)))
		txt(p.a.Desc, x+58, y+36, 15, withA(colInfo, uint8(255*a)))
		y += 70
	}
}

// achItems — список достижений (меню).
func (gm *Game) achItems() []MenuItem {
	acc := gm.account()
	var out []MenuItem
	got := 0
	for _, a := range achievements {
		mark, right := "· ", "закрыто"
		if acc != nil && acc.Ach != nil {
			if when, ok := acc.Ach[a.ID]; ok {
				mark, right = "+ ", when
				got++
			}
		}
		out = append(out, MenuItem{mark + a.Title + " — " + a.Desc, right, nil})
	}
	name := "без аккаунта"
	if acc != nil {
		name = acc.Name
	}
	head := MenuItem{fmt.Sprintf("Аккаунт: %s · получено %d из %d", name, got, len(achievements)), "", nil}
	return append([]MenuItem{head}, out...)
}

// bribe — взятка разработчику: 10% денег (у самого разработчика — бесплатно), текущая машина как новая.
func (gm *Game) bribe() bool {
	s := gm.st
	dev := gm.accounts.find(devName)
	if s.Account == devName {
		repairCar(&s.CarData)
		gm.car.resetVertical()
		gm.Good("Разработчик чинит свою машину сам — бесплатно. «" + s.Name + "» снова как новая")
		return true
	}
	if s.Money < 10 {
		gm.Warn("Даже на взятку нет денег")
		return false
	}
	amount := s.Money / 10
	s.Money -= amount
	if dev != nil {
		dev.Bribes += amount
		gm.accounts.save()
	}
	repairCar(&s.CarData)
	gm.car.resetVertical()
	gm.achieve("bribe")
	gm.Good(fmt.Sprintf("Mike228 принял взятку %d марок (10%% твоих денег) — «%s» снова как новая", amount, s.Name))
	return true
}
