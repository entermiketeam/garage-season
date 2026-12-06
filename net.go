package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"math"
	"net"
	"sort"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Сетевая игра «с другом» (по локальной сети или через открытый порт на роутере).
// Хозяин сервера (пауза → «Сетевая игра» → «Создать сервер») играет как обычно: его мир,
// его машина и его сохранение. Друг подключается по адресу хозяина и приходит в этот мир
// пешком: видит хозяина и его машину, может вместе с ним ставить и снимать детали,
// крутить болты, заливать жидкости, носить вещи, покупать запчасти и работать у тисков —
// всё это сразу появляется у хозяина. Своё сохранение гостя при этом не трогается:
// после отключения он возвращается в свою игру. Над головами — ники из аккаунтов.

const (
	netPort    = 28228
	netVersion = 1
)

type netPose struct {
	X, Y, Z, Yaw, Pitch float64
	Walk                float64 `json:",omitempty"`
	InCar               bool    `json:",omitempty"`
	CX, CY, CZ, CH      float64 `json:",omitempty"` // машина хозяина
	CP, CR, Steer, RPM  float64 `json:",omitempty"` // наклон, подъём передка, руль, обороты
	Running             bool    `json:",omitempty"`
	Held, Hand          string  `json:",omitempty"`
	Swim                float64 `json:",omitempty"` // в воде: насколько ниже обычного (по грудь, вплавь)
	Disc                int     `json:",omitempty"`
}

// netCur — текущая машина хозяина и то, что видно всем (раз в секунду).
type netCur struct {
	Car   *CarData        `json:"car"`
	Money int             `json:"money"`
	Hour  float64         `json:"hour"`
	Day   int             `json:"day"`
	Wx    int             `json:"wx"`
	WxK   float64         `json:"wx_k,omitempty"`  // сила снегопада или дождя
	Month int             `json:"month,omitempty"` // месяц хозяина: по нему у гостя температура
	Flood float64         `json:"flood"`
	Snow  float64         `json:"snow"`
	Doors map[string]bool `json:"doors,omitempty"`
}

// netEdit — что гость поменял у себя (хозяин применяет к своему миру).
type netEdit struct {
	Parts map[string]*PartState `json:"parts,omitempty"`
	Items map[string]*Item      `json:"items,omitempty"` // nil — вещь забрали
	Money int                   `json:"money,omitempty"` // разница
	F     map[string]float64    `json:"f,omitempty"`     // жидкости, настройки, двери
	Vise  *string               `json:"vise,omitempty"`
	Zones map[string]*BodyZone  `json:"zones,omitempty"` // зачистка кузова; nil — сторону покрасили или начали заново
	Wash  map[string][]byte     `json:"wash,omitempty"`  // помыто губкой (sponge.go); nil — сторона снова грязная
}

type netMsg struct {
	T    string   `json:"t"` // hello, pose, full, cur, edit
	Name string   `json:"name,omitempty"`
	Ver  int      `json:"ver,omitempty"`
	ID   int      `json:"id,omitempty"`
	Pose *netPose `json:"pose,omitempty"`
	Data []byte   `json:"data,omitempty"` // сжатый JSON (full — весь мир, cur — netCur)
	Edit *netEdit `json:"edit,omitempty"`
}

type peer struct {
	conn   net.Conn
	out    chan []byte
	name   string
	id     int
	pose   netPose
	prev   netPose // для плавности
	poseT  float64
	walk   float64
	alive  bool
	sawDev bool
}

type netIn struct {
	p   *peer
	m   *netMsg
	err error
}

type Net struct {
	host     bool
	ln       net.Listener
	peers    []*peer
	in       chan netIn
	done     chan struct{} // закрывается при выходе из сетевой игры — потоки сети завершаются
	addr     string
	poseT    float64
	curT     float64
	editT    float64
	lastName string
	lastOwn  int
	lastSunk int64 // подпись машин на дне (sunkSig): съехала в реку или подняли — гостю весь мир заново
	nextID   int
	// гость
	own       *State               // своё сохранение (вернётся после отключения)
	base      *CarData             // последнее, что прислал хозяин (для поиска своих правок)
	baseMoney int                  // деньги по последнему снимку
	pending   map[string]time.Time // что гость поменял сам недавно — снимок хозяина это не затирает
	gotFull   bool
	status    string
}

func (gm *Game) netGuest() bool { return gm.net != nil && !gm.net.host }
func (gm *Game) netHost() bool  { return gm.net != nil && gm.net.host }

func (gm *Game) myNick() string {
	if gm.net != nil && !gm.net.host && gm.net.own != nil && gm.net.own.Account != "" {
		return gm.net.own.Account
	}
	if gm.st.Account != "" {
		return gm.st.Account
	}
	return "Игрок"
}

// ---------- соединение ----------

func (n *Net) startPeer(c net.Conn) *peer {
	p := &peer{conn: c, out: make(chan []byte, 256), alive: true}
	go func() { // писатель
		for b := range p.out {
			c.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := c.Write(b); err != nil {
				c.Close()
				for range p.out {
				}
				return
			}
		}
	}()
	go func() { // читатель
		r := bufio.NewReaderSize(c, 1<<16)
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 {
				var m netMsg
				if json.Unmarshal(line, &m) == nil && !n.post(netIn{p: p, m: &m}) {
					return
				}
			}
			if err != nil {
				n.post(netIn{p: p, err: err})
				return
			}
		}
	}()
	return p
}

// post — передать событие в игру (false — сетевая игра уже закончилась).
func (n *Net) post(ev netIn) bool {
	select {
	case n.in <- ev:
		return true
	case <-n.done:
		return false
	}
}

func (p *peer) send(m *netMsg) {
	if !p.alive {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	b = append(b, '\n')
	select {
	case p.out <- b:
	default: // канал забит — позу пропускаем, остальное придёт со следующим снимком
	}
}

func (p *peer) close() {
	if p.alive {
		p.alive = false
		p.conn.Close()
		close(p.out)
	}
}

// netStartHost — создать сервер.
func (gm *Game) netStartHost(port int) error {
	if gm.net != nil {
		return fmt.Errorf("уже в сетевой игре")
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	n := &Net{host: true, ln: ln, in: make(chan netIn, 1024), done: make(chan struct{}), addr: ln.Addr().String()}
	gm.net = n
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p := n.startPeer(c)
			if !n.post(netIn{p: p, m: &netMsg{T: "join"}}) {
				c.Close()
				return
			}
		}
	}()
	return nil
}

// netConnect — подключиться к другу (адрес: «192.168.1.5» или «host:порт»).
func (gm *Game) netConnect(addr string) {
	if gm.net != nil {
		gm.Warn("Ты уже в сетевой игре")
		return
	}
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return
	}
	if !strings.Contains(addr, ":") {
		addr = fmt.Sprintf("%s:%d", addr, netPort)
	}
	n := &Net{in: make(chan netIn, 1024), done: make(chan struct{}), addr: addr, pending: map[string]time.Time{}, status: "подключаюсь к " + addr + "…"}
	gm.net = n
	go func() {
		c, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			n.post(netIn{err: err})
			return
		}
		p := n.startPeer(c)
		if !n.post(netIn{p: p, m: &netMsg{T: "join"}}) {
			c.Close()
		}
	}()
	gm.Msg("Подключаюсь к " + addr + "…")
}

// netStop — выйти из сетевой игры (гость возвращается в свою игру).
func (gm *Game) netStop(why string) {
	n := gm.net
	if n == nil {
		return
	}
	for _, p := range n.peers {
		p.close()
	}
	if n.ln != nil {
		n.ln.Close()
	}
	close(n.done)
	gm.net = nil
	if !n.host && n.own != nil {
		gm.held = ""
		gm.st = n.own
		c := &gm.car
		c.X, c.Z, c.H, c.V, c.RPM = gm.st.CarX, gm.st.CarZ, gm.st.CarH, 0, 0
		c.resetVertical()
		c.Running = false
		gm.px, gm.pz = gm.st.PX, gm.st.PZ
	}
	if why != "" {
		gm.Warn(why)
	}
}

// ---------- снимки ----------

func packJSON(v any) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	json.NewEncoder(zw).Encode(v)
	zw.Close()
	return buf.Bytes()
}

func unpackJSON(data []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(zr, 64<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// copyCar — глубокая копия машины (через JSON).
func copyCar(c *CarData) *CarData {
	b, _ := json.Marshal(c)
	var out CarData
	json.Unmarshal(b, &out)
	return &out
}

func (gm *Game) netCurMsg() *netMsg {
	s := gm.st
	s.CarX, s.CarZ, s.CarH = gm.car.X, gm.car.Z, gm.car.H
	cur := &netCur{Car: &s.CarData, Money: s.Money, Hour: s.Hour, Day: s.Day, Wx: s.Wx, WxK: s.WxK, Month: s.Month, Flood: s.Flood, Snow: s.Snow, Doors: s.DoorsClosed}
	return &netMsg{T: "cur", Data: packJSON(cur)}
}

func (gm *Game) netFullMsg() *netMsg {
	s := gm.st
	s.CarX, s.CarZ, s.CarH = gm.car.X, gm.car.Z, gm.car.H
	return &netMsg{T: "full", Data: packJSON(s)}
}

func (gm *Game) myPose() *netPose {
	c := &gm.car
	p := &netPose{X: gm.px, Y: gm.py, Z: gm.pz, Yaw: gm.yaw, Pitch: gm.pitch, Walk: gm.stepT,
		InCar: gm.inCar, CX: c.X, CY: c.Y, CZ: c.Z, CH: c.H, CP: c.Pitch, CR: c.Wheelie, Steer: c.Steer, RPM: c.RPM, Running: c.Running,
		Held: gm.held, Hand: gm.st.Hand, Disc: gm.st.Disc, Swim: gm.swim.Off}
	return p
}

// ---------- каждый кадр ----------

func (gm *Game) netTick(dt float64) {
	n := gm.net
	if n == nil {
		return
	}
	for {
		select {
		case ev := <-n.in:
			gm.netHandle(ev)
			if gm.net == nil {
				return
			}
			continue
		default:
		}
		break
	}
	for _, p := range n.peers {
		p.poseT += dt
		if d := math.Hypot(p.pose.X-p.prev.X, p.pose.Z-p.prev.Z); d > 0.001 {
			p.walk += d * 3.2
		}
		// «Я увидел разраба»: рядом игрок с ником разработчика
		if !p.sawDev && isDevName(p.name) && !isDevName(gm.myNick()) && math.Hypot(p.pose.X-gm.px, p.pose.Z-gm.pz) < 40 {
			p.sawDev = true
			gm.achieve("sawdev")
		}
	}
	n.poseT += dt
	if n.poseT >= 1.0/15 && len(n.peers) > 0 {
		n.poseT = 0
		m := &netMsg{T: "pose", Pose: gm.myPose()}
		for _, p := range n.peers {
			p.send(m)
		}
	}
	if n.host {
		n.curT += dt
		s := gm.st
		if len(n.peers) > 0 && (s.Name != n.lastName || len(s.Owned) != n.lastOwn || sunkSig(s) != n.lastSunk) {
			// поменялась текущая машина, автопарк или машины на дне — всем весь мир заново
			n.lastName, n.lastOwn, n.lastSunk = s.Name, len(s.Owned), sunkSig(s)
			full := gm.netFullMsg()
			for _, p := range n.peers {
				p.send(full)
			}
			n.curT = 0
		}
		if n.curT >= 1 && len(n.peers) > 0 {
			n.curT = 0
			cur := gm.netCurMsg()
			for _, p := range n.peers {
				p.send(cur)
			}
		}
		return
	}
	// гость: свои правки — хозяину
	n.editT += dt
	if n.editT >= 0.25 && n.gotFull && len(n.peers) > 0 {
		n.editT = 0
		if e := gm.netDiff(); e != nil {
			n.peers[0].send(&netMsg{T: "edit", Edit: e})
		}
	}
}

func (gm *Game) netHandle(ev netIn) {
	n := gm.net
	if ev.err != nil {
		if ev.p == nil { // не удалось подключиться
			gm.netStop("Не удалось подключиться к " + n.addr + ": проверь адрес и что у друга создан сервер")
			return
		}
		ev.p.close()
		for i, p := range n.peers {
			if p == ev.p {
				n.peers = append(n.peers[:i], n.peers[i+1:]...)
				break
			}
		}
		if n.host {
			if ev.p.name != "" {
				gm.Msg("«" + ev.p.name + "» отключился")
			}
		} else {
			gm.netStop("Связь с сервером потеряна — ты снова в своей игре")
		}
		return
	}
	p, m := ev.p, ev.m
	switch m.T {
	case "join":
		n.peers = append(n.peers, p)
		n.nextID++
		p.id = n.nextID
		p.send(&netMsg{T: "hello", Name: gm.myNick(), Ver: netVersion, ID: p.id})
		if n.host {
			p.send(gm.netFullMsg())
			n.lastName, n.lastOwn, n.lastSunk = gm.st.Name, len(gm.st.Owned), sunkSig(gm.st)
		}
	case "hello":
		if m.Ver != netVersion {
			p.close()
			gm.Warn("У друга другая версия игры — обновитесь оба")
			return
		}
		p.name = m.Name
		gm.achieve("lan")
		if n.host {
			gm.Good("К тебе подключился «" + p.name + "»! Он появится у гаража")
		} else {
			n.status = "в гостях у «" + p.name + "»"
		}
	case "pose":
		if m.Pose != nil {
			p.prev = p.pose
			p.pose = *m.Pose
			p.poseT = 0
		}
	case "full":
		if !n.host {
			var st State
			if unpackJSON(m.Data, &st) == nil {
				gm.netApplyFull(&st)
			}
		}
	case "cur":
		if !n.host && n.gotFull {
			var cur netCur
			if unpackJSON(m.Data, &cur) == nil && cur.Car != nil {
				gm.netApplyCur(&cur)
			}
		}
	case "edit":
		if n.host && m.Edit != nil {
			gm.netApplyEdit(p, m.Edit)
		}
	}
}

// netApplyFull — гость получил весь мир хозяина.
func (gm *Game) netApplyFull(st *State) {
	n := gm.net
	if n.own == nil {
		n.own = gm.st
		if gm.held != "" && gm.held != "block" {
			gm.dropHeld(true) // своё в руках — остаётся в своей игре
		}
		gm.held = ""
		gm.inCar, gm.onMoped, gm.onTruck, gm.bike = false, false, false, nil
		gm.stopBench()
		// появляемся у гаража хозяина
		G := gm.world.G
		gm.px, gm.pz = G.X+1.5, G.Z-7.5
		gm.yaw = 0
	}
	// личное — своё: аккаунт, голод, инструмент в руках (берём текущее, а не из сохранения)
	me := gm.st
	st.Account, st.SaveID = n.own.Account, n.own.SaveID
	st.Hunger, st.Bladder, st.Dirt = me.Hunger, me.Bladder, me.Dirt
	st.Hand, st.Disc = me.Hand, me.Disc
	st.Volume, st.Lang = me.Volume, me.Lang
	if st.Items == nil {
		st.Items = map[string]*Item{}
	}
	gm.st = st
	n.base = copyCar(&st.CarData)
	n.baseMoney = st.Money
	n.pending = map[string]time.Time{}
	n.gotFull = true
	gm.syncDoors()
	if !gm.netShowedHelp {
		gm.netShowedHelp = true
		gm.Good("Ты в гостях! Ходи пешком, помогай чинить: детали, болты и покупки сразу появляются у хозяина")
	}
}

// netApplyCur — гость получил текущую машину хозяина; свои свежие правки не затираются.
func (gm *Game) netApplyCur(cur *netCur) {
	n := gm.net
	s := gm.st
	now := time.Now()
	fresh := func(k string) bool { t, ok := n.pending[k]; return ok && now.Sub(t) < 2500*time.Millisecond }
	car := cur.Car
	for id, ps := range s.P {
		if fresh("p:" + id) {
			car.P[id] = ps
		}
	}
	if car.Items == nil {
		car.Items = map[string]*Item{}
	}
	for id := range n.pending {
		if !strings.HasPrefix(id, "i:") || !fresh(id) {
			continue
		}
		iid := id[2:]
		if it, ok := s.Items[iid]; ok {
			car.Items[iid] = it
		} else {
			delete(car.Items, iid)
		}
	}
	if gm.held != "" {
		delete(car.Items, gm.held) // то, что у гостя в руках, у хозяина ещё может «лежать»
	}
	for _, k := range netFloatKeys {
		if fresh("f:" + k) {
			*netFloat(car, k) = *netFloat(&s.CarData, k)
		}
	}
	if fresh("vise") {
		car.Vise, car.Fab = s.Vise, s.Fab
	}
	for id := range n.pending {
		if !strings.HasPrefix(id, "z:") || !fresh(id) {
			continue
		}
		k := id[2:]
		if z := s.Zones[k]; z != nil {
			if car.Zones == nil {
				car.Zones = map[string]*BodyZone{}
			}
			car.Zones[k] = z
		} else {
			delete(car.Zones, k)
		}
	}
	for id := range n.pending {
		if !strings.HasPrefix(id, "w:") || !fresh(id) {
			continue
		}
		k := id[2:]
		if w := s.Washed[k]; w != nil {
			if car.Washed == nil {
				car.Washed = map[string][]byte{}
			}
			car.Washed[k] = w
		} else {
			delete(car.Washed, k)
		}
	}
	s.CarData = *car
	gm.car.Running = gm.car.Running && s.In("block")
	if !fresh("money") {
		s.Money = cur.Money
	}
	s.Hour, s.Day, s.Wx, s.WxK, s.Flood, s.Snow = cur.Hour, cur.Day, cur.Wx, cur.WxK, cur.Flood, cur.Snow
	if cur.Month != 0 {
		s.Month = cur.Month
	}
	s.DoorsClosed = cur.Doors
	gm.syncDoorsSoft()
	n.base = copyCar(&s.CarData)
	n.baseMoney = s.Money
}

var netFloatKeys = []string{"oil", "coolant", "brake", "fuel", "battery", "mixture", "timing", "hood", "trunk", "doorl", "doorr", "doorrl", "doorrr", "nitro", "rust", "grime"}

func netFloat(c *CarData, k string) *float64 {
	switch k {
	case "oil":
		return &c.Oil
	case "coolant":
		return &c.Coolant
	case "brake":
		return &c.Brake
	case "fuel":
		return &c.Fuel
	case "battery":
		return &c.Battery
	case "mixture":
		return &c.Mixture
	case "timing":
		return &c.Timing
	case "hood":
		return &c.HoodOpen
	case "trunk":
		return &c.TrunkOpen
	case "doorl":
		return &c.DoorL
	case "doorr":
		return &c.DoorR
	case "doorrl":
		return &c.DoorRL
	case "doorrr":
		return &c.DoorRR
	case "rust":
		return &c.Rust
	case "grime":
		return &c.Grime
	}
	return &c.Nitro
}

func samePart(a, b *PartState) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.In != b.In || a.Missing != b.Missing || a.Bare != b.Bare || a.Fresh != b.Fresh || math.Abs(a.Cond-b.Cond) > 1e-6 || math.Abs(a.Rust-b.Rust) > 1e-6 || len(a.Bolts) != len(b.Bolts) {
		return false
	}
	for i := range a.Bolts {
		if a.Bolts[i] != b.Bolts[i] {
			return false
		}
	}
	return true
}

// netDiff — что гость поменял с последнего снимка хозяина (и запоминает это как своё).
func (gm *Game) netDiff() *netEdit {
	n := gm.net
	s := gm.st
	base := n.base
	if base == nil {
		return nil
	}
	now := time.Now()
	e := &netEdit{}
	any := false
	for id, ps := range s.P {
		if !samePart(ps, base.P[id]) {
			if e.Parts == nil {
				e.Parts = map[string]*PartState{}
			}
			cp := *ps
			cp.Bolts = append([]int(nil), ps.Bolts...)
			e.Parts[id] = &cp
			n.pending["p:"+id] = now
			any = true
		}
	}
	items := map[string]bool{}
	for id := range s.Items {
		items[id] = true
	}
	for id := range base.Items {
		items[id] = true
	}
	for id := range items {
		a, b := s.Items[id], base.Items[id]
		if (a == nil) == (b == nil) && (a == nil || *a == *b) {
			continue
		}
		if e.Items == nil {
			e.Items = map[string]*Item{}
		}
		if a != nil {
			cp := *a
			e.Items[id] = &cp
		} else {
			e.Items[id] = nil
		}
		n.pending["i:"+id] = now
		any = true
	}
	for _, k := range netFloatKeys {
		if math.Abs(*netFloat(&s.CarData, k)-*netFloat(base, k)) > 1e-4 {
			if e.F == nil {
				e.F = map[string]float64{}
			}
			e.F[k] = *netFloat(&s.CarData, k)
			n.pending["f:"+k] = now
			any = true
		}
	}
	if s.Vise != base.Vise {
		v := s.Vise
		e.Vise = &v
		n.pending["vise"] = now
		any = true
	}
	zones := map[string]bool{}
	for k := range s.Zones {
		zones[k] = true
	}
	for k := range base.Zones {
		zones[k] = true
	}
	for k := range zones {
		if sameZone(s.Zones[k], base.Zones[k]) {
			continue
		}
		if e.Zones == nil {
			e.Zones = map[string]*BodyZone{}
		}
		e.Zones[k] = nil
		if z := s.Zones[k]; z != nil {
			cp := *z
			cp.Sand = append([]byte(nil), z.Sand...)
			e.Zones[k] = &cp
		}
		n.pending["z:"+k] = now
		any = true
	}
	washed := map[string]bool{}
	for k := range s.Washed {
		washed[k] = true
	}
	for k := range base.Washed {
		washed[k] = true
	}
	for k := range washed {
		a, b := s.Washed[k], base.Washed[k]
		if (a == nil) == (b == nil) && bytes.Equal(a, b) {
			continue
		}
		if e.Wash == nil {
			e.Wash = map[string][]byte{}
		}
		e.Wash[k] = append([]byte(nil), a...)
		if a == nil {
			e.Wash[k] = nil
		}
		n.pending["w:"+k] = now
		any = true
	}
	if d := s.Money - n.baseMoney; d != 0 {
		e.Money = d
		n.pending["money"] = now
		n.baseMoney = s.Money
		any = true
	}
	if !any {
		return nil
	}
	n.base = copyCar(&s.CarData)
	return e
}

// netApplyEdit — хозяин применяет правки гостя.
func (gm *Game) netApplyEdit(p *peer, e *netEdit) {
	s := gm.st
	for id, ps := range e.Parts {
		d := PartByID[id]
		if d == nil || ps == nil || len(ps.Bolts) != d.Bolts {
			continue
		}
		old := s.P[id]
		if old != nil && !old.In && ps.In {
			gm.Msg("«" + p.name + "» поставил «" + d.Name + "»")
		}
		if gm.held == id && ps.In {
			gm.held = "" // друг поставил деталь, которую ты держал
		}
		cp := *ps
		s.P[id] = &cp
	}
	for id, it := range e.Items {
		if it == nil {
			delete(s.Items, id)
			continue
		}
		if gm.held == id {
			continue
		}
		cp := *it
		s.Items[id] = &cp
	}
	for k, v := range e.F {
		*netFloat(&s.CarData, k) = v
	}
	if e.Vise != nil {
		s.Vise = *e.Vise
		if s.Vise != "sheet" {
			s.Fab = nil
		}
	}
	for k, z := range e.Zones {
		if z == nil {
			delete(s.Zones, k)
			continue
		}
		if s.Zones == nil {
			s.Zones = map[string]*BodyZone{}
		}
		cp := *z
		s.Zones[k] = &cp
	}
	for k, w := range e.Wash {
		if w == nil {
			delete(s.Washed, k)
			continue
		}
		if s.Washed == nil {
			s.Washed = map[string][]byte{}
		}
		s.Washed[k] = append([]byte(nil), w...)
	}
	if len(s.Washed) == 0 {
		s.Washed = nil
	}
	s.Money += e.Money
}

// sameZone — сторона кузова зачищена одинаково.
func sameZone(a, b *BodyZone) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Bare == b.Bare && a.Fresh == b.Fresh && bytes.Equal(a.Sand, b.Sand)
}

// ---------- другие игроки на экране ----------

// drawNetPlayers — другие игроки: человечки (или водитель в машине хозяина).
func (gm *Game) drawNetPlayers(camP V3) {
	n := gm.net
	if n == nil {
		return
	}
	for _, p := range n.peers {
		if p.name == "" {
			continue
		}
		ps := p.pose
		if ps.InCar {
			if !n.host {
				drawDriver(gm.car.Pose(), 0) // хозяин за рулём своей машины
			}
			continue
		}
		lk := netLook(p.id)
		pose := carPose(ps.X, ps.Z, ps.Yaw)
		pose.P.Y = ps.Y + ps.Swim
		if ps.Swim < -0.3 {
			drawSwimRings(ps.X, ps.Z, 1)
		}
		phase := 0.0
		if p.poseT < 0.3 && math.Hypot(ps.X-p.prev.X, ps.Z-p.prev.Z) > 0.005 {
			phase = p.walk
		}
		drawPerson(pose, lk, phase, poseWalk)
		// в руках — деталь или инструмент
		hand := pose.ToWorld(V3{0, 1.0, 0.42})
		switch {
		case ps.Held != "" && ps.Held != "block":
			pushPose(Pose{P: hand, A: math.Pi - ps.Yaw})
			gm.drawItem(ps.Held, false)
			mPop()
		case ps.Hand == "grinder":
			toolFrame(hand, V3{math.Cos(ps.Yaw), 0, math.Sin(ps.Yaw)}, V3{0, 1, 0}, V3{math.Sin(ps.Yaw), 0, -math.Cos(ps.Yaw)}, func() { drawGrinderModel(ps.Disc, 0, 0) })
		}
	}
}

// netLook — внешность другого игрока (у каждого своя куртка).
func netLook(id int) *Look {
	lk := lookPlayer
	cols := []color.RGBA{{40, 90, 170, 255}, {170, 50, 40, 255}, {60, 130, 70, 255}, {200, 140, 40, 255}, {110, 60, 140, 255}}
	lk.Shirt = cols[id%len(cols)]
	lk.Sleeve = lk.Shirt
	return &lk
}

// drawNetNames — ники над головами (в 2D, поверх сцены).
func (gm *Game) drawNetNames() {
	n := gm.net
	if n == nil {
		return
	}
	cam := gm.camera()
	camP := V3{float64(cam.Position.X), float64(cam.Position.Y), float64(cam.Position.Z)}
	for _, p := range n.peers {
		if p.name == "" {
			continue
		}
		head := V3{p.pose.X, p.pose.Y + p.pose.Swim + 2.1, p.pose.Z}
		if p.pose.InCar {
			head = V3{p.pose.CX, p.pose.CY + 2.0, p.pose.CZ}
		}
		d := head.Sub(camP)
		fwd := V3{float64(cam.Target.X - cam.Position.X), float64(cam.Target.Y - cam.Position.Y), float64(cam.Target.Z - cam.Position.Z)}.Norm()
		if d.Dot(fwd) < 0.2 || d.Len() > 120 {
			continue
		}
		sc := rl.GetWorldToScreen(rv(head), cam)
		name := p.name
		col := color.RGBA{255, 255, 255, 255}
		if isDevName(name) {
			name += " · разработчик"
			col = color.RGBA{255, 215, 90, 255}
		}
		size := clamp(26-d.Len()*0.25, 14, 24)
		w := txtW(name, size)
		rect(float64(sc.X)-w/2-8, float64(sc.Y)-4, w+16, size+8, color.RGBA{0, 0, 0, 150})
		txtC(name, float64(sc.X), float64(sc.Y), size, col)
	}
}

// ---------- меню ----------

// localIPs — адреса этого компьютера в локальной сети (их называют другу).
func localIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() {
			out = append(out, ipn.IP.String())
		}
	}
	sort.Strings(out)
	return out
}

func (gm *Game) netItems() []MenuItem {
	n := gm.net
	var out []MenuItem
	switch {
	case n == nil:
		out = append(out,
			MenuItem{"Создать сервер — друг подключится к тебе", fmt.Sprintf("порт %d", netPort), func() bool {
				if err := gm.netStartHost(netPort); err != nil {
					gm.Warn("Сервер не запустился: " + err.Error())
					return false
				}
				gm.Good("Сервер создан! Скажи другу свой адрес (он в этом меню)")
				return false
			}},
			MenuItem{"Подключиться к другу — ввести его адрес", "", func() bool {
				gm.netInputOn, gm.netInput = true, gm.netLastAddr
				return true
			}},
		)
	case n.host:
		for _, ip := range localIPs() {
			out = append(out, MenuItem{"Твой адрес для друга: " + ip, fmt.Sprintf("порт %d", netPort), nil})
		}
		names := []string{}
		for _, p := range n.peers {
			if p.name != "" {
				names = append(names, p.name)
			}
		}
		who := "пока никого"
		if len(names) > 0 {
			who = strings.Join(names, ", ")
		}
		out = append(out, MenuItem{"Сервер работает · в гостях: " + who, "", nil})
		out = append(out, MenuItem{"Остановить сервер", "", func() bool {
			gm.netStop("")
			gm.Msg("Сервер остановлен")
			return true
		}})
	default:
		st := n.status
		if st == "" {
			st = "подключаюсь…"
		}
		out = append(out, MenuItem{"Сетевая игра: " + st, n.addr, nil})
		out = append(out, MenuItem{"Отключиться и вернуться в свою игру", "", func() bool {
			gm.netStop("")
			gm.Msg("Ты снова в своей игре")
			return true
		}})
	}
	out = append(out, MenuItem{"Друг должен быть в той же сети Wi-Fi (или открой порт 28228 на роутере)", "", nil})
	return out
}

// updateNetInput — ввод адреса друга.
func (gm *Game) updateNetInput() {
	for r := rl.GetCharPressed(); r > 0; r = rl.GetCharPressed() {
		if len(gm.netInput) < 60 && (r == '.' || r == ':' || r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			gm.netInput += string(rune(r))
		}
	}
	if rl.IsKeyPressed(rl.KeyBackspace) && len(gm.netInput) > 0 {
		gm.netInput = gm.netInput[:len(gm.netInput)-1]
	}
	if rl.IsKeyPressed(rl.KeyEscape) {
		gm.netInputOn = false
		return
	}
	if rl.IsKeyPressed(rl.KeyEnter) || rl.IsKeyPressed(rl.KeyKpEnter) {
		gm.netInputOn = false
		gm.netLastAddr = gm.netInput
		gm.paused = false
		gm.netConnect(gm.netInput)
	}
}

func (gm *Game) drawNetInput() {
	rect(0, 0, ScreenW, ScreenH, color.RGBA{10, 12, 18, 230})
	txtC("Подключиться к другу", ScreenW/2, ScreenH/2-120, 34, color.RGBA{240, 210, 120, 255})
	txtC("Введи адрес, который видит друг у себя: пауза → «Сетевая игра» (например 192.168.1.5)", ScreenW/2, ScreenH/2-70, 18, colInfo)
	x, y := ScreenW/2-260, ScreenH/2-30
	rect(x, y, 520, 54, color.RGBA{40, 44, 54, 255})
	rl.DrawRectangleLines(int32(x), int32(y), 520, 54, color.RGBA{200, 180, 100, 255})
	cursor := ""
	if int(rl.GetTime()*2)%2 == 0 {
		cursor = "|"
	}
	txt(gm.netInput+cursor, x+16, y+12, 28, color.RGBA{250, 250, 250, 255})
	txtC("Enter — подключиться · Esc — отмена", ScreenW/2, y+70, 18, color.RGBA{180, 180, 180, 255})
}

// netFollowHostCar — у гостя машина хозяина стоит и едет так, как у хозяина.
func (gm *Game) netFollowHostCar() {
	n := gm.net
	if n == nil || n.host || len(n.peers) == 0 || !n.gotFull {
		return
	}
	p := n.peers[0].pose
	c := &gm.car
	k := 0.35 // плавно догоняем присланное положение
	c.X += (p.CX - c.X) * k
	c.Z += (p.CZ - c.Z) * k
	dh := math.Remainder(p.CH-c.H, 2*math.Pi)
	c.H += dh * k
	c.Y, c.Pitch, c.Wheelie, c.Steer = p.CY, p.CP, p.CR, p.Steer
	c.V, c.RPM, c.Running = 0, p.RPM, p.Running
}
