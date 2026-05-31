package consensus

import (
	"time"

	"github.com/bc-pow/eth-pow/core"
)

const (
	adjustInterval = uint64(10)
	targetSeconds  = int64(10)
	minDifficulty  = uint64(1)
)

// AdjustDifficulty returns the difficulty for the next block.
// It is called every adjustInterval blocks; returns currentDiff unchanged otherwise.
func AdjustDifficulty(bc *core.Blockchain, currentDiff uint64) uint64 {
	head := bc.Head()
	if head.Header.Number == 0 || head.Header.Number%adjustInterval != 0 {
		return currentDiff
	}

	oldHdr, err := bc.GetHeaderByNumber(head.Header.Number - adjustInterval)
	if err != nil {
		return currentDiff
	}

	elapsed := head.Header.Timestamp - oldHdr.Timestamp
	if elapsed <= 0 {
		elapsed = 1
	}

	target := time.Duration(targetSeconds) * time.Second
	actual := time.Duration(elapsed) * time.Second / time.Duration(adjustInterval)

	switch {
	case actual < target:
		return currentDiff + 1
	case actual > target && currentDiff > minDifficulty:
		return currentDiff - 1
	default:
		return currentDiff
	}
}
