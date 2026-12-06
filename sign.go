package main

import (
	"image/color"
	"math"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Вывеска автосервиса над воротами гаража — настоящая крашеная доска с надписью.
//   - Висит — во двор приезжают клиенты с поломками (jobs.go, clientTick).
//   - R по висящей вывеске — аккуратно снять её с рамки: клиенты больше не приезжают, а тот,
//     что ждёт во дворе, забирает свою машину (какая есть) и уезжает. Вывеска — в руках
//     (если руки заняты — прислонена к стене гаража у ворот).
//   - Снятую вывеску можно взять (ЛКМ), поставить где угодно (ПКМ) и повесить обратно: с ней
//     в руках R по пустой рамке над воротами.

const signID = "garage_sign"

var (
	signSize = V3{2.4, 0.5, 0.04}
	signCol  = color.RGBA{40, 90, 160, 255}
)

func isGarageSign(id string) bool { return id == signID }

// signText — надпись на вывеске.
func signText(s *State) string {
	name := s.SignName
	if name == "" {
		name = "Чарлисон"
	}
	return "АВТОСЕРВИС «" + strings.ToUpper(name) + "»"
}

// signPose — вывеска на рамке над воротами, надписью во двор (на север).
func (w *World) signPose() Pose {
	G := w.G
	return Pose{P: V3{G.X - 1.0, 3.0, G.Z - 5.95 - signSize.Z/2}, A: math.Pi}
}

// signRestSpot — куда прислонить снятую вывеску, если руки заняты: к стене гаража слева от ворот.
func (w *World) signRestSpot() V3 {
	G := w.G
	return V3{G.X - 3.82, signSize.Y / 2, G.Z - 5.7 - signSize.Z/2 - 0.01}
}

// useSign — R по месту для вывески над воротами.
func (gm *Game) useSign() {
	s := gm.st
	switch {
	case gm.netGuest():
		gm.Warn("В гостях вывеску трогает только хозяин")
	case s.SignUp:
		gm.takeSign()
	case isGarageSign(gm.held):
		gm.hangSign()
	case s.Items[signID] != nil:
		gm.Msg("Вывеска стоит там, где ты её оставил: возьми её (ЛКМ) и с ней в руках R по рамке — повесить")
	default:
		gm.hangSign() // первый раз (или старую выбросил) — новая вывеска
	}
}

// takeSign — аккуратно снять вывеску: клиенты больше не приезжают.
func (gm *Game) takeSign() {
	s := gm.st
	s.SignUp = false
	gm.snd.Click(4)
	left := gm.clientLeaves()
	if gm.held == "" {
		gm.held = signID
		gm.Good("Ты аккуратно снял вывеску — клиенты больше не приедут. ПКМ — поставить, R по рамке над воротами — повесить обратно")
	} else {
		s.Items[signID] = &Item{P: gm.world.signRestSpot(), Yaw: math.Pi}
		gm.Good("Ты аккуратно снял вывеску и прислонил её к стене у ворот — клиенты больше не приедут")
	}
	if left != "" {
		gm.Msg(left)
	}
}

// hangSign — повесить вывеску на рамку: клиенты снова приезжают.
func (gm *Game) hangSign() {
	s := gm.st
	s.SignUp = true
	if s.SignName == "" {
		s.SignName = "Чарлисон"
	}
	if isGarageSign(gm.held) {
		gm.held = ""
	}
	delete(s.Items, signID)
	gm.clientT = 30
	gm.snd.Click(4)
	gm.Good("Ты повесил вывеску «Автосервис «" + s.SignName + "»»! Скоро во двор начнут приезжать клиенты с поломками.")
}

// clientLeaves — автосервис закрылся: клиент забирает свою машину (какая есть) и уезжает.
// Возвращает, что он сказал ("" — клиента не было).
func (gm *Game) clientLeaves() string {
	s := gm.st
	cd, idx := gm.customerCar()
	if cd == nil {
		return ""
	}
	if idx == -1 {
		// машина клиента — текущая: сначала возвращаемся к своей (той, что ближе всех)
		own, best := -1, 1e18
		for i, c := range s.Owned {
			if d := math.Hypot(c.CarX-gm.px, c.CarZ-gm.pz); !c.Customer && d < best {
				own, best = i, d
			}
		}
		if own < 0 {
			return "" // своей машины нет — клиент подождёт, пока доделаешь (почти не бывает)
		}
		gm.quietSwap = true
		gm.swapProject(own)
		gm.quietSwap = false
		if cd, idx = gm.customerCar(); idx < 0 {
			return ""
		}
	}
	s.Owned = append(s.Owned[:idx], s.Owned[idx+1:]...)
	gm.client = nil
	return cd.Client + ": «Закрылись? Ну и ладно, починю в другом месте» — забрал свою машину и уехал"
}

// signHint — подсказка у рамки над воротами.
func (gm *Game) signHint() []string {
	s := gm.st
	switch {
	case s.SignUp:
		return []string{"Вывеска «Автосервис «" + s.SignName + "»»", "Клиенты приезжают во двор · R — аккуратно снять вывеску (клиенты перестанут приезжать)"}
	case isGarageSign(gm.held):
		return []string{"Место для вывески", "R — повесить вывеску обратно (клиенты снова начнут приезжать)"}
	case s.Items[signID] != nil:
		return []string{"Место для вывески", "Вывеска снята — принеси её сюда и нажми R, чтобы повесить обратно"}
	}
	return []string{"Место для вывески", "R — повесить вывеску «Автосервис «Чарлисон»» и работать механиком"}
}

// ---------- отрисовка ----------

var signTex = map[string]rl.RenderTexture2D{}

// signTexture — надпись вывески (белые буквы по синей краске); создаётся до 3D-прохода.
func signTexture(text string) (rl.RenderTexture2D, bool) {
	if t, ok := signTex[text]; ok {
		return t, true
	}
	if fontBold.Texture.ID == 0 {
		return rl.RenderTexture2D{}, false // шрифты ещё не загружены
	}
	const size, h = 76.0, 112
	tw := float64(rl.MeasureTextEx(fontBold, text, size, 0).X)
	t := rl.LoadRenderTexture(int32(tw+64), h)
	rl.BeginTextureMode(t)
	rl.ClearBackground(signCol)
	rl.DrawTextEx(fontBold, text, rl.NewVector2(32, float32(h-size)/2), size, 0, color.RGBA{246, 246, 240, 255})
	rl.EndTextureMode()
	rl.SetTextureFilter(t.Texture, rl.FilterBilinear)
	signTex[text] = t
	return t, true
}

// warmSignTexture — надпись вывески готовится до 3D-прохода (создание текстуры посреди кадра
// сбивает матрицы камеры).
func (gm *Game) warmSignTexture() {
	if gm.st.SignUp || isGarageSign(gm.held) || gm.st.Items[signID] != nil {
		signTexture(tr(signText(gm.st)))
	}
}

// drawSignModel — доска вывески: крашеная, со скруглёнными кромками, надпись спереди (+Z),
// по краям — головки шурупов.
func (gm *Game) drawSignModel(hl bool) {
	col, k := signCol, 1.0
	if hl {
		k = 1.22
	}
	h := signSize.Half()
	withMat(matPaint, 0.12, func() {
		rbox(V3{}, signSize, 0.014, shade(col, k))
	})
	withMat(matSteel, 0.1, func() {
		for _, x := range []float64{-h.X + 0.07, h.X - 0.07} {
			drawCyl(V3{x, 0, h.Z + 0.002}, 'z', 0.013, 0.005, shade(color.RGBA{196, 198, 202, 255}, k), 10)
		}
	})
	t, ok := signTexture(tr(signText(gm.st)))
	if !ok {
		return
	}
	// надпись — по центру, с полями; пропорции текстуры сохраняются
	tw, th := float64(t.Texture.Width), float64(t.Texture.Height)
	sc := math.Min((signSize.X-0.26)/tw, (signSize.Y-0.06)/th)
	x, y, z := float32(tw*sc/2), float32(th*sc/2), float32(h.Z+0.0015)
	c := shade(color.RGBA{255, 255, 255, 255}, k)
	glDraw(func() {
		rl.SetTexture(t.Texture.ID)
		rl.Begin(rl.Quads)
		rl.Color4ub(c.R, c.G, c.B, 255)
		rl.Normal3f(0, 0, 1)
		// текстура из RenderTexture перевёрнута: верх надписи — v=1
		rl.TexCoord2f(0, 1)
		rl.Vertex3f(-x, y, z)
		rl.TexCoord2f(0, 0)
		rl.Vertex3f(-x, -y, z)
		rl.TexCoord2f(1, 0)
		rl.Vertex3f(x, -y, z)
		rl.TexCoord2f(1, 1)
		rl.Vertex3f(x, y, z)
		rl.End()
		rl.SetTexture(0)
	})
}

// drawSignOnWall — рамка над воротами и вывеска на ней (если висит).
func (gm *Game) drawSignOnWall(f Fixture, hl bool) {
	k := 1.0
	if hl && !gm.st.SignUp {
		k = 1.25
	}
	// рамка — две стальные полосы на кронштейнах (на них вывеска и висит)
	bar := shade(color.RGBA{120, 120, 120, 255}, k)
	withMat(matSteel, 0.3, func() {
		rboxMM(f.Min, V3{f.Max.X, f.Min.Y + 0.04, f.Max.Z}, 0.006, bar)
		rboxMM(V3{f.Min.X, f.Max.Y - 0.04, f.Min.Z}, f.Max, 0.006, bar)
	})
	if !gm.st.SignUp {
		return
	}
	pushPose(gm.world.signPose())
	gm.drawSignModel(hl)
	mPop()
}

// drawSignHands — снятую вывеску несёшь в правой руке за верхнюю кромку, как доску: она
// висит у бедра и уходит вперёд-вниз, надписью к тебе, и не закрывает дорогу.
func (gm *Game) drawSignHands(o, f, r, u, shR V3, bob float64) {
	V := func(x, y, z float64) V3 { return o.Add(r.Mul(x)).Add(u.Mul(y)).Add(f.Mul(z)) }
	la := f.Mul(0.97).Add(r.Mul(0.05)).Add(u.Mul(-0.08)).Norm() // ось доски: вперёд и чуть вниз
	n0 := r.Mul(-1)
	n0 = n0.Sub(la.Mul(n0.Dot(la))).Norm()
	up := cross3(la, n0).Norm()
	if up.Dot(u) < 0 {
		up = up.Mul(-1)
	}
	const tilt = 0.65 // лицевой стороной чуть вверх — к глазам
	bz := n0.Mul(math.Cos(tilt)).Add(up.Mul(math.Sin(tilt))).Norm()
	bx := la.Mul(-1)
	by := cross3(bz, bx).Norm()
	hand := V(0.4, -0.36-bob, 0.55)
	// рука держит верхнюю кромку ближе к заднему концу доски
	cen := hand.Sub(bx.Mul(0.45)).Sub(by.Mul(signSize.Y/2 + 0.01))
	toolFrame(cen, bx, by, bz, func() { gm.drawSignModel(false) })
	drawArm(shR, hand, u.Mul(-1).Add(la.Mul(0.5)).Norm(), r, 1, 0.9)
}
