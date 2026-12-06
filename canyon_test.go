package main

import (
	"math"
	"testing"
)

// canyonAt — точка оси каньона на расстоянии s от въезда и «лево» там.
func canyonAt(c *Canyon, s float64) (V3, V3) {
	j := 0
	for j+2 < len(c.Pts) && c.Cum[j+1] < s {
		j++
	}
	a, b := c.Pts[j], c.Pts[j+1]
	t := V3{b[0] - a[0], 0, b[1] - a[1]}.Norm()
	f := (s - c.Cum[j]) / math.Hypot(b[0]-a[0], b[1]-a[1])
	return V3{a[0] + (b[0]-a[0])*f, 0, a[1] + (b[1]-a[1])*f}, V3{-t.Z, 0, t.X}
}

// Каньонов четыре, они глубокие, вдали от дорог, рек и домов, и в них ничего не стоит.
func TestCanyonsPlaced(t *testing.T) {
	w := NewWorld()
	if len(w.Canyons) != 4 {
		t.Fatalf("каньонов %d, а нужно 4", len(w.Canyons))
	}
	for i := range w.Canyons {
		c := &w.Canyons[i]
		mid, n := canyonAt(c, c.Len*0.6)
		if d := -w.groundY(mid.X, mid.Z); math.Abs(d-c.D) > 0.01 || c.D < 30 {
			t.Fatalf("%s: дно на глубине %.1f (D=%.1f)", c.Name, d, c.D)
		}
		us, _ := c.edges(c.Len*0.6, 1)
		if g := w.groundY(mid.X+n.X*(us[7]+0.5), mid.Z+n.Z*(us[7]+0.5)); g != 0 {
			t.Fatalf("%s: за краем обрыва земля на %.2f", c.Name, g)
		}
		// въезд — у поверхности, глухой конец закрыт
		a := c.Pts[0]
		if g := w.groundY(a[0], a[1]); g < -0.05 {
			t.Fatalf("%s: въезд на глубине %.2f", c.Name, -g)
		}
		e := c.Pts[len(c.Pts)-1]
		b := c.Pts[len(c.Pts)-2]
		dx, dz := e[0]-b[0], e[1]-b[1]
		l := math.Hypot(dx, dz)
		if g := w.groundY(e[0]+dx/l*(c.HWMax+1), e[1]+dz/l*(c.HWMax+1)); g != 0 {
			t.Fatalf("%s: за глухим концом провал %.2f", c.Name, g)
		}
		// спуск пологий — не круче 26%
		for s := 0.0; s < c.Mouth+10; s += 2 {
			p, _ := canyonAt(c, s)
			q, _ := canyonAt(c, s+2)
			if k := math.Abs(w.groundY(q.X, q.Z)-w.groundY(p.X, p.Z)) / 2; k > 0.26 {
				t.Fatalf("%s: спуск на %.0f м круче: %.2f", c.Name, s, k)
			}
		}
		for j := 0; j < len(c.Pts); j += 4 {
			x, z := c.Pts[j][0], c.Pts[j][1]
			if w.ringDist(x, z) < c.HWMax+40 || w.highwayDist(x, z) < c.HWMax+40 || w.riverEdge(x, z) < c.HWMax+40 || w.streetDist(x, z) < c.HWMax+40 {
				t.Fatalf("%s: рядом дорога или река", c.Name)
			}
		}
	}
	for _, tr := range w.Trees {
		if w.canyonDepth(tr.X, tr.Z) > 0 {
			t.Fatalf("дерево в каньоне: %.0f,%.0f", tr.X, tr.Z)
		}
	}
	for _, b := range w.Boxes {
		for _, p := range [][2]float64{{b.Min.X, b.Min.Z}, {b.Max.X, b.Max.Z}, {(b.Min.X + b.Max.X) / 2, (b.Min.Z + b.Max.Z) / 2}} {
			if w.canyonDepth(p[0], p[1]) > 0 {
				t.Fatal("постройка над каньоном")
			}
		}
	}
}

// С обрыва машина срывается и падает на дно — водитель погибает.
func TestCanyonCarFalls(t *testing.T) {
	gm := builtGame(t)
	c := &gm.car
	cn := &gm.world.Canyons[0]
	p, n := canyonAt(cn, cn.Len*0.6)
	us, _ := cn.edges(cn.Len*0.6, 1)
	start := p.Add(n.Mul(us[7] + 4))
	c.X, c.Z, c.H, c.V = start.X, start.Z, math.Atan2(-n.X, n.Z), 5
	c.resetVertical()
	gm.inCar = true
	flew := false
	for i := 0; i < 60*6 && !gm.dead; i++ {
		c.V = math.Max(c.V, 3) // медленно катится к краю
		gm.physStep(1.0 / 60)
		flew = flew || c.Air
	}
	if !flew || !gm.dead {
		t.Fatalf("с обрыва: полёт %v, погиб %v, высота %.1f", flew, gm.dead, c.Y)
	}
	if c.Y > -cn.D*0.5 {
		t.Fatalf("упал не на дно: %.1f", c.Y)
	}
	if gm.st.Dent[0] < 0.9 {
		t.Fatalf("после падения на %.0f м машина почти цела: %v", cn.D, gm.st.Dent)
	}
}

// По дну в стену не въехать — удар; по спуску на въезде можно выехать наверх.
func TestCanyonWallsAndWayOut(t *testing.T) {
	gm := builtGame(t)
	c := &gm.car
	cn := &gm.world.Canyons[2]
	p, n := canyonAt(cn, cn.Len*0.6)
	c.X, c.Z, c.H = p.X, p.Z, math.Atan2(n.X, -n.Z) // поперёк — в левую стену
	c.resetVertical()
	if math.Abs(c.Y+cn.D) > 0.05 {
		t.Fatalf("на дне машина стоит на %.2f", c.Y)
	}
	for i := 0; i < 60*8; i++ {
		c.V = 9
		gm.physStep(1.0 / 60)
	}
	if c.Y > -cn.D+3 {
		t.Fatalf("машина заехала на скалу: высота %.1f", c.Y)
	}
	if gm.st.Dent[0] == 0 {
		t.Fatal("в скалу въехал — а вмятин нет")
	}
	// выезд: по оси к въезду
	gm.st.Dent = [4]float64{}
	q, _ := canyonAt(cn, cn.Mouth*1.3)
	c.X, c.Z, c.V = q.X, q.Z, 0
	c.resetVertical()
	for i := 0; i < 60*60; i++ {
		s, _, _ := cn.axisAt(c.X, c.Z)
		if s < -15 {
			break
		}
		tgt, _ := canyonAt(cn, math.Max(0, s-8))
		if s < 8 {
			a, b := cn.Pts[0], cn.Pts[1]
			l := math.Hypot(a[0]-b[0], a[1]-b[1])
			tgt = V3{a[0] + (a[0]-b[0])/l*60, 0, a[1] + (a[1]-b[1])/l*60}
		}
		c.H = math.Atan2(tgt.X-c.X, -(tgt.Z - c.Z))
		c.V = 8
		gm.physStep(1.0 / 60)
	}
	if s, _, _ := cn.axisAt(c.X, c.Z); s > -10 || c.Y < -0.1 || gm.dead {
		t.Fatalf("не выехал из каньона: s=%.0f, высота %.1f, погиб %v", s, c.Y, gm.dead)
	}
}

// Пешком: со скалы не подняться, с обрыва — падение насмерть. Машина на дне после загрузки
// стоит на дне, а не падает заново.
func TestCanyonOnFoot(t *testing.T) {
	gm := builtGame(t)
	cn := &gm.world.Canyons[1]
	p, n := canyonAt(cn, cn.Len*0.6)
	us, _ := cn.edges(cn.Len*0.6, 1)
	// на дне у стены: шаг к стене не даёт подняться
	f := p.Add(n.Mul(us[1] + 0.3))
	gm.px, gm.pz, gm.py = f.X, f.Z, 0
	for i := 0; i < 30; i++ {
		ox, oz := gm.px, gm.pz
		gm.px, gm.pz = gm.px+n.X*0.08, gm.pz+n.Z*0.08
		gm.canyonFoot(ox, oz)
	}
	if g := gm.world.groundY(gm.px, gm.pz); g > -cn.D*0.94+0.3 {
		t.Fatalf("залез на скалу: %.1f", g)
	}
	// с края — вниз
	e := p.Add(n.Mul(us[7] + 0.1))
	gm.px, gm.pz, gm.py, gm.vy = e.X, e.Z, 0, 0
	ox, oz := gm.px, gm.pz
	gm.px, gm.pz = gm.px-n.X*0.3, gm.pz-n.Z*0.3
	gm.canyonFoot(ox, oz)
	if gm.py <= 0 {
		t.Fatal("шагнул с обрыва — и не падает")
	}
	for i := 0; i < 600 && !gm.dead; i++ {
		if gm.py > 0 || gm.vy > 0 {
			gm.py += gm.vy / 60
			gm.vy -= 13.0 / 60
			if gm.py <= 0 {
				v := -gm.vy
				gm.py, gm.vy = 0, 0
				gm.footLanded(v)
			}
		}
		gm.canyonFoot(gm.px, gm.pz)
	}
	if !gm.dead {
		t.Fatal("упал с обрыва — и жив")
	}
	// сохранённая на дне машина
	cd := gm.st.Owned
	_ = cd
	c := &gm.car
	c.X, c.Z, c.H, c.Y = p.X, p.Z, 0.3, 0
	c.resetVertical()
	if math.Abs(c.Y+cn.D) > 0.05 {
		t.Fatalf("машина на дне после загрузки на %.2f", c.Y)
	}
	other := NewCarData()
	other.CarX, other.CarZ = p.X, p.Z
	if y := other.Pose().P.Y; math.Abs(y+cn.D) > 0.05 {
		t.Fatalf("брошенная на дне машина висит на %.2f", y)
	}
}
