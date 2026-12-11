package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
	"github.com/sourcenetwork/immutable"
	lensmodel "github.com/sourcenetwork/lens/host-go/config/model"
)

// PatchCollection applies patch, a JSON patch over the collection
// definitions. The library applies a patch without a migration only.
func (s *store) PatchCollection(
	ctx context.Context,
	patch string,
	migration immutable.Option[lensmodel.Lens],
	opts ...options.Enumerable[options.PatchCollectionOptions],
) error {
	if migration.HasValue() {
		return errNotSupported("PatchCollection with a migration")
	}
	if err := s.outsideTxn("PatchCollection"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_collection_patch(s.target(), a.s(patch), C.DefraCollectionPatchOptions{identity: id}), "patch_collection")
	return err
}

// DeleteCollection deletes the collections names names, or with ActiveOnly
// only their active versions.
func (s *store) DeleteCollection(
	ctx context.Context,
	names []string,
	opts ...options.Enumerable[options.DeleteCollectionOptions],
) error {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	del := C.DefraCollectionDeleteOptions{identity: id}
	if o.ActiveOnly {
		del.active_only = 1
	}
	_, err = result(C.defra_collection_delete(s.target(), a.list(names), del), "delete_collection")
	return err
}

// SetActiveCollectionVersion makes versionID its collection's active
// version.
func (s *store) SetActiveCollectionVersion(
	ctx context.Context,
	versionID string,
	opts ...options.Enumerable[options.SetActiveCollectionVersionOptions],
) error {
	if err := s.outsideTxn("SetActiveCollectionVersion"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	set := C.DefraCollectionSetActiveOptions{identity: id}
	_, err = result(C.defra_collection_set_active(s.target(), a.s(versionID), set), "set_active_collection_version")
	return err
}

// RefreshViews refreshes every view, or the one CollectionName names. The
// library selects views by name only.
func (s *store) RefreshViews(ctx context.Context, opts ...options.Enumerable[options.RefreshViewsOptions]) error {
	o := newOptions(opts...)
	if o.VersionID.HasValue() || o.CollectionID.HasValue() || o.CollectionSetID.HasValue() || o.GetInactive.HasValue() {
		return errNotSupported("RefreshViews by anything but CollectionName")
	}
	if err := s.outsideTxn("RefreshViews"); err != nil {
		return err
	}
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	refresh := C.DefraViewRefreshOptions{identity: id}
	if o.CollectionName.HasValue() {
		refresh.collection_name = a.s(o.CollectionName.Value())
	}
	_, err = result(C.defra_view_refresh(s.target(), refresh), "refresh_views")
	return err
}

// SetMigration sets the lens migration between the versions config names
// and returns the migration's ID.
func (s *store) SetMigration(
	ctx context.Context,
	config client.LensConfig,
	opts ...options.Enumerable[options.SetMigrationOptions],
) (string, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return "", err
	}
	var a cargs
	defer a.free()
	if config.Lens.Lenses == nil {
		config.Lens.Lenses = []lensmodel.LensModule{}
	}
	configJSON, err := a.json(config)
	if err != nil {
		return "", err
	}
	return result(C.defra_lens_set(
		s.target(), a.s(config.SourceCollectionVersionID), a.s(config.DestinationCollectionVersionID),
		configJSON, C.DefraLensOptions{identity: id},
	), "set_migration")
}

// ListLenses is every stored lens, by ID.
func (s *store) ListLenses(ctx context.Context, opts ...options.Enumerable[options.ListLensesOptions]) (map[string]lensmodel.Lens, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	raw, err := call[map[string]json.RawMessage](C.defra_lens_list(s.target(), C.DefraLensOptions{identity: id}), "list_lenses")
	if err != nil {
		return nil, err
	}
	lenses := make(map[string]lensmodel.Lens, len(raw))
	for id, value := range raw {
		lens, err := decodeLens(value)
		if err != nil {
			return nil, err
		}
		lenses[id] = lens
	}
	return lenses, nil
}

// decodeLens reads a stored lens: a whole lens, or one module as the
// library may give it.
func decodeLens(raw json.RawMessage) (lensmodel.Lens, error) {
	var lens lensmodel.Lens
	if err := json.Unmarshal(raw, &lens); err == nil && len(lens.Lenses) > 0 {
		return lens, nil
	}
	var module lensmodel.LensModule
	if err := json.Unmarshal(raw, &module); err != nil {
		return lensmodel.Lens{}, err
	}
	return lensmodel.Lens{Lenses: []lensmodel.LensModule{module}}, nil
}

// BasicImport imports the documents of the backup at filepath.
func (s *store) BasicImport(ctx context.Context, filepath string) error {
	if err := s.outsideTxn("BasicImport"); err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err := result(C.defra_backup_import(s.target(), a.s(filepath), C.DefraBackupImportOptions{}), "basic_import")
	return err
}

// BasicExport writes a backup of the database to filepath.
func (s *store) BasicExport(ctx context.Context, filepath string, opts ...options.Enumerable[options.BasicExportOptions]) error {
	if err := s.outsideTxn("BasicExport"); err != nil {
		return err
	}
	o := newOptions(opts...)
	var a cargs
	defer a.free()
	export := C.DefraBackupExportOptions{collections: a.opt(strings.Join(o.Collections, ",")), format: a.opt(o.Format)}
	if o.Pretty {
		export.pretty = 1
	}
	_, err := result(C.defra_backup_export(s.target(), a.s(filepath), export), "basic_export")
	return err
}

// ListActions is the actions in progress or ended with an error.
func (s *store) ListActions(ctx context.Context, opts ...options.Enumerable[options.ListActionsOptions]) ([]client.ActionExecution, error) {
	if err := s.outsideTxn("ListActions"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]client.ActionExecution](C.defra_action_list(s.target(), C.DefraActionListOptions{identity: id}), "list_actions")
}
