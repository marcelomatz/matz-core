package integrity

import (
	"fmt"
	"testing"
)

func TestHashesReplayAndForensicChain(t *testing.T) {
	h1, raw := SHA256("matz")
	if len(h1) != 64 || len(raw) != 32 {
		t.Fatalf("invalid sha256 output")
	}
	mac1, _ := HMACSHA256("secret", "payload")
	mac2, _ := HMACSHA256("secret", "payload")
	if !ConstantTimeEquals(mac1, mac2) || ConstantTimeEquals(mac1, "diff") {
		t.Fatalf("unexpected hmac/constant time result")
	}

	rw := NewReplayWindow()
	if ok, reason := rw.VerifyAndMark(0); ok || reason != "invalid_seq" {
		t.Fatalf("expected invalid_seq")
	}
	if ok, _ := rw.VerifyAndMark(10); !ok {
		t.Fatalf("expected seq 10 accepted")
	}
	if ok, reason := rw.VerifyAndMark(10); ok || reason != "replay_detected" {
		t.Fatalf("expected replay_detected")
	}
	if ok, _ := rw.VerifyAndMark(8); !ok {
		t.Fatalf("expected seq 8 inside window accepted")
	}
	if ok, _ := rw.VerifyAndMark(100); !ok {
		t.Fatalf("expected jump to 100 accepted")
	}
	if ok, reason := rw.VerifyAndMark(10); ok || reason != "seq_too_old" {
		t.Fatalf("expected seq_too_old")
	}

	fc := NewForensicChain("")
	fc.Append(1000, "vault", "op", "unlock", "{}")
	fc.Append(2000, "vault", "op", "write", "{\"id\":1}")
	if fc.Sequence() != 2 || len(fc.Records()) != 2 || fc.LastHash() == "" || !fc.Verify() {
		t.Fatalf("forensic chain verification failed")
	}
}

func TestMerkleTreeProofsAndDiff(t *testing.T) {
	empty := NewMerkleTree(nil)
	if empty.LeafCount() != 0 || empty.RootHash() == "" {
		t.Fatalf("unexpected empty merkle tree")
	}

	leavesA := []string{"doc1:v1", "doc2:v1", "doc3:v1", "doc4:v1", "doc5:v1"}
	treeA := NewMerkleTree(leavesA)
	if treeA.LeafCount() != 5 {
		t.Fatalf("expected 5 leaves")
	}

	for i, payload := range leavesA {
		proof, ok := treeA.GenerateProof(i)
		if !ok {
			t.Fatalf("failed proof generation for %d", i)
		}
		if !VerifyMerkleProof(payload, proof, treeA.RootHash()) {
			t.Fatalf("valid proof rejected at %d", i)
		}
		if VerifyMerkleProof(payload+":tampered", proof, treeA.RootHash()) {
			t.Fatalf("tampered payload accepted at %d", i)
		}
	}

	// Arvore identica nao deve produzir divergencias
	treeSame := NewMerkleTree(leavesA)
	if diffs := DiffMerkleLeaves(treeA, treeSame); len(diffs) != 0 {
		t.Fatalf("expected zero diffs for identical trees, got %v", diffs)
	}

	// Altera indices 1 e 4
	leavesB := []string{"doc1:v1", "doc2:v2", "doc3:v1", "doc4:v1", "doc5:v2"}
	treeB := NewMerkleTree(leavesB)
	diffs := DiffMerkleLeaves(treeA, treeB)
	if len(diffs) != 2 || diffs[0] != 1 || diffs[1] != 4 {
		t.Fatalf("expected diffs [1 4], got %v", diffs)
	}
}

func TestHybridLogicalClockCausalOrdering(t *testing.T) {
	nodeA := NewHLC("node-a", 5000)
	nodeB := NewHLC("node-b", 5000)

	t1 := nodeA.Now(1000)
	// Relogio fisico recua para 950ms (clock skew): HLC deve avancar componente logico
	t2 := nodeA.Now(950)
	if t2.Compare(t1) <= 0 || t2.WallMs != 1000 || t2.Logical != 1 {
		t.Fatalf("expected monotonic HLC under backward clock skew: t1=%v t2=%v", t1, t2)
	}

	// NodeB esta com relogio atrasado em 900ms, mas recebe evento causal t2 de NodeA
	t3, err := nodeB.Update(t2, 900)
	if err != nil {
		t.Fatalf("unexpected HLC update error: %v", err)
	}
	if t3.Compare(t2) <= 0 {
		t.Fatalf("expected causal happens-before t3 > t2: %v vs %v", t3, t2)
	}

	// Roundtrip de serializacao lexicografica
	raw := t3.String()
	parsed, err := ParseHLCTimestamp(raw)
	if err != nil || parsed.Compare(t3) != 0 {
		t.Fatalf("roundtrip failed: %v err=%v", parsed, err)
	}
	if nodeB.Last().Compare(t3) != 0 {
		t.Fatalf("unexpected Last()")
	}

	// Rejeicao de deriva excessiva (> 5000ms)
	farFuture := HLCTimestamp{WallMs: 20_000, Logical: 0, NodeID: "rogue"}
	if _, err := nodeB.Update(farFuture, 1000); err == nil {
		t.Fatalf("expected drift exceeded error")
	}
	if _, err := ParseHLCTimestamp(fmt.Sprintf("bad")); err == nil {
		t.Fatalf("expected parse error")
	}
}

func TestRestoreForensicChainAndFirstInvalid(t *testing.T) {
	fc := NewForensicChain("seed")
	for i := 0; i < 9; i++ {
		fc.Append(int64(i), "res", "actor", "evt", "p")
	}
	recs := fc.Records()

	restored, err := RestoreForensicChain("seed", recs)
	if err != nil || restored.Sequence() != 9 || restored.LastHash() != fc.LastHash() || !restored.Verify() {
		t.Fatalf("restore valid: %v seq=%d", err, restored.Sequence())
	}
	restored.Append(10, "res", "actor", "evt", "next")
	if !restored.Verify() || restored.Sequence() != 10 {
		t.Fatal("restored chain must keep appending")
	}
	if FirstInvalidForensicRecord("seed", recs) != -1 {
		t.Fatal("valid chain has no invalid record")
	}

	for _, at := range []int{0, 4, 8} {
		bad := append([]ForensicRecord(nil), recs...)
		bad[at].CanonicalPayload = "tampered"
		if got := FirstInvalidForensicRecord("seed", bad); got != at {
			t.Fatalf("tamper at %d detected at %d", at, got)
		}
		r, err := RestoreForensicChain("seed", bad)
		if err == nil || r.Sequence() != 0 {
			t.Fatal("tampered chain must fail and return an empty chain")
		}
	}
	if _, err := RestoreForensicChain("wrong-seed", recs); err == nil {
		t.Fatal("wrong genesis must fail")
	}
	if r, err := RestoreForensicChain("", nil); err != nil || r.Sequence() != 0 {
		t.Fatal("empty is valid")
	}
	if FirstInvalidForensicRecord("", nil) != -1 {
		t.Fatal("empty has no invalid record")
	}
}
