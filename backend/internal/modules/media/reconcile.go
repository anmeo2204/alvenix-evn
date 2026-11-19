package media

import (
	"context"
	"errors"
)

type VariantCleanupRepository interface {
	AbandonedImages(context.Context, int) ([]VariantObject, error)
}

type AuditObject struct {
	Media   Media
	Present bool
}
type AuditRepository interface {
	AuditObjects(context.Context, int, int) ([]AuditObject, error)
}

// Audit compares persisted unpurged and purged metadata with exact object keys.
// It never changes purge state; an uncertain HEAD remains an operator error.
func Audit(ctx context.Context, repo AuditRepository, stores Registry, limit, offset int) (int, error) {
	if limit < 1 || limit > 1000 || offset < 0 {
		return 0, Validation()
	}
	objects, e := repo.AuditObjects(ctx, limit, offset)
	if e != nil {
		return 0, internal(e)
	}
	checked := 0
	var failures []error
	for _, o := range objects {
		exists, err := stores.Exists(ctx, o.Media)
		if err != nil {
			failures = append(failures, err)
		} else if exists != o.Present {
			failures = append(failures, errors.New("media metadata/storage divergence"))
		}
		checked++
	}
	return checked, internalOrNil(errors.Join(failures...))
}

// ReconcileVariants uses the worker's token/lease-fenced orphan selection.
// The durable orphan row remains for later passes, including late writes.
func ReconcileVariants(ctx context.Context, repo VariantCleanupRepository, stores Registry, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, Validation()
	}
	objects, e := repo.AbandonedImages(ctx, limit)
	if e != nil {
		return 0, internal(e)
	}
	done := 0
	var failures []error
	for _, o := range objects {
		store, err := stores.Resolve(o.Backend)
		if err == nil {
			err = store.Delete(ctx, o.Key)
		}
		if err == nil {
			err = store.Delete(ctx, o.Key+".part")
		}
		if err == nil {
			var exists bool
			exists, err = store.Exists(ctx, o.Key)
			if err == nil && exists {
				err = errors.New("orphan object remains")
			}
			if err == nil {
				exists, err = store.Exists(ctx, o.Key+".part")
				if err == nil && exists {
					err = errors.New("orphan staging object remains")
				}
			}
		}
		if err != nil {
			failures = append(failures, err)
		} else {
			done++
		}
	}
	return done, internalOrNil(errors.Join(failures...))
}

func internalOrNil(e error) error {
	if e == nil {
		return nil
	}
	return internal(e)
}
