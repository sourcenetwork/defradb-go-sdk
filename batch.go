package defra

// Batch signing helpers, pure Go, copied from Go Shinzo's DefraDB fork
// (internal/core/block/batch_signing.go) with the same names and fields.
// The Rust node does not collect CIDs into a BatchCIDCollector: callers fill
// it themselves.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"sort"
	"sync"

	"github.com/ipfs/go-cid"
	"github.com/sourcenetwork/defradb/crypto"
)

// Signature types a BatchSignature header names.
const (
	SignatureTypeECDSA256K = "ES256K"
	SignatureTypeEd25519   = "EdDSA"
)

type batchSigningContextKey struct{}

// BatchCIDCollector accumulates block CIDs produced during a batch operation.
// It is safe for concurrent use.
type BatchCIDCollector struct {
	mu   sync.Mutex
	cids []cid.Cid
}

// NewBatchCIDCollector returns a new, empty BatchCIDCollector.
func NewBatchCIDCollector() *BatchCIDCollector {
	return &BatchCIDCollector{}
}

// Add appends a CID to the collector. Safe to call from multiple goroutines.
func (c *BatchCIDCollector) Add(id cid.Cid) {
	c.mu.Lock()
	c.cids = append(c.cids, id)
	c.mu.Unlock()
}

// GetCIDs returns a copy of the collected CIDs.
func (c *BatchCIDCollector) GetCIDs() []cid.Cid {
	c.mu.Lock()
	out := make([]cid.Cid, len(c.cids))
	copy(out, c.cids)
	c.mu.Unlock()
	return out
}

// Len returns the number of collected CIDs.
func (c *BatchCIDCollector) Len() int {
	c.mu.Lock()
	n := len(c.cids)
	c.mu.Unlock()
	return n
}

// Truncate keeps the first n collected CIDs and discards the rest. It panics
// if n is out of range [0, Len], since that is a caller bug.
func (c *BatchCIDCollector) Truncate(n int) {
	c.mu.Lock()
	if n < 0 || n > len(c.cids) {
		c.mu.Unlock()
		panic("defra: BatchCIDCollector.Truncate out of range")
	}
	c.cids = c.cids[:n]
	c.mu.Unlock()
}

// ContextWithBatchSigning embeds collector into the context.
func ContextWithBatchSigning(ctx context.Context, collector *BatchCIDCollector) context.Context {
	return context.WithValue(ctx, batchSigningContextKey{}, collector)
}

// BatchSigningCollectorFromContext extracts the BatchCIDCollector from ctx,
// returning nil when there is none.
func BatchSigningCollectorFromContext(ctx context.Context) *BatchCIDCollector {
	v, _ := ctx.Value(batchSigningContextKey{}).(*BatchCIDCollector)
	return v
}

// IsBatchSigningEnabled returns true if a BatchCIDCollector is present in ctx.
func IsBatchSigningEnabled(ctx context.Context) bool {
	return ctx.Value(batchSigningContextKey{}) != nil
}

// SignatureHeader identifies a signature's type and signer.
type SignatureHeader struct {
	// Type is the type of the signature.
	Type string
	// Identity is the signer's public key string.
	Identity []byte
}

// BatchSignature holds the result of signing a batch of documents.
type BatchSignature struct {
	// Header identifies the signer.
	Header SignatureHeader
	// Value is the cryptographic signature over MerkleRoot.
	Value []byte
	// MerkleRoot is the root hash of the Merkle tree built from the batch CIDs.
	MerkleRoot []byte
	// CIDCount is the number of CIDs that were included in the Merkle tree.
	CIDCount int
}

// ComputeMerkleRoot builds a deterministic binary Merkle tree from cids and
// returns the SHA-256 root hash. The CIDs are sorted by their bytes first,
// so the root is independent of insertion order.
func ComputeMerkleRoot(cids []cid.Cid) []byte {
	if len(cids) == 0 {
		h := sha256.Sum256(nil)
		return h[:]
	}

	sorted := make([]cid.Cid, len(cids))
	copy(sorted, cids)
	sort.Slice(sorted, func(i, j int) bool {
		return bytes.Compare(sorted[i].Bytes(), sorted[j].Bytes()) < 0
	})

	layer := make([][]byte, len(sorted))
	for i, c := range sorted {
		h := sha256.Sum256(c.Bytes())
		layer[i] = h[:]
	}

	for len(layer) > 1 {
		var next [][]byte
		for i := 0; i < len(layer); i += 2 {
			left := layer[i]
			right := left // duplicate last if odd count
			if i+1 < len(layer) {
				right = layer[i+1]
			}
			combined := append(left, right...) //nolint:gocritic
			h := sha256.Sum256(combined)
			next = append(next, h[:])
		}
		layer = next
	}

	return layer[0]
}

// VerifyBatchSignature reconstructs the Merkle root from cids and verifies it
// against the stored root and cryptographic signature in batchSig.
func VerifyBatchSignature(batchSig *BatchSignature, cids []cid.Cid) (bool, error) {
	root := ComputeMerkleRoot(cids)
	if !bytes.Equal(root, batchSig.MerkleRoot) {
		return false, nil
	}

	var keyType crypto.KeyType
	switch batchSig.Header.Type {
	case SignatureTypeEd25519:
		keyType = crypto.KeyTypeEd25519
	case SignatureTypeECDSA256K:
		keyType = crypto.KeyTypeSecp256k1
	default:
		return false, crypto.ErrUnsupportedPrivKeyType
	}
	pubKey, err := crypto.PublicKeyFromString(keyType, string(batchSig.Header.Identity))
	if err != nil {
		return false, err
	}
	return pubKey.Verify(batchSig.MerkleRoot, batchSig.Value)
}
