# Agent guide

Rule chung cho mọi agent (Cursor, Codex, Claude, và agent khác đọc `AGENTS.md`). Không tạo rule riêng theo từng công cụ.

`admin/` là shell UI trong `golang-core`, đã đăng nhập vào API bằng cookie session (client ở `src/lib/api/`, session ở `src/features/identity/`). Không xây module nghiệp vụ bằng cách sửa shell trước. Mốc và hợp đồng nằm ở `docs/baseline.md`. Cách thêm trang trong shell và đối chiếu template nằm ở `README.md` của thư mục này.

App này là bản đã bóc từ template Lumi. Template chỉ có một bản trên máy, không copy cả template vào repo.

## Template dùng chung

Đường dẫn duy nhất, chỉ đọc:

`/Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core`

Nếu bản checkout đó đổi chỗ, sửa đúng dòng này. Không nhân bản thư mục template vào repo.

## Khi dựng UI

1. Dùng component, layout, token, hook đã có trong repo này trước (`src/components/ui`, `src/layout`, `src/styles`).
2. Tra `TEMPLATE_MAP.md`, rồi chỉ mở đúng nhóm demo trong template liên quan task. Không đọc cả template.
3. Thiếu component thì copy phần đó vào repo này cùng dependency trực tiếp (component, style partial, type, hook). Không copy page demo, mock data, ảnh minh họa.
4. Màu và bề mặt đi qua token sẵn có (`bg-surface`, `text-foreground`, `border-border`, `bg-primary`). Không hard-code màu.

## Cấm

- Không sửa file trong template.
- Không import source hoặc asset từ template (kể cả alias, relative path, `public/`).
- Không đưa route, menu, hoặc dữ liệu mẫu của demo vào app.

```tsx
// Đúng — component đã có trong app
import {Card, CardBody} from '@/components/ui'

// Sai — trỏ thẳng sang template
import {Card} from '../../../lumi-fe-core/src/components/ui'
```

## Bản đồ

Xem `TEMPLATE_MAP.md`. Đường dẫn demo nằm dưới thư mục template ở trên.
