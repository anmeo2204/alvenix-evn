package contenthttp

import (
	"context"
	"slices"
	"time"

	"golang-core/backend/internal/modules/content"
)

// transitionNow is the clock of the fake transitions: the published_at of a
// publish. A non-UTC zone proves the adapter renders UTC.
var transitionNow = time.Date(2026, 11, 20, 8, 30, 0, 0, time.FixedZone("ICT", 7*3600))

// The lifecycle methods below follow the transition table of
// content.Transition.Sources and the metadata rules of the PostgreSQL
// repository: ErrNotFound wins over a wrong status, ErrInvalidState leaves the
// row unchanged, and transitionErr simulates a database failure.
func (r *memoryRepo) transition(id string, t content.Transition, apply func(*content.Content)) (content.Content, error) {
	r.transitions++
	if r.transitionErr != nil {
		return content.Content{}, r.transitionErr
	}
	i := r.live(id)
	if i < 0 {
		return content.Content{}, content.ErrNotFound
	}
	c := r.items[i]
	if !slices.Contains(t.Sources(), c.Status) {
		return content.Content{}, content.ErrInvalidState
	}
	apply(&c)
	c.UpdatedAt = updatedAt
	r.items[i] = c
	return c, nil
}

func (r *memoryRepo) Publish(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionPublish, func(c *content.Content) {
		now := transitionNow
		c.Status, c.PublishedAt, c.ScheduledAt = content.StatusPublished, &now, nil
	})
}

func (r *memoryRepo) Schedule(_ context.Context, id string, at time.Time) (content.Content, error) {
	r.scheduledWith = append(r.scheduledWith, at)
	return r.transition(id, content.TransitionSchedule, func(c *content.Content) {
		c.Status, c.ScheduledAt, c.PublishedAt = content.StatusScheduled, &at, nil
	})
}

func (r *memoryRepo) CancelSchedule(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionCancelSchedule, func(c *content.Content) {
		c.Status, c.ScheduledAt = content.StatusDraft, nil
	})
}

func (r *memoryRepo) Unpublish(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionUnpublish, func(c *content.Content) {
		c.Status, c.PublishedAt = content.StatusDraft, nil
	})
}

func (r *memoryRepo) Archive(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionArchive, func(c *content.Content) {
		c.Status, c.ScheduledAt, c.PublishedAt = content.StatusArchived, nil, nil
	})
}

func (r *memoryRepo) Restore(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionRestore, func(c *content.Content) {
		c.Status = content.StatusDraft
	})
}
