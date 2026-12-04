import { useCallback, useEffect, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { Project, SSLStatus } from "../types/lipl";

interface ProjectsViewProps {
  droppedPaths: string[];
  onConsumeDrop: () => void;
  onRefreshDashboard: () => Promise<void>;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

export function ProjectsView({
  droppedPaths,
  onConsumeDrop,
  onRefreshDashboard,
  onNotify,
}: ProjectsViewProps) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [sslStatus, setSSLStatus] = useState<SSLStatus | null>(null);
  const [customDomain, setCustomDomain] = useState("");
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);

  const loadData = useCallback(async () => {
    try {
      const [list, ssl] = await Promise.all([
        liplApi.ListProjects(),
        liplApi.GetSSLStatus(),
      ]);
      setProjects(list);
      setSSLStatus(ssl);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const registerFolder = useCallback(
    async (folderPath: string, domainOverride: string) => {
      setBusy(true);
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
        setBusy(false);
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
    setBusy(true);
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
      setBusy(false);
    }
  };

  const handleToggleSSL = async (project: Project) => {
    setBusy(true);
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
      setBusy(false);
    }
  };

  const handleRelocate = async (project: Project) => {
    setBusy(true);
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
      setBusy(false);
    }
  };

  const handleRemove = async (project: Project) => {
    setBusy(true);
    try {
      const res = await liplApi.RemoveProject(project.id);
      setProjects(res.projects);
      await onRefreshDashboard();
      onNotify(
        res.warning ? "warn" : "ok",
        res.warning || `Proyek ${project.domain} dihapus dari daftar.`
      );
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSyncHosts = async () => {
    setBusy(true);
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
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Proyek Lintas Drive</h2>
          <p className="page-desc">
            Tarik folder proyek dari partisi mana saja untuk auto virtual host .test dan HTTPS lokal.
          </p>
        </div>

        <div className="btn-row">
          <button
            type="button"
            className="btn"
            disabled={busy}
            onClick={handleSyncHosts}
          >
            Sinkronkan Hosts & VHost
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy}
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
              disabled={busy}
              onClick={handleTrustRootCA}
            >
              Pasang Root CA ke Windows
            </button>
          )}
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
          {projects.map((project) => (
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
                  <span className={`pill ${project.sslEnabled ? "pill-ok" : "pill-muted"}`}>
                    {project.sslEnabled ? "HTTPS" : "HTTP"}
                  </span>
                  <span className="pill pill-ok">{project.framework}</span>
                </div>
              </div>

              <div className="muted" style={{ fontSize: 12, marginBottom: 12 }}>
                Document Root: <span className="mono">{project.documentRoot}</span>
              </div>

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
                  className={`btn btn-sm ${project.sslEnabled ? "" : "btn-success"}`}
                  disabled={busy}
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
                  disabled={busy}
                  onClick={() => handleRelocate(project)}
                >
                  Ubah Lokasi
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={busy}
                  onClick={() => handleRemove(project)}
                >
                  Hapus
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}