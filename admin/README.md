# Admin

Shell UI của repo này. Stack: **Vite 6 + React 19 + TypeScript + Tailwind CSS v4** (npm).

Chưa có trang nghiệp vụ. Admin đăng nhập vào `backend/` bằng cookie session: client gọi `/api/v1` cùng origin, Vite chuyển `/api` sang API. Hợp đồng và mốc hiện tại nằm ở [docs/baseline.md](../docs/baseline.md).

Phần xác thực:

| Việc | File |
|---|---|
| Client HTTP (envelope, `ApiError`, abort) | `src/lib/api/` |
| Session, login/logout, route guard | `src/features/identity/` |
| Form đăng nhập, layout trang auth | `src/components/auth/` |
| Route `/auth/login` | `authRoutes` trong `src/routes.tsx` |

Session và CSRF token chỉ nằm trong bộ nhớ React. Không lưu token vào `localStorage`/`sessionStorage`. Sau khi reload, app gọi `GET /api/v1/auth/me` để lấy lại user và CSRF token. Route quản trị nằm sau `RequireAuth`: chưa đăng nhập thì chuyển tới `/auth/login`. Chuỗi UI mới của phần này chỉ có trong `src/locales/en`; ngôn ngữ khác dùng fallback tiếng Anh.

Template đầy đủ (demo, dashboard, form, table…) chỉ để xem, không copy vào repo:

`/Volumes/Work/alvenix/projects/cms-fe-core/lumi-fe-core`

Không import từ template. Không sửa template. Rule cho agent nằm ở `AGENTS.md`. Bản đồ file nằm ở `TEMPLATE_MAP.md`.

## Chạy shell

### Go API và admin cùng lúc

Từ gốc repo, `make dev` chạy API và shell cùng lúc. `TAILSCALE_IP` trong `.env` trống thì shell ở `http://localhost:5173`, API ở `http://127.0.0.1:8080`. Có IP Tailscale thì cả hai nghe trên IP đó (cổng 5173 và 8080). Cần `DATABASE_URL` và đã chạy migration, xem README gốc.

Trình duyệt chỉ mở admin. Vite chuyển `/api/*` sang API, path giữ nguyên, địa chỉ lấy từ biến môi trường `API_PROXY_TARGET` (mặc định `http://127.0.0.1:8080`; `make dev` đặt đúng theo `TAILSCALE_IP`). Vite không đổi header `Origin`.

Quy tắc `APP_ORIGIN`:

- `APP_ORIGIN` của API là origin của admin, đúng scheme, host và port trên thanh địa chỉ. `make dev` đặt giá trị này và ghi đè giá trị trong `.env`.
- Mở `http://127.0.0.1:5173` khi `APP_ORIGIN` là `http://localhost:5173` thì login trả 403. Dùng đúng `http://localhost:5173`.
- Không đăng nhập ở `http://127.0.0.1:8080`: origin đó không khớp `APP_ORIGIN`.
- Port 5173 bận thì Vite đổi port và origin lệch; giải phóng port rồi chạy lại.

Chưa có user thì tạo bằng CLI. Lệnh hỏi password ẩn hai lần trong Terminal, không nhận password qua flag hay pipe:

```bash
cd backend
go run ./cmd/create-user -email you@example.com
```

Sau đó mở `http://localhost:5173`, app chuyển tới `/auth/login`. Đăng nhập xong vào trang chủ. Menu avatar ở header có Sign out.

### Chỉ shell

Từ `admin/`:

```bash
npm install
npm run dev            # http://localhost:5173
```

Nếu API không chạy, app dừng ở màn lỗi có nút thử lại. Chạy `npm run dev` riêng cần tự đặt `API_PROXY_TARGET` (và `APP_ORIGIN` phía API) khi API không ở `http://127.0.0.1:8080`. `cp .env.example .env` là tùy chọn.

## Lệnh

| Lệnh | Việc |
|---|---|
| `npm run dev` | Dev server, http://localhost:5173 |
| `npm run build` | `tsc -b` rồi build ra `dist/` |
| `npm run preview` | Xem bản `dist/` |
| `npm run lint` | ESLint |
| `npm run format` | Prettier ghi file |
| `npm run format:check` | Prettier chỉ kiểm tra |

`.env` nhận biến `VITE_` cho app, và `API_PROXY_TARGET` cho `vite.config.ts` (không vào bundle). App chạy khi các biến này trống.

| Biến | Khi nào đặt |
|---|---|
| `API_PROXY_TARGET` | API không ở `http://127.0.0.1:8080`. `make dev` tự đặt |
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

Menu profile ở header đang bật và lấy email từ session. Đang tắt cho đến khi có dữ liệu thật: apps launcher, mega menu, thông báo, user card. Không bật notification bằng dữ liệu giả.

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
