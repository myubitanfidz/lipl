# lipl v1.0.0 — Repo Map

Stack: Go 1.26 + Wails v2.17.1 + React 19.1 + TypeScript 5.6 + Vite 7 (Windows-focused local dev environment).

## Directory Tree (max depth 3)
```text
.
├── main.go                       # Wails app entrypoint (43L)
├── app.go                        # App struct, lifecycle, service orchestration (613L)
├── app_actions.go                # Wails IPC bindings: vhost, DB, SSL, share, logs, installer (1061L)
├── app_settings.go               # Wails IPC bindings: config, php.ini, PATH, tray (226L)
├── app_test.go                   # Root App tests (288L)
├── build.ps1                     # Build & portable ZIP packaging script
├── wails.json                    # Wails project config
├── cmd/lipl-hosts/main.go        # UAC-elevated helper binary for Windows hosts file (107L)
├── internal/
│   ├── config/config.go          # App config JSON load/save & defaults (177L)
│   ├── core/
│   │   ├── process.go            # ServiceSupervisor, process spawn/stop, Job Object/cleanup (510L)
│   │   ├── port.go               # Native Win32 GetExtendedTcpTable port scanner (215L)
│   │   ├── pidstore.go           # PID persistence & orphan cleanup (141L)
│   │   └── logs.go               # Log tailer & ring buffer (151L)
│   ├── db/mysql_manager.go       # MySQL CLI wrapper: DB list/create/drop/import/export (312L)
│   ├── drivers/
│   │   ├── driver.go             # ServiceDriver interface & registry (150L)
│   │   ├── nginx.go              # Nginx driver & config generation (339L)
│   │   ├── php.go                # PHP-CGI FastCGI driver (341L)
│   │   └── mysql.go              # MySQLd driver & init (262L)
│   ├── installer/zip_installer.go # Module ZIP extractor & version installer (539L)
│   ├── setup/
│   │   ├── setup.go              # Runtime directory bootstrap & first-run setup (323L)
│   │   └── health.go             # System/binary/port health checks (425L)
│   ├── share/tunnel.go           # Local sharing tunnel supervisor (466L)
│   ├── ssl/
│   │   ├── ca.go                 # Local Root CA & ECDSA leaf cert generator (298L)
│   │   └── trust_windows.go      # Windows Root CA trust store integration (70L)
│   ├── sys/
│   │   ├── tray.go               # Native Win32 system tray icon & menu (478L)
│   │   ├── phpini.go             # php.ini parser/editor (369L)
│   │   ├── junction.go           # NTFS directory junction switcher (185L)
│   │   └── path.go               # Windows user PATH management (170L)
│   └── vhost/
│       ├── registry.go           # Vhost registry & domain management (338L)
│       ├── nginx_gen.go          # Per-site Nginx server block generator (273L)
│       ├── uac_runner.go         # UAC ShellExecuteW runner for lipl-hosts.exe (252L)
│       ├── hosts.go              # Windows hosts file parser/mutator (216L)
│       └── adminer.go            # Built-in Adminer (db.test) vhost/setup (68L)
└── frontend/
    ├── package.json              # React 19, Vite 7, TS 5.6
    └── src/
        ├── main.tsx              # React root mount (12L)
        ├── App.tsx               # Main shell, polling/events, view router (210L)
        ├── lib/wailsBridge.ts    # Typed Wails IPC bridge wrapper (181L)
        ├── types/lipl.ts         # Shared TS interfaces (211L)
        ├── components/Sidebar.tsx # Navigation & quick status (91L)
        └── views/                # HomeView (214L), ProjectsView (543L), DatabaseView (377L),
                                  # ModulesView (305L), LogsPortsView (199L), SettingsView (314L)
```

## Entry Points & Config
- Backend: `main.go` -> `NewApp()` in `app.go`, binds `App` methods to Wails v2 runtime.
- UAC Helper: `cmd/lipl-hosts/main.go` -> invoked elevated by `internal/vhost/uac_runner.go`.
- Frontend: `frontend/src/main.tsx` -> `frontend/src/App.tsx` -> `frontend/src/lib/wailsBridge.ts`.

## Build, Test & Verify Commands
- Go tests (with race): `go test -race ./...`
- Go vet: `go vet ./...`
- Go benchmarks/profile: `go test -bench=. -benchmem ./...`
- Frontend typecheck & build: `cd frontend; npm run build`
- Full build: `.\build.ps1`
