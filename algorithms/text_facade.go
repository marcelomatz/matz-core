package algorithms

import "github.com/marcelomatz/matz-core/text"

type PieceTable = text.PieceTable
type DiffOpKind = text.DiffOpKind
type DiffEdit[T comparable] = text.DiffEdit[T]
type RadixMatch[V any] = text.RadixMatch[V]
type RadixTree[V any] = text.RadixTree[V]
type FuzzyMatchResult = text.FuzzyMatchResult
type FuzzyRankedItem[T any] = text.FuzzyRankedItem[T]
type BM25Hit = text.BM25Hit
type BM25Index = text.BM25Index

const (
	DiffEqual  = text.DiffEqual
	DiffInsert = text.DiffInsert
	DiffDelete = text.DiffDelete
)

func NewPieceTable(initial string) *PieceTable {
	return text.NewPieceTable(initial)
}

func MyersDiff[T comparable](a, b []T) []DiffEdit[T] {
	return text.MyersDiff(a, b)
}

func MyersDiffLines(oldText, newText string) []DiffEdit[string] {
	return text.MyersDiffLines(oldText, newText)
}

func NewRadixTree[V any]() *RadixTree[V] {
	return text.NewRadixTree[V]()
}

func FuzzyMatch(query, candidate string) (FuzzyMatchResult, bool) {
	return text.FuzzyMatch(query, candidate)
}

func FuzzyRank[T any](query string, items []T, extract func(T) string, limit int) []FuzzyRankedItem[T] {
	return text.FuzzyRank(query, items, extract, limit)
}

func NewBM25Index(k1, b float64) *BM25Index {
	return text.NewBM25Index(k1, b)
}
