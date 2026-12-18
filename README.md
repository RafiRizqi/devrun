# devrun

`devrun` adalah CLI tool berbasis Go yang menggabungkan **DAG Task Runner paralel** dan **Environment Doctor** dalam satu konfigurasi `devrun.yaml`.

## Fitur Utama

- **DAG Task Runner & Eksekusi Paralel**:
  - Resolusi dependensi antar task menggunakan Directed Acyclic Graph (DAG).
  - Deteksi otomatis circular dependency lengkap dengan jalur siklusnya (`a -> b -> c -> a`).
  - Deduplikasi diamond dependency (task bersama hanya dijalankan satu kali).
  - Mode paralel (`parallel: true` di task atau flag `--parallel`) dengan live log streaming ber-prefix `[nama-task]` berwarna yang aman dari race condition.
  - Mode watch (`watch` / `ignore` di `devrun.yaml`, `-w`/`--watch`, `--watch-pattern`) untuk menjalankan ulang task otomatis dengan debounce dan restart bersih saat file berubah.
  - Dukungan `.env` file (`env_file`), `env` global maupun per-task, working directory (`dir`), custom `shell`, `--dry-run`, dan penghentian bersih process tree saat `Ctrl+C` atau fail-fast.
- **Smart `init` & Environment Doctor (`doctor`)**:
  - `devrun init` otomatis mendeteksi stack proyek (Go, Node/TS + package manager `npm`/`pnpm`/`yarn`/`bun` beserta script `package.json`, Python + `uv`/`poetry`, dan `.env.example`).
  - Mengecek ketersediaan binary di `PATH` beserta versi minimum (`min_version`).
  - Mengecek environment variable wajib (dari OS env + `.env` + config).
  - Mengecek keberadaan file/direktori wajib.
  - Mengecek status port TCP (`free` atau `listening`).
  - Menjalankan custom health-check command.
  - Mendukung `devrun doctor --fix` (menjalankan field `fix:` di `devrun.yaml` serta auto-copy aman `.env.example`/`.env.sample` ke `.env`, lalu re-check otomatis).
  - Mendukung pengecekan opsional (`required: false` -> status `WARN`, tidak menggagalkan exit code) dan output `--json` untuk CI/CD.

## Instalasi & Build

Pastikan Go 1.21+ sudah terpasang. Install langsung lewat `go install`:

```bash
go install github.com/RafiRizqi/devrun/cmd/devrun@latest
```

Atau build dari root repositori:

```bash
go build -o devrun.exe ./cmd/devrun   # Windows
go build -o devrun ./cmd/devrun       # Linux / macOS
```

## Struktur `devrun.yaml`

```yaml
version: 1
env_file: .env
# shell: powershell # opsional: cmd, powershell, pwsh, sh, bash

env:
  APP_ENV: development

doctor:
  tools:
    - name: go
      min_version: "1.21"
    - name: git
    - name: docker
      required: false
  env:
    - name: APP_ENV
      desc: Mode aplikasi
  files:
    - path: go.mod
      desc: Go module manifest
    - path: .env
      desc: File environment lokal (auto-fix dari .env.example saat `doctor --fix`)
  ports:
    - port: 8080
      host: 127.0.0.1
      expect: free
      label: HTTP Server
  commands:
    - name: git-check
      cmd: git --version

tasks:
  vet:
    desc: Jalankan go vet
    cmds:
      - go vet ./...

  test:
    desc: Jalankan unit test
    watch: ["**/*.go"]
    ignore: ["**/*_gen.go"]
    cmds:
      - go test -v ./...

  check:
    desc: Jalankan vet dan test secara paralel
    deps: [vet, test]
    parallel: true

  build:
    desc: Compile semua package
    deps: [check]
    cmds:
      - go build ./...
```

## Perintah CLI

| Perintah | Deskripsi |
| --- | --- |
| `devrun init [--force]` | Mendeteksi stack proyek dan membuat file starter `devrun.yaml` |
| `devrun list [--json]` | Menampilkan daftar seluruh task yang tersedia |
| `devrun doctor [--fix] [-y\|--yes] [--json]` | Menjalankan semua pemeriksaan environment (dan perbaikan otomatis jika `--fix`) |
| `devrun run <task...> [flags]` | Menjalankan satu atau beberapa task beserta dependensinya |
| `devrun version` | Menampilkan versi `devrun` dan versi Go runtime |

### Flag Global

- `-c, --config <path>`: lokasi file konfigurasi (default: `devrun.yaml`)
- `--env-file <path>`: file `.env` tambahan yang dimuat di atas `env_file` global
- `--no-color`: menonaktifkan warna ANSI (otomatis aktif juga jika `NO_COLOR` diset)

### Flag `devrun doctor`

- `--fix`: menampilkan rencana perbaikan lalu meminta konfirmasi `[y/N]` sebelum menjalankan perintah `fix:` untuk check yang gagal/warning serta menyalin `.env.example` / `.env.sample` ke `.env` secara aman, kemudian mengecek ulang environment
- `-y, --yes`: langsung menerapkan perbaikan `--fix` tanpa prompt konfirmasi (wajib dipakai jika digabung dengan `--json`)
- `--json`: menampilkan laporan doctor dalam format JSON

### Flag `devrun run`

- `--check`: menjalankan `devrun doctor` terlebih dahulu sebelum mengeksekusi task
- `-p, --parallel`: menjalankan seluruh task yang siap secara paralel
- `-w, --watch`: memantau perubahan file dan menjalankan ulang task secara otomatis
- `--watch-pattern <glob>`: menimpa pattern `watch` dari CLI (otomatis mengaktifkan mode watch; bisa diulang)
- `--dry-run`: menampilkan command yang akan dijalankan tanpa mengeksekusinya
- `--no-fail-fast`: tetap melanjutkan cabang task independen saat ada task lain yang gagal

## Contoh Penggunaan

```bash
# Buat konfigurasi awal (otomatis deteksi Go / Node / Python / .env.example)
devrun init

# Lihat daftar task
devrun list

# Validasi environment sebelum bekerja (dan perbaiki otomatis yang bisa diperbaiki)
devrun doctor
devrun doctor --fix

# Jalankan pengecekan environment lalu eksekusi task "check"
devrun run check --check

# Jalankan unit test otomatis setiap ada file .go yang berubah
devrun run test --watch

# Simulasi rencana eksekusi tanpa menjalankan command
devrun run build --dry-run
```
