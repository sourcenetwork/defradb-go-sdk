package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"encoding/base64"
	"encoding/json"
	"time"
	"unsafe"

	"github.com/ipfs/go-cid"
	"github.com/sourcenetwork/defradb/event"
)

// relayIdle is how long the relay waits before polling again once the
// library has no event for it.
// ponytail: fixed poll interval; a blocking wait needs a library call (#2476).
const relayIdle = 10 * time.Millisecond

// relayed are the library events the relay subscribes to, by Go name.
const relayed = "update,merge-complete,replicator-completed,topic-peer-event,se-artifact-received"

// relay publishes the node's events on a Go bus, polling the library's
// event subscription.
type relay struct {
	bus  event.Bus
	sub  *C.char
	quit chan struct{}
	done chan struct{}
}

// startRelay subscribes to the node's events as the identity handle ident
// names (0 for none) and relays them until stop.
func startRelay(ptr, ident C.uintptr_t) (*relay, error) {
	var a cargs
	defer a.free()
	r := C.defra_event_subscribe(ptr, a.s(relayed), C.DefraEventSubscribeOptions{identity: ident})
	status, value, message := r.status, C.GoString(r.value), C.GoString(r.error)
	C.defra_result_free(&r)
	if status == 1 {
		return nil, ffiError("events", message)
	}
	rl := &relay{
		bus:  event.NewChannelBus(0, 100),
		sub:  C.CString(value),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	go rl.run()
	return rl, nil
}

func (r *relay) run() {
	defer close(r.done)
	for {
		select {
		case <-r.quit:
			return
		default:
		}
		p := C.defra_subscription_poll(r.sub)
		status, value := p.status, C.GoString(p.value)
		C.defra_result_free(&p)
		switch status {
		case 0:
			if msg, ok := goEvent(value); ok {
				r.bus.Publish(msg)
			}
			continue
		case 2:
		default:
			// The subscription ended: the node closed.
			return
		}
		select {
		case <-r.quit:
			return
		case <-time.After(relayIdle):
		}
	}
}

// stop ends the relay, closes the library subscription and the bus.
func (r *relay) stop() {
	close(r.quit)
	<-r.done
	c := C.defra_subscription_close(r.sub)
	C.defra_result_free(&c)
	C.free(unsafe.Pointer(r.sub))
	r.bus.Close()
}

// goEvent is the Go DefraDB event the library's event JSON describes: an
// object whose `name` is the Go event name, with the event's fields beside it.
func goEvent(raw string) (event.Message, bool) {
	var e struct {
		Name         string `json:"name"`
		DocID        string `json:"doc_id"`
		Cid          string `json:"cid"`
		CollectionID string `json:"collection_id"`
		Block        string `json:"block"`
		IsRetry      bool   `json:"is_retry"`
		IsRelay      bool   `json:"is_relay"`
		Topic        string `json:"topic"`
		ByPeer       string `json:"by_peer"`
		PeerID       string `json:"peer_id"`
		EventType    string `json:"event_type"`
	}
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		return event.Message{}, false
	}
	id, _ := cid.Decode(e.Cid)
	switch event.Name(e.Name) {
	case event.UpdateName:
		block, _ := base64.StdEncoding.DecodeString(e.Block)
		return event.NewMessage(event.UpdateName, event.Update{
			DocID:        e.DocID,
			Cid:          id,
			CollectionID: e.CollectionID,
			Block:        block,
			IsRetry:      e.IsRetry,
			IsRelay:      e.IsRelay,
		}), true
	case event.MergeCompleteName:
		return event.NewMessage(event.MergeCompleteName, event.MergeComplete{Merge: event.Merge{
			DocID:        e.DocID,
			ByPeer:       e.ByPeer,
			Cid:          id,
			CollectionID: e.CollectionID,
		}}), true
	case event.ReplicatorCompletedName:
		// Go DefraDB publishes it with no payload.
		return event.NewMessage(event.ReplicatorCompletedName, nil), true
	case event.TopicPeerEventName:
		return event.NewMessage(event.TopicPeerEventName, event.TopicPeerEvent{
			PeerID:    e.PeerID,
			Topic:     e.Topic,
			EventType: e.EventType,
		}), true
	case event.SEArtifactReceivedName:
		return event.NewMessage(event.SEArtifactReceivedName, event.SEArtifactReceived{DocID: e.DocID}), true
	}
	return event.Message{}, false
}
