import { useCallback, useEffect, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { DatabaseOverview } from "../types/lipl";

interface DatabaseViewProps {
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function DatabaseView({ onRefreshDashboard, onNotify }: DatabaseViewProps) {
  const [info, setInfo] = useState<DatabaseOverview | null>(null);
  const [busy, setBusy] = useState(false);

  const loadInfo = useCallback(async () => {
    try {
      const data = await liplApi.GetDatabaseInfo();
      setInfo(data);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  useEffect(() => {
    void loadInfo();
  }, [loadInfo]);

  const toggleMySQL = async () => {
    if (!info) return;
    setBusy(true);
    try {
      if (info.mysql.running) {
        await liplApi.StopService("mysql");
        onNotify("ok", "MySQL dihentikan dengan aman.");
      } else {
        await liplApi.StartService("mysql");
        onNotify("ok", `MySQL berjalan di port ${info.port}.`);
      }
      await loadInfo();
      await onRefreshDashboard();
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Database</h2>
          <p className="page-desc">
            Pengelolaan MySQL lokal untuk pengembangan harian dan kesiapan klien Adminer.
          </p>
        </div>

        <button
          type="button"
          className={`btn ${info?.mysql.running ? "btn-danger" : "btn-primary"}`}
          disabled={busy || !info?.mysql.installed}
          onClick={toggleMySQL}
        >
          {info?.mysql.running ? "Stop MySQL" : "Start MySQL"}
        </button>
      </div>

      <div className="card-grid">
        <div className="card">
          <div className="card-top">
            <h3 className="card-title">MySQL Server</h3>
            {info?.mysql.running ? (
              <span className="pill pill-ok">Aktif</span>
            ) : info?.mysql.installed ? (
              <span className="pill pill-muted">Berhenti</span>
            ) : (
              <span className="pill pill-warn">Belum Terpasang</span>
            )}
          </div>
          <div className="muted">
            <div>
              Host: <span className="mono">{info?.host ?? "127.0.0.1"}</span>
            </div>
            <div>
              Port: <span className="mono">{info?.port ?? 3306}</span>
            </div>
            <div>
              User Bawaan: <span className="mono">{info?.defaultUser ?? "root"}</span> (tanpa
              password awal)
            </div>
            <div style={{ marginTop: 6 }}>
              Data Dir: <span className="mono">{info?.dataDir ?? "-"}</span>
            </div>
          </div>
        </div>

        <div className="card">
          <div className="card-top">
            <h3 className="card-title">Adminer Web Client</h3>
            {info?.adminerAvailable ? (
              <span className="pill pill-ok">Siap</span>
            ) : (
              <span className="pill pill-warn">Belum Ada File</span>
            )}
          </div>
          <p className="muted" style={{ marginTop: 0 }}>
            Letakkan satu file <span className="mono">adminer.php</span> untuk mengelola MySQL (dan
            PostgreSQL nanti) langsung dari browser.
          </p>
          <div className="mono muted">{info?.adminerPath ?? "-"}</div>
        </div>

        <div className="card">
          <div className="card-top">
            <h3 className="card-title">PostgreSQL</h3>
            <span className="pill pill-muted">Tahap Lanjutan</span>
          </div>
          <p className="muted" style={{ marginTop: 0 }}>
            Slot driver PostgreSQL disiapkan modular agar bisa diaktifkan nanti saat dibutuhkan
            tanpa membebani ukuran awal aplikasi.
          </p>
        </div>
      </div>
    </div>
  );
}