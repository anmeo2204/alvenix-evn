package contenthttp

import (
	"context"
	"errors"
	"time"

	"golang-core/backend/internal/modules/content"
)

// The lifecycle transition methods below only complete content.Repository for
// tests that never use them.
var errLifecycleNotUsed = errors.New("lifecycle transitions are not used by these tests")

func (r *memoryRepo) Publish(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *memoryRepo) Schedule(context.Context, string, time.Time) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *memoryRepo) CancelSchedule(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *memoryRepo) Unpublish(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *memoryRepo) Archive(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}

func (r *memoryRepo) Restore(context.Context, string) (content.Content, error) {
	return content.Content{}, errLifecycleNotUsed
}
