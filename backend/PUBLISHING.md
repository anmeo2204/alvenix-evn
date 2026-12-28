# Publication and Media visibility

Publishing and scheduling validate every managed Media reference (featured,
gallery, attachment, embedded). Media must be live, public and ready. A rejected
write returns the existing 409 conflict envelope and rolls back the Content and
links. Successful publication never changes Media visibility. Published creation,
body updates and link replacement enforce the same rule.

Content transactions use READ COMMITTED and lock Content first, then distinct
Media UUIDs in order with FOR SHARE. Media unpublish and delete use READ COMMITTED,
lock Media FOR UPDATE, then run a separate nonlocking Content blocker query.
They never lock Content. The fresh blocker snapshot after a lock wait sees a
Content writer that committed while the Media operation waited.

POST `/api/v1/media/:id/unpublish` returns 409 when any live published Content
references it. DELETE `/api/v1/media/:id` requires authentication, CSRF/same-origin
validation, then `media.delete`. It returns 204 on soft deletion, 404 for a missing
or already deleted item and 409 if any live Content references it, including draft
and scheduled Content or shared references. Responses use `Cache-Control:
no-store`. Deletion retains links, original objects and variants.

The scheduled publisher rechecks Media in the claiming transaction. An unavailable
reference keeps Content scheduled and preserves `scheduled_at`; it records only
`media_unavailable`, increments an attempt counter bounded at 31, and retries after
30 seconds, doubling to a maximum of one hour. Retries continue indefinitely.
Future retries are skipped. Healthy rows in the same batch still publish, and a
full claimed batch continues the pass even if it published zero rows. SQL errors
and cancellation roll back the entire batch, including retry state. A fresh
schedule, successful publication or exit from scheduled clears retry fields.
`PublishDue` continues to return only the published count.

The opt-in PostgreSQL tests in `internal/modules/content/postgres` use disposable
schemas in the dedicated local `golang_core_test` database. Final QA runs the
[docs/testing.md](../docs/testing.md) engine command with `IDENTITY_TEST_DATABASE_URL` set through its secure
configuration. Feature checks leave it unset; skips do not verify database
behavior. New concurrency cases observe actual lock queues and check for zero
invalid published joins after both competitors finish.
