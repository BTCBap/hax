package backend

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// ErrHistogramUnsupported is returned when the connected backend cannot
// provide a mempool fee histogram.
var ErrHistogramUnsupported = errors.New("mempool fee histogram is not supported by this backend")

// FeeHistogramBin is one bin of the Electrum mempool fee histogram.
type FeeHistogramBin struct {
	FeeRate float64 // sat/vB
	VSize   int64   // vbytes
}

// FeeHistogramProvider is optionally implemented by backends that can return
// the connected server's mempool fee histogram.
type FeeHistogramProvider interface {
	FeeHistogram() ([]FeeHistogramBin, error)
}

const (
	maxHistogramBins  = 10000
	maxHistogramVSize = 1e12
)

// FeeHistogram fetches the mempool fee histogram from the connected Electrum
// server. Bins are returned in server order (fee rate descending).
func (b *ElectrumBackend) FeeHistogram() ([]FeeHistogramBin, error) {
	result, err := b.request("mempool.get_fee_histogram", []interface{}{})
	if err != nil {
		return nil, fmt.Errorf("mempool.get_fee_histogram failed: %w", err)
	}

	var raw [][]float64
	if err := json.Unmarshal(result, &raw); err != nil {
		return nil, fmt.Errorf("failed to decode fee histogram: %w", err)
	}
	if len(raw) > maxHistogramBins {
		return nil, fmt.Errorf("fee histogram has too many bins: %d", len(raw))
	}

	bins := make([]FeeHistogramBin, 0, len(raw))
	for i, pair := range raw {
		if len(pair) != 2 {
			return nil, fmt.Errorf("fee histogram bin %d has %d values, want 2", i, len(pair))
		}
		rate, vsize := pair[0], pair[1]
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 || rate > MaxFeeRateSatPerVB {
			return nil, fmt.Errorf("fee histogram bin %d has invalid fee rate %v", i, rate)
		}
		if math.IsNaN(vsize) || math.IsInf(vsize, 0) || vsize < 0 || vsize > maxHistogramVSize {
			return nil, fmt.Errorf("fee histogram bin %d has invalid vsize %v", i, vsize)
		}
		bins = append(bins, FeeHistogramBin{FeeRate: rate, VSize: int64(vsize)})
	}
	return bins, nil
}

// BucketFeeHistogram sums vbytes into buckets defined by descending edges,
// returning len(edges)+1 buckets. For edges {50,20,10,5,2} the result is
// [>=50, 20-50, 10-20, 5-10, 2-5, <2]. A bin whose rate equals an edge falls
// in the lower bucket (e.g. exactly 50 is >=50, exactly 2 is 2-5).
func BucketFeeHistogram(bins []FeeHistogramBin, edges []float64) []int64 {
	out := make([]int64, len(edges)+1)
	for _, bin := range bins {
		idx := len(edges)
		for i, edge := range edges {
			if bin.FeeRate >= edge {
				idx = i
				break
			}
		}
		out[idx] += bin.VSize
	}
	return out
}
