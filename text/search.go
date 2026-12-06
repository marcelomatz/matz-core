package text

import (
	"sort"
	"strings"
	"unicode"
)

// RadixMatch representa uma entrada encontrada por busca de prefixo na RadixTree.
type RadixMatch[V any] struct {
	Key   string `json:"key"`
	Value V      `json:"value"`
}

type radixNode[V any] struct {
	prefix   string
	hasVal   bool
	val      V
	children []*radixNode[V]
}

// RadixTree implementa uma Compact Trie (Patricia / Radix Tree) para roteamento e autocomplete em O(|prefix|).
type RadixTree[V any] struct {
	root *radixNode[V]
	size int
}

func NewRadixTree[V any]() *RadixTree[V] {
	return &RadixTree[V]{
		root: &radixNode[V]{},
	}
}

func (rt *RadixTree[V]) Size() int { return rt.size }

func longestCommonPrefix(a, b string) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	i := 0
	for i < limit && a[i] == b[i] {
		i++
	}
	return i
}

func (n *radixNode[V]) findChildIdx(firstByte byte) int {
	for i, ch := range n.children {
		if len(ch.prefix) > 0 && ch.prefix[0] == firstByte {
			return i
		}
	}
	return -1
}

func (n *radixNode[V]) sortChildren() {
	sort.Slice(n.children, func(i, j int) bool {
		return n.children[i].prefix < n.children[j].prefix
	})
}

// Insert insere ou substitui o valor associado a `key`.
func (rt *RadixTree[V]) Insert(key string, val V) {
	curr := rt.root
	rem := key
	for {
		if rem == "" {
			if !curr.hasVal {
				rt.size++
			}
			curr.hasVal = true
			curr.val = val
			return
		}
		idx := curr.findChildIdx(rem[0])
		if idx == -1 {
			curr.children = append(curr.children, &radixNode[V]{
				prefix: rem,
				hasVal: true,
				val:    val,
			})
			curr.sortChildren()
			rt.size++
			return
		}
		child := curr.children[idx]
		lcp := longestCommonPrefix(rem, child.prefix)
		if lcp == len(child.prefix) {
			curr = child
			rem = rem[lcp:]
			continue
		}
		// Divide aresta comprimida
		split := &radixNode[V]{
			prefix: child.prefix[:lcp],
		}
		child.prefix = child.prefix[lcp:]
		split.children = []*radixNode[V]{child}

		remRest := rem[lcp:]
		if remRest == "" {
			split.hasVal = true
			split.val = val
		} else {
			split.children = append(split.children, &radixNode[V]{
				prefix: remRest,
				hasVal: true,
				val:    val,
			})
			split.sortChildren()
		}
		curr.children[idx] = split
		rt.size++
		return
	}
}

// Get busca correspondencia exata em O(|key|).
func (rt *RadixTree[V]) Get(key string) (V, bool) {
	curr := rt.root
	rem := key
	for rem != "" {
		idx := curr.findChildIdx(rem[0])
		if idx == -1 {
			var zero V
			return zero, false
		}
		child := curr.children[idx]
		if !strings.HasPrefix(rem, child.prefix) {
			var zero V
			return zero, false
		}
		rem = rem[len(child.prefix):]
		curr = child
	}
	if !curr.hasVal {
		var zero V
		return zero, false
	}
	return curr.val, true
}

// Delete remove uma chave e recomprime arestas redundantes caso possivel.
func (rt *RadixTree[V]) Delete(key string) bool {
	var deleted bool
	var walk func(n *radixNode[V], rem string)
	walk = func(n *radixNode[V], rem string) {
		if rem == "" {
			if n.hasVal {
				n.hasVal = false
				var zero V
				n.val = zero
				rt.size--
				deleted = true
			}
			return
		}
		idx := n.findChildIdx(rem[0])
		if idx == -1 {
			return
		}
		child := n.children[idx]
		if !strings.HasPrefix(rem, child.prefix) {
			return
		}
		walk(child, rem[len(child.prefix):])
		if !deleted {
			return
		}
		if !child.hasVal && len(child.children) == 0 {
			n.children = append(n.children[:idx], n.children[idx+1:]...)
		} else if !child.hasVal && len(child.children) == 1 {
			grand := child.children[0]
			grand.prefix = child.prefix + grand.prefix
			n.children[idx] = grand
		}
	}
	walk(rt.root, key)
	return deleted
}

// PrefixSearch retorna em ordem lexicografica todas as chaves que iniciam por `prefix` (ate `limit`, ou todas se limit <= 0).
func (rt *RadixTree[V]) PrefixSearch(prefix string, limit int) []RadixMatch[V] {
	curr := rt.root
	rem := prefix
	matchedPrefix := ""

	for rem != "" {
		idx := curr.findChildIdx(rem[0])
		if idx == -1 {
			return nil
		}
		child := curr.children[idx]
		lcp := longestCommonPrefix(rem, child.prefix)
		if lcp == len(rem) {
			matchedPrefix += child.prefix
			curr = child
			rem = ""
			break
		}
		if lcp == len(child.prefix) {
			matchedPrefix += child.prefix
			rem = rem[lcp:]
			curr = child
			continue
		}
		return nil
	}

	var out []RadixMatch[V]
	var collect func(n *radixNode[V], acc string)
	collect = func(n *radixNode[V], acc string) {
		if limit > 0 && len(out) >= limit {
			return
		}
		if n.hasVal {
			out = append(out, RadixMatch[V]{Key: acc, Value: n.val})
			if limit > 0 && len(out) >= limit {
				return
			}
		}
		for _, ch := range n.children {
			collect(ch, acc+ch.prefix)
			if limit > 0 && len(out) >= limit {
				return
			}
		}
	}
	collect(curr, matchedPrefix)
	return out
}

// FuzzyMatchResult contem a pontuacao e os indices de runes casados no estilo FZF / Smith-Waterman.
type FuzzyMatchResult struct {
	Score     int   `json:"score"`
	Positions []int `json:"positions"` // indices de rune 0-based no candidato
}

// FuzzyRankedItem agrupa um item ranqueado pelo FuzzyRank.
type FuzzyRankedItem[T any] struct {
	Item      T     `json:"item"`
	Score     int   `json:"score"`
	Positions []int `json:"positions"`
}

func isWordBoundarySep(r rune) bool {
	return r == '/' || r == '\\' || r == '_' || r == '-' || r == '.' || r == ':' || unicode.IsSpace(r)
}

// FuzzyMatch avalia se todos os caracteres nao-espaco de `query` ocorrem em ordem dentro de `candidate`,
// atribuindo bonus para sequencias adjacentes, inicio de palavra, CamelCase e casamento exato de caixa.
func FuzzyMatch(query, candidate string) (FuzzyMatchResult, bool) {
	qTrim := strings.TrimSpace(query)
	if qTrim == "" {
		return FuzzyMatchResult{Score: 1, Positions: nil}, true
	}
	qRunes := []rune(qTrim)
	cRunes := []rune(candidate)
	if len(qRunes) > len(cRunes) {
		return FuzzyMatchResult{}, false
	}

	qLower := make([]rune, len(qRunes))
	for i, r := range qRunes {
		qLower[i] = unicode.ToLower(r)
	}
	cLower := make([]rune, len(cRunes))
	for i, r := range cRunes {
		cLower[i] = unicode.ToLower(r)
	}

	// Passagem rapida de viabilidade + limite direito para busca de melhor ancoragem
	qi := 0
	for ci := 0; ci < len(cLower) && qi < len(qLower); ci++ {
		if cLower[ci] == qLower[qi] {
			qi++
		}
	}
	if qi < len(qLower) {
		return FuzzyMatchResult{}, false
	}

	const (
		scoreMatch       = 16
		bonusBoundary    = 20
		bonusFirstChar   = 32
		bonusCamelCase   = 22
		bonusConsecutive = 24
		bonusExactCase   = 4
		penaltyLeading   = -4
		penaltyGapStart  = -3
		penaltyGapExt    = -1
		negInf           = -1 << 28
	)

	m := len(qLower)
	n := len(cLower)
	// DP estilo Smith-Waterman alinhando todos os m caracteres da query sobre n caracteres do candidato
	dpMatch := make([][]int, m)
	dpBest := make([][]int, m)
	prevIdx := make([][]int, m)
	for i := 0; i < m; i++ {
		dpMatch[i] = make([]int, n)
		dpBest[i] = make([]int, n)
		prevIdx[i] = make([]int, n)
		for j := 0; j < n; j++ {
			dpMatch[i][j] = negInf
			dpBest[i][j] = negInf
			prevIdx[i][j] = -1
		}
	}

	charBonus := func(j int) int {
		if j == 0 {
			return bonusFirstChar
		}
		prev := cRunes[j-1]
		curr := cRunes[j]
		if isWordBoundarySep(prev) && !isWordBoundarySep(curr) {
			return bonusBoundary
		}
		if unicode.IsLower(prev) && unicode.IsUpper(curr) {
			return bonusCamelCase
		}
		return 0
	}

	bestPrevScore := negInf
	bestPrevPos := -1
	for j := 0; j < n; j++ {
		if cLower[j] == qLower[0] {
			leadPen := j * penaltyLeading
			if leadPen < -24 {
				leadPen = -24
			}
			s := scoreMatch + charBonus(j) + leadPen
			if cRunes[j] == qRunes[0] {
				s += bonusExactCase
			}
			dpMatch[0][j] = s
			prevIdx[0][j] = -1
		}
		if dpMatch[0][j] > bestPrevScore {
			bestPrevScore = dpMatch[0][j]
			bestPrevPos = j
		}
		dpBest[0][j] = bestPrevScore
		_ = bestPrevPos
	}

	for i := 1; i < m; i++ {
		runBestScore := negInf
		runBestIdx := -1
		for j := i; j < n; j++ {
			// Atualiza melhor candidato nao-adjacente para (i-1, k) com k <= j-1
			prevCand := dpMatch[i-1][j-1]
			if prevCand > negInf {
				// Normaliza penalidade de gap linearmente
				adjusted := prevCand - (j-1)*penaltyGapExt + penaltyGapStart
				if adjusted > runBestScore {
					runBestScore = adjusted
					runBestIdx = j - 1
				}
			}
			if cLower[j] != qLower[i] {
				continue
			}

			bestHere := negInf
			chosenPrev := -1

			// Opcao A: adjacente imediato (j-1)
			if dpMatch[i-1][j-1] > negInf {
				cand := dpMatch[i-1][j-1] + scoreMatch + bonusConsecutive + charBonus(j)
				if cRunes[j] == qRunes[i] {
					cand += bonusExactCase
				}
				bestHere = cand
				chosenPrev = j - 1
			}

			// Opcao B: salto sobre lacuna a partir de runBestIdx < j-1
			if runBestIdx >= 0 && runBestScore > negInf {
				gapScore := runBestScore + (j-1)*penaltyGapExt + scoreMatch + charBonus(j)
				if cRunes[j] == qRunes[i] {
					gapScore += bonusExactCase
				}
				if gapScore > bestHere {
					bestHere = gapScore
					chosenPrev = runBestIdx
				}
			}

			dpMatch[i][j] = bestHere
			prevIdx[i][j] = chosenPrev
		}
	}

	bestEnd := -1
	bestTotal := negInf
	for j := m - 1; j < n; j++ {
		if dpMatch[m-1][j] > bestTotal {
			bestTotal = dpMatch[m-1][j]
			bestEnd = j
		}
	}
	if bestEnd == -1 || bestTotal <= negInf/2 {
		return FuzzyMatchResult{}, false
	}

	// Leve preferencia por candidatos mais enxutos em caso de empate estrutural
	bestTotal -= (n - m)

	positions := make([]int, m)
	currJ := bestEnd
	for i := m - 1; i >= 0; i-- {
		positions[i] = currJ
		currJ = prevIdx[i][currJ]
	}
	return FuzzyMatchResult{
		Score:     bestTotal,
		Positions: positions,
	}, true
}

// FuzzyRank filtra e ordena uma colecao por relevancia decrescente usando FuzzyMatch.
func FuzzyRank[T any](query string, items []T, extract func(T) string, limit int) []FuzzyRankedItem[T] {
	var ranked []FuzzyRankedItem[T]
	for _, it := range items {
		res, ok := FuzzyMatch(query, extract(it))
		if ok {
			ranked = append(ranked, FuzzyRankedItem[T]{
				Item:      it,
				Score:     res.Score,
				Positions: res.Positions,
			})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].Score > ranked[j].Score
	})
	if limit > 0 && len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked
}
