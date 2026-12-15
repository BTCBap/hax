package backend

import (
	"encoding/json"
	"testing"
)

func TestElectrum_FeeHistogram(t *testing.T) {
	f := newFakeElectrum(t)
	f.setHandler(func(method string, _ []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
		if method == "mempool.get_fee_histogram" {
			return [][]float64{{100.5, 1000}, {25, 2000}, {1.5, 500}}, nil, true
		}
		return nil, nil, false
	})
	b := f.backend(t)

	bins, err := b.FeeHistogram()
	if err != nil {
		t.Fatalf("FeeHistogram: %v", err)
	}
	want := []FeeHistogramBin{{100.5, 1000}, {25, 2000}, {1.5, 500}}
	if len(bins) != len(want) {
		t.Fatalf("got %d bins, want %d: %+v", len(bins), len(want), bins)
	}
	for i := range want {
		if bins[i] != want[i] {
			t.Errorf("bin %d = %+v, want %+v", i, bins[i], want[i])
		}
	}
	if f.requestCounts()["mempool.get_fee_histogram"] != 1 {
		t.Errorf("mempool.get_fee_histogram request count = %d, want 1", f.requestCounts()["mempool.get_fee_histogram"])
	}
}

func TestElectrum_FeeHistogramEmpty(t *testing.T) {
	f := newFakeElectrum(t)
	f.setHandler(func(method string, _ []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
		if method == "mempool.get_fee_histogram" {
			return [][]float64{}, nil, true
		}
		return nil, nil, false
	})
	b := f.backend(t)

	bins, err := b.FeeHistogram()
	if err != nil {
		t.Fatalf("FeeHistogram: %v", err)
	}
	if len(bins) != 0 {
		t.Fatalf("got %d bins, want 0", len(bins))
	}
}

func TestElectrum_FeeHistogramRejectsMalformed(t *testing.T) {
	many := make([][]float64, maxHistogramBins+1)
	for i := range many {
		many[i] = []float64{1, 1}
	}

	tests := []struct {
		name   string
		result interface{}
	}{
		{"string", "not a histogram"},
		{"pair too long", [][]float64{{10, 20, 30}}},
		{"pair too short", [][]float64{{10}}},
		{"negative fee rate", [][]float64{{-1, 20}}},
		{"negative vsize", [][]float64{{10, -1}}},
		{"overflow fee rate", json.RawMessage(`[[1e309,20]]`)},
		{"fee rate over cap", [][]float64{{MaxFeeRateSatPerVB + 0.1, 20}}},
		{"vsize over cap", [][]float64{{10, maxHistogramVSize + 1}}},
		{"too many bins", many},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeElectrum(t)
			f.setHandler(func(method string, _ []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
				if method == "mempool.get_fee_histogram" {
					return tc.result, nil, true
				}
				return nil, nil, false
			})
			b := f.backend(t)
			if _, err := b.FeeHistogram(); err == nil {
				t.Fatal("FeeHistogram succeeded, want error")
			}
		})
	}
}

func TestBucketFeeHistogram(t *testing.T) {
	edges := []float64{50, 20, 10, 5, 2}
	tests := []struct {
		name string
		bins []FeeHistogramBin
		want []int64
	}{
		{
			name: "empty",
			bins: nil,
			want: []int64{0, 0, 0, 0, 0, 0},
		},
		{
			name: "boundaries",
			bins: []FeeHistogramBin{
				{FeeRate: 50, VSize: 1},    // >=50
				{FeeRate: 20, VSize: 2},    // 20-50
				{FeeRate: 10, VSize: 4},    // 10-20
				{FeeRate: 5, VSize: 8},     // 5-10
				{FeeRate: 2, VSize: 16},    // 2-5
				{FeeRate: 1.99, VSize: 32}, // <2
			},
			want: []int64{1, 2, 4, 8, 16, 32},
		},
		{
			name: "sums bins in same bucket",
			bins: []FeeHistogramBin{
				{FeeRate: 100, VSize: 10},
				{FeeRate: 50.1, VSize: 20},
				{FeeRate: 25, VSize: 30},
				{FeeRate: 15, VSize: 40},
				{FeeRate: 7, VSize: 50},
				{FeeRate: 3, VSize: 60},
				{FeeRate: 0, VSize: 70},
			},
			want: []int64{30, 30, 40, 50, 60, 70},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := BucketFeeHistogram(tc.bins, edges)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d buckets, want %d", len(got), len(tc.want))
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("bucket %d = %d, want %d (all: %v)", i, got[i], tc.want[i], got)
				}
			}
		})
	}
}
