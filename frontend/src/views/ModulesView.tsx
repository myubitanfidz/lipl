import { useCallback, useEffect, useMemo, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { ModulesState, ZipPackageInfo } from "../types/lipl";

interface ModulesViewProps {
  droppedZipPath: string | null;
  onConsumeZipDrop: () => void;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function ModulesView({
  droppedZipPath,
  onConsumeZipDrop,
  onRefreshDashboard,
  onNotify,
}: ModulesViewProps) {
  const [state, setState] = useState<ModulesState | null>(null);
  const [extQuery, setExtQuery] = useState("");
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const [pendingZip, setPendingZip] = useState<ZipPackageInfo | null>(null);
  const [activatePHPOnInstall, setActivatePHPOnInstall] = useState(true);

  const loadModules = useCallback(async () => {
    try {
      const data = await liplApi.GetModulesState();
      setState(data);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  useEffect(() => {
    void loadModules();
  }, [loadModules]);

  const inspectZipPath = useCallback(
    async (zipPath: string) => {
      setBusyKey("inspect-zip");
      try {
        const info = await liplApi.InspectBinaryZip(zipPath);
        setPendingZip(info);
        onNotify("ok", `Terdeteksi paket ${info.displayName} (${info.versionName}).`);
      } catch (err) {
        setPendingZip(null);
        onNotify("err", formatError(err));
      } finally {
        setBusyKey(null);
      }
    },
    [onNotify]
  );

  useEffect(() => {
    if (!droppedZipPath) {
      return;
    }
    const target = droppedZipPath;
    onConsumeZipDrop();
    void inspectZipPath(target);
  }, [droppedZipPath, onConsumeZipDrop, inspectZipPath]);

  const handlePickZip = async () => {
    try {
      const zipPath = await liplApi.PickZipFileDialog(
        "Pilih Arsip ZIP PHP NTS, Nginx, atau MySQL"
      );
      if (!zipPath) {
        return;
      }
      await inspectZipPath(zipPath);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  };

  const handleConfirmInstallZip = async () => {
    if (!pendingZip) {
      return;
    }
    setBusyKey("install-zip");
    try {
      const res = await liplApi.InstallBinaryZip(
        pendingZip.zipPath,
        pendingZip.kind === "php" ? activatePHPOnInstall : false
      );
      setPendingZip(null);
      await loadModules();
      await onRefreshDashboard();

      const extra: string[] = [];
      if (res.activated) extra.push("langsung diaktifkan");
      if (res.restarted) extra.push("layanan direstart otomatis");
      const suffix = extra.length > 0 ? ` (${extra.join(", ")})` : "";
      onNotify("ok", `${res.message}${suffix}.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const filteredExtensions = useMemo(() => {
    const list = state?.phpExtensions ?? [];
    const q = extQuery.trim().toLowerCase();
    if (!q) return list;
    return list.filter((ext) => ext.name.toLowerCase().includes(q));
  }, [state, extQuery]);

  const handleSwitchPHP = async (versionName: string) => {
    setBusyKey(`php-${versionName}`);
    try {
      await liplApi.SwitchPHPVersion(versionName);
      await loadModules();
      await onRefreshDashboard();
      onNotify("ok", `Versi PHP aktif berpindah ke ${versionName}.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleToggleExt = async (extName: string, nextEnabled: boolean) => {
    setBusyKey(`ext-${extName}`);
    try {
      await liplApi.TogglePHPExtension(extName, nextEnabled);
      await loadModules();
      onNotify("ok", `Ekstensi ${extName} ${nextEnabled ? "diaktifkan" : "dinonaktifkan"}.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Modul & Versi</h2>
          <p className="page-desc">
            Tarik arsip ZIP resmi PHP NTS, Nginx, atau MySQL untuk pemasangan dan pemangkasan
            otomatis.
          </p>
        </div>

        <button
          type="button"
          className="btn btn-primary"
          disabled={busyKey !== null}
          onClick={handlePickZip}
        >
          {busyKey === "inspect-zip" ? "Memindai ZIP..." : "Pasang dari File ZIP"}
        </button>
      </div>

      <div
        className={`dropzone ${dragging ? "dragging" : ""}`}
        onDragEnter={() => setDragging(true)}
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
        }}
      >
        <div style={{ fontWeight: 600, marginBottom: 4 }}>
          Tarik & Lepas File .ZIP Resmi (PHP NTS, Nginx, atau MySQL) ke Sini
        </div>
        <div className="muted">
          Folder ganda otomatis dirapikan dan file sampah (<span className="mono">.lib</span>,{" "}
          <span className="mono">.pdb</span>, <span className="mono">dev/</span>,{" "}
          <span className="mono">include/</span>, <span className="mono">docs/</span>) langsung
          dipangkas saat ekstraksi.
        </div>
      </div>

      {pendingZip && (
        <div className="banner banner-info">
          <div style={{ fontWeight: 600, marginBottom: 6 }}>
            Siap Pasang: {pendingZip.displayName}{" "}
            <span className="mono">({pendingZip.versionName})</span>
          </div>
          <div className="muted" style={{ marginBottom: 10 }}>
            File: <span className="mono">{pendingZip.fileName}</span> | Ukuran terpasang:{" "}
            <strong>{pendingZip.trimmedSizeMb.toFixed(1)} MB</strong> dari{" "}
            {pendingZip.rawSizeMb.toFixed(1)} MB (hemat{" "}
            <strong>{pendingZip.savedSizeMb.toFixed(1)} MB</strong>, {pendingZip.trimmedFiles}{" "}
            file sampah dilewati).
          </div>

          <div className="btn-row" style={{ alignItems: "center" }}>
            {pendingZip.kind === "php" && (
              <label
                style={{ display: "flex", alignItems: "center", gap: 6, marginRight: 8, cursor: "pointer" }}
              >
                <input
                  type="checkbox"
                  checked={activatePHPOnInstall}
                  disabled={busyKey !== null}
                  onChange={(e) => setActivatePHPOnInstall(e.target.checked)}
                />
                <span>Langsung jadikan versi PHP aktif</span>
              </label>
            )}
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={busyKey !== null}
              onClick={handleConfirmInstallZip}
            >
              {busyKey === "install-zip" ? "Mengekstrak & Memasang..." : "Pasang Sekarang"}
            </button>
            <button
              type="button"
              className="btn btn-sm"
              disabled={busyKey !== null}
              onClick={() => setPendingZip(null)}
            >
              Batal
            </button>
          </div>
        </div>
      )}

      <div className="card" style={{ marginBottom: 18 }}>
        <div className="card-top">
          <h3 className="card-title">Switcher Versi PHP</h3>
          <span className="mono muted">Aktif: {state?.activePhpVersion || "belum ada"}</span>
        </div>

        {!state || state.phpVersions.length === 0 ? (
          <div className="muted">
            Belum ada versi PHP NTS terdeteksi di folder <span className="mono">runtime\bin\php</span>.
          </div>
        ) : (
          <div className="btn-row">
            {state.phpVersions.map((ver) => (
              <button
                key={ver.name}
                type="button"
                className={`btn ${ver.active ? "btn-primary" : ""}`}
                disabled={busyKey !== null || ver.active || !ver.hasCgi}
                onClick={() => handleSwitchPHP(ver.name)}
              >
                {ver.name} {ver.active ? "(Aktif)" : ""}
              </button>
            ))}
          </div>
        )}
      </div>

      <div className="card" style={{ marginBottom: 18 }}>
        <div className="card-top">
          <div>
            <h3 className="card-title">Ekstensi php.ini</h3>
            <div className="mono muted">{state?.phpIniPath || "-"}</div>
          </div>
          <input
            type="text"
            className="input-text"
            placeholder="Cari ekstensi (pdo, gd, intl)..."
            value={extQuery}
            onChange={(e) => setExtQuery(e.target.value)}
          />
        </div>

        {filteredExtensions.length === 0 ? (
          <div className="muted">
            Tidak ada ekstensi yang ditampilkan. Pastikan versi PHP aktif memiliki file{" "}
            <span className="mono">php.ini</span>.
          </div>
        ) : (
          <div className="ext-grid">
            {filteredExtensions.map((ext) => (
              <label className="ext-item" key={ext.name}>
                <span>
                  <span className="mono">{ext.name}</span>
                  {!ext.available && (
                    <span className="muted" style={{ fontSize: 11, marginLeft: 4 }}>
                      (tanpa DLL)
                    </span>
                  )}
                </span>
                <input
                  type="checkbox"
                  checked={ext.enabled}
                  disabled={busyKey !== null}
                  onChange={(e) => handleToggleExt(ext.name, e.target.checked)}
                />
              </label>
            ))}
          </div>
        )}
      </div>

      <h3 style={{ margin: "0 0 12px" }}>Katalog Modul Server</h3>
      <div className="card-grid">
        {(state?.modules ?? []).map((mod) => (
          <div className="card" key={mod.id}>
            <div className="card-top">
              <h4 className="card-title">{mod.name}</h4>
              {mod.comingSoon ? (
                <span className="pill pill-muted">Belum Terpasang</span>
              ) : mod.installed ? (
                <span className="pill pill-ok">Terpasang</span>
              ) : (
                <span className="pill pill-warn">Binary Kosong</span>
              )}
            </div>
            <div className="muted" style={{ fontSize: 12, marginBottom: 8 }}>
              {mod.description}
            </div>
            <div className="mono muted" style={{ fontSize: 11 }}>
              {mod.binaryPath}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}