package main

import (
	"math"
	"math/rand"
	"strings"
	"testing"
)

// fishingSpot — стоишь на берегу, смотришь на воду (поплавок упадёт на глубину ≥ 0,5 м).
func fishingSpot(t *testing.T, gm *Game) V3 {
	t.Helper()
	w := gm.world
	p := deepRiverPoint(t, w)
	x, z := w.nearestDry(p.X, p.Z)
	dir := nrm(V3{p.X - x, 0, p.Z - z})
	for d := 6.0; d <= 13; d += 0.5 {
		q := V3{x + dir.X*d, waterY(), z + dir.Z*d}
		if w.waterBedAt(q.X, q.Z) >= 0.8 {
			gm.px, gm.pz = x-dir.X*0.3, z-dir.Z*0.3
			gm.swim = swimState{}
			aimCam(gm, q)
			return q
		}
	}
	t.Fatal("с берега не до чего забросить")
	return V3{}
}

func TestFishingFromShore(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Fisher")
	s := gm.st
	rand.Seed(7)
	gm.fishingSpot(t)
	gm.held = rodID

	// поймать (иногда карась срывается — пробуем несколько раз)
	caught := ""
	for try := 0; try < 10 && caught == ""; try++ {
		if !gm.castRod() {
			t.Fatal("с берега не забрасывается")
		}
		if b := gm.fish.Bob; gm.world.waterBedAt(b.X, b.Z) < 0.5 {
			t.Fatalf("поплавок упал не в воду: %+v", b)
		}
		if gm.fish.Bite > 18 {
			t.Fatalf("клюёт слишком долго: %.1f с", gm.fish.Bite)
		}
		for i := 0; i < 60*20 && gm.fish.Biting <= 0; i++ {
			gm.fishTick(1.0 / 60)
		}
		if gm.fish.Biting <= 0 {
			t.Fatal("за 20 с ни одной поклёвки")
		}
		n := len(s.Items)
		gm.rodClick() // подсечь
		if gm.fish.On {
			t.Fatal("после подсечки поплавок остался в воде")
		}
		if len(s.Items) == n+1 {
			for id := range s.Items {
				if isCarp(id) {
					caught = id
				}
			}
		}
	}
	if caught == "" {
		t.Fatal("за 10 забросов ни одного карася")
	}
	it := s.Items[caught]
	if gm.world.waterBedAt(it.P.X, it.P.Z) > 0 || math.Hypot(it.P.X-gm.px, it.P.Z-gm.pz) > 3 {
		t.Fatalf("карась упал не на берег у ног: %+v", it.P)
	}
	if _, ok := gm.account().Ach["fisher"]; !ok {
		t.Fatal("нет достижения «Рыбак»")
	}
	if itemName(caught) == caught || !isLoose(caught) {
		t.Fatalf("карась без имени или не подбирается: %q", itemName(caught))
	}
	// съесть
	gm.held = caught
	s.Hunger = 50
	gm.eatCarp()
	if s.Hunger != 30 || s.Items[caught] != nil || gm.held != "" {
		t.Fatalf("карась не съеден: голод %.0f", s.Hunger)
	}
}

func (gm *Game) fishingSpot(t *testing.T) V3 { return fishingSpot(t, gm) }

func TestFishingMissAndReel(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Fisher2")
	rand.Seed(11)
	gm.fishingSpot(t)
	gm.held = rodID
	// прозевал поклёвку
	gm.castRod()
	for i := 0; i < 60*25 && gm.fish.On; i++ {
		gm.fishTick(1.0 / 60)
	}
	if gm.fish.On {
		t.Fatal("поклёвка не прошла сама")
	}
	if last := gm.msgs[len(gm.msgs)-1].Text; !strings.Contains(last, "Сорвалось") {
		t.Fatalf("нет сообщения про объеденную наживку: %q", last)
	}
	// смотать до поклёвки
	gm.castRod()
	gm.rodClick()
	if gm.fish.On {
		t.Fatal("леска не смоталась")
	}
	// положил удочку — леска смотана
	gm.castRod()
	gm.held = ""
	gm.fishTick(0.1)
	if gm.fish.On {
		t.Fatal("удочку положил, а поплавок в воде")
	}
	// ушёл далеко — тоже
	gm.held = rodID
	p := gm.fishingSpot(t)
	gm.castRod()
	gm.px, gm.pz = p.X+40, p.Z
	gm.fishTick(0.1)
	if gm.fish.On {
		t.Fatal("ушёл на 40 м, а поплавок в воде")
	}
}

func TestFishingBlocked(t *testing.T) {
	gm := builtGame(t)
	gm.held = rodID
	// смотришь на землю
	p := gm.fishingSpot(t)
	gm.pitch = 0.4
	gm.yaw += math.Pi
	if gm.castRod() {
		t.Fatal("забросил в траву")
	}
	// вплавь и под водой — нельзя
	gm.px, gm.pz = p.X, p.Z
	sw := &gm.swim
	sw.On, sw.Depth = true, gm.world.waterBedAt(p.X, p.Z)
	sw.Off = swimEye - gm.eye
	gm.pitch = -0.3
	if gm.castRod() {
		t.Fatal("забросил вплавь")
	}
	sw.Dive = 1
	sw.Off = swimEye - sw.Dive - gm.eye
	if gm.castRod() {
		t.Fatal("забросил под водой")
	}
}

func TestFishingBitesFasterAtWreck(t *testing.T) {
	gm := wreckGame(t)
	wd := gm.st.Wreck.Woody
	if !gm.nearWreck(V3{wd.CarX + 10, 0, wd.CarZ}, 30) || gm.nearWreck(V3{wd.CarX + 60, 0, wd.CarZ}, 30) {
		t.Fatal("nearWreck считает не так")
	}
	// у машин клюёт за 2,5–7,5 с
	w := gm.world
	x, z := w.nearestDry(wd.CarX, wd.CarZ)
	if math.Hypot(x-wd.CarX, z-wd.CarZ) > 40 {
		t.Skip("берег далеко от машин")
	}
	dir := nrm(V3{wd.CarX - x, 0, wd.CarZ - z})
	for d := 6.0; d <= 13; d += 0.5 {
		q := V3{x + dir.X*d, waterY(), z + dir.Z*d}
		if w.waterBedAt(q.X, q.Z) >= 0.8 && gm.nearWreck(q, 30) {
			gm.px, gm.pz = x-dir.X*0.3, z-dir.Z*0.3
			gm.swim = swimState{}
			gm.held = rodID
			aimCam(gm, q)
			for i := 0; i < 20; i++ {
				if !gm.castRod() {
					t.Fatal("у машин не забросить")
				}
				if gm.fish.Bite < 2.5 || gm.fish.Bite > 7.5 {
					t.Fatalf("у затонувших машин клюёт за %.1f с", gm.fish.Bite)
				}
			}
			return
		}
	}
	t.Skip("у машин нет места для заброса с берега")
}

func TestAutosaveKeepsRodInHands(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.fishingSpot(t)
	gm.held = rodID
	if !gm.castRod() {
		t.Fatal("не забросил")
	}
	gm.save() // автосохранение раз в минуту
	if gm.held != rodID || gm.st.Items[rodID] != nil {
		t.Fatal("после автосохранения удочка выпала из рук")
	}
	gm.fishTick(0.1)
	if !gm.fish.On {
		t.Fatal("после автосохранения леска смоталась")
	}
	// в файле удочка лежит у ног — после загрузки она там
	st := loadState()
	if st.Items[rodID] == nil {
		t.Fatal("удочка не записана в сохранение")
	}
	if math.Hypot(st.Items[rodID].P.X-gm.px, st.Items[rodID].P.Z-gm.pz) > 3 {
		t.Fatal("удочка записана не у ног")
	}
	// двигатель на тали тоже остаётся в руках
	gm.held = "block"
	gm.save()
	if gm.held != "block" {
		t.Fatal("после сохранения двигатель упал с тали")
	}
}

func TestRodAndCarpLieOnGround(t *testing.T) {
	defer func() { rec = nil }()
	for _, c := range []struct {
		name string
		draw func()
		half float64
	}{{"удочка", func() { drawRodItem(false) }, rodSize.Y / 2}, {"карась", func() { drawCarpItem(false) }, carpSize.Y / 2}} {
		rec = &meshBuf{}
		c.draw()
		lo := 1e9
		for _, p := range rec.p {
			lo = math.Min(lo, p.Y)
		}
		// предмет стоит центром на высоте half: ничто не уходит под землю, но и не висит
		if lo < -c.half-0.004 || lo > -c.half+0.02 {
			t.Fatalf("%s: низ на %.3f м от земли", c.name, lo+c.half)
		}
	}
}
