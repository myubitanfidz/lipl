import type { DashboardState, NavPage } from "../types/lipl";

interface SidebarProps {
  activePage: NavPage;
  onSelect: (page: NavPage) => void;
  dashboard: DashboardState | null;
  onToggleMinimizeToTray: (enabled: boolean) => void;
  onQuitApp: () => void;
}

const NAV_ITEMS: Array<{ id: NavPage; label: string }> = [
  { id: "home", label: "Beranda" },
  { id: "projects", label: "Proyek" },
  { id: "database", label: "Database" },
  { id: "modules", label: "Modul & Versi" },
  { id: "logs", label: "Log & Port" },
  { id: "settings", label: "Pengaturan" },
];

export function Sidebar({
  activePage,
  onSelect,
  dashboard,
  onToggleMinimizeToTray,
  onQuitApp,
}: SidebarProps) {
  const runningCount = dashboard?.services.filter((s) => s.running).length ?? 0;
  const totalServices = dashboard?.services.length ?? 3;
  const minimizeToTray = dashboard?.config.minimizeToTray ?? true;

  return (
    <aside className="sidebar">
      <div>
        <div className="brand">
          <h1 className="brand-title">lipl v1.0</h1>
          <p className="brand-sub">Lingkungan Pengembangan Lokal</p>
        </div>

        <nav className="nav-list">
          {NAV_ITEMS.map((item) => {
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
                className={`nav-item ${activePage === item.id ? "active" : ""}`}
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
        <div>
          PHP Aktif:{" "}
          <span className="mono">{dashboard?.config.activePhpVersion || "belum diatur"}</span>
        </div>
        <div style={{ marginTop: 4 }}>
          Layanan Aktif: <strong>{runningCount}</strong> dari {totalServices}
        </div>

        <label
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            marginTop: 12,
            cursor: "pointer",
          }}
        >
          <input
            type="checkbox"
            checked={minimizeToTray}
            onChange={(e) => onToggleMinimizeToTray(e.target.checked)}
          />
          <span>Minimize ke Tray</span>
        </label>

        <button
          type="button"
          className="btn btn-sm btn-danger"
          style={{ width: "100%", marginTop: 10 }}
          onClick={onQuitApp}
        >
          Keluar Aplikasi
        </button>
      </div>
    </aside>
  );
}