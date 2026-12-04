import { useCallback, useEffect, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { HealthReport, SettingsPayload } from "../types/lipl";

interface SettingsViewProps {
  runtimeRoot: string;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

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
  onRefreshDashboard,
  onNotify,
}: SettingsViewProps) {
  const [form, setForm] = useState<SettingsPayload>(DEFAULT_FORM);
  const [health, setHealth] = useState<HealthReport | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);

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
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Pengaturan & Kesehatan Sistem</h2>
          <p className="page-desc">
            Atur port layanan, jumlah worker PHP FastCGI, preferensi sistem, dan audit kesehatan
            runtime.
          </p>
        </div>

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

      <form className="card" style={{ marginBottom: 18 }} onSubmit={handleSave}>
        <div className="card-top">
          <h3 className="card-title">Port Layanan & Pool PHP</h3>
          <span className="mono muted">{runtimeRoot || "-"}</span>
        </div>

        <div className="form-grid">
          <div className="form-field">
            <label htmlFor="httpPort">Port HTTP (Nginx)</label>
            <input
              id="httpPort"
              type="number"
              min={1}
              max={65535}
              className="input-text"
              value={form.httpPort}
              disabled={isBusy}
              onChange={(e) => setForm({ ...form, httpPort: parseNum(e.target.value, 80) })}
            />
          </div>

          <div className="form-field">
            <label htmlFor="httpsPort">Port HTTPS (SSL)</label>
            <input
              id="httpsPort"
              type="number"
              min={1}
              max={65535}
              className="input-text"
              value={form.httpsPort}
              disabled={isBusy}
              onChange={(e) => setForm({ ...form, httpsPort: parseNum(e.target.value, 443) })}
            />
          </div>

          <div className="form-field">
            <label htmlFor="mysqlPort">Port MySQL</label>
            <input
              id="mysqlPort"
              type="number"
              min={1}
              max={65535}
              className="input-text"
              value={form.mysqlPort}
              disabled={isBusy}
              onChange={(e) => setForm({ ...form, mysqlPort: parseNum(e.target.value, 3306) })}
            />
          </div>

          <div className="form-field">
            <label htmlFor="phpCgiBasePort">Port Awal PHP-CGI Pool</label>
            <input
              id="phpCgiBasePort"
              type="number"
              min={1}
              max={65535}
              className="input-text"
              value={form.phpCgiBasePort}
              disabled={isBusy}
              onChange={(e) =>
                setForm({ ...form, phpCgiBasePort: parseNum(e.target.value, 9001) })
              }
            />
          </div>

          <div className="form-field">
            <label htmlFor="phpPoolWorkers">Jumlah Worker PHP (1-16)</label>
            <input
              id="phpPoolWorkers"
              type="number"
              min={1}
              max={16}
              className="input-text"
              value={form.phpPoolWorkers}
              disabled={isBusy}
              onChange={(e) =>
                setForm({ ...form, phpPoolWorkers: parseNum(e.target.value, 4) })
              }
            />
          </div>
        </div>

        <div className="btn-row" style={{ gap: 18, marginBottom: 14 }}>
          <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
            <input
              type="checkbox"
              checked={form.syncUserPath}
              disabled={isBusy}
              onChange={(e) => setForm({ ...form, syncUserPath: e.target.checked })}
            />
            <span>Sinkronkan PHP & MySQL ke User PATH Windows</span>
          </label>

          <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
            <input
              type="checkbox"
              checked={form.minimizeToTray}
              disabled={isBusy}
              onChange={(e) => setForm({ ...form, minimizeToTray: e.target.checked })}
            />
            <span>Sembunyikan ke System Tray saat tombol tutup diklik</span>
          </label>
        </div>

        <div className="btn-row">
          <button type="submit" className="btn btn-primary" disabled={isBusy}>
            {busyKey === "save" ? "Menyimpan & Menerapkan..." : "Simpan & Terapkan"}
          </button>
          <button type="button" className="btn" disabled={isBusy} onClick={handleReset}>
            {busyKey === "reset" ? "Mengembalikan..." : "Reset ke Bawaan"}
          </button>
        </div>
      </form>

      <div className="card">
        <div className="card-top">
          <div>
            <h3 className="card-title">Cek Kesehatan Sistem</h3>
            {health && (
              <div className="muted" style={{ fontSize: 12, marginTop: 2 }}>
                Ukuran <span className="mono">runtime\bin</span>:{" "}
                <strong>{health.binSizeMb.toFixed(1)} MB</strong> | Total{" "}
                <span className="mono">runtime\</span>:{" "}
                <strong>{health.totalSizeMb.toFixed(1)} MB</strong>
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
                  ? "Sehat"
                  : health.overallStatus === "warning"
                    ? "Ada Peringatan"
                    : "Perlu Perbaikan"}
              </span>
            )}
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={isBusy}
              onClick={() => void runHealthCheck()}
            >
              {busyKey === "health" ? "Memeriksa..." : "Pindai Ulang"}
            </button>
          </div>
        </div>

        {!health ? (
          <div className="muted">Memuat hasil audit kesehatan sistem...</div>
        ) : (
          <table className="table-wrap">
            <thead>
              <tr>
                <th>Komponen</th>
                <th>Status</th>
                <th>Keterangan</th>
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
                          ? "Peringatan"
                          : "Error"}
                    </span>
                  </td>
                  <td className="muted">{item.message}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}