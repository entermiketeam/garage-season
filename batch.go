package main

/*
#cgo darwin LDFLAGS: -framework OpenGL
#cgo linux LDFLAGS: -lGL
#cgo windows LDFLAGS: -lopengl32
#include <stdbool.h>
#include <string.h>
#ifdef __APPLE__
#define GL_SILENCE_DEPRECATION
#include <OpenGL/gl3.h>
#else
#include <GL/gl.h>
#endif
typedef struct Matrix {
	float m0, m4, m8, m12;
	float m1, m5, m9, m13;
	float m2, m6, m10, m14;
	float m3, m7, m11, m15;
} Matrix;
void rlDrawRenderBatchActive(void);
unsigned int rlLoadVertexArray(void);
bool rlEnableVertexArray(unsigned int vaoId);
void rlDisableVertexArray(void);
unsigned int rlLoadVertexBuffer(const void *buffer, int size, bool dynamic);
void rlUpdateVertexBuffer(unsigned int bufferId, const void *data, int dataSize, int offset);
void rlUnloadVertexBuffer(unsigned int vboId);
void rlUnloadVertexArray(unsigned int vaoId);
void rlSetVertexAttribute(unsigned int index, int compSize, int type, bool normalized, int stride, int offset);
void rlEnableVertexAttribute(unsigned int index);
void rlDrawVertexArray(int offset, int count);
void rlEnableShader(unsigned int id);
void rlDisableShader(void);
int rlGetLocationUniform(unsigned int shaderId, const char *uniformName);
void rlSetUniform(int locIndex, const void *value, int uniformType, int count);
void rlSetUniformMatrix(int locIndex, Matrix mat);
void rlActiveTextureSlot(int slot);
void rlEnableTexture(unsigned int id);
void rlDisableTexture(void);
unsigned int rlGetTextureIdDefault(void);

// gpuDraw — весь кадр (или его часть) одним куском: вершины уже в мировых координатах,
// загружаются в видеокарту одним вызовом и рисуются одной командой.
// У каждой вершины: позиция, цвет, нормаль с кодом материала (4 байта) и локальная точка
// (координаты в системе детали — по ним шейдер рисует узоры, которые не «плывут» при движении).
#define NSLOT 32
static unsigned int gVao[NSLOT], gVbo[NSLOT];
static int gCap[NSLOT];
static int gSlot = 0;
static unsigned int gShader = 0;
static int gLocMvp = -1, gLocDiff = -1, gLocTex = -1, gLocModel = -1, gLocTint = -1;
static const float gIdent[16] = {1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1};
static const float gWhite[4] = {1, 1, 1, 1};

static void setTint(const float *t) {
	if (gLocTint >= 0) rlSetUniform(gLocTint, t, 3, 1); // VEC4
}

static void setModel(const float *m) {
	if (gLocModel < 0) return;
	Matrix mm;
	memcpy(&mm, m, sizeof(mm));
	rlSetUniformMatrix(gLocModel, mm);
}

// useShader — включить шейдер и выставить общие uniform-ы (матрица кадра, цвет, текстура).
static void useShader(unsigned int shader, const float *mvp) {
	if (shader != gShader) {
		gShader = shader;
		gLocMvp = rlGetLocationUniform(shader, "mvp");
		gLocDiff = rlGetLocationUniform(shader, "colDiffuse");
		gLocTex = rlGetLocationUniform(shader, "texture0");
		gLocModel = rlGetLocationUniform(shader, "matModel");
		gLocTint = rlGetLocationUniform(shader, "meshTint");
	}
	rlEnableShader(shader);
	Matrix m;
	memcpy(&m, mvp, sizeof(m));
	rlSetUniformMatrix(gLocMvp, m);
	float white[4] = {1, 1, 1, 1};
	if (gLocDiff >= 0) rlSetUniform(gLocDiff, white, 3, 1); // VEC4
	rlActiveTextureSlot(0);
	rlEnableTexture(rlGetTextureIdDefault());
	if (gLocTex >= 0) { int z = 0; rlSetUniform(gLocTex, &z, 4, 1); } // INT
}

// meshUpload — готовая сетка детали один раз уходит в видеокарту (свой буфер).
static unsigned int meshUpload(const void *data, int vcount, unsigned int *vboOut) {
	unsigned int vao = rlLoadVertexArray();
	rlEnableVertexArray(vao);
	unsigned int vbo = rlLoadVertexBuffer(data, vcount*32, false);
	rlSetVertexAttribute(0, 3, 0x1406, false, 32, 0);
	rlEnableVertexAttribute(0);
	rlSetVertexAttribute(3, 4, 0x1401, true, 32, 12);
	rlEnableVertexAttribute(3);
	rlSetVertexAttribute(2, 4, 0x1400, true, 32, 16);
	rlEnableVertexAttribute(2);
	rlSetVertexAttribute(4, 3, 0x1406, false, 32, 20);
	rlEnableVertexAttribute(4);
	rlDisableVertexArray();
	*vboOut = vbo;
	return vao;
}

// meshDraw — нарисовать сетку из видеокарты: переносит её сам шейдер (матрица модели).
static void meshDraw(unsigned int vao, int vcount, unsigned int shader, const float *mvp, const float *model, const float *tint) {
	rlDrawRenderBatchActive();
	useShader(shader, mvp);
	setModel(model);
	setTint(tint);
	rlEnableVertexArray(vao);
	rlDrawVertexArray(0, vcount);
	rlDisableVertexArray();
	setModel(gIdent); // остальное (и то, что рисует raylib) — без переноса и без подкраски
	setTint(gWhite);
	rlDisableTexture();
	rlDisableShader();
}

// clearDepthBuf — стереть буфер глубины (руки героя рисуются поверх сцены).
static void clearDepthBuf(void) {
	rlDrawRenderBatchActive();
	glClear(GL_DEPTH_BUFFER_BIT);
}

static void meshFree(unsigned int vao, unsigned int vbo) {
	rlUnloadVertexBuffer(vbo);
	rlUnloadVertexArray(vao);
}

static long long gpuBytes(void) {
	long long s = 0;
	for (int i = 0; i < NSLOT; i++) s += (long long)gCap[i] * 32;
	return s;
}

static void gpuDraw(const void *data, int vcount, unsigned int shader, const float *mvp, int decal) {
	rlDrawRenderBatchActive(); // сначала то, что raylib успел накопить сам — порядок сохраняется
	// кольцо буферов: пишем в тот, который видеокарта уже дорисовала (без ожидания)
	int s = gSlot;
	gSlot = (gSlot + 1) % NSLOT;
	if (gVao[s] == 0) gVao[s] = rlLoadVertexArray();
	rlEnableVertexArray(gVao[s]);
	if (vcount > gCap[s]) {
		if (gVbo[s]) rlUnloadVertexBuffer(gVbo[s]);
		gCap[s] = vcount + vcount/2 + 4096;
		// одна вершина — 32 байта: позиция, цвет, нормаль с материалом, локальная точка
		gVbo[s] = rlLoadVertexBuffer(0, gCap[s]*32, true);
		rlSetVertexAttribute(0, 3, 0x1406, false, 32, 0);  // vertexPosition, GL_FLOAT
		rlEnableVertexAttribute(0);
		rlSetVertexAttribute(3, 4, 0x1401, true, 32, 12);  // vertexColor, GL_UNSIGNED_BYTE
		rlEnableVertexAttribute(3);
		rlSetVertexAttribute(2, 4, 0x1400, true, 32, 16);  // vertexNormal: xyz + материал, GL_BYTE
		rlEnableVertexAttribute(2);
		rlSetVertexAttribute(4, 3, 0x1406, false, 32, 20); // vertexTangent: локальная точка
		rlEnableVertexAttribute(4);
	}
	rlUpdateVertexBuffer(gVbo[s], data, vcount*32, 0);
	useShader(shader, mvp);
	setModel(gIdent);
	setTint(gWhite);
	// плоские слои на земле (вода, асфальт, разметка) чуть «ближе» к камере — без мерцания вдали
	if (decal > 0) {
		glEnable(GL_POLYGON_OFFSET_FILL);
		glPolygonOffset(-1.0f*decal, -2.0f*decal);
	}
	rlDrawVertexArray(0, vcount);
	if (decal > 0) glDisable(GL_POLYGON_OFFSET_FILL);
	rlDisableTexture();
	rlDisableVertexArray();
	rlDisableShader();
}
*/
import "C"

import (
	"image/color"
	"math"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Пакетная отрисовка. Треугольники копятся в Go и уходят в raylib пачкой —
// перед любой сменой матрицы и перед прямыми вызовами raylib (порядок сохраняется).

// decal — слой плоских «наклеек» на земле: 0 — обычная геометрия, 1 — вода, 2 — асфальт,
// 3 — разметка и разлившаяся вода. Чем выше слой, тем сильнее сдвиг глубины к камере.
var decal int

func setDecal(l int) {
	if l != decal {
		flushTris()
		decal = l
	}
}

// gpuChunk — сколько треугольников уходит в видеокарту за один раз.
const gpuChunk = 8192

// curShader — шейдер, которым сейчас рисуется 3D (0 — стандартный raylib).
var curShader uint32

var (
	triCount, flushCount int // для замера скорости
	// triD — вершины кадра, по 8 слов: x, y, z, цвет, нормаль+материал, локальные x, y, z
	triD []uint32
)

// faceNormal — нормаль треугольника (единичная; для вырожденного — вверх).
func faceNormal(a, b, c V3) V3 {
	u, v := b.Sub(a), c.Sub(a)
	n := V3{u.Y*v.Z - u.Z*v.Y, u.Z*v.X - u.X*v.Z, u.X*v.Y - u.Y*v.X}
	l := math.Sqrt(n.X*n.X + n.Y*n.Y + n.Z*n.Z)
	if l < 1e-12 {
		return V3{0, 1, 0}
	}
	return V3{n.X / l, n.Y / l, n.Z / l}
}

// packN — нормаль (единичная) и код материала в одно слово (4 байта со знаком).
func packN(n V3, code int8) uint32 {
	return uint32(uint8(int8(n.X*127))) | uint32(uint8(int8(n.Y*127)))<<8 | uint32(uint8(int8(n.Z*127)))<<16 | uint32(uint8(code))<<24
}

func packC(c color.RGBA) uint32 {
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
}

func f32(v float64) uint32 { return math.Float32bits(float32(v)) }

// pushTri — треугольник в мировых координатах (w*), с нормалями n*, локальными точками l* и кодом материала.
func pushTri(wa, wb, wc, na, nb, nc, la, lb, lc V3, col color.RGBA, code int8) {
	cc := packC(col)
	triD = append(triD,
		f32(wa.X), f32(wa.Y), f32(wa.Z), cc, packN(na, code), f32(la.X), f32(la.Y), f32(la.Z),
		f32(wb.X), f32(wb.Y), f32(wb.Z), cc, packN(nb, code), f32(lb.X), f32(lb.Y), f32(lb.Z),
		f32(wc.X), f32(wc.Y), f32(wc.Z), cc, packN(nc, code), f32(lc.X), f32(lc.Y), f32(lc.Z))
	if len(triD) >= 24*200000 {
		flushTris()
	}
}

// tri — плоский треугольник (цвет уже с затенением грани, как раньше). Нормаль ему не нужна:
// шейдер берёт её из производных позиции, а мы передаём только код материала.
func tri(a, b, c V3, col color.RGBA) {
	code := matCode(false)
	if rec != nil {
		rec.add(curM.apply(a), curM.apply(b), curM.apply(c), V3{}, V3{}, V3{}, col, code)
		return
	}
	la, lb, lc := a, b, c
	if !curM.id {
		a, b, c = curM.apply(a), curM.apply(b), curM.apply(c)
	}
	cc, nn := packC(col), uint32(uint8(code))<<24
	triD = append(triD,
		f32(a.X), f32(a.Y), f32(a.Z), cc, nn, f32(la.X), f32(la.Y), f32(la.Z),
		f32(b.X), f32(b.Y), f32(b.Z), cc, nn, f32(lb.X), f32(lb.Y), f32(lb.Z),
		f32(c.X), f32(c.Y), f32(c.Z), cc, nn, f32(lc.X), f32(lc.Y), f32(lc.Z))
	if len(triD) >= 24*200000 {
		flushTris()
	}
}

// triC — плоский треугольник с цветом в каждой вершине: цвет и прозрачность плавно
// перетекают (мягкий край тени на воде).
func triC(a, b, c V3, ca, cb, cc color.RGBA) {
	if rec != nil {
		tri(a, b, c, ca) // в кэш геометрии — одним цветом
		return
	}
	la, lb, lc := a, b, c
	if !curM.id {
		a, b, c = curM.apply(a), curM.apply(b), curM.apply(c)
	}
	nn := uint32(uint8(matCode(false))) << 24
	triD = append(triD,
		f32(a.X), f32(a.Y), f32(a.Z), packC(ca), nn, f32(la.X), f32(la.Y), f32(la.Z),
		f32(b.X), f32(b.Y), f32(b.Z), packC(cb), nn, f32(lb.X), f32(lb.Y), f32(lb.Z),
		f32(c.X), f32(c.Y), f32(c.Z), packC(cc), nn, f32(lc.X), f32(lc.Y), f32(lc.Z))
	if len(triD) >= 24*200000 {
		flushTris()
	}
}

// noDepthWrite — полупрозрачные пятна поверх воды: глубину проверяют, но не пишут, поэтому,
// перекрываясь, не «грызут» друг друга рваной пилой.
func noDepthWrite(f func()) {
	flushTris()
	rl.DrawRenderBatchActive()
	rl.DisableDepthMask()
	f()
	flushTris()
	rl.DrawRenderBatchActive()
	rl.EnableDepthMask()
}

// triN — треугольник с нормалями в вершинах: гладкое освещение без «граней».
func triN(a, b, c, na, nb, nc V3, col color.RGBA) {
	if rec != nil {
		rec.add(curM.apply(a), curM.apply(b), curM.apply(c), curM.applyN(na), curM.applyN(nb), curM.applyN(nc), col, matCode(true))
		return
	}
	la, lb, lc := a, b, c
	if !curM.id {
		a, b, c = curM.apply(a), curM.apply(b), curM.apply(c)
		na, nb, nc = curM.applyN(na), curM.applyN(nb), curM.applyN(nc)
	}
	pushTri(a, b, c, na, nb, nc, la, lb, lc, col, matCode(true))
}

// flushTris — отправить накопленное (в текущей матрице).
func flushTris() {
	drawMeshQueue()
	n := len(triD) / 24
	if n == 0 {
		return
	}
	triCount += n
	flushCount++
	mvp := rl.MatrixMultiply(rl.GetMatrixModelview(), rl.GetMatrixProjection())
	shader := curShader
	if shader == 0 {
		shader = rl.GetShaderIdDefault()
	}
	// кусками не больше gpuChunk треугольников: каждый буфер видеокарты остаётся маленьким
	// (раньше один буфер вырастал до размера всего кадра, а их 48 — сотни мегабайт)
	for i := 0; i < n; i += gpuChunk {
		k := n - i
		if k > gpuChunk {
			k = gpuChunk
		}
		C.gpuDraw(unsafe.Pointer(&triD[i*24]), C.int(k*3), C.uint(shader), (*C.float)(unsafe.Pointer(&mvp)), C.int(decal))
	}
	triD = triD[:0]
}

// Матрицы считаются здесь, в Go: вершины сразу переводятся в мировые координаты,
// поэтому смена матрицы не заставляет отправлять пачку (раньше — сотни раз за кадр).

type affine struct {
	r  [9]float64 // поворот/масштаб, по строкам
	t  V3
	id bool
	sc bool // есть масштаб (нормали надо нормировать заново)
}

var (
	curM   = affine{r: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, id: true}
	mStack []affine
)

func (m *affine) apply(p V3) V3 {
	if m.id {
		return p
	}
	r := &m.r
	return V3{r[0]*p.X + r[1]*p.Y + r[2]*p.Z + m.t.X, r[3]*p.X + r[4]*p.Y + r[5]*p.Z + m.t.Y, r[6]*p.X + r[7]*p.Y + r[8]*p.Z + m.t.Z}
}

// applyN — повернуть нормаль (без переноса) и нормировать.
func (m *affine) applyN(n V3) V3 {
	if m.id {
		return n
	}
	r := &m.r
	o := V3{r[0]*n.X + r[1]*n.Y + r[2]*n.Z, r[3]*n.X + r[4]*n.Y + r[5]*n.Z, r[6]*n.X + r[7]*n.Y + r[8]*n.Z}
	if !m.sc {
		return o // поворот длину не меняет
	}
	l := math.Sqrt(o.X*o.X + o.Y*o.Y + o.Z*o.Z)
	if l < 1e-12 {
		return V3{} // нулевая нормаль (плоская геометрия) остаётся нулевой
	}
	return V3{o.X / l, o.Y / l, o.Z / l}
}

// mul — m = m * b (b действует первой, как в OpenGL).
func (m *affine) mul(b [9]float64, bt V3) {
	a := m.r
	t := m.apply(bt)
	if m.id {
		t = bt
	}
	var r [9]float64
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			r[i*3+j] = a[i*3]*b[j] + a[i*3+1]*b[3+j] + a[i*3+2]*b[6+j]
		}
	}
	m.r, m.t, m.id = r, t, false
}

func mPush() { mStack = append(mStack, curM) }

// resetMatrices — начало кадра: единичная матрица и пустой стек.
func resetMatrices() {
	if len(mStack) != 0 {
		println("предупреждение: стек матриц не пуст в начале кадра:", len(mStack))
	}
	curM = affine{r: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, id: true}
	mStack = mStack[:0]
}
func mPop() {
	if n := len(mStack); n > 0 {
		curM = mStack[n-1]
		mStack = mStack[:n-1]
	}
}
func mTranslate(x, y, z float32) {
	curM.mul([9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, V3{float64(x), float64(y), float64(z)})
}
func mRotate(deg float32, x, y, z float32) {
	a := V3{float64(x), float64(y), float64(z)}.Norm()
	th := float64(deg) * math.Pi / 180
	c, s := math.Cos(th), math.Sin(th)
	k := 1 - c
	curM.mul([9]float64{
		c + a.X*a.X*k, a.X*a.Y*k - a.Z*s, a.X*a.Z*k + a.Y*s,
		a.Y*a.X*k + a.Z*s, c + a.Y*a.Y*k, a.Y*a.Z*k - a.X*s,
		a.Z*a.X*k - a.Y*s, a.Z*a.Y*k + a.X*s, c + a.Z*a.Z*k,
	}, V3{})
}
func mScale(x, y, z float32) {
	curM.mul([9]float64{float64(x), 0, 0, 0, float64(y), 0, 0, 0, float64(z)}, V3{})
	curM.sc = true
}

// glDraw — прямой вызов raylib в текущей (нашей) матрице.
func glDraw(f func()) {
	flushTris()
	if curM.id {
		f()
		return
	}
	r := &curM.r
	rl.PushMatrix()
	rl.MultMatrix(rl.Matrix{
		M0: float32(r[0]), M1: float32(r[3]), M2: float32(r[6]),
		M4: float32(r[1]), M5: float32(r[4]), M6: float32(r[7]),
		M8: float32(r[2]), M9: float32(r[5]), M10: float32(r[8]),
		M12: float32(curM.t.X), M13: float32(curM.t.Y), M14: float32(curM.t.Z), M15: 1,
	})
	f()
	rl.PopMatrix()
}

// ---------- сетки деталей в видеокарте ----------

var gpuMeshBytes int

// gpuMeshDraw — сетка загружается в видеокарту один раз, дальше рисуется с матрицей модели.
func gpuMeshDraw(m *meshBuf) {
	if m.vao == 0 {
		d := m.pack()
		var vbo C.uint
		m.vao = uint32(C.meshUpload(unsafe.Pointer(&d[0]), C.int(len(d)/8), &vbo))
		m.vbo = uint32(vbo)
		m.verts = len(d) / 8
		gpuMeshBytes += len(d) * 4
	}
	model := rl.MatrixIdentity()
	if !curM.id {
		r := &curM.r
		model = rl.Matrix{
			M0: float32(r[0]), M1: float32(r[3]), M2: float32(r[6]),
			M4: float32(r[1]), M5: float32(r[4]), M6: float32(r[7]),
			M8: float32(r[2]), M9: float32(r[5]), M10: float32(r[8]),
			M12: float32(curM.t.X), M13: float32(curM.t.Y), M14: float32(curM.t.Z), M15: 1,
		}
	}
	meshQueue = append(meshQueue, meshCmd{m, model, curShader, [4]float32{float32(meshTint[0]), float32(meshTint[1]), float32(meshTint[2]), 1}})
	triCount += len(m.col)
}

type meshCmd struct {
	m      *meshBuf
	model  rl.Matrix
	shader uint32
	tint   [4]float32
}

// meshQueue — сетки, которые нарисуются вместе с ближайшей пачкой треугольников
// (непрозрачные — порядок не важен, а лишних мелких пачек не будет).
var meshQueue []meshCmd

func drawMeshQueue() {
	if len(meshQueue) == 0 {
		return
	}
	mvp := rl.MatrixMultiply(rl.GetMatrixModelview(), rl.GetMatrixProjection())
	for i := range meshQueue {
		c := &meshQueue[i]
		if c.m.vao == 0 {
			continue
		}
		C.meshDraw(C.uint(c.m.vao), C.int(c.m.verts), C.uint(c.shader), (*C.float)(unsafe.Pointer(&mvp)), (*C.float)(unsafe.Pointer(&c.model)), (*C.float)(unsafe.Pointer(&c.tint[0])))
	}
	meshQueue = meshQueue[:0]
}

// clearDepth — то, что нарисовано дальше, не прячется за стенами (вызывать после flushTris).
func clearDepth() {
	if rec != nil {
		return
	}
	C.clearDepthBuf()
}

func gpuMeshFree(m *meshBuf) {
	if m.vao != 0 {
		C.meshFree(C.uint(m.vao), C.uint(m.vbo))
		gpuMeshBytes -= m.verts * 32
		m.vao, m.vbo = 0, 0
	}
}

// ---------- уровень детализации ----------

// lodFar — сейчас рисуется далёкий объект: круглые формы можно собирать из меньшего числа граней.
var lodFar bool

// sphereSeg — сколько колец и долек у сферы такого радиуса.
func sphereSeg(r float64) (int, int) {
	switch {
	case lodFar || r < 0.025:
		return 4, 6
	case r < 0.08:
		return 6, 10
	case r < 0.2:
		return 8, 14
	}
	return 12, 18
}

// sphere — сфера одним цветом (вместо rl.DrawSphere: та строила 16×16 и звала C на каждый треугольник).
func sphere(c rl.Vector3, r float32, col color.RGBA) {
	cc := V3{float64(c.X), float64(c.Y), float64(c.Z)}
	rr := float64(r)
	st, sl := sphereSeg(rr)
	ct, cp := circle(2*st), circle(sl) // половина круга по широте, полный — по долготе
	pt := func(i, j int) V3 {
		sth, cth := ct[2*i+1], ct[2*i]
		return V3{cc.X + sth*cp[2*j]*rr, cc.Y + cth*rr, cc.Z + sth*cp[2*j+1]*rr}
	}
	for i := 0; i < st; i++ {
		for j := 0; j < sl; j++ {
			quad(pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1), col)
		}
	}
}

// cylEx — усечённый конус от a до b (вместо rl.DrawCylinderEx), с крышками.
func cylEx(a, b rl.Vector3, ra, rb float32, sides int32, col color.RGBA) {
	pa := V3{float64(a.X), float64(a.Y), float64(a.Z)}
	pb := V3{float64(b.X), float64(b.Y), float64(b.Z)}
	ax := pb.Sub(pa)
	l := ax.Len()
	if l < 1e-6 {
		return
	}
	ax = ax.Mul(1 / l)
	n := int(sides)
	if n < 3 {
		n = 3
	}
	if lodFar && n > 6 {
		n = 6
	}
	up := V3{0, 1, 0}
	if math.Abs(ax.Y) > 0.9 {
		up = V3{1, 0, 0}
	}
	u := V3{ax.Y*up.Z - ax.Z*up.Y, ax.Z*up.X - ax.X*up.Z, ax.X*up.Y - ax.Y*up.X}.Norm()
	v := V3{ax.Y*u.Z - ax.Z*u.Y, ax.Z*u.X - ax.X*u.Z, ax.X*u.Y - ax.Y*u.X}
	r0, r1 := float64(ra), float64(rb)
	cs := circle(n)
	for i := 0; i < n; i++ {
		d0 := u.Mul(cs[2*i]).Add(v.Mul(cs[2*i+1]))
		d1 := u.Mul(cs[2*i+2]).Add(v.Mul(cs[2*i+3]))
		quad(pa.Add(d0.Mul(r0)), pb.Add(d0.Mul(r1)), pb.Add(d1.Mul(r1)), pa.Add(d1.Mul(r0)), col)
		if r0 > 0 {
			tri(pa, pa.Add(d1.Mul(r0)), pa.Add(d0.Mul(r0)), col)
		}
		if r1 > 0 {
			tri(pb, pb.Add(d0.Mul(r1)), pb.Add(d1.Mul(r1)), col)
		}
	}
}

// ---------- отсечение невидимого ----------

var view struct {
	P, F    V3
	cosHalf float64
	sinHalf float64
	ok      bool
}

// setView — запомнить камеру кадра (для отсечения того, что за спиной и сбоку).
func setView(cam rl.Camera3D) {
	p := V3{float64(cam.Position.X), float64(cam.Position.Y), float64(cam.Position.Z)}
	t := V3{float64(cam.Target.X), float64(cam.Target.Y), float64(cam.Target.Z)}
	f := t.Sub(p)
	if f.Len() < 1e-6 {
		view.ok = false
		return
	}
	view.P, view.F = p, f.Norm()
	// половина угла обзора по диагонали экрана + запас
	vh := math.Tan(float64(cam.Fovy) / 2 * math.Pi / 180)
	aspect := ScreenW / math.Max(1, ScreenH)
	half := math.Atan(vh*math.Sqrt(1+aspect*aspect)) + 0.12
	view.cosHalf, view.sinHalf = math.Cos(half), math.Sin(half)
	view.ok = true
}

// inView — попадает ли шар (p, r) в кадр. Если не уверены — true.
func inView(p V3, r float64) bool {
	if !view.ok {
		return true
	}
	d := p.Sub(view.P)
	l := d.Len()
	if l <= r+0.5 {
		return true
	}
	along := d.Dot(view.F)
	// конус: шар виден, если угол до центра минус его угловой радиус меньше половины обзора
	cosA := along / l
	sinA := math.Sqrt(math.Max(0, 1-cosA*cosA))
	sinR := math.Min(1, r/l)
	cosR := math.Sqrt(1 - sinR*sinR)
	// cos(A - R) = cosA*cosR + sinA*sinR
	return cosA*cosR+sinA*sinR >= view.cosHalf
}

// farFrom — объект дальше d метров от камеры.
func farFrom(p V3, d float64) bool {
	return view.ok && p.Sub(view.P).Len() > d
}

// ---------- кэш неподвижной геометрии ----------

type geomCache struct {
	d []uint32
}

var (
	geomCacheMap   = map[any]*geomCache{}
	geomCacheBytes int
)

const geomCacheLimit = 96 << 20 // больше — кэш сбрасывается и строится заново по мере надобности

// cachedGeom — неподвижное (в мировых координатах) строится один раз, дальше просто копируется.
func cachedGeom(key any, build func()) {
	if !curM.id {
		build()
		return
	}
	if g, ok := geomCacheMap[key]; ok {
		if len(triD)+len(g.d) >= 24*200000 {
			flushTris()
		}
		triD = append(triD, g.d...)
		return
	}
	if len(triD) > 24*150000 {
		flushTris()
	}
	d0, f0 := len(triD), flushCount
	build()
	if flushCount == f0 && curM.id {
		// локальные точки — мировые, чтобы узор совпадал при любом выводе
		for i := d0; i+8 <= len(triD); i += 8 {
			triD[i+5], triD[i+6], triD[i+7] = triD[i], triD[i+1], triD[i+2]
		}
		g := &geomCache{d: append([]uint32(nil), triD[d0:]...)}
		sz := len(g.d) * 4
		if geomCacheBytes+sz > geomCacheLimit {
			geomCacheMap = map[any]*geomCache{}
			geomCacheBytes = 0
		}
		geomCacheMap[key] = g
		geomCacheBytes += sz
	}
}

// ---------- каркасные сферы (кусты перекати-поля) — все разом ----------

type wireSphere struct {
	p   V3
	r   float64
	col color.RGBA
}

var wires []wireSphere

func deferWire(p V3, r float64, col color.RGBA) { wires = append(wires, wireSphere{p, r, col}) }

func drawWires() {
	if len(wires) == 0 {
		return
	}
	glDraw(func() {
		for _, w := range wires {
			rl.DrawSphereWires(rv(w.p), float32(w.r), 5, 7, w.col)
		}
	})
	wires = wires[:0]
}

// ---------- таблицы синусов ----------

var circleTab = map[int][]float64{}

// circle — cos и sin для n равных шагов по кругу (n+1 точек): [cos0, sin0, cos1, sin1, ...].
func circle(n int) []float64 {
	if c, ok := circleTab[n]; ok {
		return c
	}
	c := make([]float64, 2*(n+1))
	for i := 0; i <= n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		c[2*i], c[2*i+1] = math.Cos(a), math.Sin(a)
	}
	circleTab[n] = c
	return c
}

// memStats — сколько памяти занимают кэш геометрии и буферы видеокарты (для замеров).
func memStats() (cacheBytes, gpuBytes int64) {
	for _, g := range geomCacheMap {
		cacheBytes += int64(len(g.d) * 4)
	}
	return cacheBytes, int64(C.gpuBytes())
}
