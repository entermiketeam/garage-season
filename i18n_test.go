package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestEnglishHasNoRussianLeft(t *testing.T) {
	old := lang
	setLang("en")
	defer setLang(old)
	gm := builtGame(t)
	s := gm.st
	s.Money = 1e7
	var all []string
	for _, d := range Parts {
		all = append(all, d.Name, fmt.Sprintf("Куплено: «%s» (-%d марок) — у ворот гаража", d.Name, d.Price))
	}
	for _, build := range []func() []MenuItem{gm.storeItems, gm.workshopItems, gm.dragItems, gm.sellCarItems, gm.depotItems, gm.cafeItems} {
		for _, it := range build() {
			all = append(all, it.Label, it.Right)
		}
	}
	all = append(all, helpLines...)
	for _, c := range sprayColors {
		all = append(all, "Баллончик: "+c.Name)
	}
	for _, k := range bikeKinds {
		all = append(all, k.Name)
	}
	for _, x := range all {
		if out := tr(x); hasCyr(out) {
			t.Errorf("не переведено: %q → %q", x, out)
		}
	}
}

func TestMissingPrereqHint(t *testing.T) {
	gm := builtGame(t)
	s := gm.st
	s.Remove("exhaust_pipe")
	s.Remove("exhaust_mani")
	s.P["exhaust_mani"].Missing = true
	delete(s.Items, "exhaust_mani")
	h := reqHint(s, []string{"exhaust_mani"})
	old := lang
	setLang("en")
	defer setLang(old)
	if out := tr("Сначала " + h); hasCyr(out) || !strings.Contains(out, "Auto Parts") {
		t.Fatalf("подсказка про покупку не та: %q", out)
	}
}

// Фразы словаря с %d и %s: в готовом сообщении на их месте числа и имена — перевод всё равно
// находится (раньше «(%d марок)» не совпадало с «(250 марок)» и сообщение оставалось русским).
func TestFormatPhrasesTranslated(t *testing.T) {
	old := lang
	setLang("en")
	defer setLang(old)
	n := 0
	for _, p := range trPairs {
		if _, ok := trPatternOf(p[0], p[1]); !ok {
			if trVerb.MatchString(strings.ReplaceAll(p[0], "%%", "")) {
				t.Errorf("фраза с подстановками не стала образцом (разные %%d/%%s в переводе?): %q", p[0])
			}
			continue
		}
		n++
		var args []any
		for _, v := range trVerb.FindAllString(p[0], -1) {
			switch {
			case v == "%%":
			case strings.HasSuffix(v, "d"):
				args = append(args, 250)
			case strings.HasSuffix(v, "f"):
				args = append(args, 1.5)
			default:
				args = append(args, "Капот") // имя тоже переводится
			}
		}
		s := fmt.Sprintf(p[0], args...)
		if out := tr(s); hasCyr(out) || !strings.Contains(out, "250") && strings.Contains(p[0], "%d") {
			t.Errorf("не переведено: %q → %q", s, out)
		}
	}
	if n < 10 {
		t.Fatalf("образцов всего %d", n)
	}
	// в составе длинного сообщения тоже
	if out := tr("Машина и так чистая. R — водолаз с краном вытащит её и привезёт во двор (350 марок)"); hasCyr(out) || !strings.Contains(out, "(350 marks)") {
		t.Fatalf("внутри сообщения: %q", out)
	}
}
