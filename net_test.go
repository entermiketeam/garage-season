package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"testing"
	"time"
)

// tickBoth — крутим обе игры, пока не выполнится условие (или 5 секунд).
func tickBoth(t *testing.T, a, b *Game, dt float64, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.netTick(dt)
		b.netTick(dt)
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("сетевая игра: не дождались")
}

func TestMultiplayerCoopRepair(t *testing.T) {
	host := builtGame(t)
	freshAccounts(host)
	host.st.Account, host.st.SaveID = devName, "developer" // хозяин — разработчик Mike228
	G := host.world.G
	host.px, host.pz = G.X, G.Z-6
	host.st.Name = "Машина хозяина"

	guest := builtGame(t)
	guest.accounts = loadAccounts()
	if msg := guest.registerName("Friend"); msg != "" {
		t.Fatal(msg)
	}
	guest.st.Name = "Своя машина друга"
	guest.st.Money = 777

	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	port := host.net.ln.Addr().(*net.TCPAddr).Port
	guest.netConnect(fmt.Sprintf("127.0.0.1:%d", port))
	defer guest.netStop("")

	tickBoth(t, host, guest, 0.02, func() bool {
		return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1 && host.net.peers[0].name == "Friend" &&
			len(guest.net.peers) == 1 && guest.net.peers[0].name == devName
	})
	if guest.st.Name != "Машина хозяина" || guest.st.Account != "Friend" {
		t.Fatalf("гость не в мире хозяина или потерял свой аккаунт: %q / %q", guest.st.Name, guest.st.Account)
	}
	if guest.net.own == nil || guest.net.own.Name != "Своя машина друга" {
		t.Fatal("своё сохранение гостя не запомнено")
	}
	// гость рядом с хозяином — «Я увидел разраба»
	tickBoth(t, host, guest, 0.1, func() bool {
		_, ok := guest.account().Ach["sawdev"]
		return ok
	})
	if _, ok := guest.account().Ach["lan"]; !ok {
		t.Fatal("нет достижения «Вдвоём веселее»")
	}

	// гость откручивает болт, покупает баллончик, доливает масло
	hs, gs := host.st, guest.st
	m0 := hs.Money
	gs.P["air_filter"].Bolts[0] = 0
	gs.Money -= 100
	gs.Items["spray_3_777"] = &Item{P: V3{G.X + 1, 0.1, G.Z - 3}}
	gs.Oil = 1.25
	tickBoth(t, host, guest, 0.05, func() bool {
		return hs.P["air_filter"].Bolts[0] == 0 && hs.Money == m0-100 && hs.Items["spray_3_777"] != nil && hs.Oil == 1.25
	})
	// хозяин меняет — гость видит (снимок раз в секунду), свои правки гостя не откатываются
	hs.P["battery"].Cond = 0.42
	tickBoth(t, host, guest, 0.1, func() bool { return guest.st.P["battery"].Cond == 0.42 })
	if guest.st.P["air_filter"].Bolts[0] != 0 || guest.st.Oil != 1.25 {
		t.Fatal("снимок хозяина затёр правки гостя")
	}
	// в гостях сохраняется только своё
	guest.save()
	data, err := os.ReadFile(saveFile)
	if err != nil {
		t.Fatal(err)
	}
	var saved State
	json.Unmarshal(data, &saved)
	if saved.Name != "Своя машина друга" || saved.Money != 777 {
		t.Fatalf("гость сохранил чужой мир: %q, %d марок", saved.Name, saved.Money)
	}
	// гость уходит — снова в своей игре; хозяин это видит
	guest.netStop("")
	if guest.st.Name != "Своя машина друга" || guest.st.Money != 777 {
		t.Fatal("после отключения гость не вернулся в свою игру")
	}
	tickBoth(t, host, host, 0.05, func() bool { return len(host.net.peers) == 0 })
}

func TestMultiplayerBadAddress(t *testing.T) {
	gm := builtGame(t)
	gm.netConnect("127.0.0.1:1") // там никого нет
	deadline := time.Now().Add(6 * time.Second)
	for gm.net != nil && time.Now().Before(deadline) {
		gm.netTick(0.02)
		time.Sleep(10 * time.Millisecond)
	}
	if gm.net != nil {
		t.Fatal("неудачное подключение не сброшено")
	}
	if gm.st.Name == "" {
		t.Fatal("после неудачного подключения пропала своя игра")
	}
}

// Гость моет машину губкой — у хозяина она тоже чистая; у хозяина машина съехала в реку —
// гость видит её на дне.
func TestMultiplayerWashAndSunk(t *testing.T) {
	host := builtGame(t)
	freshAccounts(host)
	host.st.Account, host.st.SaveID = devName, "developer"
	G := host.world.G
	host.px, host.pz = G.X, G.Z-6
	host.st.Grime = 0.8
	guest := builtGame(t)
	guest.accounts = loadAccounts()
	if msg := guest.registerName("Friend"); msg != "" {
		t.Fatal(msg)
	}
	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	port := host.net.ln.Addr().(*net.TCPAddr).Port
	guest.netConnect(fmt.Sprintf("127.0.0.1:%d", port))
	defer guest.netStop("")
	tickBoth(t, host, guest, 0.02, func() bool {
		return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1
	})
	hs, gs := host.st, guest.st
	sf, _ := surfFor(&gs.CarData, "left")
	cells := make([]byte, sf.nx*sf.ny)
	for i := 0; i < len(cells)/2; i++ {
		cells[i] = 1
	}
	gs.Washed = map[string][]byte{"left": cells}
	tickBoth(t, host, guest, 0.05, func() bool {
		return hs.Washed != nil && len(hs.Washed["left"]) == len(cells) && hs.Washed["left"][0] == 1
	})
	gs.Grime, gs.Washed = 0, nil // домыл всё
	tickBoth(t, host, guest, 0.05, func() bool { return hs.Grime == 0 && hs.Washed == nil })
	// у хозяина машина съехала в реку
	n := len(hs.Sunk)
	cd := makeFullCar("sedan", [3]uint8{90, 30, 30})
	cd.Name = "Свежая"
	host.addSunk(&SunkCar{CD: cd, Day: 1, Seed: 77})
	tickBoth(t, host, guest, 0.05, func() bool {
		return len(guest.st.Sunk) == n+1 && guest.st.Sunk[n].CD.Name == "Свежая"
	})
}
