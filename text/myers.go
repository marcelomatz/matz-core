package text

import "strings"

// DiffOpKind identifica a operacao elementar na sequencia minima de edicao (SES).
type DiffOpKind string

const (
	DiffEqual  DiffOpKind = "equal"
	DiffInsert DiffOpKind = "insert"
	DiffDelete DiffOpKind = "delete"
)

// DiffEdit descreve uma edicao individual produzida pelo algoritmo de Myers.
type DiffEdit[T comparable] struct {
	Kind     DiffOpKind `json:"kind"`
	OldIndex int        `json:"oldIndex"` // 0-based quando Kind != DiffInsert (-1 caso contrario)
	NewIndex int        `json:"newIndex"` // 0-based quando Kind != DiffDelete (-1 caso contrario)
	Value    T          `json:"value"`
}

// MyersDiff implementa o algoritmo O((N+M)D) de Eugene W. Myers ("An O(ND) Difference Algorithm and Its Variations", 1986)
// com poda O(N) de prefixo e sufixo identicos, evitando a explosao quadratica O(N*M) em arquivos grandes.
func MyersDiff[T comparable](a, b []T) []DiffEdit[T] {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}

	// Poda rapida de prefixo comum
	prefix := 0
	for prefix < n && prefix < m && a[prefix] == b[prefix] {
		prefix++
	}
	// Poda rapida de sufixo comum
	suffix := 0
	for suffix < (n-prefix) && suffix < (m-prefix) && a[n-1-suffix] == b[m-1-suffix] {
		suffix++
	}

	out := make([]DiffEdit[T], 0, n+m)
	for i := 0; i < prefix; i++ {
		out = append(out, DiffEdit[T]{
			Kind:     DiffEqual,
			OldIndex: i,
			NewIndex: i,
			Value:    a[i],
		})
	}

	midA := a[prefix : n-suffix]
	midB := b[prefix : m-suffix]
	if len(midA) > 0 || len(midB) > 0 {
		midEdits := myersCore(midA, midB, prefix, prefix)
		out = append(out, midEdits...)
	}

	for i := 0; i < suffix; i++ {
		oldIdx := n - suffix + i
		newIdx := m - suffix + i
		out = append(out, DiffEdit[T]{
			Kind:     DiffEqual,
			OldIndex: oldIdx,
			NewIndex: newIdx,
			Value:    a[oldIdx],
		})
	}
	return out
}

func myersCore[T comparable](a, b []T, offsetA, offsetB int) []DiffEdit[T] {
	n, m := len(a), len(b)
	if n == 0 {
		res := make([]DiffEdit[T], m)
		for j := 0; j < m; j++ {
			res[j] = DiffEdit[T]{Kind: DiffInsert, OldIndex: -1, NewIndex: offsetB + j, Value: b[j]}
		}
		return res
	}
	if m == 0 {
		res := make([]DiffEdit[T], n)
		for i := 0; i < n; i++ {
			res[i] = DiffEdit[T]{Kind: DiffDelete, OldIndex: offsetA + i, NewIndex: -1, Value: a[i]}
		}
		return res
	}

	maxD := n + m
	offset := maxD
	v := make([]int, 2*maxD+1)
	var trace [][]int

	foundD := maxD
	for d := 0; d <= maxD; d++ {
		snapshot := make([]int, 2*d+1)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			snapshot[k+d] = x
			if x >= n && y >= m {
				trace = append(trace, snapshot)
				foundD = d
				goto backtrack
			}
		}
		trace = append(trace, snapshot)
	}

backtrack:
	var rev []DiffEdit[T]
	x, y := n, m
	for d := foundD; d > 0; d-- {
		prevSnap := trace[d-1]
		prevD := d - 1
		getPrevV := func(k int) int {
			return prevSnap[k+prevD]
		}
		k := x - y
		var prevK int
		if k == -d || (k != d && getPrevV(k-1) < getPrevV(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := getPrevV(prevK)
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, DiffEdit[T]{
				Kind:     DiffEqual,
				OldIndex: offsetA + x,
				NewIndex: offsetB + y,
				Value:    a[x],
			})
		}
		if d > 0 {
			if x == prevX {
				y--
				rev = append(rev, DiffEdit[T]{
					Kind:     DiffInsert,
					OldIndex: -1,
					NewIndex: offsetB + y,
					Value:    b[y],
				})
			} else {
				x--
				rev = append(rev, DiffEdit[T]{
					Kind:     DiffDelete,
					OldIndex: offsetA + x,
					NewIndex: -1,
					Value:    a[x],
				})
			}
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, DiffEdit[T]{
			Kind:     DiffEqual,
			OldIndex: offsetA + x,
			NewIndex: offsetB + y,
			Value:    a[x],
		})
	}

	out := make([]DiffEdit[T], len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out
}

// MyersDiffLines normaliza finais de linha CRLF/LF e executa MyersDiff sobre as linhas de dois textos.
func MyersDiffLines(oldText, newText string) []DiffEdit[string] {
	oldText = strings.ReplaceAll(oldText, "\r\n", "\n")
	newText = strings.ReplaceAll(newText, "\r\n", "\n")
	var oldLines, newLines []string
	if oldText != "" {
		oldLines = strings.Split(oldText, "\n")
	}
	if newText != "" {
		newLines = strings.Split(newText, "\n")
	}
	return MyersDiff(oldLines, newLines)
}
