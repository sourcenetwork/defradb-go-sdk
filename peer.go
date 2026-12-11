package defra

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
)

// PeerID is the pinc peer id of the Ed25519 P2P key privKey: the lowercase
// hex of its public key. privKey is a 32-byte seed or a 64-byte seed and
// public key.
func PeerID(privKey []byte) (string, error) {
	switch len(privKey) {
	case ed25519.SeedSize:
		pub := ed25519.NewKeyFromSeed(privKey).Public().(ed25519.PublicKey)
		return hex.EncodeToString(pub), nil
	case ed25519.PrivateKeySize:
		return hex.EncodeToString(privKey[ed25519.SeedSize:]), nil
	default:
		return "", fmt.Errorf("defra: peer id: key is %d bytes, want %d or %d", len(privKey), ed25519.SeedSize, ed25519.PrivateKeySize)
	}
}

// PeerID is the node's pinc peer id, derived at Start from its P2P private
// key, else read from the library; empty when P2P is off.
func (n *Node) PeerID() string {
	return n.peerID
}
