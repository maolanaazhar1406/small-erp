# Rencana Integrasi HRIS ke Small ERP
## Selaras TalentaFlow HRIS — Fokus Web Access

> **Tanggal:** 2026-12-31
> **Status:** Draft untuk keputusan arsitektur
> **Scope:** Evaluasi SSO, gap analysis fitur HR, arsitektur target, dan roadmap implementasi
> **Referensi utama:** seluruh dokumen di `../talentaflow-hris/` (`BLUEPRINT.md`, `AGENTS.md`, `TODO.md`, `README.md`, `CHANGELOG.md`)
>
> **Keputusan scope akses:** **Web-only untuk tahap ini.** Mobile app native, mode offline mobile, background GPS, dan push notification mobile (FCM/APNs) **tidak termasuk**. Semua peran menggunakan web console / web ESS melalui browser. Bagian `Mobile ESS` pada blueprint TalentaFlow diadaptasi menjadi **Web ESS**.

---

## 1. Ringkasan Eksekutif

**Rekomendasi utama: jangan menjadikan SSO sebagai mekanisme integrasi utama.**

Bangun HRIS sebagai **bounded context / modul di dalam Small ERP (modular monolith)** yang berbagi:

- satu identitas login (`users`, JWT, refresh session),
- satu RBAC dan mekanisme permission (`roles`, `permissions`, `role_permissions`),
- satu database PostgreSQL (schema `erp` untuk ERP yang ada dan schema terpisah `hr` untuk HRIS),
- satu audit log dan pola transaksi yang sama,
- modul Finance yang sudah ada untuk posting jurnal payroll.

SSO (OIDC/SAML) hanya menyelesaikan **autentikasi**, bukan master data karyawan, otorisasi/data scope, alur approval/cuti/absensi, integrasi payroll ke jurnal, atau konsistensi data. Jika HRIS dipisah sebagai aplikasi lain dan dihubungkan hanya dengan SSO, akan terjadi duplikasi user/worker, dual RBAC, sinkronisasi rapuh, dan payroll tidak bisa atomik dengan jurnal keuangan.

SSO/OIDC baru relevan bila ada **aplikasi web eksternal** yang benar-benar terpisah (misalnya career portal publik, portal mitra, atau aplikasi lain dengan tim berbeda). Untuk seluruh HRIS yang dikelola dari ERP saat ini, cukup **satu login web dan satu sistem**.

| Opsi | Duplikasi data | Konsistensi transaksi | Kompleksitas operasional | Cocok untuk kondisi saat ini |
|---|---|---|---|---|
| **A. HRIS sebagai modul di Small ERP (web)** | Rendah | Tinggi (satu DB/transaksi) | Rendah–sedang | **Ya, direkomendasikan** |
| **B. HRIS terpisah + SSO + API sync** | Tinggi | Rendah–sedang (eventual) | Tinggi | Tidak, kecuali ada constraint organisasi/regulasi |
| **C. HRIS terpisah + IdP (Keycloak) + API/event** | Sedang–tinggi | Sedang | Tinggi | Nanti, bila HRIS harus menjadi aplikasi mandiri |

**Keselarasan dengan TalentaFlow:** seluruh modul dan functional requirement (FR) di `BLUEPRINT.md` diadopsi (Core HR, Workflow, Attendance, Leave, Payroll, Performance, ATS, Analytics), termasuk prinsip P1–P8 di `AGENTS.md`. Penyesuaian yang dilakukan hanya pada konteks implementasi: HRIS masuk ke Small ERP (Go + PostgreSQL), akses difokuskan ke web, dan beberapa keputusan teknis disesuaikan dengan kondisi ERP saat ini (lihat §4).

---

## 2. Analisis Struktur Aplikasi Saat Ini

### 2.1 Stack dan pola arsitektur

| Aspek | Kondisi saat ini |
|---|---|
| Bahasa | Go 1.26 |
| HTTP router | `chi/v5` |
| Database | PostgreSQL 16, driver `pgx/v5` |
| Migration | `golang-migrate`, file bernomor `NNNNNN_*.up.sql` / `.down.sql`, saat ini sampai `000012` |
| Auth | JWT HS256 access token (15 menit) + refresh token JWT di cookie `HttpOnly` (7 hari, path `/api/v1/auth`) |
| Password | bcrypt |
| RBAC | Tabel `roles`, `permissions`, `role_permissions`; satu `role_id` per user |
| Arsitektur | REST monolitik: `handler -> repository -> database` |
| Audit | Middleware audit untuk request non-GET, disimpan async ke `audit_logs` |
| Container | Docker Compose: app, PostgreSQL, migrate |
| Testing | Unit test, smoke test, integration test API |
| Frontend web | Tidak ada di repositori backend ini; CORS mengarah ke `http://localhost:5173`, menandakan ada web client terpisah |

### 2.2 Modul yang sudah tersedia

| Modul | Isi utama | Relevansi untuk HRIS |
|---|---|---|
| Auth & User Management | Login, refresh, logout, CRUD user, role, permission | **Reuse langsung** untuk login web dan RBAC HRIS |
| Master Data | Produk, kategori, unit, customer, supplier, gudang | Tidak relevan langsung |
| Procurement | PO, goods receipt, purchase return | Tidak relevan langsung |
| Inventory | Stok, pergerakan stok, opening stock, adjustment | Tidak relevan langsung (opsional untuk aset onboarding) |
| Sales | Sales order, delivery, sales return | Tidak relevan langsung |
| Finance & Accounting | COA, journal entry, opening balance, AP, AR, payment + approval, tax rate PPN, bank account di COA, laporan keuangan | **Reuse untuk posting payroll, pembayaran gaji, dan laporan biaya SDM** |
| Reporting | Laporan sales, purchase, inventory, AP/AR, cash flow, P&L, balance sheet, retur | **Reuse pola report** untuk HR analytics |
| Audit | `audit_logs` untuk request mutasi | **Perlu diperluas** untuk audit domain HR (before/after, PII) |

### 2.3 RBAC dan autentikasi — temuan penting

Role bawaan saat ini: `admin`, `manager`, `staff`, `finance`, `scm`, `sales`, `hr`.

- Role `hr` saat ini **bukan role HRIS fungsional**. Berdasarkan `000012_add_business_roles.up.sql`, permission-nya hanya:
  - `users:read/create/update/delete`
  - `roles:read/create/update/delete`
  - `reports:read`
  - `audit:read`
- Artinya role `hr` bisa membuat user, mengubah role, dan berpotensi memberi dirinya role `admin` (privilege escalation). Ini harus diperbaiki sebelum modul HRIS diberi data sensitif.
- JWT membawa snapshot `permissions` dan `role`; access token berlaku 15 menit sehingga perubahan role/permission baru berlaku setelah refresh berikutnya. Refresh memuat ulang user dan permission dari database.
- Belum ada:
  - data scope (`self`, `department`, `all`),
  - multi-role per user (hanya satu `role_id`),
  - rate limiting login,
  - revocation/blacklist refresh token server-side (logout hanya menghapus cookie),
  - dukungan OIDC/SAML.
- `CORS` di-hardcode ke `http://localhost:5173`; `JWT_SECRET` memiliki fallback default; cookie refresh `Secure: false`.
- Token tidak memuat `worker_id`; penghubung user ↔ worker belum ada.

### 2.4 Data, audit, dan integrasi — temuan penting

- **Single-tenant**: belum ada `tenant_id` di tabel mana pun. Blueprint TalentaFlow dirancang multi-tenant; jangan menyalin `tenant_id` begitu saja tanpa keputusan produk.
- **Belum ada entitas HR sama sekali** di schema/migration: tidak ada tabel worker, department, job, attendance, leave, payroll, recruitment, performance.
- **`users` bukan worker**: `users` adalah akun login (username, email, password, full_name, role_id, is_active). Identitas worker (NIK, NPWP, rekening, alamat, dsb.) harus berada di tabel terpisah yang ditautkan ke `users`.
- **Audit middleware** hanya mencatat method/path/status/body (dipotong 4096 byte) dengan masking password via regex. Belum ada before/after, belum ada masking PII, dan path bersarang `/api/v1/hr/workers/12` akan terbaca resource `hr` tanpa record ID.
- **Finance** sudah mendukung double-entry journal dengan penomoran aman (`nextDocumentNumber` + advisory lock) dan menolak edit/hapus jurnal sistem. Ini modal berharga untuk payroll.
- **`tax_rates` yang ada khusus PPN** (`purchase`/`sales`/`both`), bukan tabel PPh 21/BPJS. Jangan dipaksakan untuk payroll.
- **`payments`** punya constraint `payment_type IN ('payable','receivable')` dan terikat AP/AR; disbursement payroll tidak bisa langsung memakai tabel ini tanpa perubahan desain.
- **Belum ada** message broker, workflow engine, email/notifikasi, object storage/attachment, maupun worker scheduler.

### 2.5 Implikasi untuk HRIS (web-only)

1. Fondasi auth/RBAC layak dipakai ulang, tetapi perlu hardening dan perluasan permission untuk web console dan web ESS.
2. HRIS harus ditambahkan sebagai modul baru; tidak ada fitur HR yang bisa dianggap sudah tersedia.
3. Integrasi payroll ke Finance harus satu transaksi database, bukan pemanggilan HTTP antar aplikasi.
4. Menambah HRIS tanpa perbaikan RBAC/audit akan memperbesar risiko kebocoran data sensitif (gaji, NIK, NPWP, rekening) dan pelanggaran pemisahan tugas.
5. Karena fokus **web access**, seluruh fitur dirancang sebagai API REST yang dikonsumsi web console (HR Admin/Manager/Finance/Analyst) dan web ESS (Employee), tanpa ketergantungan pada aplikasi mobile.

---

## 3. Evaluasi Pendekatan SSO

### 3.1 Apa yang diselesaikan SSO

| Kebutuhan | Diselesaikan SSO? | Catatan |
|---|---|---|
| Satu login untuk beberapa aplikasi web | Ya | SSO/OIDC menyatukan autentikasi |
| Manajemen identitas terpusat | Sebagian | Tergantung IdP dan provisioning |
| Otorisasi HRIS (role, permission, data scope) | Tidak | Tetap harus didefinisikan di aplikasi/IdP |
| Satu sumber data worker | Tidak | Butuh desain master data/API |
| Integrasi absensi/cuti ke payroll | Tidak | Butuh transaksi/alur data |
| Payroll posting ke jurnal Finance | Tidak | Butuh service/DB transaction |
| Audit terpadu | Tidak otomatis | Audit aplikasi tetap terpisah kecuali dirancang |

### 3.2 Risiko jika HRIS terpisah dan hanya dihubungkan SSO

1. **Dua sumber identitas**: user ERP vs user HRIS. Siapa yang membuat akun? Bagaimana saat worker resign? Mencegah akun tetap aktif di salah satu sistem?
2. **Dua RBAC**: role ERP (`hr`, `finance`, `manager`) dan role HRIS tidak otomatis sinkron. Mapping role lewat klaim SSO bisa berubah tiap IdP.
3. **Duplikasi data worker**: ERP butuh user untuk login; HRIS punya worker; Finance butuh data untuk payroll. Tanpa sumber tunggal, laporan headcount/payroll cost bisa berbeda.
4. **Transaksi lintas sistem**: payroll run selesai di HRIS, jurnal dibuat di ERP. Jika salah satu gagal, perlu kompensasi/outbox/retry; jauh lebih rumit daripada transaksi PostgreSQL tunggal.
5. **Konsistensi absensi/cuti/payroll**: data approved harus menjadi input final. Sinkronisasi HTTP eventual dapat menimbulkan race condition dan double posting.
6. **Operasional tambahan**: IdP (Keycloak/Authentik), database HRIS kedua, deployment, monitoring, backup, patching, sertifikat, secret.
7. **SSO bukan plug-and-play**: ERP saat ini memakai JWT HS256 internal, bukan OIDC provider. Untuk SSO tetap perlu membangun/mengoperasikan IdP dan mengubah alur login.
8. **Audit tersebar**: investigasi insiden harus menggabungkan log dua sistem.

### 3.3 Kapan SSO justru tepat

SSO/OIDC direkomendasikan bila salah satu kondisi ini berlaku (di luar scope mobile saat ini):

- ada **aplikasi web eksternal** yang berdiri sendiri dan harus login dengan akun ERP (misalnya portal karier publik, portal mitra, aplikasi lain),
- perusahaan memakai banyak aplikasi web (ERP, HRIS, CRM, email) dan ingin IdP pusat,
- HRIS dibeli/memakai SaaS yang tidak boleh digabung ke monolith.

Jika itu terjadi, implementasikan **OIDC Authorization Code + PKCE** dengan IdP seperti Keycloak/Authentik, bukan berbagi `JWT_SECRET` HS256 antar aplikasi. Detail minimal:

- issuer, audience, dan signature (JWKS/RS256) diverifikasi ketat,
- access token berumur pendek, refresh token rotation,
- klaim `sub`, `email`, `name`, dan grup/role;
- provisioning akun (JIT atau SCIM) dan deprovisioning saat worker keluar,
- logout tunggal/back-channel jika didukung,
- tetap ada RBAC aplikasi; jangan hanya percaya role dari klaim tanpa validasi.

### 3.4 Verdict

Untuk kondisi Small ERP saat ini:

> **Gunakan satu identitas dan satu sistem: tambahkan HRIS sebagai modul di Small ERP. Jangan pakai SSO untuk integrasi internal. Fokus tahap ini adalah akses web.**

Rancang batas modul dengan rapi (schema `hr`, package terpisah, service layer, kontrak event internal) agar **bila suatu saat perlu diekstrak menjadi service mandiri**, ekstraksi bisa dilakukan tanpa menulis ulang domain. SSO/OIDC ditambahkan pada fase ketika aplikasi web eksternal benar-benar dibutuhkan.

---

## 4. Kesesuaian dengan Dokumen TalentaFlow

### 4.1 Dokumen yang diadopsi

| Dokumen TalentaFlow | Yang diadopsi ke rencana ini |
|---|---|
| `BLUEPRINT.md` | Visi & target pengguna; arsitektur modul; seluruh FR (FR-CHR, FR-ATT, FR-LV, FR-PAY, FR-PERF, FR-ATS, FR-AN) beserta prioritas; alur bisnis; model data & aturan integritas (effective-dated, append-only, immutable); kontrak API & event; RBAC & scope; NFR; roadmap 5 fase; risiko & mitigasi |
| `AGENTS.md` | Prinsip arsitektur P1–P8; pemetaan agent/bounded context ke package HRIS; alur bisnis wajib; migration rules; testing & quality gates; aturan kontrak API/event; audit & keamanan; checklist PR |
| `TODO.md` | Backlog per fase, status, prioritas P0–P3, dan keputusan arsitektur terbuka |
| `README.md` | Ringkasan modul, prinsip utama, dan struktur dokumen |
| `CHANGELOG.md` | Status dokumentasi v0.1 (Draft) dan riwayat perubahan |

### 4.2 Penyesuaian untuk Small ERP dan web-only

| TalentaFlow HRIS | Rencana Small ERP | Alasan |
|---|---|---|
| Mobile ESS (mobile app) | **Web ESS** (browser, role `EMPLOYEE`) | Fokus web access; tidak ada aplikasi mobile di tahap ini |
| Clock-in/out mobile dengan GPS | Clock-in/out via **web** (manual, QR, browser geolocation opsional, atau integrasi mesin fingerprint) | Tanpa mobile app; web tetap bisa memanfaatkan geolocation browser bila diizinkan |
| Offline-tolerant clock-in di local storage | Tidak ada mode offline; clock-in web memerlukan koneksi online | Mobile offline di luar scope |
| Notifikasi push FCM/APNs | Notifikasi **in-app + email** (opsional web push bila nanti diperlukan) | Fokus web, bukan mobile |
| Multi-tenant (`tenant_id` wajib di semua tabel) | Small ERP saat ini **single-tenant**; default single company; `tenant_id` disiapkan sebagai keputusan terbuka bila multi-company dibutuhkan | Menghindari retrofit besar tanpa kebutuhan bisnis |
| Microservices + API Gateway + RabbitMQ/Kafka | **Modular monolith** dalam Small ERP; batas package + schema `hr`; integrasi internal via service call + **transactional outbox** | Menjaga konsistensi transaksi payroll–Finance dan kesederhanaan operasional |
| Temporal/Camunda untuk workflow | **Approval engine internal** berbasis aturan versioned; evaluasi Temporal/Camunda tetap terbuka bila kompleksitas meningkat | Cukup untuk approval HR; mengurangi komponen infra baru |
| Service TypeScript/Node + Go | **Go** untuk seluruh modul di Small ERP | Mengikuti stack ERP yang sudah ada |
| Base API `/api/v1/{tenant_slug}/...` | `/api/v1/...` (single-tenant), dengan group `/api/v1/hr/...` | Mengikuti konvensi Small ERP |
| Role `SUPER_ADMIN`, `HR_MANAGER`, `HR_STAFF`, `DEPT_MANAGER`, `EMPLOYEE`, `FINANCE` | Diadopsi sebagai role HRIS; dipetakan ke role ERP yang ada | Menyelaraskan matriks RBAC blueprint |
| Data model `worker`, `assignment`, `legal_entity`, `department`, `job`, `leave_plan`, `leave_balance_ledger`, `raw_time_event`, `timesheet`, `pay_component`, `payroll_run`, `payslip` | Dipertahankan sebagai nama tabel/entity di schema `hr` | Menjaga keselarasan istilah dan aturan integritas |
| Prinsip P4: event-driven via broker | Event domain dengan kontrak yang sama (`worker.activated`, `leave.approved`, `attendance.timesheet.finalized`, `payroll.run.completed`, dll.) melalui **outbox** di monolith | Semantik event tetap; broker bisa ditambahkan saat ekstraksi |

**Catatan konsistensi:** jika kelak perusahaan membutuhkan multi-company/multi-tenant, terapkan `tenant_id` di seluruh tabel HR **dan** tabel ERP terkait, dengan filter tenant di repository. Keputusan ini harus diambil di Fase 0 sebelum migration HR besar dibuat.

---

## 5. Gap Analysis Fitur HR

Status saat ini: **tidak ada modul HR fungsional**. Tabel berikut memetakan seluruh FR di `BLUEPRINT.md` terhadap kondisi ERP dan scope web-only.

| Domain / FR | Sudah ada di ERP? | Gap yang harus dibangun | Reuse | Prioritas |
|---|---|---|---|---|
| **Core HR — FR-CHR-01** Profil worker terpusat | Tidak (hanya `users.full_name`) | Worker master: data pribadi, kontak darurat, rekening bank, NPWP, pendidikan, riwayat pekerjaan | Link ke `users` untuk akun web ESS | **P0** |
| **Core HR — FR-CHR-02** Struktur organisasi | Tidak | Legal entity, department hierarki, job/level/grade, reporting line, location | — | **P0** |
| **Core HR — FR-CHR-03** Assignment effective-dated | Tidak | `assignment` dengan `start_date`/`end_date`, primary assignment, tanpa overwrite histori | Pola transaksi & constraint DB | **P0** |
| **Core HR — FR-CHR-04** Onboarding & document checklist | Tidak | Checklist onboarding + dokumen terhubung profil | Object storage | P1 |
| **Core HR — FR-CHR-05** Offboarding workflow | Tidak | Resignation request → exit interview → asset return → final settlement | Modul inventory (opsional) | P1 |
| **Core HR — FR-CHR-06** Custom field | Tidak | Definisi custom field admin tanpa ubah skema | JSONB PostgreSQL | P1 |
| **Attendance — FR-ATT-01** Clock-in/out GPS | Tidak | **Web clock-in/out** (manual/QR/browser geolocation opsional); integrasi mesin fingerprint | — | **P0** |
| **Attendance — FR-ATT-02** Manajemen shift | Tidak | Multiple shift, jadwal per departemen, cross-midnight, break | — | **P0** |
| **Attendance — FR-ATT-03** Perhitungan keterlambatan/lembur | Tidak | Perhitungan otomatis berdasarkan shift assignment & timesheet | — | **P0** |
| **Attendance — FR-ATT-04** Koreksi absensi | Tidak | Pengajuan koreksi via web → approval atasan/HR → audit log | Approval engine | P1 |
| **Attendance — FR-ATT-05** Deteksi anomali real-time | Tidak | Deteksi tanpa jadwal, absen, keterlambatan berulang + notifikasi HR | Notifikasi in-app/email | P1 |
| **Attendance — FR-ATT-06** Timesheet proyek/hourly | Tidak | Timesheet pekerjaan berbasis proyek/hourly | — | P2 |
| **Leave — FR-LV-01** Jenis cuti configurable | Tidak | Cuti berbayar, sakit, kasual, melahirkan, kompensasi, LOP; eligibility & lampiran | — | **P0** |
| **Leave — FR-LV-02** Akrual saldo cuti | Tidak | Akrual bulanan/tahunan, prorata worker baru, carry-over | — | **P0** |
| **Leave — FR-LV-03** Approval multi-level | Parsial (approval retur/payment hardcoded) | Routing berdasarkan `job_level` + `department` + `leave_type`, versioned | Workflow engine | **P0** |
| **Leave — FR-LV-04** Saldo real-time di ESS | Tidak | Saldo accrued/taken/remaining via Web ESS | — | **P0** |
| **Leave — FR-LV-05** Block leave & half-day | Tidak | Cuti bersama dan half-day leave | — | P1 |
| **Leave — FR-LV-06** Leave encashment | Tidak | Pencairan saldo cuti dengan perhitungan configurable | — | P2 |
| **Payroll — FR-PAY-01** Komponen gaji configurable | Tidak | Basic salary, tunjangan tetap/variabel, potongan, formula | — | **P0** |
| **Payroll — FR-PAY-02** PPh 21 & BPJS | Tidak (`tax_rates` hanya PPN) | Parameter pajak/BPJS berversi per tanggal berlaku | COA/jurnal Finance | **P0** |
| **Payroll — FR-PAY-03** Konsumsi absensi & cuti approved | Tidak | Input hanya dari `leave.approved` dan `attendance.timesheet.finalized` | — | **P0** |
| **Payroll — FR-PAY-04** Slip gaji digital di ESS | Tidak | Slip gaji PDF/digital di **Web ESS** | Object storage | **P0** |
| **Payroll — FR-PAY-05** Ekspor disbursement & laporan pajak/BPJS | Tidak | Format bank configurable, laporan pajak/BPJS | Bank account COA, report | P1 |
| **Payroll — FR-PAY-06** Reimbursement & pinjaman | Tidak | Reimbursement dan pinjaman terintegrasi payroll | — | P2 |
| **Performance — FR-PERF-01** KPI/OKR | Tidak | Definisi per department/role, assign ke worker | — | P1 |
| **Performance — FR-PERF-02** Siklus review & 360° | Tidak | Mid-year, end-year, feedback atasan/rekan/bawahan | — | P1 |
| **Performance — FR-PERF-03** IDP/succession | Tidak | Kaitan hasil review ke promosi, IDP, succession plan | — | P2 |
| **ATS — FR-ATS-01** Job posting multi-channel | Tidak | Job posting + career portal web | — | P1 |
| **ATS — FR-ATS-02** Pipeline kandidat | Tidak | Applied → Screening → Interview → Offer → Hired | — | P1 |
| **ATS — FR-ATS-03** Onboarding otomatis | Tidak | Task onboarding otomatis saat offer; dokumen kontrak aman | Object storage, Core HR | P1 |
| **ATS — FR-ATS-04** CV parsing & AI scoring | Tidak | Opsional fase lanjut | — | P2 |
| **Analytics — FR-AN-01** Dashboard real-time | Parsial (laporan ERP) | Karyawan aktif, kehadiran hari ini, cuti berjalan, turnover | Pola report | P1 |
| **Analytics — FR-AN-02** Laporan biaya payroll, lembur, cuti | Parsial | Per department/legal entity, tren lembur, utilisasi cuti | Finance reports | P1 |
| **Analytics — FR-AN-03** Ekspor Excel/PDF + filter | Parsial | Export dan filter location/department/job level | Pola report | P1 |
| **Analytics — FR-AN-04** HR Insight chatbot | Tidak | Opsional fase lanjut | — | P3 |
| **Workflow Engine** | Parsial (status/approval hardcoded) | Rule versioned, multi-level, retry, audit trail, notifikasi | Pola status + approval yang ada | **P0** |
| **Notifikasi** | Tidak | In-app + email untuk approval, slip gaji, pengingat | Outbox worker | P1 |
| **Dokumen** | Tidak | Kontrak, dokumen worker, lampiran cuti, slip PDF; akses terkontrol | Object storage/S3-compatible | P1 |
| **Audit & kepatuhan** | Parsial (audit generik) | Audit domain before/after, PII masking, retensi | Perluas `audit_logs` | **P0/P1** |
| **Identitas & akses** | Ada auth/RBAC dasar | Tautan user ↔ worker, permission granular, data scope, hardening auth, role HR aman | Auth/RBAC existing | **P0** |

**Di luar scope tahap ini:** aplikasi mobile native, mode offline mobile, background GPS, push notification mobile (FCM/APNs), absensi mobile-first. Web ESS tetap responsif di browser tetapi bukan aplikasi mobile.

---

## 6. Rekomendasi Arsitektur Target

### 6.1 Prinsip arsitektur (P1–P8 TalentaFlow diadaptasi ke ERP)

| Prinsip | Implementasi di Small ERP |
|---|---|
| **P1 Core HR single source of truth** | `hr.workers` + `hr.assignments`; Leave, Attendance, Payroll mereferensikan `worker_id` + `assignment_id`, bukan menyalin department/manager/job |
| **P2 Effective-dated assignment** | Record `assignment` baru dengan `start_date` setiap perubahan; tidak pernah overwrite; constraint anti-overlap |
| **P3 Append-only ledger** | `leave_balance_ledger` dan `raw_time_event` insert-only; koreksi via adjustment/exception baru |
| **P4 Event-driven** | Service call dalam satu transaksi untuk operasi atomik; event domain dengan kontrak blueprint (`worker.activated`, `leave.approved`, `attendance.timesheet.finalized`, `payroll.run.completed`, dll.) lewat **transactional outbox**; broker dapat ditambahkan saat ekstraksi |
| **P5 Payroll hanya data approved** | Payroll hanya membaca `leave.approved` dan timesheet `finalized`; ada preview sebelum disburse |
| **P6 Workflow versioned** | Definisi approval berversi; request menyimpan `rule_version`; perubahan hanya berlaku untuk request baru |
| **P7 Multi-tenant isolation** | Small ERP single-tenant: seluruh query dalam satu perusahaan; jika multi-company dibutuhkan, `tenant_id` wajib di semua tabel HR + ERP terkait dan difilter di repository |
| **P8 Konfigurasi > hardcode** | Jenis cuti, shift, komponen gaji, parameter pajak/BPJS, approval route dikelola admin via konfigurasi |

Prinsip tambahan:

1. **Satu identitas, satu worker, satu sumber kebenaran** — `users` untuk login web, `hr.workers` untuk data karyawan, `user_id` unik nullable sebagai penghubung.
2. **Satu database transaksi** — HRIS dan Finance berbagi PostgreSQL; posting jurnal payroll atomik.
3. **Batas modul disiplin** — package dan schema `hr` terpisah; HR tidak menulis langsung tabel Finance, gunakan service/repository Finance.
4. **Web-only** — seluruh fitur diakses lewat API yang dikonsumsi web console dan web ESS; tidak ada asumsi mobile.
5. **Keamanan berlapis** — RBAC + data scope + field-level access + audit + enkripsi PII + pemisahan tugas.

### 6.2 Struktur kode dan database yang disarankan

```text
cmd/server/main.go
internal/hris/
  core/          # worker, legal entity, department, job, location, assignment, dokumen
  workflow/      # approval engine versioned
  attendance/    # shift, schedule, raw_time_event, timesheet, exception, correction
  leave/         # leave_type, leave_plan, ledger, request, encashment
  payroll/       # pay_component, compensation, run, payslip, tax/bpjs config
  performance/   # kpi/okr, review, feedback (Fase 4)
  ats/           # job posting, candidate, pipeline, offer (Fase 4)
  analytics/     # dashboard & report HR (Fase 5)
  shared/        # scope resolver, outbox, audit helper, storage, notifikasi
```

Di dalam tiap domain:

- `handler` — validasi HTTP, parsing, response format `model.Respond*`
- `service` — aturan bisnis, transaksi, orkestrasi lintas domain (layer baru; diperlukan karena domain HR kompleks)
- `repository` — query PostgreSQL, locking, constraint
- `model` — request/response/domain

Database: gunakan **schema PostgreSQL `hr`** agar tidak bercampur dengan tabel ERP yang sudah dipindahkan ke schema `erp` (migrasi `000013`):

```sql
CREATE SCHEMA IF NOT EXISTS hr;
-- hr.workers, hr.assignments, hr.raw_time_events, hr.leave_requests, hr.payroll_runs, ...
```

Koneksi aplikasi memakai `DB_SEARCH_PATH=erp,public` untuk query ERP existing; seluruh query/migrasi baru HR wajib menulis schema `hr.` secara eksplisit agar batas modul tetap jelas dan tidak bergantung pada `search_path`.

Semua route baru di bawah `/api/v1/hr/*` (atau `/api/v1/attendance`, `/leave`, `/payroll` bila ingin sejajar modul ERP lain); pilih satu konvensi dan konsisten. Gunakan format response, pagination, dan error envelope yang sudah ada di `internal/model`.

**Web access:** web console/ESS mengonsumsi API tersebut dengan JWT Bearer. Tidak ada endpoint khusus mobile. Menu web minimal:

- **Web Console (HR Admin/Manager/Finance):** karyawan, organisasi, assignment, dokumen, konfigurasi cuti/shift/komponen gaji, approval cuti/absensi/lembur, payroll run, laporan, audit.
- **Web ESS (Employee):** profil pribadi, clock-in/out, pengajuan cuti, saldo cuti, riwayat absensi, slip gaji.
- **Manager view:** approval tim, kehadiran tim, performance review tim.
- **Finance view:** review payroll, ekspor bank/pajak, laporan biaya, rekonsiliasi jurnal.

### 6.3 Model data inti (selaras TalentaFlow)

Semua tabel di schema `hr`; nama entity mengikuti blueprint.

**Core HR**

- `hr.legal_entities` (`id`, `name`, `country`, `tax_id`, ...)
- `hr.departments` (`id`, `legal_entity_id`, `parent_id`, `name`, ...)
- `hr.jobs` (`id`, `title`, `job_level`, `grade`, ...)
- `hr.locations` (`id`, `name`, `address`, ...)
- `hr.workers`: `id`, `user_id` (unique, nullable FK `users`), `worker_no` (unique), `full_name`, `nik` (unique/encrypted), `dob`, `gender`, `contact`, `address`, `npwp`, `tax_status`, `bank_account`, `join_date`, `exit_date`, `status` (`pre_hire`, `active`, `inactive`, `terminated`), timestamps.
- `hr.assignments`: `id`, `worker_id`, `legal_entity_id`, `department_id`, `job_id`, `manager_id`, `location_id`, `employment_type`, `start_date`, `end_date`, `is_primary`; constraint anti-overlap assignment primary; effective-dated.
- `hr.worker_documents`: metadata dokumen + storage key + jenis + masa berlaku.
- `hr.onboarding_tasks` / checklist; `hr.custom_field_definitions` + `hr.custom_field_values` (JSONB).

**Leave**

- `hr.leave_types`: `name`, `is_paid`, `requires_attachment`, `eligibility_scope`, aktif.
- `hr.leave_plans`: `leave_type_id`, `accrual_frequency`, `accrual_amount`, `max_carryover`, prorating, effective dates, versi.
- `hr.leave_balance_ledger`: `worker_id`, `leave_type_id`, `period`, `accrued`, `taken`, `adjustment`, `reference_type/id`, `created_by` — **append-only**; saldo = agregasi ledger (boleh cache/materialized).
- `hr.leave_requests`: `worker_id`, `leave_type_id`, `start_date`, `end_date`, `days`, `half_day`, `reason`, `status`, timestamps.
- `hr.leave_approvals` atau melalui model approval generik.

**Attendance**

- `hr.work_calendars`, `hr.holidays`
- `hr.shifts`: nama, `start_time`, `end_time`, `cross_midnight`, `break_minutes`.
- `hr.schedules`: `worker_id`, `shift_id`, `effective_date` / rentang tanggal.
- `hr.raw_time_events`: `worker_id`, `event_type` (`in`/`out`), `event_time`, `source` (`web_manual`, `web_geolocation`, `fingerprint`), `location`, `device_id`, `raw_payload` — **immutable/append-only**.
- `hr.timesheets`: `worker_id`, `schedule_id`, `date`, `worked_minutes`, `overtime_minutes`, `late_minutes`, `early_leave_minutes`, `status` (`draft`/`finalized`), unique `(worker_id, date)`.
- `hr.attendance_exceptions`: `timesheet_id`, `type`, `resolution_status`; `hr.attendance_corrections` untuk request koreksi.
- `hr.attendance_day_divider` / aturan pembagi hari bila dibutuhkan untuk cross-midnight.

**Workflow**

- `hr.approval_rules`: `entity_type`, `conditions` (JSONB), `steps`, `version`, `effective_from/to`.
- `hr.approval_requests`: `entity_type`, `entity_id`, `requester_id`, `status`, `rule_version`, snapshot context.
- `hr.approval_steps`: `request_id`, `step_no`, `approver_type` (`manager`/`role`/`user`), approver, `status`, `acted_at`, `note`.

**Payroll**

- `hr.pay_components`: `name`, `type`, `calculation_formula`/`calculation_type`, `taxable`, aktif.
- `hr.employee_compensations`: `worker_id`, `component_id`, `amount`/`rate`, `effective_from`, `effective_to` — effective-dated.
- `hr.payroll_tax_configs`, `hr.bpjs_configs`: parameter berversi per tanggal berlaku (PTKP, tarif PPh 21, batas BPJS) — jangan gunakan `erp.tax_rates` PPN.
- `hr.payroll_runs`: `period`, `status` (`draft`, `calculated`, `reviewed`, `approved`, `posted`, `paid`, `closed`), total, approved_by/at, unique period.
- `hr.payroll_items`: `payroll_run_id`, `worker_id`, gross, deductions, tax, bpjs, net; snapshot data worker/kompensasi saat run.
- `hr.payroll_item_components`: rincian per komponen.
- `hr.payslips`: `payroll_item_id`, nomor, `published_at`, `viewed_at`, `file_key`.
- `hr.employee_loans`, `hr.reimbursements` (FR-PAY-06).
- `hr.payroll_disbursements`: run, file/export, status (atau ekstensi `payments` bila disepakati).

**Performance & ATS (Fase 4)**

- `hr.job_openings`, `hr.candidates`, `hr.applications`, `hr.interviews`, `hr.offers`
- `hr.kpi_definitions`, `hr.review_cycles`, `hr.performance_reviews`, `hr.feedback`

**Shared**

- `outbox_events`: `event_id`, `event_type`, `occurred_at`, `schema_version`, payload, status/retry — ditulis dalam transaksi bisnis.
- `audit_logs` (perluas `erp.audit_logs`) atau `hr.audit_changes` dengan `before_data`/`after_data` JSONB (PII dimasking).

### 6.4 RBAC, data scope, dan keamanan akses

**Pemisahan konsep:**

- `users` = akun login web.
- `hr.workers` = data karyawan.
- `hr.assignments` = posisi/organisasi/manager per tanggal.
- `role` = kumpulan permission; `data_scope` = batas data (`self` → `department` → `legal_entity` → `tenant/company`).

**Role HRIS (mengikuti blueprint §8):**

| Role | Core HR | Leave Approve | Attendance Approve | Payroll View | Payroll Run | Performance | ATS |
|---|---|---|---|---|---|---|---|
| `SUPER_ADMIN` | CRUD | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| `HR_MANAGER` | CRUD | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| `HR_STAFF` | CRUD | – | – | ✔ | – | – | ✔ |
| `DEPT_MANAGER` | Read tim | ✔ (tim) | ✔ (tim) | Read tim | – | ✔ (tim) | – |
| `EMPLOYEE` | Read self | Submit | Submit | Read self | – | Read self | – |
| `FINANCE` | Read | – | – | ✔ | ✔ (disburse) | – | – |

**Pemetaan dari role ERP yang ada:**

- `admin` → `SUPER_ADMIN` untuk area HR (hati-hati: tetap batasi operasi payroll dengan four-eyes).
- Role `hr` saat ini **tidak boleh** dipertahankan apa adanya. Pecah menjadi `HR_MANAGER` dan/atau `HR_STAFF`, dan **hapus permission `users:*`/`roles:*`** dari role HR kecuali admin/user-admin terpisah. HR hanya boleh provisioning akun ESS role `EMPLOYEE` tanpa bisa memberi role admin.
- `finance` → tambahkan permission HR yang sesuai peran `FINANCE` (payroll view, disbursement/approval), tanpa akses master HR.
- `manager` → dapat diberi akses `DEPT_MANAGER` dengan scope department; jangan berikan seluruh permission HR.
- `employee` adalah role baru untuk Web ESS; jangan memetakan `staff` ERP otomatis karena `staff` saat ini punya akses penjualan/pembelian.

**Data scope resolver** wajib di service layer:

- `employee`: hanya `worker_id` miliknya (diambil dari `user_id` di JWT, bukan dari input client).
- `dept_manager`: worker dalam department subtree sesuai assignment aktif dan/atau relasi `manager_id`.
- `hr_staff`/`hr_manager`/`finance`: sesuai permission dan scope `legal_entity`/`company`.
- `super_admin`: seluruh data (tetap melalui audit).

**Pemisahan tugas payroll (four-eyes):**

- Yang menyiapkan/menghitung payroll != yang menyetujui run != yang mengeksekusi pembayaran/posting.
- Approver tidak boleh meng-approve transaksi miliknya sendiri pada tahap kritis.

**Perbaikan keamanan wajib sebelum HRIS berjalan:**

1. Wajibkan `JWT_SECRET` non-default di production (fail-fast), cookie `Secure: true` di HTTPS, CORS dari env, rate limiting login/refresh.
2. Persistensi refresh session/token version di DB untuk revoke saat logout, ganti password, user dinonaktifkan, atau role berubah; access token tetap 15 menit.
3. Pertimbangkan `user_roles` many-to-many nanti (misalnya manager yang juga HR); tahap awal satu role + data scope dapat dipertahankan asalkan role `DEPT_MANAGER` juga memiliki hak self-service.
4. Enkripsi PII (NIK, NPWP, rekening, gaji) at-rest dan masking di log/audit; TLS in-transit; secret dari environment/secret manager.
5. Audit HR: who/what/when/before-after untuk assignment, gaji, approval, payroll run, akses data sensitif; jangan hanya mengandalkan middleware async; masking PII; perluas parsing path bersarang seperti `/api/v1/hr/workers/12`.
6. Dokumen: object storage privat (S3-compatible/MinIO), signed URL berumur pendek, validasi tipe/ukuran, antivirus, akses per dokumen.
7. Web security: CSRF protection untuk cookie refresh, security headers/CSP, validasi input, rate limit, session timeout, jangan menaruh token di localStorage jika bisa dihindari (gunakan httpOnly cookie/refresh flow yang sudah ada).
8. Kepatuhan: retensi data worker, hak akses minimum, pemrosesan data pribadi sesuai UU PDP Indonesia, anonimisasi/penghapusan sesuai kebijakan saat worker keluar.

### 6.5 Alur bisnis dan transaksi kritis

**A. Leave-to-Payroll (blueprint §4.1)**

1. Employee mengajukan cuti lewat **Web ESS** (`POST /api/v1/hr/leave/requests`).
2. Service validasi eligibility, saldo ledger, tanggal, lampiran.
3. Buat approval request berdasarkan rule versioned (`job_level` + `department` + `leave_type` + threshold).
4. Manager approve level 1; bila cuti di atas threshold/jenis khusus, HR approve level 2. Perubahan rule tidak memengaruhi request in-flight.
5. Saat final approved: update status, **append ledger** (`taken += n`), publish event `leave.approved` (`worker_id`, `leave_type_id`, `days`, `is_paid`, `period`) lewat outbox.
6. Payroll mengonsumsi event tersebut (idempotent via `event_id` + `Idempotency-Key`) dan hanya memakai leave approved.

**B. Attendance-to-Payroll (blueprint §4.2, web adaptation)**

1. Worker melakukan clock-in/out via **web** (manual, QR, browser geolocation opsional, atau mesin fingerprint yang terintegrasi).
2. `raw_time_event` disimpan **immutable** (insert-only).
3. Matcher mencocokkan event dengan `schedule`/`shift` dan kalender kerja → menghasilkan `timesheet` (worked, overtime, late, early leave).
4. Exception (tanpa jadwal, absen, keterlambatan berulang) → correction request via web.
5. Approval koreksi → timesheet dikoreksi via adjustment/exception record, **bukan** update raw event.
6. Finalisasi timesheet → event `attendance.timesheet.finalized`.
7. Payroll hanya membaca timesheet `finalized` (tidak pernah `raw_time_event`) untuk lembur & potongan.
8. Slip gaji dipublikasikan ke **Web ESS** dan notifikasi in-app/email.

**C. Payroll run → Finance (satu transaksi per tahap)**

1. `draft`: pilih periode, worker aktif, kompensasi effective-dated, input approved (leave, timesheet, loan, reimbursement).
2. `calculated`: snapshot perhitungan ke `payroll_items` + rincian komponen; idempotent per periode dengan unique constraint/advisory lock; data belum approved tidak dipakai.
3. `reviewed` → `approved` oleh approver berbeda (four-eyes), catat audit.
4. `posted`: buat `journal_entries` via service Finance yang sudah ada dalam transaksi yang sama:
   - debit Beban Gaji (dan komponen beban lainnya),
   - kredit Utang Gaji / PPh 21 Payable / BPJS Payable / potongan lain.
   - `reference_type = 'payroll_run'`, `reference_id = run.id`; jurnal sistem tidak boleh diedit manual.
5. `published`: buat slip gaji digital + notifikasi ke Web ESS.
6. `paid`: ekspor file bank, konfirmasi pembayaran; jurnal pembayaran: debit Utang Gaji, kredit Bank (gunakan akun bank COA `11xx`). **Jangan** memakai `accounts_payable` untuk worker karena `supplier_id` wajib; buat `hr.payroll_disbursements` atau perluas `payments` dengan tipe baru secara eksplisit (migrasi constraint `chk_pmt_type` + validasi reference + approval).
7. `closed`: periode terkunci; koreksi berikutnya lewat run adjustment/periode berikutnya, bukan mengubah run lama.

**D. Rekrutmen → Onboarding → Core HR (blueprint §4.3)**

1. Job posting/ATS di web; kandidat masuk pipeline.
2. Offer diterima → event `candidate.hired` → service Core HR membuat `hr.workers` status `pre_hire` (tanpa akun login).
3. Onboarding checklist otomatis dibuat (dokumen, asset assignment, induction schedule).
4. Hari pertama kerja: buat `assignment` effective-dated, status worker `active`, publish `worker.activated`.
5. Attendance menginisialisasi schedule/shift; Payroll menginisialisasi profil komponen gaji default. **`worker.activated` adalah satu-satunya trigger inisialisasi Attendance & Payroll.**
6. Bila worker butuh akses Web ESS, provisioning `users` role `EMPLOYEE` dan tautkan `user_id` (lewat service identity, bukan insert langsung dari ATS).

### 6.6 Integrasi data, event, dan kontrak API

- **Dalam monolith**: panggil service antar-domain langsung dalam satu transaksi untuk operasi atomik (payroll → journal). Hindari HTTP internal.
- **Outbox pattern**: untuk notifikasi, event domain, atau integrasi eksternal, tulis ke `outbox_events` dalam transaksi bisnis; worker memproses dengan retry. Broker (RabbitMQ/Kafka) tidak diperlukan di fase awal.
- **Event envelope** mengikuti `AGENTS.md`: `event_id`, `tenant_id` (bila multi-tenant; untuk single-tenant boleh konstan/default), `occurred_at`, `schema_version`. Event utama: `worker.activated`, `worker.terminated`, `assignment.changed`, `candidate.hired`, `leave.approved`, `leave.balance.adjusted`, `attendance.timesheet.finalized`, `attendance.exception.detected`, `payroll.run.completed`.
- **Kepemilikan data**:
  - Auth/identity → modul Auth (`users`, roles).
  - Master worker/organisasi → HRIS (`hr.*`).
  - COA/jurnal/AP/AR/payment → Finance.
  - HRIS tidak menulis langsung ke tabel Finance; gunakan service/repository Finance untuk posting jurnal dan validasi.
  - Finance/laporan/baca HR melalui view read-only atau service query.
- **Kontrak API** mengikuti pola blueprint §6.1 tetapi single-tenant:
  - Auth: JWT Bearer; permission & data scope di server.
  - Base path: `/api/v1/hr/...`.
  - Response envelope: `{ success, message, data, meta, errors }` (format Small ERP).
  - Idempotency: header `Idempotency-Key` untuk mutasi kritis (payroll run, leave submit, clock-in/out).
  - Pagination: `page`, `per_page` (maks 100) seperti existing.
- **Contoh endpoint web:**
  - Core HR: `GET/POST /api/v1/hr/workers`, `GET /api/v1/hr/workers/{id}/assignments`, `/hr/departments`, `/hr/jobs`, `/hr/me`
  - Leave: `GET /api/v1/hr/leave/balances/{worker_id}`, `POST /api/v1/hr/leave/requests`, `POST /api/v1/hr/leave/requests/{id}/approve|reject`
  - Attendance: `POST /api/v1/hr/attendance/clock-in|clock-out`, `GET /api/v1/hr/attendance/timesheets`, `POST /api/v1/hr/attendance/corrections`
  - Payroll: `POST /api/v1/hr/payroll/runs`, `GET /api/v1/hr/payroll/runs/{id}/items`, `POST /api/v1/hr/payroll/runs/{id}/disburse`, `GET /api/v1/hr/payslips/{worker_id}`
  - Performance/ATS/Analytics sesuai fase.

### 6.7 Skalabilitas dan performa

Target NFR mengikuti blueprint §9:

- Clock-in/out **< 300 ms p95** (API web; tanpa asumsi mobile).
- Payroll run **1.000 worker < 5 menit**.
- Availability **99,9%** untuk Core HR & Attendance; payroll boleh maintenance window terencana.
- Keamanan: enkripsi at-rest & in-transit; PII masking di log; JWT expiration + refresh.

Implementasi:

- Index minimum:
  - `hr.workers(user_id)`, `(worker_no)`, `(status)`
  - `hr.assignments(worker_id, start_date, end_date)`, partial index untuk assignment aktif/primary
  - `hr.raw_time_events(worker_id, event_time)`, `(event_time)`; pertimbangkan partisi bulanan bila volume besar
  - `hr.timesheets(worker_id, date)` unique
  - `hr.leave_balance_ledger(worker_id, leave_type_id, period)`
  - `hr.payroll_runs(period)` unique; `hr.payroll_items(payroll_run_id, worker_id)` unique
  - `audit_logs(created_at)`, partisi bila perlu
- Payroll run besar: hitung per batch/streaming dengan worker; hindari query N+1; jangan menahan transaksi raksasa selama perhitungan; lakukan kalkulasi ke staging/draft lalu finalisasi dalam transaksi lebih pendek dengan unique constraint/optimistic lock.
- Koneksi: pool saat ini `MaxConns=20`; worker payroll dan report berat sebaiknya memakai pool terbatas terpisah agar tidak menghabiskan koneksi API.
- Saldo cuti boleh di-cache/materialized dari ledger, tetapi ledger tetap sumber kebenaran; rebuild saldo harus deterministic.
- Report HR: query SQL/view biasa dulu; bila berat tambahkan materialized view refresh berkala. Jangan menambah caching sebelum ada kebutuhan terukur.
- API stateless (JWT) sehingga bisa di-scale horizontal; rate limit dan timeout; jangan menyimpan state sesi di memori proses.
- Jangan memecah menjadi microservices pada tahap ini; kompleksitas distribusi (transaksi payroll-finance, konsistensi absensi) tidak sebanding dengan manfaatnya untuk ukuran Small ERP.

---

## 7. Rencana Pengembangan Bertahap

Roadmap mengikuti 5 fase di `BLUEPRINT.md` §10 (dan backlog `TODO.md`) dengan **Fase 0 tambahan** untuk hardening ERP. Estimasi mengikuti blueprint dan mencakup backend API; pekerjaan frontend web (console/ESS) diestimasi terpisah.

### Fase 0 — Hardening & Fondasi HRIS (1–2 minggu)

**Tujuan:** aman dan siap menerima data sensitif.

- Putuskan scope: single-company vs multi-company (`tenant_id`); finalisasi ADR.
- Perbaiki keamanan dasar: `JWT_SECRET` wajib non-default, CORS via env, cookie `Secure` di HTTPS, rate limit login, refresh session revocation.
- Perbaiki role `hr`: hapus `users:*`/`roles:*` berbahaya; siapkan permission taxonomy HR dan role mapping ERP → role HRIS.
- Tambahkan migrasi schema `hr` dan tabel fondasi; siapkan audit before/after + PII masking; siapkan outbox table.
- Tambahkan test harness HR; dokumentasikan permission matrix; review `BLUEPRINT.md`/`TODO.md` dan sinkronkan backlog.

**Exit criteria:** migration up/down lulus; test auth/RBAC baru; tidak ada jalur privilege escalation dari role non-admin; ADR dan permission matrix disetujui.

### Fase 1 — Fondasi (8–10 minggu, blueprint Fase 1)

**Cakupan:** Core HR + Workflow Engine + **Web ESS** (profil, cuti basic, absensi web).

- **Core HR (FR-CHR-01, -02, -03, -06):** worker master, legal entity/department/job/location, assignment effective-dated, custom field, dokumen dasar.
- **Workflow Engine:** approval routing `job_level` + `department` + `leave_type`, versioning, audit trail, notifikasi in-app/email.
- **Leave dasar (FR-LV-01..04):** jenis cuti, kebijakan akrual/prorata, ledger append-only, request, approval multi-level, saldo real-time di Web ESS.
- **Attendance web dasar (FR-ATT-01 adaptasi web, FR-ATT-02/03 dasar):** clock-in/out web, shift/schedule, timesheet awal, perhitungan terlambat/lembur dasar.
- **Web Console dasar:** manajemen worker & organisasi, konfigurasi cuti/hari libur/shift, approve cuti/koreksi.
- **Web ESS:** login, profil, clock-in/out, ajukan cuti, lihat saldo & riwayat.
- **Identitas:** tautan `users` ↔ `hr.workers`, provisioning akun ESS role `EMPLOYEE`, data scope.

**Exit criteria:** HR dapat mengelola worker & struktur organisasi dari web console; ESS web berfungsi; assignment effective-dated teruji; approval cuti/absensi end-to-end; constraint immutability lulus; akses scope teruji.

### Fase 2 — Payroll (6–8 minggu, blueprint Fase 2)

- Komponen gaji configurable: basic salary, tunjangan tetap/variabel, potongan (FR-PAY-01).
- Engine PPh 21 & BPJS dengan parameter berversi per tanggal berlaku (FR-PAY-02), divalidasi praktisi payroll/pajak.
- Payroll mengonsumsi `leave.approved` & `attendance.timesheet.finalized` (FR-PAY-03); prorating, lembur, LOP.
- Payroll run: draft → calculated → reviewed → approved → posted → paid → closed; idempotent via unique period + `Idempotency-Key`; preview sebelum disburse.
- Slip gaji digital di **Web ESS** (FR-PAY-04).
- Ekspor disbursement bank & laporan pajak/BPJS (FR-PAY-05, P1) dengan format configurable.
- Posting jurnal atomik ke Finance; laporan biaya payroll; pemisahan tugas; audit.
- Reimbursement & pinjaman (FR-PAY-06, P2) bila masuk scope fase ini atau lanjutan.
- **Parallel run** minimal 1–2 periode dengan perhitungan referensi sebelum go-live.

**Exit criteria:** hasil payroll sama dengan referensi; jurnal balance dan tidak dapat diedit manual; run terkunci; tidak ada double payment; four-eyes bekerja; laporan finance-payroll konsisten.

### Fase 3 — Leave & Attendance Lanjutan (4–6 minggu, blueprint Fase 3)

- Akrual kompleks, carry-over, block leave (cuti bersama), half-day leave (FR-LV-05).
- Leave encashment dengan perhitungan configurable (FR-LV-06, P2).
- Manajemen shift lanjutan: multiple shift, jadwal per departemen, cross-midnight (FR-ATT-02).
- Perhitungan otomatis keterlambatan, pulang cepat, lembur berdasarkan shift assignment (FR-ATT-03).
- Koreksi absensi: pengajuan via web → approval → audit log (FR-ATT-04).
- Deteksi anomali real-time (tanpa jadwal, absen, keterlambatan berulang) + notifikasi HR (FR-ATT-05).
- Integrasi mesin fingerprint; timesheet proyek/hourly (FR-ATT-06, P2).

**Exit criteria:** seluruh use case cuti/absensi lanjutan lulus test; koreksi tidak mengubah raw event; laporan absensi/cuti lengkap; notifikasi berjalan.

### Fase 4 — Performance & ATS (6–8 minggu, blueprint Fase 4)

- Performance: KPI/OKR per department/role (FR-PERF-01), siklus review mid-year/end-year/360° (FR-PERF-02), IDP/succession (FR-PERF-03, P2).
- ATS: job posting + career portal **web** (FR-ATS-01), pipeline kandidat (FR-ATS-02), onboarding task otomatis + dokumen kontrak (FR-ATS-03), CV parsing/AI scoring (FR-ATS-04, P2).
- Alur `candidate.hired` → worker `pre_hire` → onboarding → `worker.activated`.
- Offboarding: resignation → exit interview → asset return → final settlement; deprovisioning akun web.
- Performance review di web console.

**Exit criteria:** kandidat hired membuat worker tanpa input ganda; provisioning/deprovisioning akun web benar; siklus review & KPI berjalan; onboarding checklist otomatis.

### Fase 5 — Analytics & AI (4–6 minggu, blueprint Fase 5)

- Dashboard real-time: worker aktif, kehadiran hari ini, cuti berjalan, turnover (FR-AN-01).
- Laporan biaya payroll per department/legal entity, tren lembur, utilisasi cuti (FR-AN-02).
- Ekspor Excel/PDF + filter location/department/job level (FR-AN-03).
- Report builder; HR Insight chatbot berbasis AI (FR-AN-04, P3 — opsional).
- Notifikasi in-app/email matang, monitoring, load test, backup/restore, review keamanan.
- Bila ada kebutuhan aplikasi web eksternal: evaluasi OIDC/SSO.

**Exit criteria:** dashboard & laporan tersedia; SLO performa terpenuhi; tidak ada temuan kritis review keamanan; rencana DR teruji.

### Ringkasan jadwal

| Fase | Fokus | Estimasi |
|---|---|---|
| 0 | Hardening & fondasi | 1–2 minggu |
| 1 | Fondasi: Core HR + Workflow + Web ESS + Leave/Attendance dasar | 8–10 minggu |
| 2 | Payroll + integrasi Finance | 6–8 minggu |
| 3 | Leave & Attendance lanjutan | 4–6 minggu |
| 4 | Performance & ATS | 6–8 minggu |
| 5 | Analytics & AI | 4–6 minggu |

Total sekitar **29–40 minggu** mengikuti estimasi blueprint (di luar Fase 0) untuk backend API; UI web console/ESS dan pengujian bisnis/pajak diestimasi terpisah.

---

## 8. Risiko dan Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Perubahan regulasi pajak/BPJS | Sanksi, kerugian finansial | Parameter pajak/BPJS disimpan sebagai konfigurasi berversi; update tanpa deploy kode; validasi praktisi; test kasus nyata |
| Data absensi tidak konsisten antar sumber | Payroll salah | Satu pintu `raw_time_event`; semua sumber web (manual/geolocation/QR/fingerprint) masuk event yang sama; koreksi via exception/adjustment |
| Payroll salah hitung akibat cuti/absensi belum final | Sengketa hukum | Payroll hanya mengambil `approved` timesheet & leave; preview sebelum disburse; parallel run |
| Adopsi Web ESS rendah | Data HR tidak lengkap | UI web sederhana, notifikasi in-app/email, self-service mengurangi friksi administratif (bukan mobile-first) |
| Scope creep (langsung semua modul) | Proyek tidak selesai | Rilis bertahap sesuai fase; MVP inti dulu; ATS/performance menyusul |
| Kebocoran data worker/gaji | Risiko hukum & reputasi | Field-level access, masking, enkripsi, audit, least privilege, review keamanan |
| Duplikasi data user/worker | Laporan tidak konsisten | Satu sumber kebenaran; `users` vs `hr.workers` dengan relasi eksplisit; larangan insert langsung lintas modul |
| Payroll tidak atomik dengan jurnal | Selisih neraca | Satu transaksi DB; idempotency; audit; rekonsiliasi; locking periode |
| Approval dimanipulasi | Payroll/cuti tidak sah | Rule versioned, audit, pemisahan tugas, validasi scope approver, tidak percaya input client |
| Performa clock-in/payroll buruk | Pengalaman pengguna, proses lembur | Index/partisi, worker/batch, load test, pool terpisah, hindari N+1 |
| Konflik single-tenant vs multi-tenant | Rework schema besar | Putuskan di Fase 0; default single-company; jika multi-tenant, rencanakan sebagai perubahan lintas ERP |
| Ketergantungan pada satu developer | Pengetahuan hilang | Dokumentasi ADR, test, code review, changelog |
| Migrasi data lama (Excel/HRIS lain) | Data kotor/duplikat | Data cleansing, staging import, validasi, dry-run, audit migrasi |
| Privilege escalation role `hr`/admin | Akses tidak sah ke gaji/data pribadi | Perbaiki role di Fase 0; pisahkan user admin; audit perubahan role; session revocation |

---

## 9. Keputusan yang Perlu Dikonfirmasi Sebelum Implementasi

1. **Single company vs multi-company/tenant?** (menentukan apakah `tenant_id` perlu sejak Fase 0)
2. **Cakupan payroll:** metode PPh 21, BPJS apa saja, THR/bonus, lembur, prorata, pinjaman/reimbursement, multi-bank?
3. **Mekanisme absensi web:** manual, QR, browser geolocation, integrasi mesin fingerprint? Bagaimana kebijakan jika browser tidak mengizinkan lokasi?
4. **Apakah semua worker perlu akun Web ESS**, atau hanya sebagian? (Mobile tidak termasuk scope saat ini.)
5. **Frontend web:** framework/aplikasi web yang sudah ada, siapa yang mengerjakan UI console dan ESS web?
6. **Penyimpanan dokumen:** object storage apa yang tersedia (MinIO/S3)?
7. **Notifikasi:** penyedia email yang dipakai? Apakah in-app notification di web cukup?
8. **Format ekspor bank** yang diprioritaskan?
9. **Apakah ada HRIS lama yang datanya harus dimigrasi**? Bentuk dan kualitas datanya?
10. **Kebijakan retensi/privasi dan kebutuhan audit** yang wajib dipenuhi?
11. **Kapasitas tim dan tenggat** untuk menentukan fase mana yang dijalankan lebih dulu?
12. **Apakah career portal/portal eksternal perlu SSO/OIDC** di kemudian hari?

---

## 10. Kesimpulan

1. **SSO bukan solusi integrasi HRIS yang tepat untuk kondisi sekarang.** SSO hanya autentikasi; HRIS membutuhkan integrasi data, otorisasi, workflow, dan transaksi keuangan.
2. **Rekomendasi terbaik:** jadikan HRIS sebagai modul/bounded context di dalam Small ERP, memakai database PostgreSQL yang sama (schema `hr`), reuse auth/RBAC/audit/Finance, dengan batas modul yang disiplin agar bisa diekstrak bila perlu.
3. **Fokus akses web:** seluruh fitur dirancang untuk web console dan Web ESS; mobile app, offline mobile, background GPS, dan push mobile tidak termasuk scope saat ini.
4. **Prioritas sebelum fitur:** hardening auth, perbaikan role `hr`, permission granular + data scope, audit PII, dan desain transaksi payroll–finance.
5. **Urutan build selaras blueprint:** Fase 0 hardening → Fase 1 Fondasi (Core HR + Workflow + Web ESS) → Fase 2 Payroll → Fase 3 Leave & Attendance Lanjutan → Fase 4 Performance & ATS → Fase 5 Analytics & AI → OIDC/SSO hanya bila ada aplikasi web eksternal.
6. **Jangan menyalin blueprint TalentaFlow mentah-mentah:** blueprint tersebut multi-tenant, microservices, dan mobile-first; adaptasi ke konteks Small ERP single-tenant monolith dengan akses web lebih realistis dan menghindari kompleksitas yang tidak perlu.

---

## 11. File yang Dianalisis / Dirujuk

**TalentaFlow HRIS (`/home/user/Documents/belajar/talentaflow-hris/`):**
- `BLUEPRINT.md` — spesifikasi produk & teknis, FR, alur, model data, API, RBAC, NFR, roadmap, risiko
- `AGENTS.md` — prinsip P1–P8, peta agent, alur bisnis, konvensi, testing, audit
- `TODO.md` — backlog per fase & keputusan terbuka
- `README.md` — ringkasan modul & prinsip
- `CHANGELOG.md` — status versi dokumentasi

**Small ERP (`/home/user/Documents/belajar/small-erp/`):**
- `README.md`, `AGENTS.md`, `CHANGELOG.md`
- `go.mod`, `compose.yaml`, `.env.example`
- `cmd/server/main.go`
- `internal/config/config.go`
- `internal/database/database.go`
- `internal/router/router.go`
- `internal/middleware/auth.go`, `audit.go`
- `internal/handler/auth.go`, `session.go`, `user.go`
- `internal/model/user.go`, `common.go`, `finance.go`
- `internal/repository/user_repo.go`, `finance_repo.go`
- `migrations/000001_init_schema.up.sql` s.d. `000013_move_erp_tables_to_erp_schema.up.sql`


---

## 13. Status Implementasi Fase 0 (2026-12-31) — Keputusan Final & Catatan Aktual

Bagian ini mencatat keputusan yang sudah disetujui dan diimplementasikan; berlaku sebagai update atas bagian sebelumnya.

### 13.1 Keputusan yang Sudah Diimplementasikan
- **Multi-company**: `erp.companies` + `erp.user_companies` (role/default per company), `company_id` di seluruh tabel bisnis ERP/HRIS, RLS `company_isolation` dengan `current_setting('app.current_company_id', true)` fallback `1`, dan role aplikasi `erp_app` (`SET ROLE erp_app` pada setiap koneksi via pgxpool hooks di `internal/database/database.go`). `erp.companies`/`erp.user_companies`, users/roles/permissions global sengaja tanpa RLS.
- **Auth**: JWT memuat `company_id`, `company_code`, `company_name`, `companies`; login memilih company/role; refresh cookie menyimpan company aktif; endpoint `POST /api/v1/auth/switch-company`; frontend memiliki Company Switcher di Topbar.
- **Migration**: `000013` memindahkan tabel ERP ke schema `erp`; `000014` multi-company/RLS/RBAC; `000015` schema `hr` (org, worker/assignment, absensi web, cuti + ledger append-only, payroll MVP, outbox, notification, audit) + seed + trigger; `000016` role/grant `erp_app`. `public` hanya `schema_migrations`/objek sistem.
- **RBAC HRIS**: `companies:read/manage`, `hr:employees:*`, `hr:organization:read/manage`, `hr:attendance:read/manage`, `hr:leave:read/manage/approve`, `hr:payroll:read/manage/approve`, `hr:reports:read`; role `hr` kehilangan `users:*`/`roles:*`; role baru `employee`; admin/manager/finance dipetakan sesuai migration `000014`.
- **ESS semua role**: setiap user yang login dan mengakses fitur ESS otomatis dibuatkan worker di company aktif (`EnsureWorkerForUser`); fitur operasional HR/payroll/approval tetap berbasis permission. Fitur ESS (web): ringkasan, profil, absensi, cuti, saldo cuti, slip gaji, notifikasi.
- **Absensi web-only**: clock-in/out dari browser tanpa GPS/QR/fingerprint; `hr.raw_time_events` append-only via trigger; timesheet dihitung otomatis (worked/late/overtime) dan finalisasi menerbitkan `attendance.timesheet.finalized` ke outbox.
- **Cuti**: jenis cuti configurable, plan/akrual tahunan, ledger append-only, pengajuan ESS, `approve`/`reject`/`cancel`, event `leave.approved` ke outbox, notifikasi in-app.
- **Payroll MVP Indonesia**: komponen gaji & kompensasi effective-dated, pengaturan payroll berversi di DB (PTKP, BPJS Kesehatan/JHT/JP tarif & cap, biaya jabatan), bracket PPh 21 progresif berversi, kalkulasi PPh 21 disetahunkan (`internal/hris/payroll.go` + unit test), run `draft → calculated → approved → paid`, slip digital ESS, notifikasi, outbox.
- **Bank export SIMULASI**: disburse membuat CSV dummy bertanda `SIMULATED`/batch `SIM-...`/catatan “NOT A REAL BANK INSTRUCTION”, status run menjadi `paid`, slip/notifikasi/outbox dibuat; **tidak ada** pengiriman ke bank nyata/payment gateway. Endpoint unduh: `GET /api/v1/hr/payroll/runs/{id}/disbursement` (JSON) atau `?download=1` (CSV).
- **Frontend** (`fe-erp/erp-fe`): menu HRIS/Penggajian/ESS sesuai role+permission, halaman `/ess`, `/hr/attendance`, `/hr/leave`, `/hr/payroll`, `/companies`, resource HR generik (departemen, jabatan, lokasi, shift, karyawan, jenis cuti, komponen gaji, kompensasi, slip gaji). Verifikasi: `npm run build` dan `npm test` (50 test) lulus.
- **Backend verifikasi**: `go test ./... -count=1`, `go build ./...`, migration fresh siklus hingga versi 16, smoke E2E multi-company/RLS/ESS/absensi/cuti/payroll/slip/CSV simulasi lulus.

### 13.2 Belum Diimplementasikan / Ditunda
- Workflow engine multi-level versioned (`job_level` + `department`) — MVP approval cuti satu tingkat via permission `hr:leave:approve`.
- Broker eksternal (RabbitMQ/Kafka), Temporal/Camunda, Redis, object storage, email gateway nyata — saat ini outbox DB (`hr.outbox_events`) dan notifikasi in-app.
- Performance/ATS/analytics lanjutan; koreksi absensi terstruktur; integrasi payroll ke jurnal Finance otomatis (belum diposting); laporan pajak/BPJS resmi.
- Integrasi bank/payment gateway nyata — tetap **SIMULASI** sesuai keputusan.
- Review konsultan payroll atas rumus PPh 21/BPJS sebelum produksi (MVP mengabaikan rapel, THR/bonus, pesangon, kredit pajak tahunan, e-Bupot).

### 13.3 Rekomendasi Storage & Notifikasi (belum final)
- **Object storage**: S3-compatible — MinIO (self-hosted, biaya rendah) atau Cloudflare R2 (tanpa egress) / AWS S3 ap-southeast-3 Jakarta; private bucket, presigned URL singkat, enkripsi at-rest + TLS, prefix per `company_id`, lifecycle/versioning.
- **Email transaksional**: Amazon SES (ap-southeast-1/3) atau Postmark/SendGrid; fallback SMTP; SPF/DKIM/DMARC; jangan kirim PII berlebihan.
- **Notifikasi in-app**: tabel `hr.notifications` (sudah jalan) + polling/refresh; **tanpa** push mobile (web-only).
- **WhatsApp opsional fase lanjut**: Meta Cloud API/Twilio dengan consent & template.
- Kredensial hanya via secret manager/env; keputusan final menunggu persetujuan biaya/operasional.
