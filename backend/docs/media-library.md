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
- `PATCH /media/:id` requires `media.update`, session and CSRF. Accepts only
  `name` and `folder_id`; explicit `folder_id: null` moves to the root.
  Unknown fields, including visibility and storage fields, return 400.
- `POST /media/:id/publish` and `/unpublish` require `media.publish`, session
  and CSRF. Publishing requires live, ready Media. Unpublish returns 409 without mutation
  while any live published Content references the Media. The check and update
  share a transaction and Media row lock. Cross-module Content publication and
  link-write coordination is reserved for P09.6.
- `GET /media/folders` requires `media.manage` and returns an array. `POST
  /media/folders`, `PATCH /media/folders/:id` and `DELETE /media/folders/:id`
  require `media.manage`, session and CSRF. Create requires `name`; patch accepts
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
variant delivery after changing the default backend. Feature checks do not start
a database or server.
