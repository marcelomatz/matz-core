package integrity

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// HLCTimestamp representa um instante causal deterministico (Kulkarni et al., Hybrid Logical Clocks).
type HLCTimestamp struct {
	WallMs  int64  `json:"wallMs"`
	Logical uint32 `json:"logical"`
	NodeID  string `json:"nodeId"`
}

// Compare define ordenacao total estrita entre dois HLCTimestamps: (-1 se t < other, 0 se igual, +1 se t > other).
func (t HLCTimestamp) Compare(other HLCTimestamp) int {
	if t.WallMs < other.WallMs {
		return -1
	}
	if t.WallMs > other.WallMs {
		return 1
	}
	if t.Logical < other.Logical {
		return -1
	}
	if t.Logical > other.Logical {
		return 1
	}
	return strings.Compare(t.NodeID, other.NodeID)
}

// String serializa em formato lexicograficamente ordenavel (ISO-epoch hex/padded + logical + nodeId).
func (t HLCTimestamp) String() string {
	return fmt.Sprintf("%016d:%08d:%s", t.WallMs, t.Logical, t.NodeID)
}

// ParseHLCTimestamp reconstrói um HLCTimestamp a partir de sua forma canonica String().
func ParseHLCTimestamp(raw string) (HLCTimestamp, error) {
	parts := strings.SplitN(raw, ":", 3)
	if len(parts) != 3 {
		return HLCTimestamp{}, fmt.Errorf("hlc_invalid_format")
	}
	wall, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return HLCTimestamp{}, fmt.Errorf("hlc_invalid_wall: %w", err)
	}
	logVal, err := strconv.ParseUint(parts[1], 10, 32)
	if err != nil {
		return HLCTimestamp{}, fmt.Errorf("hlc_invalid_logical: %w", err)
	}
	return HLCTimestamp{
		WallMs:  wall,
		Logical: uint32(logVal),
		NodeID:  parts[2],
	}, nil
}

// HybridLogicalClock mantem ordenacao causal monotonica em ambientes local-first com possivel clock skew.
type HybridLogicalClock struct {
	mu         sync.Mutex
	nodeID     string
	maxDriftMs int64
	last       HLCTimestamp
}

// NewHLC cria um relogio HLC puro (recebe physMs por parametro seguindo FCIS).
func NewHLC(nodeID string, maxDriftMs int64) *HybridLogicalClock {
	if nodeID == "" {
		nodeID = "local"
	}
	if maxDriftMs <= 0 {
		maxDriftMs = 60_000 // 60s default drift guard
	}
	return &HybridLogicalClock{
		nodeID:     nodeID,
		maxDriftMs: maxDriftMs,
		last:       HLCTimestamp{NodeID: nodeID},
	}
}

func (c *HybridLogicalClock) Last() HLCTimestamp {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

// Now gera um novo timestamp local estritamente maior que todos os anteriores, mesmo se physMs recuar.
func (c *HybridLogicalClock) Now(physMs int64) HLCTimestamp {
	c.mu.Lock()
	defer c.mu.Unlock()

	if physMs > c.last.WallMs {
		c.last = HLCTimestamp{
			WallMs:  physMs,
			Logical: 0,
			NodeID:  c.nodeID,
		}
	} else {
		c.last.Logical++
		c.last.NodeID = c.nodeID
	}
	return c.last
}

// Update funde um timestamp remoto recebido garantindo happens-before e verificando deriva maxima permitida.
func (c *HybridLogicalClock) Update(remote HLCTimestamp, physMs int64) (HLCTimestamp, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if remote.WallMs-physMs > c.maxDriftMs {
		return c.last, fmt.Errorf("hlc_drift_exceeded: remote ahead by %dms", remote.WallMs-physMs)
	}

	maxWall := physMs
	if c.last.WallMs > maxWall {
		maxWall = c.last.WallMs
	}
	if remote.WallMs > maxWall {
		maxWall = remote.WallMs
	}

	var nextLogical uint32
	switch {
	case maxWall == c.last.WallMs && maxWall == remote.WallMs:
		if c.last.Logical > remote.Logical {
			nextLogical = c.last.Logical + 1
		} else {
			nextLogical = remote.Logical + 1
		}
	case maxWall == c.last.WallMs:
		nextLogical = c.last.Logical + 1
	case maxWall == remote.WallMs:
		nextLogical = remote.Logical + 1
	default:
		nextLogical = 0
	}

	c.last = HLCTimestamp{
		WallMs:  maxWall,
		Logical: nextLogical,
		NodeID:  c.nodeID,
	}
	return c.last, nil
}
