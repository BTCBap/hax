package ur

import (
	"crypto/sha256"
	"encoding/binary"
	"math/bits"
)

// xoshiro256 is the xoshiro256** PRNG used by BC-UR fountain codes.
// Seeds are hashed with SHA-256 and the digest is read as four big-endian
// 64-bit state words, matching the bc-ur reference implementation.
type xoshiro256 [4]uint64

// newXoshiro256FromBytes hashes seed with SHA-256 and initializes the PRNG.
func newXoshiro256FromBytes(seed []byte) *xoshiro256 {
	digest := sha256.Sum256(seed)
	rng := new(xoshiro256)
	for i := range rng {
		rng[i] = binary.BigEndian.Uint64(digest[i*8:])
	}
	return rng
}

// next returns the next 64-bit output of the generator.
func (r *xoshiro256) next() uint64 {
	s := r
	result := bits.RotateLeft64(s[1]*5, 7) * 9
	t := s[1] << 17
	s[2] ^= s[0]
	s[3] ^= s[1]
	s[1] ^= s[2]
	s[0] ^= s[3]
	s[2] ^= t
	s[3] = bits.RotateLeft64(s[3], 45)
	return result
}

// nextDouble returns a uniform value in [0, 1) from a 64-bit output.
func (r *xoshiro256) nextDouble() float64 {
	return float64(r.next()) / 18446744073709551616.0 // 2^64
}

// nextInt returns a uniform integer in [min, max].
func (r *xoshiro256) nextInt(min, max int) int {
	return min + int(r.nextDouble()*float64(max-min+1))
}

// nextData returns size random bytes, each drawn with nextInt(0, 255).
func (r *xoshiro256) nextData(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(r.nextInt(0, 255)) // #nosec G115 -- nextInt(0, 255) fits in a byte
	}
	return data
}

// randomSampler draws indexes from a fixed probability distribution using
// Walker's alias method. Its construction order matches bc-ur so the sampled
// sequence is identical to the reference implementation.
type randomSampler struct {
	probs   []float64
	aliases []int
}

// newRandomSampler builds an alias table for positive weights.
func newRandomSampler(weights []float64) *randomSampler {
	n := len(weights)
	sampler := &randomSampler{
		probs:   make([]float64, n),
		aliases: make([]int, n),
	}
	if n == 0 {
		return sampler
	}

	var sum float64
	for _, w := range weights {
		sum += w
	}
	scaled := make([]float64, n)
	for i, w := range weights {
		scaled[i] = w * float64(n) / sum
	}
	for i := range sampler.aliases {
		sampler.aliases[i] = i
	}

	small := make([]int, 0, n)
	large := make([]int, 0, n)
	for i, p := range scaled {
		if p < 1 {
			small = append(small, i)
		} else {
			large = append(large, i)
		}
	}

	// Pair each small column with the current large column until it drops
	// below one, then move it to the small queue.
	for len(small) > 0 && len(large) > 0 {
		l := small[0]
		small = small[1:]
		g := large[0]
		sampler.probs[l] = scaled[l]
		sampler.aliases[l] = g
		scaled[g] -= 1 - scaled[l]
		if scaled[g] < 1 {
			large = large[1:]
			small = append(small, g)
		}
	}
	for _, i := range small {
		sampler.probs[i] = 1
		sampler.aliases[i] = i
	}
	for _, i := range large {
		sampler.probs[i] = 1
		sampler.aliases[i] = i
	}
	return sampler
}

// next samples one index using two draws from rng.
func (s *randomSampler) next(rng *xoshiro256) int {
	n := len(s.probs)
	if n == 0 {
		return 0
	}
	i := int(rng.nextDouble() * float64(n))
	if i >= n {
		i = n - 1
	}
	if rng.nextDouble() < s.probs[i] {
		return i
	}
	return s.aliases[i]
}
