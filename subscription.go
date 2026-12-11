package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"strings"
	"time"

	"github.com/sourcenetwork/defradb/client"
)

// subscribe relays the results of the GraphQL subscription id names until
// ctx ends or the library closes it, then closes the subscription.
// ponytail: polls every relayIdle; a blocking wait needs a library call (#2476).
func subscribe(ctx context.Context, id string) <-chan client.GQLResult {
	out := make(chan client.GQLResult)
	go func() {
		defer close(out)
		var a cargs
		defer a.free()
		cid := a.s(id)
		defer func() {
			r := C.defra_subscription_close(cid)
			C.defra_result_free(&r)
		}()
		for {
			p := C.defra_subscription_poll(cid)
			status, value, message := p.status, C.GoString(p.value), C.GoString(p.error)
			C.defra_result_free(&p)
			switch status {
			case 0:
				select {
				case out <- gqlResult(value):
				case <-ctx.Done():
					return
				}
				continue
			case 2:
			default:
				if subscriptionEnded(message) {
					return
				}
				select {
				case out <- client.GQLResult{Errors: []error{ffiError("subscription", message)}}:
				case <-ctx.Done():
				}
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(relayIdle):
			}
		}
	}()
	return out
}

// subscriptionEnded is whether a poll's error says the subscription ended,
// which is no error to report.
func subscriptionEnded(message string) bool {
	return strings.Contains(message, "could not retrieve subscription") ||
		strings.Contains(message, "invalid subscription ID")
}
