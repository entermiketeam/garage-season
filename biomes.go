package main

import (
	"image/color"
	"math"
	"math/rand"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Регионы Сербии вокруг Белграда: шоссе ведут на Копаоник (снег под два метра), в ущелье
// Джердап, на Фрушка-Гору, к Сребрно-езеру, в Воеводину, на Обедска-бару и на Златибор.
// Плюс отпады (свалки).

const (
	BiomeRussia = iota
	BiomeJungle
	BiomeForest
	BiomeBeach
	BiomeSavanna
	BiomeSwamp
	BiomeAlpine
)

type Biome struct {
	Kind   int
	Name   string
	C      V3 // центр
	R      float64
	Ground color.RGBA
	Angle  float64
	Sea    V3 // центр океана (пляж)
}

const biomeDist, biomeR = 1450.0, 380.0

var treeColors = map[int]color.RGBA{}

const (
	TreePine = 10 + iota
	TreeSnowPine
	TreePalm
	TreeJungleTree
	TreeAcacia
	TreeBirch
	TreeReed
	TreeSnowDrift
	TreeMountain
	TreeWreckPile
	TreeLeafy  // лиственное: орех, липа, дуб
	TreePoplar // пирамидальный тополь
	TreePlum   // слива в саду
	TreeShrub  // куст
	TreeWillow // ива у воды
	TreeVine   // ряд виноградника
)

// buildBiomes — регионы, шоссе к ним, флора, снежные стены и свалки.
func (w *World) buildBiomes(rad func(float64) float64) {
	defs := []struct {
		kind  int
		name  string
		angle float64
		col   color.RGBA
	}{
		{BiomeRussia, "РОССИЯ · СНЕГ ПОД ДВА МЕТРА", 3*math.Pi/2 + 0.08, color.RGBA{236, 240, 246, 255}},
		{BiomeJungle, "ДЖУНГЛИ", 0.12, color.RGBA{46, 96, 44, 255}},
		{BiomeForest, "ЛЕС", 0.78, color.RGBA{86, 128, 62, 255}},
		{BiomeBeach, "ПЛЯЖ И ОКЕАН", 2.3, color.RGBA{238, 222, 170, 255}},
		{BiomeSavanna, "САВАННА", math.Pi, color.RGBA{196, 176, 96, 255}},
		{BiomeSwamp, "БОЛОТО", 3.9, color.RGBA{82, 92, 58, 255}},
		{BiomeAlpine, "ГОРЫ", 5.52, color.RGBA{120, 136, 104, 255}},
	}
	rng := rand.New(rand.NewSource(4242))
	for _, d := range defs {
		dir := V3{math.Cos(d.angle), 0, math.Sin(d.angle)}
		c := dir.Mul(biomeDist)
		name, sign, ground := serbianRegion(d.kind)
		d.name, d.col = name, ground
		b := Biome{Kind: d.kind, Name: d.name, C: c, R: biomeR, Ground: d.col, Angle: d.angle}
		if d.kind == BiomeBeach {
			b.Sea = dir.Mul(biomeDist + biomeR*0.9)
		}
		w.Biomes = append(w.Biomes, b)
		// шоссе: от кольцевой дороги до центра региона
		r0 := rad(d.angle)
		start := dir.Mul(r0 + 2)
		end := c
		if d.kind == BiomeBeach {
			end = dir.Mul(biomeDist + 60) // к самому берегу
		}
		w.Highways = append(w.Highways, [2][2]float64{{start.X, start.Z}, {end.X, end.Z}})
		// табличка на въезде
		in := dir.Mul(biomeDist - biomeR + 20)
		right := V3{-dir.Z, 0, dir.X}
		w.Labels = append(w.Labels, Label{in.Add(right.Mul(7)).Add(V3{0, 4, 0}), d.name, color.RGBA{40, 90, 150, 255}})
		// указатель у кольцевой: куда ведёт шоссе (зелёный, как на сербских автострадах)
		st := dir.Mul(r0 + 22)
		w.Labels = append(w.Labels, Label{st.Add(right.Mul(7)).Add(V3{0, 4.5, 0}), "→ " + sign, color.RGBA{30, 110, 60, 255}})
		w.Labels = append(w.Labels, Label{st.Add(right.Mul(-7)).Add(V3{0, 4.5, 0}), "БЕОГРАД", color.RGBA{40, 90, 150, 255}})
	}
	// флора каждого биома
	for _, b := range w.Biomes {
		n := 0
		for tries := 0; n < 420 && tries < 4000; tries++ {
			a := rng.Float64() * 2 * math.Pi
			r := math.Sqrt(rng.Float64()) * b.R
			x, z := b.C.X+math.Cos(a)*r, b.C.Z+math.Sin(a)*r
			if w.highwayDist(x, z) < 9 || (b.Kind == BiomeBeach && w.inSea(x, z, 6)) || w.riverEdge(x, z) < 5 {
				continue
			}
			t := Tree{X: x, Z: z, R: rng.Float64() * math.Pi, H: 6 + rng.Float64()*8}
			switch b.Kind {
			case BiomeRussia:
				t.Kind = TreeSnowPine
				if rng.Float64() < 0.35 {
					t.Kind, t.H, t.R = TreeSnowDrift, 1.2+rng.Float64()*1.2, 2+rng.Float64()*3
				}
			case BiomeJungle: // Джердап: густой лиственный лес на скалах
				t.Kind = TreeLeafy
				switch r := rng.Float64(); {
				case r < 0.15:
					t.Kind = TreePine
				case r < 0.28:
					t.Kind, t.H, t.R = TreeRock, 1+rng.Float64()*2, 1.5+rng.Float64()*2.5
				}
			case BiomeForest: // Фрушка-Гора: липы и дубы, кое-где берёзы
				t.Kind = TreeLeafy
				if rng.Float64() < 0.25 {
					t.Kind = TreeBirch
				}
			case BiomeBeach: // Сребрно-езеро: ивы и тополя у воды
				t.Kind = TreeWillow
				if rng.Float64() < 0.4 {
					t.Kind, t.H = TreePoplar, 13+rng.Float64()*6
				}
				if n > 140 {
					continue
				}
			case BiomeSavanna: // Воеводина: ровные поля, редкие тополя
				t.Kind, t.H = TreePoplar, 13+rng.Float64()*6
				if n > 120 {
					continue
				}
			case BiomeSwamp: // Обедска-бара: камыш и ивы
				t.Kind, t.H = TreeReed, 1.2+rng.Float64()
				if rng.Float64() < 0.3 {
					t.Kind, t.H = TreeWillow, 5+rng.Float64()*4
				}
			case BiomeAlpine:
				t.Kind = TreePine
				if rng.Float64() < 0.25 {
					t.Kind, t.H, t.R = TreeRock, 0.6+rng.Float64(), 1+rng.Float64()*2
				}
			}
			w.Trees = append(w.Trees, t)
			n++
		}
		// горы по краю: Златибор — лесистые, у Джердапа — скалы над Дунаем
		if b.Kind == BiomeAlpine || b.Kind == BiomeJungle {
			col := color.RGBA{88, 110, 80, 255}
			if b.Kind == BiomeJungle {
				col = color.RGBA{128, 118, 100, 255}
			}
			for i := 0; i < 14; i++ {
				a := b.Angle + math.Pi + (float64(i)/13-0.5)*2.6
				p := b.C.Add(V3{math.Cos(a), 0, math.Sin(a)}.Mul(-b.R - 60))
				if w.riverEdge(p.X, p.Z) < 120 {
					continue
				}
				w.Peaks = append(w.Peaks, Mesa{p.X, p.Z, 90 + rng.Float64()*70, 160 + rng.Float64()*160, col})
			}
		}
		// виноградники Фрушка-Горы
		if b.Kind == BiomeForest {
			for v := 0; v < 3; v++ {
				a := rng.Float64() * 2 * math.Pi
				c := b.C.Add(V3{math.Cos(a), 0, math.Sin(a)}.Mul(80 + rng.Float64()*180))
				for row := 0; row < 9; row++ {
					for k := 0; k < 7; k++ {
						x, z := c.X+float64(k)*3.4, c.Z+float64(row)*3
						if w.highwayDist(x, z) < 9 || w.riverEdge(x, z) < 5 {
							continue
						}
						w.Trees = append(w.Trees, Tree{X: x, Z: z, R: 0, H: 1.3, Kind: TreeVine})
					}
				}
			}
		}
		// салаши — белые хутора посреди полей Воеводины
		if b.Kind == BiomeSavanna {
			for k := 0; k < 5; k++ {
				a := rng.Float64() * 2 * math.Pi
				c := b.C.Add(V3{math.Cos(a), 0, math.Sin(a)}.Mul(60 + rng.Float64()*240))
				if w.highwayDist(c.X, c.Z) < 20 || w.riverEdge(c.X, c.Z) < 15 {
					continue
				}
				w.Buildings = append(w.Buildings, Building{Min: V3{c.X - 6, 0, c.Z - 4}, Max: V3{c.X + 6, 3.2, c.Z + 4}, Kind: bldHouse, Floors: 1,
					Wall: color.RGBA{238, 236, 228, 255}, Trim: color.RGBA{90, 70, 50, 255}, Roof: color.RGBA{176, 150, 96, 255}, Seed: uint32(k*7919 + 13)})
				w.Boxes = append(w.Boxes, box(V3{c.X - 6, 0, c.Z - 4}, V3{c.X + 6, 3.2, c.Z + 4}, color.RGBA{}, true, false))
				w.NewBoxes = append(w.NewBoxes, w.Boxes[len(w.Boxes)-1])
			}
		}
	}
	// Россия: дорога расчищена, по бокам снежные стены в два метра
	for i, hw := range w.Highways {
		if w.Biomes[i].Kind != BiomeRussia {
			continue
		}
		a, b := hw[0], hw[1]
		l := math.Hypot(b[0]-a[0], b[1]-a[1])
		dx, dz := (b[0]-a[0])/l, (b[1]-a[1])/l
		nx, nz := -dz, dx
		for s := 0.0; s < l; s += 2.6 {
			x, z := a[0]+dx*s, a[1]+dz*s
			if math.Hypot(x-w.Biomes[i].C.X, z-w.Biomes[i].C.Z) > biomeR {
				continue
			}
			for _, sd := range []float64{1, -1} {
				cx, cz := x+nx*sd*6.2, z+nz*sd*6.2
				h := 1.85 + 0.3*math.Sin(s*0.37)
				w.Boxes = append(w.Boxes, box(V3{cx - 1.6, 0, cz - 1.6}, V3{cx + 1.6, h, cz + 1.6}, color.RGBA{244, 247, 252, 255}, true, false))
			}
		}
	}
	w.buildJunkyards(rad, rng)
}

// biomeAt — биом в точке и «насколько» (0 — пустыня, 1 — глубоко в биоме).
func (w *World) biomeAt(x, z float64) (*Biome, float64) {
	for i := range w.Biomes {
		b := &w.Biomes[i]
		d := math.Hypot(x-b.C.X, z-b.C.Z)
		if d < b.R+140 {
			return b, clamp((b.R+140-d)/200, 0, 1)
		}
	}
	return nil, 0
}

func (w *World) highwayDist(x, z float64) float64 {
	best := 1e9
	for _, h := range w.Highways {
		best = math.Min(best, segDist(x, z, h[0], h[1]))
	}
	return best
}

func (w *World) inSea(x, z, margin float64) bool {
	for _, b := range w.Biomes {
		if b.Kind == BiomeBeach && math.Hypot(x-b.Sea.X, z-b.Sea.Z) < b.R*0.75+margin {
			return true
		}
	}
	return false
}

// pushOutOfSea — в океан не заехать и не зайти.
func (w *World) pushOutOfSea(x, z *float64, r float64) bool {
	for _, b := range w.Biomes {
		if b.Kind != BiomeBeach {
			continue
		}
		R := b.R*0.75 + r
		dx, dz := *x-b.Sea.X, *z-b.Sea.Z
		if dx == 0 && dz == 0 {
			dx = 1e-3
		}
		if d := math.Hypot(dx, dz); d < R {
			*x, *z = b.Sea.X+dx/d*R, b.Sea.Z+dz/d*R
			return true
		}
	}
	return false
}

// deepSnow — вне расчищенной дороги в России снег по пояс (по крышу).
func (w *World) deepSnow(x, z float64) bool {
	b, k := w.biomeAt(x, z)
	return b != nil && b.Kind == BiomeRussia && k > 0.3 && w.highwayDist(x, z) > roadW/2+0.5
}

// offroadRoll — сопротивление качению вне дороги в зависимости от биома.
func (w *World) offroadRoll(x, z float64, base float64) float64 {
	if base < 0.02 {
		return base // «Торвалу» 4×4 болото и песок нипочём
	}
	b, k := w.biomeAt(x, z)
	if b == nil {
		return base
	}
	switch b.Kind {
	case BiomeRussia:
		return base + 0.45*k // по снегу почти не проехать
	case BiomeSwamp:
		return base + 0.12*k
	case BiomeForest, BiomeSavanna, BiomeAlpine:
		return base * (1 - 0.35*k) // трава плотнее песка
	}
	return base
}

// ---------- свалки ----------

type Junkyard struct {
	C     V3
	Spots [][3]float64
	Name  string
}

func (w *World) buildJunkyards(rad func(float64) float64, rng *rand.Rand) {
	places := []struct {
		c    V3
		name string
	}{}
	// в пустыне — у кольцевой дороги на северо-западе
	a := 3.35
	r := rad(a)
	places = append(places, struct {
		c    V3
		name string
	}{V3{math.Cos(a) * (r + 45), 0, math.Sin(a) * (r + 45)}, "ОТПАД «РЂАВО ДВОРИШТЕ»"})
	for _, b := range w.Biomes {
		if b.Kind == BiomeRussia || b.Kind == BiomeSavanna || b.Kind == BiomeSwamp {
			dir := V3{math.Cos(b.Angle), 0, math.Sin(b.Angle)}
			right := V3{-dir.Z, 0, dir.X}
			places = append(places, struct {
				c    V3
				name string
			}{b.C.Add(right.Mul(45)).Sub(dir.Mul(80)), "ОТПАД · " + b.Name})
		}
	}
	for _, p := range places {
		j := Junkyard{C: p.c, Name: p.name}
		fence := color.RGBA{110, 100, 90, 255}
		add := func(x0, z0, x1, z1 float64) {
			w.Boxes = append(w.Boxes, box(V3{p.c.X + x0, 0, p.c.Z + z0}, V3{p.c.X + x1, 2.2, p.c.Z + z1}, fence, true, false))
		}
		add(-25, -18, 25, -17.7)
		add(-25, 17.7, 25, 18)
		add(24.7, -18, 25, 18)
		add(-25, -18, -24.7, -6) // ворота на запад
		add(-25, 6, -24.7, 18)
		// штабеля ржавых кузовов
		for i := 0; i < 7; i++ {
			x := p.c.X - 10 + float64(i%4)*9 + rng.Float64()*2
			z := p.c.Z + 11 - float64(i/4)*22 + rng.Float64()*2
			for k := 0; k < 1+rng.Intn(3); k++ {
				col := color.RGBA{uint8(110 + rng.Intn(60)), uint8(60 + rng.Intn(40)), uint8(40 + rng.Intn(30)), 255}
				y := float64(k) * 1.3
				w.Boxes = append(w.Boxes, box(V3{x - 2.1, y, z - 0.9}, V3{x + 2.1, y + 1.25, z + 0.9}, col, true, false))
			}
		}
		for i := 0; i < 3; i++ {
			j.Spots = append(j.Spots, [3]float64{p.c.X - 6 + float64(i)*7, p.c.Z, rng.Float64() * math.Pi})
		}
		w.Junkyards = append(w.Junkyards, j)
		w.Labels = append(w.Labels, Label{p.c.Add(V3{-25.5, 3.4, 0}), p.name, color.RGBA{140, 90, 50, 255}})
		// подъезд к свалке
		best, bp := 1e9, [2]float64{}
		for _, q := range w.Road {
			if d := math.Hypot(q[0]-(p.c.X-28), q[1]-p.c.Z); d < best {
				best, bp = d, q
			}
		}
		for _, h := range w.Highways {
			for _, q := range [][2]float64{h[0], h[1]} {
				if d := math.Hypot(q[0]-(p.c.X-28), q[1]-p.c.Z); d < best {
					best, bp = d, q
				}
			}
		}
		if best < 400 {
			w.Ways = append(w.Ways, [2][2]float64{{p.c.X - 26, p.c.Z}, bp})
		}
	}
}

// junkTick — на свалках всегда стоят брошенные машины (часто микроавтобусы).
func (gm *Game) junkTick() {
	s := gm.st
	if s.JunkInit || !s.Started {
		return
	}
	s.JunkInit = true
	rng := rand.New(rand.NewSource(rand.Int63()))
	for _, j := range gm.world.Junkyards {
		for _, sp := range j.Spots {
			var cd *CarData
			if rng.Float64() < 0.55 {
				cd = makeBus(rng, "Микроавтобус со свалки — внутри матрас", 0, rng.Float64() < 0.5, 0.35+rng.Float64()*0.3)
			} else {
				an := abandonedNames[rng.Intn(len(abandonedNames))]
				cd = makeWreck(rng, an.body, "Ржавая машина со свалки", [3]uint8{uint8(90 + rng.Intn(90)), uint8(70 + rng.Intn(60)), uint8(50 + rng.Intn(60))}, 0, rng.Float64() < 0.5, 0.3+rng.Float64()*0.3)
			}
			cd.Abandoned = true
			cd.Dent = [4]float64{rng.Float64() * 0.8, rng.Float64() * 0.6, rng.Float64() * 0.6, rng.Float64() * 0.6}
			cd.CarX, cd.CarZ, cd.CarH = sp[0], sp[1], sp[2]
			ensureRope(cd)
			s.Abandoned = append(s.Abandoned, cd)
		}
	}
}

// ---------- отрисовка ----------

func (gm *Game) drawBiomeGround(camP V3) {
	w := gm.world
	for _, b := range w.Biomes {
		if b.C.Dist2D(camP) > 2600 {
			continue
		}
		glDraw(func() {
			rl.DrawCylinder(rv(V3{b.C.X, -0.017, b.C.Z}), float32(b.R+60), float32(b.R+60), 0.001, 40, b.Ground)
		})
		if b.Kind == BiomeBeach {
			sea := color.RGBA{40, 110, 170, 255}
			glDraw(func() {
				rl.DrawCylinder(rv(V3{b.Sea.X, 0.02, b.Sea.Z}), float32(b.R*0.75), float32(b.R*0.75), 0.001, 48, sea)
			})
			glDraw(func() {
				rl.DrawCylinder(rv(V3{b.Sea.X, 0.015, b.Sea.Z}), float32(b.R*0.75+4), float32(b.R*0.75+4), 0.001, 48, color.RGBA{240, 245, 250, 255})
			})
		}
	}
	for _, p := range w.Peaks {
		if math.Hypot(p.X-camP.X, p.Z-camP.Z) > 2600 {
			continue
		}
		cylEx(rv(V3{p.X, -1, p.Z}), rv(V3{p.X, p.H, p.Z}), float32(p.R), 0, 9, p.Col)
		cylEx(rv(V3{p.X, p.H * 0.72, p.Z}), rv(V3{p.X, p.H, p.Z}), float32(p.R*0.28), 0, 9, color.RGBA{245, 248, 252, 255})
	}
}

// tileColor — цвет клетки земли: песок, переходящий в цвет биома.
func (w *World) tileColor(x, z float64, sand color.RGBA) color.RGBA {
	if b, k := w.biomeAt(x, z); b != nil {
		return mixCol(sand, b.Ground, k)
	}
	return sand
}

func (gm *Game) drawHighways(camP V3) {
	asph := color.RGBA{82, 82, 86, 255}
	line := color.RGBA{220, 210, 150, 255}
	for _, h := range gm.world.Highways {
		a, b := h[0], h[1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dz)
		ux, uz := dx/l, dz/l
		nx, nz := -uz*roadW/2, ux*roadW/2
		for s := 0.0; s < l; s += 20 {
			e := math.Min(l, s+20)
			p := [2]float64{a[0] + ux*s, a[1] + uz*s}
			q := [2]float64{a[0] + ux*e, a[1] + uz*e}
			if math.Hypot(p[0]-camP.X, p[1]-camP.Z) > 320 {
				continue
			}
			quad(V3{p[0] + nx, 0.01, p[1] + nz}, V3{q[0] + nx, 0.01, q[1] + nz}, V3{q[0] - nx, 0.01, q[1] - nz}, V3{p[0] - nx, 0.01, p[1] - nz}, asph)
			kx, kz := -uz*0.07, ux*0.07
			m := [2]float64{a[0] + ux*(s+10), a[1] + uz*(s+10)}
			quad(V3{p[0] + kx, 0.02, p[1] + kz}, V3{m[0] + kx, 0.02, m[1] + kz}, V3{m[0] - kx, 0.02, m[1] - kz}, V3{p[0] - kx, 0.02, p[1] - kz}, line)
		}
	}
}

// drawBiomeFlora — деревья других биомов.
func drawBiomeFlora(t Tree) {
	trunk := color.RGBA{96, 70, 48, 255}
	switch t.Kind {
	case TreePine, TreeSnowPine:
		g := color.RGBA{34, 78, 46, 255}
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.3, t.Z}), 0.25, 0.2, 6, trunk)
		cylEx(rv(V3{t.X, t.H * 0.2, t.Z}), rv(V3{t.X, t.H, t.Z}), 1.9, 0, 8, g)
		cylEx(rv(V3{t.X, t.H * 0.5, t.Z}), rv(V3{t.X, t.H * 1.08, t.Z}), 1.3, 0, 8, shade(g, 1.15))
		if t.Kind == TreeSnowPine {
			snow := color.RGBA{240, 244, 250, 255}
			cylEx(rv(V3{t.X, t.H * 0.62, t.Z}), rv(V3{t.X, t.H * 1.1, t.Z}), 1.0, 0, 8, snow)
			cylEx(rv(V3{t.X, t.H * 0.3, t.Z}), rv(V3{t.X, t.H * 0.42, t.Z}), 1.75, 1.5, 8, snow)
		}
	case TreePalm:
		top := V3{t.X + math.Cos(t.R)*1.2, t.H, t.Z + math.Sin(t.R)*1.2}
		cylEx(rv(V3{t.X, 0, t.Z}), rv(top), 0.22, 0.15, 6, color.RGBA{140, 110, 70, 255})
		leaf := color.RGBA{50, 130, 50, 255}
		for i := 0; i < 6; i++ {
			a := float64(i) / 6 * 2 * math.Pi
			e := top.Add(V3{math.Cos(a) * 2.6, -1.0, math.Sin(a) * 2.6})
			cylEx(rv(top), rv(e), 0.35, 0.05, 4, leaf)
		}
	case TreeJungleTree:
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.7, t.Z}), 0.45, 0.3, 7, trunk)
		g := color.RGBA{30, 100, 36, 255}
		sphere(rv(V3{t.X, t.H * 0.8, t.Z}), float32(t.H*0.32), g)
		sphere(rv(V3{t.X + 1.2, t.H * 0.68, t.Z + 0.6}), float32(t.H*0.22), shade(g, 1.15))
	case TreeAcacia:
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H, t.Z}), 0.25, 0.15, 6, trunk)
		cylEx(rv(V3{t.X, t.H, t.Z}), rv(V3{t.X, t.H + 0.7, t.Z}), 3.4, 2.8, 10, color.RGBA{90, 120, 50, 255})
	case TreeBirch:
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.75, t.Z}), 0.18, 0.12, 6, color.RGBA{235, 235, 228, 255})
		sphere(rv(V3{t.X, t.H * 0.8, t.Z}), float32(t.H*0.25), color.RGBA{90, 150, 60, 255})
	case TreeReed:
		for i := 0; i < 5; i++ {
			a := float64(i) * 1.3
			cylEx(rv(V3{t.X + math.Cos(a)*0.3, 0, t.Z + math.Sin(a)*0.3}), rv(V3{t.X + math.Cos(a)*0.4, t.H, t.Z + math.Sin(a)*0.4}), 0.03, 0.02, 4, color.RGBA{110, 120, 60, 255})
		}
		glDraw(func() { rl.DrawCylinder(rv(V3{t.X + 2, 0.015, t.Z}), 2.2, 2.2, 0.001, 16, color.RGBA{50, 70, 60, 255}) }) // лужа
	case TreeSnowDrift:
		sphere(rv(V3{t.X, 0, t.Z}), float32(t.R), color.RGBA{242, 246, 252, 255})
	case TreeLeafy:
		v := hash01(int(t.X*3), int(t.Z*3))
		g := snowy(mixCol(color.RGBA{64, 112, 52, 255}, color.RGBA{96, 132, 58, 255}, v), 0.55)
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.5, t.Z}), 0.3, 0.2, 6, trunk)
		ca, sa := math.Cos(t.R), math.Sin(t.R)
		sphere(rv(V3{t.X, t.H * 0.64, t.Z}), float32(t.H*0.3), g)
		sphere(rv(V3{t.X + ca*t.H*0.2, t.H * 0.74, t.Z + sa*t.H*0.2}), float32(t.H*0.22), shade(g, 1.08))
		sphere(rv(V3{t.X - ca*t.H*0.17, t.H * 0.55, t.Z - sa*t.H*0.17}), float32(t.H*0.2), shade(g, 0.9))
	case TreePoplar:
		g := snowy(color.RGBA{70, 116, 56, 255}, 0.5)
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.25, t.Z}), 0.26, 0.18, 6, trunk)
		drawSphereS(V3{t.X, t.H * 0.6, t.Z}, t.H*0.1, t.H*0.42, t.H*0.1, g)
	case TreePlum:
		g := snowy(color.RGBA{82, 120, 56, 255}, 0.55)
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X + 0.2, t.H * 0.5, t.Z}), 0.14, 0.1, 5, color.RGBA{76, 56, 40, 255})
		sphere(rv(V3{t.X + 0.2, t.H * 0.75, t.Z}), float32(t.H*0.34), g)
		if !lodFar {
			plum := color.RGBA{86, 42, 96, 255}
			for k := 0; k < 6; k++ {
				a := float64(k) * 1.05
				sphere(rv(V3{t.X + 0.2 + math.Cos(a)*t.H*0.33, t.H*0.68 + math.Sin(a*1.7)*0.25, t.Z + math.Sin(a)*t.H*0.33}), 0.07, plum)
			}
		}
	case TreeShrub:
		g := snowy(color.RGBA{78, 116, 54, 255}, 0.6)
		sphere(rv(V3{t.X, t.H * 0.45, t.Z}), float32(t.R*0.85), g)
		sphere(rv(V3{t.X + t.R*0.5, t.H * 0.35, t.Z + t.R*0.3}), float32(t.R*0.6), shade(g, 1.1))
	case TreeWillow:
		g := snowy(color.RGBA{110, 150, 76, 255}, 0.5)
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, t.H * 0.55, t.Z}), 0.32, 0.24, 6, trunk)
		top := V3{t.X, t.H * 0.75, t.Z}
		sphere(rv(top), float32(t.H*0.3), g)
		if !lodFar {
			for k := 0; k < 9; k++ {
				a := float64(k) / 9 * 2 * math.Pi
				p := top.Add(V3{math.Cos(a) * t.H * 0.28, -t.H * 0.05, math.Sin(a) * t.H * 0.28})
				cylEx(rv(p), rv(p.Add(V3{math.Cos(a) * 0.4, -t.H * 0.45, math.Sin(a) * 0.4})), 0.18, 0.05, 4, shade(g, 0.92))
			}
		}
	case TreeVine:
		post := color.RGBA{120, 100, 76, 255}
		g := snowy(color.RGBA{86, 124, 52, 255}, 0.6)
		drawBoxMM(V3{t.X - 1.6, 0, t.Z - 0.05}, V3{t.X - 1.5, 1.5, t.Z + 0.05}, post)
		drawBoxMM(V3{t.X + 1.5, 0, t.Z - 0.05}, V3{t.X + 1.6, 1.5, t.Z + 0.05}, post)
		drawBoxMM(V3{t.X - 1.5, 0.5, t.Z - 0.3}, V3{t.X + 1.5, 1.35, t.Z + 0.3}, g)
	}
}
