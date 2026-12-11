# HavenAMP v1.3.0 — Repo Map

Stack: Go 1.26 + Wails v2.17.1 + React 19.1 + TypeScript 5.6 + Vite 7 (Windows-focused portable local web server).

## Directory Tree (max depth 3)
```text
.
├── main.go                          # Wails app entrypoint (43L)
├── app.go                           # App struct, lifecycle, service orchestration (807L)
├── app_actions.go                   # Wails IPC bindings: vhost, DB, SSL, share, logs, installer, composer, scaffold, updater (1853L)
├── app_settings.go                  # Wails IPC bindings: config, php.ini, PATH, tray (226L)
├── app_test.go                      # Root App tests (405L)
├── build.ps1                        # Build & portable ZIP packaging script
├── wails.json                       # Wails project config (HavenAMP)
├── build/
│   ├── appicon.svg                  # Vector HavenAMP logo (512x512)
│   ├── appicon.png                  # Master desktop icon (1024x1024)
│   └── windows/                     # icon.ico, info.json, wails.exe.manifest, installer/
├── cmd/havenamp-hosts/main.go       # UAC-elevated helper binary for Windows hosts file (127L)
├── internal/
│   ├── composer/composer.go         # Portable composer.phar management & execution (310L)
│   ├── config/config.go             # App config JSON load/save & defaults (215L)
│   ├── core/
│   │   ├── process.go               # ServiceSupervisor, process spawn/stop, Job Object/cleanup (610L)
│   │   ├── port.go                  # Native Win32 GetExtendedTcpTable port scanner (229L)
│   │   ├── port_conflict.go         # Port conflict detection & one-click port remapping (305L)
│   │   ├── pidstore.go              # PID persistence & orphan cleanup (159L)
│   │   ├── memory.go                # Process RSS memory usage reader (49L)
│   │   └── logs.go                  # Log tailer & ring buffer (151L)
│   ├── db/mysql_manager.go          # MySQL CLI wrapper: DB list/create/drop/import/export (323L)
│   ├── drivers/
│   │   ├── driver.go                # ServiceDriver interface & registry (152L)
│   │   ├── nginx.go                 # Nginx driver & config generation (348L)
│   │   ├── php.go                   # PHP-CGI FastCGI driver (341L)
│   │   ├── mysql.go                 # MySQLd driver & init (271L)
│   │   └── version_cache.go         # Runtime version detection cache (107L)
│   ├── installer/zip_installer.go   # Module ZIP extractor & version installer (562L)
│   ├── project/
│   │   ├── scaffold.go              # Laravel/PHP project scaffolding & DB wiring (509L)
│   │   └── envpatch.go              # .env patching helper (164L)
│   ├── setup/
│   │   ├── setup.go                 # Runtime directory bootstrap & first-run setup (323L)
│   │   └── health.go                # System/binary/port health checks (425L)
│   ├── share/tunnel.go              # Local sharing tunnel supervisor (Cloudflare & ngrok) (1148L)
│   ├── ssl/
│   │   ├── ca.go                    # Local Root CA & ECDSA leaf cert generator (302L)
│   │   └── trust_windows.go         # Windows Root CA trust store integration (78L)
│   ├── sys/
│   │   ├── tray.go                  # Native Win32 system tray icon & menu (479L)
│   │   ├── phpini.go                # php.ini parser/editor (369L)
│   │   ├── phpini_quick.go          # Quick php.ini presets/settings (156L)
│   │   ├── devtools.go              # Windows Terminal / PowerShell / VS Code launcher with runtime PATH (206L)
│   │   ├── junction.go              # NTFS directory junction switcher (226L)
│   │   └── path.go                  # Windows user PATH management (170L)
│   ├── updater/
│   │   ├── updater.go               # GitHub Releases check & package downloader (496L)
│   │   ├── apply.go                 # Core/Full/Runtime non-destructive update applier (663L)
│   │   └── helper_windows.go        # Detached Windows self-update helper (191L)
│   └── vhost/
│       ├── registry.go              # Vhost registry & domain management (338L)
│       ├── nginx_gen.go             # Per-site Nginx server block generator (273L)
│       ├── uac_runner.go            # UAC ShellExecuteW runner for havenamp-hosts.exe (252L)
│       ├── hosts.go                 # Windows hosts file parser/mutator (216L)
│       └── adminer.go               # Built-in Adminer (db.test) vhost/setup & dual-theme CSS (128L)
└── frontend/
    ├── package.json                 # React 19, Vite 7, TS 5.6
    └── src/
        ├── main.tsx                 # React root mount (12L)
        ├── App.tsx                  # Main shell, polling/events, view router (224L)
        ├── lib/wailsBridge.ts       # Typed Wails IPC bridge wrapper (225L)
        ├── types/havenamp.ts        # Shared TS interfaces (310L)
        ├── components/              # HavenAMPLogo (38L), Sidebar (130L), PortConflictBanner (83L),
        │                            # NewProjectModal (501L), UpdateModal (336L), ToastHost (176L)
        └── views/                   # HomeView (555L), ProjectsView (1134L), DatabaseView (419L),
                                     # ModulesView (352L), LogsPortsView (256L), SettingsView (599L)
```

## Entry Points & Config
- Backend: `main.go` -> `NewApp()` in `app.go`, binds `App` methods to Wails v2 runtime.
- UAC Helper: `cmd/havenamp-hosts/main.go` -> invoked elevated by `internal/vhost/uac_runner.go`.
- Frontend: `frontend/src/main.tsx` -> `frontend/src/App.tsx` -> `frontend/src/lib/wailsBridge.ts`.

## Build, Test & Verify Commands
- Go tests (with race): `go test -race ./...`
- Go vet: `go vet ./...`
- Go benchmarks/profile: `go test -bench=. -benchmem ./...`
- Frontend typecheck & build: `cd frontend; npm run build`
- Full build: `.\build.ps1`
