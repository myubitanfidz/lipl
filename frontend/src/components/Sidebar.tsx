import type { DashboardState, NavPage } from "../types/lipl";

interface SidebarProps {
  activePage: NavPage;
  onSelect: (page: NavPage) => void;
  dashboard: DashboardState | null;
}

const NAV_ITEMS: Array<{ id: NavPage; label: string }> = [
  { id: "home", label: "Beranda" },
  { id: "projects", label: "Proyek" },
  { id: "database", label: "Database" },
  { id: "modules", label: "Modul & Versi" },
  { id: "logs", label: "Log & Port" },
];

export function Sidebar({ activePage, onSelect, dashboard }: SidebarProps) {
  const runningCount = dashboard?.services.filter((s) => s.running).length ?? 0;
  const totalServices = dashboard?.services.length ?? 3;

  return (
    <aside className="sidebar">
      <div>
        <div className="brand">
          <h1 className="brand-title">lipl</h1>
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
      </div>
    </aside>
  );
}