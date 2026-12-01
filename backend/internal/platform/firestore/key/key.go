// Package firestorekey preserves the shared persisted document ID encoding.
package firestorekey

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
)

func Encode(parts ...string) string {
	return JSONDigest(parts)
}

// JSONDigest preserves the digest used in persisted keys, receipts and cursors.
func JSONDigest(value any) string {
	b, _ := json.Marshal(value)
	return Digest(b)
}

// Digest hashes the exact bytes used by persisted keys, receipts and cursors.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type cursor struct{ Scope, Last string }

// EncodeCursor binds the last document ID to the scope of a paginated query.
func EncodeCursor(scope any, last string) string {
	b, _ := json.Marshal(cursor{JSONDigest(scope), last})
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor verifies the scope. The caller validates the document ID for its query.
func DecodeCursor(token string, scope any) (string, bool) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	var c cursor
	if err != nil || json.Unmarshal(b, &c) != nil || c.Scope != JSONDigest(scope) {
		return "", false
	}
	return c.Last, true
}
