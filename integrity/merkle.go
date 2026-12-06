package integrity

import (
	"crypto/sha256"
	"encoding/hex"
)

// MerkleProofStep representa um irmao em um caminho de prova de inclusao O(log N).
type MerkleProofStep struct {
	SiblingHash string `json:"siblingHash"`
	IsLeft      bool   `json:"isLeft"` // true se SiblingHash fica a esquerda na concatenacao
}

// MerkleProof encapsula uma prova de inclusao verificavel de forma independente.
type MerkleProof struct {
	LeafIndex int               `json:"leafIndex"`
	LeafHash  string            `json:"leafHash"`
	Steps     []MerkleProofStep `json:"steps"`
	RootHash  string            `json:"rootHash"`
}

// MerkleTree implementa uma arvore de Merkle SHA-256 com separacao de dominio (RFC 6962: 0x00 folha, 0x01 no interno).
type MerkleTree struct {
	leafCount int
	levels    [][]string // levels[0] = folhas, levels[last][0] = raiz
}

func hashLeaf(payload string) string {
	h := sha256.New()
	h.Write([]byte{0x00})
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))
}

func hashNodes(leftHex, rightHex string) string {
	h := sha256.New()
	h.Write([]byte{0x01})
	h.Write([]byte(leftHex))
	h.Write([]byte("|"))
	h.Write([]byte(rightHex))
	return hex.EncodeToString(h.Sum(nil))
}

// NewMerkleTree constroi uma MerkleTree sobre os dados das folhas em O(N).
func NewMerkleTree(leaves []string) *MerkleTree {
	if len(leaves) == 0 {
		emptyRoot, _ := SHA256("MATZ_EMPTY_MERKLE_ROOT")
		return &MerkleTree{
			leafCount: 0,
			levels:    [][]string{{emptyRoot}},
		}
	}

	lvl0 := make([]string, len(leaves))
	for i, leaf := range leaves {
		lvl0[i] = hashLeaf(leaf)
	}

	levels := [][]string{lvl0}
	curr := lvl0
	for len(curr) > 1 {
		nextLen := (len(curr) + 1) / 2
		next := make([]string, nextLen)
		for i := 0; i < len(curr); i += 2 {
			left := curr[i]
			right := left
			if i+1 < len(curr) {
				right = curr[i+1]
			}
			next[i/2] = hashNodes(left, right)
		}
		levels = append(levels, next)
		curr = next
	}

	return &MerkleTree{
		leafCount: len(leaves),
		levels:    levels,
	}
}

func (mt *MerkleTree) LeafCount() int { return mt.leafCount }

func (mt *MerkleTree) RootHash() string {
	top := mt.levels[len(mt.levels)-1]
	return top[0]
}

// LeafHash retorna o hash individual da folha no indice solicitado.
func (mt *MerkleTree) LeafHash(index int) (string, bool) {
	if mt.leafCount == 0 || index < 0 || index >= mt.leafCount {
		return "", false
	}
	return mt.levels[0][index], true
}

// GenerateProof gera a prova de inclusao para a folha `index` em O(log N).
func (mt *MerkleTree) GenerateProof(index int) (MerkleProof, bool) {
	if mt.leafCount == 0 || index < 0 || index >= mt.leafCount {
		return MerkleProof{}, false
	}
	var steps []MerkleProofStep
	idx := index
	for lvl := 0; lvl < len(mt.levels)-1; lvl++ {
		nodes := mt.levels[lvl]
		if idx%2 == 0 {
			sibIdx := idx + 1
			sibHash := nodes[idx] // duplica se impar no final do nivel
			if sibIdx < len(nodes) {
				sibHash = nodes[sibIdx]
			}
			steps = append(steps, MerkleProofStep{
				SiblingHash: sibHash,
				IsLeft:      false,
			})
		} else {
			steps = append(steps, MerkleProofStep{
				SiblingHash: nodes[idx-1],
				IsLeft:      true,
			})
		}
		idx /= 2
	}
	return MerkleProof{
		LeafIndex: index,
		LeafHash:  mt.levels[0][index],
		Steps:     steps,
		RootHash:  mt.RootHash(),
	}, true
}

// VerifyMerkleProof valida em O(log N) se `leafPayload` pertence a uma arvore com raiz `expectedRoot`.
func VerifyMerkleProof(leafPayload string, proof MerkleProof, expectedRoot string) bool {
	curr := hashLeaf(leafPayload)
	if !ConstantTimeEquals(curr, proof.LeafHash) {
		return false
	}
	for _, step := range proof.Steps {
		if step.IsLeft {
			curr = hashNodes(step.SiblingHash, curr)
		} else {
			curr = hashNodes(curr, step.SiblingHash)
		}
	}
	return ConstantTimeEquals(curr, expectedRoot)
}

// DiffMerkleLeaves identifica os indices de folhas divergentes entre duas arvores podando subarvores iguais.
func DiffMerkleLeaves(a, b *MerkleTree) []int {
	if a == nil || b == nil {
		return nil
	}
	if a.leafCount == b.leafCount && len(a.levels) == len(b.levels) && ConstantTimeEquals(a.RootHash(), b.RootHash()) {
		return nil
	}
	maxLeaves := a.leafCount
	if b.leafCount > maxLeaves {
		maxLeaves = b.leafCount
	}
	if len(a.levels) != len(b.levels) || a.leafCount != b.leafCount {
		var diffs []int
		for i := 0; i < maxLeaves; i++ {
			ha, oka := a.LeafHash(i)
			hb, okb := b.LeafHash(i)
			if !oka || !okb || !ConstantTimeEquals(ha, hb) {
				diffs = append(diffs, i)
			}
		}
		return diffs
	}

	var diffs []int
	var walk func(lvl, idx int)
	walk = func(lvl, idx int) {
		if idx >= len(a.levels[lvl]) || idx >= len(b.levels[lvl]) {
			return
		}
		if ConstantTimeEquals(a.levels[lvl][idx], b.levels[lvl][idx]) {
			return
		}
		if lvl == 0 {
			diffs = append(diffs, idx)
			return
		}
		walk(lvl-1, idx*2)
		if idx*2+1 < len(a.levels[lvl-1]) {
			walk(lvl-1, idx*2+1)
		}
	}
	walk(len(a.levels)-1, 0)
	return diffs
}
