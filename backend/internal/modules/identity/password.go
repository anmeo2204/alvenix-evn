package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const passwordMemory uint32 = 19 * 1024
const passwordTime uint32 = 2
const passwordThreads uint8 = 1
const passwordKeyLen = 32

// Passwords are never normalized or truncated. Minimum 15 Unicode characters,
// maximum 128 UTF-8 bytes; this also bounds work for hostile login requests.
func ValidPassword(password string) bool {
	return utf8.ValidString(password) && utf8.RuneCountInString(password) >= 15 && len(password) <= 128
}

func HashPassword(password string) (string, error) {
	if !ValidPassword(password) {
		return "", errors.New("password must contain at least 15 characters and at most 128 UTF-8 bytes")
	}
	return hashPassword(password)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, passwordTime, passwordMemory, passwordThreads, passwordKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", passwordMemory, passwordTime, passwordThreads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// phc is a parsed Argon2id hash.
type phc struct {
	memory, iterations uint32
	threads            uint8
	salt, key          []byte
}

var errInvalidHash = errors.New("invalid stored password hash")

// parsePHC reads PHC parameters, with bounds against corrupt/hostile hashes.
func parsePHC(encoded string) (phc, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return phc{}, errInvalidHash
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return phc{}, errInvalidHash
	}
	values := make([]uint64, 3)
	for i, prefix := range []string{"m=", "t=", "p="} {
		if !strings.HasPrefix(params[i], prefix) {
			return phc{}, errInvalidHash
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(params[i], prefix), 10, 32)
		if err != nil {
			return phc{}, errInvalidHash
		}
		values[i] = n
	}
	memory, iterations, threads := uint32(values[0]), uint32(values[1]), values[2]
	if threads < 1 || threads > 8 || memory < 8*uint32(threads) || memory > 256*1024 || iterations < 1 || iterations > 10 {
		return phc{}, errInvalidHash
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return phc{}, errInvalidHash
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) < 32 || len(key) > 64 {
		return phc{}, errInvalidHash
	}
	return phc{memory, iterations, uint8(threads), salt, key}, nil
}

// VerifyPassword verifies against the parameters stored in the hash, so hashes
// made with older parameters keep working until NeedsRehash upgrades them.
func VerifyPassword(encoded, password string) (bool, error) {
	h, err := parsePHC(encoded)
	if err != nil {
		return false, err
	}
	if len(password) > 128 || !utf8.ValidString(password) {
		return false, nil
	}
	key := argon2.IDKey([]byte(password), h.salt, h.iterations, h.memory, h.threads, uint32(len(h.key)))
	return subtle.ConstantTimeCompare(key, h.key) == 1, nil
}

// NeedsRehash reports whether a valid hash differs from the current memory,
// time, threads or key length. A corrupt hash returns false: it cannot be
// upgraded without a verified password.
func NeedsRehash(encoded string) bool {
	h, err := parsePHC(encoded)
	return err == nil && (h.memory != passwordMemory || h.iterations != passwordTime || h.threads != passwordThreads || len(h.key) != passwordKeyLen)
}
