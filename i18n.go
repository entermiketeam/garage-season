package main

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Язык интерфейса. Тексты в коде — русские; при выводе на экран они переводятся по словарю
// (trPairs, длинные фразы раньше коротких), так что переводятся и составные сообщения.

var lang = "en"

var (
	trSorted [][2]string
	trPats   []trPattern
	trCache  = map[string]string{}
)

// trPattern — фраза словаря с %d/%s: в готовом тексте на их месте уже числа и имена
// («(250 марок)», а не «(%d марок)»), поэтому такая фраза ищется по образцу.
type trPattern struct {
	re  *regexp.Regexp
	out string // перевод: $1, $2… — подставленные числа и имена
}

var trVerb = regexp.MustCompile(`%(%|[-+ #0]*\d*(?:\.\d+)?[dsvfgq])`)

// trPatternOf — образец для пары (ru, en) с одинаковыми %d/%s в одном порядке.
func trPatternOf(ru, en string) (trPattern, bool) {
	var b strings.Builder
	n, last := 0, 0
	ms := trVerb.FindAllStringIndex(ru, -1)
	for i, m := range ms {
		b.WriteString(regexp.QuoteMeta(ru[last:m[0]]))
		switch v := ru[m[0]:m[1]]; {
		case v == "%%":
			b.WriteString("%")
		case strings.HasSuffix(v, "d"):
			b.WriteString(`(-?\d+)`)
			n++
		case strings.HasSuffix(v, "f") || strings.HasSuffix(v, "g"):
			b.WriteString(`(-?\d+(?:\.\d+)?)`)
			n++
		case i == len(ms)-1 && m[1] == len(ru):
			b.WriteString(`(.+)`) // имя в самом конце — до конца строки
			n++
		default:
			b.WriteString(`(.+?)`)
			n++
		}
		last = m[1]
	}
	b.WriteString(regexp.QuoteMeta(ru[last:]))
	if n == 0 {
		return trPattern{}, false // «%» без подстановок — обычная фраза
	}
	k := 0
	out := trVerb.ReplaceAllStringFunc(strings.ReplaceAll(en, "$", "$$"), func(v string) string {
		if v == "%%" {
			return "%"
		}
		k++
		return "${" + strconv.Itoa(k) + "}"
	})
	re, err := regexp.Compile(b.String())
	if err != nil || k != n {
		return trPattern{}, false
	}
	return trPattern{re, out}, true
}

func init() {
	trSorted = append(trSorted, trPairs...)
	sort.SliceStable(trSorted, func(i, j int) bool { return len(trSorted[i][0]) > len(trSorted[j][0]) })
	for _, p := range trSorted { // длинные — раньше
		if pt, ok := trPatternOf(p[0], p[1]); ok {
			trPats = append(trPats, pt)
		}
	}
}

func hasCyr(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

// tr — текст на текущем языке.
func tr(s string) string {
	if lang == "ru" || !hasCyr(s) {
		return s
	}
	if v, ok := trCache[s]; ok {
		return v
	}
	out := s
	for _, p := range trPats { // фразы с числами и именами — целиком, пока их не разобрали на куски
		if p.re.MatchString(out) {
			out = p.re.ReplaceAllString(out, p.out)
		}
	}
	for _, p := range trSorted {
		if strings.Contains(out, p[0]) {
			out = strings.ReplaceAll(out, p[0], p[1])
			if !hasCyr(out) {
				break
			}
		}
	}
	if len(trCache) > 5000 {
		trCache = map[string]string{}
	}
	trCache[s] = out
	return out
}

func setLang(l string) {
	if l != "ru" {
		l = "en"
	}
	lang = l
	trCache = map[string]string{}
	for _, t := range labelTex {
		rl.UnloadRenderTexture(t)
	}
	labelTex = map[string]rl.RenderTexture2D{}
}

func langButton() string {
	if lang == "ru" {
		return "Язык: русский (Language)"
	}
	return "Language: English (Язык)"
}
