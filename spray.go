package main

import (
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strconv"
	"strings"
)

// Баллончики с краской: зажми ЛКМ и води по машине.
// Ниже линии пояса (порогов, нижней половины дверей) красится низ, выше — верх.

type sprayColor struct {
	Name  string
	C     [3]uint8
	Metal bool
}

var sprayColors = []sprayColor{
	{"Белый", [3]uint8{236, 236, 232}, false},
	{"Чёрный", [3]uint8{22, 22, 24}, false},
	{"Красный", [3]uint8{190, 30, 28}, false},
	{"Синий", [3]uint8{30, 70, 170}, false},
	{"Жёлтый", [3]uint8{230, 190, 30}, false},
	{"Оранжевый", [3]uint8{230, 110, 20}, false},
	{"Зелёный", [3]uint8{40, 130, 60}, false},
	{"Красный металлик", [3]uint8{160, 18, 28}, true},
	{"Синий металлик", [3]uint8{25, 65, 160}, true},
	{"Серебро металлик", [3]uint8{170, 174, 182}, true},
	{"Графит металлик", [3]uint8{60, 62, 68}, true},
	{"Изумруд металлик", [3]uint8{15, 110, 75}, true},
	{"Фиолетовый металлик", [3]uint8{90, 30, 130}, true},
	{"Золото металлик", [3]uint8{190, 150, 50}, true},
}

const sprayPrice = 45

var spraySize = V3{0.07, 0.22, 0.07}

func isSpray(id string) bool { return strings.HasPrefix(id, "spray_") }

func sprayIdx(id string) int {
	p := strings.Split(id, "_")
	if len(p) < 2 {
		return 0
	}
	i, _ := strconv.Atoi(p[1])
	if i < 0 || i >= len(sprayColors) {
		return 0
	}
	return i
}

func sprayName(id string) string { return "Баллончик: " + sprayColors[sprayIdx(id)].Name }

func (gm *Game) sprayLeft(id string) float64 {
	if gm.st.Spray == nil {
		gm.st.Spray = map[string]float64{}
	}
	v, ok := gm.st.Spray[id]
	if !ok {
		v = 1
		gm.st.Spray[id] = v
	}
	return v
}

// buySpray — новый баллончик сразу в руки (если руки заняты — у ворот гаража).
func (gm *Game) buySpray(i int) {
	s := gm.st
	if s.Money < sprayPrice {
		gm.Warn("Не хватает денег")
		return
	}
	s.Money -= sprayPrice
	id := fmt.Sprintf("spray_%d_%d", i, rand.Intn(1e9))
	gm.sprayLeft(id)
	if gm.held == "" {
		gm.held = id
		gm.Good("«" + sprayName(id) + "» в руках. Зажми ЛКМ и води по машине: низ ниже пояса, верх — выше.")
		return
	}
	s.Items[id] = &Item{P: gm.deliverySpot(spraySize)}
	gm.Good("«" + sprayName(id) + "» — у ворот гаража")
}

func (gm *Game) sprayStoreItems() []MenuItem {
	var out []MenuItem
	for i, c := range sprayColors {
		i := i
		out = append(out, MenuItem{"Баллончик: " + c.Name, fmt.Sprintf("%d марок", sprayPrice), func() bool {
			gm.buySpray(i)
			return false
		}})
	}
	return out
}

// sprayTick — красим, пока зажата ЛКМ. Возвращает зону ("верх"/"низ") или "".
func (gm *Game) sprayTick(dt float64) string {
	s := gm.st
	id := gm.held
	left := gm.sprayLeft(id)
	if left <= 0 {
		gm.once("sprayempty", true, func() {
			gm.Warn("Баллончик пустой — купи новый в «Автозапчастях»")
		})
		return ""
	}
	o, d := gm.camRay()
	cp := gm.car.Pose()
	t, ok := rayPoseBox(o, d, cp, V3{0, 0.62, 0}, V3{0.84, 0.70, 2.12})
	if !ok || t > 2.6 {
		return ""
	}
	hit := cp.ToLocal(o.Add(d.Mul(t)))
	sc := sprayColors[sprayIdx(id)]
	if s.paintBare() { // зачищенные до металла детали и стороны кузова красятся вместе с машиной
		gm.Good("Кузов зачищен и покрашен целиком — ржавчины больше нет!")
	}
	k := 1 - math.Exp(-dt*1.1) // за ~3 секунды зона перекрашена
	gm.sprayT = 0.15
	gm.sprayHit = o.Add(d.Mul(t))
	s.Spray[id] = math.Max(0, left-dt/40)
	lerp := func(c *[3]uint8) {
		for i := 0; i < 3; i++ {
			c[i] = uint8(clamp(float64(c[i])+(float64(sc.C[i])-float64(c[i]))*k+sign(float64(sc.C[i])-float64(c[i]))*0.6, 0, 255))
		}
	}
	if hit.Y < beltY {
		if !s.TwoTone {
			s.TwoTone, s.Color2, s.Metal2 = true, s.Color, s.Metal
		}
		lerp(&s.Color2)
		s.Metal2 = sc.Metal
		return "низ"
	}
	if !s.TwoTone {
		// верх красим отдельно: низ остаётся прежним
		s.TwoTone, s.Color2, s.Metal2 = true, s.Color, s.Metal
	}
	lerp(&s.Color)
	s.Metal = sc.Metal
	return "верх"
}

func drawSprayItem(id string, hl bool) {
	sc := sprayColors[sprayIdx(id)]
	col := color.RGBA{sc.C[0], sc.C[1], sc.C[2], 255}
	if hl {
		col = shade(col, 1.25)
	}
	drawCyl(V3{0, -0.02, 0}, 'y', 0.033, 0.17, col, 12)
	drawCyl(V3{0, 0.075, 0}, 'y', 0.028, 0.03, cAlu, 10)
	drawCyl(V3{0, 0.098, 0}, 'y', 0.01, 0.02, cBlack, 8)
	drawBox(V3{0, -0.02, 0.034}, V3{0.04, 0.08, 0.002}, color.RGBA{240, 240, 235, 255}) // этикетка
}

// drawSprayMist — облачко краски у точки покраски.
func (gm *Game) drawSprayMist() {
	if gm.sprayT <= 0 || !isSpray(gm.held) {
		return
	}
	sc := sprayColors[sprayIdx(gm.held)]
	col := color.RGBA{sc.C[0], sc.C[1], sc.C[2], 70}
	for i := 0; i < 6; i++ {
		p := gm.sprayHit.Add(V3{(rand.Float64() - 0.5) * 0.25, (rand.Float64() - 0.5) * 0.25, (rand.Float64() - 0.5) * 0.25})
		sphere(rv(p), float32(0.04+rand.Float64()*0.05), col)
	}
}
