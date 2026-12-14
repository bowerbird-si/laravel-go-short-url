// Provenance: ported from the seeded KeyGenerator behavior in ashallendesign/short-url 8.6.0 (MIT).

package shorturl

import "strings"

// hashids implements single-number encoding for the PHP Hashids format.
type hashids struct {
	salt      []rune
	alphabet  string
	guards    string
	minLength int
}

func newHashids(salt, alphabet string, minLength int) hashids {
	const defaultSeparators = "cfhistuCFHISTU"

	var separators strings.Builder
	for i := range len(defaultSeparators) {
		if strings.IndexByte(alphabet, defaultSeparators[i]) >= 0 {
			separators.WriteByte(defaultSeparators[i])
		}
	}
	alphabet = strings.Map(func(r rune) rune {
		if strings.ContainsRune(defaultSeparators, r) {
			return -1
		}
		return r
	}, alphabet)

	saltRunes := []rune(salt)
	seps := hashidsShuffle(separators.String(), saltRunes)
	// Hashids balances separators against the remaining alphabet at a ratio of 3.5.
	desired := (2*len(alphabet) + 6) / 7
	if len(seps) < desired {
		take := desired - len(seps)
		seps += alphabet[:take]
		alphabet = alphabet[take:]
	}
	alphabet = hashidsShuffle(alphabet, saltRunes)
	guardCount := (len(alphabet) + 11) / 12
	var guards string
	if len(alphabet) >= 3 {
		guards = alphabet[:guardCount]
		alphabet = alphabet[guardCount:]
	} else {
		guards = seps[:guardCount]
	}
	return hashids{
		salt:      saltRunes,
		alphabet:  alphabet,
		guards:    guards,
		minLength: minLength,
	}
}

func (h hashids) encode(number int64) string {
	numberHash := int(number % 100)
	lottery := h.alphabet[numberHash%len(h.alphabet)]

	alphabet := h.alphabet
	shuffleSalt := append([]rune{rune(lottery)}, h.salt...)
	shuffleSalt = append(shuffleSalt, []rune(alphabet)...)
	alphabet = hashidsShuffle(alphabet, shuffleSalt[:len(alphabet)])

	// At least two alphabet characters remain after separator and guard selection.
	var digits [64]byte
	start := len(digits)
	radix := int64(len(alphabet))
	for {
		start--
		digits[start] = alphabet[number%radix]
		number /= radix
		if number == 0 {
			break
		}
	}

	encoded := string(lottery) + string(digits[start:])
	if len(encoded) < h.minLength {
		guard := h.guards[(numberHash+int(encoded[0]))%len(h.guards)]
		encoded = string(guard) + encoded
		if len(encoded) < h.minLength {
			guard = h.guards[(numberHash+int(encoded[2]))%len(h.guards)]
			encoded += string(guard)
		}
	}

	half := len(alphabet) / 2
	for len(encoded) < h.minLength {
		alphabet = hashidsShuffle(alphabet, []rune(alphabet))
		encoded = alphabet[half:] + encoded + alphabet[:half]
		if len(encoded) > h.minLength {
			start := (len(encoded) - h.minLength) / 2
			encoded = encoded[start : start+h.minLength]
		}
	}
	return encoded
}

func hashidsShuffle(alphabet string, salt []rune) string {
	chars := []byte(alphabet)
	sum := 0
	for i, index := len(chars)-1, 0; i > 0; i, index = i-1, (index+1)%len(salt) {
		value := int(salt[index])
		sum += value
		j := (value + index + sum) % i
		chars[i], chars[j] = chars[j], chars[i]
	}
	return string(chars)
}
