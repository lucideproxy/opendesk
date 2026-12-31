package protocol

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"unicode"
)

const (
	crockford         = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	lookupLength      = 5
	pairingCodeLength = 20
	codeGroupLength   = 5

	crockfordBits          = 5
	fingerprintLength      = 12
	fingerprintGroupLength = 4
)

var ErrCode = errors.New("malformed code")

type PairingCode struct {
	Lookup string
	Secret string
}

func NewHostLogin() PairingCode {
	var secret [32]byte
	rand.Read(secret[:])
	return PairingCode{Lookup: randomCrockford(lookupLength), Secret: base64.RawURLEncoding.EncodeToString(secret[:])}
}

func NewPairingCode() PairingCode {
	return splitPairingCode(randomCrockford(pairingCodeLength))
}

func randomCrockford(length int) string {
	random := make([]byte, length)
	rand.Read(random)
	for index, value := range random {
		random[index] = crockford[value&31]
	}
	return string(random)
}

func ParsePairingCode(input string) (PairingCode, error) {
	code, err := readCode(input, pairingCodeLength)
	if err != nil {
		return PairingCode{}, err
	}
	return splitPairingCode(code), nil
}

func (c PairingCode) Printed() string { return groupCode(c.Lookup+c.Secret, codeGroupLength) }

func PrintFingerprint(digest []byte) string {
	value := new(big.Int).SetBytes(digest)
	value.Rsh(value, uint(len(digest)*8-fingerprintLength*crockfordBits))
	return groupCode(encodeCrockford(value, fingerprintLength), fingerprintGroupLength)
}

func encodeCrockford(value *big.Int, length int) string {
	code := make([]byte, length)
	base, digit := big.NewInt(int64(len(crockford))), new(big.Int)
	for index := len(code) - 1; index >= 0; index-- {
		value.DivMod(value, base, digit)
		code[index] = crockford[digit.Int64()]
	}
	return string(code)
}

func groupCode(code string, size int) string {
	var groups []string
	for len(code) > size {
		groups = append(groups, code[:size])
		code = code[size:]
	}
	return strings.Join(append(groups, code), "-")
}

func splitPairingCode(code string) PairingCode {
	return PairingCode{Lookup: code[:lookupLength], Secret: code[lookupLength:]}
}

func readCode(input string, length int) (string, error) {
	code := strings.Map(func(character rune) rune {
		switch {
		case character == '-' || unicode.IsSpace(character):
			return -1
		case character == 'O':
			return '0'
		case character == 'I' || character == 'L':
			return '1'
		default:
			return character
		}
	}, strings.ToUpper(input))
	if len(code) != length || strings.Trim(code, crockford) != "" {
		return "", ErrCode
	}
	return code, nil
}
