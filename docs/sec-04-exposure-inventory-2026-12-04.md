# SEC-04: inventory các bản sao credential seed cũ (2026-12-04)

Danh sách đang mở, chưa cleanup. Không chứa giá trị credential. Trạng thái credential trên dev: INVALID (SEC-02A). Staging và production: UNKNOWN.

| ID | Vị trí | Loại | Trạng thái |
| --- | --- | --- | --- |
| E1 | Git history: commit `2fa018f` (source) và `76b1bde` (docs) | Lịch sử Git | Giữ nguyên, không viết lại history |
| E2 | `origin/master` và 14 nhánh `kanban/*` chứa các commit trên | Remote | Giữ nguyên |
| E3 | `~/.paseo/plugin-data/kanbanly/board.json`, `board.json.bak`, `projects/workspaces.json`, `qa-artifacts/slp-331614f7-qa-cycle-1/QA_PLAN.md`, `creations/e7259ecd….json` | PSS | Không sửa theo ràng buộc |
| E4 | Đầu ra phiên agent, lượt điều tra đầu tiên (2026-12-04 khoảng 16:17 đến 16:19): lệnh `grep` trên `docs/uat04-backend-login-security-review-2026-12-04.md` in nguyên dòng 39 | Session output | Chưa cleanup. Bản sao nằm trong transcript và log của runtime agent |
| E5 | Đầu ra phiên agent, lượt SEC-01 (2026-12-04 khoảng 16:50 đến 16:52): lệnh `sed -n 39p` trên cùng file in lại dòng đó trước khi redact | Session output | Chưa cleanup. Cùng ghi chú như E4 |
| E6 | Ba file docs còn nhắc tên hàm `HashSeedPassword` đã xóa (không chứa giá trị) | Tài liệu lịch sử | Không cần xử lý |

Quy tắc cho các bước sau: không đọc lại, in lại hay sao chép các vị trí E3 đến E5. Cleanup E3 đến E5 thuộc phạm vi riêng và cần phê duyệt.
