package main

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// tickAll — крутим сетевые игры, пока не выполнится условие.
func tickAll(t *testing.T, games []*Game, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, g := range games {
			g.netTick(0.02)
		}
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("сетевая игра: не дождались")
}

func lastChat(gm *Game) chatLine {
	if len(gm.chat) == 0 {
		return chatLine{}
	}
	return gm.chat[len(gm.chat)-1]
}

// Чат: гость пишет — видят хозяин и другие гости; хозяин пишет — видят все.
// Подпись ставит хозяин: чужим ником (Mike228) не подпишешься.
func TestChat(t *testing.T) {
	host := builtGame(t)
	freshAccounts(host)
	t.Cleanup(func() { os.Remove(accountsFile) })
	host.st.Account, host.st.SaveID = devName, "developer"
	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	_, port, _ := net.SplitHostPort(host.net.ln.Addr().String())
	var guests []*Game
	for _, nick := range []string{"Papa", "Vasya"} {
		g := builtGame(t)
		g.accounts = loadAccounts()
		if msg := g.registerName(nick); msg != "" {
			t.Fatal(msg)
		}
		g.netConnect("127.0.0.1:" + port)
		guests = append(guests, g)
	}
	papa, vasya := guests[0], guests[1]
	all := []*Game{host, papa, vasya}
	tickAll(t, all, func() bool {
		named := 0
		for _, p := range host.net.peers {
			if p.name != "" {
				named++
			}
		}
		return named == 2 && papa.net.gotFull && vasya.net.gotFull
	})

	// гость открывает чат и пишет (что нечем нарисовать — не печатается)
	papa.openChat()
	if !papa.chatOn {
		t.Fatal("в сетевой игре чат открывается")
	}
	papa.chatType("Привет, сынок!\x07😀")
	if papa.chatInput != "Привет, сынок!" {
		t.Fatalf("в строке чата: %q", papa.chatInput)
	}
	if !papa.sendChat(papa.chatInput) {
		t.Fatal("сообщение не отправилось")
	}
	papa.closeChat()
	tickAll(t, all, func() bool { return len(host.chat) == 1 && len(vasya.chat) == 1 })
	if l := host.chat[0]; l.Name != "Papa" || l.Text != "Привет, сынок!" || l.Mine {
		t.Fatalf("у хозяина: %+v", l)
	}
	if l := vasya.chat[0]; l.Name != "Papa" || l.Text != "Привет, сынок!" {
		t.Fatalf("у другого гостя: %+v", l)
	}
	if len(papa.chat) != 1 || !papa.chat[0].Mine {
		t.Fatal("своё сообщение — у себя, один раз")
	}

	// хозяин пишет — видят оба гостя
	if !host.sendChat("  Здарова, пап  ") {
		t.Fatal("хозяин не отправил")
	}
	tickAll(t, all, func() bool { return len(papa.chat) == 2 && len(vasya.chat) == 2 })
	if l := lastChat(papa); l.Name != devName || l.Text != "Здарова, пап" {
		t.Fatalf("у гостя от хозяина: %+v", l)
	}

	// подписаться чужим ником нельзя: подпись ставит хозяин
	vasya.net.peers[0].send(&netMsg{T: "chat", Name: devName, Text: "я разраб"})
	tickAll(t, all, func() bool { return len(host.chat) == 3 && len(papa.chat) == 3 })
	if lastChat(host).Name != "Vasya" || lastChat(papa).Name != "Vasya" {
		t.Fatalf("сообщение подписано не тем ником: %q", lastChat(papa).Name)
	}

	// длинное — обрезается, пустое — не отправляется
	papa.sendChat(strings.Repeat("а", 300))
	if n := len([]rune(lastChat(papa).Text)); n != chatMax {
		t.Fatalf("сообщение — не длиннее %d букв, а %d", chatMax, n)
	}
	if papa.sendChat("   ") || papa.sendChat("\x01\x02") {
		t.Fatal("пустое сообщение не отправляется")
	}

	// сетевая игра закончилась — переписки и строки чата больше нет
	papa.openChat()
	papa.netStop("")
	if papa.chatOn || len(papa.chat) != 0 {
		t.Fatal("после отключения чат закрыт и пуст")
	}
	papa.openChat()
	if papa.chatOn {
		t.Fatal("без сетевой игры чат не открывается")
	}
	vasya.netStop("")
}
