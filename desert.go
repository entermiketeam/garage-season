package main

import (
	"image/color"
	"math"
	"math/rand"
	"os"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Пустыня: песок с барханами, кактусы, сухие кусты, камни, столовые горы на горизонте,
// градиентное небо, солнце и дымка вдали (шейдер тумана).

const (
	TreeSaguaro = iota // высокий кактус с «руками»
	TreeBarrel         // круглый кактус-бочка
	TreeBush           // сухой куст перекати-поле
	TreeRock           // камень
)

var (
	sandCol    = color.RGBA{214, 184, 136, 255}
	horizonCol = color.RGBA{206, 216, 222, 255}
	skyTopCol  = color.RGBA{64, 128, 205, 255}
	cactusCol  = color.RGBA{72, 120, 64, 255}
)

type Mesa struct {
	X, Z, R, H float64
	Col        color.RGBA
}

func genMesas(rng *rand.Rand) []Mesa {
	var out []Mesa
	for i := 0; i < 34; i++ {
		a := float64(i)/34*2*math.Pi + rng.Float64()*0.12
		r := 1050 + rng.Float64()*500
		out = append(out, Mesa{math.Cos(a) * r, math.Sin(a) * r, 50 + rng.Float64()*120, 40 + rng.Float64()*110,
			color.RGBA{uint8(170 + rng.Intn(40)), uint8(95 + rng.Intn(30)), uint8(60 + rng.Intn(25)), 255}})
	}
	return out
}

// hash01 — псевдослучайное число для клетки сетки (детерминированное).
func hash01(x, z int) float64 {
	h := uint32(x*73856093) ^ uint32(z*19349663)
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return float64(h&0xffff) / 65535
}

// drawSky — небо: градиент от синего к выцветшему горизонту и солнце.
func drawSky(hour float64) {
	w, h := int32(ScreenW), int32(ScreenH)
	top, hor := skyColors(hour)
	rl.DrawRectangleGradientV(0, 0, w, h*55/100, top, hor)
	rl.DrawRectangle(0, h*55/100, w, h-h*55/100, hor)
	if d := daylight(hour); d < 0.7 {
		// звёзды (за тучами их не видно)
		a := uint8(clamp((0.7-d)/0.25, 0, 1) * 200 * (1 - gloomNow))
		for i := 0; i < 160; i++ {
			x := int32(hash01(i, 7) * float64(w))
			y := int32(hash01(i, 13) * float64(h) * 0.5)
			rl.DrawRectangle(x, y, 2, 2, color.RGBA{255, 255, 240, a})
		}
	}
}

// drawDesertGround — земля: газоны внутри Белграда, лоскуты полей за городом, под снегом — белая.
func (gm *Game) drawDesertGround(camP V3) {
	const cell = 24.0
	cx, cz := int(math.Floor(camP.X/cell)), int(math.Floor(camP.Z/cell))
	n := 16
	// каньоны рядом: клетки вокруг них рисуют они сами, а в подложке под ними — дыры
	act := gm.world.activeCanyons(camP)
	// сначала клетки рядом, потом подложка до горизонта: где клетки уже нарисованы,
	// видеокарта не тратит время на подложку под ними (порядок — ради скорости)
	defer func() {
		if len(act) > 0 {
			gm.drawFarGround(camP, act, cx, cz, n)
			return
		}
		glDraw(func() {
			rl.DrawPlane(rl.NewVector3(float32(camP.X), -0.02, float32(camP.Z)), rl.NewVector2(5000, 5000), snowy(grassCol, 0.9))
		})
	}()
	defer gm.drawCanyons(act)
	for i := -n; i <= n; i++ {
		for j := -n; j <= n; j++ {
			x, z := cx+i, cz+j
			if len(act) > 0 && gm.world.canyonCellOwned(act, x, z) {
				continue
			}
			v := hash01(x, z)
			// крупные пятна + мелкая рябь
			big := 0.5 + 0.5*math.Sin(float64(x)*0.37+math.Cos(float64(z)*0.23)*2)
			k := 0.94 + 0.08*big + 0.04*v
			cxm, czm := (float64(x)+0.5)*cell, (float64(z)+0.5)*cell
			col := snowy(shade(gm.world.tileColor(cxm, czm, gm.world.groundColor(cxm, czm)), k), 0.92)
			x0, z0 := float64(x)*cell, float64(z)*cell
			quad(V3{x0, -0.012, z0}, V3{x0, -0.012, z0 + cell}, V3{x0 + cell, -0.012, z0 + cell}, V3{x0 + cell, -0.012, z0}, col)
		}
	}
}

func (gm *Game) drawMesas() {
	for _, m := range gm.mesas {
		cylEx(rv(V3{m.X, -1, m.Z}), rv(V3{m.X, m.H * 0.75, m.Z}), float32(m.R*1.15), float32(m.R), 9, m.Col)
		cylEx(rv(V3{m.X, m.H * 0.75, m.Z}), rv(V3{m.X, m.H, m.Z}), float32(m.R), float32(m.R*0.92), 9, shade(m.Col, 1.12))
		cylEx(rv(V3{m.X, m.H * 0.35, m.Z}), rv(V3{m.X, m.H * 0.38, m.Z}), float32(m.R*1.11), float32(m.R*1.1), 9, shade(m.Col, 0.8))
	}
}

// drawFlora — кактусы, кусты и камни.
func drawFlora(t Tree) {
	if !inView(V3{t.X, t.H / 2, t.Z}, math.Max(t.H, t.R)+1.5) {
		return
	}
	defer func(old bool) { lodFar = old }(lodFar)
	lodFar = farFrom(V3{t.X, 0, t.Z}, 45)
	if t.Kind == TreeBush {
		deferWire(V3{t.X, 0.45, t.Z}, 0.55, color.RGBA{150, 128, 80, 255})
	}
	cachedGeom(floraKey{t.X, t.Z, lodFar, snowQ()}, func() { drawFloraGeom(t) })
}

type floraKey struct {
	x, z float64
	far  bool
	snow int
}

// drawFloraGeom — сама геометрия растения (кэшируется: растения не двигаются).
func drawFloraGeom(t Tree) {
	switch t.Kind {
	case TreeSaguaro:
		h := t.H
		c := shade(cactusCol, 0.9+0.2*hash01(int(t.X), int(t.Z)))
		cylEx(rv(V3{t.X, 0, t.Z}), rv(V3{t.X, h, t.Z}), 0.32, 0.27, 8, c)
		sphere(rv(V3{t.X, h, t.Z}), 0.27, c)
		for k, sd := range []float64{1, -1} {
			if hash01(int(t.X)+k, int(t.Z)) < 0.25 {
				continue
			}
			a := t.R + float64(k)*math.Pi
			dx, dz := math.Cos(a)*sd, math.Sin(a)*sd
			y0 := h * (0.38 + 0.12*float64(k))
			e := V3{t.X + dx*1.0, y0, t.Z + dz*1.0}
			cylEx(rv(V3{t.X, y0, t.Z}), rv(e), 0.2, 0.2, 7, c)
			top := V3{e.X, y0 + h*0.32, e.Z}
			cylEx(rv(e), rv(top), 0.2, 0.18, 7, c)
			sphere(rv(top), 0.18, c)
		}
	case TreeBarrel:
		c := shade(cactusCol, 1.05)
		sphere(rv(V3{t.X, 0.35, t.Z}), 0.45, c)
		sphere(rv(V3{t.X, 0.78, t.Z}), 0.1, color.RGBA{230, 90, 110, 255}) // цветок
	case TreeBush:
		c := color.RGBA{150, 128, 80, 255}
		sphere(rv(V3{t.X, 0.35, t.Z}), 0.32, shade(c, 0.8))
	default:
		drawBiomeFlora(t)
	case TreeRock:
		c := color.RGBA{165, 120, 88, 255}
		drawBoxMM(V3{t.X - t.R, 0, t.Z - t.R*0.8}, V3{t.X + t.R, t.H, t.Z + t.R*0.8}, c)
		drawBoxMM(V3{t.X - t.R*0.6, t.H, t.Z - t.R*0.5}, V3{t.X + t.R*0.5, t.H * 1.35, t.Z + t.R*0.4}, shade(c, 1.1))
	}
}

// drawShadowBlob — мягкая тень под машиной (прямоугольник с размытым краем). В каньоне —
// на его дне или спуске (и под летящей в провал машиной — внизу).
func drawShadowBlob(p Pose, hx, hz float64) {
	deep := curWorld != nil && curWorld.nearCanyon(p.P.X, p.P.Z, 6)
	for i, k := range []float64{1.12, 1.0} {
		a := uint8(40 + 30*i)
		c := p.ToWorld(V3{-hx * k, 0, -hz * k})
		d := p.ToWorld(V3{hx * k, 0, -hz * k})
		e := p.ToWorld(V3{hx * k, 0, hz * k})
		f := p.ToWorld(V3{-hx * k, 0, hz * k})
		y := 0.012 + 0.002*float64(i)
		c.Y, d.Y, e.Y, f.Y = y, y, y, y
		if deep {
			for _, q := range []*V3{&c, &d, &e, &f} {
				q.Y = y - curWorld.canyonDepth(q.X, q.Z)
			}
		}
		quad(c, d, e, f, color.RGBA{40, 30, 20, a})
	}
}

// ---------- шейдер тумана ----------

const fogVS = `#version 330
in vec3 vertexPosition;
in vec2 vertexTexCoord;
in vec4 vertexColor;
in vec4 vertexNormal;  // нормаль + код материала
in vec4 vertexTangent; // локальная точка (система координат детали)
uniform mat4 mvp;
uniform mat4 matModel; // перенос сетки детали (для остального — единичная)
uniform vec4 meshTint; // подкраска сетки (износ, грязь, подсветка) — сетку не надо строить заново
out vec2 fragTexCoord;
out vec4 fragColor;
out vec3 fragPos;
out vec3 fragNormal;
out vec3 fragLocal;
flat out int fragCode;
void main() {
    fragTexCoord = vertexTexCoord;
    fragColor = vertexColor*meshTint;
    vec4 wp = matModel*vec4(vertexPosition, 1.0);
    fragPos = wp.xyz;
    fragNormal = mat3(matModel)*vertexNormal.xyz;
    fragCode = int(floor(vertexNormal.w*127.0 + 0.5));
    fragLocal = vertexTangent.xyz;
    gl_Position = mvp*wp;
}`

// fogFS — свет, материалы (узоры по локальным координатам детали), дымка.
const fogFS = `#version 330
in vec2 fragTexCoord;
in vec4 fragColor;
in vec3 fragPos;
in vec3 fragNormal;
in vec3 fragLocal;
flat in int fragCode;
uniform sampler2D texture0;
uniform vec4 colDiffuse;
uniform vec3 camPos;
uniform vec3 fogColor;
uniform vec3 skyTop;
uniform float daylight;
uniform vec3 sunDir;
uniform float under;    // камера под водой: мутная вода вместо дымки
uniform vec3 underColor;
uniform float time;
uniform float haze;     // метель, ливень: мгла, видно недалеко (0 — ясно, 1 — метель)
uniform float overcast; // тучи: солнце еле пробивается, всё темнее (0 — ясно, 1 — сплошные тучи)
out vec4 finalColor;

float hash(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx)*0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y)*p3.z);
}
float vnoise(vec2 p) {
    vec2 i = floor(p), f = fract(p);
    f = f*f*(3.0 - 2.0*f);
    return mix(mix(hash(i), hash(i + vec2(1, 0)), f.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), f.x), f.y);
}
float hash3(vec3 p) {
    p = fract(p*0.1031);
    p += dot(p, p.zyx + 31.32);
    return fract((p.x + p.y)*p.z);
}
float vnoise3(vec3 p) {
    vec3 i = floor(p), f = fract(p);
    f = f*f*(3.0 - 2.0*f);
    return mix(mix(mix(hash3(i), hash3(i + vec3(1, 0, 0)), f.x), mix(hash3(i + vec3(0, 1, 0)), hash3(i + vec3(1, 1, 0)), f.x), f.y),
               mix(mix(hash3(i + vec3(0, 0, 1)), hash3(i + vec3(1, 0, 1)), f.x), mix(hash3(i + vec3(0, 1, 1)), hash3(i + vec3(1, 1, 1)), f.x), f.y), f.z);
}
float fbm3(vec3 p) { return vnoise3(p)*0.5 + vnoise3(p*2.03 + 7.1)*0.3 + vnoise3(p*4.07 + 3.3)*0.2; }

// ржавчина: рыжие и тёмно-бурые пятна
vec3 rustCol(vec3 p) {
    float a = fbm3(p*9.0);
    return mix(vec3(0.24, 0.13, 0.07), vec3(0.50, 0.27, 0.12), a)*(0.8 + 0.35*vnoise3(p*55.0));
}

// envCol — что отражается: небо сверху, земля снизу
vec3 envCol(vec3 r) {
    vec3 sky = mix(fogColor, skyTop, clamp(r.y*1.8, 0.0, 1.0));
    vec3 ground = vec3(0.30, 0.28, 0.24)*(0.35 + 0.65*daylight);
    return mix(ground, sky, smoothstep(-0.10, 0.06, r.y));
}

// uvFor — плоские координаты для узора по самой «развёрнутой» оси
vec2 uvFor(vec3 p, vec3 n) {
    vec3 a = abs(n);
    if (a.x > a.y && a.x > a.z) return p.zy;
    if (a.y > a.z) return p.xz;
    return p.xy;
}

void main() {
    vec4 t = texture(texture0, fragTexCoord)*colDiffuse*fragColor;
    vec3 base = t.rgb;
    float alpha = t.a;
    vec3 toCam = camPos - fragPos;
    float dist3 = length(toCam);
    vec3 v = toCam/max(dist3, 1e-4);
    // нормаль грани — из производных позиции
    vec3 fn = normalize(cross(dFdx(fragPos), dFdy(fragPos)));
    if (dot(fn, toCam) < 0.0) fn = -fn;
    float dist = length(toCam.xz);
    // код материала: >= 0 — старая геометрия (грани уже затенены), < 0 — гладкая
    int code = fragCode;
    float nl = length(fragNormal);
    bool raw = code < 0;
    if (raw) code = -code - 1;
    if (code >= 112) { code = 0; raw = false; }   // вершины raylib без материала
    if (nl < 0.1) raw = false;                     // плоская геометрия: нормаль грани
    int mat = code - (code/16)*16;
    float wear = float(code/16)/6.0;
    vec3 n = fn;
    if (raw) {
        n = fragNormal/nl;
        if (dot(n, fn) < 0.0) n = -n;
    }
    vec3 lp = fragLocal;
    float fine = clamp(1.0 - dist3/22.0, 0.0, 1.0);  // мелкий узор — только вблизи
    float mid = clamp(1.0 - dist3/70.0, 0.0, 1.0);
    float spec = 0.0, sPow = 16.0, refl = 0.0, glow = 0.0;
    // зерно песка и асфальта: земля не плоская заливка
    if (mat == 0 && fragPos.y < -0.005 && n.y > 0.9) {
        float fade = clamp(1.0 - dist/160.0, 0.0, 1.0);
        float broad = vnoise(fragPos.xz*0.18)*0.6 + vnoise(fragPos.xz*0.9)*0.4;
        float fn2 = fade > 0.0 ? vnoise(fragPos.xz*6.0) : 0.5;
        base *= 1.0 + ((broad - 0.5)*0.16 + (fn2 - 0.5)*0.09*fade);
    }
    if (mat == 1 || mat == 2) {
        // лак: блик и отражение неба; износ — выцветание и ржавчина
        float rust = 0.0;
        if (wear > 0.01 && dist3 < 90.0) {
            // ржавеет снизу (пороги, низ дверей, арки) и на горизонтальном (капот, крыша — от солнца и воды)
            float r = fbm3(lp*4.5) + 0.22*vnoise3(lp*21.0) - 0.12 + 0.2*(0.5 - clamp(lp.y, 0.0, 1.4)) + 0.08*max(n.y, 0.0);
            float th = 0.92 - 0.42*wear;
            rust = smoothstep(th, th + 0.08, r);
            float edge = smoothstep(th - 0.07, th, r)*(1.0 - rust);
            base *= 1.0 - edge*0.35;                                          // вздулась краска
            if (rust > 0.0) base = mix(base, rustCol(lp), rust);
        }
        base = mix(base, base*0.78 + vec3(0.07), wear*0.45);                 // выгорела
        if (fine > 0.0) base *= 1.0 + (vnoise3(lp*160.0) - 0.5)*0.04*fine;   // «апельсиновая корка»
        float gl = (1.0 - rust)*(1.0 - 0.75*wear);
        spec = 0.55*gl; sPow = 70.0; refl = 0.10*gl;
        if (mat == 2) {
            float fl = hash3(floor(lp*700.0));
            spec += fl > 0.9 ? 0.9*gl*fine : 0.0; refl += 0.06*gl;
        }
    } else if (mat == 3) {
        // хром: зеркало; износ — точки коррозии
        float pit = (wear > 0.01 && dist3 < 40.0) ? smoothstep(0.75 - 0.3*wear, 0.8 - 0.3*wear, fbm3(lp*30.0)) : 0.0;
        base = mix(base, vec3(0.95), 0.25);
        if (pit > 0.0) base = mix(base, rustCol(lp)*0.8, pit);
        spec = 1.1*(1.0 - pit); sPow = 90.0; refl = 0.72*(1.0 - pit) - 0.25*wear;
    } else if (mat == 4) {
        // сталь, алюминий: шлифовка
        if (fine > 0.0) {
            float br = vnoise3(lp*vec3(6.0, 6.0, 260.0)) + vnoise3(lp*vec3(260.0, 6.0, 6.0));
            base *= 1.0 + 0.08*(br - 1.0)*fine;
        }
        float rust = (wear > 0.01 && dist3 < 40.0) ? smoothstep(0.85 - 0.45*wear, 0.95 - 0.45*wear, fbm3(lp*7.0)) : 0.0;
        base = mix(base, base*0.6 + vec3(0.05, 0.035, 0.02), wear*0.3); // грязь и масло
        if (rust > 0.0) base = mix(base, rustCol(lp), rust);
        spec = 0.45*(1.0 - rust)*(1.0 - 0.6*wear); sPow = 30.0; refl = 0.14*(1.0 - rust)*(1.0 - 0.6*wear);
    } else if (mat == 5) {
        // литьё: шероховатость и рельеф зерна
        // мелкое зерно песчаной формы и крупные пятна — без «гранита»
        if (fine > 0.0) {
            float g = vnoise3(lp*320.0)*0.5 + vnoise3(lp*28.0)*0.5;
            base *= 1.0 + 0.12*(g - 0.5)*fine;
            vec3 b = vec3(vnoise3(lp*160.0 + 1.7), vnoise3(lp*160.0 + 5.3), vnoise3(lp*160.0 + 9.1)) - 0.5;
            n = normalize(n + b*0.16*fine);
        }
        float oil = 0.0;
        if (wear > 0.01 && dist3 < 40.0) {
            oil = smoothstep(0.55, 0.85, fbm3(lp*6.0 + 2.0))*wear;
            base = mix(base, base*0.45 + vec3(0.04, 0.03, 0.015), oil);     // потёки масла
            float rust = smoothstep(0.9 - 0.4*wear, 1.0 - 0.4*wear, fbm3(lp*11.0));
            if (rust > 0.0) base = mix(base, rustCol(lp), rust*0.8);
        }
        spec = 0.12 + 0.25*oil; sPow = 12.0;
    } else if (mat == 6) {
        // резина
        if (fine > 0.0) base *= 1.0 + 0.16*(vnoise3(lp*300.0) - 0.5)*fine;
        if (wear > 0.01 && dist3 < 40.0) base = mix(base, vec3(0.30, 0.29, 0.28)*0.5, wear*0.35*fbm3(lp*12.0)); // рассохлась, в пыли
        spec = 0.07*(1.0 - wear); sPow = 7.0;
    } else if (mat == 7) {
        // пластик
        if (fine > 0.0) base *= 1.0 + 0.07*(vnoise3(lp*70.0) - 0.5)*fine;
        float l = dot(base, vec3(0.3, 0.59, 0.11));
        base = mix(base, vec3(l)*1.05 + 0.04, wear*0.45);                  // выцвел
        spec = 0.22*(1.0 - 0.7*wear); sPow = 24.0; refl = 0.04*(1.0 - wear);
    } else if (mat == 8) {
        // дерево: годовые кольца вдоль доски (ось z), поры
        float peel = 0.0;
        if (dist3 < 60.0) {
            float w2 = fbm3(lp*vec3(2.2, 2.2, 0.25))*4.0;
            float ring = fract(lp.y*26.0 + lp.x*26.0 + w2);
            float g = smoothstep(0.0, 0.18, ring)*smoothstep(1.0, 0.55, ring);
            base = mix(base*0.62, base*1.13, g);
            if (fine > 0.0) base *= 1.0 + 0.12*(vnoise3(lp*vec3(420.0, 420.0, 9.0)) - 0.5)*fine;
            if (wear > 0.01) peel = smoothstep(0.8 - 0.3*wear, 0.88 - 0.3*wear, fbm3(lp*6.0));
        } else {
            base *= 0.88;
        }
        base = mix(base, vec3(dot(base, vec3(0.33)))*1.1 + 0.05, wear*0.4); // выгорело на солнце
        base = mix(base, base*0.55, peel);                                    // облезло
        spec = 0.30*(1.0 - wear)*(1.0 - peel); sPow = 28.0;
    } else if (mat == 9 || mat == 14) {
        vec2 uv = uvFor(lp, n);
        if (mat == 9) {
            // ткань: переплетение
            float wv = 0.5 + 0.5*sin(uv.x*620.0)*sin(uv.y*620.0);
            base *= 1.0 + 0.13*(wv - 0.5)*fine;
            spec = 0.03; sPow = 4.0;
        } else {
            // винил: складки и мелкое тиснение
            if (fine > 0.0) base *= 1.0 + 0.1*(vnoise3(lp*220.0) - 0.5)*fine;
            float crack = 0.0;
            if (wear > 0.2 && mid > 0.0) {
                float cr = abs(vnoise3(lp*26.0) - 0.5);
                crack = (1.0 - smoothstep(0.0, 0.025, cr))*wear*mid;
            }
            base *= 1.0 - crack*0.55;                                         // трещины
            spec = 0.25*(1.0 - 0.6*wear); sPow = 20.0;
        }
        // засаленность: тёмные блестящие пятна
        float st = (wear > 0.01 && dist3 < 40.0) ? smoothstep(0.5, 0.78, fbm3(lp*3.2 + 11.0)) : 0.0;
        base = mix(base, base*vec3(0.52, 0.46, 0.38), st*wear);
        base = mix(base, base*0.8 + vec3(0.05, 0.04, 0.02), wear*0.3);
        spec += 0.35*st*wear; sPow = mix(sPow, 26.0, st*wear);
    } else if (mat == 10) {
        // стекло: по краям отражает небо
        float fr = pow(1.0 - max(dot(n, v), 0.0), 4.0);
        base = mix(base, envCol(reflect(-v, n)), 0.25 + 0.6*fr);
        alpha = clamp(alpha + 0.45*fr, 0.0, 1.0);
        spec = 0.9; sPow = 110.0;
    } else if (mat == 11) {
        // ржавое железо
        if (dist3 < 60.0) base = mix(base, rustCol(lp), 0.55)*(0.85 + 0.3*fbm3(lp*14.0));
        else base = mix(base, vec3(0.38, 0.2, 0.1), 0.5);
        spec = 0.04; sPow = 6.0;
    } else if (mat == 12) {
        // асфальт: щебень, заплатки, трещины
        base *= 1.0 + 0.10*(vnoise(lp.xz*0.31) - 0.5);
        if (mid > 0.0) {
            base *= 1.0 + 0.16*(vnoise(lp.xz*48.0) - 0.5)*mid;
            float patch = smoothstep(0.66, 0.7, vnoise(lp.xz*0.09 + 3.0));
            base *= 1.0 - 0.18*patch;
            // трещины: тонкие, рваные и только местами
            float zone = smoothstep(0.62, 0.72, vnoise(lp.xz*0.05 + 7.0));
            if (zone > 0.0) {
                float cr = abs(vnoise(lp.xz*1.9) - 0.5) + (vnoise(lp.xz*14.0) - 0.5)*0.02;
                base *= 1.0 - 0.3*(1.0 - smoothstep(0.0, 0.004, cr))*mid*zone;
            }
        }
        spec = 0.05; sPow = 8.0;
    } else if (mat == 13) {
        // штукатурка: пятна, потёки под окнами
        if (mid > 0.0) {
            base *= 1.0 + 0.09*(vnoise3(lp*5.0) - 0.5)*mid + 0.05*(vnoise3(lp*60.0) - 0.5)*fine;
            float s = vnoise3(vec3(lp.x*2.6, lp.y*0.12, lp.z*2.6));
            base *= 1.0 - (0.10 + 0.12*wear)*smoothstep(0.55, 0.9, s)*mid;
        }
    } else if (mat == 15) {
        glow = 1.0; // светится сама
        spec = 0.8; sPow = 80.0; refl = 0.08;
    }
    // солнце: освещённые грани светлее, теневые — холоднее
    float sunUp = clamp(sunDir.y*3.0, 0.0, 1.0);
    float diff = max(dot(n, sunDir), 0.0)*(1.0 - 0.6*haze)*(1.0 - 0.5*overcast); // в мгле и под тучами солнце еле светит
    float hemi = 0.5 + 0.5*n.y;
    vec3 light;
    if (raw) {
        // гладкая геометрия: цвет не затенён заранее — свет даёт объём
        light = vec3(0.46) + vec3(0.20)*hemi + vec3(1.0, 0.94, 0.82)*0.58*diff*sunUp + vec3(0.12)*(1.0 - sunUp);
        light += vec3(-0.04, -0.01, 0.05)*(1.0 - diff)*sunUp;
    } else {
        light = vec3(0.86) + vec3(1.0, 0.93, 0.80)*0.26*diff*sunUp - vec3(0.06, 0.04, 0.0)*(1.0 - hemi)*sunUp;
        light += vec3(-0.03, -0.01, 0.03)*(1.0 - diff)*sunUp;
    }
    light = mix(light, vec3(1.0), glow);
    vec3 c = base*light;
    // блик солнца и отражение неба
    if (spec > 0.0 && diff > 0.0) {
        vec3 h = normalize(sunDir + v);
        c += vec3(1.0, 0.96, 0.88)*pow(max(dot(n, h), 0.0), sPow)*spec*sunUp*(1.0 - 0.8*overcast);
    }
    if (refl > 0.0) {
        float fr = pow(1.0 - max(dot(n, v), 0.0), 5.0);
        c = mix(c, envCol(reflect(-v, n))*(0.35 + 0.65*daylight), clamp(refl + fr*refl*3.0, 0.0, 0.9));
    }
    c = c*vec3(1.05, 1.0, 0.93)*mix(vec3(0.55, 0.6, 0.9), vec3(1.0), (daylight-0.45)/0.55)*mix(daylight, 1.0, glow*0.8)*(1.0 - 0.15*overcast*(1.0 - glow));
    // лёгкая цветокоррекция: чуть контраста и насыщенности
    float l = dot(c, vec3(0.299, 0.587, 0.114));
    c = mix(vec3(l), c, 1.12);
    c = mix(c, c*c*(3.0 - 2.0*c), 0.22);
    if (under > 0.5) {
        // под водой: свет гаснет с глубиной, по дну бегут блики, за 10–15 м всё тонет в мути
        float dep = clamp(-fragPos.y, 0.0, 5.0);
        if (n.y > 0.4 && fragPos.y < -0.05 && dist3 < 30.0) {
            vec2 q = fragPos.xz*1.7;
            float k1 = vnoise(q + vec2(time*0.35, time*0.2));
            float k2 = vnoise(q*1.37 - vec2(time*0.25, -time*0.3));
            float ca = pow(1.0 - abs(k1 - k2), 8.0);
            c += vec3(0.5, 0.62, 0.45)*ca*0.32*daylight*n.y*(1.0 - dep/7.0);
        }
        c *= mix(vec3(0.82, 1.0, 0.94), vec3(0.42, 0.6, 0.56), dep/5.0);
        float fu = 1.0 - exp(-dist3/6.5);
        finalColor = vec4(mix(c, underColor, clamp(fu, 0.0, 1.0)), alpha);
        return;
    }
    // дымка: к горизонту гуще, в сторону солнца — тёплая и светлая; в метель мгла уже в паре
    // шагов, а за сотню-другую метров не видно ничего
    float f = clamp((dist - mix(90.0, 4.0, haze))/mix(1300.0, 95.0, haze), 0.0, 1.0);
    f = f*f*(3.0 - 2.0*f)*mix(0.92, 0.985, haze);
    vec3 vd = normalize(fragPos - camPos);
    float sc = pow(max(dot(vd, sunDir), 0.0), 6.0)*sunUp*(1.0 - haze);
    vec3 fc = fogColor + vec3(0.22, 0.16, 0.07)*sc;
    finalColor = vec4(mix(c, fc, f), alpha);
}`

type fogShader struct {
	sh                         rl.Shader
	camLoc, col, day, sun, top int32
	under, underCol, time      int32
	haze, overcast             int32
	ok                         bool
}

func loadFog() *fogShader {
	f := &fogShader{sh: rl.LoadShaderFromMemory(fogVS, fogFS)}
	f.ok = rl.IsShaderValid(f.sh) && f.sh.ID != rl.GetShaderIdDefault()
	if f.ok {
		f.camLoc = rl.GetShaderLocation(f.sh, "camPos")
		f.col = rl.GetShaderLocation(f.sh, "fogColor")
		f.day = rl.GetShaderLocation(f.sh, "daylight")
		f.sun = rl.GetShaderLocation(f.sh, "sunDir")
		f.top = rl.GetShaderLocation(f.sh, "skyTop")
		f.under = rl.GetShaderLocation(f.sh, "under")
		f.underCol = rl.GetShaderLocation(f.sh, "underColor")
		f.time = rl.GetShaderLocation(f.sh, "time")
		f.haze = rl.GetShaderLocation(f.sh, "haze")
		f.overcast = rl.GetShaderLocation(f.sh, "overcast")
		// матрица модели: по умолчанию единичная (её не трогает raylib), сетки деталей — в видеокарте
		if loc := rl.GetShaderLocation(f.sh, "meshTint"); loc >= 0 {
			rl.SetShaderValue(f.sh, loc, []float32{1, 1, 1, 1}, rl.ShaderUniformVec4)
		}
		if loc := rl.GetShaderLocation(f.sh, "matModel"); loc >= 0 {
			rl.SetShaderValueMatrix(f.sh, loc, rl.MatrixIdentity())
			gpuMeshOK = os.Getenv("GARAGE_CPUMESH") == ""
		}
	}
	return f
}

var noFog = os.Getenv("GARAGE_NOFOG") != "" // только для замеров

func (f *fogShader) begin(cam V3, hour float64) {
	if f == nil || !f.ok || noFog {
		return
	}
	top, hor := skyColors(hour)
	rl.SetShaderValue(f.sh, f.top, []float32{float32(top.R) / 255, float32(top.G) / 255, float32(top.B) / 255}, rl.ShaderUniformVec3)
	rl.SetShaderValue(f.sh, f.day, []float32{float32(daylight(hour))}, rl.ShaderUniformFloat)
	sd := sunDirAt(hour)
	rl.SetShaderValue(f.sh, f.sun, []float32{float32(sd.X), float32(sd.Y), float32(sd.Z)}, rl.ShaderUniformVec3)
	rl.SetShaderValue(f.sh, f.camLoc, []float32{float32(cam.X), float32(cam.Y), float32(cam.Z)}, rl.ShaderUniformVec3)
	rl.SetShaderValue(f.sh, f.col, []float32{float32(hor.R) / 255, float32(hor.G) / 255, float32(hor.B) / 255}, rl.ShaderUniformVec3)
	uw := underCol(hour)
	rl.SetShaderValue(f.sh, f.under, []float32{float32(b2f(underwaterNow))}, rl.ShaderUniformFloat)
	rl.SetShaderValue(f.sh, f.underCol, []float32{float32(uw.R) / 255, float32(uw.G) / 255, float32(uw.B) / 255}, rl.ShaderUniformVec3)
	rl.SetShaderValue(f.sh, f.time, []float32{float32(flagTime)}, rl.ShaderUniformFloat)
	rl.SetShaderValue(f.sh, f.haze, []float32{float32(hazeNow)}, rl.ShaderUniformFloat)
	rl.SetShaderValue(f.sh, f.overcast, []float32{float32(gloomNow)}, rl.ShaderUniformFloat)
	flushTris()
	rl.BeginShaderMode(f.sh)
	curShader = f.sh.ID
}

func (f *fogShader) end() {
	if f == nil || !f.ok || noFog {
		return
	}
	flushTris()
	rl.EndShaderMode()
	curShader = 0
}

// sunDirAt — направление на солнце: встаёт на востоке в 6:00, садится на западе в 20:00.
func sunDirAt(hour float64) V3 {
	a := (hour - 6) / 14 * math.Pi
	d := V3{math.Cos(a) * 0.8, math.Sin(a), 0.35}
	if hour < 6 || hour > 20 {
		d = V3{0.3, -0.2, 0.35}
	}
	return d.Norm()
}

// drawVignette — мягкое затемнение по краям кадра (как у объектива).
func drawVignette() {
	w, h := int32(ScreenW), int32(ScreenH)
	bw, bh := w/6, h/5
	dark := color.RGBA{0, 0, 0, 70}
	clear := color.RGBA{0, 0, 0, 0}
	rl.DrawRectangleGradientH(0, 0, bw, h, dark, clear)
	rl.DrawRectangleGradientH(w-bw, 0, bw, h, clear, dark)
	rl.DrawRectangleGradientV(0, 0, w, bh, color.RGBA{0, 0, 0, 45}, clear)
	rl.DrawRectangleGradientV(0, h-bh, w, bh, clear, dark)
}
