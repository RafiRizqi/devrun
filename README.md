# devrun

`devrun` adalah CLI tool berbasis Go yang menggabungkan **DAG Task Runner paralel** dan **Environment Doctor** dalam satu konfigurasi `devrun.yaml`.

## Fitur Utama

- **DAG Task Runner & Eksekusi Paralel**:
  - Resolusi dependensi antar task menggunakan Directed Acyclic Graph (DAG).
  - Deteksi otomatis circular dependency lengkap dengan jalur siklusnya (`a -> b -> c -> a`).
  - Deduplikasi diamond dependency (task bersama hanya dijalankan satu kali).
  - Mode paralel (`parallel: true` di task atau flag `--parallel`) dengan live log streaming ber-prefix `[nama-task]` berwarna yang aman dari race condition.
  - Dukungan `.env` file (`env_file`), `env` global maupun per-task, working directory (`dir`), custom `shell`, `--dry-run`, dan penghentian bersih process tree saat `Ctrl+C` atau fail-fast.
- **Environment Doctor (`doctor`)**:
  - Mengecek ketersediaan binary di `PATH` beserta versi minimum (`min_version`).
  - Mengecek environment variable wajib (dari OS env + `.env` + config).
  - Mengecek keberadaan file/direktori wajib.
  - Mengecek status port TCP (`free` atau `listening`).
  - Menjalankan custom health-check command.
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
| `devrun init [--force]` | Membuat file starter `devrun.yaml` |
| `devrun list [--json]` | Menampilkan daftar seluruh task yang tersedia |
| `devrun doctor [--json]` | Menjalankan semua pemeriksaan environment |
| `devrun run <task...> [flags]` | Menjalankan satu atau beberapa task beserta dependensinya |
| `devrun version` | Menampilkan versi `devrun` dan versi Go runtime |

### Flag Global

- `-c, --config <path>`: lokasi file konfigurasi (default: `devrun.yaml`)
- `--env-file <path>`: file `.env` tambahan yang dimuat di atas `env_file` global
- `--no-color`: menonaktifkan warna ANSI (otomatis aktif juga jika `NO_COLOR` diset)

### Flag `devrun run`

- `--check`: menjalankan `devrun doctor` terlebih dahulu sebelum mengeksekusi task
- `-p, --parallel`: menjalankan seluruh task yang siap secara paralel
- `--dry-run`: menampilkan command yang akan dijalankan tanpa mengeksekusinya
- `--no-fail-fast`: tetap melanjutkan cabang task independen saat ada task lain yang gagal

## Contoh Penggunaan

```bash
# Buat konfigurasi awal
devrun init

# Lihat daftar task
devrun list

# Validasi environment sebelum bekerja
devrun doctor

# Jalankan pengecekan environment lalu eksekusi task "check"
devrun run check --check

# Simulasi rencana eksekusi tanpa menjalankan command
devrun run build --dry-run
```
