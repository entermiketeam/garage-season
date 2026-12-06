package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// NPC — сосед Петрович и баба Нюра.
type NPC struct {
	Name    string
	X, Z, H float64
	Path    []V3
	Speed   float64
	Walk    float64
	State   int
	T       float64
	Grandma bool
	Carry   bool
	Home    V3
	HomeH   float64
	Drunk   bool
	Look    *Look
	Hit     float64 // отшатнулся после удара
}

const TNpc = 9

const (
	nbIdle = iota
	nbGoing
	nbFixing
	nbReturning
)

const (
	grHome = iota
	grGoing
	grDropping
	grBack
)

func newNPCs(w *World) (*NPC, *NPC) {
	nb := &NPC{Name: "Сосед Петрович", Speed: 1.5, Home: w.NG.Add(V3{2.2, 0, 3.0}), HomeH: math.Pi / 2}
	nb.X, nb.Z, nb.H = nb.Home.X, nb.Home.Z, nb.HomeH
	gr := &NPC{Name: "Баба Нюра", Speed: 0.9, Grandma: true, Home: w.BH.Add(V3{0, 0, -4.2}), HomeH: math.Pi}
	gr.X, gr.Z, gr.H = gr.Home.X, gr.Home.Z, gr.HomeH
	gr.T = 40 + rand.Float64()*40
	return nb, gr
}

// step — идти по маршруту. Возвращает true, когда маршрут пройден.
func (n *NPC) step(dt float64) bool {
	if len(n.Path) == 0 {
		return true
	}
	t := n.Path[0]
	dx, dz := t.X-n.X, t.Z-n.Z
	d := math.Hypot(dx, dz)
	if d < 0.15 {
		n.Path = n.Path[1:]
		return len(n.Path) == 0
	}
	v := math.Min(n.Speed*dt, d)
	n.X += dx / d * v
	n.Z += dz / d * v
	n.H = math.Atan2(dx, -dz)
	n.Walk += dt * n.Speed * 4
	return false
}

func (n *NPC) pos() V3 { return V3{n.X, 0, n.Z} }

func (gm *Game) playerPos() V3 {
	switch {
	case gm.inCar:
		return V3{gm.car.X, 0, gm.car.Z}
	case gm.onMoped:
		return V3{gm.moped.X, 0, gm.moped.Z}
	case gm.onTruck:
		return V3{gm.truck.X, 0, gm.truck.Z}
	}
	return V3{gm.px, 0, gm.pz}
}

func (gm *Game) carBroken() bool {
	s := gm.st
	return gm.broke || s.P["crankshaft"].Cond <= 0 || s.P["head_gasket"].Cond < 0.3 || s.P["radiator"].Cond < 0.5
}

var neighborLines = []string{
	"Здорово, сосед! Как там твоя «Усатсума»?",
	"Болты тяни как следует, а то колёса по дороге растеряешь!",
	"Бабка опять картошки натаскала — бери сколько хочешь, вон на полу валяется.",
	"Масло проверь перед поездкой. Без масла мотор не жилец.",
	"Если совсем прижмёт — зови, помогу. Но один раз, у меня свой пикап не доделан!",
}

func newDrunk(w *World) *NPC {
	sp := w.MarketC.Add(V3{16.5, 0, 6})
	return &NPC{Name: "Толик", X: sp.X, Z: sp.Z, H: -math.Pi / 2, Home: sp, HomeH: -math.Pi / 2, Drunk: true}
}

func (gm *Game) npcTick(dt float64) {
	s := gm.st
	for _, n := range gm.npcs() {
		n.Hit = math.Max(0, n.Hit-dt*2)
	}
	if gm.drunk != nil {
		gm.drunk.Walk += dt * 1.3 // покачивается
	}
	nb, gr := gm.neighbor, gm.granny
	me := gm.playerPos()
	// ---------- сосед ----------
	switch nb.State {
	case nbIdle:
		nb.Walk = 0
		if !s.NeighborHelped && s.Odo > 2000 && s.In("block") && gm.carBroken() {
			car := gm.car.Pose()
			dst := car.ToWorld(V3{1.7, 0, 0.6})
			if math.Hypot(dst.X-nb.X, dst.Z-nb.Z) > 60 {
				// далеко — приезжает на своём пикапе
				p := car.ToWorld(V3{6, 0, -6})
				nb.X, nb.Z = p.X, p.Z
				gm.Msg("Сосед Петрович примчался на своём пикапе: «Что, сломался? Сейчас поглядим!»")
			} else {
				gm.Msg("Сосед Петрович увидел, что у тебя беда, и идёт помочь")
			}
			nb.Path = []V3{nb.Home.Add(V3{0, 0, -8.5}), dst}
			if math.Hypot(nb.X-nb.Home.X, nb.Z-nb.Home.Z) > 1 {
				nb.Path = []V3{dst}
			}
			nb.State = nbGoing
		}
	case nbGoing:
		if nb.step(dt) {
			nb.State, nb.T = nbFixing, 6
			gm.Msg("Петрович: «Так-так... Держи-ка фонарь. Сейчас всё сделаем.»")
		}
	case nbFixing:
		nb.T -= dt
		nb.Walk += dt * 6 // машет руками
		car := gm.car.Pose()
		nb.H = math.Atan2(car.P.X-nb.X, -(car.P.Z - nb.Z))
		if nb.T <= 0 {
			fixed := gm.neighborFix()
			s.NeighborHelped = true
			gm.Good("Петрович: «Готово! " + fixed + " Дальше сам, сосед — помогаю только раз.»")
			nb.State = nbReturning
			nb.Path = []V3{nb.Home.Add(V3{0, 0, -8.5}), nb.Home}
			if math.Hypot(nb.X-nb.Home.X, nb.Z-nb.Home.Z) > 60 {
				nb.X, nb.Z = nb.Home.X, nb.Home.Z-8.5
			}
		}
	case nbReturning:
		if nb.step(dt) {
			nb.State, nb.H = nbIdle, nb.HomeH
		}
	}
	// болтает, когда подходишь
	gm.npcChat -= dt
	if nb.State == nbIdle && me.Dist2D(nb.pos()) < 3.5 && gm.npcChat <= 0 {
		gm.npcChat = 50
		gm.Msg("Петрович: «" + neighborLines[rand.Intn(len(neighborLines))] + "»")
	}

	// ---------- баба Нюра ----------
	NG := gm.world.NG
	BH := gm.world.BH
	route := []V3{BH.Add(V3{0, 0, -4.5}), NG.Add(V3{0, 0, -7}), NG.Add(V3{1.6, 0, -3}), NG.Add(V3{2.0, 0, 2.2})}
	switch gr.State {
	case grHome:
		gr.Walk = 0
		gr.T -= dt
		if gr.T <= 0 {
			gr.State, gr.Carry = grGoing, true
			gr.Path = append([]V3{}, route...)
			if me.Dist2D(gr.pos()) < 50 {
				gm.Msg("Баба Нюра понесла Петровичу мешок картошки")
			}
		}
	case grGoing:
		if gr.step(dt) {
			gr.State, gr.T = grDropping, 2.5
		}
	case grDropping:
		gr.T -= dt
		if gr.T <= 0 {
			n := gm.dropPotatoes(1 + rand.Intn(3))
			if me.Dist2D(gr.pos()) < 40 && n > 0 {
				gm.Msg("Баба Нюра: «Ой, батюшки... опять картошку рассыпала!»")
			}
			gr.Carry = false
			gr.State = grBack
			for i := len(route) - 2; i >= 0; i-- {
				gr.Path = append(gr.Path, route[i])
			}
			gr.Path = append(gr.Path, gr.Home)
		}
	case grBack:
		if gr.step(dt) {
			gr.State, gr.H = grHome, gr.HomeH
			gr.T = 120 + rand.Float64()*120
		}
	}
}

// dropPotatoes — картошка падает на пол в гараже соседа.
func (gm *Game) dropPotatoes(n int) int {
	s := gm.st
	count := 0
	for id := range s.Items {
		if isPotato(id) {
			count++
		}
	}
	NG := gm.world.NG
	dropped := 0
	for i := 0; i < n && count < 20; i++ {
		s.PotatoN++
		x := NG.X + 1.6 + rand.Float64()*1.8
		if rand.Intn(2) == 0 {
			x = NG.X - 1.6 - rand.Float64()*1.8
		}
		z := NG.Z - 3 + rand.Float64()*6
		s.Items[fmt.Sprintf("potato_%d", s.PotatoN)] = &Item{P: V3{x, potatoSize.Y / 2, z}, Yaw: rand.Float64() * 3}
		count++
		dropped++
	}
	return dropped
}

// neighborFix — что сделал сосед (один раз за игру).
func (gm *Game) neighborFix() string {
	s := gm.st
	cp := gm.car.Pose()
	for _, d := range Parts {
		if s.In(d.ID) && !isGlass(d.ID) { // стекло сосед не склеит — только менять
			s.P[d.ID].Cond = math.Max(s.P[d.ID].Cond, 0.95)
			for i := range s.P[d.ID].Bolts {
				s.P[d.ID].Bolts[i] = d.Turns()
			}
		}
	}
	back := 0
	for pass := 0; pass < 20; pass++ {
		for id, it := range s.Items {
			d, isPart := PartByID[id]
			if !isPart || s.In(id) || it.P.Dist2D(cp.P) > 40 || len(s.MissingReq(id)) > 0 {
				continue
			}
			s.Install(id)
			for i := range s.P[id].Bolts {
				s.P[id].Bolts[i] = d.Turns()
			}
			back++
		}
	}
	s.Oil = math.Max(s.Oil, OilCap*0.9)
	s.Coolant = CoolantCap
	s.Temp = math.Min(s.Temp, 60)
	gm.broke = false
	var parts []string
	parts = append(parts, "Мотор перебрал, болты дотянул")
	if back > 0 {
		parts = append(parts, fmt.Sprintf("поставил на место отвалившиеся детали (%d)", back))
	}
	parts = append(parts, "масло и антифриз долил.")
	return strings.Join(parts, ", ")
}

func (gm *Game) npcAt(o, d V3) (Target, bool) {
	best := Target{Dist: 3}
	ok := false
	for i, n := range gm.npcs() {
		if t, hit := rayBox(o, d, V3{n.X, 0.9, n.Z}, V3{0.3, 0.9, 0.3}); hit && t < best.Dist {
			best, ok = Target{Kind: TNpc, Bolt: i, Dist: t}, true
		}
	}
	return best, ok
}

func (gm *Game) npcs() []*NPC {
	out := []*NPC{gm.neighbor, gm.granny}
	if gm.drunk != nil {
		out = append(out, gm.drunk)
	}
	if gm.client != nil {
		out = append(out, gm.client)
	}
	return out
}

const injectorPrice = 150

func (gm *Game) talkTo(i int) {
	if i == 3 {
		gm.talkClient()
		return
	}
	s := gm.st
	if i == 2 {
		switch {
		case s.DrunkSold:
			lines := []string{"Ик... Спасибо, браток! Инжектор — вещь, не пожалеешь.", "Слышь... а у тебя ещё ничего нет на продажу?", "Я ж его с иномарки снял... ну, почти с иномарки."}
			gm.Msg("Толик: «" + lines[rand.Intn(len(lines))] + "»")
		case !gm.drunkOffered:
			gm.drunkOffered = true
			gm.Msg(fmt.Sprintf("Толик: «Ик... Браток, инжектор надо? Ставится вместо карбюратора, мотор как новый! Отдам за %d марок. Жми R, если берёшь»", injectorPrice))
		case s.Money < injectorPrice:
			gm.Warn(fmt.Sprintf("Толик: «Не, за так не отдам... %d марок неси!»", injectorPrice))
		default:
			s.Money -= injectorPrice
			s.DrunkSold = true
			ps := s.P["injector"]
			ps.Missing, ps.Cond = false, 0.9
			gm.giveToHands("injector")
			gm.snd.Click(4)
			gm.Good(fmt.Sprintf("Купил инжектор у Толика (-%d марок). Он у тебя в руках — вези в гараж (с ним можно сесть в машину или на мопед).", injectorPrice))
			gm.Msg("Инжектор ставится вместо карбюратора: сними карбюратор (и что на нём держится), поставь инжектор и затяни 4 болта")
		}
		return
	}
	if i == 0 {
		gm.Msg("Петрович: «" + neighborLines[rand.Intn(len(neighborLines))] + "»")
		return
	}
	lines := []string{
		"Здравствуй, милок! Петровичу картошечку ношу, своя, рассыпчатая.",
		"Ты бы поел, худой какой! Возьми картошечки у Петровича.",
		"Ох, спина моя... Мешок-то тяжёлый.",
	}
	gm.Msg("Баба Нюра: «" + lines[rand.Intn(len(lines))] + "»")
}

// ---------- картошка ----------

var potatoSize = V3{0.08, 0.06, 0.09}

func isPotato(id string) bool { return strings.HasPrefix(id, "potato_") }

// isLoose — предмет, который не является деталью машины.
func isLoose(id string) bool {
	return isCanister(id) || isPotato(id) || isOrder(id) || isRope(id) || isSpray(id) || isRod(id) || isCarp(id) || isSponge(id) || isBucket(id) || isGarageSign(id)
}

// ---------- отрисовка ----------

func (gm *Game) drawRoofs() {
	for _, r := range gm.world.Roofs {
		r.Col = snowy(r.Col, 0.9)
		c := r.C
		y0, y1 := 2.7, 3.9
		x0, x1 := c.X-r.HW-0.4, c.X+r.HW+0.4
		z0, z1 := c.Z-r.HD-0.5, c.Z+r.HD+0.5
		quad(V3{x0, y0, z0}, V3{x1, y0, z0}, V3{x1, y1, c.Z}, V3{x0, y1, c.Z}, r.Col)
		quad(V3{x0, y0, z1}, V3{x1, y0, z1}, V3{x1, y1, c.Z}, V3{x0, y1, c.Z}, shade(r.Col, 0.8))
		tri(V3{c.X - r.HW - 0.2, y0, c.Z - r.HD - 0.2}, V3{c.X - r.HW - 0.2, y0, c.Z + r.HD + 0.2}, V3{c.X - r.HW - 0.2, y1, c.Z}, r.Wall)
		tri(V3{c.X + r.HW + 0.2, y0, c.Z - r.HD - 0.2}, V3{c.X + r.HW + 0.2, y0, c.Z + r.HD + 0.2}, V3{c.X + r.HW + 0.2, y1, c.Z}, r.Wall)
	}
}

// punch — удар кулаком (левая кнопка с пустыми руками).
func (gm *Game) punch() {
	gm.punchT = 0.3
	gm.snd.Click(2)
	o, d := gm.camRay()
	if nt, ok := gm.npcAt(o, d); ok && nt.Dist < 1.5 {
		n := gm.npcs()[nt.Bolt]
		n.Hit = 1
		// отшатнулся назад от игрока
		dx, dz := n.X-gm.px, n.Z-gm.pz
		if l := math.Hypot(dx, dz); l > 0 {
			n.X += dx / l * 0.35
			n.Z += dz / l * 0.35
		}
		gm.snd.Click(6)
		lines := [][]string{
			{"Петрович: «Эй! Ты чего дерёшься?! Я ж тебе помогаю!»", "Петрович: «Совсем в гараже угорел? Иди проветрись!»"},
			{"Баба Нюра: «Ах ты хулиган! Вот я тебя полотенцем!»", "Баба Нюра: «Ой, батюшки! Совсем молодёжь распустилась!»"},
			{"Толик: «Ик... За что?..»", "Толик: «Ой... всё, всё, ухожу... никуда не ухожу»"},
		}
		l := lines[nt.Bolt]
		gm.Warn(l[rand.Intn(len(l))])
		return
	}
	if ct, ok := gm.carAt(o, d); ok && ct.Dist < 1.6 {
		gm.snd.Click(6)
		gm.Warn("Бум! Кулаком по железу — больно...")
	}
}
