package text

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// BM25Hit representa um documento ranqueado pelo indice invertido BM25 em memoria.
type BM25Hit struct {
	DocID string  `json:"docId"`
	Score float64 `json:"score"`
}

// BM25Index implementa Okapi BM25 (Robertson & Zaragoza) embarcado em memoria sem dependencias externas.
type BM25Index struct {
	k1        float64
	b         float64
	docLen    map[string]int
	docTerms  map[string]map[string]int
	postings  map[string]map[string]int // term -> docID -> tf
	totalLen  int
}

// NewBM25Index cria um indice BM25 configuravel (defaults recomendados: k1=1.2, b=0.75).
func NewBM25Index(k1, b float64) *BM25Index {
	if k1 <= 0 {
		k1 = 1.2
	}
	if b < 0 || b > 1 {
		b = 0.75
	}
	return &BM25Index{
		k1:       k1,
		b:        b,
		docLen:   make(map[string]int),
		docTerms: make(map[string]map[string]int),
		postings: make(map[string]map[string]int),
	}
}

func tokenizeBM25(raw string) []string {
	var tokens []string
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			tok := buf.String()
			if len(tok) >= 2 {
				tokens = append(tokens, tok)
			}
			buf.Reset()
		}
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func (idx *BM25Index) DocCount() int { return len(idx.docLen) }

// Upsert indexa ou reindexa o conteudo de `docID`.
func (idx *BM25Index) Upsert(docID, content string) {
	idx.Remove(docID)
	tokens := tokenizeBM25(content)
	freqs := make(map[string]int, len(tokens))
	for _, tok := range tokens {
		freqs[tok]++
	}
	idx.docLen[docID] = len(tokens)
	idx.docTerms[docID] = freqs
	idx.totalLen += len(tokens)

	for term, tf := range freqs {
		bucket, ok := idx.postings[term]
		if !ok {
			bucket = make(map[string]int)
			idx.postings[term] = bucket
		}
		bucket[docID] = tf
	}
}

// Remove exclui um documento do indice invertido.
func (idx *BM25Index) Remove(docID string) bool {
	prevLen, exists := idx.docLen[docID]
	if !exists {
		return false
	}
	idx.totalLen -= prevLen
	delete(idx.docLen, docID)
	for term := range idx.docTerms[docID] {
		if bucket, ok := idx.postings[term]; ok {
			delete(bucket, docID)
			if len(bucket) == 0 {
				delete(idx.postings, term)
			}
		}
	}
	delete(idx.docTerms, docID)
	return true
}

// Search executa uma consulta multi-termo retornando os `topK` documentos mais relevantes.
func (idx *BM25Index) Search(query string, topK int) []BM25Hit {
	nDocs := len(idx.docLen)
	if nDocs == 0 {
		return nil
	}
	qTokens := tokenizeBM25(query)
	if len(qTokens) == 0 {
		return nil
	}

	avgDL := float64(idx.totalLen) / float64(nDocs)
	if avgDL <= 0 {
		avgDL = 1.0
	}

	scores := make(map[string]float64)
	seenQueryTerms := make(map[string]bool, len(qTokens))
	for _, qt := range qTokens {
		if seenQueryTerms[qt] {
			continue
		}
		seenQueryTerms[qt] = true

		bucket, ok := idx.postings[qt]
		if !ok || len(bucket) == 0 {
			continue
		}
		df := float64(len(bucket))
		idf := math.Log(1.0 + (float64(nDocs)-df+0.5)/(df+0.5))

		for docID, tfInt := range bucket {
			tf := float64(tfInt)
			dl := float64(idx.docLen[docID])
			norm := tf + idx.k1*(1.0-idx.b+idx.b*(dl/avgDL))
			scores[docID] += idf * ((tf * (idx.k1 + 1.0)) / norm)
		}
	}

	hits := make([]BM25Hit, 0, len(scores))
	for docID, sc := range scores {
		if sc > 0 {
			hits = append(hits, BM25Hit{DocID: docID, Score: sc})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].DocID < hits[j].DocID
		}
		return hits[i].Score > hits[j].Score
	})
	if topK > 0 && len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}
