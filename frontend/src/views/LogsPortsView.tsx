import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { LogSource, PortStatus } from "../types/lipl";

interface LogsPortsViewProps {
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
  windowVisible?: boolean;
}

export function LogsPortsView({ onNotify, windowVisible = true }: LogsPortsViewProps) {
  const [sources, setSources] = useState<LogSource[]>([]);
  const [activeSource, setActiveSource] = useState("nginx-error");
  const [lines, setLines] = useState<string[]>([]);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [ports, setPorts] = useState<PortStatus[]>([]);
  const [busyPort, setBusyPort] = useState<number | null>(null);
  const logInFlightRef = useRef(false);

  const loadLog = useCallback(
    async (sourceId: string, skipIfBusy = false) => {
      if (skipIfBusy && logInFlightRef.current) {
        return;
      }
      logInFlightRef.current = true;
      try {
        const res = await liplApi.ReadLog(sourceId, 200);
        setLines((prev) => {
          if (
            prev.length === res.lines.length &&
            prev.every((line, idx) => line === res.lines[idx])
          ) {
            return prev;
          }
          return res.lines;
        });
      } catch (err) {
        onNotify("err", formatError(err));
      } finally {
        logInFlightRef.current = false;
      }
    },
    [onNotify]
  );

  const loadPorts = useCallback(async () => {
    try {
      const list = await liplApi.InspectCorePorts();
      setPorts(list);
    } catch (err) {
      onNotify("err", formatError(err));
    }
  }, [onNotify]);

  useEffect(() => {
    liplApi
      .GetLogSources()
      .then((list) => {
        setSources(list);
        if (list.length > 0) {
          setActiveSource(list[0].id);
        }
      })
      .catch((err) => onNotify("err", formatError(err)));
    void loadPorts();
  }, [loadPorts, onNotify]);

  useEffect(() => {
    if (!windowVisible) {
      return;
    }
    void loadLog(activeSource);
    if (!autoRefresh) {
      return;
    }
    const timer = window.setInterval(() => {
      if (document.hidden || !windowVisible) {
        return;
      }
      void loadLog(activeSource, true);
    }, 2500);
    return () => window.clearInterval(timer);
  }, [activeSource, autoRefresh, loadLog, windowVisible]);

  const logText = useMemo(
    () => (lines.length > 0 ? lines.join("\n") : "Belum ada catatan log pada sumber ini."),
    [lines]
  );

  const handleClearLog = async () => {
    try {
      await liplApi.ClearLog(activeSource);
      setLines([]);
      onNotify("ok", "Log berhasil dikosongkan.");
    } catch (err) {
      onNotify("err", formatError(err));
    }
  };

  const handleFreePort = async (port: number) => {
    setBusyPort(port);
    try {
      await liplApi.FreeConflictingPort(port);
      await loadPorts();
      onNotify("ok", `Port ${port} berhasil dibebaskan.`);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setBusyPort(null);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h2 className="page-title">Log & Port</h2>
          <p className="page-desc">
            Pantau log error secara langsung dan deteksi bentrok port TCP di Windows.
          </p>
        </div>
      </div>

      <div className="card" style={{ marginBottom: 18 }}>
        <div className="card-top">
          <div className="btn-row">
            {sources.map((src) => (
              <button
                key={src.id}
                type="button"
                className={`btn btn-sm ${activeSource === src.id ? "btn-primary" : ""}`}
                onClick={() => setActiveSource(src.id)}
              >
                {src.label}
              </button>
            ))}
          </div>

          <div className="btn-row" style={{ alignItems: "center" }}>
            <label className="muted" style={{ display: "flex", alignItems: "center", gap: 6 }}>
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
              />
              Auto-refresh
            </label>
            <button type="button" className="btn btn-sm" onClick={() => loadLog(activeSource)}>
              Muat Ulang
            </button>
            <button type="button" className="btn btn-sm btn-danger" onClick={handleClearLog}>
              Bersihkan
            </button>
          </div>
        </div>

        <div className="log-box">{logText}</div>
      </div>

      <div className="card">
        <div className="card-top">
          <h3 className="card-title">Status Port TCP Inti</h3>
          <button type="button" className="btn btn-sm" onClick={loadPorts}>
            Pindai Ulang Port
          </button>
        </div>

        <table className="table-wrap">
          <thead>
            <tr>
              <th>Port</th>
              <th>Status</th>
              <th>PID</th>
              <th>Proses</th>
              <th>Aksi</th>
            </tr>
          </thead>
          <tbody>
            {ports.map((item) => {
              const canKill = item.inUse && (item.pid ?? 0) >= 5;
              return (
                <tr key={item.port}>
                  <td className="mono">{item.port}</td>
                  <td>
                    {item.inUse ? (
                      <span className="pill pill-warn">Terpakai</span>
                    ) : (
                      <span className="pill pill-ok">Bebas</span>
                    )}
                  </td>
                  <td className="mono">{item.pid || "-"}</td>
                  <td className="mono">{item.processName || "-"}</td>
                  <td>
                    {canKill ? (
                      <button
                        type="button"
                        className="btn btn-sm btn-danger"
                        disabled={busyPort === item.port}
                        onClick={() => handleFreePort(item.port)}
                      >
                        {busyPort === item.port ? "Menghentikan..." : "Hentikan Proses"}
                      </button>
                    ) : (
                      <span className="muted">-</span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}