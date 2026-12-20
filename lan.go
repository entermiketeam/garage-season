package main

import (
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Список серверов в своей сети. Сервер, кроме TCP-порта для игры, слушает UDP на том же
// номере порта. Пока у игрока открыт экран «Серверы» (servers.go), его игра раз в секунду
// спрашивает всю сеть (широковещательно, и ещё этот же компьютер): «Гаражный сезон, кто тут?»
// Каждый сервер отвечает: как называется, чей он, какой мир, сколько гостей, на каком порту.
// Так созданный сервер сам появляется в списке у друга — адрес вводить не нужно (но можно,
// если сервер в другой сети). Замолчавший сервер через несколько секунд из списка пропадает.

const lanMagic = "garage-season-lan" // чужие пакеты на этом порту не считаются

var (
	lanPort   = netPort         // UDP-порт, на котором серверы отвечают на поиск (тесты подменяют)
	lanExpire = 4 * time.Second // столько сервер молчит — и пропадает из списка
)

// lanAd — ответ сервера на поиск.
type lanAd struct {
	G      string `json:"g"`
	Ver    int    `json:"v"`
	ID     string `json:"id"`    // сервер (ответ мог прийти разными путями — не задваиваем)
	Name   string `json:"name"`  // название сервера (его придумывает хозяин)
	Host   string `json:"host"`  // ник хозяина
	World  string `json:"world"` // мир, в котором он создал сервер
	Port   int    `json:"port"`  // TCP-порт игры
	Guests int    `json:"guests"`
}

type lanQuery struct {
	G string `json:"g"`
	Q int    `json:"q"`
}

// ---------- сервер: отвечает на поиск ----------

type lanHost struct {
	pc net.PacketConn
	mu sync.Mutex
	ad []byte // готовый ответ (его обновляет игра, а отправляет поток сети)
}

func startLanHost(port int) (*lanHost, error) {
	pc, err := net.ListenPacket("udp4", fmt.Sprintf(":%d", port))
	if err != nil {
		return nil, err
	}
	h := &lanHost{pc: pc}
	go h.serve()
	return h, nil
}

func (h *lanHost) port() int { return h.pc.LocalAddr().(*net.UDPAddr).Port }

func (h *lanHost) setAd(ad lanAd) {
	ad.G, ad.Ver = lanMagic, netVersion
	b, err := json.Marshal(ad)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.ad = b
	h.mu.Unlock()
}

func (h *lanHost) serve() {
	buf := make([]byte, 1024)
	var sec int64
	sent := 0
	for {
		k, from, err := h.pc.ReadFrom(buf)
		if err != nil {
			return // сервер остановлен
		}
		var q lanQuery
		if json.Unmarshal(buf[:k], &q) != nil || q.G != lanMagic {
			continue
		}
		if now := time.Now().Unix(); now != sec {
			sec, sent = now, 0
		}
		if sent >= 64 {
			continue // не больше 64 ответов в секунду — сеть не заваливаем
		}
		sent++
		h.mu.Lock()
		b := h.ad
		h.mu.Unlock()
		if b != nil {
			h.pc.WriteTo(b, from)
		}
	}
}

func (h *lanHost) close() { h.pc.Close() }

// lanAdvert — что сервер о себе рассказывает.
func (gm *Game) lanAdvert() lanAd {
	n := gm.net
	guests := 0
	for _, p := range n.peers {
		if p.name != "" {
			guests++
		}
	}
	port := netPort
	if ta, ok := n.ln.Addr().(*net.TCPAddr); ok {
		port = ta.Port
	}
	name := n.srvName
	if name == "" {
		name = gm.myNick()
	}
	return lanAd{ID: n.lanID, Name: shortName(name, serverNameMax), Host: shortName(gm.myNick(), 16), World: shortName(gm.myWorldName(), worldNameMax), Port: port, Guests: guests}
}

// ---------- гость: ищет серверы ----------

// lanServer — найденный сервер.
type lanServer struct {
	lanAd
	Addr  string // куда подключаться (IP:порт)
	Local bool   // на этом же компьютере
	Seen  time.Time
}

type lanBrowser struct {
	pc      net.PacketConn
	port    int
	err     error
	mu      sync.Mutex
	found   map[string]*lanServer
	started time.Time
	done    chan struct{}
}

func newLanBrowser(port int) *lanBrowser {
	b := &lanBrowser{port: port, found: map[string]*lanServer{}, started: time.Now(), done: make(chan struct{})}
	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		b.err = err
		return b
	}
	b.pc = pc
	go b.listen()
	go b.ask()
	return b
}

func (b *lanBrowser) stop() {
	close(b.done)
	if b.pc != nil {
		b.pc.Close()
	}
}

// ask — раз в секунду: «кто тут?» на всю сеть и этому же компьютеру.
func (b *lanBrowser) ask() {
	q, _ := json.Marshal(lanQuery{G: lanMagic, Q: 1})
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		for _, a := range lanTargets(b.port) {
			b.pc.WriteTo(q, a) // куда-то не дошло (нет сети) — не беда, спросим ещё раз
		}
		select {
		case <-b.done:
			return
		case <-t.C:
		}
	}
}

func (b *lanBrowser) listen() {
	buf := make([]byte, 2048)
	for {
		k, from, err := b.pc.ReadFrom(buf)
		if err != nil {
			return // поиск остановлен
		}
		var ad lanAd
		if json.Unmarshal(buf[:k], &ad) != nil || ad.G != lanMagic || ad.ID == "" || ad.Port <= 0 || ad.Port > 65535 {
			continue
		}
		ua, ok := from.(*net.UDPAddr)
		if !ok {
			continue
		}
		ad.Name = shortName(strings.TrimSpace(ad.Name), serverNameMax)
		ad.Host = shortName(strings.TrimSpace(ad.Host), 16)
		if ad.Name == "" {
			ad.Name = ad.Host
		}
		ad.World = shortName(strings.TrimSpace(ad.World), worldNameMax)
		local := ua.IP.IsLoopback()
		now := time.Now()
		b.mu.Lock()
		if s := b.found[ad.ID]; s != nil && s.Local && !local {
			s.lanAd, s.Seen = ad, now // сервер на этом же компьютере: подключаемся через 127.0.0.1 — надёжнее
		} else {
			b.found[ad.ID] = &lanServer{lanAd: ad, Addr: net.JoinHostPort(ua.IP.String(), strconv.Itoa(ad.Port)), Local: local, Seen: now}
		}
		b.mu.Unlock()
	}
}

// servers — кто отвечал последние несколько секунд (по названию).
func (b *lanBrowser) servers() []lanServer {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []lanServer
	for id, s := range b.found {
		if time.Since(s.Seen) > lanExpire {
			delete(b.found, id)
			continue
		}
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// lanTargets — куда спрашивать: этот компьютер, вся сеть и широковещательный адрес
// каждой своей сети (Wi-Fi, провод).
func lanTargets(port int) []net.Addr {
	seen := map[string]bool{}
	var out []net.Addr
	add := func(ip net.IP) {
		if k := ip.String(); !seen[k] {
			seen[k] = true
			out = append(out, &net.UDPAddr{IP: ip, Port: port})
		}
	}
	add(net.IPv4(127, 0, 0, 1))
	add(net.IPv4bcast)
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagBroadcast == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4, mask := ipn.IP.To4(), ipn.Mask
			if len(mask) == net.IPv6len {
				mask = mask[12:]
			}
			if ip4 == nil || len(mask) != net.IPv4len {
				continue
			}
			bc := make(net.IP, net.IPv4len)
			for i := range bc {
				bc[i] = ip4[i] | ^mask[i]
			}
			if !bc.Equal(ip4) {
				add(bc)
			}
		}
	}
	return out
}

// ---------- в игре ----------

// lanTick — пока открыт экран серверов (а ты не в сетевой игре), ищем серверы; список
// обновляется сам: создал друг сервер — через секунду он в списке.
func (gm *Game) lanTick(dt float64) {
	open := gm.menu == menuServers
	want := open && gm.net == nil
	if want && gm.lan == nil {
		gm.lan = newLanBrowser(lanPort)
	} else if !want {
		gm.lanStop()
	}
	if !open {
		return
	}
	gm.lanT += dt
	if gm.lanT >= 0.5 {
		gm.lanT = 0
		gm.refreshServers()
	}
}

func (gm *Game) lanStop() {
	if gm.lan != nil {
		gm.lan.stop()
		gm.lan = nil
	}
}

func guestsText(n int) string {
	if n == 0 {
		return "гостей нет"
	}
	return fmt.Sprintf("гостей: %d", n)
}
