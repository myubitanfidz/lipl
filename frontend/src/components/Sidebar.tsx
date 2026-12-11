import type { DashboardState, NavPage } from "../types/havenamp";
import { HavenAMPLogo } from "./HavenAMPLogo";

interface SidebarProps {
  activePage: NavPage;
  onSelect: (page: NavPage) => void;
  dashboard: DashboardState | null;
  appVersion?: string;
  coldStartMs: number | null;
  onToggleMinimizeToTray: (enabled: boolean) => void;
  onOpenUpdater?: () => void;
  onQuitApp: () => void;
}

const NAV_ITEMS: Array<{ id: NavPage; label: string }> = [
  { id: "home", label: "Overview" },
  { id: "projects", label: "Projects" },
  { id: "database", label: "Database" },
  { id: "logs", label: "Logs & Ports" },
  { id: "settings", label: "Settings" },
];

export function Sidebar({
  activePage,
  onSelect,
  dashboard,
  appVersion,
  coldStartMs,
  onToggleMinimizeToTray,
  onOpenUpdater,
  onQuitApp,
}: SidebarProps) {
  const rawVersion = (dashboard?.appVersion || appVersion || "").trim().replace(/^v/i, "");
  const displayVersion = rawVersion ? `v${rawVersion}` : "...";
  const runningCount = dashboard?.services.filter((s) => s.running).length ?? 0;
  const totalServices = dashboard?.services.length ?? 3;
  const mysqlSvc = dashboard?.services.find((s) => s.id === "mysql");
  const mysqlRamText =
    mysqlSvc?.running && mysqlSvc.memoryMB > 0
      ? `${mysqlSvc.memoryMB.toFixed(1)} MB`
      : "-";
  const minimizeToTray = dashboard?.config.minimizeToTray ?? true;
  const effectivePage: NavPage = activePage === "modules" ? "settings" : activePage;

  const readyDotClass = !dashboard
    ? "dot dot-muted"
    : dashboard.ready
      ? "dot dot-ok"
      : "dot dot-warn";
  const readyLabel = !dashboard ? "Loading..." : dashboard.ready ? "Ready" : "Setup needed";

  return (
    <aside className="sidebar">
      <div>
        <div className="brand">
          <div className="brand-row">
            <div className="brand-id">
              <HavenAMPLogo size={24} />
              <h1 className="brand-title">HavenAMP</h1>
            </div>
            <button
              type="button"
              className="brand-version brand-version-btn"
              onClick={onOpenUpdater}
              title="Cek pembaruan HavenAMP"
            >
              {displayVersion}
            </button>
          </div>
          <p className="brand-sub">Local stack panel</p>
        </div>

        <nav className="nav-list" aria-label="Main navigation">
          {NAV_ITEMS.map((item) => {
            const isActive = effectivePage === item.id;
            const badge =
              item.id === "projects"
                ? String(dashboard?.projectCount ?? 0)
                : item.id === "home"
                  ? `${runningCount}/${totalServices}`
                  : null;

            return (
              <button
                key={item.id}
                type="button"
                className={`nav-item ${isActive ? "active" : ""}`}
                aria-current={isActive ? "page" : undefined}
                onClick={() => onSelect(item.id)}
              >
                <span>{item.label}</span>
                {badge !== null && <span className="nav-badge">{badge}</span>}
              </button>
            );
          })}
        </nav>
      </div>

      <div className="sidebar-footer">
        <div className="telemetry-list">
          <div className="telemetry-row" title="WebView load to first dashboard snapshot">
            <span className="telemetry-label">Cold start</span>
            <span className="telemetry-val">{coldStartMs !== null ? `${coldStartMs} ms` : "—"}</span>
          </div>
          <div className="telemetry-row" title="Live MySQL working set memory">
            <span className="telemetry-label">MySQL RAM</span>
            <span className="telemetry-val">{mysqlRamText}</span>
          </div>
          <div className="telemetry-row">
            <span className="telemetry-label">PHP</span>
            <span className="telemetry-val">{dashboard?.config.activePhpVersion || "—"}</span>
          </div>
        </div>

        <div className="sidebar-ready">
          <span className={readyDotClass} aria-hidden="true" />
          <span>{readyLabel}</span>
        </div>

        <div className="sidebar-controls">
          <label className="check-label">
            <input
              type="checkbox"
              checked={minimizeToTray}
              onChange={(e) => onToggleMinimizeToTray(e.target.checked)}
            />
            <span>Minimize to tray</span>
          </label>

          <button
            type="button"
            className="btn btn-xs btn-danger-ghost"
            onClick={onQuitApp}
          >
            Quit
          </button>
        </div>
      </div>
    </aside>
  );
}
