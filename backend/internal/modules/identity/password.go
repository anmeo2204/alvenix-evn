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

// HashSeedPassword hashes a local seeder password. It does not apply the
// 15-character minimum that CreateUser and the create-user CLI enforce.
// Login still verifies the stored hash.
func HashSeedPassword(password string) (string, error) {
	if password == "" || len(password) > 128 || !utf8.ValidString(password) {
		return "", errors.New("seed password must be 1 to 128 UTF-8 bytes")
	}
	return hashPassword(password)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, passwordTime, passwordMemory, passwordThreads, 32)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", passwordMemory, passwordTime, passwordThreads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reads PHC parameters, with bounds against corrupt/hostile hashes.
// The stored version, salt and parameters permit future rehash upgrades.
func VerifyPassword(encoded, password string) (bool, error) {
	invalid := errors.New("invalid stored password hash")
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, invalid
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return false, invalid
	}
	values := make([]uint64, 3)
	for i, prefix := range []string{"m=", "t=", "p="} {
		if !strings.HasPrefix(params[i], prefix) {
			return false, invalid
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(params[i], prefix), 10, 32)
		if err != nil {
			return false, invalid
		}
		values[i] = n
	}
	memory, iterations, threads := uint32(values[0]), uint32(values[1]), values[2]
	if threads < 1 || threads > 8 || memory < 8*uint32(threads) || memory > 256*1024 || iterations < 1 || iterations > 10 {
		return false, invalid
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return false, invalid
	}
	hash, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(hash) < 32 || len(hash) > 64 {
		return false, invalid
	}
	if len(password) > 128 || !utf8.ValidString(password) {
		return false, nil
	}
	key := argon2.IDKey([]byte(password), salt, iterations, memory, uint8(threads), uint32(len(hash)))
	return subtle.ConstantTimeCompare(key, hash) == 1, nil
}
