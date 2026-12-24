//go:build !android

package privatecloud

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// RFC 6238 with the parameters every authenticator app supports.
const (
	totpPeriod      = 30
	totpDigits      = 6
	totpSkew        = 1
	backupCodeCount = 10
	backupCodeLen   = 12
)

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func newTOTPSecret() string { return secretEncoding.EncodeToString(randomBytes(20)) }

func totpCode(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, v%mod)
}

// matchTOTP returns the time step matching code. Steps at or before last were
// already used and never match again.
func matchTOTP(secret, code string, now time.Time, last int64) (int64, bool) {
	key, err := secretEncoding.DecodeString(secret)
	if err != nil || len(key) == 0 || len(code) != totpDigits {
		return 0, false
	}
	cur := now.Unix() / totpPeriod
	for step := cur - totpSkew; step <= cur+totpSkew; step++ {
		if step > last && subtle.ConstantTimeCompare([]byte(code), []byte(totpCode(key, uint64(step), totpDigits))) == 1 {
			return step, true
		}
	}
	return 0, false
}

func totpURI(secret string) string {
	q := url.Values{"secret": {secret}, "issuer": {"Cloudy Server"}}
	return "otpauth://totp/Cloudy%20Server:admin?" + q.Encode()
}

// normalizeCode removes the separators people type and lowercases the input.
func normalizeCode(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
}

func backupCodeHash(salt, code string) string {
	h := sha256.Sum256([]byte(salt + ":" + code))
	return hex.EncodeToString(h[:])
}

// newBackupCodes returns the codes to show once and the hashes to keep.
func newBackupCodes() (shown []string, salt string, hashes []string) {
	salt = hex.EncodeToString(randomBytes(16))
	for range backupCodeCount {
		code := strings.ToLower(secretEncoding.EncodeToString(randomBytes(8)))[:backupCodeLen]
		shown = append(shown, code[:4]+"-"+code[4:8]+"-"+code[8:])
		hashes = append(hashes, backupCodeHash(salt, code))
	}
	return shown, salt, hashes
}
