// Allegati nel modulo «Nuova richiesta»: si aggiungono già in bozza (il file resta con la bozza e diventa allegato della
// richiesta all'invio), senza aspettare di averla inviata.
import { useState } from "react";
import { reportApi, type PortalDraftFile } from "../../api/reportApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { bytes } from "../collab/Collaboration";

/** Quanti file al massimo per bozza (come sul server). */
export const MAX_DRAFT_FILES = 10;

export function DraftFiles({
  files,
  setFiles,
  ensureDraft,
  draftId,
}: {
  files: PortalDraftFile[];
  setFiles: (f: PortalDraftFile[]) => void;
  /** Salva la bozza se non c'è ancora e ne dà l'id: il file si carica sulla bozza. */
  ensureDraft: () => Promise<string>;
  draftId: () => string | null;
}) {
  const t = useT();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);
  const full = files.length >= MAX_DRAFT_FILES;
  const add = async (picked: File[]) => {
    setError(null);
    let list = files;
    for (const file of picked) {
      if (list.length >= MAX_DRAFT_FILES) break;
      setBusy(file.name);
      try {
        const id = await ensureDraft();
        const saved = await reportApi.uploadDraftFile(id, file);
        list = [...list, saved];
        setFiles(list);
      } catch (e) {
        setError(e);
        break;
      }
    }
    setBusy(null);
  };
  const remove = async (f: PortalDraftFile) => {
    const id = draftId();
    if (!id) return;
    setError(null);
    try {
      await reportApi.deleteDraftFile(id, f.id);
      setFiles(files.filter((x) => x.id !== f.id));
    } catch (e) {
      setError(e);
    }
  };
  return (
    <section
      className="flex flex-col gap-2 border-t border-hair pt-4"
      aria-label={t("portal.nuova.files.title")}
      data-testid="portale-allegati-modulo"
    >
      <h3 className="m-0 text-[14px] font-bold">
        {t("portal.nuova.files.title")}{" "}
        <span className="font-normal text-muted">({t("portal.nuova.files.optional")})</span>
      </h3>
      <p className="m-0 text-[12.5px] text-muted">{t("portal.nuova.files.hint", { max: MAX_DRAFT_FILES })}</p>
      {files.length === 0 ? (
        <p className="m-0 text-[13px] text-muted">{t("portal.nuova.files.none")}</p>
      ) : (
        <ul className="m-0 list-none p-0">
          {files.map((f) => (
            <li key={f.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1.5">
              <span className="min-w-0 flex-[1_1_160px] font-medium [overflow-wrap:anywhere]">{f.name}</span>
              <span className="font-mono text-[11.5px] text-muted tabular">{bytes(f.size_bytes)}</span>
              <button
                type="button"
                className="touch-44 text-[12.5px] text-muted underline hover:text-danger"
                aria-label={t("portal.nuova.files.removeNamed", { name: f.name })}
                onClick={() => void remove(f)}
              >
                {t("portal.nuova.files.remove")}
              </button>
            </li>
          ))}
        </ul>
      )}
      {busy && (
        <p role="status" className="m-0 text-[12.5px] text-muted">
          {t("portal.nuova.files.uploading", { name: busy })}
        </p>
      )}
      {full ? (
        <p className="m-0 text-[12.5px] text-muted">{t("portal.nuova.files.full", { max: MAX_DRAFT_FILES })}</p>
      ) : (
        <label className="btn min-h-[44px] cursor-pointer self-start md:min-h-0">
          {t("portal.nuova.files.add")}
          <input
            type="file"
            multiple
            className="sr-only"
            disabled={!!busy}
            onChange={(e) => {
              const picked = Array.from(e.target.files ?? []);
              e.target.value = "";
              if (picked.length) void add(picked);
            }}
          />
        </label>
      )}
      <ErrorNote error={error} />
    </section>
  );
}
