import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { formatError, havenampApi, subscribeWailsEvent } from "../lib/wailsBridge";
import type {
  CreateProjectProgress,
  CreateProjectResult,
  ProjectTemplate,
} from "../types/havenamp";

interface NewProjectModalProps {
  open: boolean;
  onClose: () => void;
  onCreated: (result: CreateProjectResult) => Promise<void> | void;
  onNotify: (tone: "ok" | "warn" | "err", message: string) => void;
}

const PROJECT_NAME_RE = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$/;
const DB_NAME_RE = /^[a-z0-9_]{1,64}$/;

const TEMPLATE_OPTIONS: Array<{
  value: ProjectTemplate;
  label: string;
  hint: string;
}> = [
  {
    value: "starter",
    label: "index.php tes cepat",
    hint: "Membuat folder proyek dengan file index.php siap uji.",
  },
  {
    value: "empty",
    label: "Folder kosong",
    hint: "Membuat folder kosong + virtual host .test langsung aktif.",
  },
  {
    value: "laravel",
    label: "Laravel 1 Klik",
    hint: "Membuat proyek Laravel baru lengkap dengan .env & public root.",
  },
];

function validateProjectName(raw: string): string | null {
  const value = raw.trim();
  if (!value) {
    return "Nama proyek wajib diisi.";
  }
  if (value.length > 63) {
    return "Nama proyek maksimal 63 karakter.";
  }
  if (!PROJECT_NAME_RE.test(value)) {
    return "Gunakan huruf kecil, angka, dan tanda hubung (-), tanpa diawali/diakhiri (-).";
  }
  return null;
}

function validateDatabaseName(raw: string): string | null {
  const value = raw.trim();
  if (!value) {
    return "Nama database wajib diisi.";
  }
  if (value.length > 64) {
    return "Nama database maksimal 64 karakter.";
  }
  if (!DB_NAME_RE.test(value)) {
    return "Gunakan huruf kecil, angka, dan garis bawah (_) maksimal 64 karakter.";
  }
  return null;
}

function joinWinPath(dir: string, leaf: string): string {
  const cleanDir = dir.trim().replace(/[\\/]+$/, "");
  if (!cleanDir) {
    return leaf;
  }
  return `${cleanDir}\\${leaf}`;
}

function isOutsideDialog(
  e: React.PointerEvent<HTMLDialogElement>,
  dialog: HTMLDialogElement
): boolean {
  const rect = dialog.getBoundingClientRect();
  return (
    e.clientX < rect.left ||
    e.clientX > rect.right ||
    e.clientY < rect.top ||
    e.clientY > rect.bottom
  );
}

/** Native <dialog> modal for creating a new local project with optional DB & Laravel setup. */
export function NewProjectModal({
  open,
  onClose,
  onCreated,
  onNotify,
}: NewProjectModalProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const prevOpenRef = useRef(false);
  const pressedOutsideRef = useRef(false);
  const logBoxRef = useRef<HTMLDivElement | null>(null);
  const nameInputRef = useRef<HTMLInputElement | null>(null);
  const dbInputRef = useRef<HTMLInputElement | null>(null);

  const titleId = useId();
  const nameInputId = useId();
  const nameErrorId = useId();
  const dbInputId = useId();
  const dbErrorId = useId();

  const [name, setName] = useState("");
  const [nameError, setNameError] = useState<string | null>(null);
  const [parentDir, setParentDir] = useState("");
  const [template, setTemplate] = useState<ProjectTemplate>("starter");
  const [createDb, setCreateDb] = useState(false);
  const [dbName, setDbName] = useState("");
  const [dbNameEdited, setDbNameEdited] = useState(false);
  const [dbError, setDbError] = useState<string | null>(null);
  const [runMigrate, setRunMigrate] = useState(true);

  const [creating, setCreating] = useState(false);
  const [canceling, setCanceling] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [progressMeta, setProgressMeta] = useState<{ stage: string; percent?: number } | null>(
    null
  );

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) {
      return;
    }

    if (open) {
      if (!dialog.open) {
        dialog.showModal();
      }
      if (!prevOpenRef.current) {
        setName("");
        setNameError(null);
        setTemplate("starter");
        setCreateDb(false);
        setDbName("");
        setDbNameEdited(false);
        setDbError(null);
        setRunMigrate(true);
        setSubmitError(null);
        setLogs([]);
        setProgressMeta(null);
        setCanceling(false);

        void havenampApi
          .GetDefaultProjectsDir()
          .then((dir) => {
            if (dir) {
              setParentDir(dir);
            }
          })
          .catch(() => {});
      }
    } else if (dialog.open) {
      dialog.close();
    }

    prevOpenRef.current = open;
  }, [open]);

  useEffect(() => {
    if (!open && !creating) {
      return;
    }
    return subscribeWailsEvent<CreateProjectProgress>("project:create-progress", (payload) => {
      if (!payload) {
        return;
      }
      setProgressMeta({ stage: payload.stage, percent: payload.percent });
      if (payload.line) {
        setLogs((prev) => {
          const next = [...prev, payload.line];
          return next.length > 400 ? next.slice(next.length - 400) : next;
        });
      }
    });
  }, [open, creating]);

  useEffect(() => {
    const id = window.requestAnimationFrame(() => {
      const el = logBoxRef.current;
      if (el) {
        el.scrollTop = el.scrollHeight;
      }
    });
    return () => window.cancelAnimationFrame(id);
  }, [logs]);

  const handleNameChange = (nextValue: string) => {
    setName(nextValue);
    if (nameError) {
      setNameError(null);
    }
    if (!dbNameEdited) {
      setDbName(nextValue.trim().replace(/-/g, "_"));
      if (dbError) {
        setDbError(null);
      }
    }
  };

  const handleDbNameChange = (nextValue: string) => {
    setDbName(nextValue);
    setDbNameEdited(true);
    if (dbError) {
      setDbError(null);
    }
  };

  const handlePickParentDir = async () => {
    if (creating) {
      return;
    }
    try {
      const picked = await havenampApi.PickFolderDialog("Pilih Folder Induk Proyek");
      if (picked) {
        setParentDir(picked);
      }
    } catch (err) {
      onNotify("err", formatError(err));
    }
  };

  const handleCancelClick = async () => {
    if (!creating) {
      onClose();
      return;
    }
    if (canceling) {
      return;
    }
    setCanceling(true);
    setLogs((prev) => [...prev, "Membatalkan pembuatan proyek..."]);
    try {
      await havenampApi.CancelProjectCreate();
    } catch (err) {
      onNotify("err", formatError(err));
      setCanceling(false);
    }
  };

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (creating) {
      return;
    }

    const trimmedName = name.trim();
    const nextNameErr = validateProjectName(trimmedName);
    const trimmedDb = dbName.trim();
    const nextDbErr = createDb ? validateDatabaseName(trimmedDb) : null;

    setNameError(nextNameErr);
    setDbError(nextDbErr);

    if (nextNameErr) {
      nameInputRef.current?.focus();
      return;
    }
    if (nextDbErr) {
      dbInputRef.current?.focus();
      return;
    }

    setCreating(true);
    setCanceling(false);
    setSubmitError(null);
    setLogs([`Menyiapkan proyek ${trimmedName} (${template})...`]);
    setProgressMeta({ stage: "preparing", percent: 0 });

    try {
      const res = await havenampApi.CreateProject({
        name: trimmedName,
        template,
        parentDir: parentDir.trim() || undefined,
        createDb,
        dbName: createDb ? trimmedDb : undefined,
        runMigrate: template === "laravel" && createDb ? runMigrate : false,
      });

      if (res.warnings?.length) {
        onNotify(
          "warn",
          `Proyek ${res.project.domain} dibuat dengan catatan: ${res.warnings.join(" | ")}`
        );
      } else {
        onNotify("ok", `Proyek ${res.project.domain} berhasil dibuat.`);
      }

      await onCreated(res);
      onClose();
    } catch (err) {
      const msg = formatError(err);
      setSubmitError(msg);
      setLogs((prev) => [...prev, `ERROR: ${msg}`]);
      onNotify("err", msg);
    } finally {
      setCreating(false);
      setCanceling(false);
    }
  };

  const slugPreview = name.trim() || "nama-proyek";
  const folderPreview = joinWinPath(parentDir || "<Folder Proyek Default>", slugPreview);
  const domainPreview = `http://${slugPreview}.test`;
  const pct =
    typeof progressMeta?.percent === "number"
      ? Math.max(0, Math.min(100, Math.round(progressMeta.percent)))
      : null;

  return (
    <dialog
      ref={dialogRef}
      className="update-modal project-modal"
      aria-labelledby={titleId}
      {...({ closedby: creating ? "none" : "any" } as Record<string, string>)}
      onCancel={(e) => {
        if (creating) {
          e.preventDefault();
        }
      }}
      onClose={() => {
        if (dialogRef.current) {
          dialogRef.current.returnValue = "";
        }
        if (creating) {
          dialogRef.current?.showModal();
          return;
        }
        onClose();
      }}
      onPointerDown={(e) => {
        if (creating || "closedBy" in HTMLDialogElement.prototype) {
          pressedOutsideRef.current = false;
          return;
        }
        const dialog = dialogRef.current;
        pressedOutsideRef.current = dialog ? isOutsideDialog(e, dialog) : false;
      }}
      onPointerUp={(e) => {
        if (creating || "closedBy" in HTMLDialogElement.prototype) {
          pressedOutsideRef.current = false;
          return;
        }
        const dialog = dialogRef.current;
        const wasOutside = pressedOutsideRef.current;
        pressedOutsideRef.current = false;
        if (wasOutside && dialog && isOutsideDialog(e, dialog)) {
          onClose();
        }
      }}
    >
      <form className="update-modal-card" onSubmit={(e) => void handleSubmit(e)} noValidate>
        <header className="update-modal-head">
          <h1 id={titleId} className="update-modal-title">
            Proyek Baru
          </h1>
          <span className="pill pill-round pill-muted mono">{domainPreview}</span>
        </header>

        <div className="update-modal-body">
          {submitError && (
            <div className="notice notice-err" role="alert">
              <span>{submitError}</span>
            </div>
          )}

          <div className="form-field">
            <label htmlFor={nameInputId}>Nama Proyek</label>
            <input
              ref={nameInputRef}
              id={nameInputId}
              type="text"
              className="input-text mono"
              placeholder="mis. toko-ku"
              value={name}
              disabled={creating}
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
              aria-invalid={nameError ? "true" : undefined}
              aria-describedby={nameError ? nameErrorId : undefined}
              onChange={(e) => handleNameChange(e.target.value)}
              onBlur={() => setNameError(validateProjectName(name))}
            />
            {nameError && (
              <span id={nameErrorId} className="field-error" role="alert">
                {nameError}
              </span>
            )}
          </div>

          <div className="project-preview-box">
            <div className="project-preview-row">
              <div className="project-preview-meta">
                <span className="project-preview-label">Folder Target</span>
                <span className="mono project-preview-path" title={folderPreview}>
                  {folderPreview}
                </span>
              </div>
              <button
                type="button"
                className="btn btn-xs btn-ghost"
                disabled={creating}
                onClick={() => void handlePickParentDir()}
              >
                Ubah Folder
              </button>
            </div>
            <div className="project-preview-row">
              <div className="project-preview-meta">
                <span className="project-preview-label">Domain Lokal</span>
                <span className="mono project-preview-domain">{domainPreview}</span>
              </div>
            </div>
          </div>

          <fieldset className="template-fieldset" disabled={creating}>
            <legend>Template Proyek</legend>
            <div className="template-radio-grid">
              {TEMPLATE_OPTIONS.map((opt) => {
                const selected = template === opt.value;
                return (
                  <label
                    key={opt.value}
                    className={`template-radio-card ${selected ? "selected" : ""}`}
                  >
                    <input
                      type="radio"
                      name="project-template"
                      value={opt.value}
                      checked={selected}
                      onChange={() => setTemplate(opt.value)}
                    />
                    <span className="template-radio-content">
                      <span className="template-radio-title">{opt.label}</span>
                      <span className="template-radio-hint">{opt.hint}</span>
                    </span>
                  </label>
                );
              })}
            </div>
          </fieldset>

          <div className="project-db-section">
            <label className="check-label">
              <input
                type="checkbox"
                checked={createDb}
                disabled={creating}
                onChange={(e) => {
                  const checked = e.target.checked;
                  setCreateDb(checked);
                  if (!checked) {
                    setDbError(null);
                  } else if (!dbNameEdited) {
                    setDbName(name.trim().replace(/-/g, "_"));
                  }
                }}
              />
              <span>Sekalian buat database MySQL</span>
            </label>

            {createDb && (
              <div className="form-field">
                <label htmlFor={dbInputId}>Nama Database</label>
                <input
                  ref={dbInputRef}
                  id={dbInputId}
                  type="text"
                  className="input-text mono"
                  placeholder="mis. toko_ku"
                  value={dbName}
                  disabled={creating}
                  autoCorrect="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  aria-invalid={dbError ? "true" : undefined}
                  aria-describedby={dbError ? dbErrorId : undefined}
                  onChange={(e) => handleDbNameChange(e.target.value)}
                  onBlur={() => setDbError(validateDatabaseName(dbName))}
                />
                {dbError && (
                  <span id={dbErrorId} className="field-error" role="alert">
                    {dbError}
                  </span>
                )}
              </div>
            )}

            {template === "laravel" && createDb && (
              <label className="check-label">
                <input
                  type="checkbox"
                  checked={runMigrate}
                  disabled={creating}
                  onChange={(e) => setRunMigrate(e.target.checked)}
                />
                <span>Jalankan migrasi awal (php artisan migrate)</span>
              </label>
            )}
          </div>

          {(creating || logs.length > 0) && (
            <div className="create-log-wrap">
              <div className="progress-meta">
                <span>{progressMeta?.stage || "Log proses"}</span>
                {pct !== null && <span>{pct}%</span>}
              </div>
              {pct !== null && <progress className="progress-bar" max={100} value={pct} />}
              <div
                ref={logBoxRef}
                className="create-log-box"
                role="log"
                aria-live="polite"
                aria-label="Log pembuatan proyek"
              >
                {logs.join("\n")}
              </div>
            </div>
          )}
        </div>

        <footer className="update-modal-footer">
          <button
            type="button"
            className="btn btn-ghost"
            disabled={canceling}
            onClick={() => void handleCancelClick()}
          >
            {canceling ? "Membatalkan..." : "Batal"}
          </button>
          <button type="submit" className="btn btn-primary" disabled={creating}>
            {creating ? "Membuat Proyek..." : "Buat Proyek"}
          </button>
        </footer>
      </form>
    </dialog>
  );
}
