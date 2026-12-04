# Phase A — React Admin Foundation & Integration

- Project: `golang-core`
- Updated: 2026-11-25
- Revision: 4 — A03.1 human-confirmed accepted; A03.2 implementation hand-off
- Status: A01–A02 Completed; A03 in progress; A03.1 human-confirmed accepted; A03.2 implementation awaiting QA; A03.3 not started
- Baseline: P00–P09 completed; A00 source audit at `master` commit `34ee384`.
- Target location: `docs/ADMIN-ROADMAP.md`

## 1. Mục tiêu và phạm vi

Hoàn thiện React Admin dùng chung cho CMS và có thể tái sử dụng cho CRM/E-commerce. Tích hợp nghiệp vụ P00–P09 trước khi tiếp tục P10. Không triển khai Website, không mở rộng nghiệp vụ ngoài các capability gap được phê duyệt.

## 2. Hiện trạng sau A00

A00 là read-only source audit, chưa chạy app, database hoặc test. Kết quả không phải xác nhận runtime.

| Thành phần | Hiện trạng | Hướng xử lý |
|---|---|---|
| Lumi shell, layout, theme, routing | Đã có | REUSE |
| React 19, TypeScript, Router 7, Vite 6, Tailwind 4 | Đã có | REUSE, không nâng cấp tùy tiện |
| Fetch client | JSON, envelope, abort, 204, Retry-After | ADAPT: CSRF, multipart, binary |
| AuthProvider, RequireAuth, login/me/logout | Đã có | REUSE và kiểm chứng |
| AG Grid, Pagination, Form controls, Toast | Đã có | ADAPT theo nhu cầu |
| Tiptap | HTML string | ADAPT, lazy load |
| FileUpload | Chọn file, chưa tích hợp API | ADAPT |
| Feature routes/menu | Chưa có trang nghiệp vụ | ADD |
| User directory API | Chưa có list/search/detail/create | ADD nếu D1 được duyệt |
| Effective permissions | /auth/me chưa trả quyền hiệu lực | ADD nếu D2 được duyệt |
| Admin tests/CI | Chưa có suite | ADD nếu D3 được duyệt |
| Public Content API | Đã có list và detail theo slug | Ghi nhận cho P13, ngoài Phase A |

## 3. Quyết định kiến trúc đề xuất

- D1: User Management tối thiểu đầy đủ trong A03; tái sử dụng Identity/RBAC và role assignment. Bổ sung list/search/pagination/detail/create/update, trạng thái tài khoản nếu schema phù hợp. Chốt chính sách cấp mật khẩu, thu hồi session, chống privilege escalation và bảo vệ quản trị viên cuối cùng. Không public registration, OAuth, MFA, email reset hoặc hard delete.
- D2: Effective permissions trong A02. Chọn mở rộng backward-compatible `GET /api/v1/auth/me`: giữ `user`, `csrf_token`, thêm `permissions: string[]` không trùng, thứ tự ổn định. Inject interface đọc quyền tại HTTP boundary/composition root, tránh dependency vòng Identity/RBAC. Endpoint riêng chỉ là fallback nếu có bằng chứng kiến trúc và được duyệt. Frontend guard chỉ phục vụ UX; Backend luôn thực thi authorization. Refresh quyền khi cần và xử lý 403.
- D3: Testing foundation tối thiểu: đánh giá Vitest, React Testing Library, Playwright headless và Admin CI. Không mặc định AI điều khiển browser. Manual QA cho thẩm mỹ và responsive. Cập nhật TEST_POLICY theo phạm vi được duyệt.

D1–D3 được Supervisor ghi nhận là đã chốt hướng; bản cập nhật này vẫn chờ User phê duyệt phạm vi triển khai và từng Spec.

## 4. Engineering principles

- Go + Gin API-only, PostgreSQL; Admin và Website độc lập.
- Giữ cấu trúc `admin/src/features/`, `src/layout`, `src/components/ui`, design tokens và identity hiện có. Không đổi tên thư mục chỉ để đồng nhất Backend.
- Native Fetch, same-origin `/api/v1`, session HttpOnly cookie, CSRF token trong memory. Production proxy và `APP_ORIGIN` phải phù hợp origin trình duyệt.
- Giữ Lumi, Tiptap, AG Grid; không thêm Redux/Zustand/TanStack Query hay generic CRUD engine khi chưa có nhu cầu chứng minh.
- Shared component/hook chỉ trích xuất khi có nhu cầu thực tế; không xây framework riêng.
- Không tự retry mutation không idempotent; xử lý 401/403/409/429/5xx, field errors, loading/empty/error states.
- Minimal changes, reuse existing code; không sửa Backend chỉ để chiều theo UI.

## 5. Roadmap và acceptance criteria

### A00 — Frontend Gap Audit [Completed]

Khảo sát inventory, API coverage, gap và dependency. Báo cáo ngày 24/11/2026. Chưa xác minh runtime.

### A01 — Admin Foundation Hardening & Testing [Completed]

#### A01.1 — Admin Foundation Hardening & Testing [Completed]

Accepted QA merge: `ab6f5ec1`; static/build/unit and Chromium fixture gates accepted.

Gộp cleanup và testing foundation thành một card. Giữ Lumi, shell, login route và Home; chỉ dọn demo surface gây nhiễu sau khi kiểm tra imports. Không viết lại layout, auth hoặc API client.

- Chọn phiên bản Vitest, jsdom, React Testing Library, @testing-library/dom và Playwright tương thích lockfile; chỉ thêm devDependencies cần thiết.
- Unit/component tests cho session guard, `/auth/me` success/401/network error và ít nhất một tương tác component.
- Playwright Chromium headless smoke: guest → login → protected route, dùng API fixture có kiểm soát; không coi fixture là bằng chứng Go API integration.
- Build, lint, format check, typecheck và test scripts có exit status rõ ràng; Admin CI và TEST_POLICY cập nhật theo source thực tế.
- CI path filters phù hợp, không bỏ sót thay đổi Backend ảnh hưởng contract; không multi-browser hoặc visual snapshot suite.

### A02 — API Client, Authentication & Effective Permissions [Completed]

#### A02.1 — API Client Hardening [Completed]

Accepted QA merge: `dbff92eb`; transport/unit/static/build regression gates accepted.

- Native Fetch, same-origin cookie, CSRF token hiện hành cho mutation; giữ error/status/request_id/field details/204/abort và Retry-After semantics.
- Multipart một part `file`, không tự đặt Content-Type JSON; binary response không qua JSON success parser; lỗi HTTP vẫn theo contract chung.
- Unit tests cho 401/403/409, network error, abort, multipart, binary và 204. Không lưu token vào persistent browser storage.
- Thống nhất cơ chế refresh với A02.3; không tạo hai refresh manager độc lập.

#### A02.2 — Effective Permissions API [Completed]

Accepted QA merge: `0d2af41a`; configured PostgreSQL/effective-permission and Backend gates accepted.

- `GET /api/v1/auth/me` giữ envelope, `user`, `csrf_token`; thêm `permissions: string[]`, không trùng, thứ tự ổn định; user không có quyền nhận `[]`.
- Dùng cùng RBAC authorization semantics hiện có, gồm role `developer`; kiểm thử tính tương đương giữa snapshot và authorization thực tế trên permission catalog. Backend vẫn kiểm tra live trên từng request.
- Role hoặc mapping thay đổi phải phản ánh ở `/me` kế tiếp; session không hợp lệ giữ 401; repository error không biến thành empty permissions giả.
- Go unit/HTTP/PostgreSQL integration tests, cập nhật API docs; không thêm cache, migration hoặc permission mới nếu không cần.

#### A02.3 — Admin Authorization & Authentication Integration [Completed]

Accepted QA merge: `bc50bfb0`; configured PostgreSQL race, Chromium fixture, real same-origin integration and regression gates accepted.

Gộp Authentication & Integration QA vào card này.

- Giữ RequireAuth; permission hooks, route/menu/action guards dùng snapshot từ `/me`; route forbidden không render nội dung bảo vệ, request trực tiếp vẫn bị Backend từ chối.
- Refresh sau login, reload, explicit refresh và permission-related 403. Single-flight bằng Promise hiện hành; tránh recursive refresh, infinite retry và request storm. Phân biệt CSRF failure với permission failure; không tự retry mutation sau refresh.
- 401 hợp lệ đưa session về trạng thái chưa đăng nhập; network/5xx không được hiểu là logout hoặc thiếu quyền. Stale response không được phục hồi session sau logout hoặc ghi đè session mới.
- Component/headless tests cho guest, authorized, forbidden, permission change/refresh; kiểm tra concurrent refresh và stale response.
- Real integration gate: login, reload, logout, session expiry, CSRF/Origin, permission change với Go API cùng origin và test database riêng. Fixture-only không thay thế real integration; thiếu prerequisite báo Blocked.
- Không lưu token/permission như authority trong persistent storage; không để lại placeholder route/action sản phẩm; build/lint/CI và Backend contract tests đạt.

A01–A02 gồm bốn card đề xuất chính thức sau A00 Review. A01.1 trước A02.1/A02.2 (có thể song song); A02.3 tích hợp cả hai. Chỉ mở A03 sau khi nghiệm thu A02.3.

### A03 — User & RBAC Management [In progress]

Dependency: A01–A02 accepted and merged. Approved delivery: three cards, two waves.

- **A03.1 — User Administration API & Security (Wave 1):** Backend list/detail/create/PATCH/password/revoke, session fencing, shared last-admin and developer protection, permission catalog parity and approved documentation. Human-confirmed accepted in this run (Lead prerequisite hold cleared). No Admin screens delivered by this card.
- **A03.2 — User Management Admin (Wave 2, accepted):** User list/detail/create/edit/status/credential/session controls against the accepted A03.1 contract; accepted master merge `a51c5c4`.
- **A03.3 — Role & Permission Management Admin (Wave 2, accepted and merged):** Role CRUD and permission assignment; preserve Backend business restrictions. Accepted merged baseline `59d742e7afffc181a7ad865e6c0b8d50269f0804` includes A03.2 and A03.3. A03.2 owns User Role Assignment in this run.
- **A03 integration — Shared Roles & Permissions Registration (awaiting cycle3 QA):** Preserve inherited production route/menu registration once after Users; add focused production registry/guard regression and fixture assertions. Combined Users/Roles acceptance is pending on one authorized pinned QA commit.

Wave 2 starts only after A03.1 QA acceptance and merge. This is not full A03 completion.

Five approved business decisions (2026-11-25), with the locked security clarifications:

1. Separate `users.read`, `users.manage` and `users.credentials.manage` from `users.roles.*`. Admin receives all three, editor/viewer none; custom roles may receive only `users.read` among the new permissions. Developer retains all-catalog semantics without bypassing business restrictions.
2. Administrators supply initial passwords and deliver them outside the system. Reuse normalized email, Argon2, minimum 15 Unicode characters / maximum 128 UTF-8 bytes. New users are active with no roles. No email delivery, reset, hard delete or forced first-login change.
3. Administration forbids changing one's own email/password/status/roles. Explicit self-revoke is permitted with credentials permission on an unprotected account and revokes the current session too. Search is literal email substring or exact full UUID, with active filter, strict pagination and stable created_at/id descending order.
4. Actual email/password changes, deactivation and explicit revoke atomically revoke all sessions. Reactivation preserves credentials/roles and requires fresh login. Internal auth_generation fences stale verified logins, including revoke and deactivate/reactivate ABA. Unchanged normalized email does not revoke.
5. Preserve the last active system admin across status and assignment writers with one common transaction lock protocol. Developer never substitutes for admin. Developer accounts and roles (case-insensitive, including legacy non-system rows) cannot be managed or assigned/removed through the API, including no-op requests and developer actors. Actor/session/live permission and target protection checks run inside the locked transaction.

The six-field administration DTO includes Backend-computed `management_protected`; it reveals no role IDs/names, credentials, sessions or permissions and does not imply `users.roles.read`. Backend rechecks protection for every write. Login/me user representation remains unchanged. No automatic bootstrap; deployment bootstrap/seed is explicit maintenance with management writers quiesced.

A03.1 acceptance was human-confirmed in this run; A03.2 and A03.3 acceptance/merges are recorded above. Full A03 remains In progress until cycle3 QA accepts the combined production build, including headless route/menu observations, configured PostgreSQL and real integration evidence. Fixture authorship and fast gates do not establish combined acceptance. A04 remains unopened.

### A04 — Taxonomy Management

Dependency: A01/A02; ưu tiên sau A03 để tái sử dụng CRUD patterns.

- Category CRUD, tree và parent/child.
- Tag CRUD, pagination theo API hiện có.
- Category Picker và Tag Picker cho Content.
- Validation, permission, slug/cycle/conflict handling.

Acceptance: quản lý Taxonomy với Backend thật; không tải dữ liệu không giới hạn ngoài contract tree hiện có. Không tự mở rộng search/sort API.

### A05 — Media Management

Dependency: A01/A02; có thể song song A04 sau A03.

- Media Library grid/list, pagination, filter folder/kind/status.
- Virtual folders, upload, preview, metadata, thumbnails/variants.
- Upload một multipart part `file`, tối đa 16 MiB theo audit. Nếu cần progress, đánh giá XHR adapter riêng.
- Public/private, processing/ready/failed, publish/unpublish, delete/restore.
- Media Picker dùng chung, reference conflicts và security/performance tests.

Acceptance: Media Library hoạt động với P09 thật; chỉ polling media đang xử lý và dừng ở trạng thái cuối; không tự chuyển private thành public; xử lý 409; restore theo policy 30 ngày nếu bytes còn, trở về private. Không tải toàn bộ library hay ảnh gốc không cần thiết.

### A06 — Content Management

Dependency: A04 và Media Picker A05.

- Content list/filter/sort/pagination theo API hiện có.
- Create/edit draft, validation và unsaved changes.
- Tiptap lazy-loaded, tương thích HTML contract; kiểm soát XSS khi hiển thị.
- Category/Tag Picker và Media Picker; đồng bộ references theo contract.
- Bảo toàn `media://<uuid>` khi lưu; không thay bằng URL vật lý.
- Xử lý lỗi từng bước khi lưu Content và các liên kết qua API riêng; không báo thành công toàn bộ nếu chỉ lưu một phần.

Acceptance: tạo/sửa nội dung với Backend thật, round-trip không làm mất dữ liệu, references đúng. Chưa làm Dynamic Schema, SEO, Page Builder hoặc Revision History.

### A07 — Content Lifecycle & Final Integration

Dependency: A03–A06, P08/P09.

- Publish, schedule, cancel-schedule, unpublish, archive, restore và delete theo contract thực tế.
- Scheduled publishing dùng RFC 3339 có timezone.
- Permission guards, conflict handling, dashboard tối thiểu (không tạo số liệu giả).
- E2E critical flows và manual QA cuối Phase A.

Acceptance: publish/schedule chỉ thành công khi Media hợp lệ; private/not-ready trả 409; scheduled worker giữ scheduled và backoff khi đến giờ nhưng Media không hợp lệ; public→private bị chặn nếu Content published còn dùng. UI phản ánh trạng thái Backend, không tự thay đổi visibility. Session expiry không làm mất dữ liệu chưa lưu một cách không cần thiết.

## 6. Dependency và thứ tự

```mermaid
flowchart TD
  A00[A00 Audit] --> A01[A01 Foundation and Testing]
  A01 --> C1[A02.1 API Client]
  A01 --> C2[A02.2 Effective Permissions]
  C1 --> A02[A02.3 Authorization and Integration]
  C2 --> A02
  A02 --> A03[A03 User and RBAC]
  A03 --> A04[A04 Taxonomy]
  A03 --> A05[A05 Media]
  A04 --> A06[A06 Content]
  A05 --> A06
  A06 --> A07[A07 Lifecycle and Integration]
  A07 --> P10[P10 CMS Core]
```

A03 trước A04/A05 là ưu tiên triển khai, không phải hard dependency nghiệp vụ. Chỉ chạy song song khi shared contracts ổn định và không xung đột file.

## 7. QA, bảo mật và hiệu năng

| Hạng mục | Chính sách |
|---|---|
| Static checks | Lint, format check, typecheck, build |
| Unit/component | API client, validation, auth/permission guards, form |
| Integration | Backend thật, database test riêng, fixtures có kiểm soát |
| E2E | Headless script cho login, RBAC, media, content, lifecycle |
| Manual QA | Responsive, accessibility cơ bản, giao diện và UX |
| Security | CSRF/Origin, IDOR, XSS, permission escalation, private media, session revocation |
| Performance | Server pagination, lazy Tiptap, thumbnail, polling có giới hạn |

Phân tầng thực thi: Developer chạy fast checks và test liên quan; QA Lead chạy full frontend suite và headless/integration theo Spec; CI chạy gate đã khai báo với path filters phù hợp. Không bắt buộc browser suite cho mọi thay đổi nhỏ. Chỉ Chromium headless ban đầu; không AI Browser Automation.

Real integration: xác minh database đích trước migration/seed/cleanup; chỉ dùng test database/schema riêng và test account, port riêng; cleanup process và test data thuộc run. Không chạm dev/prod. Thiếu prerequisite báo Blocked; không đánh dấu PASS bằng fixture-only.

Không dùng production DB để test. Không coi build thành công là bằng chứng E2E. Không mặc định AI điều khiển chuột/bàn phím; chạy test script và đọc log. Không thêm Redis, queue riêng hoặc search engine trong Phase A.

## 8. Chính sách thay đổi Backend

| Phát hiện | Xử lý |
|---|---|
| Frontend implementation gap | Sửa Frontend |
| Backend bug | Xác minh, đề xuất task riêng |
| Backend capability gap | Phân tích và xin duyệt API/schema tối thiểu |
| UI không thuận tiện | Ưu tiên adapter Frontend |
| Security gap | Dừng chức năng liên quan, xử lý Backend |
| Optional enhancement | Đưa vào roadmap, không tự mở rộng scope |

## 9. Phase A acceptance checklist

- [ ] Lumi shell và routes ổn định; không demo data trong production flows.
- [ ] Build, lint, typecheck và test suite đạt.
- [ ] Login/logout/reload/expiry và CSRF với Backend thật.
- [ ] Effective permissions, menu/route/action guard và Backend authorization.
- [ ] User/Role/Permission Management theo scope duyệt.
- [ ] Taxonomy CRUD và pickers.
- [ ] Media Library, picker, upload, visibility, references và lifecycle.
- [ ] Content CRUD, editor, taxonomy/media integration.
- [ ] Publish/schedule/cancel/unpublish/archive/restore và conflict handling.
- [ ] Loading/empty/error/conflict states, unsaved changes.
- [ ] Critical E2E, manual QA và security regression đạt.
- [ ] Tài liệu Admin/API/test policy cập nhật; không còn blocker chưa được xử lý.

## 10. Quy trình Direct Agent + PSS

1. A00 và A00 Review đã hoàn thành ở mức source audit.
2. User duyệt kế hoạch / phạm vi card; agent chuẩn bị spec tối thiểu (goal, scope, acceptance, dependency, quyết định còn mở) trong chat hoặc card theo yêu cầu.
3. Chỉ tạo hoặc cập nhật card Backlog khi được yêu cầu tường minh.
4. Triển khai bằng Direct Agent trên Paseo theo PSS: đọc `AGENTS.md`, `docs/TEST_POLICY.md` và docs/module liên quan trước khi đổi code.
5. Triển khai A01 → A02; nghiệm thu đợt foundation trước A03.
6. A03 → A04/A05 → A06 → A07; lập phạm vi từng phase theo kết quả thực tế, không tạo toàn bộ card trước.
7. Nghiệm thu Phase A rồi tiếp tục P10.

Không tự commit/push, sửa source, cài dependency hoặc chạy heavy QA trong bước lập kế hoạch trừ khi được duyệt. Security/lifecycle và heavy gates theo [Test Policy](TEST_POLICY.md). SLP Orchestrator không còn dùng.

## 11. Liên kết CMS roadmap

`docs/CMS-ROADMAP.md` cần ghi Phase A là dependency trước P10. Giữ nguyên mã P10–P19; từ P10 mỗi module có Backend + Admin UI tương ứng khi cần. P12 đối chiếu slug hiện có; P13 thực hiện gap/delta audit và Public API Hardening & Extension: `GET /api/v1/public/contents` và `GET /api/v1/public/contents/:slug` đã tồn tại, response 5 field, list có page/per_page. Taxonomy filter, sort và ETag chưa thấy trong public handler theo audit; xác minh lại khi tới P13, không viết lại endpoint hiện có. Website mẫu tối giản sau P15; CRM/E-commerce và các CMS extensions tiếp tục hoãn.

## 12. Theo dõi trạng thái

| Phase | Status |
|---|---|
| P00–P09 | Completed (theo User) |
| A00 | Completed — source audit only |
| A01–A02 | Completed — merges `ab6f5ec1`, `dbff92eb`, `0d2af41a`, `bc50bfb0`; unit/static/build, configured PostgreSQL race, Chromium fixture and real integration QA gates accepted |
| A03 | In progress — A03.1 human-confirmed accepted; A03.2 accepted master `a51c5c4`; A03.3 accepted merged baseline `59d742e`; shared registration integration awaiting cycle3 QA |
| A04–A07 | Proposed — unchanged |
| P10–P19 | Planned after Phase A |
| P20+, CRM, E-commerce | Deferred |

**Next action:** Cycle3 QA verifies the combined Users/Roles production build on one explicitly authorized pinned commit. Rerun the five Admin fast gates, fixture Chromium, both existing real integration phases and related configured Backend regressions sequentially per TEST_POLICY, with zero required skips. Record separate `a03-integration-shared-roles-permissions-cb40aa.C1`/`.C2`/`.C3`/`.C4` scorecard rows, actual route/menu and live grant/revoke observations, and verified owned resource cleanup. Missing observations, prerequisites (including approved `ADMIN_INTEGRATION_DB_USER`, actual DB/account/loopback identity and CREATE preflight), or Git authorization block dependent QA actions. This integration card remains pending; no whole-A03 completion or A04 start. Developer changes remain uncommitted and heavy gates unexecuted.

## 13. Revision history

- Rev 1 — 2026-11-24: Roadmap sau A00, sáu card dự kiến A01–A02.
- Rev 2 — 2026-11-24: Đối chiếu A00 Review tại commit `34ee384646c42e1f165c68ae112305d3b5792cef`; gộp còn bốn card, bổ sung refresh safety, RBAC parity, test isolation, A03 decisions và P13 delta audit. Không thay đổi phạm vi tổng thể A01–A07.


- Rev 3 — 2026-11-25: Record accepted A01–A02 merges and QA gates, approved three-card/two-wave A03 delivery and five decisions; document A03.1 Backend implementation awaiting QA. Preserve A04–A07 and unrelated decisions; no claim of screens or full A03 completion.

## Historical A03.2 implementation hand-off (2026-11-25)

The following records the earlier pre-acceptance hand-off only. Its pending/no-sibling statements
are historical, not current integration evidence; current accepted merges and cycle3 status are above.

Users list/new/detail, independent credential/status/assignment actions and Users-only route/menu
registration are implemented in the pipeline worktree, awaiting final QA. Colocated RTL,
`admin/tests/users.spec.ts` fixture and `admin/tests/integration/users.spec.ts` real scenarios
are authored. Browser/database execution is final-QA work; authorship is not acceptance evidence.
See [Users QA hand-off](a03-2-qa-handoff.md) for C1–C6, commands and cleanup obligations.
No commit is authorized yet, so no criterion is pinned or declared complete. A03.3 has not
started: no Roles screen/import/registration is included. When a sibling actually exists,
confirm its registration exports and append once on the actual merged QA build. Full A03
completion requires all three cards and verified final merge. A04 remains unopened.
