import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { orgApi, type OrgImportReport } from "../../api";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Field } from "../budget/budget-ui";

// i18n-ok: intestazione del file CSV, non un testo dell'interfaccia
const CSV_HEADER = "nome;codice;padre;tipo;responsabile;referente";

/** Porta l'organigramma da un file: si guarda l'anteprima e poi si conferma. */
export function OrgImport() {
  const t = useT();
  const qc = useQueryClient();
  const [csv, setCsv] = useState("");
  const [report, setReport] = useState<OrgImportReport | null>(null);
  const file = useRef<HTMLInputElement>(null);
  const preview = useMutation({ mutationFn: () => orgApi.importPreview(csv), onSuccess: setReport });
  const confirm = useSingleSubmission({
    mutationFn: () => orgApi.importConfirm(csv, report!.sha256),
    onSuccess: (r) => {
      setReport(r);
      qc.invalidateQueries({ predicate: (q) => q.queryKey[0] === "org" || q.queryKey[0] === "areas" });
    },
  });
  const apply = report && !report.applied && report.errors === 0 && report.create + report.update > 0;
  return (
    <section className="flex flex-col gap-3" aria-label={t("budget.org.import.title")}>
      <p className="m-0 max-w-[70ch] text-[12.5px] text-muted">{t("budget.org.import.help")}</p>
      <Field label={t("budget.org.import.csv")}>
        <textarea
          className="field min-h-28 font-mono text-[12.5px]"
          spellCheck={false}
          value={csv}
          placeholder={CSV_HEADER}
          onChange={(e) => {
            setCsv(e.target.value);
            setReport(null);
          }}
        />
      </Field>
      <div className="flex flex-wrap items-center gap-2">
        <input
          ref={file}
          type="file"
          accept=".csv,text/csv,text/plain"
          className="sr-only"
          aria-label={t("budget.org.import.file")}
          onChange={async (e) => {
            const f = e.target.files?.[0];
            if (f) {
              setCsv(await f.text());
              setReport(null);
            }
            e.target.value = "";
          }}
        />
        <button type="button" className="btn" onClick={() => file.current?.click()}>
          {t("budget.org.import.pick")}
        </button>
        <button
          className="btn btn-primary"
          disabled={!csv.trim() || preview.isPending}
          onClick={() => preview.mutate()}
        >
          {t("budget.org.import.preview")}
        </button>
        {apply && (
          <button className="btn btn-primary" disabled={confirm.isPending} onClick={() => confirm.mutate()}>
            {t("budget.org.import.confirm")}
          </button>
        )}
      </div>
      <ErrorNote error={preview.error ?? confirm.error} />
      {report && (
        <div className="flex flex-col gap-2" aria-live="polite">
          <p className="m-0 flex flex-wrap gap-x-5 gap-y-1 text-[13px]">
            <span>{t("budget.org.import.create", { count: report.create })}</span>
            <span>{t("budget.org.import.update", { count: report.update })}</span>
            <span>{t("budget.org.import.unchanged", { count: report.unchanged })}</span>
            <span className={report.errors > 0 ? "font-semibold text-danger" : ""}>
              {t("budget.org.import.errors", { count: report.errors })}
            </span>
          </p>
          {report.applied && <p className="m-0 font-semibold text-ok">{t("budget.org.import.applied")}</p>}
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[12.5px] tabular">
              <thead>
                <tr className="label text-left">
                  <th scope="col" className="border-b-2 border-rule py-1 pr-2">
                    {t("budget.org.import.line")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule px-2 py-1">
                    {t("budget.org.import.action")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule px-2 py-1">
                    {t("budget.org.field.code")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule px-2 py-1">
                    {t("budget.org.field.name")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule px-2 py-1">
                    {t("budget.org.import.parent")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule py-1 pl-2">
                    {t("budget.org.import.note")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {report.rows.map((r) => (
                  <tr key={r.line} className="border-b border-hair">
                    <td className="py-1 pr-2 font-mono">{r.line}</td>
                    <td
                      className={`px-2 py-1 ${r.action === "error" ? "font-semibold text-danger" : r.action === "unchanged" ? "text-muted" : ""}`}
                    >
                      {t(`budget.org.import.act.${r.action}`)}
                    </td>
                    <td className="px-2 py-1 font-mono">{r.code}</td>
                    <td className="px-2 py-1">{r.name}</td>
                    <td className="px-2 py-1">{r.parent}</td>
                    <td className="py-1 pl-2 text-muted">{r.message}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </section>
  );
}
