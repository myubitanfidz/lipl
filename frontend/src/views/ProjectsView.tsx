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
    <div className="page">
      <div className="page-header">
        <div>
          <h2 className="page-title">Projects</h2>
          <p className="page-desc">
            Cross-drive web project folders with .test vhosts, local HTTPS, and public tunnels.
          </p>
        </div>

        <div className="btn-row">
          <button
            type="button"
            className="btn btn-ghost"
            disabled={isBusy}
            onClick={handleSyncHosts}
          >
            Sync Hosts & VHosts
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={isBusy}
            onClick={handlePickAndAdd}
          >
            Add Project Folder
          </button>
        </div>
      </div>

      <div className={`notice ${sslStatus?.rootTrusted ? "notice-info" : "notice-warn"}`}>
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
            <strong>Auto-SSL CA: </strong>
            {sslStatus?.rootTrusted ? (
              <span>Windows trusts the local Root CA. Local HTTPS certificates are valid.</span>
            ) : (
              <span>
                Local Root CA is not trusted by Windows yet for{" "}
                <span className="mono">https://*.test</span>.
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
              {busyKey === "trust-ca" ? "Installing..." : "Trust Root CA"}
            </button>
          )}
        </div>
      </div>

      <div className={`notice ${shareStatus?.installed ? "notice-info" : "notice-warn"}`}>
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
            <strong>Cloudflare Quick Tunnel: </strong>
            {shareStatus?.installed ? (
              <span>
                Installed (<span className="mono tabular">{shareStatus.activeCount}</span> active{" "}
                {shareStatus.activeCount === 1 ? "tunnel" : "tunnels"}).
              </span>
            ) : (
              <span>
                <span className="mono">cloudflared.exe</span> is not installed. Download to share
                local projects publicly.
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
                {busyKey === "download-cf" ? "Downloading..." : "Download cloudflared"}
              </button>
            ) : (
              shareStatus.activeCount > 0 && (
                <button
                  type="button"
                  className="btn btn-sm btn-danger-ghost"
                  disabled={isBusy}
                  onClick={handleStopAllShares}
                >
                  Stop All Tunnels
                </button>
              )
            )}
          </div>
        </div>

        {(busyKey === "download-cf" || downloadProgress !== null) && (
          <div className="progress-wrap" style={{ marginTop: 10 }}>
            <div className="progress-meta">
              <span>Downloading cloudflared.exe</span>
              <span className="mono tabular">
                {downloadProgress && downloadProgress.total > 0
                  ? `${downloadProgress.percent}%`
                  : downloadProgress && downloadProgress.downloaded > 0
                    ? `${(downloadProgress.downloaded / (1024 * 1024)).toFixed(1)} MB`
                    : "Connecting..."}
              </span>
            </div>
            <progress
              className="progress-bar"
              aria-label="Downloading cloudflared.exe"
              max={100}
              {...(downloadProgress && downloadProgress.total > 0
                ? { value: downloadProgress.percent }
                : {})}
            />
          </div>
        )}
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
          Drop a project folder from any drive
        </div>
        <div className="muted" style={{ marginBottom: 12 }}>
          Laravel roots auto-target <span className="mono">/public</span>. Optional custom domain
          before picking a folder:
        </div>
        <input
          type="text"
          className="input-text mono"
          style={{ width: 280 }}
          placeholder="example.test (optional)"
          aria-label="Custom domain (optional)"
          value={customDomain}
          onChange={(e) => setCustomDomain(e.target.value)}
        />
      </div>

      <div className="panel">
        <div className="panel-header">
          <span>Registered Projects</span>
          <span className="mono muted tabular">{projects.length}</span>
        </div>

        {projects.length === 0 ? (
          <div className="empty-state">
            No registered projects yet. Drop a folder above or click{" "}
            <strong>Add Project Folder</strong>.
          </div>
        ) : (
          <div className="row-list">
            {projects.map((project) => {
              const activeTunnel = tunnelByProject.get(project.id);
              const sharingThis = busyKey === `share-${project.id}`;

              return (
                <div className="row-item project-item" key={project.id}>
                  <div className="project-item-header">
                    <div className="project-item-info">
                      <div className="project-item-title-row">
                        <span
                          className="mono scrollable-mono"
                          style={{ fontWeight: 600 }}
                          title={`${project.sslEnabled ? "https://" : "http://"}${project.domain}`}
                        >
                          {project.sslEnabled ? "https://" : "http://"}
                          {project.domain}
                        </span>
                        <span className={`pill ${project.sslEnabled ? "pill-ok" : "pill-muted"}`}>
                          {project.sslEnabled ? "HTTPS" : "HTTP"}
                        </span>
                        <span className="pill pill-muted">{project.framework}</span>
                      </div>

                      <div
                        className="mono muted scrollable-mono"
                        style={{ fontSize: 12 }}
                        title={project.rootPath}
                      >
                        {project.rootPath}
                      </div>

                      <div className="project-path-row muted">
                        <span style={{ flexShrink: 0 }}>Document root:</span>
                        <span
                          className="mono subtle scrollable-mono"
                          title={project.documentRoot}
                        >
                          {project.documentRoot}
                        </span>
                      </div>
                    </div>

                    <div className="btn-row project-item-actions">
                      <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        onClick={() =>
                          liplApi
                            .OpenProjectInBrowser(project.domain)
                            .catch((err) => onNotify("err", formatError(err)))
                        }
                      >
                        Open
                      </button>
                      <button
                        type="button"
                        className={`btn btn-sm ${activeTunnel ? "btn-danger-ghost" : "btn-success"}`}
                        disabled={isBusy || (!activeTunnel && !shareStatus?.installed)}
                        onClick={() => handleToggleShare(project)}
                      >
                        {sharingThis
                          ? activeTunnel
                            ? "Stopping..."
                            : "Starting..."
                          : activeTunnel
                            ? "Stop Share"
                            : "Share"}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-ghost"
                        disabled={isBusy}
                        onClick={() => handleToggleSSL(project)}
                      >
                        {project.sslEnabled ? "Disable HTTPS" : "Enable HTTPS"}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-ghost"
                        onClick={() =>
                          liplApi
                            .OpenFolderInExplorer(project.rootPath)
                            .catch((err) => onNotify("err", formatError(err)))
                        }
                      >
                        Folder
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-ghost"
                        disabled={isBusy}
                        onClick={() => handleRelocate(project)}
                      >
                        Relocate
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-danger-ghost"
                        disabled={isBusy}
                        onClick={() => handleRemove(project)}
                      >
                        Remove
                      </button>
                    </div>
                  </div>

                  {activeTunnel && (
                    <div className="tunnel-box">
                      <div className="tunnel-meta">
                        <span className="pill pill-ok" style={{ flexShrink: 0 }}>
                          <span className="dot dot-ok" />
                          Tunnel active (HTTP/2)
                        </span>
                        <span
                          className="mono tunnel-url scrollable-mono"
                          title={activeTunnel.publicUrl}
                        >
                          {activeTunnel.publicUrl}
                        </span>
                      </div>
                      <div className="btn-row tunnel-actions">
                        <button
                          type="button"
                          className="btn btn-xs btn-ghost"
                          onClick={() => void handleCopyURL(activeTunnel.publicUrl)}
                        >
                          Copy URL
                        </button>
                        <button
                          type="button"
                          className="btn btn-xs btn-primary"
                          onClick={() =>
                            liplApi
                              .OpenExternalURL(activeTunnel.publicUrl)
                              .catch((err) => onNotify("err", formatError(err)))
                          }
                        >
                          Open Public URL
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}