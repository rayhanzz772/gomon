# Task: Implement GoMetrics OS Metrics Monitoring

Saya ingin melanjutkan pengembangan project **GoMetrics** dengan menambahkan fitur Operating System (OS) Metrics Monitoring.

## 1. Project Context

GoMetrics merupakan self-hosted infrastructure monitoring application.

Untuk tahap ini, aplikasi hanya berjalan pada mesin lokal (Windows) dan bertugas mengambil informasi resource dari operating system tempat aplikasi dijalankan.

**PENTING:**
- Saya sudah memiliki arsitektur dan struktur project sendiri.
- Jangan membuat ulang arsitektur atau menginisialisasi project dari nol.
- Jangan mengganti framework, database, ORM, maupun teknologi yang sudah digunakan.
- Jangan memaksakan penggunaan Gin, PostgreSQL, Redis, atau teknologi tertentu.
- Pelajari implementasi yang sudah ada sebelum membuat perubahan.
- Ikuti coding conventions, naming conventions, error handling, dan patterns yang berlaku di project.
- Hindari refactoring modul lain yang tidak berkaitan dengan task ini.

## 2. Scope of Implementation

Implementasikan OS Metrics Collector yang mampu mengambil informasi sistem berikut:

### A. CPU Metrics
- CPU utilization percentage.
- Logical CPU cores.
- Physical CPU cores jika tersedia.
- CPU model/brand jika tersedia.
- Per-core utilization jika memungkinkan.
- CPU load average hanya jika didukung OS.

### B. Memory Metrics
- Total RAM.
- Used RAM.
- Available RAM.
- Free RAM.
- Cached memory jika tersedia.
- Memory utilization percentage.
- Swap total, used, dan free jika didukung OS.

### C. Disk / SSD Metrics
- Disk partitions.
- Filesystem.
- Mount point.
- Total capacity.
- Used capacity.
- Free capacity.
- Disk utilization percentage.
- Disk read/write statistics jika tersedia.
- Disk I/O throughput jika memungkinkan.

Bedakan antara disk capacity metrics dan disk I/O metrics. Jangan menganggap keduanya sebagai informasi yang sama.

### D. Network Metrics
- Network interfaces.
- Interface name.
- Bytes received.
- Bytes sent.
- Packets received/sent jika tersedia.
- Network throughput (RX/TX bytes per second).
- Interface status jika tersedia.

### E. System Information
- Hostname.
- Operating system.
- OS version.
- Architecture.
- System uptime.
- Boot time.
- CPU information.
- Application runtime information jika relevan.

## 3. Windows Compatibility

Target utama saat ini adalah Windows.

Pastikan seluruh collector bekerja dengan baik di Windows.

Ketentuan:
- Gunakan library atau system APIs yang sesuai dengan operating system.
- Jangan mengasumsikan struktur filesystem Linux seperti `/proc/stat`, `/proc/meminfo`, atau `/sys`.
- Jangan menggunakan Linux-only commands.
- Perhatikan perbedaan filesystem, drive letter, dan disk partition di Windows.
- Tangani permission errors dan unavailable metrics secara graceful.
- Jangan menganggap semua informasi hardware tersedia melalui virtualized environment.

Jika ada metric yang tidak tersedia di Windows, kembalikan status unavailable atau null sesuai konvensi project. Jangan menghasilkan angka palsu.

## 4. CPU Sampling & Network Throughput

Beberapa metrics memerlukan pengukuran berdasarkan interval waktu.

Implementasikan mekanisme sampling yang benar:

- CPU utilization harus dihitung berdasarkan interval sampling yang valid.
- Network throughput dihitung dari selisih cumulative bytes received/sent dibagi elapsed time.
- Hindari pembagian dengan nol.
- Tangani counter reset dan perubahan network interface.
- Pastikan sampling tidak memblokir HTTP request.
- Hindari menjalankan collector berulang kali tanpa kontrol.
- Gunakan context cancellation jika sesuai dengan pola project.

Jangan mengembalikan throughput berdasarkan cumulative byte counter secara langsung.

## 5. API Requirements

Pelajari routing dan API response conventions yang sudah ada.

Tambahkan endpoint untuk:

- Mengambil snapshot OS metrics.
- Mengambil CPU metrics.
- Mengambil memory metrics.
- Mengambil disk metrics.
- Mengambil network metrics.
- Mengambil system information.

Sesuaikan endpoint naming dan response envelope dengan konvensi project yang sudah ada.

Response harus memiliki struktur konsisten dan timestamp pengambilan data.

Pastikan API tidak melakukan pengambilan metrics yang berat secara berulang pada setiap request jika data dapat diperoleh dari collector yang berjalan terjadwal.

## 6. Collector Architecture

Pisahkan tanggung jawab berdasarkan domain metrics.

Minimal, pertimbangkan pemisahan:

- CPU Collector
- Memory Collector
- Disk Collector
- Network Collector
- System Information Collector

Hindari membuat satu fungsi besar yang menangani seluruh pengambilan metrics.

Gunakan abstraction hanya jika memang diperlukan dan sesuai dengan pola arsitektur yang sudah ada.

Pastikan satu collector yang gagal tidak otomatis menyebabkan seluruh metrics lainnya gagal dikumpulkan.

## 7. Performance & Reliability

Perhatikan hal-hal berikut:

- Tidak menyebabkan memory leak.
- Tidak membuat goroutine berjalan tanpa batas.
- Tidak melakukan polling terlalu agresif.
- Menghindari unnecessary allocations.
- Memiliki timeout atau cancellation yang sesuai.
- Memiliki error handling yang jelas.
- Aman ketika beberapa request API datang bersamaan.
- Tidak mengunci seluruh collector hanya karena satu proses sampling.
- Hindari penggunaan global mutable state tanpa sinkronisasi.

## 8. Testing Requirements

Buat automated tests untuk:

- CPU metrics collection.
- Memory metrics collection.
- Disk metrics collection.
- Network metrics collection.
- Network throughput calculation.
- CPU sampling calculation.
- Error handling.
- Concurrent API requests.

Prioritaskan unit testing untuk perhitungan dan integration testing untuk pengambilan metrics OS.

Jalankan test suite yang relevan dan perbaiki seluruh regression yang disebabkan oleh implementasi.

## 9. Implementation Workflow

Ikuti tahapan berikut:

**Step 1 – Codebase Audit**
- Pelajari project structure.
- Identifikasi entry point, routing, service, repository, dan dependency injection.
- Pelajari existing API response format.
- Identifikasi library yang sudah tersedia.
- Identifikasi modul yang dapat digunakan kembali.

**Step 2 – Technical Design**
- Tentukan pendekatan implementasi berdasarkan arsitektur existing.
- Tentukan collector lifecycle.
- Tentukan sampling interval.
- Tentukan data structures dan API contracts.
- Identifikasi keterbatasan Windows.

**Step 3 – Implementation**
- Implementasikan collector.
- Integrasikan ke aplikasi.
- Tambahkan API endpoints.
- Tambahkan konfigurasi sampling interval.
- Pastikan tidak merusak fitur existing.

**Step 4 – Testing**
- Jalankan automated tests.
- Lakukan pengujian pada Windows.
- Validasi hasil CPU, RAM, disk, dan network dengan Windows Task Manager atau Performance Monitor.
- Uji concurrency dan error scenarios.

**Step 5 – Documentation**
Dokumentasikan:
- Metrics yang berhasil dikumpulkan.
- Metrics yang tidak tersedia.
- Sampling mechanism.
- API endpoints.
- Configuration.
- Known limitations.

## 10. Out of Scope

JANGAN mengimplementasikan hal-hal berikut pada tahap ini:

- Remote monitoring.
- Standalone monitoring agent.
- Multi-server monitoring.
- SSH-based monitoring.
- Distributed metrics ingestion.
- Kubernetes monitoring.
- Docker container metrics.
- SSD SMART health monitoring.
- Temperature monitoring.
- Notification system.
- Grafana integration.

Fokus hanya pada OS-level metrics dari mesin Windows tempat GoMetrics dijalankan.

## 11. Final Deliverables

Setelah implementasi selesai, berikan:

1. Ringkasan hasil audit codebase.
2. Technical design yang dipilih.
3. Daftar file yang dibuat dan diubah.
4. Penjelasan implementasi masing-masing collector.
5. API endpoint dan contoh response.
6. Hasil automated testing.
7. Hasil validasi pada Windows.
8. Known limitations dan rekomendasi pengembangan berikutnya.

**Final Instruction:**

Jangan langsung melakukan perubahan kode sebelum memahami arsitektur existing. Jangan mengarang struktur project. Jangan membuat implementasi yang hanya terlihat berhasil tetapi menghasilkan metrics yang tidak akurat.

Prioritaskan correctness, maintainability, Windows compatibility, dan resource efficiency.

Implementasikan fitur secara bertahap dan pastikan setiap tahap tetap kompatibel dengan project existing.