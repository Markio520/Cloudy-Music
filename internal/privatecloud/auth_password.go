//go:build !android

package privatecloud

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Admin password digests are "bcrypt-sha256$<bcrypt>". The 64-character
// SHA-256 hex form of earlier releases is still accepted and is upgraded on the
// next successful login. bcrypt (not argon2id) keeps verification within the
// server's small memory budget.
const (
	adminHashPrefix  = "bcrypt-sha256$"
	adminMaxHashCost = 15
)

// adminBcryptCost is a variable only so that tests can run quickly.
var adminBcryptCost = 12

// bcrypt reads at most 72 bytes; admin passwords may be up to 256.
func adminPrehash(pass string) []byte {
	m := hmac.New(sha256.New, []byte("cloudy-admin-password-v1"))
	m.Write([]byte(pass))
	return []byte(base64.RawStdEncoding.EncodeToString(m.Sum(nil)))
}

// HashAdminPassword derives the salted slow digest stored in AdminPasswordHash.
func HashAdminPassword(pass string) string {
	h, err := bcrypt.GenerateFromPassword(adminPrehash(pass), adminBcryptCost)
	if err != nil {
		// Only an invalid cost or an over-long input can fail; neither occurs.
		return ""
	}
	return adminHashPrefix + string(h)
}

func isLegacyAdminHash(digest string) bool {
	raw, err := hex.DecodeString(digest)
	return err == nil && len(raw) == sha256.Size
}

// VerifyAdminPassword reports whether pass matches an admin digest in either format.
func VerifyAdminPassword(digest, pass string) bool {
	digest = strings.TrimSpace(digest)
	if h, ok := strings.CutPrefix(digest, adminHashPrefix); ok {
		return bcrypt.CompareHashAndPassword([]byte(h), adminPrehash(pass)) == nil
	}
	if !isLegacyAdminHash(digest) {
		return false
	}
	want, _ := hex.DecodeString(digest)
	sum := sha256.Sum256([]byte(pass))
	return subtle.ConstantTimeCompare(sum[:], want) == 1
}

// checkAdminDigest rejects unusable digests and digests of the empty password.
func checkAdminDigest(digest string) error {
	bad := errors.New("无效的管理员密码摘要")
	if h, ok := strings.CutPrefix(digest, adminHashPrefix); ok {
		cost, err := bcrypt.Cost([]byte(h))
		if err != nil || len(h) != 60 || cost > adminMaxHashCost {
			return bad
		}
	} else if !isLegacyAdminHash(digest) {
		return bad
	}
	if VerifyAdminPassword(digest, "") {
		return bad
	}
	return nil
}
