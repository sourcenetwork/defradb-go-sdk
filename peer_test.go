package defra

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/sourcenetwork/defradb/client/options"
)

// newP2PKey is a fresh Ed25519 key as both clients pass it: seed and public
// key, 64 bytes.
func newP2PKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestPeerID(t *testing.T) {
	t.Parallel()
	key := newP2PKey(t)
	want := hex.EncodeToString(key.Public().(ed25519.PublicKey))
	tests := []struct {
		name    string
		key     []byte
		want    string
		wantErr bool
	}{
		{name: "64-byte seed and public key", key: key, want: want},
		{name: "32-byte seed", key: key.Seed(), want: want},
		{name: "wrong length", key: []byte{1, 2, 3}, wantErr: true},
		{name: "empty", key: nil, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PeerID(tt.key)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v, want error %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNodePeerIDStableAcrossRestarts(t *testing.T) {
	ctx := context.Background()
	key := newP2PKey(t)
	want, err := PeerID(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for i := range 2 {
		nb := options.Node()
		nb.SetDisableAPI(true)
		nb.Store().SetPath(dir)
		nb.P2P().SetListenAddresses("/ip4/127.0.0.1/tcp/0").SetPrivateKey(key)
		n, err := New(ctx, nb)
		if err != nil {
			t.Fatal(err)
		}
		if err := n.Start(ctx); err != nil {
			t.Fatal(err)
		}
		if got := n.PeerID(); got != want {
			t.Fatalf("start %d: peer id %q, want %q", i, got, want)
		}
		// The library's own peer info names the same id.
		full, err := n.DB.peerAddresses()
		if err != nil || len(full) == 0 || !strings.HasPrefix(full[0], want+"@") {
			t.Fatalf("start %d: library peer info %v %v, want prefix %s@", i, full, err, want)
		}
		if err := n.Close(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNodePeerIDWithoutKey(t *testing.T) {
	ctx := context.Background()
	nb := options.Node()
	nb.SetDisableAPI(true)
	nb.Store().SetPath(t.TempDir())
	nb.P2P().SetListenAddresses("/ip4/127.0.0.1/tcp/0")
	n, err := New(ctx, nb)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.Close(ctx) })
	// Without a key the id is the one the library generated.
	id := n.PeerID()
	full, err := n.DB.peerAddresses()
	if err != nil || id == "" || len(full) == 0 || !strings.HasPrefix(full[0], id+"@") {
		t.Fatalf("peer id %q, library peer info %v %v", id, full, err)
	}
}

func TestListenAddress(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"/ip4/127.0.0.1/tcp/9171", "127.0.0.1:9171"},
		{"/ip4/0.0.0.0/udp/0", "0.0.0.0:0"},
		{"/ip6/::1/tcp/5", "[::1]:5"},
		{"127.0.0.1:9171", "127.0.0.1:9171"},
		{"/ip4/1.2.3.4/tcp/1/p2p/x", "1.2.3.4:1"},
	}
	for _, tt := range tests {
		if got := listenAddress(tt.in); got != tt.want {
			t.Errorf("listenAddress(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
