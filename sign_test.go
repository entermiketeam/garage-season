package main

import (
	"strings"
	"testing"
)

// signGame — вывеска висит, во дворе ждёт клиент.
func signGame(t *testing.T) *Game {
	t.Helper()
	gm := builtGame(t)
	gm.useSign()
	if !gm.st.SignUp {
		t.Fatal("вывеска не повесилась")
	}
	gm.clientT = 0
	gm.clientTick(0.1)
	if cd, idx := gm.customerCar(); cd == nil || idx < 0 || gm.client == nil {
		t.Fatal("клиент не приехал")
	}
	return gm
}

// aimSign — стоишь во дворе у ворот и смотришь на рамку над ними.
func aimSign(gm *Game) {
	G := gm.world.G
	gm.px, gm.pz, gm.eye = G.X-1.0, G.Z-7.2, 1.68 // рост как в игре
	aimCam(gm, V3{G.X - 1.0, 3.0, G.Z - 5.8})
	gm.footTarget()
}

func lastMsg(gm *Game) string {
	if len(gm.msgs) == 0 {
		return ""
	}
	return gm.msgs[len(gm.msgs)-1].Text
}

func TestTakeDownSignNoMoreClients(t *testing.T) {
	gm := signGame(t)
	s := gm.st
	owned := len(s.Owned)
	client := gm.client.Name
	aimSign(gm)
	if gm.target.Kind != TFix || gm.target.ID != "sign" {
		t.Fatalf("вывеска не под прицелом: %+v", gm.target)
	}
	if h := jobFixtureHint(gm, "sign"); len(h) != 2 || !strings.Contains(h[1], "R — аккуратно снять") {
		t.Fatalf("нет подсказки, как снять вывеску: %q", h)
	}
	// R — аккуратно снял: вывеска в руках, клиент забрал машину и уехал
	gm.useSign()
	if s.SignUp || gm.held != signID {
		t.Fatalf("вывеска не снялась в руки: висит=%v в руках=%q", s.SignUp, gm.held)
	}
	if cd, _ := gm.customerCar(); cd != nil || len(s.Owned) != owned-1 || gm.client != nil {
		t.Fatal("клиент не уехал")
	}
	said := false
	for _, m := range gm.msgs {
		said = said || strings.HasPrefix(m.Text, client+": «Закрылись?")
	}
	if !said {
		t.Fatal("клиент уехал молча")
	}
	// час игры — новых клиентов нет
	for i := 0; i < 3600; i++ {
		gm.clientTick(1)
	}
	if cd, _ := gm.customerCar(); cd != nil {
		t.Fatal("вывески нет, а клиенты всё равно приезжают")
	}
	// с вывеской в руках рамка всё ещё под прицелом: подсказка «повесить обратно»
	aimSign(gm)
	if gm.target.Kind != TFix || gm.target.ID != "sign" {
		t.Fatalf("с вывеской в руках рамка не под прицелом: %+v", gm.target)
	}
	if h := gm.signHint(); !strings.Contains(h[1], "повесить вывеску обратно") {
		t.Fatalf("подсказка с вывеской в руках: %q", h)
	}
	// ПКМ — поставил на землю, стоит на кромке
	gm.dropHeld(false)
	it := s.Items[signID]
	if it == nil || gm.held != "" {
		t.Fatal("вывеска не поставилась")
	}
	if it.P.Y < signSize.Y/2-0.01 || it.P.Y > signSize.Y/2+0.01 {
		t.Fatalf("вывеска висит в воздухе или в земле: y=%.2f", it.P.Y)
	}
	// R по пустой рамке — вывеска сама не прилетает
	aimSign(gm)
	gm.useSign()
	if s.SignUp || s.Items[signID] == nil || !strings.Contains(lastMsg(gm), "возьми её (ЛКМ)") {
		t.Fatalf("вывеска повесилась сама, без рук: %q", lastMsg(gm))
	}
	// взял (прицел на вывеске на земле) и повесил обратно — клиенты снова едут
	aimCam(gm, it.P)
	gm.footTarget()
	if gm.target.Kind != TItem || gm.target.ID != signID {
		t.Fatalf("вывеска на земле не под прицелом: %+v", gm.target)
	}
	gm.held = signID
	delete(s.Items, signID)
	gm.useSign()
	if !s.SignUp || gm.held != "" || s.Items[signID] != nil {
		t.Fatal("вывеска не повесилась обратно")
	}
	for i := 0; i < 31 && func() bool { cd, _ := gm.customerCar(); return cd == nil }(); i++ {
		gm.clientTick(1)
	}
	if cd, _ := gm.customerCar(); cd == nil {
		t.Fatal("вывеску повесил — а клиентов нет")
	}
}

func TestTakeDownSignClientCarIsCurrent(t *testing.T) {
	gm := signGame(t)
	s := gm.st
	mine := s.Name
	_, idx := gm.customerCar()
	gm.quietSwap = true
	gm.swapProject(idx) // работаешь с машиной клиента
	gm.quietSwap = false
	if !s.Customer {
		t.Fatal("текущая — не машина клиента")
	}
	aimSign(gm)
	gm.useSign()
	if s.SignUp || s.Customer || s.Name != mine {
		t.Fatalf("не вернулся к своей машине: %q (клиентская=%v)", s.Name, s.Customer)
	}
	for _, c := range s.Owned {
		if c.Customer {
			t.Fatal("машина клиента осталась во дворе")
		}
	}
}

func TestTakeDownSignHandsBusy(t *testing.T) {
	gm := signGame(t)
	s := gm.st
	gm.held = "can_oil"
	delete(s.Items, "can_oil")
	aimSign(gm)
	gm.useSign()
	it := s.Items[signID]
	if s.SignUp || gm.held != "can_oil" || it == nil {
		t.Fatalf("с занятыми руками: висит=%v в руках=%q вывеска=%v", s.SignUp, gm.held, it != nil)
	}
	// прислонена к стене слева от ворот: не в проёме ворот и не в стене
	G := gm.world.G
	l := it.P.Sub(G)
	if l.X+signSize.X/2 > -2.6 || l.X-signSize.X/2 < -5.1 || l.Z > -5.7-signSize.Z/2 || l.Z < -6.0 {
		t.Fatalf("вывеска стоит не у стены: %+v", l)
	}
	for _, b := range gm.world.Boxes {
		if b.Solid && it.P.X > b.Min.X && it.P.X < b.Max.X && it.P.Z > b.Min.Z && it.P.Z < b.Max.Z && b.Min.Y < 0.5 {
			t.Fatalf("вывеска в стене: %+v", b)
		}
	}
	// выбросил в мусорку — R по рамке вешает новую
	gm.held = signID
	delete(s.Items, signID)
	gm.throwAway()
	if gm.held != "" || s.Items[signID] != nil {
		t.Fatal("вывеска не выбросилась")
	}
	gm.useSign()
	if !s.SignUp {
		t.Fatal("после мусорки новую вывеску не повесить")
	}
}

func TestSignTextsTranslated(t *testing.T) {
	gm := signGame(t)
	s := gm.st
	old := lang
	setLang("en")
	defer setLang(old)
	var all []string
	all = append(all, signText(s), itemName(signID))
	all = append(all, gm.signHint()...)
	gm.msgs = nil
	gm.useSign() // снял
	all = append(all, gm.signHint()...)
	gm.dropHeld(true)
	all = append(all, gm.signHint()...)
	gm.useSign() // «возьми её»
	gm.held = signID
	delete(s.Items, signID)
	all = append(all, gm.signHint()...)
	gm.useSign() // повесил
	gm.held = "can_oil"
	gm.useSign() // снял, руки заняты
	for _, m := range gm.msgs {
		all = append(all, m.Text)
	}
	all = append(all, "В гостях вывеску трогает только хозяин",
		"ЛКМ — взять · с ней в руках R по рамке над воротами — повесить обратно",
		"Вывеска в руках: R по рамке над воротами — повесить · ПКМ — поставить")
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
}
