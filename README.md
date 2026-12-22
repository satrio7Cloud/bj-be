# Biro Jasa API

Proyek ini adalah backend REST API untuk sistem **Biro Jasa** (Perpanjangan STNK, Pengurusan Surat Kendaraan, Cetak KTL, dll), dibangun menggunakan **Golang** dengan arsitektur **Domain-Driven Design (DDD)**.

## 🚀 Teknologi Utama
- **Framework**: [Fiber v2](https://gofiber.io/)
- **Database**: SQL Server (GORM)
- **Caching**: Redis
- **Storage**: MinIO (S3-compatible Object Storage)
- **Autentikasi**: JWT (JSON Web Token)
- **Hashing**: Argon2id
- **Payment Gateway**: Midtrans (Snap) + QRIS dinamis
- **Ekspedisi**: Biteship API
- **Dokumentasi**: Swagger / OpenAPI

---

## 📁 Struktur Proyek (DDD)

```text
📦 BE
 ┣ 📂 api                     # Spesifikasi OpenAPI (openapi.yaml)
 ┣ 📂 cmd
 ┃ ┗ 📂 server
 ┃   ┗ 📜 main.go             # Entry point aplikasi (wiring dependency)
 ┣ 📂 docs                    # Hasil generate Swagger API Docs
 ┣ 📂 internal
 ┃ ┣ 📂 config                # Loader environment (.env)
 ┃ ┣ 📂 constants             # Konstanta status order & response message
 ┃ ┣ 📂 database              # Koneksi dan inisialisasi SQL Server
 ┃ ┣ 📂 di                    # Dependency Injection (Container)
 ┃ ┣ 📂 domain                # 18 modul bisnis DDD (lihat tabel di bawah)
 ┃ ┣ 📂 pkg                   # Driver eksternal (MinIO, Redis, QRIS generator)
 ┃ ┣ 📂 routes                # Registrasi seluruh endpoint
 ┃ ┣ 📂 shared                # Cache & Storage service lintas domain
 ┃ ┗ 📂 utils                 # Helper (error handler, password, midtrans, time, validation)
 ┣ 📂 middleware              # Auth, CORS, limiter, logging
 ┣ 📜 .env
 ┣ 📜 .env.example
 ┣ 📜 docker-compose.yml
 ┣ 📜 docker-compose.staging.yml
 ┣ 📜 Dockerfile
 ┣ 📜 go.mod
 ┗ 📜 README.md
```

### Daftar Modul Domain (18 Modul)

Setiap modul mengikuti pola DDD: `dto/` → `entity/` → `repository/` → `usecase/` → `handler/` → `routes/`.

| # | Modul (folder) | Fungsi Utama |
|---|----------------|--------------|
| 1  | `biteship`       | Wrapper API Biteship (cek tarif, list kurir, buat order, tracking) |
| 2  | `brand`          | Master merek kendaraan |
| 3  | `company`        | Profil kantor / cabang (di-cache via Redis) |
| 4  | `courier`        | Cache lokal layanan kurir hasil sinkronisasi Biteship |
| 5  | `customer`       | Data pelanggan |
| 6  | `dashboard`      | Metrik, chart, aktivitas terbaru, daftar order terbaru |
| 7  | `deliverymethod` | Master metode pengantaran (pickup / return, self / courier) |
| 8  | `document`       | Dokumen pendukung order (KTP, STNK, BPKB, dsb.) |
| 9  | `invoice`        | Invoice order & KTL |
| 10 | `model`          | Master model kendaraan |
| 11 | `notification`   | Notifikasi & scheduler cron |
| 12 | `order`          | Order perpanjangan STNK & Order KTL (Cetak KTL) |
| 13 | `orderlog`       | Log perubahan status order |
| 14 | `payment`        | Integrasi Midtrans (Snap) + QRIS dinamis |
| 15 | `service`        | Master layanan biro jasa |
| 16 | `shipping`       | Manajemen pengiriman terkait order (via Biteship) |
| 17 | `user`           | Admin & autentikasi |
| 18 | `vehicle`        | Data kendaraan pelanggan |

---

## 🛠️ Persiapan Lingkungan (Setup)

### 1. Konfigurasi `.env`
Salin `.env.example` menjadi `.env`, lalu isi kredensial berikut:

```env
# Application
APP_PORT=3000
APP_ENV=development
GORM_DEBUG=false

# SQL Server
DB_HOST=
DB_PORT=1434
DB_USER=
DB_PASSWORD=
DB_NAME=bj_db

# JWT
JWT_SECRET=
# Masa berlaku JWT dalam jam (default 24)
JWT_TTL_HOURS=24

# Auth Cookie, CORS & Swagger
# Nama cookie HttpOnly sesi admin (default admin_token)
AUTH_COOKIE_NAME=admin_token
# Wajib true di production (HTTPS). Default mengikuti APP_ENV=production.
COOKIE_SECURE=false
# Origin frontend yang diizinkan (pisahkan koma, tanpa trailing slash)
CORS_ALLOWED_ORIGINS=http://localhost:5174,http://127.0.0.1:5174
# Swagger /docs (default nonaktif saat APP_ENV=production)
ENABLE_SWAGGER=true

# Redis
REDIS_HOST=
REDIS_PORT=
REDIS_PASSWORD=

# MinIO
MINIO_ENDPOINT=
MINIO_ACCESS_KEY=
MINIO_SECRET_KEY=
MINIO_BUCKET_NAME=
MINIO_USE_SSL=false

# Midtrans (Payment Gateway)
MIDTRANS_MERCHANT_ID=
MIDTRANS_CLIENT_KEY=
MIDTRANS_SERVER_KEY=
MIDTRANS_ENV=sandbox

# Cron Scheduler Notifikasi
CRON_SCHEDULE_NOTIFICATION=

# Biteship (Ekspedisi)
BITESHIP_API_KEY=
BITESHIP_BASE_URL=
BITESHIP_DEFAULT_COURIERS=
BITESHIP_ORIGIN_POSTAL_CODE=
BITESHIP_DEFAULT_ITEM_NAME=
BITESHIP_DEFAULT_ITEM_WEIGHT=
BITESHIP_DEFAULT_ITEM_VALUE=

# Kantor (Profil Default)
OFFICE_NAME=
OFFICE_ADDRESS=
OFFICE_POSTAL_CODE=
OFFICE_PHONE=
OFFICE_CONTACT_PERSON=
OFFICE_OPERATIONAL_HOURS=
```

### 2. Menjalankan Infrastruktur Dasar (Docker)
Sistem bergantung pada **SQL Server**, **Redis**, dan **MinIO**. Gunakan `docker-compose` agar proses setup konsisten:

```bash
docker-compose up -d bj_sql_server bj_redis bj_minio
```

- **SQL Server** berjalan di port `1434`
- **Redis** berjalan di port `6379`
- **MinIO** berjalan di port `9000` (Console Web di port `9001`)

---

## Menjalankan Aplikasi

```bash
go mod tidy
go run ./cmd/server
```

*(Opsional)* Jalankan backend beserta seluruh service via Docker:
```bash
docker-compose up --build -d
```

Jika berhasil, terminal akan menampilkan:
> `Berhasil terhubung ke database bj_db`  
> `Server dijalankan di port 3000...`

---

## Dokumentasi API (Swagger)

Setelah aplikasi berjalan, buka browser dan akses:

**http://localhost:3000/docs**

Jika ada penambahan atau perubahan endpoint, regenerate folder `docs/`:
```bash
go run github.com/swaggo/swag/cmd/swag@latest init -g cmd/server/main.go
```
