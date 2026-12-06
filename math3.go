package main

import "math"

type V3 struct{ X, Y, Z float64 }

func v3(x, y, z float64) V3   { return V3{x, y, z} }
func (a V3) Add(b V3) V3      { return V3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a V3) Sub(b V3) V3      { return V3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a V3) Mul(k float64) V3 { return V3{a.X * k, a.Y * k, a.Z * k} }
func (a V3) Dot(b V3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a V3) Len() float64     { return math.Sqrt(a.Dot(a)) }
func (a V3) Half() V3         { return a.Mul(0.5) }
func (a V3) Norm() V3 {
	l := a.Len()
	if l == 0 {
		return a
	}
	return a.Mul(1 / l)
}
func (a V3) Dist2D(b V3) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }

// Pose — положение и повороты. Порядок применения: наклон Pt (вокруг локальной X,
// петли капота и багажника), затем крен R (вокруг Z, стенд двигателя),
// затем рысканье A (вокруг вертикали, как rlgl Rotatef по Y).
type Pose struct {
	P  V3
	A  float64 // рысканье
	R  float64 // крен вокруг Z
	Pt float64 // наклон вокруг X
}

func rotX(l V3, a float64) V3 {
	c, s := math.Cos(a), math.Sin(a)
	return V3{l.X, l.Y*c - l.Z*s, l.Y*s + l.Z*c}
}
func rotZ(l V3, a float64) V3 {
	c, s := math.Cos(a), math.Sin(a)
	return V3{l.X*c - l.Y*s, l.X*s + l.Y*c, l.Z}
}
func rotY(l V3, a float64) V3 {
	c, s := math.Cos(a), math.Sin(a)
	return V3{l.X*c + l.Z*s, l.Y, -l.X*s + l.Z*c}
}

func (p Pose) Rot(l V3) V3 {
	if p.Pt != 0 {
		l = rotX(l, p.Pt)
	}
	if p.R != 0 {
		l = rotZ(l, p.R)
	}
	return rotY(l, p.A)
}
func (p Pose) InvRot(w V3) V3 {
	l := rotY(w, -p.A)
	if p.R != 0 {
		l = rotZ(l, -p.R)
	}
	if p.Pt != 0 {
		l = rotX(l, -p.Pt)
	}
	return l
}
func (p Pose) ToWorld(l V3) V3 { return p.P.Add(p.Rot(l)) }
func (p Pose) ToLocal(w V3) V3 { return p.InvRot(w.Sub(p.P)) }

// Then — составная поза: дочерняя поза в координатах родителя.
// Корректно, когда у родителя только рысканье (или у ребёнка нет поворотов).
func (p Pose) Then(child Pose) Pose {
	return Pose{P: p.ToWorld(child.P), A: p.A + child.A, R: p.R + child.R, Pt: p.Pt + child.Pt}
}

// Hinge — поворот вокруг оси, проходящей через точку h (в координатах родителя).
func (p Pose) Hinge(h V3, yaw, pitch float64) Pose {
	return p.Then(Pose{P: h, A: yaw, Pt: pitch}).Then(Pose{P: h.Mul(-1)})
}

// carPose — поза машины по её 2D-координатам (h — курс, 0 = на север, -Z).
func carPose(x, z, h float64) Pose { return Pose{P: V3{x, 0, z}, A: math.Pi - h} }

// rayBox — пересечение луча (в локальных координатах) с AABB.
func rayBox(o, d, c, half V3) (float64, bool) {
	tmin, tmax := -1e18, 1e18
	oc := [3]float64{o.X, o.Y, o.Z}
	dc := [3]float64{d.X, d.Y, d.Z}
	lo := [3]float64{c.X - half.X, c.Y - half.Y, c.Z - half.Z}
	hi := [3]float64{c.X + half.X, c.Y + half.Y, c.Z + half.Z}
	for i := 0; i < 3; i++ {
		if math.Abs(dc[i]) < 1e-12 {
			if oc[i] < lo[i] || oc[i] > hi[i] {
				return 0, false
			}
			continue
		}
		t1 := (lo[i] - oc[i]) / dc[i]
		t2 := (hi[i] - oc[i]) / dc[i]
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		tmin = math.Max(tmin, t1)
		tmax = math.Min(tmax, t2)
		if tmin > tmax {
			return 0, false
		}
	}
	if tmax < 0 {
		return 0, false
	}
	if tmin < 0 {
		return 0, true
	}
	return tmin, true
}

// rayPoseBox — луч в мировых координатах против коробки в позе.
func rayPoseBox(o, d V3, p Pose, c, half V3) (float64, bool) {
	return rayBox(p.ToLocal(o), p.InvRot(d), c, half)
}
