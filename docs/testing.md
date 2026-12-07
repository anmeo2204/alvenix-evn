# Kiểm thử

Ba tầng theo chi phí. Direct Agent và làm việc thường ngày chỉ dùng **fast**, trừ khi task hoặc QA yêu cầu rõ engine/integration.

| Tầng | Khi nào | Lệnh chính |
| --- | --- | --- |
| **fast** | Local, PR, agent mặc định | Backend: `gofmt -l .`, `go vet ./...`, `unset IDENTITY_TEST_DATABASE_URL && go test ./...` (có thể thêm `-race`). Build các `cmd/*` khi đụng wiring. Admin (cần `npm ci`): `format:check`, `lint`, `typecheck`, `test:unit`, `build`. |
| **engine** | QA / khi đụng SQL, race DB | `IDENTITY_TEST_DATABASE_URL` trỏ `golang_core_test` (operator cấp sẵn, schema CREATE). Ví dụ: `go test -race -count=1 ./...` hoặc package `*/postgres` / `internal/app` focused. |
| **integration** | QA cuối nhánh | `cd backend && python3 scripts/smoke.py`; `cd admin && npm run test:smoke` (fixture); `cd admin && npm run test:integration` (stack thật). Chi tiết admin: [admin README](../admin/README.md). |

## Quy tắc

1. Fast **không** set `IDENTITY_TEST_DATABASE_URL` và **không** tự start Vite/Playwright/smoke/Postgres.
2. Thiếu DB, Goose, Chromium hay `node_modules` → **blocked**, không tính pass.
3. Tài nguyên nặng (`golang_core_test`, smoke, Playwright, Vite QA) chạy **tuần tự**, tối đa một bộ trên máy.
4. Không tạo database/role hay cài tool để “gỡ blocked”; báo thiếu prerequisite.
5. Sổ tay lệnh đầy đủ (env, Goose, smoke): [README gốc](../README.md).
