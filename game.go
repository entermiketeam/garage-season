package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

var saveFile = "save.json" // тесты подменяют путь, чтобы не трогать сохранение игрока

type Tool struct {
	Name string
	Size int // -1 — отвёртка
}

var Tools = []Tool{
	{"Руки", 0}, {"Ключ 7", 7}, {"Ключ 8", 8}, {"Ключ 10", 10}, {"Ключ 12", 12},
	{"Ключ 13", 13}, {"Ключ 14", 14}, {"Ключ 15", 15}, {"Свечной 16", 16}, {"Отвёртка", -1},
}

const (
	TNone = iota
	TBolt
	TPart
	TItem
	TSlot
	TStand
)

type Target struct {
	Kind int
	ID   string
	Bolt int
	Dist float64
}

type Game struct {
	st    *State
	world *World
	car   Car
	snd   *Sound
	msgs  []Msg
	flags map[string]bool

	inCar           bool
	px, pz          float64
	yaw, pitch      float64
	eye             float64
	held            string
	tool            int
	target          Target
	help, paused    bool
	thirdPerson     bool
	lookYaw, lookP  float64
	shop            bool
	shopSel         int
	jobCD, autosave float64
	repeat          int
	wheelAcc        float64
	lastTarget      string
	quit            bool
	captured        bool
	skipLook        int
	stepT           float64
	standTurning    bool
	dragging        string
	py, vy          float64 // высота прыжка и вертикальная скорость
	frame           int

	nbCar              *CarData
	neighbor, granny   *NPC
	npcChat            float64
	broke              bool
	crankFail          float64
	traffic            []*TrafficCar
	lm                 *ListMenu
	order              *Order
	offers             []Order
	orderName          string
	septic             *SepticJob
	truck              Moped
	onTruck            bool
	client             *NPC
	clientT            float64
	jobCD2             float64
	dead               bool
	deathReason        string
	seatX              float64 // смещение на сиденье (+ вправо)
	carTarget          string
	drunk              *NPC
	drunkOffered       bool
	punchT             float64
	driveHintT         float64
	deliverN           int
	onMoped            bool
	quietSwap          bool // переключение машины без сообщений
	busBedAim          bool // смотришь на спальное место микроавтобуса
	marketT, sleepFade float64
	stuckT, ghostT     float64 // застревание машины в препятствии
	gravT              float64 // таймер проверки «висит в воздухе»
	pushing            float64 // толкаешь машину
	bike               *Bike   // на чём едешь (велосипед и т.п.)
	race               *Race
	fog                *fogShader
	mesas              []Mesa
	canyonLvl          map[int]int // каким снегом построена сетка каждого каньона
	sprayT             float64     // идёт покраска (для облачка)
	sprayHit           V3
	sprayZone          string
	ropeTied           bool     // один конец троса уже на фаркопе
	ropeFrom           *CarData // к чьему фаркопу привязан (nil — текущая машина)
	abandonT           float64  // таймер появления брошенных машин
	moped              Moped
	menu, diffChoice   int
	examOrder          []int
	examIdx, examRight int
	instAnim           map[string]float64 // деталь «садится» на место (сколько осталось, с)
	cops               []*Cop             // полиция
	wanted             int                // уровень розыска (0 — не ищут)
	wantFine           int                // накопленный штраф
	wantWhy            []string           // за что
	chaseLost, stopT   float64            // таймеры погони: оторвался / стоишь перед полицией
	chaseT             float64            // сколько длится погоня
	busted             float64            // показ сцены штрафа
	copSpeedCD         float64            // пауза между замечаниями
	wet                waterState         // машина в воде
	swim               swimState          // герой в воде: вброд, вплавь, нырок
	accounts           *AccountDB         // аккаунты на этом компьютере
	pendingAch         []string           // достижения до регистрации
	achPops            []achPop           // выскочившие достижения
	achCD              float64
	regInput, regMsg   string      // экран регистрации
	progOffer          *progOffer  // программа, которую игра предлагает сделать на компьютере
	ruts               []rut       // колеи в снегу
	peds               []*Ped      // пешеходы на тротуарах
	bench              *benchState // работа у тисков (камера у верстака, курсор — инструмент)
	net                *Net        // сетевая игра с другом
	netLastAddr        string      // последний адрес, по которому подключались (servers.go)
	chat               []chatLine  // чат сетевой игры (chat.go)
	chatOn, chatFresh  bool
	chatInput          string
	chatClock          float64
	chatHinted         bool
	passenger          bool // в гостях — пассажиром в машине хозяина (passenger.go)
	passPrev           V3
	passSpeed          float64
	netShowedHelp      bool
	grinderSpin        float64 // угол круга болгарки в руках
	grinderRPM         float64
	rutDist            float64
	wreckTrunkOpen     bool // багажник затонувшего «Пайнвуда» открыт (куда он движется)
	wreckTrunkSet      bool
	wreckNewsFixed     bool     // новость рыбаков сверена с местом затонувших (один раз за запуск)
	benchBlock         bool     // болгаркой чистим блок на стенде (а не деталь в тисках)
	sandAim            *sandHit // болгарка наведена на свою машину: что под кругом (bodysand.go)
	bodySparks         []spark  // искры от зачистки кузова
	sandShow           float64  // сколько ещё показывать карту зачистки кузова
	sandNoteMsg        string   // последняя подсказка при зачистке (не повторять)
	sandNoteAt         int
	carpDay            int         // на какой день посчитаны караси
	carpCache          []carp      // караси в затонувших машинах сегодня
	fish               fishState   // удочка заброшена
	prompt             *textPrompt // ввод текста (описание аккаунта, ник, сумма взятки)
	plungeT            float64     // через сколько секунд машина трафика может съехать в реку (plunge.go)
	plungeSet          bool
	plungeTry          float64     // таймер истёк: пробовать не каждый кадр (проверка пути до воды не бесплатная)
	washAim            *washHit    // губка наведена на свою машину (sponge.go)
	washT, washRub     float64     // звук мытья; фаза движения руки
	foam               []foamBlob  // мыльная пена на кузове
	worldsUI           worldsUI    // экран миров (worlds.go)
	serversUI          serversUI   // экран серверов (servers.go)
	lan                *lanBrowser // поиск серверов, пока открыт экран серверов (lan.go)
	lanT               float64
}

const reach = 2.4

func NewGame() *Game { return newGameIn(NewWorld()) }

// newGameIn — игра из сохранения saveFile на готовой карте (карта у всех миров одна,
// а всё, чем миры различаются, лежит в сохранении).
func newGameIn(w *World) *Game {
	gm := &Game{flags: map[string]bool{}, eye: 1.68, instAnim: map[string]float64{}}
	gm.world = w
	gm.st = loadState()
	gm.accounts = loadAccounts()
	// мир — игрока этого компьютера: его аккаунты, язык и громкость (worlds.go)
	gm.st.SaveID = gm.accounts.ensurePlayer()
	gm.accounts.applySettings(gm.st)
	if a := gm.accounts.find(gm.st.Account); gm.st.Account != "" && (a == nil || a.Owner != gm.st.SaveID) {
		gm.st.Account = "" // мир с чужим аккаунтом (скопирован с другого компьютера) — войти в свой
	}
	if gm.st.Started && gm.st.Account == "" {
		// сохранение, начатое до аккаунтов, — это игра самого разработчика: аккаунт Mike228
		// (такой мир делает игрока разработчиком — ensurePlayer)
		if a := gm.accounts.find(devName); a != nil && a.Owner == gm.st.SaveID {
			gm.st.Account = devName
		}
	}
	if !gm.st.Started {
		// новая игра: регистрация, потом выбор сложности и экзамен на права
		gm.menu = menuDifficulty
		if gm.st.Account == "" {
			gm.menu = menuRegister
		}
		gm.parkInGarage()
		gm.st.CarX, gm.st.CarZ, gm.st.CarH = gm.car.X, gm.car.Z, gm.car.H
		gm.st.PX, gm.st.PZ, gm.st.PYaw = gm.world.G.X+1.5, gm.world.G.Z-2.5, math.Pi
	}
	if gm.st.Started && len(gm.st.Market) == 0 && len(gm.st.Owned) == 0 {
		gm.st.Market = genMarket(gm.world, 77)
	}
	gm.initBikes()
	setLang(gm.st.Lang)
	gm.applyVolume()
	if gm.st.Started {
		gm.giveVan()
		gm.ensureMuscle()
		gm.ensureSedan4()
		gm.ensureWagon()
		gm.ensureSerbianCars()
		gm.ensureN150()
		gm.ensureFica()
		gm.ensureCondor()
		gm.repairGift()
	}
	if !gm.st.MopedInit {
		ms := gm.world.MopedSpawn
		gm.st.MopedX, gm.st.MopedZ, gm.st.MopedH, gm.st.MopedInit = ms[0], ms[1], ms[2], true
	}
	gm.moped = Moped{X: gm.st.MopedX, Z: gm.st.MopedZ, H: gm.st.MopedH}
	if gm.st.DrunkSold && !gm.st.InjHanded && !gm.st.In("injector") {
		if _, ok := gm.st.Items["injector"]; ok {
			gm.giveToHands("injector")
			gm.Good("Инжектор от Толика у тебя в руках. Вези его в гараж — с ним можно сесть в машину или на мопед.")
		}
	}
	gm.st.InjHanded = true
	gm.nbCar = neighborCar(gm.world)
	gm.neighbor, gm.granny = newNPCs(gm.world)
	gm.drunk = newDrunk(gm.world)
	ts := gm.world.TruckSpawn
	gm.truck = Moped{X: ts[0], Z: ts[1], H: ts[2]}
	gm.clientT = 60
	gm.traffic = newTraffic(gm.world)
	if gm.st.Started {
		gm.relocateFromWater() // карта стала Белградом: ничего не должно стоять в реке или в стене
	}
	gm.syncDoors()
	gm.car.X, gm.car.Z, gm.car.H = gm.st.CarX, gm.st.CarZ, gm.st.CarH
	gm.car.resetVertical() // оставил машину на дне каньона — там она и стоит, а не падает заново
	gm.car.Handbrake, gm.car.Gear = true, 1
	gm.px, gm.pz, gm.yaw = gm.st.PX, gm.st.PZ, gm.st.PYaw
	return gm
}

func loadState() *State {
	data, err := os.ReadFile(saveFile)
	if err != nil {
		return NewState()
	}
	s := &State{}
	if json.Unmarshal(data, s) != nil || s.P == nil {
		return NewState()
	}
	s.fixup()
	return s
}

func (gm *Game) save() {
	if gm.worldsUI.notEntered {
		return // мир открыт только как фон экрана миров: в него ещё не заходили — не трогаем
	}
	gm.rememberSettings()
	if gm.netGuest() {
		// в гостях мир чужой: сохраняем только своё (каким оно было до подключения)
		if own := gm.net.own; own != nil {
			if data, err := json.MarshalIndent(own, "", " "); err == nil {
				_ = os.WriteFile(saveFile, data, 0o644)
			}
		}
		return
	}
	s := gm.st
	// вещь в руках записывается лежащей у ног (после загрузки она там), но из рук не выпадает:
	// раньше автосохранение раз в минуту роняло всё, что держишь (и удочку посреди рыбалки)
	held := gm.held
	if held != "" && held != "block" {
		gm.dropHeld(true)
	}
	if gm.held == "block" {
		gm.held = ""
	}
	defer func() {
		if held != "" {
			if held != "block" {
				delete(s.Items, held)
			}
			gm.held = held
		}
	}()
	s.CarX, s.CarZ, s.CarH = gm.car.X, gm.car.Z, gm.car.H
	s.PX, s.PZ, s.PYaw = gm.px, gm.pz, gm.yaw
	if gm.inCar {
		p := gm.car.Pose().ToWorld(V3{1.4, 0, 0})
		s.PX, s.PZ = p.X, p.Z
	}
	if data, err := json.MarshalIndent(s, "", " "); err == nil {
		_ = os.WriteFile(saveFile, data, 0o644)
	}
}

// ---------- позы ----------

func (gm *Game) enginePose() (Pose, bool) {
	if gm.held == "block" {
		return Pose{}, false
	}
	if gm.st.In("block") {
		return gm.car.Pose().Then(engineInCarFor(&gm.st.CarData)), true
	}
	if gm.st.P["block"].Missing {
		return Pose{}, false // у этой машины нет двигателя — стенд пуст
	}
	return gm.standPose(), true
}

func (gm *Game) viewPose(v View) (Pose, bool) {
	if v == ViewCar {
		return gm.car.Pose(), true
	}
	return gm.enginePose()
}

// partPose — поза, в которой задаются координаты детали (d.C).
func (gm *Game) partPose(d *PartDef) (Pose, bool) {
	if d.ID == "block" {
		return gm.car.Pose().Then(bayFor(&gm.st.CarData)), true
	}
	if d.ID == "hood" {
		return gm.hoodPose(), true
	}
	if d.ID == "spoiler" || d.ID == "c_spoiler" {
		return spoilerPoseFor(&gm.st.CarData, gm.car.Pose()), true
	}
	if isGlass(d.ID) {
		// стекло — на кузове, в двери или в пятой двери (открываются вместе с ним)
		if pn, ok := paneFor(&gm.st.CarData, d.ID); ok {
			return pn.basePose(&gm.st.CarData, gm.car.Pose()), true
		}
	}
	if d.View == ViewCar {
		return dentPose(&gm.st.CarData, d, animPose(d, gm.car.Pose(), &gm.car)), true
	}
	return gm.viewPose(d.View)
}

func minHalf(h V3) V3 {
	m := 0.02
	return V3{math.Max(h.X, m), math.Max(h.Y, m), math.Max(h.Z, m)}
}

func (gm *Game) camRay() (V3, V3) {
	o := V3{gm.px, gm.eyeY(), gm.pz}
	d := V3{math.Sin(gm.yaw) * math.Cos(gm.pitch), math.Sin(gm.pitch), -math.Cos(gm.yaw) * math.Cos(gm.pitch)}
	return o, d
}

// raycast — что под прицелом.
func (gm *Game) raycast() Target {
	s := gm.st
	o, d := gm.camRay()
	best := Target{Dist: reach}
	consider := func(t Target) {
		if t.Dist < best.Dist {
			best = t
		}
	}
	// держим деталь — ищем её место
	if gm.held != "" && !isLoose(gm.held) {
		if gm.held == "block" {
			// весь моторный отсек — большая зона
			if t, ok := rayPoseBox(o, d, gm.car.Pose().Then(bayFor(&s.CarData)), engineBayC, engineBayH); ok && t < reach+1 {
				return Target{Kind: TSlot, ID: "block", Dist: t}
			}
			// стенд целиком, от пола до двигателя
			if t, ok := rayPoseBox(o, d, gm.world.StandPose, standC, standH); ok && t < reach+1 {
				return Target{Kind: TStand, Dist: t}
			}
			return Target{}
		}
		pd := PartByID[gm.held]
		slot, slotOK := Target{}, false
		if isGlass(pd.ID) {
			// проём стекла (наклонный — коробкой по самому стеклу, а не вокруг него)
			if t, ok := gm.glassAt(o, d, pd.ID, 0.06); ok && t < reach {
				slot, slotOK = Target{Kind: TSlot, ID: pd.ID, Dist: t}, true
			}
		} else if p, ok := gm.partPose(pd); ok {
			if t, ok := rayPoseBox(o, d, p, pd.C, minHalf(partHalfFor(&s.CarData, pd)).Add(V3{0.02, 0.02, 0.02})); ok && t < reach {
				slot, slotOK = Target{Kind: TSlot, ID: pd.ID, Dist: t}, true
			}
		}
		// болты под прицелом — их можно крутить, даже держа деталь; но только если болт ближе
		// места установки (раньше болт где-то за ним перехватывал прицел, и деталь было не поставить)
		if bt, ok := gm.boltAt(o, d); ok && (!slotOK || bt.Dist < slot.Dist-0.03) {
			return bt
		}
		if slotOK {
			return slot
		}
		return Target{}
	}
	var partT Target
	partT.Dist = reach
	blockHit := Target{Dist: reach}
	for _, pd := range Parts {
		if !s.In(pd.ID) || gm.enclosed(pd.ID, d) {
			continue
		}
		p, ok := gm.partPose(pd)
		if !ok {
			continue
		}
		if pd.ID == "block" {
			if t, ok := blockWallsHit(o, d, gm.car.Pose().Then(engineInCarFor(&s.CarData))); ok && t < blockHit.Dist {
				blockHit = Target{Kind: TPart, ID: "block", Dist: t}
			}
		} else if isGlass(pd.ID) {
			// тонкая пластина по самому стеклу: руль и сиденье за ним прицелу не мешают
			if t, ok := gm.glassAt(o, d, pd.ID, 0.012); ok && t < partT.Dist {
				partT = Target{Kind: TPart, ID: pd.ID, Dist: t}
			}
		} else if t, ok := rayPoseBox(o, d, p, pd.C, minHalf(partHalfFor(&s.CarData, pd))); ok && t < partT.Dist {
			partT = Target{Kind: TPart, ID: pd.ID, Dist: t}
		}
		if gm.held == "" {
			for i, b := range boltsFor(&s.CarData, pd) {
				if t, ok := rayPoseBox(o, d, p, b.P, V3{0.028, 0.028, 0.028}.Mul(boltScale(pd.ID))); ok && t < best.Dist {
					best = Target{Kind: TBolt, ID: pd.ID, Bolt: i, Dist: t}
				}
			}
		}
	}
	if best.Kind == TBolt && partT.Kind == TPart && partT.Dist < best.Dist-0.04 {
		best = partT
	} else if best.Kind != TBolt {
		consider(partT)
	}
	// блок на стенде
	if !s.In("block") && !s.P["block"].Missing && gm.held == "" {
		if t, ok := blockWallsHit(o, d, gm.standPose()); ok && t < blockHit.Dist {
			blockHit = Target{Kind: TPart, ID: "block", Dist: t}
		}
	}
	// стенки блока закрывают то, что за ними; болты в приоритете
	if blockHit.Kind != TNone && best.Kind != TBolt && blockHit.Dist < best.Dist+0.005 {
		best = blockHit
	}
	// лежащие предметы
	if gm.held == "" {
		for id, it := range s.Items {
			if it.Car && gm.eye < 1.3 && !gm.inCar {
				continue // присел — смотришь под машину, вещи в кузове не мешают
			}
			sz := itemSize(id)
			half := minHalf(sz.Half())
			if it.Car {
				half = half.Add(V3{0.03, 0.03, 0.03}) // в багажнике целиться проще
			}
			if t, ok := rayPoseBox(o, d, gm.itemPose(it), V3{}, half); ok {
				if it.Car && (best.Kind == TBolt || best.Kind == TPart) && best.Dist > t-0.25 {
					// вещь в багажнике важнее болтов и деталей под ней (бензобак и т.п.)
					best = Target{Kind: TItem, ID: id, Dist: t}
					continue
				}
				consider(Target{Kind: TItem, ID: id, Dist: t})
			}
		}
	}
	return best
}

// ---------- обновление ----------

func (gm *Game) Update(dt float64) {
	gm.frame++
	for i := range gm.msgs {
		gm.msgs[i].T -= dt
	}
	for len(gm.msgs) > 0 && gm.msgs[0].T <= 0 {
		gm.msgs = gm.msgs[1:]
	}
	gm.chatClock += dt
	gm.netTick(dt)
	gm.lanTick(dt)
	if gm.prompt != nil {
		gm.setCursor(false)
		gm.updatePrompt()
		gm.snd.Pump()
		return
	}
	if gm.chatOn {
		// пишешь в чат — стоишь на месте, клавиши игры не работают (Esc закрывает чат, а не ставит паузу)
		gm.updateChat()
		gm.snd.Set(gm.car.RPM, 0, gm.car.Running, false, false)
		gm.snd.Pump()
		return
	}
	// Cmd+Q — сохранить и выйти в любой момент
	if (rl.IsKeyDown(rl.KeyLeftSuper) || rl.IsKeyDown(rl.KeyRightSuper)) && rl.IsKeyPressed(rl.KeyQ) {
		gm.save()
		gm.quit = true
		return
	}
	// окно потеряло фокус (Cmd+Tab и т.п.) — пауза и курсор свободен
	if gm.frame > 60 && !rl.IsWindowFocused() && !gm.paused && !debugNoPause {
		gm.paused = true
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		switch {
		case gm.help:
			gm.help = false
		case gm.shop:
			gm.shop = false
		case gm.bench != nil:
			gm.stopBench()
		default:
			gm.paused = !gm.paused
		}
	}
	if gm.dead || gm.lm != nil || gm.menu != menuNone || gm.paused {
		gm.snd.SetSiren(0) // экран смерти, меню, пауза — мир стоит, сирена молчит
		gm.snd.SetGrinder(0, 0)
	}
	if gm.dead {
		gm.setCursor(false)
		gm.updateDeath()
		gm.snd.Pump()
		return
	}
	if gm.lm != nil {
		gm.setCursor(false)
		gm.updateListMenu()
		gm.snd.Pump()
		return
	}
	if gm.menu != menuNone {
		gm.setCursor(false)
		gm.updateMenu()
		gm.snd.Pump()
		return
	}
	if gm.paused {
		gm.setCursor(false)
		gm.updatePause()
		gm.snd.Set(gm.car.RPM, 0, gm.car.Running, false, false)
		gm.snd.Pump()
		return
	}
	// T в сетевой игре — чат (эвакуатор — на Y)
	if gm.net != nil && rl.IsKeyPressed(rl.KeyT) {
		gm.openChat()
		return
	}
	gm.setCursor(gm.bench == nil) // у тисков курсор свободен — это инструмент
	if rl.IsKeyPressed(rl.KeyH) {
		gm.help = !gm.help
	}

	crank := false
	if gm.inCar || gm.onTruck || gm.bike != nil || gm.onMoped {
		gm.snd.SetGrinder(0, 0)
	}
	if gm.passenger {
		gm.updatePassenger(dt)
		c := &gm.car
		c.Throttle, c.Brake, c.Clutch = 0, 0, 0
	} else if gm.inCar {
		crank = gm.updateCar(dt)
	} else if gm.onTruck {
		gm.updateTruck(dt)
		c := &gm.car
		c.Throttle, c.Brake, c.Clutch = 0, 0, 0
	} else if gm.bike != nil {
		gm.updateBike(dt)
		c := &gm.car
		c.Throttle, c.Brake, c.Clutch = 0, 0, 0
	} else if gm.onMoped {
		gm.updateMoped(dt)
		c := &gm.car
		c.Throttle, c.Brake, c.Clutch = 0, 0, 0
	} else {
		gm.updateFoot(dt)
		c := &gm.car
		c.Throttle, c.Brake, c.Clutch = 0, 0, 0
		c.Steer = approach(c.Steer, 0, dt)
	}
	gm.needsTick(dt)
	gm.installTick(dt)
	gm.achTick(dt)
	gm.doorsTick(dt)
	gm.winterTick(dt)
	gm.newsTick()
	gm.engineTick(dt, crank)
	gm.physStep(dt)
	gm.netFollowHostCar()
	gm.passengerSeat()
	gm.waterTick(dt)
	gm.grimeTick(dt)
	gm.glassTick(dt)
	gm.canyonTick()
	gm.towTick(dt)
	gm.vibration(dt)
	gm.simCommon(dt)
	gm.npcTick(dt)
	gm.septicTick(dt)
	gm.trafficTick(dt)
	gm.pedTick(dt)
	gm.copTick(dt)
	gm.clientTick(dt)
	gm.abandonTick(dt)
	gm.wreckTick(dt)
	gm.sunkTick(dt)
	gm.washTick(dt)
	gm.fishTick(dt)
	gm.raceTick(dt)
	gm.pushItemsFromUnderCars()
	gm.gravityTick(dt)
	gm.carRollTick(dt)
	gm.junkTick()
	gm.clockTick(dt)
	gm.weatherTick(dt)
	gm.marketTick(dt)
	gm.sleepFade = math.Max(0, gm.sleepFade-dt)
	gm.ghostT = math.Max(0, gm.ghostT-dt)
	gm.jobCD2 = math.Max(0, gm.jobCD2-dt)
	if gm.order != nil {
		gm.order.Deadline -= dt
	}
	c := &gm.car
	gm.st.CarX, gm.st.CarZ, gm.st.CarH = c.X, c.Z, c.H
	if gm.onTruck {
		m := &gm.truck
		gm.snd.SetEngine(&engDiesel)
		gm.snd.Set(900+math.Abs(m.V)*160, m.Throttle, true, false, false)
	} else if gm.onMoped {
		m := &gm.moped
		gm.snd.SetEngine(&engMoped)
		gm.snd.Set(1900+m.V*420, m.Throttle, true, false, true)
	} else {
		gm.snd.SetEngine(engineProfileFor(&gm.st.CarData))
		gm.snd.Set(c.RPM, c.thrEff, c.Running, c.Cranking, !gm.st.In("exhaust_mani") || !gm.st.In("muffler"))
	}
	gm.snd.SetSiren(gm.sirenLevel()) // сирена слышна, на чём бы ты ни ехал
	if gm.snd != nil {
		G := gm.world.G
		pp := gm.playerPos()
		ex, ez := pp.X, pp.Z
		gm.snd.Outdoor = math.Abs(ex-G.X) > 4.6 || math.Abs(ez-G.Z) > 5.6
	}
	gm.snd.Pump()
	gm.autosave += dt
	if gm.autosave > 60 {
		gm.autosave = 0
		gm.save()
	}
}

// setCursor захватывает или отпускает мышь только при смене состояния
// (raylib при каждом вызове возвращает курсор в центр окна).
func (gm *Game) setCursor(captured bool) {
	if captured == gm.captured || !rl.IsWindowReady() {
		return
	}
	gm.captured = captured
	if captured {
		rl.DisableCursor()
		gm.skipLook = 3
	} else {
		rl.EnableCursor()
	}
}

func (gm *Game) mouseDelta() (float64, float64) {
	md := rl.GetMouseDelta()
	if gm.skipLook > 0 {
		gm.skipLook--
		return 0, 0
	}
	return float64(md.X), float64(md.Y)
}

// Кнопки меню паузы.
// Последние две — «звук» и «язык»: вместо них рисуются свои подписи.
var pauseButtons = []string{"Продолжить", "Сохранить игру", "Миры", "Справка по сборке", "Достижения", "Аккаунт и настройки", "Взятка разработчику Mike228", "Серверы — игра с другом", "Сохранить и выйти", "звук", "язык"}

// applyVolume — громкость из сохранения (по умолчанию 50%).
func (gm *Game) applyVolume() {
	s := gm.st
	if !s.VolumeSet {
		s.Volume, s.VolumeSet = 50, true
	}
	if rl.IsWindowReady() { // в проверках окна и звука нет
		rl.SetMasterVolume(float32(s.Volume) / 100)
	}
}

func (gm *Game) volumeButton() string {
	if gm.st.Volume == 0 {
		return "Звук: выключен (нажми — включить)"
	}
	return fmt.Sprintf("Звук: %d%% (нажми — тише)", gm.st.Volume)
}

func pauseButtonRect(i int) (x, y, w, h float64) {
	w, h = 380, 37
	return ScreenW/2 - w/2, ScreenH/2 - 194 + float64(i)*41, w, h
}

func (gm *Game) updatePause() {
	if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		return
	}
	m := rl.GetMousePosition()
	for i := range pauseButtons {
		x, y, w, h := pauseButtonRect(i)
		if float64(m.X) < x || float64(m.X) > x+w || float64(m.Y) < y || float64(m.Y) > y+h {
			continue
		}
		switch pauseButtons[i] {
		case "Продолжить":
			gm.paused = false
		case "Сохранить игру":
			gm.save()
			gm.Good("Игра сохранена")
		case "Миры":
			gm.openWorlds(true)
		case "Достижения":
			gm.paused = false
			gm.openMenu("Достижения", "Получаешь — выскакивают в углу экрана", gm.achItems)
		case "Аккаунт и настройки":
			gm.paused = false
			gm.openAccountMenu()
		case "Взятка разработчику Mike228":
			gm.openMenu("Взятка разработчику Mike228", "Возьмёт 10% твоих денег — и машина, с которой работаешь, снова как новая", gm.bribeItems)
			gm.paused = false
		case "Серверы — игра с другом":
			gm.openServers()
		case "звук":
			// 100 → 75 → 50 → 25 → выкл → 100
			v := gm.st.Volume - 25
			if v < 0 {
				v = 100
			}
			gm.st.Volume = v
			gm.applyVolume()
		case "язык":
			if lang == "ru" {
				gm.st.Lang = "en"
			} else {
				gm.st.Lang = "ru"
			}
			setLang(gm.st.Lang)
			rl.SetWindowTitle(tr("Гаражный сезон"))
		case "Справка по сборке":
			gm.help = !gm.help
		case "Сохранить и выйти":
			gm.save()
			gm.quit = true
		}
	}
}

func (gm *Game) mouseLook(sens float64) {
	mdx, mdy := gm.mouseDelta()
	md := struct{ X, Y float64 }{mdx, mdy}
	gm.yaw += float64(md.X) * sens
	gm.pitch = clamp(gm.pitch-float64(md.Y)*sens, -1.5, 1.5)
}

// footTarget — что под прицелом, когда ходишь пешком: детали, предметы, прилавки, двери,
// машины, люди, затонувшие машины (с вещью в руках — только то, с чем она нужна).
func (gm *Game) footTarget() {
	gm.target = gm.raycast()
	if gm.held == "" {
		o, d := gm.camRay()
		if ft, ok := gm.fixtureAt(o, d); ok && ft.Dist < gm.target.Dist {
			gm.target = ft
		}
		if dt, ok := gm.doorAt(o, d); ok && dt.Dist < gm.target.Dist {
			gm.target = dt
		}
		if vt, ok := gm.viseAt(o, d); ok && vt.Dist < gm.target.Dist {
			gm.target = vt
		}
		// болты под закрытой крышкой моторного отсека «Фичи» сквозь крышку не видны
		lidOver := rearEngine(&gm.st.CarData) && gm.st.TrunkOpen < 0.5
		if gm.target.Kind != TBolt || lidOver {
			if ot, ok := gm.openAt(o, d); ok && ot.Dist < gm.target.Dist+0.01 && !gm.brokenGlassOver(ot) {
				gm.target = ot
			}
		}
		if ct, ok := gm.carAt(o, d); ok && ct.Dist < gm.target.Dist {
			gm.target = ct
		}
		if nt, ok := gm.npcAt(o, d); ok && nt.Dist < gm.target.Dist {
			gm.target = nt
		}
		if wt, ok := gm.wreckAt(o, d); ok && wt.Dist < gm.target.Dist {
			gm.target = wt
		}
	} else if gm.held != "block" {
		// с тросом или деталью в руках тоже видно свои машины и мусорные баки
		o, d := gm.camRay()
		if bt, ok := gm.binAt(o, d); ok && (gm.target.Kind == TNone || bt.Dist < gm.target.Dist) {
			gm.target = bt
		}
		if isGarageSign(gm.held) { // со снятой вывеской в руках видно рамку над воротами
			if ft, ok := gm.fixtureAt(o, d); ok && ft.ID == "sign" && (gm.target.Kind == TNone || ft.Dist < gm.target.Dist) {
				gm.target = ft
			}
		}
		if vt, ok := gm.viseAt(o, d); ok && (gm.target.Kind == TNone || vt.Dist < gm.target.Dist) {
			gm.target = vt
		}
		if ct, ok := gm.carAt(o, d); ok && ct.Dist < gm.target.Dist {
			gm.target = ct
		}
		if wt, ok := gm.wreckAt(o, d); ok && wt.ID != "rod" && (gm.target.Kind == TNone || wt.Dist < gm.target.Dist) {
			gm.target = wt
		}
		if isRope(gm.held) {
			if hit, ok := rayPoseBox(o, d, gm.car.Pose(), V3{0, 0.7, 0}, V3{0.85, 0.62, 2.1}); ok && hit < 4 && (gm.target.Kind != TCar || hit < gm.target.Dist) {
				gm.target = Target{Kind: TCar, ID: "current", Dist: hit}
			}
		}
	}
}

func (gm *Game) updateFoot(dt float64) {
	s := gm.st
	if gm.bench != nil {
		gm.updateBench(dt)
		return
	}
	gm.punchT = math.Max(0, gm.punchT-dt)
	gm.handTick(dt, gm.carSandTick(dt))
	gm.sprayT = math.Max(0, gm.sprayT-dt)
	if !gm.dragUpdate() {
		gm.mouseLook(0.0028)
	}
	// машина в воде — вызвать эвакуатор с водолазом можно и с берега
	if gm.wet.In && gm.towPressed() {
		gm.diveTow()
	}
	// ходьба
	sp := 2.6
	run := rl.IsKeyDown(rl.KeyLeftControl) || rl.IsKeyDown(rl.KeyRightControl) || rl.IsKeyDown(rl.KeyLeftAlt) || rl.IsKeyDown(rl.KeyRightAlt)
	if run {
		sp = 5 // бег — Ctrl
	}
	targetEye := 1.68
	if (rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift)) && !gm.swim.On {
		targetEye = 0.9 // присед — Shift (в воде Shift — нырнуть)
		sp = 1.3
	}
	if s.Hunger >= 100 {
		sp *= 0.5
	}
	// плавное опускание/подъём камеры
	gm.eye += (targetEye - gm.eye) * math.Min(1, dt*9)
	// прыжок на пробел (в воде по грудь не прыгнешь, вплавь Пробел — всплыть)
	if rl.IsKeyPressed(rl.KeySpace) && gm.py == 0 && gm.swim.Depth < 0.6 {
		gm.vy = 4.2
	}
	if gm.py > 0 || gm.vy > 0 {
		gm.py += gm.vy * dt
		gm.vy -= 13 * dt
		if gm.py <= 0 {
			v := -gm.vy
			gm.py, gm.vy = 0, 0
			gm.snd.Click(7)
			gm.footLanded(v) // с обрыва каньона — насмерть (canyon.go)
			if gm.dead {
				return
			}
		}
	}
	fx, fz := math.Sin(gm.yaw), -math.Cos(gm.yaw)
	rx, rz := math.Cos(gm.yaw), math.Sin(gm.yaw)
	mx, mz := 0.0, 0.0
	if rl.IsKeyDown(rl.KeyW) {
		mx, mz = mx+fx, mz+fz
	}
	if rl.IsKeyDown(rl.KeyS) {
		mx, mz = mx-fx, mz-fz
	}
	if rl.IsKeyDown(rl.KeyD) {
		mx, mz = mx+rx, mz+rz
	}
	if rl.IsKeyDown(rl.KeyA) {
		mx, mz = mx-rx, mz-rz
	}
	if gm.pushing > 0 {
		sp = math.Min(sp, 1.3) // машину толкать тяжело
	}
	if gm.world.deepSnow(gm.px, gm.pz) {
		sp *= 0.4 // снег по пояс
	}
	sp = gm.swimSpeed(sp, run) // вброд — медленнее, вплавь — своя скорость
	ox, oz := gm.px, gm.pz
	onDeck := gm.world.onRoad(ox, oz) && gm.world.riverEdge(ox, oz) < 0 // идёшь по мосту
	moving := false
	if l := math.Hypot(mx, mz); l > 0 {
		moving = true
		gm.pushCars(mx/l, mz/l, dt)
		gm.px += mx / l * sp * dt
		gm.pz += mz / l * sp * dt
		gm.stepT += sp * dt
		if gm.stepT > 0.75 {
			gm.stepT = 0
			if gm.swim.Depth > 0.2 && !gm.swim.On {
				gm.snd.Click(9) // шлёп по воде
			} else if !gm.swim.On {
				gm.snd.Click(7)
			}
		}
	}
	gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
	// в воду можно зайти и поплыть; с моста через перила — нет
	if onDeck {
		gm.world.bridgeRails(&gm.px, &gm.pz, 0.3)
	}
	gm.swimMove(ox, oz)
	// машины как препятствия
	pushOutOfCar(gm.car.Pose(), &gm.px, &gm.pz, 0.3)
	pushOutOfTruck(gm.truck.Pose(), &gm.px, &gm.pz, 0.3)
	for _, c := range gm.otherCars() {
		pushOutOfCar(c.Pose(), &gm.px, &gm.pz, 0.3)
	}
	gm.pushOutOfWrecks()
	gm.px = clamp(gm.px, -2200, 2200)
	gm.pz = clamp(gm.pz, -2200, 2200)
	gm.canyonFoot(ox, oz) // на скалу не залезть, с обрыва — падаешь (canyon.go)
	gm.swimTick(dt, moving)
	if gm.dead {
		return
	}

	// инструмент
	if rl.IsKeyPressed(rl.KeyQ) {
		gm.putHandBack(false)
		gm.tool = (gm.tool + len(Tools) - 1) % len(Tools)
	}
	if rl.IsKeyPressed(rl.KeyE) {
		gm.putHandBack(false)
		gm.tool = (gm.tool + 1) % len(Tools)
	}
	keys := []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree, rl.KeyFour, rl.KeyFive, rl.KeySix, rl.KeySeven, rl.KeyEight, rl.KeyNine, rl.KeyZero}
	for i, k := range keys {
		if rl.IsKeyPressed(k) {
			gm.putHandBack(false)
			gm.tool = i
		}
	}

	// в гостях по сети — только пешком: машиной и всем остальным управляет хозяин
	fKey := rl.IsKeyPressed(rl.KeyF)
	if fKey && gm.netGuest() {
		fKey = false
		if gm.nearHostCar() {
			if msg := gm.sitPassenger(); msg != "" { // у машины хозяина — сесть пассажиром
				gm.Warn(msg)
			}
			return
		}
		gm.Warn("В гостях ходишь пешком: за рулём — хозяин сервера. Подойди к его машине — F, и поедешь пассажиром")
	}
	// сесть в говновоз
	if fKey && gm.nearTruck() {
		if gm.held == "block" {
			gm.Warn("С двигателем на тельфере никуда не уедешь — опусти его")
		} else {
			gm.onTruck = true
			gm.lookYaw, gm.lookP = 0, -0.1
			gm.Msg("Ты в говновозе. W — газ, S — тормоз, A/D — руль, R у дома — откачка, F — выйти")
		}
		return
	}
	// сесть на велосипед, самокат, скейт или трицикл
	if i := gm.nearBike(); fKey && i >= 0 && gm.held == "" && !gm.nearMoped() {
		gm.bike = gm.st.Bikes[i]
		gm.lookYaw, gm.lookP = 0, -0.1
		gm.Msg(bikeKinds[gm.bike.Kind].Name + ": W — ехать, S — тормоз, A/D — руль, F — слезть")
		return
	}
	// сесть на мопед
	if fKey && gm.nearMoped() {
		if gm.held == "block" {
			gm.Warn("С двигателем на тельфере никуда не уедешь — опусти его")
		} else {
			gm.onMoped = true
			gm.lookYaw, gm.lookP = 0, -0.1
			gm.Msg("Ты на мопеде. W — газ, S — тормоз, A/D — руль, F — слезть")
		}
		return
	}
	// сесть в машину
	if fKey {
		if tw := gm.towed(); tw != nil && gm.held != "block" {
			// сел в машину на тросе — теперь тянет она
			dt := math.Hypot(gm.px-tw.CarX, gm.pz-tw.CarZ)
			if dt < 3.2 && dt < math.Hypot(gm.px-gm.car.X, gm.pz-gm.car.Z) {
				for i, c := range gm.st.Owned {
					if c == tw {
						gm.swapTowRoles(i)
						break
					}
				}
			}
		}
		if math.Hypot(gm.px-gm.car.X, gm.pz-gm.car.Z) >= 3.2 && gm.held != "block" {
			// стоишь у другой своей машины — садишься сразу в неё
			if i := gm.nearOwnedCar(3.2); i >= 0 {
				gm.quietSwap = true
				gm.swapProject(i)
				gm.quietSwap = false
			}
		}
		if math.Hypot(gm.px-gm.car.X, gm.pz-gm.car.Z) < 3.2 {
			if gm.held == "block" {
				gm.Warn("С двигателем на тельфере никуда не уедешь — опусти его")
			} else {
				if gm.held != "" {
					gm.Msg("«" + itemName(gm.held) + "» едет с тобой — после выхода будет в руках")
				}
				gm.inCar = true
				gm.lookYaw, gm.lookP = 0, -0.12
				gm.Msg("Ты в машине. I — зажигание, держи N — стартер, F — выйти")
				return
			}
		}
	}

	gm.rotateStand(dt)
	gm.footTarget()
	if o, d := gm.camRay(); gm.autoSwap(o, d, rl.IsMouseButtonPressed(rl.MouseButtonLeft)) {
		gm.target = gm.raycast()
		return
	}
	t := gm.target
	if gm.dragging != "" {
		return
	}
	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && gm.held == "" {
		if t.Kind == TWreck && t.ID == "rod" {
			gm.takeRod()
			return
		}
		if t.Kind == TOpen {
			gm.startDrag(t.ID)
			return
		}
		if t.Kind == TPart && t.ID == "hood" && s.AnyBoltTurned("hood") > 0 {
			gm.startDrag("hood")
			return
		}
	}
	gm.busBedAim = false
	if s.Body == "bus" && gm.held == "" {
		o, d := gm.camRay()
		if hit, ok := rayPoseBox(o, d, gm.car.Pose(), busBedC, busBedH); ok && hit < 3.2 && hit <= gm.target.Dist+0.6 {
			gm.busBedAim = true
		}
	}
	if rl.IsKeyPressed(rl.KeyR) {
		switch {
		case t.Kind == TWreck:
			gm.useWreck(t)
		case isSponge(gm.held) && gm.bucketAim():
			gm.wetSponge()
		case isCarp(gm.held):
			gm.eatCarp()
		case gm.busBedAim:
			gm.sleep()
		case isOrder(gm.held):
			gm.tryDeliver()
		case isPotato(gm.held):
			delete(s.Items, gm.held)
			gm.held = ""
			s.Hunger = math.Max(0, s.Hunger-12)
			gm.snd.Click(5)
			gm.Good("Хрум! Сырая картошка — так себе, но голод чуть отступил")
		case t.Kind == TFix:
			gm.useFixture(t.ID)
		case t.Kind == TPart && t.ID == "block" && s.Hand == "grinder" && gm.blockOnStand():
			gm.startBlockBench() // блок в тиски не влезает — чистят на стенде
		case t.Kind == TCar && isRope(gm.held):
			gm.attachTow(t)
		case t.Kind == TCar && t.ID == "owned" && t.Bolt < len(s.Owned) && s.Owned[t.Bolt].Towed:
			gm.detachTow(true)
		case t.Kind == TCar:
			gm.useCar(t)
		case t.Kind == TNpc:
			gm.talkTo(t.Bolt)
		default:
			gm.Msg("R — действие: наведись на холодильник, туалет или душ в доме")
		}
	}
	key := fmt.Sprintf("%d/%s/%d", t.Kind, t.ID, t.Bolt)
	if key != gm.lastTarget {
		gm.wheelAcc = 0
		gm.lastTarget = key
	}
	wheel := float64(rl.GetMouseWheelMove())
	lp := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	rp := rl.IsMouseButtonPressed(rl.MouseButtonRight)
	ld := rl.IsMouseButtonDown(rl.MouseButtonLeft)
	rd := rl.IsMouseButtonDown(rl.MouseButtonRight)

	// болгарка или маркер в руках: детали не берём и болты не крутим
	if s.Hand != "" {
		if lp && gm.sandAim == nil && (t.Kind == TItem || t.Kind == TPart || t.Kind == TBolt) {
			gm.Warn("В руках «" + handName(s.Hand) + "» — положи на полку (R по полке) или возьми ключ цифрой 1–0")
		}
		return
	}
	// в руках картошка или карась
	if isPotato(gm.held) || isCarp(gm.held) {
		if rp {
			gm.dropHeld(false)
		}
		return
	}
	// в руках удочка: ЛКМ — забросить / подсечь / смотать, ПКМ — положить
	if isRod(gm.held) {
		if rp {
			gm.fish = fishState{}
			gm.dropHeld(false)
			return
		}
		if lp {
			gm.rodClick()
		}
		return
	}
	// в руках губка: ЛКМ по машине — мыть (washTick), ПКМ — положить (по ведру — в ведро)
	if isSponge(gm.held) {
		if rp {
			if gm.bucketAim() {
				gm.spongeToBucket()
			} else {
				gm.dropHeld(false)
			}
		}
		return
	}
	// в руках ведро
	if isBucket(gm.held) {
		if rp {
			gm.dropHeld(false)
		}
		return
	}
	// в руках снятая вывеска: ПКМ — поставить (повесить — R по рамке над воротами)
	if isGarageSign(gm.held) {
		if rp {
			gm.dropHeld(false)
		}
		return
	}
	// в руках баллончик с краской
	if isSpray(gm.held) {
		if rp {
			gm.dropHeld(false)
			return
		}
		if ld {
			if z := gm.sprayTick(dt); z != "" {
				gm.sprayZone = z
			}
		}
		return
	}
	// в руках канистра
	if isCanister(gm.held) {
		if rp {
			gm.dropHeld(false)
			return
		}
		if ld {
			gm.pour(dt, t, lp)
		}
		return
	}
	// в руках деталь
	if gm.held != "" {
		if rp {
			gm.dropHeld(false)
			return
		}
		if t.Kind == TBolt {
			// крутим болт колесом мыши или ЛКМ, не выпуская деталь из рук
			gm.wheelAcc += wheel
			for gm.wheelAcc >= 1 {
				gm.wheelAcc--
				gm.turnBolt(t.ID, t.Bolt, +1)
			}
			for gm.wheelAcc <= -1 {
				gm.wheelAcc++
				gm.turnBolt(t.ID, t.Bolt, -1)
			}
			if lp {
				gm.repeat = -16
				gm.turnBolt(t.ID, t.Bolt, 1)
			} else if ld {
				gm.repeat++
				if gm.repeat >= 6 {
					gm.repeat = 0
					gm.turnBolt(t.ID, t.Bolt, 1)
				}
			}
			return
		}
		if lp {
			switch t.Kind {
			case TSlot:
				gm.tryInstall()
			case TStand:
				gm.held = ""
				gm.snd.Click(4)
				gm.Msg("Двигатель опущен обратно на стенд")
			default:
				if gm.held == "block" {
					gm.Warn("Наведи двигатель на моторный отсек машины или на стенд")
				} else {
					gm.Warn("Наведи прицел на подсвеченное место установки")
				}
			}
		}
		return
	}

	// отвёртка — настройка
	if Tools[gm.tool].Size == -1 && t.Kind == TPart && wheel != 0 {
		switch t.ID {
		case "carburetor":
			s.Mixture = clamp(s.Mixture+sign(wheel)*0.125, 0, 6)
			gm.snd.Click(1)
		case "distributor":
			s.Timing = clamp(s.Timing+sign(wheel)*0.5, 0, 35)
			gm.snd.Click(1)
		case "injector":
			gm.Msg("Инжектор настраивать не надо — он сам дозирует топливо")
		}
		return
	}

	if t.Kind == TBolt {
		gm.wheelAcc += wheel
		for gm.wheelAcc >= 1 {
			gm.wheelAcc--
			gm.turnBolt(t.ID, t.Bolt, +1)
		}
		for gm.wheelAcc <= -1 {
			gm.wheelAcc++
			gm.turnBolt(t.ID, t.Bolt, -1)
		}
		if lp || rp {
			gm.repeat = -16
			dir := 1
			if rp {
				dir = -1
			}
			gm.turnBolt(t.ID, t.Bolt, dir)
		} else if ld || rd {
			gm.repeat++
			if gm.repeat >= 6 {
				gm.repeat = 0
				dir := 1
				if rd {
					dir = -1
				}
				gm.turnBolt(t.ID, t.Bolt, dir)
			}
		}
		return
	}
	if !lp {
		return
	}
	switch t.Kind {
	case TNone, TNpc, TCar, TFix:
		gm.punch() // руки пустые и брать нечего — бьём
		return
	case TItem:
		if t.ID == bucketID && gm.spongeInBucket() {
			t.ID = spongeID // из ведра сначала берётся губка
		}
		gm.held = t.ID
		delete(s.Items, t.ID)
		gm.snd.Click(2)
	case TPart:
		if t.ID == "block" && !s.In("block") {
			gm.held = "block"
			gm.snd.Click(2)
			gm.Msg("Двигатель поднят тельфером. Наведи на моторный отсек (нужна прикрученная КПП)")
			return
		}
		gm.tryRemove(t.ID)
	}
}

func (gm *Game) turnBolt(id string, i, dir int) {
	d := PartByID[id]
	ps := gm.st.P[id]
	nv := ps.Bolts[i] + dir
	if nv < 0 || nv > d.Turns() {
		return
	}
	gm.addDirt(0.1)
	ps.Bolts[i] = nv
	if nv == d.Turns() {
		gm.snd.Click(3)
		if gm.st.Tight(id) {
			gm.Good("«" + d.Name + "» затянута")
		}
	} else {
		gm.snd.Click(1)
	}
}

func (gm *Game) tryInstall() {
	s := gm.st
	id := gm.held
	d := PartByID[id]
	if c := s.Conflict(id); c != "" {
		gm.Warn("Место занято: сначала сними «" + PartByID[c].Name + "» — " + PartByID[id].Name + " ставится вместо него")
		return
	}
	if m := s.MissingReq(id); len(m) > 0 {
		if id == "block" {
			gm.Warn("Сначала прикрути к двигателю: " + names(m))
		} else {
			gm.Warn("Сначала " + reqHint(s, m) + " — болты крутятся колесом мыши, даже с деталью в руках")
		}
		return
	}
	s.Install(id)
	gm.achieve("first_part")
	if gm.instAnim == nil {
		gm.instAnim = map[string]float64{}
	}
	gm.instAnim[id] = installTime // деталь подводится к месту и садится на крепёж
	gm.addDirt(0.8)
	gm.held = ""
	gm.snd.Click(4)
	switch {
	case id == "block":
		gm.Good("Двигатель в моторном отсеке. Затяни 4 опоры (по бокам блока)")
	case d.Bolts > 0:
		gm.Msg(fmt.Sprintf("Установлено: «%s». Затяни болты (%d шт.)", d.Name, d.Bolts))
	default:
		gm.Good("Установлено: «" + d.Name + "»")
	}
}

// liftEngineOut — снять двигатель одним кликом: всё, что соединяет его с машиной
// (кардан, приёмная труба с глушителем, патрубки, проводка), отсоединяется само и кладётся рядом,
// болты опор откручиваются. Двигатель повисает на тельфере — неси на стенд.
func (gm *Game) liftEngineOut() {
	s := gm.st
	var off []string
	for _, dep := range s.Dependents("block") {
		off = append(off, s.DetachTree(dep)...)
	}
	if len(off) > 0 {
		gm.dropNearCar(off)
	}
	for i := range s.P["block"].Bolts {
		s.P["block"].Bolts[i] = 0
	}
	s.Remove("block")
	gm.addDirt(0.5)
	gm.held = "block"
	gm.snd.Click(2)
	if len(off) > 0 {
		gm.Good("Двигатель на тельфере! Отсоединено и лежит рядом с машиной: " + names(off) + ". Неси двигатель на стенд.")
	} else {
		gm.Good("Двигатель на тельфере! Неси его на красный стенд — там ←/→ переворачивают.")
	}
}

// enclosed — деталь внутри двигателя в машине, а луч к ней идёт сквозь стенку:
// снизу закрывает поддон, сверху — головка блока. Сверху в открытый блок заглянуть можно.
func (gm *Game) enclosed(id string, dir V3) bool {
	s := gm.st
	if !s.In("block") {
		return false // на стенде двигатель вертят как хочешь
	}
	if !strings.HasPrefix(id, "piston") && id != "crankshaft" {
		return false
	}
	fromAbove := dir.Y < -0.45
	if fromAbove {
		return s.In("cyl_head") || s.In("head_gasket")
	}
	return s.In("oil_pan") // сбоку и снизу — только сквозь поддон
}

func (gm *Game) tryRemove(id string) {
	s := gm.st
	d := PartByID[id]
	if id == "block" && s.In("block") {
		gm.liftEngineOut()
		return
	}
	if isGlass(id) && s.P[id].Cond >= glassCracked {
		gm.Msg("«" + d.Name + "» целое — менять незачем")
		return
	}
	if deps := s.Dependents(id); len(deps) > 0 {
		msg := "Мешает: " + names(deps)
		for _, dd := range deps {
			if dd == "driveshaft" {
				msg += " — он под днищем: присядь (Shift) сбоку машины и открути 4 его болта"
			}
		}
		gm.Warn(msg)
		return
	}
	if n := s.AnyBoltTurned(id); n > 0 {
		msg := fmt.Sprintf("Сначала открути болты «%s» (ещё %d)", d.Name, n)
		if id == "driveshaft" {
			msg += " — присядь (Shift) сбоку: по 2 болта на каждом конце"
		}
		gm.Warn(msg)
		return
	}
	s.Remove(id)
	gm.addDirt(0.5)
	gm.held = id
	gm.snd.Click(2)
	if id == "block" {
		gm.Msg("Двигатель поднят из машины тельфером")
	} else {
		gm.Msg("Снято: «" + d.Name + "»")
	}
}

// dropHeld — положить предмет туда, куда смотришь (на пол или полку).
func (gm *Game) dropHeld(silent bool) {
	if gm.held == "block" {
		gm.held = ""
		if !silent {
			gm.Msg("Двигатель возвращён на стенд")
		}
		return
	}
	id := gm.held
	sz := itemSize(id)
	o, d := gm.camRay()
	best := 1e9
	var pos V3
	for _, b := range gm.world.Boxes {
		if !b.Surface {
			continue
		}
		top := Box{V3{b.Min.X, b.Max.Y - 0.01, b.Min.Z}, b.Max, b.Col, false, false}
		if t, ok := rayBox(o, d, top.Center(), top.Half()); ok && t < 2.6 && t < best {
			best = t
			p := o.Add(d.Mul(t))
			pos = V3{p.X, b.Max.Y + sz.Y/2, p.Z}
		}
	}
	if d.Y < -0.05 {
		t := -o.Y / d.Y
		if t < 2.6 && t < best {
			best = t
			p := o.Add(d.Mul(t))
			pos = V3{p.X, sz.Y / 2, p.Z}
		}
	}
	if best > 1e8 {
		pos = V3{gm.px + math.Sin(gm.yaw)*0.9, sz.Y / 2, gm.pz - math.Cos(gm.yaw)*0.9}
	}
	// в багажник машины (крышка открыта) или в кузов пикапа
	if lp, ok := gm.trunkDrop(o, d, sz, best); ok {
		gm.st.Items[id] = &Item{P: lp, Yaw: -gm.yaw - gm.car.Pose().A, Car: true}
		gm.held = ""
		if !silent {
			gm.snd.Click(4)
			gm.Msg("«" + itemName(id) + "» в багажнике — поедет вместе с машиной")
		}
		return
	}
	gm.st.Items[id] = &Item{P: pos, Yaw: -gm.yaw}
	gm.held = ""
	if !silent {
		gm.snd.Click(2)
	}
}

func (gm *Game) pour(dt float64, t Target, first bool) {
	s := gm.st
	on := func(id string) bool { return t.Kind == TPart && t.ID == id }
	glug := func() {
		gm.repeat++
		if gm.repeat%10 == 0 {
			gm.snd.Click(5)
		}
	}
	switch gm.held {
	case "can_oil":
		if !on("rocker_cover") {
			if first {
				gm.Warn("Масло заливается в горловину клапанной крышки")
			}
			return
		}
		if !s.In("oil_pan") {
			gm.Bad("Масло льётся на пол — нет поддона!")
			return
		}
		if s.Oil >= OilCap {
			gm.Msg("Масла полно (щуп показывает максимум)")
			return
		}
		s.Oil += 0.6 * dt
		glug()
	case "can_coolant":
		if !on("radiator") {
			if first {
				gm.Warn("Антифриз заливается в радиатор")
			}
			return
		}
		if s.Coolant >= CoolantCap {
			gm.Msg("Радиатор полный")
			return
		}
		s.Coolant += 0.8 * dt
		glug()
	case "can_brake":
		if !on("master_cyl") {
			if first {
				gm.Warn("Тормозная жидкость заливается в бачок ГТЦ")
			}
			return
		}
		if s.Brake >= BrakeCap {
			gm.Msg("Бачок ГТЦ полный")
			return
		}
		s.Brake += 0.08 * dt
		glug()
	case "can_fuel":
		if !on("fuel_tank") {
			if first {
				gm.Warn("Бензин заливается в бензобак")
			}
			return
		}
		if s.Canister <= 0 {
			gm.Warn("Канистра пустая — наполни её на заправке")
			return
		}
		if s.Fuel >= FuelCap {
			gm.Msg("Бак полный")
			return
		}
		v := math.Min(1.5*dt, s.Canister)
		s.Canister -= v
		s.Fuel += v
		glug()
	}
}

// updateCar — управление машиной. Возвращает, держат ли стартер.
func (gm *Game) updateCar(dt float64) bool {
	{
		st, c := gm.st, &gm.car
		c.NitroOn = false
		if rl.IsKeyDown(rl.KeyX) && st.Tight("nitro") && c.Running && c.Throttle > 0.3 {
			if st.Nitro > 0 {
				c.NitroOn = true
				st.Nitro = math.Max(0, st.Nitro-dt/8) // полного баллона хватает на 8 секунд
			} else {
				gm.once("nitroempty", true, func() {
					gm.Warn("Баллон нитро пуст — заправь в «Автозапчастях»")
				})
			}
		} else {
			gm.flags["nitroempty"] = false
		}
	}
	if gm.st.Body == "bus" && rl.IsKeyPressed(rl.KeyR) && math.Abs(gm.car.V) < 0.5 {
		gm.sleep() // перелезть назад и поспать
	}
	c := &gm.car
	s := gm.st
	w := gm.world
	if gm.shop {
		gm.updateShop()
		return false
	}
	// дверь изнутри: смотрим на неё, зажимаем ЛКМ и тянем
	if !gm.dragUpdate() {
		mdx, mdy := gm.mouseDelta()
		gm.lookYaw = clamp(gm.lookYaw+mdx*0.0028, -2.3, 2.3)
		gm.lookP = clamp(gm.lookP-mdy*0.0028, -1.0, 0.9)
	}
	gm.carTarget = ""
	if !gm.thirdPerson {
		o, d := gm.cabinRay()
		if ot, ok := gm.openAt(o, d); ok && strings.HasPrefix(ot.ID, "door") && ot.Dist < 1.3 {
			gm.carTarget = ot.ID
			if rl.IsMouseButtonPressed(rl.MouseButtonLeft) && gm.dragging == "" {
				gm.startDrag(ot.ID)
			}
		}
	}
	// сдвинуться на сиденье стрелками ←/→
	if rl.IsKeyDown(rl.KeyLeft) {
		gm.seatX = math.Max(-0.15, gm.seatX-0.4*dt)
	}
	if rl.IsKeyDown(rl.KeyRight) {
		gm.seatX = math.Min(0.15, gm.seatX+0.4*dt)
	}
	if rl.IsKeyPressed(rl.KeyC) {
		gm.thirdPerson = !gm.thirdPerson
	}
	key := func(k int32) float64 {
		if rl.IsKeyDown(k) {
			return 1
		}
		return 0
	}
	c.Throttle = approach(c.Throttle, key(rl.KeyW), 3*dt)
	c.Brake = approach(c.Brake, key(rl.KeyS), 4*dt)
	c.Steer = approach(c.Steer, key(rl.KeyD)-key(rl.KeyA), 2.5*dt)
	if rl.IsKeyDown(rl.KeyLeftShift) || rl.IsKeyDown(rl.KeyRightShift) {
		c.Clutch = approach(c.Clutch, 1, 6*dt)
	} else {
		c.Clutch = approach(c.Clutch, 0, 1.6*dt)
	}
	if rl.IsKeyPressed(rl.KeySpace) {
		c.Handbrake = !c.Handbrake
	}
	if rl.IsKeyPressed(rl.KeyI) {
		c.Ignition = !c.Ignition
		if !c.Ignition && c.Running {
			c.Running = false
			gm.Msg("Двигатель заглушен")
		}
	}
	if rl.IsKeyPressed(rl.KeyV) {
		c.Choke = !c.Choke
	}
	shift := 0
	if rl.IsKeyPressed(rl.KeyUp) {
		shift = 1
	}
	if rl.IsKeyPressed(rl.KeyDown) {
		shift = -1
	}
	if shift != 0 {
		ng := c.Gear + shift
		switch {
		case ng < 0 || ng >= len(gearRatios):
		case !s.In("gearbox"):
			gm.Warn("Нет коробки передач")
		case c.Clutch < 0.8 && c.RPM > 50:
			gm.Bad("ХРРРУСТ! Выжми сцепление (Shift) перед переключением")
			gm.snd.Click(6)
		case ng == 0 && c.V > 1:
			gm.Bad("Скрежет! Заднюю включают только на месте")
			gm.snd.Click(6)
		default:
			c.Gear = ng
		}
	}
	crank := rl.IsKeyDown(rl.KeyN)
	if rl.IsKeyPressed(rl.KeyN) {
		if !c.Ignition {
			gm.Warn("Сначала включи зажигание (I)")
		} else if ok, why := gm.canCrank(); !ok && !c.Running {
			gm.Warn(why)
		}
	}

	// подсказки, почему не едем
	gm.driveHintT -= dt
	if c.Running && c.Throttle > 0.8 && math.Abs(c.V) < 0.3 && gm.driveHintT <= 0 {
		gm.driveHintT = 6
		switch {
		case c.Gear == 1:
			gm.Msg("Ты на нейтрали (N). Зажми Shift (сцепление), нажми ↑ — первая передача, потом плавно отпусти Shift и дай газ")
		case c.Handbrake:
			gm.Msg("Машина на ручнике — сними его пробелом")
		case c.Clutch > 0.5:
			gm.Msg("Сцепление выжато — отпусти Shift, чтобы поехать")
		}
	}
	// выйти
	if rl.IsKeyPressed(rl.KeyF) && gm.wet.In && gm.world.waterBedAt(c.X, c.Z) > 0.9 {
		gm.swimOut() // в воде — через окно и вплавь к берегу
		return false
	}
	if rl.IsKeyPressed(rl.KeyF) {
		if math.Abs(c.V) > 1 {
			gm.Warn("Сначала остановись")
		} else {
			p := c.Pose().ToWorld(V3{1.4, 0, 0.2})
			gm.px, gm.pz = p.X, p.Z
			gm.world.pushCircle(&gm.px, &gm.pz, 0.3, 1.8)
			gm.yaw = c.H + gm.lookYaw
			gm.pitch = 0
			gm.inCar = false
			gm.Msg("Ты вышел из машины")
			return false
		}
	}
	// эвакуатор
	if tow := gm.towPressed(); tow && gm.wet.In {
		gm.diveTow() // из воды — только с водолазом
	} else if tow {
		if s.Money < 40 {
			gm.Warn("Эвакуатор стоит 40 марок — не хватает денег")
		} else {
			s.Money -= 40
			gm.towHome()
			gm.Msg("Эвакуатор дотащил машину до гаража (-40 марок). Потерянные детали тоже привезли.")
		}
	}
	gm.jobCD -= dt
	near := c.Pose().P.Dist2D(w.StationSpot) < 14
	if near && math.Abs(c.V) < 0.5 {
		if rl.IsKeyPressed(rl.KeyG) {
			need := (FuelCap - s.Fuel) + (CanCap - s.Canister)
			liters := math.Min(need, float64(s.Money)/2)
			if liters <= 0.05 {
				gm.Msg("Бак и канистра полные (или нет денег)")
			} else {
				fill := math.Min(liters, FuelCap-s.Fuel)
				s.Fuel += fill
				s.Canister = math.Min(CanCap, s.Canister+liters-fill)
				s.Money -= int(math.Ceil(liters * 2))
				gm.Good(fmt.Sprintf("Заправлено %.1f л (-%d марок)", liters, int(math.Ceil(liters*2))))
			}
		}
		if rl.IsKeyPressed(rl.KeyB) {
			gm.shop = true
			gm.shopSel = 0
		}
		if rl.IsKeyPressed(rl.KeyM) {
			gm.washCar()
		}
		if rl.IsKeyPressed(rl.KeyJ) {
			if gm.jobCD > 0 {
				gm.Warn("Смена ещё не началась, подожди немного")
			} else {
				gm.jobCD = 30
				s.Money += 60
				gm.Good("Отработал смену на заправке: +60 марок")
			}
		}
	}
	return crank
}

func (gm *Game) towHome() {
	gm.wet = waterState{}
	c := &gm.car
	c.Running, c.RPM = false, 0
	gm.parkInGarage()
	G := gm.world.G
	i := 0
	for _, it := range gm.st.Items {
		if !it.Car && it.P.Dist2D(G) > 14 {
			it.P = V3{G.X + 1.2 + 0.5*float64(i%5), it.P.Y, G.Z - 3.8 + 0.5*float64(i/5)}
			i++
		}
	}
	if gm.inCar {
		return
	}
	gm.px, gm.pz = G.X+1.5, G.Z-2
}

func (gm *Game) shopList() []string {
	out := []string{"food"}
	// сначала недостающие детали текущей машины, потом изношенные
	for _, d := range Parts {
		if gm.st.P[d.ID].Missing && !gm.st.In(d.ID) && !d.Optional {
			out = append(out, d.ID)
		}
	}
	for _, d := range Parts {
		if !gm.st.P[d.ID].Missing && gm.st.P[d.ID].Cond < 0.995 {
			out = append(out, d.ID)
		}
	}
	return out
}

func (gm *Game) updateShop() {
	s := gm.st
	list := gm.shopList()
	if rl.IsKeyPressed(rl.KeyB) {
		gm.shop = false
		return
	}
	if rl.IsKeyPressed(rl.KeyDown) {
		gm.shopSel++
	}
	if rl.IsKeyPressed(rl.KeyUp) {
		gm.shopSel--
	}
	if len(list) == 0 {
		return
	}
	gm.shopSel = (gm.shopSel + len(list)) % len(list)
	if rl.IsKeyPressed(rl.KeyEnter) {
		id := list[gm.shopSel]
		if id == "food" {
			if s.Money < FoodPrice {
				gm.Warn("Не хватает денег")
			} else {
				s.Money -= FoodPrice
				s.Food += FoodPortion
				gm.Good(fmt.Sprintf("Продукты куплены (-%d марок). В холодильнике порций: %d", FoodPrice, s.Food))
			}
			return
		}
		d := PartByID[id]
		ps := s.P[id]
		switch {
		case ps.Missing && s.Money < d.Price:
			gm.Warn("Не хватает денег")
		case ps.Missing:
			s.Money -= d.Price
			ps.Missing, ps.Cond = false, 1
			if id == "block" {
				gm.Good(fmt.Sprintf("Куплен блок двигателя (-%d марок). Он уже стоит на стенде в гараже.", d.Price))
			} else {
				s.Items[id] = &Item{P: gm.deliverySpot(d.S)}
				gm.Good(fmt.Sprintf("Куплено: «%s» (-%d марок). Привезут в гараж, к воротам.", d.Name, d.Price))
			}
		case s.In(id):
			gm.Warn("Старая «" + d.Name + "» стоит в машине — сначала сними её")
		case s.Money < d.Price:
			gm.Warn("Не хватает денег")
		default:
			s.Money -= d.Price
			s.P[id].Cond = 1
			if gm.held == id {
				gm.held = "" // старую из рук — в утиль (иначе в руках оставалась «вторая» деталь)
			}
			s.Items[id] = &Item{P: gm.deliverySpot(d.S)}
			gm.Good(fmt.Sprintf("Куплено: «%s» (-%d марок). Привезут в гараж, старую выбросили.", d.Name, d.Price))
		}
	}
}

// Зоны для двигателя на тельфере.
var (
	engineBayC = V3{0, 0.60, 1.30}
	engineBayH = V3{0.78, 0.45, 0.78}
	standC     = V3{0, -0.35, -0.1}
	standH     = V3{0.5, 0.65, 0.75}
)

// blockWallsHit — попадание в стенки и опоры полого блока цилиндров (как он нарисован).
func blockWallsHit(o, d V3, p Pose) (float64, bool) {
	h := blockS.Half()
	t := 0.04
	boxes := [][2]V3{
		{V3{h.X - t/2, 0, 0}, V3{t / 2, h.Y, h.Z}},
		{V3{-h.X + t/2, 0, 0}, V3{t / 2, h.Y, h.Z}},
		{V3{0, 0, h.Z - t/2}, V3{h.X, h.Y, t / 2}},
		{V3{0, 0, -h.Z + t/2}, V3{h.X, h.Y, t / 2}},
		{V3{h.X + 0.02, -0.08, 0}, V3{0.03, 0.03, 0.18}},
		{V3{-h.X - 0.02, -0.08, 0}, V3{0.03, 0.03, 0.18}},
	}
	best, hit := 1e9, false
	for _, b := range boxes {
		if tt, ok := rayPoseBox(o, d, p, blockC.Add(b[0]), b[1]); ok && tt < best {
			best, hit = tt, true
		}
	}
	return best, hit
}

// boltAt — ближайший болт под прицелом (без учёта деталей, которые его закрывают сзади).
func (gm *Game) boltAt(o, d V3) (Target, bool) {
	best := Target{Dist: reach}
	ok := false
	for _, pd := range Parts {
		if !gm.st.In(pd.ID) || pd.Bolts == 0 {
			continue
		}
		p, has := gm.partPose(pd)
		if !has {
			continue
		}
		for i, b := range boltsFor(&gm.st.CarData, pd) {
			if t, hit := rayPoseBox(o, d, p, b.P, V3{0.03, 0.03, 0.03}.Mul(boltScale(pd.ID))); hit && t < best.Dist {
				best = Target{Kind: TBolt, ID: pd.ID, Bolt: i, Dist: t}
				ok = true
			}
		}
	}
	return best, ok
}

// reqHint — понятная подсказка, что мешает установке.
func reqHint(s *State, ids []string) string {
	var parts []string
	for _, id := range ids {
		d := PartByID[id]
		if !s.In(id) && s.P[id].Missing {
			_, lying := s.Items[id]
			if !lying && id != "block" {
				parts = append(parts, "купи «"+d.Name+"» (у этой машины её нет совсем) в «Автозапчастях» и установи")
				continue
			}
		}
		if !s.In(id) {
			parts = append(parts, "установи «"+d.Name+"»")
			continue
		}
		n, tot := s.BoltsDone(id)
		parts = append(parts, fmt.Sprintf("затяни болты «%s» (%d из %d)", d.Name, n, tot))
	}
	return strings.Join(parts, ", ")
}

// standPose — двигатель на стенде с учётом поворота (стрелки ←/→).
func (gm *Game) standPose() Pose {
	p := gm.world.StandPose
	p.R = gm.st.StandRoll
	return p
}

func (gm *Game) nearStand() bool {
	sp := gm.world.StandPose.P
	return math.Hypot(gm.px-sp.X, gm.pz-sp.Z) < 3.2
}

// rotateStand — вращение двигателя на стенде стрелками, с фиксацией через каждые 90°.
func (gm *Game) rotateStand(dt float64) {
	s := gm.st
	if s.In("block") || gm.held == "block" || !gm.nearStand() {
		return
	}
	dir := 0.0
	if rl.IsKeyDown(rl.KeyLeft) {
		dir = -1
	}
	if rl.IsKeyDown(rl.KeyRight) {
		dir = 1
	}
	if dir != 0 {
		s.StandRoll += dir * math.Pi / 2 * dt // 90° в секунду
		gm.standTurning = true
	} else if gm.standTurning {
		// отпустил — доворачиваем до ближайшего шага 45°
		step := math.Pi / 4
		target := math.Round(s.StandRoll/step) * step
		s.StandRoll = approach(s.StandRoll, target, math.Pi*dt)
		if s.StandRoll == target {
			gm.standTurning = false
			s.StandRoll = math.Mod(s.StandRoll, 2*math.Pi)
		}
	}
}

// deliverySpot — место у ворот гаража, куда привозят покупки (не друг на друга).
func (gm *Game) deliverySpot(sz V3) V3 {
	G := gm.world.G
	gm.deliverN++
	i := gm.deliverN % 12
	return V3{G.X + 1.2 + 0.7*float64(i%4), sz.Y / 2, G.Z - 4.3 + 0.8*float64(i/4)}
}

// animPose — поворот передних колёс, вращение колёс и руля.
func animPose(d *PartDef, cp Pose, c *Car) Pose {
	id := d.ID
	p := cp
	front := strings.HasSuffix(id, "_fl") || strings.HasSuffix(id, "_fr")
	if front && (strings.HasPrefix(id, "wheel_") || strings.HasPrefix(id, "disc_") || strings.HasPrefix(id, "caliper_") || strings.HasPrefix(id, "knuckle_")) {
		p = p.Hinge(V3{sign(d.C.X) * 0.66, 0.29, 1.25}, -c.delta, 0)
	}
	if strings.HasPrefix(id, "wheel_") || strings.HasPrefix(id, "disc_") || strings.HasPrefix(id, "drum_") || strings.HasPrefix(id, "slick_") {
		p = p.Hinge(V3{0, 0.29, d.C.Z}, 0, c.spin)
	}
	if id == "steering_wheel" {
		curSteer = c.Steer * 2.2 // поворот рисуется внутри формы руля (после наклона колонки)
	}
	return p
}

// giveToHands — отдать предмет игроку в руки (то, что было в руках, кладётся рядом).
func (gm *Game) giveToHands(id string) {
	if gm.held != "" && gm.held != id {
		gm.dropHeld(true)
	}
	delete(gm.st.Items, id)
	gm.held = id
}

// itemPose — где лежит предмет (в мире или в багажнике машины).
func (gm *Game) itemPose(it *Item) Pose {
	if it.Car {
		return gm.car.Pose().Then(Pose{P: it.P, A: it.Yaw})
	}
	return Pose{P: it.P, A: it.Yaw}
}

// trunkFloorY — пол багажника седана (коврик над бензобаком).
const trunkFloorY = 0.645

// trunkSpace — грузовой отсек в координатах машины: центр, полуразмеры, высота пола.
func (gm *Game) trunkSpace() (V3, V3, float64, bool) {
	cd := &gm.st.CarData
	if cd.Body == "pickup" {
		if longBed(cd) {
			c := (n150Rear + n150Cab) / 2
			return V3{0, 0.82, c}, V3{0.72, 0.16, (n150Cab-n150Rear)/2 - 0.08}, 0.66, true
		}
		return V3{0, 0.82, -1.27}, V3{0.72, 0.16, 0.70}, 0.66, true
	}
	if cd.Body == "bus" {
		if cd.TrunkOpen < 0.5 {
			return V3{}, V3{}, 0, false
		}
		return V3{0, 1.2, -1.66}, V3{0.74, 0.54, 0.32}, 0.68, true // за спальным сиденьем
	}
	if cd.Body == "van" {
		if cd.TrunkOpen < 0.5 {
			return V3{}, V3{}, 0, false
		}
		return V3{0, 1.2, -1.28}, V3{0.74, 0.54, 0.72}, 0.68, true // большой грузовой отсек
	}
	if rearEngine(cd) {
		// у «Фичи» багажник спереди, под капотом, на баке
		if cd.HoodOpen < 0.5 {
			return V3{}, V3{}, 0, false
		}
		return V3{0, 0.78, 1.47}, V3{0.48, 0.07, 0.26}, ficaFrunkFloor, true
	}
	if cd.TrunkOpen < 0.5 {
		return V3{}, V3{}, 0, false // крышка закрыта
	}
	if cd.Body == "wagon" {
		return V3{0, 0.95, -1.58}, V3{0.70, 0.30, 0.40}, trunkFloorY, true // высокий багажник до крыши
	}
	if hatchBody(cd.Body) {
		return V3{0, 0.86, -1.6}, V3{0.70, 0.21, 0.38}, trunkFloorY, true // багажник хэтчбека под пятой дверью
	}
	return V3{0, 0.75, -1.58}, V3{0.70, 0.10, 0.40}, trunkFloorY, true
}

// trunkDrop — если смотрим в открытый багажник, вернуть место для предмета (координаты машины).
func (gm *Game) trunkDrop(o, d V3, sz V3, groundT float64) (V3, bool) {
	c, h, floor, ok := gm.trunkSpace()
	if !ok {
		return V3{}, false
	}
	cp := gm.car.Pose()
	t, hit := rayPoseBox(o, d, cp, c, h)
	if !hit || t > 2.8 || t > groundT+0.3 {
		return V3{}, false
	}
	l := cp.ToLocal(o.Add(d.Mul(t)))
	l.X = clamp(l.X, c.X-h.X+sz.X/2, c.X+h.X-sz.X/2)
	l.Z = clamp(l.Z, c.Z-h.Z+sz.Z/2, c.Z+h.Z-sz.Z/2)
	l.Y = floor + sz.Y/2
	// не класть друг на друга: если место занято — ставим сверху
	for _, it := range gm.st.Items {
		if it.Car && math.Abs(it.P.X-l.X) < 0.2 && math.Abs(it.P.Z-l.Z) < 0.2 {
			l.Y = math.Max(l.Y, it.P.Y+0.15)
		}
	}
	return l, true
}

// cabinRay — луч взгляда из кабины.
func (gm *Game) cabinRay() (V3, V3) {
	c := &gm.car
	eye := c.Pose().ToWorld(V3{0.36 - gm.seatX, 1.19, -0.40})
	a := c.H + gm.lookYaw
	return eye, V3{math.Sin(a) * math.Cos(gm.lookP), math.Sin(gm.lookP), -math.Cos(a) * math.Cos(gm.lookP)}
}
