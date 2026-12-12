import { useCallback, useEffect, useRef, useState } from "react";
import { Sidebar } from "./components/Sidebar";
import { ToastHost, type ToastHostHandle, type ToastTone } from "./components/ToastHost";
import { UpdateModal } from "./components/UpdateModal";
import { formatError, havenampApi, subscribeWailsEvent } from "./lib/wailsBridge";
import type { DashboardState, NavPage } from "./types/havenamp";
import { DatabaseView } from "./views/DatabaseView";
import { HomeView } from "./views/HomeView";
import { LogsPortsView } from "./views/LogsPortsView";
import { ProjectsView } from "./views/ProjectsView";
import { SettingsView } from "./views/SettingsView";

interface TrayNoticeEvent {
  tone?: ToastTone;
  message?: string;
}

interface WindowVisibilityEvent {
  visible?: boolean;
}

export default function App() {
  const [page, setPage] = useState<NavPage>("home");
  const [dashboard, setDashboard] = useState<DashboardState | null>(null);
  const [appVersion, setAppVersion] = useState("");
  const [updateModalOpen, setUpdateModalOpen] = useState(false);
  const [droppedPaths, setDroppedPaths] = useState<string[]>([]);
  const [droppedSQLPath, setDroppedSQLPath] = useState<string | null>(null);
  const [droppedZipPath, setDroppedZipPath] = useState<string | null>(null);
  const [coldStartMs, setColdStartMs] = useState<number | null>(null);
  const [windowVisible, setWindowVisible] = useState(true);
  const [docHidden, setDocHidden] = useState(() =>
    typeof document !== "undefined" ? document.hidden : false
  );
  const toastRef = useRef<ToastHostHandle | null>(null);
  const coldStartRecordedRef = useRef(false);
  const dashboardInFlightRef = useRef(false);
  const lastDashboardJsonRef = useRef("");

  const isWindowActive = windowVisible && !docHidden;

  const notify = useCallback((tone: ToastTone, message: string) => {
    toastRef.current?.show(tone, message);
  }, []);

  useEffect(() => {
    havenampApi
      .GetAppVersion()
      .then((ver) => {
        if (ver) {
          setAppVersion(ver);
        }
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    const onVisChange = () => setDocHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisChange);
    const unsub = subscribeWailsEvent<WindowVisibilityEvent>("havenamp:window-visibility", (payload) => {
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
        const state = await havenampApi.GetDashboardState();
        if (!coldStartRecordedRef.current) {
          coldStartRecordedRef.current = true;
          setColdStartMs(Math.max(1, Math.round(performance.now())));
        }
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
    return subscribeWailsEvent<string[]>("havenamp:file-drop", (paths) => {
      if (!Array.isArray(paths) || paths.length === 0) {
        return;
      }
      const firstPath = paths[0];
      const lower = firstPath.toLowerCase();
      if (lower.endsWith(".zip") || (lower.endsWith(".php") && lower.includes("adminer"))) {
        setPage("settings");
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
    return subscribeWailsEvent<TrayNoticeEvent>("havenamp:state-changed", (payload) => {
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
        await havenampApi.SetMinimizeToTray(enabled);
        await refreshDashboard();
        notify(
          "ok",
          enabled
            ? "Tombol tutup akan menyembunyikan HavenAMP ke System Tray."
            : "Tombol tutup akan langsung menghentikan aplikasi."
        );
      } catch (err) {
        notify("err", formatError(err));
      }
    },
    [notify, refreshDashboard]
  );

  const handleQuitApp = useCallback(() => {
    havenampApi.QuitApp().catch((err) => notify("err", formatError(err)));
  }, [notify]);

  const currentAppVersion = dashboard?.appVersion || appVersion;

  return (
    <div className="app-shell">
      <Sidebar
        activePage={page}
        onSelect={setPage}
        dashboard={dashboard}
        appVersion={currentAppVersion}
        coldStartMs={coldStartMs}
        onToggleMinimizeToTray={handleToggleMinimizeToTray}
        onOpenUpdater={() => setUpdateModalOpen(true)}
        onQuitApp={handleQuitApp}
      />

      <main className="main-area">
        <div className="content-scroll">
          {page === "home" && (
            <HomeView
              dashboard={dashboard}
              onRefresh={refreshDashboard}
              onNotify={notify}
              onNavigate={setPage}
            />
          )}
          {page === "projects" && (
            <ProjectsView
              droppedPaths={droppedPaths}
              onConsumeDrop={consumeDrop}
              onRefreshDashboard={refreshDashboard}
              onNotify={notify}
              windowVisible={isWindowActive}
            />
          )}
          {page === "database" && (
            <DatabaseView
              droppedSQLPath={droppedSQLPath}
              onConsumeSQLDrop={consumeSQLDrop}
              onRefreshDashboard={refreshDashboard}
              onNotify={notify}
            />
          )}
          {page === "logs" && <LogsPortsView onNotify={notify} windowVisible={isWindowActive} />}
          {(page === "settings" || page === "modules") && (
            <SettingsView
              runtimeRoot={dashboard?.runtimeRoot ?? ""}
              appVersion={currentAppVersion}
              droppedZipPath={droppedZipPath}
              onConsumeZipDrop={consumeZipDrop}
              onRefreshDashboard={refreshDashboard}
              onOpenUpdater={() => setUpdateModalOpen(true)}
              onNavigateProjects={() => setPage("projects")}
              onNotify={notify}
            />
          )}
        </div>
      </main>

      <UpdateModal
        open={updateModalOpen}
        currentVersion={currentAppVersion}
        onClose={() => setUpdateModalOpen(false)}
        onUpdated={() => refreshDashboard()}
        onNotify={notify}
      />

      <ToastHost ref={toastRef} />
    </div>
  );
}