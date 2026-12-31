# Gomon

Aplikasi monitoring website/API berbasis Go, Gin, dan PostgreSQL. Daftarkan URL sendiri (maksimal 50 monitor), Gomon mengeceknya berkala, mencatat latency dan masa berlaku SSL, membuka incident saat down dan menutupnya saat pulih, lalu mengirim alert Telegram/email.

## Stack

| Bagian | Teknologi |
| --- | --- |
| Bahasa | Go 1.27.1 |
| HTTP framework | Gin 1.12.0 |
| Database | PostgreSQL 17, driver `pgx/v5` (`pgxpool`) |
| Migrasi | File SQL polos via `psql`, wajib idempotent |
| Command runner | go-task (`Taskfile.yml`) + PowerShell (`scripts/dev.ps1`) |

## Struktur

```text
cmd/server/main.go                  Entrypoint server -> app.Run()
cmd/tray/main.go                    Entrypoint system tray -> app.RunTray()
internal/
  app/app.go                        Wiring, scheduler, notifier, retensi, shutdown
  tray/                             Menu system tray, overlay teks taskbar, toast incident, format status
  config/config.go                  Environment variable
  server/server.go                  Router Gin
  handler/
    health.go                       GET /healthz
    monitor/                        CRUD monitor
    dashboard/                      GET /v1/dashboard + halaman HTML (embed)
    metrics/                        Snapshot OS metrics (CPU, memory, disk, network, system)
  model/                            Monitor, Check, Incident, Dashboard, OS metrics
  repository/                       monitor.go, incident.go, dashboard.go
  service/                          monitor.go, dashboard.go
  metrics/                          Collector per domain + sampler berkala
  checker/checker.go                HTTP check, latency, SSL expiry
  scheduler/scheduler.go            Klaim monitor jatuh tempo, worker pool, incident
  notifier/                         Dispatcher async, Telegram, email SMTP
migrations/003_create_monitors.sql  Tabel monitors, checks, incidents
```

Alur: scheduler mengambil monitor lewat `ClaimDue` (`FOR UPDATE SKIP LOCKED`, `next_check_at` dimajukan dalam satu statement), checker menjalankan HTTP GET/HEAD, hasil disimpan sebagai `checks`, transisi up/down membuka/menutup `incidents`, lalu notifier mengirim alert dari antrean async.

## Menjalankan

Prasyarat: Go 1.27.1, PostgreSQL 17 berjalan, `psql` tersedia, go-task terpasang.

```powershell
task migrate
task dev
```

Buka `http://localhost:8090`, isi form "Tambah Monitor". `task dev` memblokir terminal; Ctrl+C menghentikan server, scheduler, dan notifier bersamaan.

### System Tray (Windows)

```powershell
task tray          # jalankan langsung dari source
task build-tray    # hasil: bin\gomon-tray.exe (tanpa jendela console)
```

Mode tray menjalankan service yang sama (monitor, scheduler, notifier, metrics) dengan HTTP terikat ke `127.0.0.1` bila `HOST` tidak diisi, jadi port tidak terbuka ke jaringan. Menu tray menampilkan ringkasan monitor (`up/down/total`), ringkasan OS metrics (CPU/RAM/disk), tombol **Buka Dashboard** (membuka `http://127.0.0.1:8090` di browser), dan **Keluar**. Di taskbar utama (kiri area tray) ada teks overlay `CPU 24% | RAM 68% | SSD 42%` yang diperbarui tiap `METRICS_INTERVAL`; nilai SSD adalah persentase waktu disk sibuk dari delta `ReadTime`/`WriteTime`. Incident baru yang terbuka memunculkan toast Windows; incident yang sudah terbuka saat tray mulai hanya ditampilkan di status. Log tray ditulis ke `%AppData%\gomon\tray.log`.

Autostart saat login (tanpa console):

```powershell
task build-tray
.\bin\gomon-tray.exe --install-startup    # daftarkan exe saat ini di HKCU Run
.\bin\gomon-tray.exe --uninstall-startup  # lepas dari startup
```

Binary tray membaca `.env` dari folder exe, parent folder exe, lalu working directory; jadi `bin\gomon-tray.exe` menemukan `.env` di root project. Environment variable yang sudah ada tidak ditimpa. Hanya satu instance tray yang boleh berjalan (named mutex `Local\GomonTray`); instance kedua keluar dan menampilkan toast. Bila exe dipindah, jalankan `--install-startup` lagi.

## Konfigurasi

Semua opsional selain `DATABASE_URL`; kosong berarti memakai default di `internal/config/config.go`. File `.env` dibaca oleh `scripts/dev.ps1` (dipakai `task`) dan binary tray saat start; `cmd/server` yang dijalankan langsung memakai environment proses.

| Variable | Default | Keterangan |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Alamat bind HTTP; mode tray memakai `127.0.0.1` bila `HOST` tidak diisi |
| `PORT` | `8090` | Port HTTP server |
| `GIN_MODE` | `debug` | `debug`/`release`/`test` |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/go_template?sslmode=disable` | DSN PostgreSQL |
| `TELEGRAM_BOT_TOKEN` | kosong (nonaktif) | Token bot Telegram |
| `TELEGRAM_CHAT_ID` | kosong (nonaktif) | Tujuan pesan Telegram |
| `SMTP_HOST` | kosong (nonaktif) | Host SMTP |
| `SMTP_PORT` | `587` | Port SMTP |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | kosong | Kredensial SMTP |
| `SMTP_FROM` | kosong | Pengirim email |
| `SMTP_TO` | kosong | Penerima, pisahkan dengan koma |
| `METRICS_INTERVAL` | `3s` | Interval sampling OS metrics, minimal `1s` |

## Endpoint

```text
GET    /healthz
GET    /                    Dashboard HTML
GET    /v1/dashboard        Statistik + daftar monitor + incident terakhir
POST   /v1/monitors
GET    /v1/monitors
GET    /v1/monitors/:id
PATCH  /v1/monitors/:id
GET    /v1/monitors/:id/history?hours=168  Riwayat per jam (1-720 jam)
DELETE /v1/monitors/:id
GET    /v1/metrics          Snapshot OS metrics lengkap
GET    /v1/metrics/cpu
GET    /v1/metrics/memory
GET    /v1/metrics/disk
GET    /v1/metrics/network
GET    /v1/metrics/system
```

Contoh menambah monitor:

```powershell
Invoke-RestMethod -Method Post -Uri http://localhost:8090/v1/monitors `
  -ContentType "application/json" `
  -Body '{"name":"Website Saya","url":"https://domainkamu.com"}'
```

Default monitor baru: method `GET`, interval 60 detik, timeout 10 detik, expected status 200, enabled, notif Telegram aktif, notif email nonaktif. Hanya GET/HEAD dan URL http/https. Maksimal 50 monitor terdaftar; yang ke-51 ditolak dengan `409`.

## OS Metrics

Collector berjalan di dalam proses (library `gopsutil/v4`), khusus metrics mesin lokal. Sampler mengambil semua domain secara paralel tiap `METRICS_INTERVAL`; request API hanya membaca snapshot terakhir di memori (tidak melakukan sampling ulang). Sampel pertama diambil sinkron saat boot. Jika satu domain gagal, domain itu bernilai `null` dan domain lain tetap terisi.

| Domain | Metrics |
| --- | --- |
| CPU | `usage_percent` (delta counter antar sampel), `per_core_percent`, `logical_cores`, `physical_cores`, `model`, `load_avg` (null di Windows) |
| Memory | total/used/available/free bytes, `cached_bytes` (null bila tidak tersedia), `usage_percent`, `swap` (null bila tidak didukung) |
| Disk | `partitions` (device, mountpoint, fstype, total/used/free, usage_percent) dan `io` terpisah (read/write bytes kumulatif + bytes per detik) |
| Network | per interface: nama, `up`, bytes/packets kumulatif, throughput RX/TX bytes per detik |
| System | hostname, OS, platform, versi, arsitektur, uptime, boot time, info runtime Go |

CPU dan throughput dihitung dari selisih dua sampel. Pada sampel pertama (atau saat counter reset/interface baru), nilai throughput/usage bernilai `null` — tidak pernah memakai counter kumulatif sebagai throughput. Counter reset menghasilkan `null` untuk interval tersebut.

Contoh `GET /v1/metrics`:

```json
{
  "timestamp": "2026-12-30T10:00:05Z",
  "cpu": {
    "usage_percent": 12.5,
    "per_core_percent": [10.0, 15.0],
    "logical_cores": 4,
    "physical_cores": 2,
    "model": "Intel(R) Core(TM) i5",
    "load_avg": null
  },
  "memory": {
    "total_bytes": 17055166464,
    "used_bytes": 11993219072,
    "available_bytes": 5061947392,
    "free_bytes": 5061947392,
    "cached_bytes": null,
    "usage_percent": 70,
    "swap": { "total_bytes": 12884901888, "used_bytes": 1208020992, "free_bytes": 11676880896, "usage_percent": 9.4 }
  },
  "disk": {
    "partitions": [
      { "device": "C:", "mountpoint": "C:", "fstype": "NTFS", "total_bytes": 345250983936, "used_bytes": 216716226560, "free_bytes": 128534757376, "usage_percent": 62.77 }
    ],
    "io": [
      { "device": "C:", "read_bytes": 27450481664, "write_bytes": 14534566912, "read_bytes_per_sec": 0, "write_bytes_per_sec": 1024.5, "busy_percent": 7.2 }
    ]
  },
  "network": {
    "interfaces": [
      { "name": "Wi-Fi", "up": true, "bytes_recv": 3343560029, "bytes_sent": 331287154, "packets_recv": 2286782, "packets_sent": 1186305, "recv_bytes_per_sec": 348.06, "sent_bytes_per_sec": 0 }
    ]
  },
  "system": {
    "hostname": "DESKTOP-X", "os": "windows", "platform": "Microsoft Windows 10 Pro", "platform_version": "22H2",
    "kernel_version": "10.0.19045", "architecture": "x86_64", "uptime_seconds": 18846, "boot_time": "2026-12-30T04:31:02Z",
    "go_version": "go1.27.1", "go_os": "windows", "go_arch": "amd64", "num_cpu": 4, "gomaxprocs": 4
  }
}
```

Endpoint per domain (`/v1/metrics/cpu`, `/memory`, `/disk`, `/network`, `/system`) mengembalikan `{"timestamp": ..., "<domain>": {...}}`; bila domain tidak tersedia saat snapshot terakhir, status `503` dengan `{"error": "<domain> metrics unavailable"}`.

Halaman **GoMetrics** di dashboard (`/`) menampilkan snapshot tersebut (CPU + per-core, memory + swap, kapasitas dan I/O disk, interface network, info system) dan auto-refresh mengikuti `X-Metrics-Interval` dari server (default 3 detik) selama halaman aktif.

Smart polling:

- Tray membaca snapshot metrics dari memori tiap `METRICS_INTERVAL`; status monitor dari DB hanya di-poll tiap 15 detik dan langsung di-refresh saat scheduler mengirim event transisi.
- Dashboard memakai recursive `setTimeout` dengan backoff saat gagal (maksimal 30 detik), jitter ±15%, timeout request 5 detik, dan `AbortController` untuk membatalkan request lama.
- Polling berhenti saat tab hidden atau halaman tidak aktif, lalu refresh langsung saat tab kembali terlihat atau halaman dibuka.
- Respons `/v1/metrics` dan endpoint per-domain menyertakan header `X-Metrics-Interval` (milidetik).

Batasan Windows:

- `load_avg` selalu `null` (Windows tidak menyediakan load average native).
- `cached_bytes` `null` (gopsutil tidak mengekspos cached memory di Windows).
- `swap` memakai performance counter Paging File; bila counter tidak tersedia nilainya `null`.
- Disk I/O di Windows dilaporkan per drive letter (`C:`, `D:`) dan bisa tidak tersedia pada drive virtual/Windows Server tertentu; kapasitas partisi tetap dilaporkan. `busy_percent` dihitung dari delta `ReadTime`/`WriteTime` (milidetik, opt-in gopsutil) dan bernilai `null` pada sampel pertama atau bila counter reset.
- `physical_cores`, `model`, atau status interface bisa kosong/null di lingkungan virtualisasi.
- Metrics hanya disimpan di memori (snapshot terakhir), tidak ada histori/persistensi metrics OS.

## Perintah

| Perintah | Fungsi |
| --- | --- |
| `task fmt` | `gofmt -w .` |
| `task check` | `gofmt -l`, `go vet`, `go test -count=1`, `go build` |
| `task migrate` | Menjalankan `migrations/*.sql` berurutan |
| `task seed` | Tidak ada data contoh; monitor ditambahkan dari dashboard/API |
| `task dev` | `go run ./cmd/server` |
| `task tray` | `go run ./cmd/tray` (system tray, HTTP localhost) |
| `task build-tray` | Build `bin\gomon-tray.exe` tanpa console (`-H=windowsgui`) |
| `task all` | `fmt`, `check`, `migrate` |

## Testing

```powershell
task check
```

Tes memakai fake repository/service dan `httptest`, tidak butuh PostgreSQL: handler monitor/dashboard, validasi dan batas 50 monitor di service, checker (up/down/timeout/redirect/SSL), scheduler (incident sekali buka, resolve, expiry SSL), notifier (flag per monitor, Telegram via server palsu, format email), kalkulasi CPU/throughput, collector metrics (fake source + integration Windows), handler dan route metrics, halaman dashboard, konfigurasi interval/HOST, serta format status/incident tray.

## Batasan

- Tidak ada auth. Dashboard dan API terbuka untuk siapa pun yang bisa mencapai port server; jangan expose ke internet.
- `checks` dihapus otomatis setelah 30 hari (retensi jalan saat boot, lalu tiap 24 jam).
- SSL hanya dipantau masa berlakunya; kegagalan SSL tidak mengubah status up/down.
- Satu kegagalan langsung membuka incident dan mengirim alert; belum ada threshold kegagalan berurutan.
- Pengiriman Telegram/email ke layanan nyata belum diverifikasi dengan kredensial asli.
- OS metrics hanya untuk mesin lokal (bukan remote/multi-server), tanpa histori/persistensi.
- Mode tray memakai named mutex `Local\GomonTray`; instance kedua keluar dan menampilkan toast. Toast hanya untuk incident terbuka yang baru terdeteksi selama tray berjalan.
- Overlay teks taskbar hanya untuk taskbar horizontal utama (`Shell_TrayWnd`); taskbar vertikal, taskbar monitor sekunder, dan aplikasi fullscreen eksklusif tidak ditangani.
