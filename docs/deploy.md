# Deploy production: evn.alvenix.vn

Thứ tự bắt buộc và env production: [Checklist deploy](../README.md#checklist-deploy). Tài liệu này mô tả cách áp dụng checklist đó trên VPS hiện tại. File triển khai nằm trong [`deploy/`](../deploy/).

## Kiến trúc

| Thành phần | Chi tiết |
| --- | --- |
| VPS | `alvenix@14.225.83.14`, Ubuntu 24.04, dùng chung với các site khác (giz, mamnonhoasen, phongthuyduongcong) |
| DNS và TLS | Cloudflare proxy, SSL mode Full (strict), Origin Certificate wildcard `/etc/ssl/cloudflare/alvenix.vn.{pem,key}` |
| nginx | `/etc/nginx/sites-available/evn.alvenix.vn.conf`: phục vụ `admin/` (SPA), proxy `/api/` tới `127.0.0.1:8080`, lấy IP thật từ `CF-Connecting-IP` (`/etc/nginx/snippets/cloudflare-realip.conf`) |
| API | systemd `alvenix-evn-api`, chạy bằng user `evn`, binary `/srv/alvenix-evn/bin/api`. Worker đăng lịch, ảnh và session chạy trong process này |
| Env | `/etc/alvenix-evn.env` (`root:evn`, 640). Mẫu: `deploy/env.production.example` |
| Quyền vận hành | `alvenix` thuộc nhóm `evn` (đọc env) và `systemd-journal` (đọc log). `/etc/sudoers.d/alvenix-evn` cho `alvenix` chạy `systemctl restart alvenix-evn-api` không cần mật khẩu. Việc vận hành hằng ngày không cần sudo |
| Database | PostgreSQL trên host, DB `alvenix_evn`, role `evn`, chỉ nghe localhost |
| Media | Local: `/srv/alvenix-evn/media/{originals,spool}` (user `evn`) |
| Cron | `/etc/cron.d/alvenix-evn`: `recover-media -limit 100` lúc phút 15 mỗi giờ |
| Phụ thuộc host | `webp` (`cwebp`): API dừng khi khởi động nếu thiếu |

Cấu trúc `/srv/alvenix-evn`: `bin/` (api, goose, permission-sync, recover-media, create-user), `bin.prev/` (bản trước, để rollback), `admin/` (file build của Vite), `migrations/`, `media/`, `migrate.sh`.

## Deploy cập nhật

Máy dev cần Go theo `backend/go.mod`, Node, rsync và SSH key vào VPS. Từ gốc repo:

```sh
deploy/deploy.sh
```

Script build binary linux/amd64 và admin, rsync lên VPS, chuyển `bin` cũ thành `bin.prev`, restart API, rồi kiểm tra `health` và `ready`. Script không chạy migration.

Nếu `deploy.sh` dừng ở bước restart với `sudo: a password is required`, VPS thiếu quy tắc sudoers (`setup-vps.sh` đã tạo nó, nhưng có thể chưa chạy trọn trên máy này). Chạy một lần trên VPS rồi deploy lại; kiểm tra bằng `ls /etc/sudoers.d/alvenix-evn`:

```sh
echo 'alvenix ALL=(root) NOPASSWD: /usr/bin/systemctl restart alvenix-evn-api' | sudo tee /etc/sudoers.d/alvenix-evn
sudo chmod 440 /etc/sudoers.d/alvenix-evn && sudo visudo -c -f /etc/sudoers.d/alvenix-evn
```

Nếu bản mới có migration hoặc permission mới, chạy sau khi được phê duyệt:

```sh
ssh -t alvenix@14.225.83.14
cd /srv/alvenix-evn
./migrate.sh status          # xem migration đang Pending
./migrate.sh up              # cần phê duyệt trước
./migrate.sh perms           # permission-sync, idempotent
sudo -n systemctl restart alvenix-evn-api
```

Thứ tự an toàn khi có migration: chạy `deploy.sh`, rồi `migrate.sh up`, rồi `migrate.sh perms`, rồi restart. Migration phải tương thích với binary cũ trong khoảng thời gian giữa hai bước.

## Rollback

Không chạy migration Down trên dữ liệu thật. Quay lại binary trước:

```sh
cd /srv/alvenix-evn && mv bin bin.bad && mv bin.prev bin && sudo -n systemctl restart alvenix-evn-api
```

Admin không có bản lưu trước. Để quay lại admin, checkout commit cũ rồi chạy lại `deploy/deploy.sh`.

## Kiểm tra và log

```sh
curl -s 127.0.0.1:8080/api/v1/health    # {"status":"ok"}
curl -s 127.0.0.1:8080/api/v1/ready     # {"status":"ready"}
systemctl status alvenix-evn-api
journalctl -u alvenix-evn-api -n 50 --no-pager
```


## Lệnh vận hành

Chạy bằng user `alvenix`, không cần sudo. Lệnh đọc env production trước:

```sh
cd /srv/alvenix-evn
set -a; . /etc/alvenix-evn.env; set +a
bin/create-user -email <email>               # mật khẩu được hỏi
./migrate.sh perms -grant-developer <email>
bin/import-roster -data import/roster-2026           # chạy thử, không ghi DB
bin/import-roster -apply -data import/roster-2026    # ghi DB, hỏi y/N
```

`recover-media` ghi vào thư mục media nên chạy bằng user `evn` qua cron, không chạy tay bằng `alvenix`.

## Cài VPS mới

Chỉ chạy một lần. Script chạy lại được: bỏ qua DB và env đã có.

```sh
scp -r deploy alvenix@<host>:/tmp/evn-deploy
ssh -t alvenix@<host> 'bash /tmp/evn-deploy/setup-vps.sh'
```

`setup-vps.sh` là bước duy nhất cần sudo. Script làm các việc sau: cài `postgresql` và `webp`, tạo user `evn` và thư mục `/srv/alvenix-evn`, cấp quyền vận hành cho `alvenix`, tạo DB với mật khẩu ngẫu nhiên, ghi `/etc/alvenix-evn.env`, cài systemd unit, nginx site và cron, rồi chạy `nginx -t`. Script không reload nginx và không chạy migration. Tiếp theo: chạy `deploy/deploy.sh`, `migrate.sh up`, `migrate.sh perms`, tạo user, cấp quyền developer, rồi `sudo systemctl reload nginx`.

## Lưu ý

- Cổng SSH có luật `ufw LIMIT`: nhiều kết nối mới trong 30 giây sẽ bị từ chối. `deploy.sh` dùng một kết nối SSH chung và thử lại. Khi chạy tay, gộp lệnh vào một phiên.
- nginx 1.24 không hỗ trợ `http2 on;`, dùng `listen 443 ssl http2;`.
- Dải IP Cloudflare trong `deploy/nginx-cloudflare-realip.conf` lấy từ <https://www.cloudflare.com/ips/>. Khi Cloudflare đổi dải IP, cập nhật file này rồi copy lên `/etc/nginx/snippets/`.
- Rate limit public và login nằm trong memory của API: reset khi restart.
