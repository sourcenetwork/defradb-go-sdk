package defra

import (
	"encoding/base64"
	"reflect"
	"testing"

	"github.com/sourcenetwork/defradb/event"
)

func TestGoEvent(t *testing.T) {
	t.Parallel()
	id := testCIDs(t, 1)[0]
	block := base64.StdEncoding.EncodeToString([]byte{1, 2})
	tests := []struct {
		name   string
		raw    string
		want   event.Message
		wantOK bool
	}{
		{
			name: "update",
			raw: `{"name":"update","doc_id":"d","cid":"` + id.String() + `","collection_id":"c","block":"` + block +
				`","is_retry":true,"is_relay":false}`,
			want: event.NewMessage(event.UpdateName, event.Update{
				DocID: "d", Cid: id, CollectionID: "c", Block: []byte{1, 2}, IsRetry: true,
			}),
			wantOK: true,
		},
		{
			name: "merge-complete",
			raw:  `{"name":"merge-complete","doc_id":"d","cid":"` + id.String() + `","collection_id":"c","by_peer":"p"}`,
			want: event.NewMessage(event.MergeCompleteName, event.MergeComplete{Merge: event.Merge{
				DocID: "d", ByPeer: "p", Cid: id, CollectionID: "c",
			}}),
			wantOK: true,
		},
		{
			name:   "replicator-completed",
			raw:    `{"name":"replicator-completed","peer_id":"p","collections":["c"],"skipped":0,"error":null}`,
			want:   event.NewMessage(event.ReplicatorCompletedName, nil),
			wantOK: true,
		},
		{
			name:   "topic-peer-event",
			raw:    `{"name":"topic-peer-event","peer_id":"p","topic":"t","event_type":"join"}`,
			want:   event.NewMessage(event.TopicPeerEventName, event.TopicPeerEvent{PeerID: "p", Topic: "t", EventType: "join"}),
			wantOK: true,
		},
		{
			name:   "se-artifact-received",
			raw:    `{"name":"se-artifact-received","doc_id":"d"}`,
			want:   event.NewMessage(event.SEArtifactReceivedName, event.SEArtifactReceived{DocID: "d"}),
			wantOK: true,
		},
		{name: "events-dropped", raw: `{"name":"events-dropped","count":3}`},
		{name: "old type key", raw: `{"type":"update","doc_id":"d"}`},
		{name: "not JSON", raw: `nope`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := goEvent(tt.raw)
			if ok != tt.wantOK {
				t.Fatalf("ok %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if got.Name != tt.want.Name || !reflect.DeepEqual(got.Data, tt.want.Data) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
