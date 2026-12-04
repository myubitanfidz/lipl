import { useCallback, useEffect, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { DatabaseInfo, DatabaseOverview } from "../types/lipl";

interface DatabaseViewProps {
  droppedSQLPath: string | null;
  onConsumeSQLDrop: () => void;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function DatabaseView({
  droppedSQLPath,
  onConsumeSQLDrop,
  onRefreshDashboard,
  onNotify,
}: DatabaseViewProps) {
  const [info, setInfo] = useState<DatabaseOverview | null>(null);
  const [databases, setDatabases] = useState<DatabaseInfo[]>([]);
  const [newDBName, setNewDBName] = useState("");
  const [pendingSQLPath, setPendingSQLPath] = useState<string | null>(null);
  const [importTargetDB, setImportTargetDB] = useState("");
  const [confirmDropDB, setConfirmDropDB] = useState<string | null>(null);
  const [busyKey, setBusyKey] = useState<string | null>(null);

  const loadData = useCallback(async () => {
    try {
      const overview = await liplApi.GetDatabaseInfo();
      setInfo(overview);

      if (overview.mysql.running) {
        const list = await liplApi.ListDatabases();
        setDatabases(list);
        setImportTargetDB((current) => {
          if (current && list.some((d) => d.name === current)) {
            return current;
          }
          return list[0]?.name ?? "";
        });
      } else {
        setDatabases([]);
      }
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useEffect(() => {
    if (!droppedSQLPath) {
      return;
    }
    setPendingSQLPath(droppedSQLPath);
    onConsumeSQLDrop();
    onNotify("ok", "File .sql diterima. Pilih database target lalu klik Jalankan Impor.");
  }, [droppedSQLPath, onConsumeSQLDrop, onNotify]);

  const toggleMySQL = async () => {
    if (!info) return;
    setBusyKey("mysql-toggle");
    try {
      if (info.mysql.running) {
        await liplApi.StopService("mysql");
        onNotify("ok", "MySQL dihentikan dengan aman.");
      } else {
        await liplApi.StartService("mysql");
        onNotify("ok", `MySQL berjalan di port ${info.port}.`);
      }
      await loadData();
      await onRefreshDashboard();
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleOpenAdminer = async () => {
    setBusyKey("adminer");
    try {
      const res = await liplApi.OpenAdminer();
      if (res.warnings && res.warnings.length > 0) {
        onNotify("warn", `${res.message} (${res.warnings.join(" | ")})`);
      } else {
        onNotify("ok", res.message);
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleCreateDB = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleaned = newDBName.trim();
    if (!cleaned) {
      return;
    }
    setBusyKey("create-db");
    try {
      await liplApi.CreateDatabase(cleaned);
      setNewDBName("");
      await loadData();
      setImportTargetDB(cleaned);
      onNotify("ok", `Database ${cleaned} berhasil dibuat.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleDropDB = async (dbName: string) => {
    if (confirmDropDB !== dbName) {
      setConfirmDropDB(dbName);
      return;
    }
    setBusyKey(`drop-${dbName}`);
    try {
      await liplApi.DropDatabase(dbName);
      setConfirmDropDB(null);
      await loadData();
      onNotify("ok", `Database ${dbName} telah dihapus.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleImportForDB = async (dbName: string, presetFile?: string) => {
    setBusyKey(`import-${dbName}`);
    try {
      const sqlFile =
        presetFile || (await liplApi.PickSQLFileDialog(`Pilih File .sql untuk ${dbName}`));
      if (!sqlFile) {
        return;
      }
      await liplApi.ImportDatabaseSQL(dbName, sqlFile);
      if (presetFile) {
        setPendingSQLPath(null);
      }
      await loadData();
      onNotify("ok", `Impor SQL ke database ${dbName} berhasil.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleExportForDB = async (dbName: string) => {
    setBusyKey(`export-${dbName}`);
    try {
      const outPath = await liplApi.SaveSQLFileDialog(`${dbName}.sql`);
      if (!outPath) {
        return;
      }
      await liplApi.ExportDatabaseSQL(dbName, outPath);
      onNotify("ok", `Database ${dbName} berhasil diekspor ke ${outPath}.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const mysqlRunning = info?.mysql.running ?? false;

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Database</h2>
          <p className="page-desc">
            Kelola MySQL lokal, buka Adminer di <span className="mono">db.test</span>, dan
            impor/ekspor file <span className="mono">.sql</span> cepat.
          </p>
        </div>

        <div className="btn-row">
          <button
            type="button"
            className="btn btn-primary"
            disabled={busyKey !== null || !info?.adminerAvailable}
            onClick={handleOpenAdminer}
          >
            {busyKey === "adminer" ? "Menyiapkan..." : `Buka Adminer (${info?.adminerDomain ?? "db.test"})`}
          </button>
          <button
            type="button"
            className={`btn ${mysqlRunning ? "btn-danger" : "btn-success"}`}
            disabled={busyKey !== null || !info?.mysql.installed}
            onClick={toggleMySQL}
          >
            {mysqlRunning ? "Stop MySQL" : "Start MySQL"}
          </button>
        </div>
      </div>

      <div className="card-grid">
        <div className="card">
          <div className="card-top">
            <h3 className="card-title">MySQL Server</h3>
            {mysqlRunning ? (
              <span className="pill pill-ok">Aktif</span>
            ) : info?.mysql.installed ? (
              <span className="pill pill-muted">Berhenti</span>
            ) : (
              <span className="pill pill-warn">Belum Terpasang</span>
            )}
          </div>
          <div className="muted">
            <div>
              Host: <span className="mono">{info?.host ?? "127.0.0.1"}</span> | Port:{" "}
              <span className="mono">{info?.port ?? 3306}</span>
            </div>
            <div>
              User: <span className="mono">{info?.defaultUser ?? "root"}</span> (tanpa password
              awal)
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
              <span className="pill pill-ok">Siap ({info.adminerDomain})</span>
            ) : (
              <span className="pill pill-warn">Belum Ada File</span>
            )}
          </div>
          <p className="muted" style={{ marginTop: 0, marginBottom: 8 }}>
            Otomatis terhubung lewat <span className="mono">{info?.adminerUrl ?? "http://db.test"}</span>{" "}
            dengan login lokal <span className="mono">root</span> tanpa password (khusus 127.0.0.1).
          </p>
          <div className="mono muted" style={{ fontSize: 11 }}>
            {info?.adminerPath ?? "-"}
          </div>
        </div>
      </div>

      {pendingSQLPath && (
        <div className="banner banner-info">
          <div style={{ fontWeight: 600, marginBottom: 6 }}>
            File SQL siap diimpor: <span className="mono">{pendingSQLPath}</span>
          </div>
          <div className="btn-row" style={{ alignItems: "center" }}>
            <select
              className="select-input"
              value={importTargetDB}
              onChange={(e) => setImportTargetDB(e.target.value)}
              disabled={!mysqlRunning || databases.length === 0}
            >
              {databases.length === 0 ? (
                <option value="">Buat database terlebih dahulu</option>
              ) : (
                databases.map((d) => (
                  <option key={d.name} value={d.name}>
                    {d.name}
                  </option>
                ))
              )}
            </select>
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={busyKey !== null || !mysqlRunning || !importTargetDB}
              onClick={() => handleImportForDB(importTargetDB, pendingSQLPath)}
            >
              {busyKey?.startsWith("import-") ? "Mengimpor..." : "Jalankan Impor"}
            </button>
            <button
              type="button"
              className="btn btn-sm"
              disabled={busyKey !== null}
              onClick={() => setPendingSQLPath(null)}
            >
              Batal
            </button>
          </div>
        </div>
      )}

      <div className="card" style={{ marginBottom: 18 }}>
        <div className="card-top">
          <h3 className="card-title">Buat Database Baru</h3>
          <span className="muted" style={{ fontSize: 12 }}>
            Charset otomatis: <span className="mono">utf8mb4_unicode_ci</span>
          </span>
        </div>

        <form onSubmit={handleCreateDB} className="btn-row" style={{ alignItems: "center" }}>
          <input
            type="text"
            className="input-text"
            style={{ width: 280 }}
            placeholder="Contoh: laravel_uks_2026"
            value={newDBName}
            disabled={!mysqlRunning || busyKey !== null}
            onChange={(e) => setNewDBName(e.target.value)}
          />
          <button
            type="submit"
            className="btn btn-primary"
            disabled={!mysqlRunning || busyKey !== null || !newDBName.trim()}
          >
            {busyKey === "create-db" ? "Membuat..." : "Buat Database"}
          </button>
          <button
            type="button"
            className="btn"
            disabled={!mysqlRunning || busyKey !== null}
            onClick={() => void loadData()}
          >
            Muat Ulang Daftar
          </button>
        </form>
      </div>

      <div className="card">
        <div className="card-top">
          <h3 className="card-title">Daftar Database Lokal</h3>
          <span className="muted" style={{ fontSize: 12 }}>
            Tarik file <span className="mono">.sql</span> dari Windows Explorer ke jendela ini untuk
            impor cepat
          </span>
        </div>

        {!mysqlRunning ? (
          <div className="muted">
            Nyalakan layanan MySQL terlebih dahulu untuk melihat daftar database dan melakukan
            impor/ekspor.
          </div>
        ) : databases.length === 0 ? (
          <div className="muted">
            Belum ada database buatan pengguna. Buat database baru pada formulir di atas.
          </div>
        ) : (
          <table className="table-wrap">
            <thead>
              <tr>
                <th>Nama Database</th>
                <th>Tabel</th>
                <th>Ukuran</th>
                <th>Aksi</th>
              </tr>
            </thead>
            <tbody>
              {databases.map((dbItem) => (
                <tr key={dbItem.name}>
                  <td className="mono">{dbItem.name}</td>
                  <td>{dbItem.tables}</td>
                  <td className="mono">{dbItem.sizeMb.toFixed(2)} MB</td>
                  <td>
                    <div className="btn-row">
                      <button
                        type="button"
                        className="btn btn-sm"
                        disabled={busyKey !== null}
                        onClick={() => handleImportForDB(dbItem.name)}
                      >
                        {busyKey === `import-${dbItem.name}` ? "Mengimpor..." : "Impor .sql"}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm"
                        disabled={busyKey !== null}
                        onClick={() => handleExportForDB(dbItem.name)}
                      >
                        {busyKey === `export-${dbItem.name}` ? "Mengekspor..." : "Ekspor .sql"}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-danger"
                        disabled={busyKey !== null}
                        onClick={() => handleDropDB(dbItem.name)}
                      >
                        {confirmDropDB === dbItem.name ? "Klik Lagi Hapus" : "Hapus"}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}