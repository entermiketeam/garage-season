package main

import (
	"math"
	"testing"
)

func TestVanAndTowing(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.giveVan()
	gm.giveVan() // второй раз не выдаётся
	vans := 0
	vi := -1
	for i, c := range s.Owned {
		if c.Body == "van" {
			vans++
			vi = i
		}
	}
	if vans != 1 {
		t.Fatalf("фургонов во дворе: %d", vans)
	}
	van := s.Owned[vi]
	if van.Color != [3]uint8{40, 80, 170} {
		t.Fatal("фургон не синий")
	}
	if it := van.Items["rope"]; it == nil || !it.Car {
		t.Fatal("в багажнике фургона нет троса")
	}
	// главная машина называется «Усатсума»
	if s.Name != "Усатсума" {
		t.Fatalf("главная машина называется %q", s.Name)
	}
	// садимся в фургон: он становится текущим, трос остаётся в его багажнике
	gm.swapProject(vi)
	if s.Body != "van" || s.Items["rope"] == nil {
		t.Fatal("фургон не стал текущим или трос пропал")
	}
	// фургон полностью рабочий: заводится и едет
	c := &gm.car
	rd := gm.world.Road[150]
	c.X, c.Z, c.H = rd[0], rd[1], 0
	c.Ignition, c.Choke = true, true
	for i := 0; i < 600 && !c.Running; i++ {
		gm.engineTick(1.0/60, true)
		gm.physStep(1.0 / 60)
	}
	if !c.Running {
		t.Fatalf("фургон не заводится, причина: %v", func() string { _, w := gm.engineCanRun(); return w }())
	}
	// берём трос и цепляем «Усатсуму», поставив её позади фургона
	gm.held = "rope"
	delete(s.Items, "rope")
	ui := -1
	for i, o := range s.Owned {
		if o.Name == "Усатсума" {
			ui = i
		}
	}
	us := s.Owned[ui]
	back := c.Pose().ToWorld(V3{0, 0, -7.5})
	us.CarX, us.CarZ, us.CarH = back.X, back.Z, c.H
	gm.attachTow(Target{Kind: TCar, ID: "current"})
	gm.attachTow(Target{Kind: TCar, ID: "owned", Bolt: ui})
	if !us.Towed || gm.held != "" {
		t.Fatal("трос не прицепился")
	}
	// едем вперёд — «Усатсума» тянется следом на расстоянии троса
	c.Handbrake, c.Gear, c.Clutch, c.Throttle = false, 2, 0, 0.7
	for i := 0; i < 60*6; i++ {
		gm.engineTick(1.0/60, false)
		gm.physStep(1.0 / 60)
		gm.towTick(1.0 / 60)
	}
	if c.V < 2 {
		t.Fatalf("фургон с тросом не едет: %.1f м/с", c.V)
	}
	gap := gm.hitchPoint().Dist2D(towPoint(us))
	if gap > ropeLen+0.2 {
		t.Fatalf("машина отстала от фургона: %.1f м", gap)
	}
	if math.Abs(us.Pose().P.Dist2D(c.Pose().P)-(ropeLen+2.12+2.28)) > 1 {
		t.Fatalf("машина на тросе не там: %.1f м от фургона", us.Pose().P.Dist2D(c.Pose().P))
	}
	// отцепить — трос в руки
	gm.detachTow(true)
	if us.Towed || gm.held != "rope" {
		t.Fatal("трос не отцепился")
	}
}
