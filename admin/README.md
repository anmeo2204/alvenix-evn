# Admin

Shell UI của repo này. Stack: **Vite 6 + React 19 + TypeScript + Tailwind CSS v4** (npm).

Admin đăng nhập vào `backend/` bằng cookie session: client gọi `/api/v1` cùng origin, Vite chuyển `/api` sang API. Đã có Users/Roles và bản tham chiếu Content, Taxonomy (categories, tags), Media (library, folder, picker gắn vào content). Mỗi module nằm trong `src/features/<tên>/` với `api.ts` và `registration.tsx`. Mốc hiện tại: [docs/baseline.md](../docs/baseline.md).

Phần xác thực:

| Việc | File |
|---|---|
| Client HTTP (envelope, `ApiError`, abort) | `src/lib/api/` |
| Session, login/logout, route guard | `src/features/identity/` |
| Form đăng nhập, layout trang auth | `src/components/auth/` |
| Route `/auth/login` | `authRoutes` trong `src/routes.tsx` |

Session và CSRF token chỉ nằm trong bộ nhớ React. Không lưu token vào `localStorage`/`sessionStorage`. Sau khi reload, app gọi `GET /api/v1/auth/me` để lấy lại user và CSRF token. Route quản trị nằm sau `RequireAuth`: chưa đăng nhập thì chuyển tới `/auth/login`. Chuỗi UI mới của phần này chỉ có trong `src/locales/en`; ngôn ngữ khác dùng fallback tiếng Anh.

Template đầy đủ (demo, dashboard, form, table…) chỉ để xem, không copy vào repo:

`/Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core`

Không import từ template. Không sửa template. Rule cho agent nằm ở `AGENTS.md`. Bản đồ file nằm ở `TEMPLATE_MAP.md`.

## Chạy shell

### Go API và admin cùng lúc

Từ gốc repo, `make dev` chạy API và shell cùng lúc. `TAILSCALE_IP` trong `.env` trống thì shell ở `http://localhost:5173`, API ở `http://127.0.0.1:8080`. Có IP Tailscale thì cả hai nghe trên IP đó (cổng 5173 và 8080). Cần `DATABASE_URL` và đã chạy migration, xem README gốc.

Trình duyệt chỉ mở admin. Vite chuyển `/api/*` sang API, path giữ nguyên, địa chỉ lấy từ biến môi trường `API_PROXY_TARGET` (mặc định `http://127.0.0.1:8080`; `make dev` đặt đúng theo `TAILSCALE_IP`). Vite không đổi header `Origin`.

Quy tắc `APP_ORIGIN`:

- `APP_ORIGIN` của API là origin của admin, đúng scheme, host và port trên thanh địa chỉ. `make dev` đặt giá trị này và ghi đè giá trị trong `.env`.
- Mở `http://127.0.0.1:5173` khi `APP_ORIGIN` là `http://localhost:5173` thì login trả 403. Dùng đúng `http://localhost:5173`.
- Không đăng nhập ở `http://127.0.0.1:8080`: origin đó không khớp `APP_ORIGIN`.
- Port 5173 bận thì Vite đổi port và origin lệch; giải phóng port rồi chạy lại.

Chưa có user thì tạo bằng CLI. Lệnh hỏi password ẩn hai lần trong Terminal, không nhận password qua flag hay pipe:

```bash
cd backend
go run ./cmd/create-user -email you@example.com
```

Sau đó mở `http://localhost:5173`, app chuyển tới `/auth/login`. Đăng nhập xong vào trang chủ. Menu tài khoản ở header có Sign out.

### Chỉ shell

Từ `admin/`:

```bash
npm ci
npm run dev            # http://localhost:5173
```

Nếu API không chạy, app dừng ở màn lỗi có nút thử lại. Chạy `npm run dev` riêng cần tự đặt `API_PROXY_TARGET` (và `APP_ORIGIN` phía API) khi API không ở `http://127.0.0.1:8080`. `cp .env.example .env` là tùy chọn.

## Lệnh

| Lệnh | Việc |
|---|---|
| `npm run dev` | Dev server, http://localhost:5173 |
| `npm run build` | `tsc -b` rồi build ra `dist/` |
| `npm run preview` | Xem bản `dist/` |
| `npm run lint` | ESLint |
| `npm run typecheck` | TypeScript riêng, gồm source, test và config |
| `npm run test:unit` | Vitest run, jsdom + RTL; không watch |
| `npm run test:smoke` | Playwright Chromium headless; final QA |
| `npm run format` | Prettier ghi file |
| `npm run format:check` | Prettier chỉ kiểm tra |

`.env` nhận biến `VITE_` cho app, và `API_PROXY_TARGET` cho `vite.config.ts` (không vào bundle). App chạy khi các biến này trống.

| Biến | Khi nào đặt |
|---|---|
| `API_PROXY_TARGET` | API không ở `http://127.0.0.1:8080`. `make dev` tự đặt |
| `VITE_GTM_ID` | Bật analytics. Trống thì không gửi gì |
| `VITE_BASE` | Deploy dưới subpath, ví dụ `/admin/` |

## Việc chỉnh đầu tiên

Thứ tự fork tổng thể (env, migration, seed, smoke): [docs/starter.md](../docs/starter.md).

1. **Tên** — `src/config/brand.ts`. `name` ra title trình duyệt và footer. Logo vẽ bằng SVG, không ghép từ `nameLead` / `nameAccent`.
2. **Logo** — thay file, giữ nguyên tên:
   - `public/brand/logo.svg` — wordmark nền sáng
   - `public/brand/logo-white.svg` — wordmark nền tối và sidebar tối
   - `public/brand/mark.svg` — dấu khi sidebar thu gọn
   - `public/favicon.svg` — favicon
3. **Menu** — `src/data/menu.ts`. Thêm mục thì thêm key cùng tên vào `src/locales/en/nav.json` (sidebar gọi `t('nav:<key>')`).
4. **Bật / tắt chrome** — `src/config/features.ts`.

Đang bật: search, đổi skin, ngôn ngữ, fullscreen, customizer, đổi theme, search sidebar, favorites.

Menu profile ở header đang bật và lấy email từ session. Đang tắt cho đến khi có dữ liệu thật: apps launcher, mega menu, thông báo, user card. Không bật notification bằng dữ liệu giả.

## Thêm một trang

Tạo page bằng component sẵn có. Ví dụ `src/pages/OrdersPage.tsx`:

```tsx
import {PageHeader} from '@/layout/PageHeader'
import {Card, CardBody} from '@/components/ui'

export function OrdersPage() {
    return (
        <>
            <PageHeader title="Orders" />
            <Card>
                <CardBody>Nội dung trang.</CardBody>
            </Card>
        </>
    )
}
```

Đăng ký trong `src/routes.tsx`:

```tsx
import {OrdersPage} from '@/pages/OrdersPage'

export const appRoutes: AppRoute[] = [
    {path: '/orders', element: <OrdersPage />},
]
```

Thêm vào `src/data/menu.ts` và `src/locales/en/nav.json`:

```ts
{key: 'orders', label: 'Orders', icon: Receipt, to: '/orders'}
```

```json
"orders": "Orders"
```

`path` trong route có dấu `/` đầu. Menu `to` khớp path đó. Trang lạ rơi vào 404 (`src/pages/errors/Error404Page.tsx`).

Màu lấy từ token: `bg-surface`, `text-foreground`, `text-muted-foreground`, `border-border`, `bg-primary`. Không ghi mã màu trong page.

### Bố trí trang

Mọi module theo cùng khuôn. Mẫu tham chiếu: `src/features/users/UsersList.tsx` (danh sách), `src/features/content/ContentForm.tsx` (chi tiết).

- **Hành động chính** (tạo mới, upload) đặt ở `action` của `PageHeader`. Điều hướng dùng `ActionLink`, thao tác trong trang dùng `Button`.
- **Danh sách:** một `Card` chứa theo thứ tự `Toolbar` (tìm kiếm, bộ lọc), `LoadState`, rồi `EmptyState` hoặc bảng `Table`/`THead`/`Th`/`Tr`/`Td` (mở bản ghi bằng `RowLink`), cuối cùng là dòng footer có tổng số và `Pagination` của UI kit.
- **Chi tiết/sửa:** `grid gap-6 lg:grid-cols-3`. Form chính ở `lg:col-span-2`, panel phụ (trạng thái, taxonomy, media, sessions, roles) ở cột phải, mỗi panel một `Card`.
- **Trạng thái:** `LoadState` hoặc `LoadingRows` khi tải (skeleton, có nhãn `role="status"`), `ApiErrorAlert` khi lỗi (truyền `action` cho nút Retry), `EmptyState` khi trống. Không để trang trắng.
- **Hiển thị:** trạng thái bản ghi bằng `Badge` có `tone`; ngày giờ bằng `toLocaleString(i18n.language)`, không in chuỗi ISO.
- **Form:** nút đặt góc dưới bên phải; Cancel dùng `variant="outline"`; thao tác phá hủy dùng `tone="danger"` và đi qua `Modal` xác nhận nếu luồng hiện tại đã có.

Các phần dùng chung nằm ở `src/components/DataTable.tsx` và `src/components/ApiErrorAlert.tsx`. Đổi bố trí mà không đổi tên truy cập (label, `aria-label`, chữ trên nút): test unit và Playwright tìm phần tử theo các tên đó.

## Xem giao diện gốc

Chạy template ở port khác khi cần nhìn mẫu. Không copy gì từ lần chạy đó.

```bash
cd /Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core
npm ci
npm run dev -- --port 5174
```

App làm việc ở `5173`. Catalog ở `5174`.

Tra `TEMPLATE_MAP.md` rồi chỉ mở đúng nhóm demo. Ví dụ form nằm ở `lumi-fe-core/src/pages/forms/`, UI kit demo ở `lumi-fe-core/src/pages/ui/`.

Component đã có trong app thì dùng luôn, import từ `@/components/ui`. Thiếu thì copy đúng phần đó vào app này, cùng file nó import trực tiếp (component, style, type, hook). Không copy cả page demo, không copy `src/data/` mẫu, không copy ảnh trong `public/photos` hay `public/illustrations`.

```tsx
import {Card, CardBody} from '@/components/ui'
```

Không viết import trỏ sang `lumi-fe-core`.

## Shell có sẵn

| Việc | File |
|---|---|
| Layout, sidebar, header, footer | `src/layout/` |
| Theme sáng/tối, skin | `src/hooks/useTheme.ts`, `src/context/LayoutContext.tsx`, `src/config/layoutDefaults.ts` |
| Token màu, font | `src/styles/index.css` |
| UI (Button, Card, Modal, Table field, …) | `src/components/ui/` |
| Logo | `src/components/BrandLogo.tsx` |
| i18n | `src/i18n/`, `src/locales/` |

`RichTextEditor` không nằm trong barrel `@/components/ui`. Import thẳng `@/components/ui/RichTextEditor` trong page cần nó.

Đổi skin và layout lúc chạy bằng customizer trên header (icon bánh răng). Cấu hình lưu trong `localStorage`.

## A01 test gates and prerequisites

Use Node 22.23.4 and npm 10.9.9 (CI uses Node 22.23.4), then `cd admin && npm ci` without override flags. All six gates are non-watch and propagate failures: `npm run format:check`, `npm run lint`, `npm run typecheck`, `npm run build`, `npm run test:unit`, `npm run test:smoke`. Developer runs the first five from the repo root with `cd admin &&` before each command. jsdom tests use real AuthProvider/RequireAuth/AuthErrorPanel and the HTTP client with restored fetch mocks; browser files are excluded from Vitest. TypeScript checks both suites and their configs.

Final QA repeats all gates on the merged branch and installs the browser prerequisite with `npx playwright install --with-deps chromium` in a provisioned environment (CI does this). Missing node_modules, Chromium or OS libraries is blocked, never a pass. Report command exit statuses and pass/fail/skip counts; skipped tests are not evidence of passing criteria.

Chromium is a heavy resource: one worker, one managed Vite server on `127.0.0.1:4173`, strict port, no server reuse. Run at most one admin smoke job locally and serialize it with other heavy resources per [testing](../docs/testing.md). Do not start Vite/browser from default fast-tier work. Playwright owns server/context teardown; after an interrupted run verify its owned server/browser processes stopped before retrying (do not kill unrelated processes). `test-results/` and `playwright-report/` are ignored, replaced on subsequent runs; preserve failure evidence for QA before removing them. CI uploads failure traces, screenshots and HTML reports for seven days and cancels superseded branch runs.

The context-wide fixture is installed before navigation, resets session/counters per test, blocks service workers, asserts login JSON and logout CSRF, and aborts/fails every unexpected `/api/**` request at teardown. No Go API, database or real credentials are needed. This proves UI behavior against controlled envelopes, not real backend authentication/security. Smoke covers guest/login/reload/logout/reprotection, Home, authenticated unknown-route 404, theme/skin changes and narrow sidebar open/close. No visual snapshots or full layout matrix.

### Dependency compatibility evidence (2026-11-24)

Registry queries: `npm view <package>@<version> engines peerDependencies --json`; optional peers checked with `npm view <package>@<version> peerDependenciesMeta --json`. Installed Node `v22.23.4`, npm `10.9.9`.

| Exact devDependency | Registry engines.node | Registry peerDependencies |
|---|---|---|
| `vitest@3.2.4` | `^18.0.0 \|\| ^20.0.0 \|\| >=22.0.0` | All optional: jsdom `*`, happy-dom `*`, @vitest/ui and @vitest/browser `3.2.4`, @types/node `^18.0.0 \|\| ^20.0.0 \|\| >=22.0.0`, @types/debug `^4.1.12`, @edge-runtime/vm `*` |
| `jsdom@26.1.0` | `>=18` | Optional canvas `^3.0.0` |
| `@testing-library/react@16.3.0` | `>=18` | react/react-dom `^18.0.0 \|\| ^19.0.0`, @testing-library/dom `^10.0.0`; optional @types/react and @types/react-dom `^18.0.0 \|\| ^19.0.0` |
| `@testing-library/dom@10.4.1` | `>=18` | None |
| `@playwright/test@1.56.1` | `>=18` | None |

`npm view vitest@3.2.4 dependencies.vite --json` returns `^5.0.0 || ^6.0.0 || ^7.0.0-0`, compatible with locked Vite 6.4.3. Runtime stack lock versions before/after: React and React DOM 19.2.7, React Router DOM 7.18.1, Vite 6.4.3, TypeScript 5.9.3. React type peers are already 19.x. No runtime stack upgrade or force/legacy-peer-deps flags are needed. Optional alternate environments/UI/canvas peers are not required by this jsdom suite.

## A02.1 transport and A02.3 handoff

Owned files: `src/lib/api/client.ts`, `src/lib/api/index.ts`, colocated transport tests,
`src/features/identity/AuthProvider.tsx`, identity API comments/tests and this README.
Later A02.2/A02.3 work must coordinate changes to these files with the identity owner.

```ts
import {apiRequest, apiUpload, apiDownload} from '@/lib/api'

const item = await apiRequest<{id: string}>('/items', {
    method: 'POST',
    body: {name: 'Example'},
})
const upload = await apiUpload<{id: string}>('/files', file, {signal})
const bytes: ArrayBuffer = await apiDownload('/files/example', {signal})
```

Paths are relative to `/api/v1`; cookies use `credentials: 'same-origin'`.
JSON and upload successes return envelope `data`, or `undefined` on 204/empty body.
Upload defaults to POST and constructs exactly one `file` part with the original filename
and bytes. It removes caller Content-Type regardless of casing so Fetch supplies the boundary.
Download defaults to GET and returns raw bytes (including an empty ArrayBuffer).
All helpers accept method, headers and signal; download also accepts a JSON request body.

`setCsrfToken(string | null)` stores only memory state. AuthProvider owns synchronization:
successful login/me installs the token, confirmed unauthenticated me and successful/already-401
logout clear it. Failed mutations preserve the session. Obsolete/aborted me completions are
ignored, including after unmount or a successful login/logout. The identity logout token argument
is now supplied after preceding serialized cookie transitions. Ordinary unsafe requests read
current memory immediately at dispatch and replace any caller CSRF header. `/auth/login` is explicitly exempt and sends no CSRF header.
No token is persisted to localStorage or sessionStorage.

A02.3 should use this setter after confirmed session transitions through one shared refresh
owner. Transport never refreshes session/permissions, navigates, retries or replays a mutation;
each helper invocation sends at most one Fetch request. Refresh orchestration must avoid
recursive refresh and decide explicitly what to do with the original failed action. A new token
only affects subsequent requests, including when replaced during a pending request.

Every mode shares `ApiError`: `status`, `code`, `message`, optional `requestId`, field
`details` (`field`/`code`) and whole-second `retryAfter`. Binary HTTP failures decode the same
JSON error envelope. Malformed/empty HTTP errors fall back to `HTTP_ERROR`; invalid JSON
success envelopes yield `INVALID_RESPONSE`. Network and body-read failures yield status 0,
`NETWORK_ERROR`; abort errors are rethrown unchanged. Only nonnegative safe-integer seconds
in Retry-After are accepted, not HTTP dates. Error metadata is available to the future refresh
owner without transport side effects.

Vitest provides controlled Fetch/identity regression evidence, retaining A01 component tests.
It does not prove real API integration or backend security. Final QA must repeat the five fast
gates on the merged branch and run the serialized A01 Chromium smoke gate; feature work does
not start browser/server/database processes.

## A02.3 live permission authority

`AuthProvider` owns one `/auth/me` flight per session generation. Bootstrap, retry,
login follow-up, `refresh()` and contextual permission 403 share it. Login is provisional:
only a validated `/me` user, nonempty CSRF and catalog permissions array (`[]` is valid)
can establish permission authority. Refresh immediately removes permission trust. Failure
keeps known identity/CSRF for Home/logout, blocks permission content and exposes retry.
401 from a current ordinary request clears identity/token; network/5xx never mean logout.
Generations fence old responses, revisions bound late 403 waves, and login/logout HTTP is
serialized to preserve browser Set-Cookie order. No automatic mutation replay or `/me` retry.

Use `usePermission()` or `<PermissionGate requiredPermission="categories.manage">` for
actions and `AppRoute.requiredPermission` / `MenuItem.requiredPermission` for a single
catalog requirement. Routes use `RequirePermission` before mounting their child. All menu
consumers filter empty ancestors, including sidebar search/favorites, dual rail, mega menu
and breadcrumbs. Omitted requirements keep existing behavior. The catalog mirrors
`backend/internal/modules/rbac/permissions.go`; role names never imply grants.
Protected HTTP calls declare `requiredPermission` in `RequestOptions` for JSON/upload/binary.
Only status 403, code `FORBIDDEN`, message `Forbidden` with that context refreshes permissions.
Exact `CSRF validation failed` and `Origin not allowed` remain distinct ordinary errors;
other policy 403s do not refresh. Session authority stays in memory.

### Fixture and real acceptance are separate

- Fast/unit (feature): from repository root run `cd admin && npm run format:check`,
  `cd admin && npm run lint`, `cd admin && npm run typecheck`,
  `cd admin && npm run test:unit`, `cd admin && npm run build`.
- Headless fixture (final QA): `cd admin && npm run test:smoke`. Existing A01 shell
  regressions plus `authorization.spec.ts` use controlled API envelopes. The dedicated
  `vite.acceptance.config.ts` serves `tests/harness/` at `/__acceptance/*`; production
  routing and build never import this harness. Fixture evidence is not real integration.
- Real integration (final QA): `cd admin && npm run test:integration`. Python stdlib
  owns preflight, schema, unchanged Goose/Go CLI invocations, API/Vite and Playwright.
  `playwright.integration.config.ts` selects only `tests/integration/`; there are no
  API mock routes. The same-origin browser uses the real provider/guards/client.

Real prerequisites: existing Node/npm dependencies and Chromium/OS libraries, Python 3,
Go matching `backend/go.mod`, psql, Goose 3.29.0 and lsof on PATH. QA does not install tools,
start PostgreSQL, create a database or role, or borrow a developer database. CI explicitly
provisions these prerequisites. Export `IDENTITY_TEST_DATABASE_URL` privately (never in
logs/argv), naming **exactly** operator-provisioned `golang_core_test`, a numeric loopback
host and an explicit login. Set `ADMIN_INTEGRATION_DB_USER` to that operator-approved login.
URL query permits only unique `sslmode` (disable/require/verify-ca/verify-full) and positive
`connect_timeout`; no service/multi-host/options/fallback/search_path overrides. Password
comes from the URL or `PGPASSWORD`. No inherited service or password files are used.
`ADMIN_INTEGRATION_API_PORT=4181` and `ADMIN_INTEGRATION_WEB_PORT=4180` default to distinct,
unused unprivileged ports on `127.0.0.1`; both must differ from the database port.

Before writes, preflight compares configured and actual database, current_user,
session_user, server/client numeric addresses and server port, rejects recovery/read-only
connections and requires schema CREATE privilege. It sanitizes inherited database, Goose,
app, session, proxy and Go configuration. A generated schema has no public fallback;
ownership/search_path, migration versions/tables, owned PID/listeners and run account
readback are checked. Only a run-owned custom role gets categories.read/manage mappings.
Expiry changes only that run account's sessions, preserving created_at < expires_at.

The runner stops/waits its owned process groups before dropping only its verified owned
schema, on normal exit and SIGINT/SIGTERM. Cleanup failure returns nonzero and needs manual
inspection of the owned run resources; never kill unrelated processes. Missing/unsafe
prerequisites return **Blocked exit 2**, not skip/pass. Runtime failures also return nonzero.
Real browser output includes pass/fail/skip counts; real traces/screenshots/video are disabled
so cookies/credentials do not enter artifacts. Fixture failure artifacts retain A01 policy.
Serialize fixture, real integration and configured Backend database tests: one heavy job at
a time on a host. CI uses one ordered job and a disposable PostgreSQL 18 service; other CI
runners have separate resources.

Final QA records all six Admin gates (the five fast gates plus fixture smoke), Backend
`cd backend && go test -race -count=1 -v ./...` with a provisioned test DB, and the separate
real command with exit status, pass/fail/skip counts and cleanup outcome. Fast Backend
regressions leave `IDENTITY_TEST_DATABASE_URL` unset and explicitly report database skips.
C1-C6 unit evidence is `authorization.test.tsx`, `session.test.tsx`, `token.test.tsx` and
transport tests; fixture evidence adds A01 and guest/denied/grant/revoke. C7 requires the
actual real suite; C8 requires all gate results, configured Backend regressions and this
prerequisite/cleanup evidence. Build/fixture success or skipped DB tests never satisfy C7.

## A03.2 Users

`/users` and `/users/:id` require `users.read`; `/users/new` requires `users.manage`.
The Users menu is permission filtered. Helpers under `src/features/users/api.ts` consume
[User administration](../docs/user-administration.md) and [RBAC](../docs/rbac.md).
Every protected request carries its permission context. PATCH checks each supplied field;
role replacement sends the entire assignment UUID set, including assignments absent from
the picker. The DTO `management_protected` controls protected writes, independently of
assignment-read authority. Self email/password/status/role changes remain forbidden.

A previously authorized same-user/same-route permission subtree remains mounted hidden/inert
during revalidation. Users loaders pause and dialogs unmount while authority is unverified;
mutation guards and transport refuse new dispatch. Verified restoration retains failed
drafts without mutation replay; denial, navigation or session/identity changes discard them.
Self-revoke requires actual HTTP 204 (`expectedStatus`); the captured identity generation
clears local authority synchronously and fences obsolete snapshots and late old revocations.
Passwords and credentials remain in memory, never browser storage or evidence artifacts.

The real harness runs `permission-sync` only after migrations
and verified run-schema preflight, before API/writers, then inserts admin/editor/viewer as
fixture system roles by SQL (same bundles as backend `rbactest`; not product roles). It preserves the original category
actor/custom role with zero initial grants and uses separate run-owned admin, developer and
sole-admin actors. It never provisions a database/role/server installation or bootstraps dev/prod.
Real Chromium artifacts stay disabled; cleanup stops owned processes before schema removal.
Fast tests stub all Python harness side effects. Final QA must run the fixture and real suites
sequentially with Backend database regressions and retain sanitized counts/cleanup evidence.
Acceptance criteria and cleanup: mục [A02.3](#a023-live-permission-authority) ở trên; tier test ở [docs/testing.md](../docs/testing.md).

## Tự sinh slug

Form tạo Content, Tag, Category tự sinh Slug từ Title/Name (`src/lib/slug.ts`): chữ thường, bỏ dấu tiếng Việt, `đ` thành `d`, ký tự lạ thành `-`, tối đa 255. Sửa tay Slug thì không bị ghi đè; xóa sạch thì tự theo lại. Form sửa không tự đổi Slug.
