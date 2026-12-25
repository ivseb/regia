// I gruppi da un file: scelto il file si vede subito che cosa succederebbe, poi si conferma. I gruppi che ci sono già si
// riconoscono dal nome e non perdono niente.
import { useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type GroupImportReport, type GroupImportRow } from "../../api/adminApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { errorText } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { invalidateAll } from "./panel";

export function GroupImport() {
  const t = useT();
  const qc = useQueryClient();
  const file = useRef<HTMLInputElement>(null);
  const [csv, setCsv] = useState("");
  const [report, setReport] = useState<GroupImportReport | null>(null);
  const preview = useMutation({ mutationFn: adminApi.groupImportPreview, onSuccess: setReport });
  const confirm = useSingleSubmission({
    mutationFn: () => adminApi.groupImportConfirm(csv, report!.sha256),
    onSuccess: (r) => {
      setReport(r);
      invalidateAll(qc);
    },
  });
  const pick = async (f: File) => {
    const text = await f.text();
    setCsv(text);
    setReport(null);
    confirm.reset();
    preview.mutate(text);
  };
  const ready = report && !report.applied && report.errors === 0 && report.create + report.update > 0;
  return (
    <section className="flex flex-col gap-3" aria-label={t("configHub.import.kind.groups")}>
      <p className="m-0 max-w-[70ch] text-[12.5px] text-muted">{t("groups.import.help")}</p>
      <div className="flex flex-wrap items-center gap-2">
        <input
          ref={file}
          type="file"
          accept=".csv,text/csv,text/plain"
          className="sr-only"
          aria-label={t("groups.import.file")}
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) void pick(f);
          }}
        />
        <button
          type="button"
          className={ready ? "btn" : "btn btn-primary"}
          disabled={preview.isPending}
          onClick={() => file.current?.click()}
        >
          {t("groups.import.pick")}
        </button>
        {ready && (
          <button className="btn btn-primary" disabled={confirm.isPending} onClick={() => confirm.mutate()}>
            {t("groups.import.confirm", { count: report.create + report.update })}
          </button>
        )}
      </div>
      <ErrorNote error={preview.error ?? confirm.error} />
      {report && <Report report={report} />}
    </section>
  );
}

function Report({ report }: { report: GroupImportReport }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-2" aria-live="polite">
      {report.applied ? (
        <p className="m-0 font-semibold text-ok">
          {t("groups.import.applied")}{" "}
          <Link to="/settings/people" search={{ tab: "groups" }} className="text-accent underline">
            {t("groups.import.open")}
          </Link>
        </p>
      ) : (
        <p className="m-0">
          {t(
            report.errors > 0
              ? "groups.import.fix"
              : report.create + report.update > 0
                ? "groups.import.previewOnly"
                : "groups.import.nothing",
          )}
        </p>
      )}
      <p className="m-0 flex flex-wrap gap-x-5 gap-y-1 text-[13px]">
        {report.create > 0 && <span>{t("groups.import.create", { count: report.create })}</span>}
        {report.update > 0 && <span>{t("groups.import.update", { count: report.update })}</span>}
        {report.unchanged > 0 && <span>{t("groups.import.unchanged", { count: report.unchanged })}</span>}
        {report.errors > 0 && (
          <span className="font-semibold text-danger">{t("groups.import.errors", { count: report.errors })}</span>
        )}
      </p>
      <ul className="m-0 flex list-none flex-col p-0">
        {report.rows.map((r) => (
          <Row key={r.line} row={r} />
        ))}
      </ul>
    </div>
  );
}

const TONE: Record<GroupImportRow["action"], string> = {
  create: "text-ok",
  update: "text-accent",
  unchanged: "text-muted",
  error: "font-semibold text-danger",
};

function Row({ row }: { row: GroupImportRow }) {
  const t = useT();
  const what = [
    row.roles.length > 0 && t("groups.import.roles", { count: row.roles.length, names: row.roles.join(", ") }),
    row.corporate && t("groups.list.fromCorporate", { names: row.corporate }),
    row.unit && t("groups.list.fromUnit", { unit: row.unit }),
  ].filter(Boolean);
  return (
    <li className="flex flex-wrap gap-x-3 gap-y-0.5 border-b border-hair py-2">
      <span className="w-14 text-[12.5px] text-muted tabular">{t("groups.import.line", { line: row.line })}</span>
      <span className="min-w-0 flex-1">
        <span className="font-medium">{row.group}</span>{" "}
        <span className={`text-[12.5px] ${TONE[row.action]}`}>{t(`groups.import.act.${row.action}`)}</span>
        {row.error && (
          <span className="block text-[12.5px]">
            {errorText(row.error.code, row.error.message, row.error.params ?? undefined)}
          </span>
        )}
        {what.length > 0 && <span className="block text-[12.5px] text-muted">{what.join(" · ")}</span>}
        {row.leaving > 0 && (
          <span className="block text-[12.5px] text-flag">{t("groups.import.leaving", { count: row.leaving })}</span>
        )}
      </span>
    </li>
  );
}
