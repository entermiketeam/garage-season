package main

import (
	"math/rand"
	"testing"
)

func TestBuyMarketCarNoCrash(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Money = 1e6
	s.Market = genMarket(gm.world, 3)
	last := len(s.Market) - 1
	tg := Target{Kind: TCar, ID: "market", Bolt: last}
	gm.useCar(tg)
	_ = carHint(gm, tg) // прицел ещё на купленной машине — не должно падать
}

func TestSleepAndClock(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	gm.clockTick(0)
	if s.Hour != 9 {
		t.Fatalf("игра начинается не в 9 утра: %.1f", s.Hour)
	}
	gm.sleep()
	if s.Hour != 9 {
		t.Fatal("днём уснул")
	}
	s.Hour = 22
	day := s.Day
	gm.sleep()
	if s.Hour != 7 || s.Day != day+1 {
		t.Fatalf("после сна %.1f ч, день %d", s.Hour, s.Day)
	}
	if daylight(13) < 0.99 || daylight(1) > nightMin+0.01 {
		t.Fatal("день/ночь не различаются")
	}
	gm.clockTick(60 * 60 * 18) // 18 игровых часов
	if s.Hour < 0 || s.Hour >= 24 {
		t.Fatal("часы вышли за сутки")
	}
}

func TestMarketRefresh(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Market = genMarket(gm.world, 3)
	before := map[*CarData]bool{}
	for _, c := range s.Market {
		before[c] = true
	}
	gm.refreshMarket(rand.New(rand.NewSource(5)))
	newCars := 0
	for _, c := range s.Market {
		if !before[c] {
			newCars++
		}
	}
	if newCars == 0 || len(s.Market) != len(gm.world.MarketSpots) {
		t.Fatalf("ассортимент не обновился: новых %d, всего %d", newCars, len(s.Market))
	}
}
