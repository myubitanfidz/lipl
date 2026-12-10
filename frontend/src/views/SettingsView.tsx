import { useCallback, useEffect, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { HealthReport, SettingsPayload } from "../types/lipl";
import { ModulesView } from "./ModulesView";

interface SettingsViewProps {
  runtimeRoot: string;
  appVersion?: string;
  droppedZipPath?: string | null;
  onConsumeZipDrop?: () => void;
  onRefreshDashboard: () => Promise<void>;
  onOpenUpdater?: () => void;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

const noop = () => {};

const DEFAULT_FORM: SettingsPayload = {
  httpPort: 80,
  httpsPort: 443,
  mysqlPort: 3306,
  phpCgiBasePort: 9001,
  phpPoolWorkers: 4,
  syncUserPath: true,
  minimizeToTray: true,
};

export function SettingsView({
  runtimeRoot,
  appVersion,
  droppedZipPath,
  onConsumeZipDrop,
  onRefreshDashboard,
  onOpenUpdater,
  onNotify,
}: SettingsViewProps) {
  const rawVer = (appVersion || "").trim().replace(/^v/i, "");
  const versionLabel = rawVer ? `v${rawVer}` : "...";
  const [tab, setTab] = useState<"general" | "modules">("general");
  const [form, setForm] = useState<SettingsPayload>(DEFAULT_FORM);
  const [health, setHealth] = useState<HealthReport | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);

  useEffect(() => {
    if (droppedZipPath) {
      setTab("modules");
    }
  }, [droppedZipPath]);

  const loadSettings = useCallback(async () => {
    try {
      const cfg = await liplApi.GetSettings();
      setForm({
        httpPort: cfg.ports.http,
        httpsPort: cfg.ports.https,
        mysqlPort: cfg.ports.mysql,
        phpCgiBasePort: cfg.ports.phpCgiBase,
        phpPoolWorkers: cfg.phpPoolWorkers,
        syncUserPath: cfg.syncUserPath,
        minimizeToTray: cfg.minimizeToTray,
      });
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  const runHealthCheck = useCallback(async () => {
    setBusyKey("health");
    try {
      const report = await liplApi.RunHealthCheck();
      setHealth(report);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  }, [onNotify]);

  useEffect(() => {
    void loadSettings();
    void runHealthCheck();
  }, [loadSettings, runHealthCheck]);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusyKey("save");
    try {
      const res = await liplApi.UpdateSettings(form);
      await onRefreshDashboard();
      await runHealthCheck();

      const notes: string[] = [];
      if (res.restarted?.length) {
        notes.push(`direstart: ${res.restarted.join(", ")}`);
      }
      if (res.warnings?.length) {
        onNotify("warn", `Pengaturan tersimpan dengan catatan: ${res.warnings.join(" | ")}`);
      } else {
        const suffix = notes.length > 0 ? ` (${notes.join("; ")})` : "";
        onNotify("ok", `Pengaturan berhasil disimpan${suffix}.`);
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleReset = async () => {
    setBusyKey("reset");
    try {
      const res = await liplApi.ResetDefaultSettings();
      setForm({
        httpPort: res.config.ports.http,
        httpsPort: res.config.ports.https,
        mysqlPort: res.config.ports.mysql,
        phpCgiBasePort: res.config.ports.phpCgiBase,
        phpPoolWorkers: res.config.phpPoolWorkers,
        syncUserPath: res.config.syncUserPath,
        minimizeToTray: res.config.minimizeToTray,
      });
      await onRefreshDashboard();
      await runHealthCheck();
      onNotify("ok", "Pengaturan dikembalikan ke nilai bawaan (80, 443, 3306, 9001, 4 worker).");
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const parseNum = (value: string, fallback: number): number => {
    const parsed = Number.parseInt(value, 10);
    return Number.isFinite(parsed) ? parsed : fallback;
  };

  const isBusy = busyKey !== null;

  return (
    <div className="page">
      <div className="page-header">
        <div>
          <h2 className="page-title">Settings</h2>
          <p className="page-desc">
            Configure service ports, PHP pool workers, system preferences, and runtime modules.
          </p>
        </div>

        <div className="btn-row" style={{ alignItems: "center" }}>
          <div className="tab-bar" role="tablist" aria-label="Settings sections">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "general"}
              className={`tab-btn ${tab === "general" ? "active" : ""}`}
              onClick={() => setTab("general")}
            >
              General & Health
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "modules"}
              className={`tab-btn ${tab === "modules" ? "active" : ""}`}
              onClick={() => setTab("modules")}
            >
              Modules & PHP
            </button>
          </div>

          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => onOpenUpdater?.()}
            title="Cek dan pasang pembaruan lipl"
          >
            <span>Cek &amp; Update</span>
            <span className="pill pill-round pill-muted">{versionLabel}</span>
          </button>

          <button
            type="button"
            className="btn btn-ghost"
            onClick={() =>
              liplApi.OpenRuntimeFolder().catch((err) => onNotify("err", formatError(err)))
            }
          >
            Open Runtime Folder
          </button>
        </div>
      </div>

      {tab === "modules" ? (
        <ModulesView
          embedded
          droppedZipPath={droppedZipPath ?? null}
          onConsumeZipDrop={onConsumeZipDrop ?? noop}
          onRefreshDashboard={onRefreshDashboard}
          onNotify={onNotify}
        />
      ) : (
        <div className="section-group">
          <form className="section-group" onSubmit={handleSave}>
            <section>
              <div
                style={{
                  display: "flex",
                  alignItems: "baseline",
                  justifyContent: "space-between",
                  gap: 12,
                  marginBottom: 12,
                  flexWrap: "wrap",
                }}
              >
                <h3 className="panel-title">Network & PHP Pool</h3>
                <span className="mono subtle truncate" title={runtimeRoot || "-"}>
                  {runtimeRoot || "-"}
                </span>
              </div>

              <div className="form-grid">
                <div className="form-field">
                  <label htmlFor="httpPort">HTTP Port (Nginx)</label>
                  <input
                    id="httpPort"
                    type="number"
                    min={1}
                    max={65535}
                    className="input-text mono"
                    value={form.httpPort}
                    disabled={isBusy}
                    onChange={(e) => setForm({ ...form, httpPort: parseNum(e.target.value, 80) })}
                  />
                </div>

                <div className="form-field">
                  <label htmlFor="httpsPort">HTTPS Port (SSL)</label>
                  <input
                    id="httpsPort"
                    type="number"
                    min={1}
                    max={65535}
                    className="input-text mono"
                    value={form.httpsPort}
                    disabled={isBusy}
                    onChange={(e) => setForm({ ...form, httpsPort: parseNum(e.target.value, 443) })}
                  />
                </div>

                <div className="form-field">
                  <label htmlFor="mysqlPort">MySQL Port</label>
                  <input
                    id="mysqlPort"
                    type="number"
                    min={1}
                    max={65535}
                    className="input-text mono"
                    value={form.mysqlPort}
                    disabled={isBusy}
                    onChange={(e) =>
                      setForm({ ...form, mysqlPort: parseNum(e.target.value, 3306) })
                    }
                  />
                </div>

                <div className="form-field">
                  <label htmlFor="phpCgiBasePort">PHP-CGI Pool Base Port</label>
                  <input
                    id="phpCgiBasePort"
                    type="number"
                    min={1}
                    max={65535}
                    className="input-text mono"
                    value={form.phpCgiBasePort}
                    disabled={isBusy}
                    onChange={(e) =>
                      setForm({ ...form, phpCgiBasePort: parseNum(e.target.value, 9001) })
                    }
                  />
                </div>

                <div className="form-field">
                  <label htmlFor="phpPoolWorkers">PHP Workers (1-16)</label>
                  <input
                    id="phpPoolWorkers"
                    type="number"
                    min={1}
                    max={16}
                    className="input-text mono"
                    value={form.phpPoolWorkers}
                    disabled={isBusy}
                    onChange={(e) =>
                      setForm({ ...form, phpPoolWorkers: parseNum(e.target.value, 4) })
                    }
                  />
                </div>
              </div>
            </section>

            <hr style={{ border: 0, borderTop: "1px solid var(--border)", margin: 0 }} />

            <section>
              <h3 className="panel-title" style={{ marginBottom: 12 }}>
                System Behavior
              </h3>

              <div className="btn-row" style={{ gap: 18, marginBottom: 14 }}>
                <label className="check-label">
                  <input
                    type="checkbox"
                    checked={form.syncUserPath}
                    disabled={isBusy}
                    onChange={(e) => setForm({ ...form, syncUserPath: e.target.checked })}
                  />
                  <span>Sync PHP & MySQL to Windows User PATH</span>
                </label>

                <label className="check-label">
                  <input
                    type="checkbox"
                    checked={form.minimizeToTray}
                    disabled={isBusy}
                    onChange={(e) => setForm({ ...form, minimizeToTray: e.target.checked })}
                  />
                  <span>Minimize to System Tray when closing window</span>
                </label>
              </div>

              <div className="btn-row">
                <button type="submit" className="btn btn-primary" disabled={isBusy}>
                  {busyKey === "save" ? "Saving & Applying..." : "Save & Apply"}
                </button>
                <button
                  type="button"
                  className="btn btn-ghost"
                  disabled={isBusy}
                  onClick={handleReset}
                >
                  {busyKey === "reset" ? "Resetting..." : "Reset Defaults"}
                </button>
              </div>
            </section>
          </form>

          <hr style={{ border: 0, borderTop: "1px solid var(--border)", margin: 0 }} />

          <section>
            <div
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 12,
                marginBottom: 12,
                flexWrap: "wrap",
              }}
            >
              <div>
                <h3 id="health-table-title" className="panel-title">
                  System Health
                </h3>
                {health && (
                  <div className="subtle" style={{ fontSize: 12, marginTop: 2 }}>
                    <span className="mono">runtime\bin</span>:{" "}
                    <strong className="mono tabular">{health.binSizeMb.toFixed(1)} MB</strong> |
                    Total <span className="mono">runtime\</span>:{" "}
                    <strong className="mono tabular">{health.totalSizeMb.toFixed(1)} MB</strong>
                  </div>
                )}
              </div>

              <div className="btn-row" style={{ alignItems: "center" }}>
                {health && (
                  <span
                    className={`pill ${
                      health.overallStatus === "ok"
                        ? "pill-ok"
                        : health.overallStatus === "warning"
                          ? "pill-warn"
                          : "pill-err"
                    }`}
                  >
                    {health.overallStatus === "ok"
                      ? "Healthy"
                      : health.overallStatus === "warning"
                        ? "Warning"
                        : "Needs Attention"}
                  </span>
                )}
                <button
                  type="button"
                  className="btn btn-sm btn-primary"
                  disabled={isBusy}
                  onClick={() => void runHealthCheck()}
                >
                  {busyKey === "health" ? "Scanning..." : "Re-scan"}
                </button>
              </div>
            </div>

            <div className="panel">
              {!health ? (
                <div className="empty-state">Running system health audit...</div>
              ) : (
                <div
                  className="table-wrapper"
                  tabIndex={0}
                  role="region"
                  aria-labelledby="health-table-title"
                >
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Component</th>
                        <th>Status</th>
                        <th>Details</th>
                      </tr>
                    </thead>
                    <tbody>
                      {health.items.map((item) => (
                        <tr key={item.key}>
                          <td>{item.title}</td>
                          <td>
                            <span
                              className={`pill ${
                                item.status === "ok"
                                  ? "pill-ok"
                                  : item.status === "warning"
                                    ? "pill-warn"
                                    : "pill-err"
                              }`}
                            >
                              {item.status === "ok"
                                ? "OK"
                                : item.status === "warning"
                                  ? "Warning"
                                  : "Error"}
                            </span>
                          </td>
                          <td className="subtle">{item.message}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>
        </div>
      )}
    </div>
  );
}