# SEC-04A: kế hoạch làm sạch evidence cục bộ (2026-12-04)

Kết luận: **GO cho SEC-04B** với phạm vi hẹp ở mục 9. Báo cáo này chỉ lập kế hoạch. Chưa commit.
Báo cáo không chứa giá trị credential, dòng khớp hay nội dung nhạy cảm. Mọi kiểm tra dùng tên file và số đếm, giá trị nạp qua process substitution nên không nằm trong tham số dòng lệnh.
Liên quan: [SEC-00](sec-00-preflight-2026-12-04.md), [SEC-02A](sec-02a-local-dev-containment-2026-12-04.md), [SEC-01](sec-01-secure-seeder-2026-12-04.md), [SEC-04 inventory](sec-04-exposure-inventory-2026-12-04.md).

## 1. Baseline

- `master` = `origin/master` = `009152f`. Working tree chỉ có báo cáo này (untracked).
- Quét credential trên file tracked và untracked của repo: không có match.
- SEC-01 đã đóng (`f4c145e`, `009152f`).
- Trước báo cáo này, theo phê duyệt "duyệt" ở bước trước, đã redact năm artifact lịch sử (mục 3, trạng thái "đã xử lý"). Báo cáo này ghi lại hiện trạng sau bước đó. Phần còn mở là hai artifact.

## 2. Phương pháp và phạm vi quét

Đã quét: toàn bộ `~/.paseo` (gồm file nhị phân), `~/.kiro/logs`, `~/Library/Application Support/kiro-cli`, và các file `~/.kiro` sửa trong 2 ngày gần nhất (dưới 200 MB).
**Chưa quét:** `~/Library/Application Support` còn lại (gần 96 GB, gồm `Kiro` 800 MB), `~/.local/share` (3,4 GB), `~/.cache` (1,6 GB), shell history, `$TMPDIR` ngoài file SEC-02A. Kết luận "sạch" chỉ đúng trong phạm vi đã quét.

## 3. Inventory và hiện trạng

Tất cả file thuộc user `anmeo2204`.

| ID | Artifact | Loại | Quyền | Hiện trạng | Việc còn lại |
| --- | --- | --- | --- | --- | --- |
| E3a | `~/.paseo/plugin-data/kanbanly/board.json` (JSON, 1,8 MB) | Historical evidence | 600 | Đã redact, không còn match | Không |
| E3b | `…/kanbanly/board.json.bak` | Backup | 600 | Đã redact, không còn match | Không |
| E3d | `~/.paseo/qa-artifacts/slp-331614f7-qa-cycle-1/QA_PLAN.md` | Historical evidence | 644 | Đã redact, không còn match | Không |
| E3e | `~/.paseo/creations/e7259ecd….json` | Historical evidence | 644 | Đã redact, không còn match | Không |
| E7 | `~/.kiro/sessions/cli/1ee03887-….jsonl` (phiên đã kết thúc) | Historical transcript | 600 | Đã redact, không còn match | Không |
| **E3c** | `~/.paseo/projects/workspaces.json` (JSON mảng, 365 KB) | **Active runtime data** | 644 | **Còn 1 match** trong trường `title` của một workspace. mtime 19:50:58, chưa đổi | Cần xử lý |
| **E4/E5** | `~/.kiro/sessions/cli/ef6a16bf-….jsonl` (JSONL, 1,27 MB) | **Transcript phiên hiện tại, đang ghi** (mtime 20:15) | 600 | **Còn 2 dòng khớp**. File `.json` cùng id sạch | Cần xử lý |
| SEC-02A | `$TMPDIR/sec02a-new-password.txt` | Disposable artifact | n/a | **Không tồn tại**, không còn file `sec02a-*` nào. Chỉ kiểm sự tồn tại | Owner xác nhận đã lưu password mới |

Phân loại đã dùng: *active runtime* là E3c và E4/E5. *Backup* là E3b. *Historical evidence* là E3a, E3d, E3e, E7. *Disposable* là file SEC-02A. Sau bước redact đã không còn file tạm `.redact-*`.

Không khớp: `~/.paseo/plugin-data/worklane/*.sqlite`, daemon logs, `~/.kiro/logs`, `kiro-cli` (gồm `data.sqlite3`, `history`), các file `~/.kiro` gần đây khác.

## 4. Runtime dependencies

- **E3c:** daemon Paseo (PID 1925, chạy hơn 2 ngày) giữ và ghi file này. Sửa tay có thể bị ghi đè hoặc xung đột.
- **E4/E5:** phiên `kiro-cli acp` đang ghi append vào file. Hai process `kiro-cli acp` đang chạy (một cho phiên này). Không có process giữ file mở lâu, nhưng phiên vẫn ghi thêm.
- E3a, E3b, E3d, E3e, E7: không có phụ thuộc runtime. Plugin `kanbanly` không còn trong `config.json`.

## 5. Đề xuất từng artifact còn mở

**E3c (`workspaces.json`)**
- Đề xuất: owner đổi tên workspace đó trong giao diện Paseo. Ứng dụng tự ghi file nên không cần sửa tay và không cần restart.
- Cần dừng runtime? Không, nếu đổi qua giao diện.
- Nếu giao diện không cho đổi: phải thoát Paseo, redact byte-level (ghi file tạm không chứa credential rồi `rename`, quyền giữ 644), rồi mở lại. Cần cửa sổ do owner chọn và phê duyệt riêng, vì ràng buộc hiện tại cấm restart.

**E4/E5 (`ef6a16bf-….jsonl`)**
- Đề xuất: redact byte-level hai dòng sau khi phiên kết thúc, bằng script chạy từ phiên khác (script không chứa secret, đọc giá trị từ git). Giữ quyền 600.
- Cần dừng runtime? **Có, chỉ phiên `kiro-cli` này**, không phải Paseo. Phiên phải kết thúc để file ngừng được ghi.
- Rủi ro: sửa file đang append có thể làm hỏng dòng đang ghi. Vì vậy chỉ làm sau khi phiên đóng.

## 6. Ảnh hưởng

- E3c: đổi tên hiển thị của một workspace. Không mất dữ liệu.
- E4/E5: thay chuỗi bằng `[REDACTED]` trong hai dòng của transcript. Lịch sử hội thoại còn nguyên. Cần kiểm tra mọi dòng vẫn là JSON hợp lệ.
- Không đổi `config.json`, cấu hình PSS hay Skills. Không đụng database.

## 7. Kế hoạch thực thi SEC-04B

1. Owner đổi tên workspace trong Paseo (E3c). Tôi quét lại `workspaces.json`: số match phải bằng 0, Paseo vẫn mở được workspace.
2. Owner kết thúc phiên `kiro-cli` hiện tại. Từ phiên mới, tôi redact E4/E5 bằng script đã mô tả.
3. Cập nhật inventory SEC-04 (thêm E7, ghi trạng thái các mục đã xử lý).

## 8. Kế hoạch kiểm chứng

1. Quét lại các đường dẫn đã quét bằng `grep -rlF -f <(…)` và `-c`: kết quả phải bằng 0, chỉ in tên file và số đếm.
2. E3c, E4/E5: file JSON hoặc JSONL parse được từng dòng. So sánh cấu trúc (key và kiểu) trước và sau trong bộ nhớ, không ghi bản sao có credential. Chỉ các chuỗi đã chọn được phép khác.
3. Quyền, owner không đổi. Kích thước thay đổi đúng bằng số lần thay nhân độ chênh độ dài.
4. Không còn file `.redact-*`. Quét repo bằng 0.
5. Báo cáo sau xử lý chỉ ghi tên file và số đếm.

## 9. Residual risks

- Phạm vi chưa quét ở mục 2 có thể còn chứa chuỗi (đặc biệt `~/Library/Application Support/Kiro`, shell history).
- **Chuỗi đã tồn tại trước commit seed (2026-11-18).** Hai artifact lịch sử (mtime 10-27 và 10-28) đã chứa nó, nên có thể nó được dùng ở nơi khác (tên, handle hoặc password dùng lại). Đây là rủi ro ngoài phạm vi cleanup cục bộ, cần owner quyết định xoay ở các nơi đó.
- Trước khi redact, transcript phiên hiện tại và credential trong git history, 14 nhánh `kanban/*` vẫn tồn tại. Git history không được viết lại.
- Redact chỉ xóa chuỗi gốc. Không thể thu hồi bản sao đã đọc bởi dịch vụ mô hình hay hệ thống ngoài máy này.
- Staging và production vẫn UNKNOWN (SEC-00).

## 10. Cần phê duyệt

1. Owner đổi tên workspace E3c trong Paseo, hoặc chọn cửa sổ thoát Paseo để sửa file.
2. Owner kết thúc phiên `kiro-cli` hiện tại và cho phép chạy redact E4/E5 từ phiên mới.
3. Owner xác nhận đã lưu password mới của SEC-02A (file tạm đã không còn).
4. Quyết định về rủi ro dùng lại chuỗi ở nơi khác (mục 9) và có mở rộng phạm vi quét không.
5. Commit báo cáo này và cập nhật inventory SEC-04.

## 11. Kết luận

**GO cho SEC-04B**, phạm vi: E3c qua giao diện Paseo và E4/E5 sau khi phiên kết thúc. Không cần restart Paseo nếu E3c đổi tên được qua giao diện. NO-GO cho việc sửa tay `workspaces.json` khi Paseo đang chạy.
