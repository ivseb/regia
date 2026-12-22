// Azioni in blocco sulla matrice dei requisiti: «Accetta tutti» e «Segna come realizzati», con l'anteprima di cosa succede
// e di cosa resta fuori (e perché) prima di confermare. Valgono sulle righe che la persona può trattare; le altre
// restano ferme con il motivo.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { sectestApi, type BulkResult } from "../../api/sectestApi";

type Column = { impact_key: string; application: string };

export function BulkRequirements({ refKey, columns }: { refKey: string; columns: Column[] }) {
  const t = useT();
  const qc = useQueryClient();
  const [action, setAction] = useState<"accept" | "ready" | null>(null);
  const [impact, setImpact] = useState("");
  const [note, setNote] = useState("");
  const [preview, setPreview] = useState<BulkResult | null>(null);
  const body = (dry: boolean) => ({
    action: action ?? "accept",
    filter: impact ? { work_packages: [impact] } : {},
    note: note.trim() || undefined,
    dry_run: dry,
  });
  const prev = useMutation({ mutationFn: () => sectestApi.bulk(refKey, body(true)), onSuccess: setPreview });
  const run = useMutation({
    mutationFn: () => sectestApi.bulk(refKey, body(false)),
    onSuccess: () => {
      setPreview(null);
      setAction(null);
      setNote("");
      void qc.invalidateQueries({ queryKey: ["requirements"] });
      void qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  const start = (a: "accept" | "ready") => {
    setAction(a);
    setPreview(null);
    prev.reset();
    run.reset();
  };
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-end gap-2">
        <button className="btn py-1 text-[12.5px]" onClick={() => start("accept")}>
          {t("security.bulk.accept")}
        </button>
        <button className="btn py-1 text-[12.5px]" onClick={() => start("ready")}>
          {t("security.bulk.ready")}
        </button>
      </div>
      {action && (
        <div className="flex flex-col gap-2 border border-hair p-3">
          <p className="m-0 font-semibold">{t(action === "accept" ? "security.bulk.accept" : "security.bulk.ready")}</p>
          <div className="flex flex-wrap items-end gap-3">
            {columns.length > 1 && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.f.applications")}</span>
                <Select
                  className="field"
                  value={impact}
                  onChange={(e) => {
                    setImpact(e.target.value);
                    setPreview(null);
                  }}
                >
                  <option value="">{t("security.all")}</option>
                  {columns.map((c) => (
                    <option key={c.impact_key} value={c.impact_key}>
                      {c.application}
                    </option>
                  ))}
                </Select>
              </label>
            )}
            <label className="flex min-w-[14rem] flex-1 flex-col gap-1">
              <span className="label">{t("security.bulk.note")}</span>
              <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
            </label>
            <button className="btn" disabled={prev.isPending} onClick={() => prev.mutate()}>
              {t("security.verify.preview")}
            </button>
            <button className="btn" onClick={() => setAction(null)}>
              {t("security.bulk.cancel")}
            </button>
          </div>
          <ErrorNote error={prev.error ?? run.error} />
          {preview && (
            <div role="status" className="flex flex-col gap-2">
              <p className="m-0">{t("security.bulk.preview", { message: preview.message })}</p>
              {preview.skipped.length > 0 && (
                <details>
                  <summary>{t("security.verify.skipped", { n: preview.skipped.length })}</summary>
                  <ul className="m-0 mt-1 list-none p-0 text-[13px]">
                    {preview.skipped.map((l, i) => (
                      <li key={i}>
                        {l.requirement} {l.title} · {l.detail}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
              {preview.done.length > 0 && (
                <div>
                  <button className="btn btn-primary" disabled={run.isPending} onClick={() => run.mutate()}>
                    {t("security.bulk.confirm")}
                  </button>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
