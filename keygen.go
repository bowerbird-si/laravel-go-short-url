// Provenance: ported from UrlKeyGenerator and KeyGenerator in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import (
	"crypto/rand"
	"fmt"
	"io"
	"strings"
)

// KeyGenerator is the Go counterpart of PHP's UrlKeyGenerator.
type KeyGenerator interface {
	// GenerateRandom returns a new random key.
	GenerateRandom() (string, error)
	// GenerateKeyUsing returns a key for a seed, as in PHP's UrlKeyGenerator::generateKeyUsing.
	GenerateKeyUsing(seed int64) (string, error)
}

// CryptoKeyGenerator provides random keys and explicitly seeded Hashids keys.
// It corresponds to PHP's KeyGenerator. Create it with NewCryptoKeyGenerator.
type CryptoKeyGenerator struct {
	reader   io.Reader
	length   int
	alphabet string
	hashids  hashids
}

// KeyGeneratorOption configures NewCryptoKeyGenerator.
type KeyGeneratorOption func(*CryptoKeyGenerator)

// WithRandomReader supplies the entropy source for GenerateRandom.
// Pass a deterministic reader in tests; the default is crypto/rand.Reader.
func WithRandomReader(reader io.Reader) KeyGeneratorOption {
	return func(generator *CryptoKeyGenerator) { generator.reader = reader }
}

// NewCryptoKeyGenerator constructs a generator using the settings of PHP's KeyGenerator.
func NewCryptoKeyGenerator(cfg Config, opts ...KeyGeneratorOption) (*CryptoKeyGenerator, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	generator := &CryptoKeyGenerator{
		reader:   rand.Reader,
		length:   cfg.KeyLength,
		alphabet: uniqueAlphabet(cfg.Alphabet),
	}
	for _, opt := range opts {
		opt(generator)
	}
	if generator.reader == nil {
		return nil, fmt.Errorf("%w: nil entropy reader", ErrInvalidConfig)
	}
	generator.hashids = newHashids(cfg.KeySalt, generator.alphabet, cfg.KeyLength)
	return generator, nil
}

// GenerateRandom implements the unseeded case of PHP's KeyGenerator::generateKeyUsing.
func (g *CryptoKeyGenerator) GenerateRandom() (string, error) {
	if g.length < 3 || g.length > maxURLKeyLength {
		return "", ErrKeyGenerationFailed
	}
	size := len(g.alphabet)
	// Discard the incomplete bucket so each character has the same number of inputs.
	limit := 256 - 256%size
	var key strings.Builder
	key.Grow(g.length)
	var randomByte [1]byte
	for key.Len() < g.length {
		if _, err := io.ReadFull(g.reader, randomByte[:]); err != nil {
			return "", fmt.Errorf("%w: read entropy: %w", ErrKeyGenerationFailed, err)
		}
		value := int(randomByte[0])
		if value < limit {
			key.WriteByte(g.alphabet[value%size])
		}
	}
	return key.String(), nil
}

// GenerateKeyUsing implements PHP's KeyGenerator::generateKeyUsing.
// Zero generates a random key. A positive seed produces a deterministic Hashids key.
func (g *CryptoKeyGenerator) GenerateKeyUsing(seed int64) (string, error) {
	switch {
	case seed < 0:
		return "", ErrInvalidSeed
	case seed == 0:
		return g.GenerateRandom()
	case g.length < 3 || g.length > maxURLKeyLength:
		return "", ErrKeyGenerationFailed
	default:
		return g.hashids.encode(seed), nil
	}
}

func uniqueAlphabet(alphabet string) string {
	var seen [128]bool
	var unique strings.Builder
	for i := range len(alphabet) {
		c := alphabet[i]
		if !seen[c] {
			seen[c] = true
			unique.WriteByte(c)
		}
	}
	return unique.String()
}
