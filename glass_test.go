package main

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
)

// Стёкла стоят у любой машины: у новой, у трафика и у машины из старого сохранения.
func TestGlassFitsEveryCar(t *testing.T) {
	for _, cd := range []*CarData{NewCarData(), makeFullCar("van", [3]uint8{200, 200, 200})} {
		for _, id := range glassIDs {
			if ps := cd.P[id]; !ps.In || ps.Missing || ps.Cond != 1 {
				t.Fatalf("%s: стекла %s нет или оно не новое: %+v", cd.Body, id, *ps)
			}
		}
	}
	// старое сохранение: стёкол-деталей не было, лобовое треснуло от удара спереди
	old := NewCarData()
	for _, id := range glassIDs {
		delete(old.P, id)
	}
	old.Dent[0] = 0.8
	data, _ := json.Marshal(old)
	var back CarData
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back.fixup()
	for _, id := range glassIDs {
		if !back.In(id) {
			t.Fatalf("старое сохранение: %s не поставлено", id)
		}
	}
	if glassState(back.P["glass_ws"].Cond) != 1 {
		t.Fatalf("трещины на лобовом пропали при загрузке: %.2f", back.P["glass_ws"].Cond)
	}
	// у каждого кузова у каждого стекла есть место, и «наружу» смотрит наружу
	cabin := V3{0, 1.0, -0.4}
	for _, body := range []string{"sedan", "sedan4", "muscle", "pickup", "van", "bus", "hatch", "hatch5", "wagon"} {
		cd := NewCarData()
		cd.Body = body
		for _, id := range glassIDs {
			pn, ok := paneFor(cd, id)
			if !ok {
				t.Fatalf("%s: нет места для %s", body, id)
			}
			c, _, _, n, hw, hh := pn.frame()
			if hw < 0.15 || hh < 0.15 {
				t.Fatalf("%s/%s: стекло крошечное %.2f×%.2f", body, id, hw*2, hh*2)
			}
			if c.Add(n.Mul(0.3)).Sub(cabin).Len() <= c.Sub(cabin).Len() {
				t.Fatalf("%s/%s: нормаль смотрит в салон: %v", body, id, n)
			}
		}
	}
}

// От удара стекло с той стороны трескается, от сильного — бьётся; само не срастается.
func TestGlassCracksAndBreaks(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	rand.Seed(3)
	gm.crash(8.5, 0) // ~30 км/ч: достаётся только лобовому
	if c := s.P["glass_ws"].Cond; c < 0.52 || c > 0.8 {
		t.Fatalf("удар спереди на 30 км/ч: лобовое %.2f", c)
	}
	for _, id := range []string{"glass_rear", "glass_dl", "glass_dr"} {
		if s.P[id].Cond != 1 {
			t.Fatalf("слабый удар спереди задел %s: %.2f", id, s.P[id].Cond)
		}
	}
	gm.crash(10, 3) // 36 км/ч справа: правое трескается всегда, остальным достаётся меньше
	if glassState(s.P["glass_dr"].Cond) != 1 {
		t.Fatalf("удар справа: правое стекло %.2f", s.P["glass_dr"].Cond)
	}
	if c := s.P["glass_dl"].Cond; c >= 1 || c < 0.8 {
		t.Fatalf("удар справа: левому досталось %.2f", c)
	}
	for i := 0; i < 3; i++ {
		gm.crash(16, 1) // gm.inCar = false — водитель не погибнет
	}
	if glassState(s.P["glass_rear"].Cond) != 2 {
		t.Fatalf("три сильных удара сзади, а заднее не разбилось: %.2f", s.P["glass_rear"].Cond)
	}
	// ремонт кузова у Михалыча и сосед стекло не лечат
	ws := s.P["glass_ws"].Cond
	s.Money = 1000
	for _, it := range gm.workshopItems() {
		if strings.HasPrefix(it.Label, "Ремонт корпуса") && it.Action != nil {
			it.Action()
		}
	}
	gm.neighborFix()
	if s.Dent != [4]float64{} {
		t.Fatalf("кузов не выправлен: %v", s.Dent)
	}
	if s.P["glass_ws"].Cond != ws {
		t.Fatalf("трещины на лобовом пропали сами: %.2f → %.2f", ws, s.P["glass_ws"].Cond)
	}
}

// Битое стекло вынимают руками, новое покупают и вставляют; целое не вынуть.
func TestGlassReplace(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.tryRemove("glass_ws")
	if !s.In("glass_ws") || gm.held != "" {
		t.Fatal("целое лобовое вынулось одним кликом")
	}
	s.P["glass_ws"].Cond = 0.2
	gm.tryRemove("glass_ws")
	if s.In("glass_ws") || gm.held != "glass_ws" {
		t.Fatalf("битое лобовое не вынимается: в руках %q", gm.held)
	}
	s.Money = 500
	bought := false
	for _, it := range gm.storeItems() {
		if strings.HasPrefix(it.Label, "Лобовое стекло ·") && it.Action != nil {
			it.Action()
			bought = true
		}
	}
	if !bought || s.Money != 500-PartByID["glass_ws"].Price {
		t.Fatalf("стекло не купить: куплено %v, денег %d", bought, s.Money)
	}
	if gm.held != "" || s.Items["glass_ws"] == nil || s.P["glass_ws"].Cond != 1 {
		t.Fatalf("после покупки: в руках %q, у ворот %v, состояние %.2f", gm.held, s.Items["glass_ws"] != nil, s.P["glass_ws"].Cond)
	}
	// взял новое, навёл на проём — встало
	delete(s.Items, "glass_ws")
	gm.held = "glass_ws"
	aimCar(gm, V3{0.3, 1.6, 2.6}, V3{0, 1.07, 0.5})
	if gm.target.Kind != TSlot || gm.target.ID != "glass_ws" {
		t.Fatalf("проём лобового не под прицелом: %+v", gm.target)
	}
	gm.tryInstall()
	if !s.In("glass_ws") || gm.held != "" || s.P["glass_ws"].Cond != 1 {
		t.Fatal("новое лобовое не встало")
	}
}

// Прицел: стекло — тонкая пластина (руль за лобовым не загорожен); битое стекло двери
// важнее самой двери (его надо вынуть), целое — нет (дверь открывают как раньше).
func TestGlassTargeting(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	aimCar(gm, V3{0.2, 1.6, 2.6}, V3{0, 1.07, 0.5})
	if gm.target.Kind != TPart || gm.target.ID != "glass_ws" {
		t.Fatalf("спереди на лобовое: %+v", gm.target)
	}
	aimCar(gm, V3{1.6, 1.15, 0.3}, V3{0.79, 1.05, 0.2})
	gm.footTarget()
	if gm.target.Kind != TOpen || gm.target.ID != "door_l" {
		t.Fatalf("целое стекло двери — открываем дверь, а под прицелом %+v", gm.target)
	}
	s.P["glass_dl"].Cond = 0.2
	aimCar(gm, V3{1.6, 1.15, 0.3}, V3{0.79, 1.05, 0.2})
	gm.footTarget()
	if gm.target.Kind != TPart || gm.target.ID != "glass_dl" {
		t.Fatalf("битое стекло двери не под прицелом: %+v", gm.target)
	}
	// дверь открыта настежь: руль виден сбоку и не загорожен лобовым
	s.DoorL = 1
	aimCar(gm, V3{1.5, 1.3, 0.1}, V3{0.36, 0.95, 0.34})
	if gm.target.ID == "glass_ws" {
		t.Fatalf("лобовое загораживает руль: %+v", gm.target)
	}
}
