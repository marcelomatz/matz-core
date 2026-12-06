// Package text fornece estruturas e algoritmos especializados para edicao de texto/codigo,
// comparacao minima e busca local instantanea (PieceTable, MyersDiff, RadixTree, FuzzyMatch e BM25).
package text

import "strings"

type pieceBufferKind uint8

const (
	pieceOriginal pieceBufferKind = iota
	pieceAdd
)

type piece struct {
	source pieceBufferKind
	start  int // offset em runes
	length int // comprimento em runes
}

// PieceTable implementa a estrutura de edicao de texto usada por editores modernos (VS Code / byCode / Writtt).
// Mantem o buffer original imutavel e um buffer append-only de adicoes em runes UTF-8,
// suportando Insert, Delete, Slice e pilhas estruturais de Undo/Redo sem copiar o documento inteiro.
type PieceTable struct {
	origRunes []rune
	addRunes  []rune
	pieces    []piece
	totalLen  int
	undoStack [][]piece
	redoStack [][]piece
}

// NewPieceTable cria uma PieceTable inicializada com o conteudo `initial`.
func NewPieceTable(initial string) *PieceTable {
	orig := []rune(initial)
	var pcs []piece
	if len(orig) > 0 {
		pcs = []piece{{source: pieceOriginal, start: 0, length: len(orig)}}
	}
	return &PieceTable{
		origRunes: orig,
		pieces:    pcs,
		totalLen:  len(orig),
	}
}

func clonePieces(src []piece) []piece {
	out := make([]piece, len(src))
	copy(out, src)
	return out
}

func recalcLen(pcs []piece) int {
	total := 0
	for _, p := range pcs {
		total += p.length
	}
	return total
}

func (pt *PieceTable) pushUndoSnapshot() {
	pt.undoStack = append(pt.undoStack, clonePieces(pt.pieces))
	pt.redoStack = pt.redoStack[:0]
}

func (pt *PieceTable) LenRunes() int   { return pt.totalLen }
func (pt *PieceTable) PieceCount() int { return len(pt.pieces) }
func (pt *PieceTable) CanUndo() bool   { return len(pt.undoStack) > 0 }
func (pt *PieceTable) CanRedo() bool   { return len(pt.redoStack) > 0 }

// Insert insere `str` na posicao de rune `runeOffset` (limitada a [0..LenRunes()]).
func (pt *PieceTable) Insert(runeOffset int, str string) {
	if str == "" {
		return
	}
	if runeOffset < 0 {
		runeOffset = 0
	}
	if runeOffset > pt.totalLen {
		runeOffset = pt.totalLen
	}
	pt.pushUndoSnapshot()

	added := []rune(str)
	addStart := len(pt.addRunes)
	pt.addRunes = append(pt.addRunes, added...)
	newPiece := piece{source: pieceAdd, start: addStart, length: len(added)}

	if len(pt.pieces) == 0 {
		pt.pieces = []piece{newPiece}
		pt.totalLen = len(added)
		return
	}

	if runeOffset == pt.totalLen {
		last := &pt.pieces[len(pt.pieces)-1]
		if last.source == pieceAdd && last.start+last.length == addStart {
			last.length += len(added)
		} else {
			pt.pieces = append(pt.pieces, newPiece)
		}
		pt.totalLen += len(added)
		return
	}

	pos := 0
	for i, p := range pt.pieces {
		if runeOffset == pos {
			next := make([]piece, 0, len(pt.pieces)+1)
			next = append(next, pt.pieces[:i]...)
			next = append(next, newPiece)
			next = append(next, pt.pieces[i:]...)
			pt.pieces = next
			pt.totalLen += len(added)
			return
		}
		if runeOffset < pos+p.length {
			leftLen := runeOffset - pos
			rightLen := p.length - leftLen
			left := piece{source: p.source, start: p.start, length: leftLen}
			right := piece{source: p.source, start: p.start + leftLen, length: rightLen}

			next := make([]piece, 0, len(pt.pieces)+2)
			next = append(next, pt.pieces[:i]...)
			next = append(next, left, newPiece, right)
			next = append(next, pt.pieces[i+1:]...)
			pt.pieces = next
			pt.totalLen += len(added)
			return
		}
		pos += p.length
	}
}

// Delete remove `runeLength` runes a partir de `runeOffset`.
func (pt *PieceTable) Delete(runeOffset int, runeLength int) {
	if runeLength <= 0 || pt.totalLen == 0 || runeOffset >= pt.totalLen {
		return
	}
	if runeOffset < 0 {
		runeLength += runeOffset
		runeOffset = 0
	}
	if runeLength <= 0 {
		return
	}
	endOffset := runeOffset + runeLength
	if endOffset > pt.totalLen {
		endOffset = pt.totalLen
	}
	pt.pushUndoSnapshot()

	var next []piece
	pos := 0
	for _, p := range pt.pieces {
		pStart := pos
		pEnd := pos + p.length
		pos = pEnd

		if pEnd <= runeOffset || pStart >= endOffset {
			next = append(next, p)
			continue
		}
		if pStart < runeOffset {
			keepLeft := runeOffset - pStart
			next = append(next, piece{source: p.source, start: p.start, length: keepLeft})
		}
		if pEnd > endOffset {
			skip := endOffset - pStart
			keepRight := pEnd - endOffset
			next = append(next, piece{source: p.source, start: p.start + skip, length: keepRight})
		}
	}
	pt.pieces = next
	pt.totalLen = recalcLen(next)
}

func (pt *PieceTable) pieceRunes(p piece) []rune {
	if p.source == pieceOriginal {
		return pt.origRunes[p.start : p.start+p.length]
	}
	return pt.addRunes[p.start : p.start+p.length]
}

// Text materializa o documento completo atual como string UTF-8.
func (pt *PieceTable) Text() string {
	if pt.totalLen == 0 {
		return ""
	}
	var sb strings.Builder
	sb.Grow(pt.totalLen)
	for _, p := range pt.pieces {
		for _, r := range pt.pieceRunes(p) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// Slice extrai o intervalo de runes `[startRune, endRune)` sem materializar o restante do documento.
func (pt *PieceTable) Slice(startRune, endRune int) string {
	if startRune < 0 {
		startRune = 0
	}
	if endRune > pt.totalLen {
		endRune = pt.totalLen
	}
	if startRune >= endRune {
		return ""
	}
	var sb strings.Builder
	sb.Grow(endRune - startRune)
	pos := 0
	for _, p := range pt.pieces {
		pStart := pos
		pEnd := pos + p.length
		pos = pEnd
		if pEnd <= startRune {
			continue
		}
		if pStart >= endRune {
			break
		}
		subStart := 0
		if startRune > pStart {
			subStart = startRune - pStart
		}
		subEnd := p.length
		if endRune < pEnd {
			subEnd = endRune - pStart
		}
		runes := pt.pieceRunes(p)
		for _, r := range runes[subStart:subEnd] {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// Undo reverte a ultima edicao estrutural em O(P) onde P e o numero de pieces.
func (pt *PieceTable) Undo() bool {
	if len(pt.undoStack) == 0 {
		return false
	}
	pt.redoStack = append(pt.redoStack, clonePieces(pt.pieces))
	last := pt.undoStack[len(pt.undoStack)-1]
	pt.undoStack = pt.undoStack[:len(pt.undoStack)-1]
	pt.pieces = last
	pt.totalLen = recalcLen(last)
	return true
}

// Redo reaplica a ultima edicao desfeita.
func (pt *PieceTable) Redo() bool {
	if len(pt.redoStack) == 0 {
		return false
	}
	pt.undoStack = append(pt.undoStack, clonePieces(pt.pieces))
	last := pt.redoStack[len(pt.redoStack)-1]
	pt.redoStack = pt.redoStack[:len(pt.redoStack)-1]
	pt.pieces = last
	pt.totalLen = recalcLen(last)
	return true
}
