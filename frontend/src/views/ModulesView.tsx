import { useCallback, useEffect, useMemo, useState } from "react";
import { formatError, havenampApi } from "../lib/wailsBridge";
import type { ModulesState, ZipPackageInfo } from "../types/havenamp";

interface ModulesViewProps {
  embedded?: boolean;
  droppedZipPath: string | null;
  onConsumeZipDrop: () => void;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function ModulesView({
  embedded = false,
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
      const data = await havenampApi.GetModulesState();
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
        const info = await havenampApi.InspectBinaryZip(zipPath);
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
      const zipPath = await havenampApi.PickZipFileDialog(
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
      const res = await havenampApi.InstallBinaryZip(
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
      await havenampApi.SwitchPHPVersion(versionName);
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
      await havenampApi.TogglePHPExtension(extName, nextEnabled);
      await loadModules();
      onNotify("ok", `Ekstensi ${extName} ${nextEnabled ? "diaktifkan" : "dinonaktifkan"}.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  return (
    <div className={embedded ? "section-group" : "page"}>
      {!embedded && (
        <div className="page-header">
          <div>
            <h2 className="page-title">Modules & Versions</h2>
            <p className="page-desc">
              Drop official PHP NTS, Nginx, or MySQL ZIP archives for automatic install and
              trimming.
            </p>
          </div>

          <button
            type="button"
            className="btn btn-primary"
            disabled={busyKey !== null}
            onClick={handlePickZip}
          >
            {busyKey === "inspect-zip" ? "Scanning ZIP..." : "Install from ZIP"}
          </button>
        </div>
      )}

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
          Drag & Drop Official .ZIP Archive (PHP NTS, Nginx, or MySQL) Here
        </div>
        <div className="subtle">
          Nested folders are flattened automatically and non-runtime files (
          <span className="mono">.lib</span>, <span className="mono">.pdb</span>,{" "}
          <span className="mono">dev/</span>, <span className="mono">include/</span>,{" "}
          <span className="mono">docs/</span>) are trimmed during extraction.
        </div>
        {embedded && (
          <div className="btn-row" style={{ justifyContent: "center", marginTop: 12 }}>
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={busyKey !== null}
              onClick={handlePickZip}
            >
              {busyKey === "inspect-zip" ? "Scanning ZIP..." : "Install from ZIP"}
            </button>
          </div>
        )}
      </div>

      {pendingZip && (
        <div className="banner banner-info">
          <div style={{ fontWeight: 600, marginBottom: 6 }}>
            Ready to Install: {pendingZip.displayName}{" "}
            <span className="mono">({pendingZip.versionName})</span>
          </div>
          <div className="subtle" style={{ marginBottom: 10 }}>
            File: <span className="mono">{pendingZip.fileName}</span> | Installed size:{" "}
            <strong className="mono tabular">{pendingZip.trimmedSizeMb.toFixed(1)} MB</strong>{" "}
            from <span className="mono tabular">{pendingZip.rawSizeMb.toFixed(1)} MB</span>{" "}
            (saved{" "}
            <strong className="mono tabular">{pendingZip.savedSizeMb.toFixed(1)} MB</strong>,{" "}
            <span className="mono tabular">{pendingZip.trimmedFiles}</span> trimmed files
            skipped).
          </div>

          <div className="btn-row" style={{ alignItems: "center" }}>
            {pendingZip.kind === "php" && (
              <label className="check-label" style={{ marginRight: 8 }}>
                <input
                  type="checkbox"
                  checked={activatePHPOnInstall}
                  disabled={busyKey !== null}
                  onChange={(e) => setActivatePHPOnInstall(e.target.checked)}
                />
                <span>Activate as current PHP version</span>
              </label>
            )}
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={busyKey !== null}
              onClick={handleConfirmInstallZip}
            >
              {busyKey === "install-zip" ? "Extracting & Installing..." : "Install Now"}
            </button>
            <button
              type="button"
              className="btn btn-sm btn-ghost"
              disabled={busyKey !== null}
              onClick={() => setPendingZip(null)}
            >
              Cancel
            </button>
          </div>
        </div>
      )}

      <div className="section-group">
        <section className="panel">
          <div className="panel-header">
            <h3 className="panel-title">PHP Version Switcher</h3>
            <span className="mono subtle">Active: {state?.activePhpVersion || "none"}</span>
          </div>

          {!state || state.phpVersions.length === 0 ? (
            <div className="empty-state">
              No PHP NTS versions detected in <span className="mono">runtime\bin\php</span>.
            </div>
          ) : (
            <div style={{ padding: "14px 16px" }}>
              <div className="btn-row">
                {state.phpVersions.map((ver) => (
                  <button
                    key={ver.name}
                    type="button"
                    className={`btn btn-sm ${ver.active ? "btn-primary" : "btn-ghost"}`}
                    disabled={busyKey !== null || ver.active || !ver.hasCgi}
                    onClick={() => handleSwitchPHP(ver.name)}
                  >
                    {ver.name} {ver.active ? "(Active)" : ""}
                  </button>
                ))}
              </div>
            </div>
          )}
        </section>

        <section className="panel">
          <div className="panel-header">
            <div style={{ minWidth: 0 }}>
              <h3 className="panel-title">php.ini Extensions</h3>
              <div className="mono subtle truncate" title={state?.phpIniPath || "-"}>
                {state?.phpIniPath || "-"}
              </div>
            </div>
            <input
              type="text"
              className="input-text"
              placeholder="Filter extensions (pdo, gd, intl)..."
              aria-label="Filter php.ini extensions"
              value={extQuery}
              onChange={(e) => setExtQuery(e.target.value)}
            />
          </div>

          {filteredExtensions.length === 0 ? (
            <div className="empty-state">
              No extensions match. Ensure the active PHP version has a{" "}
              <span className="mono">php.ini</span> file.
            </div>
          ) : (
            <div style={{ padding: "14px 16px" }}>
              <div className="ext-grid">
                {filteredExtensions.map((ext) => (
                  <label className="ext-item check-label" key={ext.name}>
                    <span>
                      <span className="mono">{ext.name}</span>
                      {!ext.available && (
                        <span className="subtle" style={{ fontSize: 11, marginLeft: 4 }}>
                          (no DLL)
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
            </div>
          )}
        </section>

        <section className="panel">
          <div className="panel-header">
            <h3 className="panel-title">Server Module Catalog</h3>
            <span className="mono subtle tabular">{state?.modules.length ?? 0}</span>
          </div>

          {!state || state.modules.length === 0 ? (
            <div className="empty-state">No modules found.</div>
          ) : (
            <div className="row-list">
              {state.modules.map((mod) => (
                <div className="row-item" key={mod.id}>
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 8,
                        flexWrap: "wrap",
                      }}
                    >
                      <span style={{ fontWeight: 600 }}>{mod.name}</span>
                      {mod.comingSoon ? (
                        <span className="pill pill-muted">Not Installed</span>
                      ) : mod.installed ? (
                        <span className="pill pill-ok">Installed</span>
                      ) : (
                        <span className="pill pill-warn">Missing Binary</span>
                      )}
                    </div>
                    <div className="subtle" style={{ fontSize: 12, marginTop: 2 }}>
                      {mod.description}
                    </div>
                    <div
                      className="mono subtle truncate"
                      style={{ fontSize: 11, marginTop: 2 }}
                      title={mod.binaryPath}
                    >
                      {mod.binaryPath}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}