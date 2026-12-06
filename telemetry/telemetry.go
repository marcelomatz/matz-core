// Package telemetry fornece deteccao estatistica de anomalias online, analise de entropia,
// amostragem ponderada O(1) e primitivas telemetricas do COE Framework (WelfordCUSUM, MAD,
// ShannonEntropy, AliasSampler, Joaat, IdentityGraph e VerifyKinematics).
package telemetry

import (
	"math"
	"math/rand"
	"sort"

	"github.com/marcelomatz/matz-core/ds"
)

// WelfordCUSUMObservation descreve o resultado estatistico instantaneo de uma observacao Welford + EWMA + CUSUM.
type WelfordCUSUMObservation struct {
	Count      int     `json:"count"`
	Mean       float64 `json:"mean"`
	Variance   float64 `json:"variance"`
	StdDev     float64 `json:"stdDev"`
	EWMA       float64 `json:"ewma"`
	CUSUMPos   float64 `json:"cusumPos"`
	CUSUMNeg   float64 `json:"cusumNeg"`
	IsAlarm    bool    `json:"isAlarm"`
	CUSUMAlarm bool    `json:"cusumAlarm"`
}

// WelfordCUSUM rastreia media/variancia online (Welford), EWMA e soma cumulativa (CUSUM) em O(1).
type WelfordCUSUM struct {
	n     int
	mean  float64
	m2    float64
	ewma  float64
	mu0   float64
	k     float64
	h     float64
	alpha float64
	sPos  float64
	sNeg  float64
}

func NewWelfordCUSUM(targetMean, slackK, thresholdH, ewmaAlpha float64) *WelfordCUSUM {
	if ewmaAlpha <= 0 || ewmaAlpha > 1 {
		ewmaAlpha = 0.25
	}
	return &WelfordCUSUM{
		ewma:  targetMean,
		mu0:   targetMean,
		k:     slackK,
		h:     thresholdH,
		alpha: ewmaAlpha,
	}
}

func (w *WelfordCUSUM) Observe(x float64) WelfordCUSUMObservation {
	w.n++
	delta := x - w.mean
	w.mean += delta / float64(w.n)
	delta2 := x - w.mean
	w.m2 += delta * delta2

	var variance float64
	if w.n > 1 {
		variance = w.m2 / float64(w.n-1)
	}
	stdDev := math.Sqrt(variance)

	w.ewma = (w.alpha * x) + ((1.0 - w.alpha) * w.ewma)
	w.sPos = math.Max(0.0, w.sPos+(x-w.mu0-w.k))
	w.sNeg = math.Max(0.0, w.sNeg+(w.mu0-w.k-x))

	isAlarm := (w.sPos > w.h) || (w.sNeg > w.h)
	return WelfordCUSUMObservation{
		Count:      w.n,
		Mean:       w.mean,
		Variance:   variance,
		StdDev:     stdDev,
		EWMA:       w.ewma,
		CUSUMPos:   w.sPos,
		CUSUMNeg:   w.sNeg,
		IsAlarm:    isAlarm,
		CUSUMAlarm: isAlarm,
	}
}

func (w *WelfordCUSUM) ResetCUSUM() {
	w.sPos = 0.0
	w.sNeg = 0.0
}

// MADObservation descreve o resultado robusto a outliers calculado sobre janela deslizante.
type MADObservation struct {
	WindowCount int     `json:"windowCount"`
	Median      float64 `json:"median"`
	MAD         float64 `json:"mad"`
	ScaledMAD   float64 `json:"scaledMad"` // 1.4826 * MAD (estimador consistente de sigma)
	RobustZ     float64 `json:"robustZ"`
	IsOutlier   bool    `json:"isOutlier"`
}

// MADDetector implementa deteccao de anomalias por Median Absolute Deviation sobre um ds.RingBuffer.
// Concorrente direto do WelfordCUSUM quando ha picos extremos esporadicos que contaminariam media/variancia.
type MADDetector struct {
	ring       *ds.RingBuffer[float64]
	thresholdZ float64
}

func NewMADDetector(windowSize int, thresholdZ float64) *MADDetector {
	if windowSize < 3 {
		windowSize = 15
	}
	if thresholdZ <= 0 {
		thresholdZ = 3.5
	}
	return &MADDetector{
		ring:       ds.NewRingBuffer[float64](windowSize),
		thresholdZ: thresholdZ,
	}
}

func computeMedianSorted(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	mid := n / 2
	if n%2 == 1 {
		return sorted[mid]
	}
	return 0.5 * (sorted[mid-1] + sorted[mid])
}

// Observe registra uma nova amostra na janela circular e calcula o Z-score robusto baseado em MAD.
func (m *MADDetector) Observe(x float64) MADObservation {
	m.ring.Push(x)
	samples := m.ring.ToSlice()
	n := len(samples)
	sorted := make([]float64, n)
	copy(sorted, samples)
	sort.Float64s(sorted)

	med := computeMedianSorted(sorted)
	absDevs := make([]float64, n)
	for i, v := range sorted {
		absDevs[i] = math.Abs(v - med)
	}
	sort.Float64s(absDevs)
	mad := computeMedianSorted(absDevs)
	scaled := 1.4826 * mad

	var robustZ float64
	var isOutlier bool
	if n >= 3 {
		if scaled > 1e-9 {
			robustZ = math.Abs(x-med) / scaled
			isOutlier = robustZ > m.thresholdZ
		} else if math.Abs(x-med) > 1e-9 {
			robustZ = math.Inf(1)
			isOutlier = true
		}
	}

	return MADObservation{
		WindowCount: n,
		Median:      med,
		MAD:         mad,
		ScaledMAD:   scaled,
		RobustZ:     robustZ,
		IsOutlier:   isOutlier,
	}
}

func (m *MADDetector) Reset() {
	m.ring.Clear()
}

// ShannonEntropy calcula a entropia de informacao H(X) em bits sobre um mapa de frequencias.
func ShannonEntropy[K comparable](counts map[K]int) (entropyBits float64, totalSamples int) {
	for _, c := range counts {
		if c > 0 {
			totalSamples += c
		}
	}
	if totalSamples == 0 {
		return 0.0, 0
	}
	invTotal := 1.0 / float64(totalSamples)
	invLn2 := 1.0 / math.Log(2.0)
	for _, c := range counts {
		if c > 0 {
			p := float64(c) * invTotal
			entropyBits -= p * (math.Log(p) * invLn2)
		}
	}
	return entropyBits, totalSamples
}

// VerifyKinematics valida deslocamento cinematico Dead-Reckoning 3D.
func VerifyKinematics(x1, y1, z1 float64, t1Ms int64, x2, y2, z2 float64, t2Ms int64, maxAllowedSpeedMps, jitterAllowanceMeters float64) (valid bool, reason string, measuredSpeedMps float64) {
	dtSec := float64(t2Ms-t1Ms) * 0.001
	if dtSec <= 0.001 {
		dtSec = 0.001
	}
	if jitterAllowanceMeters <= 0 {
		jitterAllowanceMeters = 8.0
	}
	dx, dy, dz := x2-x1, y2-y1, z2-z1
	distHoriz := math.Sqrt(dx*dx + dy*dy)
	dist3D := math.Sqrt(dx*dx + dy*dy + dz*dz)

	maxHorizDist := (maxAllowedSpeedMps * dtSec) + jitterAllowanceMeters
	maxAscentDist := (math.Max(maxAllowedSpeedMps, 25.0) * dtSec) + jitterAllowanceMeters

	if distHoriz > maxHorizDist {
		return false, "horizontal_speed_exceeded", distHoriz / dtSec
	}
	if dz > maxAscentDist {
		return false, "vertical_teleport_exceeded", dz / dtSec
	}
	return true, "", dist3D / dtSec
}

// IdentityGraph implementa Disjoint-Set Union-Find com compressao de caminho e uniao por rank.
type IdentityGraph struct {
	parent      map[string]string
	rank        map[string]int
	bannedRoots map[string]string
}

func NewIdentityGraph() *IdentityGraph {
	return &IdentityGraph{
		parent:      make(map[string]string),
		rank:        make(map[string]int),
		bannedRoots: make(map[string]string),
	}
}

func (ig *IdentityGraph) Find(x string) string {
	p, ok := ig.parent[x]
	if !ok {
		ig.parent[x] = x
		ig.rank[x] = 0
		return x
	}
	if p != x {
		ig.parent[x] = ig.Find(p)
	}
	return ig.parent[x]
}

func (ig *IdentityGraph) Union(a, b string) string {
	rootA, rootB := ig.Find(a), ig.Find(b)
	if rootA == rootB {
		return rootA
	}
	rA, rB := ig.rank[rootA], ig.rank[rootB]
	var newRoot string
	if rA < rB {
		ig.parent[rootA] = rootB
		newRoot = rootB
	} else if rA > rB {
		ig.parent[rootB] = rootA
		newRoot = rootA
	} else {
		ig.parent[rootB] = rootA
		ig.rank[rootA] = rA + 1
		newRoot = rootA
	}
	if reason, ok := ig.bannedRoots[rootA]; ok {
		ig.bannedRoots[newRoot] = reason
	} else if reason, ok := ig.bannedRoots[rootB]; ok {
		ig.bannedRoots[newRoot] = reason
	}
	return newRoot
}

func (ig *IdentityGraph) LinkIdentityCluster(tokens []string) (root string, isBanned bool, banReason string) {
	if len(tokens) == 0 {
		return "", false, ""
	}
	first := tokens[0]
	root = ig.Find(first)
	for i := 1; i < len(tokens); i++ {
		root = ig.Union(first, tokens[i])
	}
	reason, banned := ig.bannedRoots[root]
	return root, banned, reason
}

func (ig *IdentityGraph) BanCluster(tokenOrID, banReason string) string {
	if banReason == "" {
		banReason = "banned_cluster"
	}
	root := ig.Find(tokenOrID)
	ig.bannedRoots[root] = banReason
	return root
}

func (ig *IdentityGraph) IsBanned(tokenOrID string) (bool, string) {
	root := ig.Find(tokenOrID)
	reason, banned := ig.bannedRoots[root]
	return banned, reason
}

// AliasEntry representa uma entrada ponderada para amostragem de Vose.
type AliasEntry[T any] struct {
	Item   T
	Weight float64
	Unique bool
}

// AliasSampler implementa o Metodo de Alias de Vose para amostragem ponderada em tempo constante O(1).
type AliasSampler[T any] struct {
	count       int
	prob        []float64
	alias       []int
	items       []T
	uniqueFlags []bool
}

func NewAliasTable[T any](entries []AliasEntry[T]) *AliasSampler[T] {
	n := len(entries)
	if n == 0 {
		panic("telemetry.NewAliasTable: tabela de amostragem nao pode ser vazia")
	}
	totalWeight := 0.0
	for _, e := range entries {
		if e.Weight < 0 {
			panic("telemetry.NewAliasTable: peso invalido")
		}
		totalWeight += e.Weight
	}
	if totalWeight <= 0 {
		panic("telemetry.NewAliasTable: soma dos pesos deve ser > 0")
	}

	prob := make([]float64, n)
	alias := make([]int, n)
	items := make([]T, n)
	uniqueFlags := make([]bool, n)
	scaled := make([]float64, n)
	var small, large []int
	scaleFactor := float64(n) / totalWeight

	for i, e := range entries {
		items[i] = e.Item
		uniqueFlags[i] = e.Unique
		s := e.Weight * scaleFactor
		scaled[i] = s
		if s < 1.0 {
			small = append(small, i)
		} else {
			large = append(large, i)
		}
	}

	for len(small) > 0 && len(large) > 0 {
		l := small[len(small)-1]
		small = small[:len(small)-1]
		g := large[len(large)-1]
		large = large[:len(large)-1]

		prob[l] = scaled[l]
		alias[l] = g
		newScaledG := (scaled[g] + scaled[l]) - 1.0
		scaled[g] = newScaledG
		if newScaledG < 1.0 {
			small = append(small, g)
		} else {
			large = append(large, g)
		}
	}

	for len(large) > 0 {
		g := large[len(large)-1]
		large = large[:len(large)-1]
		prob[g] = 1.0
		alias[g] = g
	}
	for len(small) > 0 {
		l := small[len(small)-1]
		small = small[:len(small)-1]
		prob[l] = 1.0
		alias[l] = l
	}

	return &AliasSampler[T]{
		count:       n,
		prob:        prob,
		alias:       alias,
		items:       items,
		uniqueFlags: uniqueFlags,
	}
}

func (s *AliasSampler[T]) Sample(rngFloat func() float64, rngInt func(n int) int) (item T, index int) {
	var rInt int
	if rngInt != nil {
		rInt = rngInt(s.count)
	} else {
		rInt = rand.Intn(s.count)
	}
	var rFloat float64
	if rngFloat != nil {
		rFloat = rngFloat()
	} else {
		rFloat = rand.Float64()
	}
	idx := rInt
	if rFloat >= s.prob[rInt] {
		idx = s.alias[rInt]
	}
	return s.items[idx], idx
}

func (s *AliasSampler[T]) SampleBatch(k int, rngFloat func() float64, rngInt func(n int) int) []T {
	if k <= 0 {
		return nil
	}
	out := make([]T, 0, k)
	pickedUnique := make(map[int]bool)
	maxAttempts := k * 8
	attempts := 0

	for len(out) < k && attempts < maxAttempts {
		attempts++
		item, idx := s.Sample(rngFloat, rngInt)
		if s.uniqueFlags[idx] {
			if pickedUnique[idx] {
				continue
			}
			pickedUnique[idx] = true
		}
		out = append(out, item)
	}
	return out
}

// NormalizeSignedJoaat normaliza um hash 32-bit unsigned para int32 assinado.
func NormalizeSignedJoaat(hashValue uint32) int32 {
	return int32(hashValue)
}

// Joaat calcula o hash Jenkins One-at-a-Time (32-bit lowercase).
func Joaat(input string) uint32 {
	var hash uint32
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if ch >= 'A' && ch <= 'Z' {
			ch += 32
		}
		hash += uint32(ch)
		hash += hash << 10
		hash ^= hash >> 6
	}
	hash += hash << 3
	hash ^= hash >> 11
	hash += hash << 15
	return hash
}
