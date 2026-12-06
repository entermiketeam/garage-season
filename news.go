package main

import (
	"fmt"
	"math/rand"
)

// Компьютер дома: программа, которую выбирает сама игра (и цену тоже она), новости,
// достижения, аккаунт и взятка разработчику.

type News struct {
	Day  int     `json:"day"`
	Hour float64 `json:"hour"`
	Text string  `json:"text"`
}

// addNews — свежая новость (последние 40 хранятся в сохранении).
func (gm *Game) addNews(text string) {
	s := gm.st
	s.News = append(s.News, News{s.Day, s.Hour, text})
	if len(s.News) > 40 {
		s.News = s.News[len(s.News)-40:]
	}
}

var dailyNews = []string{
	"На авторынке подорожали «Пассаты»: перекупщики везут их из Германии целыми колоннами",
	"В «Пекаре «Пончик»» новый рецепт бурека — очередь с утра до обеда",
	"Михалыч из «Гаечного ключа» открыл вторую мастерскую — у самого дома одного механика",
	"Полиция обещает строже следить за скоростью на кольцевой",
	"Синоптики: возможны паводки на Саве и Дунае, берегите машины в низинах",
	"Разработчик игры Mike228 опроверг слухи о том, что берёт взятки. Источники говорят — берёт",
	"Фермеры жалуются: старые американские пикапы ржавеют быстрее, чем их успевают купить",
	"На свалках у дорог нашли ещё несколько брошенных машин — забирай, пока не растащили",
	"Баба Нюра снова видела соседа с картошкой. Подробности — у колодца",
	"В городке появились новые мусорные баки. Жители просят не выбрасывать туда двигатели",
}

// newsTick — каждое утро свежая новость дня.
func (gm *Game) newsTick() {
	s := gm.st
	if s.NewsDay == s.Day || s.Hour < 7 {
		return
	}
	s.NewsDay = s.Day
	gm.addNews(dailyNews[(s.Day*7+3)%len(dailyNews)])
}

func (gm *Game) newsItems() []MenuItem {
	s := gm.st
	if len(s.News) == 0 {
		return []MenuItem{{"Новостей пока нет", "", nil}}
	}
	var out []MenuItem
	for i := len(s.News) - 1; i >= 0; i-- {
		n := s.News[i]
		out = append(out, MenuItem{n.Text, fmt.Sprintf("день %d · %s", n.Day, clockText(n.Hour)), nil})
	}
	return out
}

// ---------- программа на заказ ----------

type progOffer struct {
	Name  string
	Price int
}

var programs = []string{
	"бухгалтерия для пекарни «Пончик»", "сайт для авторынка", "игра про картошку для бабы Нюры",
	"учёт запчастей для «Гаечного ключа»", "расписание мусоровоза", "приложение «Где полиция»",
	"бот для заказа буреков", "карта затоплений Савы и Дуная", "робот для биржи", "антивирус для Михалыча",
	"тетрис на калькуляторе", "сервер для сетевой игры Mike228",
}

// newOffer — игра сама выбирает, какую программу сделать и сколько за неё заплатят.
func newOffer() *progOffer {
	return &progOffer{programs[rand.Intn(len(programs))], (40 + rand.Intn(460)) * 1000}
}

func (gm *Game) computerItems() []MenuItem {
	s := gm.st
	if gm.progOffer == nil {
		gm.progOffer = newOffer()
	}
	o := gm.progOffer
	progLabel := "Сделать программу: «" + o.Name + "»"
	progRight := fmt.Sprintf("+%d марок", o.Price)
	var prog func() bool = func() bool {
		if gm.jobCD2 > 0 {
			gm.Warn(fmt.Sprintf("Компьютер ещё компилирует прошлую программу... подожди %d с", int(gm.jobCD2)+1))
			return false
		}
		gm.jobCD2 = 20
		s.Money += o.Price
		gm.snd.Click(4)
		gm.achieve("program")
		gm.Good(fmt.Sprintf("Готово: «%s» — заказчик заплатил %d марок!", o.Name, o.Price))
		gm.progOffer = newOffer() // следующий заказ — снова на выбор игры
		return false
	}
	acc := "не зарегистрирован"
	if a := gm.account(); a != nil {
		acc = a.Name + " — " + a.Desc
	}
	return []MenuItem{
		{progLabel, progRight, prog},
		{fmt.Sprintf("Новости (%d)", len(s.News)), "читать", func() bool {
			gm.achieve("news")
			gm.openMenu("Новости", "Самые свежие — сверху", gm.newsItems)
			return false
		}},
		{"Достижения", "", func() bool {
			gm.openMenu("Достижения", "Получаешь — выскакивают в углу экрана", gm.achItems)
			return false
		}},
		{"Взятка разработчику Mike228", "10% денег", func() bool {
			gm.openMenu("Взятка разработчику Mike228", "Возьмёт 10% твоих денег — и машина, с которой работаешь, снова как новая", gm.bribeItems)
			return false
		}},
		{"Аккаунт: " + acc, "настройки", func() bool {
			gm.openAccountMenu()
			return false
		}},
	}
}

func (gm *Game) bribeItems() []MenuItem {
	s := gm.st
	amount := s.Money / 10
	label := fmt.Sprintf("Дать %d марок — «%s» станет целой, как с завода", amount, s.Name)
	if s.Account == devName {
		label = "Ты и есть разработчик — починить «" + s.Name + "» бесплатно"
	}
	out := []MenuItem{{label, "", func() bool { return gm.bribe() }}}
	if s.Account == devName {
		out = append(out, MenuItem{"Дать взятку самому себе — получить сколько хочешь марок", "только для Mike228", func() bool {
			gm.askSelfBribe()
			return false
		}})
	}
	if dev := gm.accounts.find(devName); dev != nil {
		out = append(out, MenuItem{"Аккаунт Mike228: " + dev.Desc, fmt.Sprintf("получил %d марок", dev.Bribes), nil})
	}
	return out
}
