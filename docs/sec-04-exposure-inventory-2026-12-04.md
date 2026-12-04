# SEC-04: inventory các bản sao credential seed cũ (2026-12-04)

Không chứa giá trị credential. Credential đã INVALID trên dev (SEC-02A). Staging và production: UNKNOWN. Kế hoạch xử lý chi tiết: [SEC-04A](sec-04a-local-evidence-sanitization-plan-2026-12-04.md).

| ID | Vị trí | Loại | Trạng thái |
| --- | --- | --- | --- |
| E1 | Git history: commit `2fa018f` (source) và `76b1bde` (docs) | Lịch sử Git | Giữ nguyên, không viết lại history |
| E2 | `origin/master` và 14 nhánh `kanban/*` chứa các commit trên | Remote | Giữ nguyên |
| E3a, E3b | `~/.paseo/plugin-data/kanbanly/board.json` và `.bak` | PSS, plugin cũ | Đã redact |
| E3c | `~/.paseo/projects/workspaces.json` (trường `title` của một workspace) | PSS, dữ liệu runtime đang chạy | **Mở**: chờ owner đổi tên workspace trong Paseo |
| E3d | `~/.paseo/qa-artifacts/slp-331614f7-qa-cycle-1/QA_PLAN.md` | PSS, lịch sử | Đã redact |
| E3e | `~/.paseo/creations/e7259ecd….json` | PSS, snapshot lịch sử | Đã redact |
| E4, E5 | `~/.kiro/sessions/cli/ef6a16bf-….jsonl`: các đoạn in ra đầu ra phiên SEC-00 đến SEC-01 | Transcript phiên hiện tại | **Mở**: redact sau khi phiên kết thúc |
| E6 | Tài liệu lịch sử còn nhắc tên hàm `HashSeedPassword` đã xóa (không chứa giá trị) | Tài liệu | Không cần xử lý |
| E7 | `~/.kiro/sessions/cli/1ee03887-….jsonl` (phiên đã kết thúc) | Transcript phiên cũ | Đã redact |

Chuỗi này cũng xuất hiện trong hai artifact có mtime 10-27 và 10-28, trước commit seed (2026-11-18). Có thể đã dùng ở nơi khác, cần owner quyết định (SEC-04A mục 9).
