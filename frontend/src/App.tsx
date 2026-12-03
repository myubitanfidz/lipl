import { useCallback, useEffect, useState } from "react";
import { Sidebar } from "./components/Sidebar";
import { formatError, liplApi, subscribeWailsEvent } from "./lib/wailsBridge";
import type { DashboardState, NavPage } from "./types/lipl";
import { DatabaseView } from "./views/DatabaseView";
import { HomeView } from "./views/HomeView";
import { LogsPortsView } from "./views/LogsPortsView";
import { ModulesView } from "./views/ModulesView";
import { ProjectsView } from "./views/ProjectsView";

interface ToastState {
  tone: "ok" | "warn" | "err";
  message: string;
}

export default function App() {
  const [page, setPage] = useState<NavPage>("home");
  const [dashboard, setDashboard] = useState<DashboardState | null>(null);
  const [droppedPaths, setDroppedPaths] = useState<string[]>([]);
  const [toast, setToast] = useState<ToastState | null>(null);

  const notify = useCallback((tone: "ok" | "warn" | "err", message: string) => {
    setToast({ tone, message });
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 5000);
    return () => window.clearTimeout(timer);
  }, [toast]);

  const refreshDashboard = useCallback(async () => {
    try {
      const state = await liplApi.GetDashboardState();
      setDashboard(state);
    } catch (err) {
      notify("err", formatError(err));
    }
  }, [notify]);

  useEffect(() => {
    void refreshDashboard();
    const timer = window.setInterval(() => {
      void refreshDashboard();
    }, 4000);
    return () => window.clearInterval(timer);
  }, [refreshDashboard]);

  // Terima event drag-and-drop path absolut dari Windows Explorer lalu arahkan ke menu Proyek.
  useEffect(() => {
    return subscribeWailsEvent<string[]>("lipl:file-drop", (paths) => {
      if (Array.isArray(paths) && paths.length > 0) {
        setPage("projects");
        setDroppedPaths(paths);
      }
    });
  }, []);

  const consumeDrop = useCallback(() => {
    setDroppedPaths([]);
  }, []);

  return (
    <div className="app-shell">
      <Sidebar activePage={page} onSelect={setPage} dashboard={dashboard} />

      <main className="main-area">
        <div className="content-scroll">
          {page === "home" && (
            <HomeView
              dashboard={dashboard}
              onRefresh={refreshDashboard}
              onNotify={notify}
            />
          )}
          {page === "projects" && (
            <ProjectsView
              droppedPaths={droppedPaths}
              onConsumeDrop={consumeDrop}
              onRefreshDashboard={refreshDashboard}
              onNotify={notify}
            />
          )}
          {page === "database" && (
            <DatabaseView
              onRefreshDashboard={refreshDashboard}
              onNotify={notify}
            />
          )}
          {page === "modules" && (
            <ModulesView
              onRefreshDashboard={refreshDashboard}
              onNotify={notify}
            />
          )}
          {page === "logs" && <LogsPortsView onNotify={notify} />}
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