import { useState } from "react";
import { formatError, liplApi } from "../lib/wailsBridge";
import type { PortConflictInfo, SettingsResult } from "../types/lipl";

interface PortConflictBannerProps {
  conflicts: PortConflictInfo[];
  onResolved?: (result: SettingsResult) => Promise<void> | void;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

/** Displays detected port conflicts with process attribution and a 1-click safe-port switch. */
export function PortConflictBanner({
  conflicts,
  onResolved,
  onNotify,
}: PortConflictBannerProps) {
  const [switching, setSwitching] = useState(false);

  if (conflicts.length === 0) {
    return null;
  }

  const handleSwitchSafePorts = async () => {
    if (switching) {
      return;
    }
    setSwitching(true);
    try {
      const res = await liplApi.SwitchToSafePorts();
      if (res.warnings?.length) {
        onNotify("warn", `Port dipindahkan dengan catatan: ${res.warnings.join(" | ")}`);
      } else {
        onNotify("ok", "Port layanan berhasil dipindahkan ke port aman.");
      }
      await onResolved?.(res);
    } catch (err) {
      onNotify("err", formatError(err));
    } finally {
      setSwitching(false);
    }
  };

  return (
    <div className="notice notice-warn port-conflict-banner" role="alert">
      <div className="port-conflict-head">
        <div>
          <strong>Konflik Port Terdeteksi</strong>
          <span className="port-conflict-sub">
            {" "}
            — Port berikut sedang dipakai proses lain di Windows.
          </span>
        </div>
        <button
          type="button"
          className="btn btn-sm btn-primary"
          disabled={switching}
          onClick={() => void handleSwitchSafePorts()}
        >
          {switching ? "Memindahkan..." : "Pindah ke Port Aman"}
        </button>
      </div>

      <ul className="port-conflict-list">
        {conflicts.map((item) => {
          const procLabel = item.processName?.trim() || "Proses lain";
          const pidLabel = item.pid > 0 ? `PID ${item.pid}` : "PID tidak diketahui";
          return (
            <li key={`${item.serviceId}-${item.port}`} className="port-conflict-item">
              <span className="port-conflict-service">
                <strong>{item.serviceName}</strong>{" "}
                <span className="mono tabular">:{item.port}</span>
              </span>
              <span className="port-conflict-detail">
                dipakai oleh <span className="mono">{procLabel}</span>{" "}
                <span className="mono tabular">({pidLabel})</span>
                {item.suggestedPort ? (
                  <>
                    {" "}
                    &rarr; Port aman:{" "}
                    <span className="mono tabular">:{item.suggestedPort}</span>
                  </>
                ) : null}
              </span>
              {item.message ? (
                <span className="port-conflict-msg">{item.message}</span>
              ) : null}
            </li>
          );
        })}
      </ul>
    </div>
  );
}
