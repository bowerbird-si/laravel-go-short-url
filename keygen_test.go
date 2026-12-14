package shorturl

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
)

func TestCryptoKeyGeneratorHashids(t *testing.T) {
	cfg := DefaultConfig()
	generator, err := NewCryptoKeyGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	key, err := generator.GenerateKeyUsing(123)
	if err != nil || key != "4ZRw4" {
		t.Fatalf("PHP seed 123: got %q, %v, want 4ZRw4", key, err)
	}
	if _, err := generator.GenerateKeyUsing(-1); !errors.Is(err, ErrInvalidSeed) {
		t.Fatalf("negative seed: %v", err)
	}
	for _, alphabet := range []string{defaultAlphabet, "cfhistuCFHISTUab", "0123456789ABDEGJ", "abcdefghijklmnop"} {
		cfg.Alphabet = alphabet
		cfg.KeyLength = 80
		generator, err := NewCryptoKeyGenerator(cfg)
		if err != nil {
			t.Fatal(err)
		}
		first, err := generator.GenerateKeyUsing(math.MaxInt64)
		second, otherErr := generator.GenerateKeyUsing(math.MaxInt64)
		if err != nil || otherErr != nil || len(first) != cfg.KeyLength || first != second {
			t.Fatalf("custom alphabet: key = %q / %q, %v / %v", first, second, err, otherErr)
		}
		for _, c := range first {
			if !strings.ContainsRune(alphabet, c) {
				t.Fatalf("key %q contains %q outside %q", first, c, alphabet)
			}
		}
	}
}

func TestCryptoKeyGeneratorRandom(t *testing.T) {
	cfg := DefaultConfig()
	generator, err := NewCryptoKeyGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		key, err := generator.GenerateRandom()
		if err != nil || len(key) != cfg.KeyLength {
			t.Fatalf("random key = %q, %v", key, err)
		}
		for _, character := range key {
			if !strings.ContainsRune(cfg.Alphabet, character) {
				t.Fatalf("random key %q uses a character outside the alphabet", key)
			}
		}
	}

	// 17 characters leave one byte value outside the complete buckets.
	// This deterministic distribution check catches modulo bias without a flaky histogram.
	cfg.Alphabet = "abcdefghijklmnopqaaa"
	cfg.KeyLength = 255
	input := []byte{255}
	for i := range cfg.KeyLength {
		input = append(input, byte(i))
	}
	generator, err = NewCryptoKeyGenerator(cfg, WithRandomReader(bytes.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	key, err := generator.GenerateKeyUsing(0)
	if err != nil || key != strings.Repeat("abcdefghijklmnopq", 15) {
		t.Fatalf("random seed zero produced %q, %v", key, err)
	}
	if _, err := generator.GenerateRandom(); !errors.Is(err, ErrKeyGenerationFailed) || !errors.Is(err, io.EOF) {
		t.Fatalf("entropy failure: %v", err)
	}
	if _, err := NewCryptoKeyGenerator(cfg, WithRandomReader(nil)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("nil reader: %v", err)
	}
}
