# AGENTS.md

Dokumen ini menjadi panduan bagi AI agent dan contributor saat bekerja pada repository Small ERP.

## 1. Tujuan Project

Small ERP adalah backend REST monolitik untuk mengelola:

- pengguna, role, dan permission
- produk, kategori, unit, pelanggan, dan supplier
- purchase order dan goods receipt
- inventory dan stock movement
- sales order dan delivery
- journal entry, accounts payable, accounts receivable, payment
- opening balance dan laporan keuangan
- audit log

## 2. Struktur Utama

- `cmd/server/main.go`: entry point aplikasi dan lifecycle server.
- `internal/config`: pembacaan environment variable.
- `internal/database`: PostgreSQL pool dan readiness check.
- `internal/router`: pendefinisian route HTTP dan middleware.
- `internal/handler`: parsing request, validasi HTTP, dan response.
- `internal/repository`: query database dan transaksi bisnis.
- `internal/model`: model request, response, dan domain.
- `internal/middleware`: authentication, authorization, audit, logging, CORS, dan recovery.
- `migrations`: schema dan seed database.
- `tests/integration`: integration test API.
- `tests/smoke`: smoke test deployment.
- `postman`: collection Postman.
- `action_plan`: requirement dan catatan implementasi fitur.
- `CHANGELOG.md`: riwayat semua perubahan proyek.

## 3. Aturan Perubahan

- Pertahankan pemisahan `handler -> repository -> database`.
- Jangan menaruh query PostgreSQL kompleks langsung di handler.
- Gunakan database transaction untuk operasi yang mengubah beberapa tabel.
- Pastikan status workflow dan referensi unik dipertahankan oleh validasi aplikasi serta constraint database.
- Gunakan response format dan helper yang sudah ada di `internal/model`.
- Jangan menambahkan credential nyata ke source code atau dokumentasi.
- Jangan menyimpan file hasil build di root repository.
- Perubahan migration harus berupa file baru dengan pola `NNNNNN_deskripsi.up.sql` dan `NNNNNN_deskripsi.down.sql`.
- Update [CHANGELOG.md](CHANGELOG.md) untuk setiap perubahan fitur, bug fix, dokumentasi, infrastructure, atau testing.

## 4. Konvensi Implementasi

### Go

- Ikuti format Go standard dengan `gofmt`.
- Gunakan nama fungsi dan variabel yang jelas.
- Gunakan `context.Context` pada operasi database.
- Jangan mengabaikan error yang memengaruhi integritas data.
- Gunakan transaction dan `Rollback` untuk proses domain yang atomik.
- Hindari log sukses yang menyembunyikan kegagalan audit atau proses pendukung.

### API

- Base route: `/api/v1`.
- Route publik utama: `/health` dan `/api/v1/auth/*`.
- Route bisnis dilindungi JWT dan permission RBAC.
- Jangan mengubah response shape secara sembarang.
- Gunakan status HTTP yang sesuai: `400`, `401`, `403`, `404`, `409`, `500`.

### Database

- Gunakan migration, bukan perubahan skema manual permanen.
- Tabel aplikasi ERP berada di schema `erp`; tabel HRIS berada di schema `hr`; jangan membuat tabel aplikasi baru di schema `public` (schema `public` hanya untuk objek sistem/extension dan `schema_migrations`).
- Migration baru wajib menulis nama schema secara eksplisit (mis. `erp.products`, `hr.workers`) dan tidak boleh mengandalkan `search_path`; koneksi aplikasi memakai `DB_SEARCH_PATH` default `erp,public` untuk kompatibilitas query existing.
- Gunakan foreign key, check constraint, unique constraint, dan index sesuai kebutuhan.
- Lindungi counter dan nomor dokumen dari race condition.
- Gunakan locking atau sequence untuk transaksi kritis.
- Pastikan operasi inventory dan finance tetap konsisten saat terjadi kegagalan.

## 5. Perintah Verifikasi

```bash
# Unit test
go test ./... -count=1

# Build
go build ./cmd/server

# Docker validation
cp .env.example .env
docker compose up --build -d
docker compose ps
docker compose logs app

# Smoke test
BASE_URL=http://localhost:8080 go test ./tests/smoke/... -v -tags=smoke -count=1

# Integration test
BASE_URL=http://localhost:8080 go test ./tests/integration/... -v -tags=integration -count=1
```

Jalankan verifikasi sekecil mungkin yang mencakup perubahan. Untuk perubahan lintas modul atau transaksi, jalankan unit test, build, dan smoke test.

## 6. Checklist Sebelum Menyelesaikan Update

- [x] Perubahan selesai dan scoped dengan tepat.
- [x] Tidak ada credential atau secret baru.
- [x] `gofmt` sudah dijalankan jika ada file Go (tidak berlaku: tidak ada file Go yang berubah).
- [x] Unit test dan build sudah dijalankan.
- [x] Migration baru dapat dijalankan `up` dan `down` (tidak berlaku: tidak ada migration yang ditambahkan atau diubah).
- [x] Smoke atau integration test dijalankan bila perlu (keduanya dijalankan dan lulus).
- [x] README diperbarui jika API atau setup berubah (tidak berlaku: API dan setup tidak berubah).
- [x] `CHANGELOG.md` diperbarui.
- [x] Container atau binary evaluasi dibersihkan.
- [x] Git diff telah ditinjau.

## 7. Cara Mendokumentasikan Perubahan

Setiap update harus menambah satu entry terbaru di bagian `Unreleased` pada [CHANGELOG.md](CHANGELOG.md).

Format ringkas:

```markdown
### YYYY-MM-DD — Judul perubahan

- [Added/Changed/Fixed/Removed/Security/Validation]
- File yang terpengaruh.
- Dampak dan cara verifikasi.
- Keterbatasan atau catatan lanjutan, jika ada.
```

Jangan mengisi changelog yang belum diverifikasi. Jika test gagal, catat kegagalan dan tindak lanjutnya.

## 8. Catatan Teknis Saat Ini

- Audit log belum memiliki migration bernomor yang dijalankan oleh Compose.
- Gunakan port alternatif saat port default `8080` sedang dipakai.
- Nomor PO, SO, GR, dan JE perlu diganti dengan pendekatan yang aman dari collision.
- Delivery dan goods receipt perlu locking serta constraint duplicate yang lebih kuat.
- Refresh token saat ini memakai cookie HttpOnly dan secret turunan, tetapi belum memiliki persistence/server-side revocation.
- Laporan balance sheet salah menerapkan filter `as_of_date`: jurnal setelah tanggal laporan masih ikut dihitung.

