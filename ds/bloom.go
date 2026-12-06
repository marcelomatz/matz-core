package ds

import (
	"math"
	"math/bits"
)

// BloomFilter implementa um filtro probabilistico compacto O(k) usando dupla hash de Kirsch-Mitzenmacher.
// Responde com zero falsos negativos se uma chave definitivamente nao existe antes de tocar SQLite ou disco.
type BloomFilter struct {
	numBits   uint64
	numHashes uint32
	words     []uint64
}

// NewBloomFilter dimensiona automaticamente o bitset para expectedItems e falsePositiveRate (ex.: 0.01 = 1%).
func NewBloomFilter(expectedItems int, falsePositiveRate float64) *BloomFilter {
	if expectedItems <= 0 {
		expectedItems = 1024
	}
	if falsePositiveRate <= 0 || falsePositiveRate >= 1 {
		falsePositiveRate = 0.01
	}
	ln2 := math.Ln2
	mFloat := -float64(expectedItems) * math.Log(falsePositiveRate) / (ln2 * ln2)
	m := uint64(math.Ceil(mFloat))
	if m < 64 {
		m = 64
	}
	// Arredonda para multiplo de 64 bits
	m = ((m + 63) / 64) * 64

	kFloat := (float64(m) / float64(expectedItems)) * ln2
	k := uint32(math.Max(1, math.Round(kFloat)))
	if k > 24 {
		k = 24
	}
	return NewBloomFilterBits(m, k)
}

// NewBloomFilterBits cria um BloomFilter com numero explicito de bits e funcoes hash.
func NewBloomFilterBits(numBits uint64, numHashes uint32) *BloomFilter {
	if numBits < 64 {
		numBits = 64
	}
	numBits = ((numBits + 63) / 64) * 64
	if numHashes == 0 {
		numHashes = 4
	}
	return &BloomFilter{
		numBits:   numBits,
		numHashes: numHashes,
		words:     make([]uint64, numBits/64),
	}
}

func (bf *BloomFilter) BitCount() uint64  { return bf.numBits }
func (bf *BloomFilter) HashCount() uint32 { return bf.numHashes }

// splitMixHashes gera dois hashes 64-bit independentes em uma unica passagem O(|data|).
func splitMixHashes(data []byte) (uint64, uint64) {
	var h1 uint64 = 14695981039346656037 // FNV-1a offset basis
	var h2 uint64 = 0x9e3779b97f4a7c15   // Golden ratio seed
	for _, b := range data {
		h1 ^= uint64(b)
		h1 *= 1099511628211
		h2 = bits.RotateLeft64(h2^uint64(b), 13) * 0xbf58476d1ce4e5b9
	}
	// Finalizador SplitMix64
	h2 ^= h2 >> 30
	h2 *= 0xbf58476d1ce4e5b9
	h2 ^= h2 >> 27
	h2 *= 0x94d049bb133111eb
	h2 ^= h2 >> 31
	if h2 == 0 {
		h2 = 0x27d4eb2f165667c5
	}
	return h1, h2
}

// Add insere uma chave string no filtro.
func (bf *BloomFilter) Add(key string) {
	bf.AddBytes([]byte(key))
}

// AddBytes insere bytes arbitrarios no filtro em O(k).
func (bf *BloomFilter) AddBytes(data []byte) {
	h1, h2 := splitMixHashes(data)
	for i := uint32(0); i < bf.numHashes; i++ {
		bitPos := (h1 + uint64(i)*h2) % bf.numBits
		bf.words[bitPos>>6] |= uint64(1) << (bitPos & 63)
	}
}

// MayContain retorna false se a chave definitivamente nao foi inserida, ou true se possivelmente existe.
func (bf *BloomFilter) MayContain(key string) bool {
	return bf.MayContainBytes([]byte(key))
}

// MayContainBytes verifica bytes no filtro em O(k).
func (bf *BloomFilter) MayContainBytes(data []byte) bool {
	h1, h2 := splitMixHashes(data)
	for i := uint32(0); i < bf.numHashes; i++ {
		bitPos := (h1 + uint64(i)*h2) % bf.numBits
		if (bf.words[bitPos>>6] & (uint64(1) << (bitPos & 63))) == 0 {
			return false
		}
	}
	return true
}

// Clear zera todos os bits mantendo o buffer alocado.
func (bf *BloomFilter) Clear() {
	for i := range bf.words {
		bf.words[i] = 0
	}
}

// EstimatedFillRatio retorna a fracao [0.0..1.0] de bits ligados no filtro.
func (bf *BloomFilter) EstimatedFillRatio() float64 {
	var setBits uint64
	for _, w := range bf.words {
		setBits += uint64(bits.OnesCount64(w))
	}
	return float64(setBits) / float64(bf.numBits)
}
