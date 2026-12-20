package main

import (
	"math"
	"net"
	"os"
	"testing"
)

// Гость садится пассажиром в машину хозяина, едет вместе с ней и выходит у двери.
func TestGuestRidesAsPassenger(t *testing.T) {
	host := builtGame(t)
	freshAccounts(host)
	t.Cleanup(func() { os.Remove(accountsFile) })
	host.st.Account, host.st.SaveID = devName, "developer"
	if err := host.netStartHost(0); err != nil {
		t.Fatal(err)
	}
	defer host.netStop("")
	_, port, _ := net.SplitHostPort(host.net.ln.Addr().String())
	guest := builtGame(t)
	guest.accounts = loadAccounts()
	if msg := guest.registerName("Papa"); msg != "" {
		t.Fatal(msg)
	}
	guest.netConnect("127.0.0.1:" + port)
	tickBoth(t, host, guest, 0.02, func() bool {
		return guest.net != nil && guest.net.gotFull && len(host.net.peers) == 1 && host.net.peers[0].name == "Papa"
	})

	guest.px, guest.pz = guest.car.X+20, guest.car.Z
	if msg := guest.sitPassenger(); msg == "" || guest.passenger {
		t.Fatal("издалека в машину не сесть")
	}
	guest.px, guest.pz = guest.car.X+1.5, guest.car.Z
	if msg := guest.sitPassenger(); msg != "" || !guest.passenger {
		t.Fatalf("у машины хозяина гость садится пассажиром: %q", msg)
	}
	tickBoth(t, host, guest, 0.02, func() bool { return host.net.peers[0].pose.Pass })

	// хозяин поехал — пассажир вместе с машиной
	host.car.X += 30
	host.car.Z += 10
	tickBoth(t, host, guest, 0.02, func() bool {
		guest.netFollowHostCar()
		guest.passengerSeat()
		return math.Hypot(guest.px-host.car.X, guest.pz-host.car.Z) < 1.5
	})

	guest.passSpeed = 15
	if msg := guest.leavePassenger(); msg == "" || !guest.passenger {
		t.Fatal("на ходу из машины не выпрыгнешь")
	}
	guest.passSpeed = 0
	if msg := guest.leavePassenger(); msg != "" || guest.passenger {
		t.Fatalf("машина стоит — выходишь: %q", msg)
	}
	if d := math.Hypot(guest.px-guest.car.X, guest.pz-guest.car.Z); d < 0.8 || d > 3 {
		t.Fatalf("вышел у двери, а оказался в %.1f м от машины", d)
	}
	tickBoth(t, host, guest, 0.02, func() bool { return !host.net.peers[0].pose.Pass })

	guest.sitPassenger()
	guest.netStop("")
	if guest.passenger {
		t.Fatal("отключился — ты больше не пассажир")
	}
}
