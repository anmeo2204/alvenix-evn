package app

import (
	"context"
	"slices"
	"time"

	"golang-core/backend/internal/modules/content"
)

// appTransitionNow is the publish time of the fake transitions.
var appTransitionNow = time.Date(2026, 11, 20, 1, 30, 0, 0, time.UTC)

// The lifecycle methods below follow content.Transition.Sources and the
// metadata rules of the PostgreSQL repository: not found wins over a wrong
// status, and a wrong status (ErrInvalidState) leaves the row unchanged.
func (r *authTestContentRepo) transition(id string, t content.Transition, apply func(*content.Content)) (content.Content, error) {
	r.transitions++
	i := r.live(id)
	if i < 0 {
		return content.Content{}, content.ErrNotFound
	}
	c := r.items[i]
	if !slices.Contains(t.Sources(), c.Status) {
		return content.Content{}, content.ErrInvalidState
	}
	apply(&c)
	c.UpdatedAt = c.UpdatedAt.Add(time.Hour)
	r.items[i] = c
	return c, nil
}

func (r *authTestContentRepo) Publish(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionPublish, func(c *content.Content) {
		now := appTransitionNow
		c.Status, c.PublishedAt, c.ScheduledAt = content.StatusPublished, &now, nil
	})
}

func (r *authTestContentRepo) Schedule(_ context.Context, id string, at time.Time) (content.Content, error) {
	return r.transition(id, content.TransitionSchedule, func(c *content.Content) {
		c.Status, c.ScheduledAt, c.PublishedAt = content.StatusScheduled, &at, nil
	})
}

func (r *authTestContentRepo) CancelSchedule(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionCancelSchedule, func(c *content.Content) {
		c.Status, c.ScheduledAt = content.StatusDraft, nil
	})
}

func (r *authTestContentRepo) Unpublish(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionUnpublish, func(c *content.Content) {
		c.Status, c.PublishedAt = content.StatusDraft, nil
	})
}

func (r *authTestContentRepo) Archive(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionArchive, func(c *content.Content) {
		c.Status, c.ScheduledAt, c.PublishedAt = content.StatusArchived, nil, nil
	})
}

func (r *authTestContentRepo) Restore(_ context.Context, id string) (content.Content, error) {
	return r.transition(id, content.TransitionRestore, func(c *content.Content) {
		c.Status = content.StatusDraft
	})
}
