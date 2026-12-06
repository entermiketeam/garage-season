package main

import (
	"strings"
	"testing"
)

func TestSecondAccount(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	if msg := gm.registerName("Mainer"); msg != "" {
		t.Fatal(msg)
	}
	s := gm.st
	// второй аккаунт — на то же сохранение, текущий не меняется
	if msg := gm.addAccount("  Spare  "); msg != "" {
		t.Fatalf("второй аккаунт не завёлся: %q", msg)
	}
	if s.Account != "Mainer" {
		t.Fatal("после создания второго аккаунта сменился текущий")
	}
	if mine := gm.myAccounts(); len(mine) != 2 || mine[1].Name != "Spare" || mine[1].Owner != s.SaveID {
		t.Fatalf("второй аккаунт не привязан к сохранению: %+v", mine)
	}
	for _, bad := range []string{"Sp", "Spare", "SPARE", "Mike228", "mike 228", "абвгдеёжзийклмноп"} {
		if gm.addAccount(bad) == "" {
			t.Fatalf("ник %q не должен заводиться", bad)
		}
	}
	// в меню — строчка входа во второй и он открывается
	found := false
	for _, it := range gm.accountItems() {
		if strings.Contains(it.Label, "«Spare»") && it.Action != nil {
			found = true
			it.Action()
		}
	}
	if !found || s.Account != "Spare" {
		t.Fatalf("в «Аккаунт и настройки» не переключиться на второй: %q", s.Account)
	}
	if !gm.switchAccount("Mainer") || s.Account != "Mainer" {
		t.Fatal("обратно в первый не переключиться")
	}
	if gm.switchAccount(devName) || s.Account != "Mainer" {
		t.Fatal("переключился в чужой аккаунт")
	}
	// не больше пяти
	for _, n := range []string{"Spare2", "Spare3", "Spare4"} {
		if msg := gm.addAccount(n); msg != "" {
			t.Fatal(msg)
		}
	}
	if gm.addAccount("Spare5") == "" {
		t.Fatalf("завелось больше %d аккаунтов", maxOwnAccounts)
	}
	// на диске, и с другого сохранения его не открыть
	other := builtGame(t)
	other.accounts = loadAccounts()
	sp := other.accounts.find("Spare")
	if sp == nil {
		t.Fatal("второй аккаунт не сохранился")
	}
	if msg := other.pickAccount(sp); !strings.Contains(msg, "украден") || other.switchAccount("Spare") {
		t.Fatal("чужое сохранение вошло во второй аккаунт")
	}
	if len(other.myAccounts()) != 0 {
		t.Fatal("чужие аккаунты в списке своих")
	}
}

func TestAccountDescAndLogout(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Descer")
	if gm.setAccountDesc("   ") == "" {
		t.Fatal("пустое описание прошло")
	}
	if msg := gm.setAccountDesc("  Варю «Заставу» по ночам "); msg != "" {
		t.Fatal(msg)
	}
	if loadAccounts().find("Descer").Desc != "Варю «Заставу» по ночам" {
		t.Fatal("описание не сохранилось")
	}
	// окно ввода: ошибка оставляет окно, верный ввод закрывает
	gm.openAccountMenu()
	var edit MenuItem
	for _, it := range gm.lm.Items {
		if strings.HasPrefix(it.Label, "Описание:") {
			edit = it
		}
	}
	if edit.Action == nil || edit.Action() {
		t.Fatal("нет строчки описания, или она закрыла меню")
	}
	p := gm.prompt
	if p == nil || p.Text != "Варю «Заставу» по ночам" {
		t.Fatal("окно ввода не открылось с текущим описанием")
	}
	p.Text = ""
	if gm.submitPrompt() || gm.prompt == nil || p.Err == "" {
		t.Fatal("пустое описание закрыло окно без ошибки")
	}
	p.typeText("Новое")
	if !gm.submitPrompt() || gm.prompt != nil {
		t.Fatal("окно не закрылось")
	}
	if !strings.Contains(gm.lm.Items[1].Label, "«Новое»") {
		t.Fatalf("меню не обновилось: %q", gm.lm.Items[1].Label)
	}
	// выход — к экрану входа
	gm.logout()
	if gm.st.Account != "" || gm.menu != menuRegister || gm.lm != nil {
		t.Fatal("из аккаунта не вышел")
	}
	if gm.registerName("Descer") != "" {
		t.Fatal("в свой аккаунт обратно не войти")
	}
}

func TestPromptTyping(t *testing.T) {
	d := &textPrompt{Digits: true, Max: 10}
	d.typeText("12a 3-4.5б6")
	if d.Text != "123456" {
		t.Fatalf("в сумму попали не только цифры: %q", d.Text)
	}
	d.typeText("78901234")
	if d.Text != "1234567890" {
		t.Fatalf("длина не ограничена: %q", d.Text)
	}
	n := &textPrompt{Nick: true, Max: 16}
	n.typeText("Вася_228-x!@#$%^&*() ok")
	if n.Text != "Вася_228-x ok" {
		t.Fatalf("в нике лишние символы: %q", n.Text)
	}
	f := &textPrompt{Max: 5}
	f.typeText("ёжик\tтуман")
	if f.Text != "ёжикт" || len([]rune(f.Text)) != 5 {
		t.Fatalf("ограничение по буквам, а не байтам: %q", f.Text)
	}
}

func TestSelfBribeOnlyDev(t *testing.T) {
	gm := builtGame(t)
	freshAccounts(gm)
	gm.registerName("Petya")
	s := gm.st
	s.Money = 500
	if gm.selfBribe("100000") == "" || s.Money != 500 {
		t.Fatal("обычный игрок дал взятку сам себе")
	}
	for _, it := range gm.bribeItems() {
		if strings.Contains(it.Label, "самому себе") {
			t.Fatal("обычному игроку видна взятка самому себе")
		}
	}
	// разработчик Mike228
	s.Account, s.SaveID = devName, "developer"
	dev := gm.accounts.find(devName)
	before := dev.Bribes
	has := false
	for _, it := range gm.bribeItems() {
		if strings.Contains(it.Label, "самому себе") {
			has = true
			if it.Action() {
				t.Fatal("строчка взятки закрыла меню раньше, чем введена сумма")
			}
		}
	}
	if !has || gm.prompt == nil || !gm.prompt.Digits {
		t.Fatal("у Mike228 нет взятки самому себе или окна ввода суммы")
	}
	for _, bad := range []string{"", "abc", "0", "-5", "1000000001"} {
		if gm.selfBribe(bad) == "" {
			t.Fatalf("сумма %q прошла", bad)
		}
	}
	if s.Money != 500 {
		t.Fatal("деньги поменялись от неверной суммы")
	}
	gm.prompt.typeText("250000")
	if !gm.submitPrompt() {
		t.Fatalf("взятка не прошла: %q", gm.prompt.Err)
	}
	if s.Money != 250500 || dev.Bribes != before+250000 {
		t.Fatalf("деньги не пришли: %d, взяток %d", s.Money, dev.Bribes)
	}
	if loadAccounts().find(devName).Bribes != before+250000 {
		t.Fatal("взятка не записана в аккаунт разработчика")
	}
	if gm.selfBribe("1000000000") != "" || s.Money != 1000250500 {
		t.Fatal("миллиард за раз не дали")
	}
	// в гостях по сети — нельзя
	gm.net = &Net{}
	if gm.selfBribe("5") == "" {
		t.Fatal("в гостях дал взятку себе")
	}
}
