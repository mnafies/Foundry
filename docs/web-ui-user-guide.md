# Panduan Pengguna Foundry Web UI

Foundry Web UI adalah antarmuka operasional untuk mengelola project Foundry.
UI ini membaca dan menulis runtime `.foundry/` yang sama dengan CLI, melalui
service internal Foundry.

## Menjalankan Web UI

Dari root repository:

```sh
docker compose up -d --build
```

Buka:

```text
http://localhost:8080
```

Command yang sering dipakai:

```sh
docker compose ps
docker compose logs -f foundry-web
docker compose restart foundry-web
docker compose down
```

Service Compose me-mount repository ke `/workspace` dengan akses tulis. Ini
diperlukan karena aksi operasional akan mengubah state `.foundry/`.

## Layout Layar

Web UI memiliki area utama berikut:

| Area | Fungsi |
| --- | --- |
| Overview | Status project, goal saat ini, runtime health, dan ringkasan issue. |
| Operations | Command center untuk menjalankan aksi Foundry lewat form. |
| Work | Goals, tasks, assignment, lifecycle task, review, dan planning. |
| Execution | Controlled runs dan reviewed deliveries. |
| Organization | Organisasi AI engineering dan agent. |
| Memory | Catatan durable berupa decision, fact, dan lesson. |
| Runtime | Validasi konfigurasi dan state `.foundry/`. |

## Cara Kerja Aksi

Gunakan panel **Operations**:

1. Pilih **Area**.
2. Pilih **Action**.
3. Isi form yang muncul.
4. Klik **Run Action**.
5. Baca hasil JSON di panel Result.

Setelah aksi berhasil, dashboard akan refresh otomatis.

Record yang tampil di UI juga memiliki tombol quick action. Tombol ini tidak
langsung mengeksekusi aksi; tombol hanya mengisi form Operations dengan ID yang
relevan supaya kamu bisa memeriksa field sebelum menjalankan aksi.

## Workflow Umum

### Inisialisasi Organization

1. Buka **Operations**.
2. Pilih **Organization**.
3. Pilih **Initialize organization**.
4. Isi name/mission bila perlu.
5. Opsional: aktifkan **Create CTO**.
6. Klik **Run Action**.

### Hire Agent

1. Pilih **Organization → Hire agent**.
2. Isi **Role**, misalnya `backend`, `reviewer`, `devops`, atau `cto`.
3. Pilih provider: `codex`, `claude`, `gemini`, atau `shell`.
4. Gunakan **Allow unavailable** jika ingin mencatat agent walaupun provider
   CLI belum terpasang di mesin.
5. Klik **Run Action**.

### Membuat Goal

1. Pilih **Work → Create goal**.
2. Isi title, description, priority, success criteria, dan labels.
3. Klik **Run Action**.

### Membuat dan Assign Task

1. Pilih **Work → Create task**.
2. Isi title, goal, type, priority, dan acceptance criteria.
3. Tambahkan assignee dengan ID atau slug di field **Agents**.
4. Klik **Run Action**.

Untuk assign belakangan, gunakan quick action **Assign** pada task atau pilih
**Work → Assign task**.

### Menggerakkan Lifecycle Task

Alur task yang umum:

```text
ready -> assigned -> in_progress -> in_review -> completed
```

Aksi yang relevan:

| Action | Kegunaan |
| --- | --- |
| Assign task | Menambahkan atau mengganti assignee task. |
| Start task | Memindahkan task `ready`/`assigned` ke `in_progress`. |
| Block task | Mencatat blocker dan memindahkan task ke `blocked`. |
| Unblock task | Mengembalikan task blocked ke `assigned` atau `in_progress`. |
| Request task review | Memindahkan task in-progress ke review. |
| Approve task review | Mencatat approval dari reviewer. |
| Reject task review | Mengembalikan task ke in-progress dengan alasan. |
| Complete task | Menyelesaikan task dengan summary dan evidence. |
| Cancel task | Membatalkan task yang tidak perlu dilanjutkan. |

Beberapa transisi sengaja ditolak oleh Foundry. Contohnya, task yang wajib
review tidak bisa diselesaikan tanpa review kecuali **Force** digunakan secara
eksplisit.

### Membuat Execution Plan

1. Pilih **Work → Create execution plan**.
2. Isi goal ID atau slug.
3. Pilih strategy:
   - `dependency-first`
   - `priority-first`
   - `balanced`
4. Tentukan apakah task unassigned atau blocked perlu disertakan.
5. Klik **Run Action**.

Plan adalah snapshot. Jika goal atau task berubah, buat plan baru.

### Prepare dan Start Run

1. Gunakan quick action **Prepare Run** pada task atau pilih
   **Execution → Prepare run**.
2. Isi task reference, agent/provider, plan, base branch, dan timeout bila
   diperlukan.
3. Klik **Run Action**.
4. Pilih **Execution → Start run**.
5. Isi run ID.
6. Aktifkan **Approve**.
7. Klik **Run Action**.

Penting: pada versi Foundry ini, provider execution masih foreground-only.
Request web akan menunggu sampai provider run selesai, timeout, atau gagal.

### Prepare dan Complete Delivery

Alur delivery yang umum:

```text
prepared -> in_review -> approved -> integrated -> verified -> completed -> cleaned
```

Aksi yang relevan:

| Action | Kegunaan |
| --- | --- |
| Prepare delivery | Membuat delivery record dari run yang sukses. |
| Submit delivery | Mengirim delivery untuk human atau agent review. |
| Approve delivery | Mencatat approval review. |
| Reject delivery | Meminta perubahan. |
| Integrate delivery | Merge source branch ke target branch secara lokal. |
| Verify delivery | Menjalankan built-in verification dan mencatat test evidence. |
| Complete delivery | Menyelesaikan task setelah delivery diterima. |
| Clean delivery | Menghapus run worktree dan opsional menghapus branch. |
| Abort delivery | Menghentikan workflow delivery tanpa menghapus evidence. |

Aksi yang bisa mengubah Git history atau menghapus branch membutuhkan field
approval eksplisit. Branch deletion nonaktif secara default.

## Konvensi Field

Field list menerima input yang dipisah koma atau baris baru:

```text
agent-one, agent-two
```

atau:

```text
agent-one
agent-two
```

Reference umum bisa berupa ID atau slug jika service Foundry di bawahnya
mendukung keduanya.

## Catatan Keamanan

- Web UI bisa mengubah file `.foundry/` dan membuat run worktree.
- UI saat ini belum memiliki authentication layer; jalankan hanya di mesin
  lokal atau network yang tepercaya.
- Periksa JSON result sebelum dan sesudah aksi.
- Gunakan Git untuk memeriksa perubahan:

```sh
git status --short
git diff -- .foundry
```

- Provider execution dan delivery integration bisa memanggil tool eksternal
  dan operasi Git. Gunakan checkbox approval dan force dengan sengaja.

## Troubleshooting

Jika UI tidak bisa dibuka:

```sh
docker compose ps
docker compose logs foundry-web
```

Jika Docker belum berjalan, start Docker Desktop atau Docker daemon, lalu
jalankan:

```sh
docker compose up -d --build
```

Jika aksi gagal, panel Result akan menampilkan error dari service. Umumnya
penyebabnya adalah policy atau lifecycle check, seperti assignee belum ada,
approval belum dicentang, worktree dirty, dependency belum selesai, atau
status transition tidak valid.
