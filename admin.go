package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"fmt"
	"os"

	"github.com/sourcenetwork/defradb/client"
)

// PrintDump writes every key/value pair of the store to standard output,
// one per line.
func (s *store) PrintDump(ctx context.Context) error {
	if err := s.outsideTxn("PrintDump"); err != nil {
		return err
	}
	raw, err := result(C.defra_print_dump(s.target(), C.DefraPrintDumpOptions{}), "print_dump")
	if err != nil || raw == "" {
		return err
	}
	lines, err := decode[[]string](raw, "print_dump")
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(os.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

// MaxTxnRetries is the attempts a conflicting transaction gets.
func (d *DB) MaxTxnRetries() int {
	opts, err := call[struct {
		DB struct {
			MaxTxnRetries int
		}
	}](C.defra_node_options(d.ptr), "max_txn_retries")
	if err != nil {
		return 0
	}
	return opts.DB.MaxTxnRetries
}

// PurgeNACState removes every node access control state, as the node's own
// identity, which owns node access control when it was enabled at start.
// Without NAC configured there is nothing to purge.
func (d *DB) PurgeNACState(ctx context.Context) error {
	if d.self == nil {
		status, err := d.GetNACStatus(ctx)
		if err != nil || status.Status == "not configured" {
			return err
		}
		return fmt.Errorf("defra: purge_nac_state: %w", client.ErrCanNotStartNACWithoutIdentity)
	}
	id, err := d.ids.identityPtr(d.self)
	if err != nil {
		return err
	}
	_, err = result(C.defra_acp_nac_purge(d.ptr, C.DefraNacOptions{identity: id}), "purge_nac_state")
	return err
}

// PurgeAndRestart, in development mode only, purges node access control,
// closes the node, deletes its store (the document access control state
// lives there) and starts it again.
func (n *Node) PurgeAndRestart(ctx context.Context) error {
	if !n.opts.EnableDevelopment {
		return client.NewErrOperationRequiresDeveloperMode("Purge")
	}
	if n.DB != nil {
		if err := n.DB.PurgeNACState(ctx); err != nil {
			return err
		}
	}
	if err := n.Close(ctx); err != nil {
		return err
	}
	n.DB, n.server, n.handler, n.APIURL = nil, nil, nil, ""
	if path := n.storePath(); path != "" {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return n.Start(ctx)
}
