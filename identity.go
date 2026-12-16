package main

import (
	"crypto/sha256"
	"encoding/hex"
)

type Identity struct {
	Token string // server creates it and sends privately to every new player
	Hash  string // SHA-256 used convert token -> hash stored in Redis to identify
	UID   string // public label from hash, after Redis registers the hash
}

// 16B = 128 bits, new Token
func newToken() string {
	return hex.EncodeToString(randBytes(16))
}

// hashes only one way so no one can backtrack the token avoids misuse
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// UID: 8 byte piece of the hash
// if same published then retry to make new one
func uidFromHash(hash string, attempt int) string {
	raw, err := hex.DecodeString(hash)
	if err != nil || attempt < 0 || (attempt+1)*8 > len(raw) {
		return ""
	}

	piece := raw[attempt*8 : (attempt+1)*8]
	uid := make([]byte, 0, 9)

	for i, v := range piece {
		if i == 4 {
			uid = append(uid, '-')
		}
		uid = append(uid, codeAlphabet[int(v)%len(codeAlphabet)]) // 256 is divisible by 32, so unform
	}
	return string(uid)
}

// turns every token which browser sends into a Identity
func identityFor(token string) Identity {
	if !tokenRe.MatchString(token) {
		token = newToken()
	}
	return Identity{Token: token, Hash: hashToken(token)}
}
