package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"fmt"
	"strings"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
	"github.com/sourcenetwork/defradb/crypto"
	"github.com/sourcenetwork/immutable"
)

// AddDACPolicy registers policy, a document access control policy, as the
// option's identity.
func (s *store) AddDACPolicy(
	ctx context.Context,
	policy string,
	opts ...options.Enumerable[options.AddDACPolicyOptions],
) (client.AddPolicyResult, error) {
	if err := s.outsideTxn("AddDACPolicy"); err != nil {
		return client.AddPolicyResult{}, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.AddPolicyResult{}, err
	}
	var a cargs
	defer a.free()
	return call[client.AddPolicyResult](
		C.defra_acp_dac_policy_add(s.target(), a.s(policy), C.DefraDacPolicyAddOptions{identity: id}), "add_dac_policy",
	)
}

// AddDACActorRelationship gives targetActor relation on the document.
func (s *store) AddDACActorRelationship(
	ctx context.Context,
	collectionName string,
	docID string,
	relation string,
	targetActor string,
	opts ...options.Enumerable[options.AddDACActorRelationshipOptions],
) (client.AddActorRelationshipResult, error) {
	if err := s.outsideTxn("AddDACActorRelationship"); err != nil {
		return client.AddActorRelationshipResult{}, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.AddActorRelationshipResult{}, err
	}
	var a cargs
	defer a.free()
	return call[client.AddActorRelationshipResult](C.defra_acp_dac_relationship_add(
		s.target(), a.s(collectionName), a.s(docID), a.s(relation), a.s(targetActor),
		C.DefraDacRelationshipOptions{identity: id},
	), "add_dac_actor_relationship")
}

// DeleteDACActorRelationship takes relation on the document from targetActor.
func (s *store) DeleteDACActorRelationship(
	ctx context.Context,
	collectionName string,
	docID string,
	relation string,
	targetActor string,
	opts ...options.Enumerable[options.DeleteDACActorRelationshipOptions],
) (client.DeleteActorRelationshipResult, error) {
	if err := s.outsideTxn("DeleteDACActorRelationship"); err != nil {
		return client.DeleteActorRelationshipResult{}, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.DeleteActorRelationshipResult{}, err
	}
	var a cargs
	defer a.free()
	return call[client.DeleteActorRelationshipResult](C.defra_acp_dac_relationship_delete(
		s.target(), a.s(collectionName), a.s(docID), a.s(relation), a.s(targetActor),
		C.DefraDacRelationshipOptions{identity: id},
	), "delete_dac_actor_relationship")
}

// AddNACActorRelationship gives targetActor relation on the node.
func (s *store) AddNACActorRelationship(
	ctx context.Context,
	relation string,
	targetActor string,
	opts ...options.Enumerable[options.AddNACActorRelationshipOptions],
) (client.AddActorRelationshipResult, error) {
	if err := s.outsideTxn("AddNACActorRelationship"); err != nil {
		return client.AddActorRelationshipResult{}, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.AddActorRelationshipResult{}, err
	}
	var a cargs
	defer a.free()
	return call[client.AddActorRelationshipResult](C.defra_acp_nac_relationship_add(
		s.target(), a.s(relation), a.s(targetActor), C.DefraNacRelationshipOptions{identity: id},
	), "add_nac_actor_relationship")
}

// DeleteNACActorRelationship takes relation on the node from targetActor.
func (s *store) DeleteNACActorRelationship(
	ctx context.Context,
	relation string,
	targetActor string,
	opts ...options.Enumerable[options.DeleteNACActorRelationshipOptions],
) (client.DeleteActorRelationshipResult, error) {
	if err := s.outsideTxn("DeleteNACActorRelationship"); err != nil {
		return client.DeleteActorRelationshipResult{}, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.DeleteActorRelationshipResult{}, err
	}
	var a cargs
	defer a.free()
	return call[client.DeleteActorRelationshipResult](C.defra_acp_nac_relationship_delete(
		s.target(), a.s(relation), a.s(targetActor), C.DefraNacRelationshipOptions{identity: id},
	), "delete_nac_actor_relationship")
}

// ReEnableNAC turns node access control back on after DisableNAC.
func (s *store) ReEnableNAC(ctx context.Context, opts ...options.Enumerable[options.ReEnableNACOptions]) error {
	if err := s.outsideTxn("ReEnableNAC"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	_, err = result(C.defra_acp_nac_re_enable(s.target(), C.DefraNacOptions{identity: id}), "re_enable_nac")
	return err
}

// DisableNAC turns node access control off until ReEnableNAC.
func (s *store) DisableNAC(ctx context.Context, opts ...options.Enumerable[options.DisableNACOptions]) error {
	if err := s.outsideTxn("DisableNAC"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	_, err = result(C.defra_acp_nac_disable(s.target(), C.DefraNacOptions{identity: id}), "disable_nac")
	return err
}

// GetNACStatus is node access control's status. It reads node state, so a
// transaction makes no difference to it.
func (s *store) GetNACStatus(
	ctx context.Context,
	opts ...options.Enumerable[options.GetNACStatusOptions],
) (client.NACStatusResult, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return client.NACStatusResult{}, err
	}
	info, err := call[struct {
		Status string `json:"status"`
	}](C.defra_acp_nac_status(s.target(), C.DefraNacOptions{identity: id}), "get_nac_status")
	return client.NACStatusResult{Status: info.Status}, err
}

// GetNodeIdentity is the node's identity, none when it has none. The
// library gives its DID; the public key comes from the identity the node was
// started with.
func (s *store) GetNodeIdentity(ctx context.Context) (immutable.Option[identity.PublicRawIdentity], error) {
	// Without one Go DefraDB has no identity.
	if s.self == nil {
		return immutable.None[identity.PublicRawIdentity](), nil
	}
	raw, err := result(C.defra_node_identity(s.ptr), "get_node_identity")
	// A node without an identity answers with a plain message, not JSON.
	if err != nil || !strings.HasPrefix(strings.TrimSpace(raw), "{") {
		return immutable.None[identity.PublicRawIdentity](), err
	}
	got, err := decode[struct {
		DID string `json:"DID"`
	}](raw, "get_node_identity")
	if err != nil || got.DID == "" {
		return immutable.None[identity.PublicRawIdentity](), err
	}
	if s.self != nil && s.self.DID() == got.DID {
		return immutable.Some(s.self.ToPublicRawIdentity()), nil
	}
	return immutable.Some(identity.PublicRawIdentity{DID: got.DID}), nil
}

// VerifySignature checks that pubKey signed the block blockCid names.
func (s *store) VerifySignature(
	ctx context.Context,
	blockCid string,
	pubKey crypto.PublicKey,
	opts ...options.Enumerable[options.VerifySignatureOptions],
) error {
	if pubKey == nil {
		return fmt.Errorf("defra: verify_signature: no public key")
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_block_verify(
		s.target(), a.s(blockCid), a.s(string(pubKey.Type())), a.s(pubKey.String()),
		C.DefraBlockVerifyOptions{identity: id},
	), "verify_signature")
	return err
}
