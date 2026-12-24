# Media library API

All paths are under `/api/v1`. Metadata responses use the standard `data`
envelope and errors use the standard `error` envelope. Every response has
`Cache-Control: no-store`, including authentication failures. Storage backend,
object keys and credentials are never metadata fields.

- `GET /media` requires a session and `media.read`. Query parameters: `page`
  (default 1, maximum 10000000), `per_page` (default 20, maximum 100), optional
  `folder_id` UUID, `kind` (`image`, `pdf`, `document`) and `status` (`uploading`,
  `processing`, `ready`, `failed`). Returns `data.items` and `data.pagination`
  with `page`, `per_page`, `total`, `total_pages`. Live rows only, newest first.
- `GET /media/:id` requires `media.read` and returns live metadata, including
  nullable `folder_id`.
- `DELETE /media/:id` requires `media.delete`, session and CSRF. Any live Content
  reference blocks it with 409; otherwise it returns 204 and hides the Media
  from normal reads and delivery. Stored bytes remain for 30 days.
- `POST /media/:id/restore` requires `media.restore`, session and CSRF. During
  retention it verifies the original and every published ready-image variant at
  the recorded backend/key and returns private Media metadata in `data` (200).
  Expired, purged or missing/damaged bytes return 409 without making Media live.
- `GET /media/deleted` requires `media.restore`. Same `page`/`per_page` rules as
  `GET /media`. Returns soft-deleted, not yet purged Media (including rows past
  `retention_until`) with `deleted_at` and nullable `retention_until` (null
  tombstones cannot be restored but can be purged), sorted
  `deleted_at DESC, id`, in `data.items` and `data.pagination`.
- `DELETE /media/:id/purge` requires `media.delete`, session and CSRF. Purges one
  tombstone immediately, **bypassing the 30-day retention**: deletes the original
  and published variants at their recorded backend/key, verifies absence, then
  sets `purged_at` (204). Invalid id 400. Unknown, live (not soft-deleted) or
  already purged Media 404. A live Content reference, a running job with a valid
  lease, or a concurrently locked row 409. Storage errors return 500 and keep the
  tombstone retryable (call again or let `recover-media` purge it).
- `GET /media/:id/variants` requires `media.read`. Returns
  `[{variant, mime, bytes}]` sorted by `variant`, only for live `ready` Media
  (empty array otherwise, for example PDFs or documents). 404 when the Media is
  not live. No storage backend, key or checksum. Bytes are served by
  `/media/:id/variants/:variant`.
- `PATCH /media/:id` requires `media.update`, session and CSRF. Accepts only
  `name` and `folder_id`; explicit `folder_id: null` moves to the root.
  Unknown fields, including visibility and storage fields, return 400.
- `POST /media/:id/publish` and `/unpublish` require `media.publish`, session
  and CSRF. Publishing requires live, ready Media. Unpublish returns 409 without mutation
  while any live published Content references the Media. The check and update
  share a transaction and Media row lock. Cross-module Content publication and
  link-write coordination is reserved for P09.6.
- `GET /media/folders` requires `media_folders.read` and returns an array. `POST
  /media/folders`, `PATCH /media/folders/:id` and `DELETE /media/folders/:id`
  require `media_folders.create` (POST), `media_folders.update` (PATCH) or `media_folders.delete` (DELETE), session and CSRF. Create requires `name`; patch accepts
  only `name` and nullable `parent_id`. Cycles and occupied deletion return 409.
  Create returns 201, updates 200, deletion 204. Folders never move stored bytes.
- `GET /media/:id/file` and `/media/:id/variants/:variant` require an active
  session and `media.read`. Anonymous equivalents are
  `/public/media/:id/file` and `/public/media/:id/variants/:variant`.
  Public delivery checks live + ready + public on every request; ineligible or
  absent objects return 404. Variant identifies the exact persisted variant
  label (for example `webp-v1`). Delivery resolves the backend recorded on that
  specific original or variant, independently of the current upload default.

Downloads proxy bounded bytes, never redirect, close readers, respect request
cancellation and have a 30-second operation timeout. They send verified MIME,
`nosniff`, and safe Content-Disposition (documents/PDFs are attachments).
Range and conditional requests are not supported. Metadata edits preserve Media
identity, original and variant object locations, checksums and bytes.

Final QA must exercise the PostgreSQL folder/FK/cycle behavior, transactional
multi-Content unpublish blockers, public eligibility rechecks, and original and
variant delivery after changing the default backend, plus soft delete, restore
and retention purge. Feature checks do not start
a database or server.
