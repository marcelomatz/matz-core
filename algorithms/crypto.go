package algorithms

import (
	"github.com/marcelomatz/matz-core/integrity"
	"github.com/marcelomatz/matz-core/telemetry"
)

type ReplayWindow = integrity.ReplayWindow
type ForensicRecord = integrity.ForensicRecord
type ForensicChain = integrity.ForensicChain
type MerkleProofStep = integrity.MerkleProofStep
type MerkleProof = integrity.MerkleProof
type MerkleTree = integrity.MerkleTree
type HLCTimestamp = integrity.HLCTimestamp
type HybridLogicalClock = integrity.HybridLogicalClock

func SHA256(msg string) (hexDigest string, rawBytes []byte) {
	return integrity.SHA256(msg)
}

func HMACSHA256(key, message string) (hexDigest string, rawBytes []byte) {
	return integrity.HMACSHA256(key, message)
}

func ConstantTimeEquals(a, b string) bool {
	return integrity.ConstantTimeEquals(a, b)
}

func NormalizeSignedJoaat(hashValue uint32) int32 {
	return telemetry.NormalizeSignedJoaat(hashValue)
}

func Joaat(input string) uint32 {
	return telemetry.Joaat(input)
}

func NewReplayWindow() *ReplayWindow {
	return integrity.NewReplayWindow()
}

func NewForensicChain(genesisSeed string) *ForensicChain {
	return integrity.NewForensicChain(genesisSeed)
}

func VerifyForensicSnapshot(genesisSeed string, records []ForensicRecord, expectedLastHash string) bool {
	return integrity.VerifyForensicSnapshot(genesisSeed, records, expectedLastHash)
}

func NewMerkleTree(leaves []string) *MerkleTree {
	return integrity.NewMerkleTree(leaves)
}

func VerifyMerkleProof(leafPayload string, proof MerkleProof, expectedRoot string) bool {
	return integrity.VerifyMerkleProof(leafPayload, proof, expectedRoot)
}

func DiffMerkleLeaves(a, b *MerkleTree) []int {
	return integrity.DiffMerkleLeaves(a, b)
}

func ParseHLCTimestamp(raw string) (HLCTimestamp, error) {
	return integrity.ParseHLCTimestamp(raw)
}

func NewHLC(nodeID string, maxDriftMs int64) *HybridLogicalClock {
	return integrity.NewHLC(nodeID, maxDriftMs)
}
