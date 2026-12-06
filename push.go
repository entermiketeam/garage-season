package main

import (
	"fmt"
	"math"
)

// Толкание машин руками, их качение и аварии потока со стоящими машинами.

// pushableCars — машины, которые можно толкать (свои во дворе и брошенные).
func (gm *Game) pushableCars() []*CarData {
	out := append([]*CarData{}, gm.st.Owned...)
	return append(out, gm.st.Abandoned...)
}

// pushCars — игрок упирается в машину и идёт на неё: машина катится по своим колёсам.
// mx, mz — куда игрок идёт (единичный вектор, 0 — стоит).
func (gm *Game) pushCars(mx, mz, dt float64) {
	if mx == 0 && mz == 0 {
		return
	}
	for _, c := range gm.pushableCars() {
		if c.Towed {
			continue
		}
		cp := c.Pose()
		l := cp.ToLocal(V3{gm.px, 0, gm.pz})
		// игрок вплотную к кузову (снаружи, в пределах 0.45 м)
		if math.Abs(l.X) > 0.85+0.45 || math.Abs(l.Z) > 2.1+0.45 {
			continue
		}
		f := V3{math.Sin(c.CarH), 0, -math.Cos(c.CarH)}
		along := mx*f.X + mz*f.Z
		// толкать можно только спереди или сзади, вдоль колёс
		if math.Abs(l.Z) < 2.0 || math.Abs(along) < 0.5 {
			continue
		}
		// машина не на ручнике у чужих — катится, но тяжело
		v := along * 1.1
		c.VX, c.VZ = f.X*v, f.Z*v
		gm.pushing = 0.3
	}
}

// carRollTick — машины, которые толкнули или в которые врезались, катятся и останавливаются.
func (gm *Game) carRollTick(dt float64) {
	gm.pushing = math.Max(0, gm.pushing-dt)
	for _, c := range gm.pushableCars() {
		sp := math.Hypot(c.VX, c.VZ)
		if sp < 0.01 {
			c.VX, c.VZ = 0, 0
			continue
		}
		nx, nz := c.CarX+c.VX*dt, c.CarZ+c.VZ*dt
		// упёрлась в стену, дерево или другую машину — стоп
		blocked := false
		was := carCircles(c.CarX, c.CarZ, c.CarH)
		for i, p := range carCircles(nx, nz, c.CarH) {
			x, z := p[0], p[1]
			if gm.world.pushCircle(&x, &z, 0.85, 2) {
				blocked = true
			}
			if gm.world.canyonCliff(was[i][0], was[i][1], p[0], p[1]) {
				blocked = true // у края обрыва машина встаёт (на камнях у кромки)
			}
		}
		for _, o := range append(gm.otherCars(), &gm.st.CarData) {
			if o == c {
				continue
			}
			op := o.Pose()
			if o == &gm.st.CarData {
				op = gm.car.Pose()
			}
			for _, p := range carCircles(nx, nz, c.CarH) {
				x, z := p[0], p[1]
				if pushOutOfCar(op, &x, &z, 0.85) {
					blocked = true
				}
			}
		}
		if blocked {
			c.VX, c.VZ = 0, 0
			continue
		}
		c.CarX, c.CarZ = nx, nz
		// трение качения: толкнутая машина быстро встаёт, после удара — катится подольше
		dec := 2.5 * dt
		if sp <= dec {
			c.VX, c.VZ = 0, 0
		} else {
			c.VX *= (sp - dec) / sp
			c.VZ *= (sp - dec) / sp
		}
	}
}

// trafficHitParked — водитель потока не замечает стоящую машину и врезается в неё.
func (gm *Game) trafficHitParked(t *TrafficCar) {
	if t.V < 2 || t.HitCD > 0 {
		return
	}
	tf := V3{math.Sin(t.CD.CarH), 0, -math.Cos(t.CD.CarH)}
	front := V3{t.CD.CarX, 0, t.CD.CarZ}.Add(tf.Mul(2.1))
	for _, c := range gm.pushableCars() {
		if c.Towed {
			continue
		}
		cp := c.Pose()
		l := cp.ToLocal(front)
		if math.Abs(l.X) > 0.95 || math.Abs(l.Z) > 2.2 {
			continue
		}
		// удар: куда пришёлся — туда и вмятина
		k := clamp(t.V/16, 0.15, 1)
		switch {
		case l.Z > 1.2:
			c.Dent[0] = math.Min(1, c.Dent[0]+k)
		case l.Z < -1.2:
			c.Dent[1] = math.Min(1, c.Dent[1]+k)
		case l.X > 0:
			c.Dent[2] = math.Min(1, c.Dent[2]+k)
		default:
			c.Dent[3] = math.Min(1, c.Dent[3]+k)
		}
		// машину отбрасывает по ходу удара
		c.VX, c.VZ = tf.X*t.V*0.55, tf.Z*t.V*0.55
		t.CD.Dent[0] = math.Min(1, t.CD.Dent[0]+k)
		t.V, t.Stop, t.HitCD = 0, 8, 3
		if near := (V3{gm.px, 0, gm.pz}).Dist2D(cp.P); near < 120 {
			gm.snd.Click(6)
			gm.Bad(fmt.Sprintf("БАХ! Водитель не заметил «%s» и врезался в неё на %d км/ч!", c.Name, int(k*16*3.6)))
		}
		return
	}
}

// ---------- трос: тянет та машина, в которую сел ----------

// swapTowRoles — сел в машину, которая была на тросе: теперь тянет она, а бывшая тянущая — на тросе.
func (gm *Game) swapTowRoles(i int) {
	s := gm.st
	tw := s.Owned[i]
	tw.Towed = false
	gm.quietSwap = true
	gm.swapProject(i)
	gm.quietSwap = false
	old := s.Owned[i] // бывшая тянущая машина теперь в списке на этом месте
	old.Towed, old.TowRear = true, true
	gm.Msg("Теперь тянет «" + s.Name + "», а «" + old.Name + "» — на тросе")
}
