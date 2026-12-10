# Private Media upload

Apply Goose migrations explicitly before starting the API; the new
`20261121000100_media_upload_intents.sql` preserves P09.1 verified-field constraints.
`20261124000100_media_retention.sql` adds durable purge tracking.
No API startup migration runs.

`POST /api/v1/media` accepts exactly one multipart part named `file`, including a
filename and explicit Content-Type. Use the existing session cookie, same-origin
Origin/Referer, X-CSRF-Token and `media.upload` permission. Middleware evaluates
session, CSRF/Origin, permission, then input. Success is HTTP 201:

```json
{"data":{"id":"<uuid>","name":"example.txt","verified_mime":"text/plain","bytes":5,"checksum":"<sha256 hex>","kind":"document","visibility":"private","status":"ready","created_at":"<UTC timestamp>"}}
```

Every upload has independent UUID identity and an independent generated immutable
storage key. The public response has exactly these nine fields. Storage locations,
credentials and URLs are never returned. Library detail responses additionally
include nullable `folder_id`; delivery routes are documented in
`docs/media-library.md`.
Malformed, empty, unsupported, mismatched or oversized input returns 400
VALIDATION_ERROR. Storage/database errors return the existing sanitized 500 envelope.

## Limits and verification

The file limit is 16 MiB (16,777,216 bytes); request limit is 16 MiB + 64 KiB
(16,842,752 bytes), including multipart headers, boundaries and epilogue. File input
reads at most file limit + 1; the request reader reads at most request limit + 1.
The API's existing HTTP read/write timeouts remain 15 seconds. Storage operations
have a 30-second maximum, bounded further by request cancellation.

Extensions and declared MIME must agree with the verified format:

- `.jpg`, `.jpeg`: image/jpeg; `.png`: image/png; `.gif`: image/gif;
  `.webp`: image/webp. Decode config before decoding image pixels, maximum 10,000
  per dimension and 40,000,000 pixels. WebP must also have a consistent RIFF length.
- `.pdf`: application/pdf, PDF version header, EOF, startxref pointer to an xref
  table/stream and Catalog/Root markers. This is structural validation, not a
  malware scanner or a complete PDF semantic validator.
- `.txt`: text/plain, valid UTF-8 without NUL or binary control characters
  (tab, LF, CR allowed). MIME parameters are accepted; bytes must still be UTF-8.
- `.docx`, `.xlsx`, `.pptx`: their corresponding standard Office Open XML MIME
  types. ZIP must contain content types, package relationships and matching main
  document XML. Every entry is decompressed and CRC checked. Maximum 256 entries,
  64 MiB total uncompressed and 100:1 per-entry compression ratio. XML tokens
  have a 64 KiB parser budget to prevent one token allocating an entire entry. Reject absolute,
  traversal, backslash, duplicate and symlink paths, malformed XML and VBA entries.

PDF markers and text UTF-8 are scanned through fixed buffers; PDF header/xref
probes use bounded ReaderAt windows. Office entries flow directly through a
bounded XML decoder or discard stream, reaching ZIP EOF for size/CRC validation.
No document or decompressed ZIP entry is loaded as a whole into memory.

Originals may contain active content; validation makes no content-safety claim.

## Environment and storage operations

The process reads environment only. API and recovery CLI validate storage settings;
identity-only CLIs do not need S3 settings.

| Environment | Default / requirement |
| --- | --- |
| MEDIA_DEFAULT_BACKEND | `local`; only `local` or `s3` |
| MEDIA_LOCAL_ROOT | `./var/media/originals`; always required, including S3 default |
| MEDIA_SPOOL_ROOT | `./var/media/spool`; always required; different from originals |
| MEDIA_S3_ENDPOINT | unset; http(s) origin, no credentials/path/query; HTTPS in production |
| MEDIA_S3_REGION | `us-east-1` |
| MEDIA_S3_BUCKET | required when S3 enabled |
| MEDIA_S3_ACCESS_KEY_ID | required when S3 enabled |
| MEDIA_S3_SECRET_ACCESS_KEY | required when S3 enabled |

S3 is enabled when selected as default or any endpoint/bucket/credential setting is
supplied. Partial configuration fails startup with setting names, without values.
Local default requires no S3 secrets. Both adapters remain in the registry with S3
enabled. Retain the same Local root/mount when switching to S3; default affects
only new intents. Persisted backend/key always controls Open, Exists, Delete and
recovery. Never remove a backend or its credentials while its Media/intents exist.
Use a durable, private Local directory outside web/static serving and a private
spool, both owned by the process user (0700, files 0600). Run recovery against the
same spool filesystem used by upload; for multiple hosts, mount a shared private
spool and Local volume. Do not point roots at a directory shared with untrusted writers.

Provision a **private S3 bucket**, block public access and disable public bucket
policies. The adapter sends signed path-style requests, no public ACL, and no
presigned/public URL. Bucket privacy is an operator prerequisite; the API does not
change bucket policy. Grant only the needed GetObject/PutObject/DeleteObject
permissions. The endpoint must support atomic `If-None-Match: *` PutObject and
reject an existing key with 412/409. There is no overwrite fallback, multipart
upload, background inventory, or fallback to another backend. Local publishes by
exclusive stage creation, file fsync, atomic no-replace hard-link and directory
fsync; use a filesystem supporting those semantics.

## Manual recovery

From `backend/`, with the same DATABASE_URL and storage environment as API:

```sh
go run ./cmd/recover-media -limit 100 -audit-offset 0
```

`-limit` is 1..1000, default 100; total command timeout is five minutes and each
intent operation has a 30-second timeout. Run periodically via the operator's
scheduler. Exit 0 means the selected unlocked batch reconciled; exit 1 means a
configuration/DB/storage failure or incomplete pass, and retained intents retry.
`-audit-offset` selects a page of persisted keys for presence checks; advance
the offset by `-limit` to audit later pages. Divergence also exits 1.
Logs expose only counts and safe error categories. Check remaining expired intents
after a pass; active locked writers are skipped, not failures.

An intent with independent media UUID, backend/key/name and 15-minute deadline is
committed before creating the spool or writing storage. Upload and recovery share
an exclusive database row lock, held through bounded I/O. This occupies a pool
connection; size DB_MAX_CONNS for upload concurrency. A writer rechecks intent
state/deadline after claiming. A final transaction inserts verified private ready
Media and marks the intent complete. 201 requires acknowledged commit. Spool is
removed before final commit. Failed or ambiguous commits never cause eager object
deletion or false success.

Recovery selects expired unfinished intents by deadline/id, then locks and rechecks
each. Committed Media is checked first and its original is preserved, including
when commit acknowledgement was lost. Otherwise recovery deletes the exact final
key, deterministic Local `.part` key, and intent-named spool. Failures retain durable
state. Cleanup attempts and next retry are recorded; cleanup tombstones remain
and are retried hourly **indefinitely**, to catch a remote write that settles after
a lost DB lock or client timeout. Do not delete tombstones on a single absent-object
check. This is eventual cleanup with repeated recovery and settled remote writes,
not storage fencing under an indefinitely stalled remote request. No bucket scan
or arbitrary preexisting orphan deletion occurs.

Unreferenced Media soft delete records `deleted_at` and `retention_until` using
database time, retaining originals and published variants for 30 days. Normal
list, detail and delivery routes hide tombstones. `POST /api/v1/media/:id/restore`
checks persisted original and ready-image variant byte counts and SHA-256 before
restoring as private. Expired, purged, missing or damaged Media remains deleted.
`DELETE /api/v1/media/:id/purge` (`media.delete`) purges one tombstone on demand
without waiting for `retention_until`, using the same object deletion, absence
check, Content-reference and job-lease guards as the recovery command below.

The same recovery command selects bounded due tombstones, skips live Content
references and valid image-job leases, deletes only recorded original and
published variant keys on their recorded backend, verifies absence, then commits
`purged_at`. Delete/HEAD errors, unknown backend and ambiguous DB commits leave
the tombstone retryable. It also uses token/lease-fenced orphan rows to clean
abandoned variant keys and `.part` files; rows remain for hourly retry. Audit
compares recorded unpurged and purged keys with storage, reports divergence and never
changes purge state. Keep historical Local mounts and S3 configuration available
after changing the default backend. This command does not bulk-copy objects or
inventory buckets.

Final QA must verify Goose Up on its dedicated test database, real PostgreSQL
transaction/row-lock interleavings and ambiguous outcomes, and may test a
provisioned private S3-compatible endpoint's conditional-write/privacy behavior.
Fast tests use temporary Local roots and a signed local HTTP S3 fixture; they do
not establish real bucket policy or provider semantics. Do not set
IDENTITY_TEST_DATABASE_URL or run smoke in feature checks.
