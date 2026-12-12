# HavenAMP v1.4.1 — Repo Map

Stack: Go 1.26.0 + Wails v2.17.1 + React 19.1 + TypeScript 5.6 + Vite 7 (Windows portable local web server).

## Directory Tree (max depth 3)
```text
.
├── main.go                          # Wails entrypoint (46L)
├── app.go                           # App struct, lifecycle, service orchestration (826L)
├── app_actions.go                   # Wails IPC bindings: vhost, DB, SSL, share, logs, installer, composer, scaffold, updater (1884L)
├── app_settings.go                  # Wails IPC bindings: config, php.ini, PATH, tray (226L)
├── app_test.go                      # Root App tests (405L)
├── build.ps1                        # Production build & POSIX ZIP packaging script (214L)
├── wails.json                       # Wails v2 project config
├── .github/workflows/release.yml    # Windows GitHub Release workflow
├── cmd/havenamp-hosts/main.go       # UAC-elevated helper for Windows hosts file (127L)
├── internal/
│   ├── composer/composer.go         # Portable composer.phar management & execution (310L)
│   ├── config/config.go             # AppConfig JSON load/save & defaults (218L)
│   ├── core/
│   │   ├── process.go               # ServiceSupervisor, process spawn/stop, Job Object (610L)
│   │   ├── port.go                  # Native Win32 GetExtendedTcpTable port scanner (229L)
│   │   ├── port_conflict.go         # Port conflict detection & one-click port remapping (613L)
│   │   ├── pidstore.go              # PID persistence & orphan cleanup (159L)
│   │   ├── memory.go                # Process RSS memory usage reader (49L)
│   │   └── logs.go                  # Cached log tailer & ring buffer (151L)
│   ├── db/mysql_manager.go          # MySQL CLI wrapper: DB list/create/drop/import/export (323L)
│   ├── drivers/                     # driver.go (152L), nginx.go (357L), php.go (361L), mysql.go (280L), version_cache.go (107L)
│   ├── installer/zip_installer.go   # Module ZIP extractor & version installer (752L)
│   ├── project/                     # scaffold.go (509L), envpatch.go (164L)
│   ├── setup/                       # setup.go (323L), health.go (425L)
│   ├── share/tunnel.go              # Local sharing tunnel supervisor (Cloudflare/ngrok) (1148L)
│   ├── ssl/                         # ca.go (302L), trust_windows.go (78L)
│   ├── sys/                         # tray.go (594L), phpini.go (369L), phpini_quick.go (156L), devtools.go (206L), junction.go (226L), path.go (170L)
│   ├── updater/                     # updater.go (632L), apply.go (667L), helper_windows.go (191L)
│   └── vhost/                       # registry.go (338L), nginx_gen.go (273L), uac_runner.go (252L), hosts.go (251L), adminer.go (130L)
└── frontend/
    ├── package.json                 # React 19, Vite 7, TS 5.6
    ├── vite.config.ts               # Vite React config
    └── src/
        ├── main.tsx, App.tsx (225L), App.css (52L), style.css (23L), styles/app.css (1946L)
        ├── lib/wailsBridge.ts (225L), types/havenamp.ts (310L)
        ├── components/              # HavenAMPLogo (38L), Sidebar (130L), PortConflictBanner (83L), NewProjectModal (501L), UpdateModal (336L), ToastHost (176L)
        └── views/                   # HomeView (539L), ProjectsView (1134L), DatabaseView (419L), ModulesView (462L), LogsPortsView (256L), SettingsView (899L)
```

## Entry Points & Contracts
- Backend: `main.go` -> `NewApp()` in `app.go`; exported `App` methods bound to Wails v2 IPC (`frontend/src/lib/wailsBridge.ts`).
- UAC Helper: `cmd/havenamp-hosts/main.go` -> invoked elevated by `internal/vhost/uac_runner.go`.
- Frontend: `frontend/src/main.tsx` -> `frontend/src/App.tsx`.

## Verification Commands
- Go vet: `go vet ./...`
- Go tests: `go test -count=1 ./...`
- Go benchmarks: `go test -run '^$' -bench '.' -benchmem -count 3 ./internal/core ./internal/share`
- Frontend typecheck + build: `cd frontend; npm run build`
- Full production + Core ZIP build: `.\build.ps1 -SkipTests -Version 1.4.1 -PackageRelease`
