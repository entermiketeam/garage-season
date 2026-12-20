package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain: тесты сохраняют игру только во временную папку —
// настоящий save.json игрока они не трогают никогда.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "garage-test-")
	if err != nil {
		panic(err)
	}
	saveFile = filepath.Join(dir, "save.json")
	accountsFile = filepath.Join(dir, "accounts.json") // и аккаунты — тоже не настоящие
	worldsDir = filepath.Join(dir, "worlds")           // и миры
	oldSaveFile = filepath.Join(dir, "old", "save.json")
	// погода идёт по настоящему месяцу (climate.go) — в проверках месяц свой, не календарный:
	// сентябрь, около +18°C, как раньше было зашито в мотор (иначе проверки зависели бы от даты)
	if os.Getenv("GARAGE_MONTH") == "" {
		os.Setenv("GARAGE_MONTH", "9")
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
