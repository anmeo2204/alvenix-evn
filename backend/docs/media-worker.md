# Image worker deployment

Install the reference WebP tools (`cwebp`, from the libwebp package) on the API host and include the executable on PATH. For example, Debian production images install `webp`; Homebrew development hosts install `webp`. The API refuses startup if cwebp is unavailable. Apply migrations using the normal operator migration process before starting the API.

Uploads retain the verified private original unchanged. Image responses report `processing`; PDF and documents report `ready` and never enqueue image work. Existing images are not backfilled.

Recipes preserve aspect ratio and alpha, never upscale, and use the first decoded GIF frame. `thumbnail-v1` is PNG fitted within 320×320. `resize-v1` is PNG fitted within 1280×1280. `webp-v1` is lossless WebP of that resized image. EXIF transforms and animation preservation are outside this worker.

Each API instance runs one attempt at a time with a 120 second deadline. Before decoding, original bytes and SHA-256 must match the recorded metadata and the decoded format must match the verified MIME. Original decoding repeats the 16 MiB, 10,000 pixel per dimension and 40 megapixel limits. Outputs are bounded to 16 MiB each; private temporary directories hold only the bounded resized PNG and WebP. cwebp uses fixed arguments without a shell and captures at most 4 KiB of diagnostics; diagnostics are never persisted as failure reasons.

PostgreSQL claims use database time, fresh tokens and 150 second leases. At most five claims run, with 5, 10, 20, and 40 second retry delays. An expired fifth claim fails safely. All objects use fresh reserved UUID keys and create-only storage. Only the transaction publishing all three variant rows makes Media ready; readers require live ready Media. Tombstones retain abandoned keys and revisit exact object and `.part` cleanup hourly, including writes that arrive late. No original key is used for variants.

SIGTERM stops claims and shares the 10 second HTTP/publisher/worker grace period. The worker reserves the final three seconds of that budget for cancellation and a token-fenced release with a fresh database context capped by the shared deadline. Shutdown returns by that deadline even if a decoder stalls; cancelled decoding cannot proceed to object writes or publication. Failed release recovers through lease expiry. Run database integration only with the dedicated PostgreSQL test database as described in [docs/testing.md](../../docs/testing.md); feature checks leave IDENTITY_TEST_DATABASE_URL unset.

Startup also executes `cwebp -version` with a five second deadline to verify that the executable runs.

The operator `recover-media` pass also revisits abandoned variant rows using
the same claim-token and valid-lease fence. An expired lease permits exact-key
cleanup and the job can be claimed again if its Media remains live. Due Media
purge skips valid leased jobs and deletes only published variant keys after the
Media row is locked. Storage errors leave durable rows for retry; no bucket
inventory is performed. See [MEDIA.md](../MEDIA.md) for retention and audit.
