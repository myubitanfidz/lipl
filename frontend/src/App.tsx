import { useCallback, useEffect, useRef, useState } from "react";
import { Sidebar } from "./components/Sidebar";
import { formatError, liplApi, subscribeWailsEvent } from "./lib/wailsBridge";
import type { DashboardState, NavPage } from "./types/lipl";
import { DatabaseView } from "./views/DatabaseView";
import { HomeView } from "./views/HomeView";
import { LogsPortsView } from "./views/LogsPortsView";
import { ModulesView } from "./views/ModulesView";
import { ProjectsView } from "./views/ProjectsView";
import { SettingsView } from "./views/SettingsView";

interface ToastState {
  tone: "ok" | "warn" | "err";
  message: string;
}

interface TrayNoticeEvent {
  tone?: "ok" | "warn" | "err";
  message?: string;
}

interface WindowVisibilityEvent {
  visible?: boolean;
}

export default function App() {
  const [page, setPage] = useState<NavPage>("home");
  const [dashboard, setDashboard] = useState<DashboardState | null>(null);
  const [droppedPaths, setDroppedPaths] = useState<string[]>([]);
  const [droppedSQLPath, setDroppedSQLPath] = useState<string | null>(null);
  const [droppedZipPath, setDroppedZipPath] = useState<string | null>(null);
  const [toast, setToast] = useState<ToastState | null>(null);
  const [windowVisible, setWindowVisible] = useState(true);
  const [docHidden, setDocHidden] = useState(() =>
    typeof document !== "undefined" ? document.hidden : false
  );
  const dashboardInFlightRef = useRef(false);
  const lastDashboardJsonRef = useRef("");

  const isWindowActive = windowVisible && !docHidden;

  const notify = useCallback((tone: "ok" | "warn" | "err", message: string) => {
    setToast({ tone, message });
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 5000);
    return () => window.clearTimeout(timer);
  }, [toast]);

  useEffect(() => {
    const onVisChange = () => setDocHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisChange);
    const unsub = subscribeWailsEvent<WindowVisibilityEvent>("lipl:window-visibility", (payload) => {
      if (typeof payload?.visible === "boolean") {
        setWindowVisible(payload.visible);
      }
    });
    return () => {
      document.removeEventListener("visibilitychange", onVisChange);
      unsub();
    };
  }, []);

  const refreshDashboard = useCallback(
    async (skipIfBusy = false) => {
      if (skipIfBusy && dashboardInFlightRef.current) {
        return;
      }
      dashboardInFlightRef.current = true;
      try {
        const state = await liplApi.GetDashboardState();
        const serialized = JSON.stringify(state);
        if (serialized !== lastDashboardJsonRef.current) {
          lastDashboardJsonRef.current = serialized;
          setDashboard(state);
        }
      } catch (err) {
        notify("err", formatError(err));
      } finally {
        dashboardInFlightRef.current = false;
      }
    },
    [notify]
  );

  useEffect(() => {
    if (!isWindowActive) {
      return;
    }
    void refreshDashboard();
    const timer = window.setInterval(() => {
      if (document.hidden || !isWindowActive) {
        return;
      }
      void refreshDashboard(true);
    }, 4000);
    return () => window.clearInterval(timer);
  }, [isWindowActive, refreshDashboard]);

  // Arahkan file .zip ke Modul & Versi, .sql ke Database, dan folder ke Proyek.
  useEffect(() => {
    return subscribeWailsEvent<string[]>("lipl:file-drop", (paths) => {
      if (!Array.isArray(paths) || paths.length === 0) {
        return;
      }
      const firstPath = paths[0];
      const lower = firstPath.toLowerCase();
      if (lower.endsWith(".zip")) {
        setPage("modules");
        setDroppedZipPath(firstPath);
        return;
      }
      if (lower.endsWith(".sql")) {
        setPage("database");
        setDroppedSQLPath(firstPath);
        return;
      }
      setPage("projects");
      setDroppedPaths(paths);
    });
  }, []);

  useEffect(() => {
    return subscribeWailsEvent<TrayNoticeEvent>("lipl:state-changed", (payload) => {
      void refreshDashboard();
      if (payload?.message) {
        notify(payload.tone ?? "ok", payload.message);
      }
    });
  }, [notify, refreshDashboard]);

  const consumeDrop = useCallback(() => {
    setDroppedPaths([]);
  }, []);

  const consumeSQLDrop = useCallback(() => {
    setDroppedSQLPath(null);
  }, []);

  const consumeZipDrop = useCallback(() => {
    setDroppedZipPath(null);
  }, []);

  const handleToggleMinimizeToTray = useCallback(
    async (enabled: boolean) => {
      try {
        await liplApi.SetMinimizeToTray(enabled);
        await refreshDashboard();
        notify(
          "ok",
          enabled
            ? "Tombol tutup akan menyembunyikan lipl ke System Tray."
            : "Tombol tutup akan langsung menghentikan aplikasi."
        );
      } catch (err) {
        notify("err", formatError(err));
      }
    },
    [notify, refreshDashboard]
  );

  const handleQuitApp = useCallback(() => {
    liplApi.QuitApp().catch((err) => notify("err", formatError(err)));
  }, [notify]);

  return (
    <div className="app-shell">
      <Sidebar
        activePage={page}
        onSelect={setPage}
        dashboard={dashboard}
        onToggleMinimizeToTray={handleToggleMinimizeToTray}
        onQuitApp={handleQuitApp}
      />

      <main className="main-area">
        <div className="content-scroll">
          {page === "home" && (
            <HomeView
              dashboard={dashboard}
              onRefresh={() => refreshDashboard()}
              onNotify={notify}
            />
          )}
          {page === "projects" && (
            <ProjectsView
              droppedPaths={droppedPaths}
              onConsumeDrop={consumeDrop}
              onRefreshDashboard={() => refreshDashboard()}
              onNotify={notify}
              windowVisible={isWindowActive}
            />
          )}
          {page === "database" && (
            <DatabaseView
              droppedSQLPath={droppedSQLPath}
              onConsumeSQLDrop={consumeSQLDrop}
              onRefreshDashboard={() => refreshDashboard()}
              onNotify={notify}
            />
          )}
          {page === "modules" && (
            <ModulesView
              droppedZipPath={droppedZipPath}
              onConsumeZipDrop={consumeZipDrop}
              onRefreshDashboard={() => refreshDashboard()}
              onNotify={notify}
            />
          )}
          {page === "logs" && <LogsPortsView onNotify={notify} windowVisible={isWindowActive} />}
          {page === "settings" && (
            <SettingsView
              runtimeRoot={dashboard?.runtimeRoot ?? ""}
              onRefreshDashboard={() => refreshDashboard()}
              onNotify={notify}
            />
          )}
        </div>
      </main>

      {toast && (
        <div className={`toast toast-${toast.tone}`} role="status">
          {toast.message}
        </div>
      )}
    </div>
  );
}