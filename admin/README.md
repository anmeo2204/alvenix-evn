# Admin

Shell UI của repo này. Stack: **Vite 6 + React 19 + TypeScript + Tailwind CSS v4** (npm).

Thư mục đang giữ nguyên bản đưa vào, chưa chỉnh cho API Go. Chưa có trang nghiệp vụ và chưa đăng nhập được vào `backend/`. Trạng thái đó, cùng hợp đồng sẽ dùng khi xây module, nằm ở [docs/baseline.md](../docs/baseline.md).

`src/lib/api.ts` và `VITE_API_BASE_URL` trong `.env.example` còn cách gọi của template (Bearer token, `localhost:4000/api`). API của repo này là cookie session tại `/api/v1`. Chưa sửa client đó.

Template đầy đủ (demo, dashboard, form, table…) chỉ để xem, không copy vào repo:

`/Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core`

Không import từ template. Không sửa template. Rule cho agent nằm ở `AGENTS.md`. Bản đồ file nằm ở `TEMPLATE_MAP.md`.

## Chạy shell

Từ gốc repo, `make dev` chạy API và shell cùng lúc. `TAILSCALE_IP` trong `.env` trống thì shell ở `http://localhost:5173`. Có IP Tailscale thì shell nghe trên IP đó, cổng 5173. Chi tiết ở README gốc.

Chỉ shell, từ `admin/`:

```bash
npm install
npm run dev            # http://localhost:5173
```

App mở được khi không có backend. `cp .env.example .env` là tùy chọn và chưa trỏ tới API Go.

## Lệnh

| Lệnh | Việc |
|---|---|
| `npm run dev` | Dev server, http://localhost:5173 |
| `npm run build` | `tsc -b` rồi build ra `dist/` |
| `npm run preview` | Xem bản `dist/` |
| `npm run lint` | ESLint |
| `npm run format` | Prettier ghi file |
| `npm run format:check` | Prettier chỉ kiểm tra |

`.env` chỉ nhận biến `VITE_`. App chạy khi các biến này trống.

| Biến | Khi nào đặt |
|---|---|
| `VITE_API_BASE_URL` | Có backend. Mặc định trong code là `/api` |
| `VITE_GTM_ID` | Bật analytics. Trống thì không gửi gì |
| `VITE_BASE` | Deploy dưới subpath, ví dụ `/admin/` |

## Việc chỉnh đầu tiên

1. **Tên** — `src/config/brand.ts`. `name` ra title trình duyệt và footer. Logo vẽ bằng SVG, không ghép từ `nameLead` / `nameAccent`.
2. **Logo** — thay file, giữ nguyên tên:
   - `public/brand/logo.svg` — wordmark nền sáng
   - `public/brand/logo-white.svg` — wordmark nền tối và sidebar tối
   - `public/brand/mark.svg` — dấu khi sidebar thu gọn
   - `public/favicon.svg` — favicon
3. **Menu** — `src/data/menu.ts`. Thêm mục thì thêm key cùng tên vào `src/locales/en/nav.json` (sidebar gọi `t('nav:<key>')`).
4. **Bật / tắt chrome** — `src/config/features.ts`.

Đang bật: search, đổi skin, ngôn ngữ, fullscreen, customizer, đổi theme, search sidebar, favorites.

Đang tắt cho đến khi có dữ liệu thật: apps launcher, mega menu, thông báo, profile, user card. Không bật profile hay notification bằng user/token giả.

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

## Xem giao diện gốc

Chạy template ở port khác khi cần nhìn mẫu. Không copy gì từ lần chạy đó.

```bash
cd /Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core
npm install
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
