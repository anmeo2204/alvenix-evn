# Spec WL-566F: kiểm chứng sau khi đổi mật khẩu 8 ký tự và bố trí lại UI admin

Loại: research (kiểm chứng). Mặc định không đổi code. Chỉ sửa khi lỗi gốc nằm ở `53abae7` hoặc `8873c2f`.

## Mục tiêu

Chạy ba bộ chưa từng chạy trên hai commit `53abae7` (mật khẩu tối thiểu 8 ký tự) và `8873c2f` (bố trí lại trang admin), rồi báo kết quả. Các card sau ("Duyệt giao diện admin" và tiếp theo) xây trên kết quả này.

## Nguồn

`docs/testing.md` (tier, quy tắc tuần tự), `docs/starter.md` mục 3 (S1 đến S9), `README.md` mục "Lỗi thường gặp khi chạy local", `admin/README.md` (A01, real integration).

## Điều kiện đã kiểm tra khi viết spec

- Port 8080, 5173, 4173 đang trống.
- `IDENTITY_TEST_DATABASE_URL` đã có trong môi trường. Developer kiểm tra host/database là `golang_core_test` nhưng không in giá trị.
- `goose`, `psql`, `python3`, `go`, `admin/node_modules` và Chromium (Playwright 1194) có sẵn.
- `backend/.env` có `SEED_ADMIN_PASSWORD` bọc dấu nháy đơn. API không đọc `.env`, nên mật khẩu thật là phần bên trong dấu nháy.

## Quy trình

Chạy tuần tự, một bộ mỗi lúc. Trước mỗi bộ chạy `lsof -iTCP:<port> -sTCP:LISTEN` cho 8080, 5173, 4173. Chỉ dừng process thuộc project này (cwd trong repo). Gặp process lạ thì dừng và hỏi.

### 1. Engine (backend)

`cd backend && go test -race -count=1 -v ./...` với `IDENTITY_TEST_DATABASE_URL` trỏ `golang_core_test`. Ghi exit code và số pass/fail/skip. Test DB bị skip nghĩa là chưa đạt (xem `docs/testing.md` quy tắc 2).

### 2. Smoke S1 đến S9 trên `golang_core_dev`

1. Đọc `DATABASE_URL` và `SEED_ADMIN_PASSWORD` từ `backend/.env`, bỏ dấu nháy. Không in, không ghi vào log hay docs.
2. Chạy `make dev` ở nền (cần `admin/node_modules`). Đợi API và admin lên.
3. S1, S6 đến S9 qua `curl` theo `docs/starter.md`. S2 đến S5 qua trình duyệt headless (Playwright hoặc tương đương) đúng với bố trí admin mới.
4. S6 dùng slug riêng (ví dụ `smoke-wl566f-<timestamp>`) để không đụng bản ghi `smoke-starter` có thể đã tồn tại.
5. Đối chiếu `/contents` trong admin: `draft`, `published`, `draft` sau S6, S7, S8.
6. Dọn: xóa bản ghi smoke do mình tạo (xóa mềm rồi purge theo `docs/content.md`), `rm -f "$JAR"`, `unset PW CSRF`, dừng `make dev` bằng đúng PID đã khởi chạy.
7. Login giới hạn 5 lần mỗi email trong 15 phút (tính cả lần thành công). Chỉ dùng đúng số lần cần. Gặp 429 thì restart API.

### 3. Admin integration

`cd admin && npm run test:integration`, sau khi smoke đã dừng hết process. Script tự dựng API và Vite trên schema riêng của `golang_core_test`. Cần `ADMIN_INTEGRATION_DB_USER` theo `admin/README.md`. Thiếu biến này là blocked, không tự đoán giá trị. Sau khi chạy, kiểm tra không còn process 8080, 5173, 4173 của project.

## Xử lý lỗi

- Mỗi lỗi phải có nguyên nhân gốc (chạy lại, đọc log, so với commit). Không sửa theo triệu chứng.
- Lỗi do môi trường (thiếu role, DB, tool, 429, port bị chiếm) thì báo, không tạo database hay role, không cài tool.
- Chỉ sửa code khi `git blame`/bisect cho thấy lỗi nằm ở `53abae7` hoặc `8873c2f`. Sửa nhỏ nhất, chạy lại bộ lỗi và tier fast liên quan.
- Lỗi cũ không thuộc hai commit: ghi nhận, không sửa.
- Không commit khi chưa hỏi người dùng.

## Phạm vi ngoài

`backend/scripts/smoke.py` và `npm run test:smoke` (fixture) không nằm trong card. Không refactor, không đổi docs trừ khi sửa lỗi bắt buộc.

## Tiêu chí hoàn thành

1. Engine: báo exit code và pass/fail/skip.
2. Smoke S1 đến S9: báo từng bước đạt hay không, kèm mã HTTP chính.
3. `test:integration`: báo exit code và pass/fail/skip.
4. Mọi lỗi có nguyên nhân gốc. Sửa chỉ khi lỗi thuộc `53abae7` hoặc `8873c2f`.
5. Dữ liệu smoke tự tạo đã dọn, không còn process của project trên 8080, 5173, 4173, và đã hỏi trước khi commit.
