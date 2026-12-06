package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Настройки аккаунта (пауза → «Аккаунт и настройки» или компьютер → строка «Аккаунт»):
// описание, второй аккаунт на то же сохранение, переключение между своими аккаунтами,
// выход к экрану входа, звук и язык. И взятка самому себе — только у разработчика Mike228.

// ---------- настройки аккаунта ----------

// myAccounts — аккаунты этого сохранения (можно завести второй и переключаться).
func (gm *Game) myAccounts() []*Account {
	var out []*Account
	if gm.accounts == nil || gm.st.SaveID == "" {
		return nil
	}
	for _, a := range gm.accounts.List {
		if a.Owner == gm.st.SaveID {
			out = append(out, a)
		}
	}
	return out
}

const maxOwnAccounts = 5

// addAccount — завести ещё один аккаунт на это сохранение (текущий не меняется).
// Возвращает текст ошибки ("" — готово).
func (gm *Game) addAccount(name string) string {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 3 || len([]rune(name)) > 16 {
		return "Ник — от 3 до 16 символов"
	}
	s := gm.st
	if s.SaveID == "" {
		s.SaveID = newSaveID()
	}
	if len(gm.myAccounts()) >= maxOwnAccounts {
		return fmt.Sprintf("Больше %d аккаунтов на одно сохранение не заводится", maxOwnAccounts)
	}
	if a := gm.accounts.find(name); a != nil {
		if a.Owner == s.SaveID {
			return "Этот аккаунт у тебя уже есть"
		}
		if a.Name == devName {
			return "Занято! Это аккаунт разработчика игры — Mike228. Его не украсть"
		}
		return "Занято! Ник «" + a.Name + "» уже есть у другого игрока"
	}
	if isDevName(name) {
		return "Занято! Это аккаунт разработчика игры — Mike228. Его не украсть"
	}
	gm.accounts.List = append(gm.accounts.List, &Account{Name: name, Desc: "Механик-любитель", Owner: s.SaveID, Created: time.Now().Format("2006-01-02")})
	gm.accounts.save()
	return ""
}

// switchAccount — войти в другой свой аккаунт.
func (gm *Game) switchAccount(name string) bool {
	for _, a := range gm.myAccounts() {
		if a.Name == name {
			gm.st.Account = a.Name
			gm.flushPendingAch()
			gm.snd.Click(4)
			gm.Good("Ты вошёл как «" + a.Name + "»")
			return true
		}
	}
	return false
}

// setAccountDesc — новое описание аккаунта.
func (gm *Game) setAccountDesc(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "Описание не может быть пустым"
	}
	acc := gm.account()
	if acc == nil {
		return "Сначала войди в аккаунт"
	}
	acc.Desc = text
	gm.accounts.save()
	gm.Good("Описание аккаунта обновлено")
	return ""
}

// logout — выйти из аккаунта: экран входа (свои аккаунты в списке открываются кликом).
func (gm *Game) logout() {
	gm.st.Account = ""
	gm.lm = nil
	gm.regInput, gm.regMsg = "", ""
	gm.menu = menuRegister
}

// accountItems — меню «Аккаунт и настройки».
func (gm *Game) accountItems() []MenuItem {
	s := gm.st
	acc := gm.account()
	var out []MenuItem
	if acc == nil {
		out = append(out, MenuItem{"Ты не вошёл в аккаунт", "войти", func() bool {
			gm.logout()
			return true
		}})
	} else {
		got := len(acc.Ach)
		head := fmt.Sprintf("Ты вошёл как «%s» · создан %s · достижений %d из %d", acc.Name, acc.Created, got, len(achievements))
		if acc.Name == devName {
			head += " · разработчик"
		}
		out = append(out, MenuItem{head, "", nil})
		out = append(out, MenuItem{"Описание: «" + acc.Desc + "»", "изменить", func() bool {
			gm.askText(&textPrompt{Title: "Описание аккаунта", Hint: "Его видно в списке аккаунтов и на компьютере", Text: acc.Desc, Max: 60, OK: gm.setAccountDesc})
			return false
		}})
	}
	for _, a := range gm.myAccounts() {
		if acc != nil && a.Name == acc.Name {
			continue
		}
		name := a.Name
		out = append(out, MenuItem{"Войти как «" + name + "» (твой аккаунт)", "переключиться", func() bool {
			gm.switchAccount(name)
			return false
		}})
	}
	out = append(out, MenuItem{"Завести второй аккаунт — на всякий случай", "новый ник", func() bool {
		gm.askText(&textPrompt{Title: "Второй аккаунт", Hint: "Придумай ник (3–16 символов). Ты останешься в текущем — переключиться можно здесь же", Nick: true, Max: 16, OK: func(n string) string {
			if msg := gm.addAccount(n); msg != "" {
				return msg
			}
			gm.snd.Click(4)
			gm.Good("Аккаунт «" + strings.TrimSpace(n) + "» готов. Переключиться — в «Аккаунт и настройки»")
			return ""
		}})
		return false
	}})
	out = append(out, MenuItem{gm.volumeButton(), "", func() bool {
		v := s.Volume - 25
		if v < 0 {
			v = 100
		}
		s.Volume = v
		gm.applyVolume()
		return false
	}})
	out = append(out, MenuItem{langButton(), "", func() bool {
		if lang == "ru" {
			s.Lang = "en"
		} else {
			s.Lang = "ru"
		}
		setLang(s.Lang)
		rl.SetWindowTitle(tr("Гаражный сезон"))
		return false
	}})
	if acc != nil {
		out = append(out, MenuItem{"Выйти из аккаунта", "к экрану входа", func() bool {
			gm.logout()
			return true
		}})
	}
	return out
}

func (gm *Game) openAccountMenu() {
	gm.openMenu("Аккаунт и настройки", "Описание, второй аккаунт, звук и язык", gm.accountItems)
}

// ---------- взятка самому себе (только разработчик) ----------

const selfBribeMax = 1_000_000_000

// selfBribe — Mike228 даёт взятку сам себе и получает сколько захочет. Другим недоступно.
func (gm *Game) selfBribe(text string) string {
	s := gm.st
	if s.Account != devName {
		return "Это только для разработчика Mike228"
	}
	if gm.netGuest() {
		return "В гостях чужие деньги не трогаем"
	}
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n <= 0 {
		return "Напиши сумму цифрами, например 50000"
	}
	if n > selfBribeMax {
		return fmt.Sprintf("За один раз — не больше %d марок (можно повторить)", selfBribeMax)
	}
	if s.Money > math.MaxInt64/4 {
		return "Денег и так больше, чем влезает в кошелёк"
	}
	s.Money += n
	if dev := gm.accounts.find(devName); dev != nil {
		dev.Bribes += n
		gm.accounts.save()
	}
	gm.snd.Click(4)
	gm.Good(fmt.Sprintf("Mike228 дал взятку самому себе: +%d марок. Теперь у тебя %d", n, s.Money))
	return ""
}

func (gm *Game) askSelfBribe() {
	gm.askText(&textPrompt{Title: "Взятка самому себе", Hint: "Сколько марок хочешь? Только для разработчика Mike228", Digits: true, Max: 10, OK: gm.selfBribe})
}
