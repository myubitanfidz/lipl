import { useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { DashboardState, SetupReport } from "../types/lipl";

interface HomeViewProps {
  dashboard: DashboardState | null;
  onRefresh: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function HomeView({ dashboard, onRefresh, onNotify }: HomeViewProps) {
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [setupReport, setSetupReport] = useState<SetupReport | null>(null);

  const runAction = async (key: string, fn: () => Promise<void>) => {
    setBusyKey(key);
    try {
      await fn();
      await onRefresh();
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleStartAll = () =>
    runAction("start-all", async () => {
      const res = await liplApi.StartAllServices();
      const detail = res.warnings?.length ? ` (${res.warnings.join(" | ")})` : "";
      onNotify(res.success ? "ok" : "warn", `${res.message}${detail}`);
    });

  const handleStopAll = () =>
    runAction("stop-all", async () => {
      const res = await liplApi.StopAllServices();
      onNotify(res.success ? "ok" : "warn", res.message);
    });

  const handleSetup = () =>
    runAction("setup", async () => {
      const report = await liplApi.RunFirstTimeSetup();
      setSetupReport(report);
      if (report.ready) {
        onNotify("ok", "First-Run Setup selesai. Semua layanan inti siap dijalankan.");
      } else {
        onNotify(
          "warn",
          `Setup selesai dengan binary belum terpasang: ${report.missingBinaries.join(", ")}`
        );
      }
    });

  const services = dashboard?.services ?? [];

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Beranda</h2>
          <p className="page-desc">
            Kendali utama layanan lokal Nginx, PHP FastCGI Pool, dan MySQL.
          </p>
        </div>

        <div className="btn-row">
          <button
            type="button"
            className="btn btn-primary"
            disabled={busyKey !== null}
            onClick={handleStartAll}
          >
            {busyKey === "start-all" ? "Menyalakan..." : "Start All"}
          </button>
          <button
            type="button"
            className="btn btn-danger"
            disabled={busyKey !== null}
            onClick={handleStopAll}
          >
            {busyKey === "stop-all" ? "Menghentikan..." : "Stop All"}
          </button>
        </div>
      </div>

      {dashboard && !dashboard.ready && (
        <div className="banner banner-warn">
          <strong>Binary server belum lengkap:</strong>{" "}
          <span className="mono">{dashboard.missingBinaries.join(", ")}</span>. Letakkan paket
          binary ke folder <span className="mono">{dashboard.runtimeRoot}\bin</span> lalu jalankan
          Setup Awal.
        </div>
      )}

      <div className="card-grid">
        {services.map((svc) => (
          <div className="card" key={svc.id}>
            <div className="card-top">
              <h3 className="card-title">{svc.name}</h3>
              {!svc.installed ? (
                <span className="pill pill-warn">Belum Terpasang</span>
              ) : svc.running ? (
                <span className="pill pill-ok">Berjalan</span>
              ) : (
                <span className="pill pill-muted">Berhenti</span>
              )}
            </div>

            <div className="muted" style={{ marginBottom: 12 }}>
              <div>
                Port: <span className="mono">{svc.port}</span>
              </div>
              <div>
                PID:{" "}
                <span className="mono">
                  {svc.pids.length > 0 ? svc.pids.join(", ") : "-"}
                </span>
              </div>
              {svc.lastError && (
                <div style={{ color: "#fca5a5", marginTop: 4 }}>{svc.lastError}</div>
              )}
            </div>

            <div className="btn-row">
              {svc.running ? (
                <>
                  <button
                    type="button"
                    className="btn btn-sm btn-danger"
                    disabled={busyKey !== null}
                    onClick={() =>
                      runAction(`stop-${svc.id}`, async () => {
                        await liplApi.StopService(svc.id);
                        onNotify("ok", `${svc.name} dihentikan.`);
                      })
                    }
                  >
                    Stop
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={busyKey !== null}
                    onClick={() =>
                      runAction(`reload-${svc.id}`, async () => {
                        await liplApi.ReloadService(svc.id);
                        onNotify("ok", `${svc.name} dimuat ulang.`);
                      })
                    }
                  >
                    Reload
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  className="btn btn-sm btn-success"
                  disabled={busyKey !== null || !svc.installed}
                  onClick={() =>
                    runAction(`start-${svc.id}`, async () => {
                      await liplApi.StartService(svc.id);
                      onNotify("ok", `${svc.name} aktif di port ${svc.port}.`);
                    })
                  }
                >
                  Start
                </button>
              )}
            </div>
          </div>
        ))}
      </div>

      <div className="card">
        <div className="card-top">
          <h3 className="card-title">Utilitas Cepat</h3>
          <span className="mono muted">{dashboard?.runtimeRoot || ""}</span>
        </div>
        <div className="btn-row">
          <button
            type="button"
            className="btn"
            disabled={busyKey !== null}
            onClick={handleSetup}
          >
            {busyKey === "setup" ? "Menyiapkan..." : "Jalankan Setup Awal Otomatis"}
          </button>
          <button
            type="button"
            className="btn"
            onClick={() =>
              liplApi.OpenTerminal().catch((err) => onNotify("err", formatError(err)))
            }
          >
            Buka Terminal (PATH PHP & MySQL)
          </button>
          <button
            type="button"
            className="btn"
            onClick={() =>
              liplApi.OpenRuntimeFolder().catch((err) => onNotify("err", formatError(err)))
            }
          >
            Buka Folder Runtime
          </button>
        </div>

        {setupReport && (
          <div style={{ marginTop: 14 }}>
            {setupReport.steps.map((step) => (
              <div
                key={step.key}
                style={{
                  display: "flex",
                  justifyContent: "space-between",
                  padding: "6px 0",
                  borderTop: "1px solid var(--border)",
                }}
              >
                <span>{step.title}</span>
                <span className="muted">{step.message}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}