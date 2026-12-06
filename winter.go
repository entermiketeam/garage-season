package main

import (
	"image/color"
	"math"
)

// Зима:
//   - Колеи: в снегу за колёсами остаются продавленные полосы, по снежной целине тяжелее ехать.
//   - Машина, оставленная зимой на улице (не в гараже и не с заведённым мотором), покрывается
//     снегом и инеем: белые стёкла, налёт на всём кузове, шапка на крыше. Заведёшь мотор —
//     печка отогреет, загонишь в гараж — оттает.

type rut struct{ P, Dir V3 }

const maxRuts = 2400

// inShelter — машина под крышей (гараж, мастерская у дома).
func (w *World) inShelter(x, z float64) bool {
	G := w.G
	if math.Abs(x-G.X) < 4.6 && math.Abs(z-G.Z) < 5.5 {
		return true
	}
	if S := w.HomeShop; S != (V3{}) && math.Abs(x-S.X) < 6 && math.Abs(z-S.Z) < 5 {
		return true
	}
	return false
}

// roofOver — высота крыши над точкой (гараж, дом, мастерская у дома), 0 — под открытым небом:
// ниже неё снег и дождь не идут.
func (w *World) roofOver(x, z float64) float64 {
	G := w.G
	if math.Abs(x-G.X) < 4.8 && math.Abs(z-G.Z) < 5.7 {
		return 3.4
	}
	if H := w.House; H != (V3{}) && math.Abs(x-H.X) < 4.5 && math.Abs(z-H.Z) < 4.0 {
		return 2.8 + 1.4*(1-math.Abs(z-H.Z)/4.0) // двускатная: конёк на 4.2 м посередине
	}
	if S := w.HomeShop; S != (V3{}) && math.Abs(x-S.X) < 6.3 && math.Abs(z-S.Z) < 5.3 {
		return 4.45
	}
	return 0
}

// winterTick — иней на машинах и колеи в снегу.
func (gm *Game) winterTick(dt float64) {
	s := gm.st
	w := gm.world
	frost := func(cd *CarData, x, z float64, heated bool) {
		switch {
		case heated:
			cd.Frost = math.Max(0, cd.Frost-dt/25) // печка и обдув стёкол
		case w.inShelter(x, z):
			cd.Frost = math.Max(0, cd.Frost-dt/60) // в гараже оттаивает
		case snowNow > 0.1 || airTempNow < -3: // снег или мороз — иней и без снегопада
			cd.Frost = math.Min(1, cd.Frost+dt*math.Max(snowNow, 0.35)/90)
		default:
			cd.Frost = math.Max(0, cd.Frost-dt/600) // снег сошёл — медленно тает
		}
	}
	frost(&s.CarData, gm.car.X, gm.car.Z, gm.car.Running)
	for _, c := range s.Owned {
		frost(c, c.CarX, c.CarZ, false)
	}
	// колеи
	if snowNow < 0.05 {
		gm.ruts = gm.ruts[:0]
		return
	}
	c := &gm.car
	if snowNow < 0.15 || c.Air || math.Abs(c.V) < 0.3 {
		return
	}
	gm.rutDist += math.Abs(c.V) * dt
	if gm.rutDist < 0.5 {
		return
	}
	gm.rutDist = 0
	cp := c.Pose()
	dir := V3{math.Sin(c.H), 0, -math.Cos(c.H)}
	for _, x := range []float64{0.73, -0.73} {
		for _, z := range []float64{1.25, -1.2} {
			p := cp.ToWorld(V3{x, 0, z})
			p.Y = -gm.world.canyonDepth(p.X, p.Z) // в каньоне колея — по его дну
			gm.ruts = append(gm.ruts, rut{p, dir})
		}
	}
	if len(gm.ruts) > maxRuts {
		gm.ruts = gm.ruts[len(gm.ruts)-maxRuts:]
	}
}

// drawRuts — продавленный снег за колёсами.
func (gm *Game) drawRuts(camP V3) {
	if len(gm.ruts) == 0 {
		return
	}
	defer setDecal(0)
	setDecal(4)
	col := color.RGBA{150, 152, 158, uint8(120 + 110*snowNow)}
	y := 0.025 + 0.02*snowNow
	for _, r := range gm.ruts {
		if r.P.Dist2D(camP) > 120 {
			continue
		}
		side := V3{-r.Dir.Z, 0, r.Dir.X}.Mul(0.11)
		f := r.Dir.Mul(0.3)
		a, b := r.P.Sub(f).Sub(side), r.P.Add(f).Sub(side)
		cc, d := r.P.Add(f).Add(side), r.P.Sub(f).Add(side)
		a.Y, b.Y, cc.Y, d.Y = y+r.P.Y, y+r.P.Y, y+r.P.Y, y+r.P.Y
		quad(a, b, cc, d, col)
	}
}

// frostTint — налёт инея на краске.
func frostTint(cd *CarData, c color.RGBA) color.RGBA {
	if cd.Frost <= 0.01 {
		return c
	}
	return mixCol(c, color.RGBA{226, 232, 238, 255}, cd.Frost*0.5)
}

// snowAmount — сколько снега лежит на машине.
func snowAmount(cd *CarData) float64 {
	return math.Max(cd.Frost, snowNow*0.8)
}
