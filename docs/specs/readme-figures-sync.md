# Spec WL-B911: đồng bộ số liệu README gốc với code

Loại: docs. Chỉ sửa `README.md` (gốc). Không đổi code, script, workflow, migration hay docs module.

## Mục tiêu

Các con số và mô tả trong `README.md` khớp code và docs hiện tại. Phát hiện khi làm WL-0BB4 (P3).

## Nguồn chuẩn đã kiểm tra

| Chủ đề | Nguồn | Giá trị |
| --- | --- | --- |
| Số permission | `docs/rbac.md` (dòng 26, 160, 218), `rbac.Catalog()`, `smoke.py` (`expected_permissions`) | 23 |
| Migration | `backend/migrations/*.sql` | 12 file, từ `20261109000100_identity.sql` đến `20261125000100_auth_generation.sql` |
| Lệnh trong `backend/cmd/` | thư mục | 6: `api`, `cleanup-sessions`, `create-user`, `db-seed`, `rbac-bootstrap`, `recover-media` |
| Build trong CI | `.github/workflows/backend.yml` (vòng `for cmd in`) và `smoke.py` (vòng build) | 5, không có `recover-media` |

## Các chỗ cần sửa trong `README.md` (số dòng tại thời điểm viết spec, tìm lại bằng grep)

1. **13 permission → 23**: dòng ~535 ("Permission catalog v1 (13 permission)"), ~634 ("Catalog nay có 13 permission"), ~674 ("`GET /permissions` trả đúng 13 permission"), ~745 ("Catalog có 13 permission"), ~770 ("ma trận 13 permission"), ~816 ("trả 13 item").
   - Dòng ~634 kể lịch sử (thêm `content.publish`, rồi taxonomy). Thay con số bằng 23 và trỏ [docs/rbac.md](docs/rbac.md) cho danh sách đầy đủ, không chép lại. Giữ các câu lịch sử còn đúng.
   - Dòng ~769-770 ("Bootstrap tạo bốn permission mới", "ma trận 13 permission"): "bốn permission mới" mô tả riêng đợt taxonomy nên giữ. Chỉ sửa con số tổng, hoặc viết "ma trận hiện hành ở docs/rbac.md".
2. **"sáu migration"**: dòng ~147, ~778, ~805. Bỏ số, viết "mọi migration trong `backend/migrations/`" (smoke tự so với danh sách file, không hardcode).
3. **"năm binary"**: dòng ~786 (mục "CI và smoke test PostgreSQL"). Áp dụng phương án A bên dưới.
4. **Mô tả smoke** (dòng ~780-825): viết lại theo `backend/scripts/smoke.py`, đối chiếu từng gạch đầu dòng với các dòng `print("PASS ...")`. Mỗi bước phải có mặt trong script:
   - Goose Up áp đúng mọi file trong `migrations/` theo thứ tự, Up lần hai không áp thêm.
   - Build CLI (danh sách đúng theo vòng build trong script), `create-user` qua pseudo-terminal.
   - Health/ready, login, `/me`, thiếu CSRF 403, logout, session hết hạn, `cleanup-sessions`.
   - `rbac-bootstrap -admin-email`, `GET /roles` 401 rồi 200.
   - Taxonomy: `GET /permissions` trả đúng tên trong catalog (23, bỏ "13 item"), tạo category/tag/content, liên kết, lọc.
   - Vòng đời Content: draft, publish, public 200 đúng năm field, unpublish, public 404.
   - SIGTERM exit 0, cleanup schema.
   - Kiểm tra lại các đoạn mô tả hiện có (ràng buộc DB `golang_core_test`, `PGPASSWORD`, prefix `core_smoke_`) vẫn khớp `smoke.py` trước khi giữ.
5. **Rà các con số còn lại** (`grep -nE "mười|tám|sáu|năm|bốn|chín|[0-9]+ (route|permission|migration|binary|field)" README.md`), đối chiếu `docs/content.md`, `docs/taxonomy.md`, `docs/rbac.md`, code. Chỉ sửa khi sai. Đã kiểm khi viết spec và khớp code/docs: mười lăm route taxonomy (15 route trong code), mười bốn route content, tám route RBAC management. Giữ nguyên. Vẫn kiểm: "mười bốn route /contents", "tám route" (RBAC management), "mười lăm route" (taxonomy), "chín field", "năm field".

## Quyết định: phương án A (đã chọn)

`recover-media` có 6 lệnh trong `backend/cmd/`, nhưng workflow CI và `smoke.py` chỉ build 5 và không chạm `recover-media`. Sửa workflow/script nằm ngoài phạm vi card. Chọn A. B bị loại vì sai với workflow hiện tại.

- **A (đề xuất):** README mô tả đúng hiện trạng, tức "CI và smoke build năm binary (`api`, `create-user`, `cleanup-sessions`, `rbac-bootstrap`, `db-seed`); `recover-media` chưa nằm trong CI/smoke", kèm danh sách 6 lệnh của `backend/cmd/` ở chỗ liệt kê lệnh build để deploy. Trung thực với code, đúng phạm vi.
- **B:** README ghi CI build cả sáu binary. Sai với workflow hiện tại, chỉ đúng nếu có card riêng thêm `recover-media` vào workflow và `smoke.py`.

## Acceptance

- [ ] `grep -nE "13 (permission|item)|sáu migration|năm binary" README.md` không còn kết quả sai (mọi kết quả còn lại có lý do khớp code).
- [ ] Danh sách lệnh build/binary nhắc đủ `recover-media` theo phương án đã chọn (A hoặc B), không mô tả sai CI.
- [ ] Mô tả smoke khớp `backend/scripts/smoke.py` từng bước.
- [ ] Mọi con số còn lại trong README khớp code/docs.
- [ ] `git diff --name-only` chỉ có `README.md`.

## Kiểm tra

- `ls backend/migrations/*.sql | wc -l` (12), `ls backend/cmd` (6), `grep -n "go build\|for cmd" .github/workflows/backend.yml backend/scripts/smoke.py`.
- Tiêu chí "danh sách build gồm `recover-media`" của card được hiểu là danh sách lệnh deploy và danh sách `backend/cmd/`, không phải bước build trong CI.
- Không cần chạy test hay smoke (docs only, không đổi code).
