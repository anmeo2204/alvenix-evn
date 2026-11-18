package app

import (
	"context"
	"errors"
	"time"

	"golang-core/backend/internal/modules/content"
)

// The lifecycle transition methods below only complete content.Repository for
// tests that never use them.
var errLifecycleNotUsed = errors.New("lifecycle transitions are not used by these tests")

func (r *authTestContentRepo) Publish(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *authTestContentRepo) Schedule(context.Context, string, time.Time) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *authTestContentRepo) CancelSchedule(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *authTestContentRepo) Unpublish(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *authTestContentRepo) Archive(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *authTestContentRepo) Restore(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}
