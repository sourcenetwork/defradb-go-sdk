package defra

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/crypto"
)

func testCIDs(t *testing.T, n int) []cid.Cid {
	t.Helper()
	out := make([]cid.Cid, n)
	for i := range out {
		sum, err := multihash.Sum([]byte{byte(i)}, multihash.SHA2_256, -1)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = cid.NewCidV1(cid.DagCBOR, sum)
	}
	return out
}

func TestComputeMerkleRootGolden(t *testing.T) {
	t.Parallel()
	empty := sha256.Sum256(nil)
	tests := []struct {
		name string
		n    int
		want string
	}{
		{name: "empty", n: 0, want: hex.EncodeToString(empty[:])},
		{name: "one", n: 1, want: "efdbb84f0bb50c9c1e8d36a1521d157c5ee26cf7874a5456958af0a2c7ffd844"},
		{name: "three", n: 3, want: "6b10603384a03d90e03366df6289a5f7241e6910427695edbac66b4fd3517926"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cids := testCIDs(t, tt.n)
			got := hex.EncodeToString(ComputeMerkleRoot(cids))
			if got != tt.want {
				t.Fatalf("root %s, want %s", got, tt.want)
			}
			// Order does not matter.
			for i, j := 0, len(cids)-1; i < j; i, j = i+1, j-1 {
				cids[i], cids[j] = cids[j], cids[i]
			}
			if again := hex.EncodeToString(ComputeMerkleRoot(cids)); again != got {
				t.Fatalf("reversed root %s, want %s", again, got)
			}
		})
	}
}

// signBatch signs cids as the generator's defaultSignBatch does.
func signBatch(t *testing.T, keyType crypto.KeyType, cids []cid.Cid) *BatchSignature {
	t.Helper()
	id, err := identity.Generate(keyType)
	if err != nil {
		t.Fatal(err)
	}
	root := ComputeMerkleRoot(cids)
	value, err := id.PrivateKey().Sign(root)
	if err != nil {
		t.Fatal(err)
	}
	sigType := SignatureTypeECDSA256K
	if keyType == crypto.KeyTypeEd25519 {
		sigType = SignatureTypeEd25519
	}
	return &BatchSignature{
		Header:     SignatureHeader{Type: sigType, Identity: []byte(id.PublicKey().String())},
		Value:      value,
		MerkleRoot: root,
		CIDCount:   len(cids),
	}
}

func TestVerifyBatchSignature(t *testing.T) {
	t.Parallel()
	cids := testCIDs(t, 5)
	for _, keyType := range []crypto.KeyType{crypto.KeyTypeSecp256k1, crypto.KeyTypeEd25519} {
		sig := signBatch(t, keyType, cids)
		tests := []struct {
			name string
			cids []cid.Cid
			want bool
		}{
			{name: "same CIDs", cids: cids, want: true},
			{name: "a CID dropped", cids: cids[1:], want: false},
			{name: "a CID swapped", cids: append(append([]cid.Cid{}, cids[:4]...), testCIDs(t, 6)[5]), want: false},
		}
		for _, tt := range tests {
			t.Run(string(keyType)+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				ok, err := VerifyBatchSignature(sig, tt.cids)
				if err != nil {
					t.Fatal(err)
				}
				if ok != tt.want {
					t.Fatalf("verified %v, want %v", ok, tt.want)
				}
			})
		}
	}
}

func TestVerifyBatchSignatureRejectsATamperedValue(t *testing.T) {
	t.Parallel()
	cids := testCIDs(t, 2)
	sig := signBatch(t, crypto.KeyTypeEd25519, cids)
	sig.Value[0] ^= 0xff
	if ok, _ := VerifyBatchSignature(sig, cids); ok {
		t.Fatal("a tampered signature verifies")
	}
	sig.Header.Type = "nope"
	if _, err := VerifyBatchSignature(sig, cids); err == nil {
		t.Fatal("an unknown signature type is no error")
	}
}

func TestBatchCIDCollectorInContext(t *testing.T) {
	t.Parallel()
	c := NewBatchCIDCollector()
	ctx := ContextWithBatchSigning(t.Context(), c)
	if !IsBatchSigningEnabled(ctx) || BatchSigningCollectorFromContext(ctx) != c {
		t.Fatal("the collector is not in the context")
	}
	if BatchSigningCollectorFromContext(t.Context()) != nil {
		t.Fatal("a bare context has a collector")
	}
	for _, id := range testCIDs(t, 3) {
		c.Add(id)
	}
	c.Truncate(2)
	if c.Len() != 2 || len(c.GetCIDs()) != 2 {
		t.Fatalf("len %d", c.Len())
	}
}
