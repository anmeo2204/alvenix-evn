# golang-core — CMS Roadmap P10+

> Ngày lập: 2026-11-24 | Trạng thái: Đề xuất, chưa phê duyệt triển khai.

## 1. Mục tiêu và phạm vi

Hoàn thiện Headless CMS dùng chung cho nhiều dự án trước khi mở rộng CRM hoặc E-commerce. Ưu tiên tái sử dụng foundation, hiệu năng, bảo mật, khả năng bảo trì và chi phí vận hành hợp lý.

- Backend: Go + Gin, API-only; PostgreSQL + pgx.
- Frontend: React Admin và React Website độc lập.
- Kiến trúc: Modular Monolith, API-first; không render giao diện bằng Go.
- Chưa bổ sung Microservices, Redis, Elasticsearch hoặc message broker chuyên dụng nếu chưa có nhu cầu đo được.
- Tài liệu này dùng để đối chiếu roadmap; không phải Spec triển khai, không tạo card hoặc thay đổi code.

## 2. Baseline P00–P09

P00–P09 đã hoàn thành theo xác nhận của chủ dự án. Các foundation đã biết:

| Thành phần | Khả năng hiện có |
|---|---|
| Platform | Config, structured logging, graceful shutdown, health/readiness, HTTP response contract |
| Database | PostgreSQL, pgx, Goose migrations |
| Identity / RBAC | Session authentication, CSRF, phân quyền |
| Content | CRUD và quản lý nội dung |
| P07 Taxonomy | Phân loại nội dung; tái sử dụng thay vì xây lại |
| P08 Content Lifecycle | Publish, scheduled publishing, lifecycle |
| P09 Media Management | Local-first/S3-ready, private mặc định, public explicit, async image processing, virtual folders, references, lifecycle/recovery |

P09 sử dụng `media://<uuid>` cho embedded references; publish/schedule kiểm tra Media public/ready; worker giữ scheduled và backoff khi chưa hợp lệ; public → private bị chặn nếu còn Content published sử dụng. Public delivery kiểm tra public/ready/not deleted; private delivery yêu cầu authentication.

**Giới hạn đánh giá:** Chưa audit trực tiếp repository mới nhất. Các khoảng trống và số thứ tự P10+ là đề xuất, cần đối chiếu code, schema, API và tests trước khi chốt Spec. Không mặc định mọi chức năng dưới đây đều chưa tồn tại.

## 3. Roadmap CMS Core — Bắt buộc

| Phase | Module | Phạm vi đề xuất | Dependency chính | Trạng thái |
|---|---|---|---|---|
| P10 | System & Site Settings | Site configuration, timezone, locale, SEO defaults, validation; phân biệt public/private settings | Platform, RBAC | Proposed |
| P11 | Content Schema & Custom Fields | Content types, field definitions, validation, schema versioning | Content, Taxonomy, Media | Proposed |
| P12 | Slug, Routing & Redirect | Public URL, unique slug, reserved paths, redirect khi đổi URL | Content, P11 nếu routing theo type | Proposed |
| P13 | Public Content Delivery API | Published-only reads, taxonomy filters, pagination, visibility, ETag | P08, P09, P12; P11 nếu dùng custom fields | Proposed |
| P14 | SEO & Sitemap | Meta title, description, canonical, Open Graph, robots policy, sitemap data | P10, P12, P13 | Proposed |
| P15 | Navigation & Menu Management | Menu tree, ordering, internal/external links, public menu API | P12, P13 | Proposed |

### Giới hạn thiết kế P11

- Giữ các field lõi ở relational columns; dùng JSONB cho custom fields có kiểm soát.
- Hỗ trợ text, number, boolean, date, rich text, media reference và taxonomy reference.
- Có validation và chính sách tương thích khi thay đổi schema; tránh làm mất dữ liệu hiện hữu.
- Chưa xây Dynamic CMS Engine tổng quát, EAV phức tạp, arbitrary nested relations hoặc tự động sinh toàn bộ React UI.

### Dependency và thứ tự

```mermaid
graph TD
  F[P00-P09 Foundation] --> S[P10 Settings]
  F --> C[P11 Content Schema]
  C --> R[P12 Routing]
  R --> D[P13 Public Delivery]
  F --> D
  S --> E[P14 SEO]
  D --> E
  D --> N[P15 Navigation]
  E --> G[CMS Core Acceptance]
  N --> G
```

Thứ tự ưu tiên: P10 → P11 → P12 → P13 → P14 → P15. Không phải mọi dependency đều bắt buộc tuần tự. P14 và P15 có thể song song khi public URL contract ổn định. P12 có thể đi trước P11 nếu chỉ dùng schema cố định.

## 4. Production-ready — Nên có

| Phase | Module | Phạm vi đề xuất | Dependency chính | Trạng thái |
|---|---|---|---|---|
| P16 | Content Revisions & Restore | Version history, diff, restore, concurrency protection | Content, P08, P11, P09 | Proposed |
| P17 | Audit Log | Actor, action, resource, outcome, request ID, retention | Identity, RBAC, logging | Proposed |
| P18 | Search & Filtering | PostgreSQL Full Text Search, GIN index, ranking, public visibility | Content, P11, P13 | Proposed |
| P19 | Cache & Event Infrastructure | HTTP cache, invalidation, transactional outbox, webhook foundation | P08, P09, P13, worker foundation | Proposed |

- Audit tối thiểu cho thao tác nhạy cảm nên bắt đầu từ P10; P17 chuẩn hóa thành module riêng. Không ghi password, session token hoặc secret vào audit.
- Nếu có nhiều biên tập viên hoặc nội dung quan trọng, cân nhắc đưa P16 lên trước P13. Restore phải tuân thủ lifecycle và Media validation hiện có.
- P19 chỉ bổ sung outbox/webhook khi có use case; không mặc định cần Redis hoặc broker.
- Localization là module nên có nếu website cần đa ngôn ngữ, nhưng mặc định hoãn sang P20.

## 5. CMS mở rộng — Theo nhu cầu

| Phase | Module | Điều kiện triển khai |
|---|---|---|
| P20 | Localization / i18n | Website đa ngôn ngữ; cần locale-aware URL và translation relations |
| P21 | Page Builder / Dynamic Blocks | Quản lý trang theo block/section |
| P22 | Forms & Submissions | Biểu mẫu động, thu thập lead |
| P23 | Editorial Workflow | Nhiều cấp duyệt nội dung |
| P24+ | Multi-site, Notifications, Integrations | Có yêu cầu nghiệp vụ cụ thể |
| Chưa đánh số | Comments / Moderation, Analytics, Plugin System | Chỉ khi có nhu cầu thực tế |

Không triển khai Multi-tenant hoặc Plugin System sớm: ảnh hưởng lớn đến authorization, database isolation, migration và độ phức tạp toàn hệ thống. CRM/E-commerce chỉ được lập roadmap riêng sau khi CMS Core đạt tiêu chí nghiệm thu và các yêu cầu production thiết yếu được xử lý.

## 6. Nguyên tắc kiến trúc và phi chức năng

| Hạng mục | Quyết định đề xuất |
|---|---|
| Module boundaries | Gọi service/interface công khai của module khác; không tự ý sửa bảng thuộc module khác; xác định transaction ownership |
| Database | PostgreSQL + pgx; index theo query thực tế; dùng EXPLAIN ANALYZE khi cần; tránh N+1 |
| Authorization | Tái sử dụng RBAC hiện có, không tạo hệ thống quyền thứ hai |
| Public API | Tách khỏi Admin API; policy tập trung cho published status, published_at, soft delete và Media visibility |
| Routing | DB unique constraint; đổi URL và tạo redirect trong transaction; ngăn redirect loop/open redirect |
| Custom fields | JSONB có validation; expression index chỉ cho field cần filter/sort |
| Cache | HTTP Cache-Control/ETag trước; kiểm tra visibility trước khi trả 304; invalidation theo lifecycle |
| Search | PostgreSQL FTS trước; đánh giá chất lượng tìm kiếm tiếng Việt trước khi chọn engine ngoài |
| Background jobs | Tái sử dụng pattern PostgreSQL worker P08/P09 nếu phù hợp; retry/backoff, idempotency và recovery |
| Storage | Giữ Local-first/S3-ready abstraction P09 |
| Observability | Structured logging, metrics, worker failures, readiness |
| Frontend | React Admin triển khai theo từng module; Website dùng Public API; SEO rendering do frontend đảm nhiệm |

### Rủi ro cần kiểm soát

1. **Schema evolution:** custom fields không được phá dữ liệu cũ; migration/backfill có kế hoạch.
2. **Public visibility:** không rò rỉ draft, scheduled, deleted, private Media hoặc dữ liệu quản trị.
3. **Cache consistency:** publish/unpublish/đổi slug hoặc Media visibility phải cập nhật cache; TTL phù hợp với mốc lifecycle; không cache public dữ liệu private.
4. **Cross-module coupling:** tránh circular dependencies, duplicate business rules và transaction không nhất quán.
5. **Security:** kiểm thử IDOR, CSRF, XSS/rich text, redirect validation, permission escalation, Media leakage; webhook sau này cần kiểm soát SSRF.
6. **Operations:** kiểm tra backup/restore PostgreSQL và Media, migration, recovery worker, rate limiting và monitoring trước production.

## 7. CMS Core Acceptance Checklist

Checklist mục tiêu, chưa phải kết quả QA.

- [ ] Admin tạo, chỉnh sửa, phân loại và xuất bản nội dung.
- [ ] Quản lý Content Type và custom fields với validation.
- [ ] Website lấy nội dung công khai qua API riêng.
- [ ] Draft, scheduled, deleted và private Media không bị lộ.
- [ ] Slug và redirect nhất quán khi đổi URL.
- [ ] SEO metadata và sitemap phản ánh đúng nội dung published.
- [ ] Admin quản lý menu và cấu hình website.
- [ ] RBAC áp dụng xuyên suốt các module.
- [ ] Migration, integration test và smoke test đạt.
- [ ] Nghiệm thu end-to-end React Admin và Website.

Trước khi vận hành production, kiểm tra thêm backup/restore, observability, bảo mật và các yêu cầu Revision/Audit phù hợp với nghiệp vụ.

## 8. Bước tiếp theo — CMS Gap Audit

Trước khi tạo Spec P10:

- [ ] Đối chiếu repository hiện tại với toàn bộ roadmap.
- [ ] Kiểm tra Settings, Content Schema, Routing, Public API, SEO, Navigation, Revision và Audit đã có thành phần nào.
- [ ] Kiểm tra schema, migrations, routes, service interfaces, RBAC và tests.
- [ ] Xác định foundation có thể tái sử dụng; loại bỏ phạm vi trùng lặp.
- [ ] Xác nhận dependency và thứ tự P10+; cập nhật roadmap nếu phát hiện khác biệt.
- [ ] Chốt phạm vi P10 với chủ dự án trước khi tạo Spec/card.

## 9. Theo dõi quyết định

| Ngày | Quyết định / thay đổi | Trạng thái |
|---|---|---|
| 2026-11-24 | P00–P09 hoàn thành theo xác nhận chủ dự án | Confirmed |
| 2026-11-24 | Đề xuất P10–P15 CMS Core, P16–P19 Production-ready, P20+ mở rộng | Proposed |
| 2026-11-24 | CMS Gap Audit trước khi chốt P10 | Proposed |

Quy ước trạng thái: Proposed → Approved → In Progress → Done; chỉ đánh dấu Done khi có bằng chứng nghiệm thu. Ghi lại thay đổi thứ tự, lý do và dependency tại đây để đối chiếu về sau.

**Hiện tại:** Chỉ phân tích và lưu roadmap. Chưa tạo card, chưa Approve & Run, chưa viết code.
