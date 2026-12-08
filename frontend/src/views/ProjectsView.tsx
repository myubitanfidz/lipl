import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { formatError, liplApi, subscribeWailsEvent } from "../lib/wailsBridge";
import type {
  Project,
  SSLStatus,
  ShareDownloadProgress,
  ShareStatus,
  TunnelInfo,
} from "../types/lipl";

interface ProjectsViewProps {
  droppedPaths: string[];
  onConsumeDrop: () => void;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
  windowVisible?: boolean;
}

export function ProjectsView({
  droppedPaths,
  onConsumeDrop,
  onRefreshDashboard,
  onNotify,
  windowVisible = true,
}: ProjectsViewProps) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [sslStatus, setSSLStatus] = useState<SSLStatus | null>(null);
  const [shareStatus, setShareStatus] = useState<ShareStatus | null>(null);
  const [downloadProgress, setDownloadProgress] = useState<ShareDownloadProgress | null>(null);
  const [customDomain, setCustomDomain] = useState("");
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const shareInFlightRef = useRef(false);
  const wasHiddenRef = useRef(false);
  const lastShareJsonRef = useRef("");

  const applyShareStatus = useCallback((next: ShareStatus) => {
    const serialized = JSON.stringify(next);
    if (serialized !== lastShareJsonRef.current) {
      lastShareJsonRef.current = serialized;
      setShareStatus(next);
    }
  }, []);

  const loadData = useCallback(async () => {
    try {
      const [list, ssl, share] = await Promise.all([
        liplApi.ListProjects(),
        liplApi.GetSSLStatus(),
        liplApi.GetShareStatus(),
      ]);
      setProjects(list);
      setSSLStatus(ssl);
      applyShareStatus(share);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [applyShareStatus, onNotify]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  useEffect(() => {
    const unsubStatus = subscribeWailsEvent<ShareStatus>("share:updated", (next) => {
      if (!next) {
        return;
      }
      applyShareStatus(next);
      if (next.installed) {
        setDownloadProgress(null);
      }
    });
    const unsubProgress = subscribeWailsEvent<ShareDownloadProgress>(
      "share:download-progress",
      (progress) => {
        if (!progress) {
          return;
        }
        setDownloadProgress(progress);
      }
    );
    return () => {
      unsubStatus();
      unsubProgress();
    };
  }, [applyShareStatus]);

  useEffect(() => {
    if (!windowVisible) {
      wasHiddenRef.current = true;
      return;
    }

    const pollShare = async () => {
      if (shareInFlightRef.current || document.hidden || !windowVisible) {
        return;
      }
      shareInFlightRef.current = true;
      try {
        const next = await liplApi.GetShareStatus();
        applyShareStatus(next);
      } catch {
        // Abaikan error polling latar belakang sementara.
      } finally {
        shareInFlightRef.current = false;
      }
    };

    if (wasHiddenRef.current) {
      wasHiddenRef.current = false;
      void pollShare();
    }

    const timer = window.setInterval(() => {
      void pollShare();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [applyShareStatus, windowVisible]);

  const tunnelByProject = useMemo(() => {
    const map = new Map<string, TunnelInfo>();
    for (const t of shareStatus?.tunnels ?? []) {
      map.set(t.projectId, t);
    }
    return map;
  }, [shareStatus]);

  const registerFolder = useCallback(
    async (folderPath: string, domainOverride: string) => {
      setBusyKey("add-project");
      try {
        const res = await liplApi.AddProject(folderPath, domainOverride);
        setProjects(res.projects);
        setCustomDomain("");
        await onRefreshDashboard();

        if (res.warning) {
          onNotify("warn", `Proyek ${res.project?.domain ?? ""} ditambahkan. ${res.warning}`);
        } else {
          onNotify("ok", `Proyek ${res.project?.domain ?? ""} siap diakses.`);
        }
      } catch (err) {
        onNotify("err", formatError(err));
      } finally {
        setBusyKey(null);
      }
    },
    [onNotify, onRefreshDashboard]
  );

  useEffect(() => {
    if (droppedPaths.length === 0) {
      return;
    }
    const targetPath = droppedPaths[0];
    onConsumeDrop();
    void registerFolder(targetPath, "");
  }, [droppedPaths, onConsumeDrop, registerFolder]);

  const handlePickAndAdd = async () => {
    try {
      const folder = await liplApi.PickFolderDialog("Pilih Folder Proyek Web");
      if (!folder) {
        return;
      }
      await registerFolder(folder, customDomain.trim());
    } catch (err) {
      onNotify("err", formatError(err));
    }
  };

  const handleTrustRootCA = async () => {
    setBusyKey("trust-ca");
    try {
      const next = await liplApi.TrustLocalRootCA();
      setSSLStatus(next);
      if (next.rootTrusted) {
        onNotify("ok", "Root CA lokal lipl berhasil dipasang ke Windows Trusted Root Store.");
      } else {
        onNotify("warn", "Root CA tercetak, tetapi belum terdeteksi di Windows Root Store.");
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleDownloadCloudflared = async () => {
    setBusyKey("download-cf");
    setDownloadProgress(null);
    try {
      const next = await liplApi.DownloadCloudflared();
      applyShareStatus(next);
      onNotify("ok", "cloudflared.exe berhasil diunduh dan siap dipakai untuk Share Publik.");
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
      setDownloadProgress(null);
    }
  };

  const handleToggleShare = async (project: Project) => {
    const activeTunnel = tunnelByProject.get(project.id);
    setBusyKey(`share-${project.id}`);
    try {
      if (activeTunnel) {
        await liplApi.StopProjectShare(project.id);
        const next = await liplApi.GetShareStatus();
        applyShareStatus(next);
        onNotify("ok", `Share publik untuk ${project.domain} dihentikan.`);
      } else {
        const tunnel = await liplApi.StartProjectShare(project.id);
        const next = await liplApi.GetShareStatus();
        applyShareStatus(next);
        onNotify("ok", `Proyek ${project.domain} aktif di ${tunnel.publicUrl}`);
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleStopAllShares = async () => {
    setBusyKey("stop-all-shares");
    try {
      await liplApi.StopAllShares();
      const next = await liplApi.GetShareStatus();
      applyShareStatus(next);
      onNotify("ok", "Seluruh Cloudflare Quick Tunnel telah dihentikan.");
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleCopyURL = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      onNotify("ok", `URL disalin: ${url}`);
    } catch {
      onNotify("warn", `Salin manual URL berikut: ${url}`);
    }
  };

  const handleToggleSSL = async (project: Project) => {
    setBusyKey(`ssl-${project.id}`);
    try {
      const nextEnabled = !project.sslEnabled;
      const res = await liplApi.ToggleProjectSSL(project.id, nextEnabled);
      setProjects(res.projects);
      const updatedSSL = await liplApi.GetSSLStatus();
      setSSLStatus(updatedSSL);

      if (res.warning) {
        onNotify("warn", res.warning);
      } else {
        onNotify(
          "ok",
          nextEnabled
            ? `HTTPS aktif untuk https://${project.domain}`
            : `HTTPS dinonaktifkan untuk http://${project.domain}`
        );
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleRelocate = async (project: Project) => {
    setBusyKey(`relocate-${project.id}`);
    try {
      const newFolder = await liplApi.PickFolderDialog(`Pindahkan Lokasi ${project.domain}`);
      if (!newFolder) {
        return;
      }
      const res = await liplApi.RelocateProject(project.id, newFolder);
      setProjects(res.projects);
      onNotify(
        res.warning ? "warn" : "ok",
        res.warning || `Lokasi folder ${project.domain} diperbarui.`
      );
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleRemove = async (project: Project) => {
    setBusyKey(`remove-${project.id}`);
    try {
      const res = await liplApi.RemoveProject(project.id);
      setProjects(res.projects);
      const nextShare = await liplApi.GetShareStatus();
      applyShareStatus(nextShare);
      await onRefreshDashboard();
      onNotify(
        res.warning ? "warn" : "ok",
        res.warning || `Proyek ${project.domain} dihapus dari daftar.`
      );
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const handleSyncHosts = async () => {
    setBusyKey("sync-hosts");
    try {
      const res = await liplApi.SyncAllVHostsAndHosts();
      setProjects(res.projects);
      if (res.warning) {
        onNotify("warn", res.warning);
      } else {
        onNotify("ok", "Seluruh vhost Nginx dan file hosts Windows berhasil disinkronkan.");
      }
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyKey(null);
    }
  };

  const isBusy = busyKey !== null;

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Proyek Lintas Drive</h2>
          <p className="page-desc">
            Tarik folder proyek dari partisi mana saja untuk vhost .test, HTTPS lokal, dan Share
            Publik.
          </p>
        </div>

        <div className="btn-row">
          <button type="button" className="btn" disabled={isBusy} onClick={handleSyncHosts}>
            Sinkronkan Hosts & VHost
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={isBusy}
            onClick={handlePickAndAdd}
          >
            Pilih Folder Proyek
          </button>
        </div>
      </div>

      <div className={`banner ${sslStatus?.rootTrusted ? "banner-info" : "banner-warn"}`}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 12,
            flexWrap: "wrap",
          }}
        >
          <div>
            <strong>Auto-SSL Lokal (Native x509): </strong>
            {sslStatus?.rootTrusted ? (
              <span>Root CA sudah dipercaya Windows. HTTPS proyek tampil hijau di browser.</span>
            ) : (
              <span>
                Root CA belum dipasang ke Windows Root Store. Pasang sekali agar browser percaya
                sertifikat <span className="mono">https://*.test</span>.
              </span>
            )}
          </div>
          {!sslStatus?.rootTrusted && (
            <button
              type="button"
              className="btn btn-sm btn-primary"
              disabled={isBusy}
              onClick={handleTrustRootCA}
            >
              {busyKey === "trust-ca" ? "Memasang..." : "Pasang Root CA ke Windows"}
            </button>
          )}
        </div>
      </div>

      <div className={`banner ${shareStatus?.installed ? "banner-info" : "banner-warn"}`}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 12,
            flexWrap: "wrap",
          }}
        >
          <div>
            <strong>Share Publik (Cloudflare Quick Tunnel): </strong>
            {shareStatus?.installed ? (
              <span>
                Siap dipakai tanpa akun Cloudflare ({shareStatus.activeCount} tunnel aktif).
              </span>
            ) : (
              <span>
                Binary <span className="mono">cloudflared.exe</span> belum terpasang. Unduh satu
                klik untuk membagikan proyek ke internet.
              </span>
            )}
          </div>
          <div className="btn-row">
            {!shareStatus?.installed ? (
              <button
                type="button"
                className="btn btn-sm btn-primary"
                disabled={isBusy}
                onClick={handleDownloadCloudflared}
              >
                {busyKey === "download-cf"
                  ? downloadProgress && downloadProgress.total > 0
                    ? `Mengunduh ${downloadProgress.percent}%...`
                    : downloadProgress && downloadProgress.downloaded > 0
                      ? `Mengunduh ${(downloadProgress.downloaded / (1024 * 1024)).toFixed(1)} MB...`
                      : "Mengunduh..."
                  : "Unduh cloudflared Otomatis"}
              </button>
            ) : (
              shareStatus.activeCount > 0 && (
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={isBusy}
                  onClick={handleStopAllShares}
                >
                  Hentikan Semua Tunnel
                </button>
              )
            )}
          </div>
        </div>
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
        <div style={{ fontWeight: 600, marginBottom: 6 }}>
          Tarik & Lepas Folder Proyek dari Windows Explorer ke Sini
        </div>
        <div className="muted" style={{ marginBottom: 12 }}>
          Folder Laravel otomatis diarahkan ke <span className="mono">/public</span>. Opsional isi
          domain kustom sebelum klik Pilih Folder:
        </div>
        <input
          type="text"
          className="input-text"
          style={{ width: 280 }}
          placeholder="Contoh: uks-digital.test (opsional)"
          value={customDomain}
          onChange={(e) => setCustomDomain(e.target.value)}
        />
      </div>

      {projects.length === 0 ? (
        <div className="card muted">
          Belum ada proyek terdaftar. Tarik folder proyek atau klik <strong>Pilih Folder Proyek</strong>.
        </div>
      ) : (
        <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          {projects.map((project) => {
            const activeTunnel = tunnelByProject.get(project.id);
            const sharingThis = busyKey === `share-${project.id}`;

            return (
              <div className="card" key={project.id}>
                <div className="card-top">
                  <div>
                    <h3 className="card-title">
                      {project.sslEnabled ? "https://" : "http://"}
                      {project.domain}
                    </h3>
                    <div className="mono muted" style={{ marginTop: 2 }}>
                      {project.rootPath}
                    </div>
                  </div>
                  <div className="btn-row">
                    {activeTunnel && <span className="pill pill-ok">Publik Aktif</span>}
                    <span className={`pill ${project.sslEnabled ? "pill-ok" : "pill-muted"}`}>
                      {project.sslEnabled ? "HTTPS" : "HTTP"}
                    </span>
                    <span className="pill pill-ok">{project.framework}</span>
                  </div>
                </div>

                <div className="muted" style={{ fontSize: 12, marginBottom: 12 }}>
                  Document Root: <span className="mono">{project.documentRoot}</span>
                </div>

                {activeTunnel && (
                  <div className="banner banner-info" style={{ marginBottom: 12, padding: "10px 12px" }}>
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        gap: 10,
                        flexWrap: "wrap",
                      }}
                    >
                      <div>
                        <div style={{ fontSize: 12 }} className="muted">
                          URL Publik Sementara (berhenti otomatis saat ditutup):
                        </div>
                        <div className="mono" style={{ fontWeight: 600 }}>
                          {activeTunnel.publicUrl}
                        </div>
                      </div>
                      <div className="btn-row">
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => void handleCopyURL(activeTunnel.publicUrl)}
                        >
                          Salin URL
                        </button>
                        <button
                          type="button"
                          className="btn btn-sm btn-primary"
                          onClick={() =>
                            liplApi
                              .OpenExternalURL(activeTunnel.publicUrl)
                              .catch((err) => onNotify("err", formatError(err)))
                          }
                        >
                          Buka URL Publik
                        </button>
                      </div>
                    </div>
                  </div>
                )}

                <div className="btn-row">
                  <button
                    type="button"
                    className="btn btn-sm btn-primary"
                    onClick={() =>
                      liplApi
                        .OpenProjectInBrowser(project.domain)
                        .catch((err) => onNotify("err", formatError(err)))
                    }
                  >
                    Buka Browser
                  </button>
                  <button
                    type="button"
                    className={`btn btn-sm ${activeTunnel ? "btn-danger" : "btn-success"}`}
                    disabled={isBusy || (!activeTunnel && !shareStatus?.installed)}
                    onClick={() => handleToggleShare(project)}
                  >
                    {sharingThis
                      ? activeTunnel
                        ? "Menghentikan..."
                        : "Membuka Tunnel..."
                      : activeTunnel
                        ? "Hentikan Share"
                        : "Share Publik"}
                  </button>
                  <button
                    type="button"
                    className={`btn btn-sm ${project.sslEnabled ? "" : "btn-success"}`}
                    disabled={isBusy}
                    onClick={() => handleToggleSSL(project)}
                  >
                    {project.sslEnabled ? "Matikan HTTPS" : "Aktifkan HTTPS"}
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() =>
                      liplApi
                        .OpenFolderInExplorer(project.rootPath)
                        .catch((err) => onNotify("err", formatError(err)))
                    }
                  >
                    Buka Folder
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={isBusy}
                    onClick={() => handleRelocate(project)}
                  >
                    Ubah Lokasi
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm btn-danger"
                    disabled={isBusy}
                    onClick={() => handleRemove(project)}
                  >
                    Hapus
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}