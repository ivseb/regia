// Configurazione → Import (quasi vittoria «import unificati»): una sola
// pagina per portare dati dentro Regia. Si sceglie che cosa si importa (lavoro da Jira,
// YouTrack e CSV; applicazioni; costi; organizzazione; gruppi) e ognuno ha il suo modello CSV da
// scaricare. Le procedure sono quelle già esistenti, qui raccolte.
import { useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, financeApi, type ImportReport } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { ImportPage } from "./Import";
import { GroupImport } from "../admin/GroupImport";
import { OrgImport } from "../organization/OrgImport";
import { ImportTab as CostsImport } from "../finance/ImportCosts";
import { csvModel, downloadCsv, type CsvKind } from "../../configHub/csvModels";
import { IMPORT_KINDS, importKinds, openedImport } from "../../lib/importKinds";

export type ImportWhat = CsvKind;

export function ImportHub({ cosa, runId }: { cosa?: ImportWhat; runId?: string }) {
  const t = useT();
  const me = useMe();
  // Una esecuzione aperta resta nella procedura del lavoro, senza il selettore.
  if (runId) return <ImportPage runId={runId} />;
  const perms = me.data?.active_tenant?.permissions ?? [];
  const kinds = importKinds(perms);
  const current = openedImport(perms, cosa);
  if (!current) return <ImportDenied pending={!me.data} />;
  return (
    <>
      <PageHeader path={t("import.path")} title={t("import.title")} />
      <div className="flex flex-col gap-5 px-4 pb-12 md:px-7">
        <nav aria-label={t("configHub.import.what")} className="flex flex-wrap gap-2" data-testid="import-cosa">
          <span className="label self-center">{t("configHub.import.what")}</span>
          {kinds.map((k) => (
            <Link
              key={k}
              to="/settings/import"
              search={{ what: k === "work" ? undefined : k }}
              aria-current={current === k ? "page" : undefined}
              className={`btn no-underline ${current === k ? "border-accent bg-sel font-semibold" : ""}`}
            >
              {t(`configHub.import.kind.${k}`)}
            </Link>
          ))}
        </nav>
        <CsvTemplate kind={current} />
      </div>
      {current === "work" && <ImportPage embedded />}
      {current === "applications" && (
        <div className="px-4 pb-12 md:px-7">
          <ApplicationsImport />
        </div>
      )}
      {current === "costs" && (
        <div className="flex flex-col gap-6 px-4 pb-12 md:px-7">
          <CostsPanel />
        </div>
      )}
      {current === "organization" && (
        <div className="px-4 pb-12 md:px-7">
          <OrgImport />
        </div>
      )}
      {current === "groups" && (
        <div className="px-4 pb-12 md:px-7">
          <GroupImport />
        </div>
      )}
    </>
  );
}

/** Nessuna importazione permessa: che cosa si può importare qui, chi lo fa e a chi chiedere. */
function ImportDenied({ pending }: { pending: boolean }) {
  const t = useT();
  return (
    <>
      <PageHeader path={t("import.path")} title={t("import.title")} />
      <div className="flex max-w-3xl flex-col gap-3 px-4 pb-12 md:px-7" data-testid="import-denied">
        {pending ? (
          <Loading />
        ) : (
          <>
            <p className="m-0">{t("configHub.import.denied")}</p>
            <ul className="m-0 flex flex-col gap-1 pl-5">
              {IMPORT_KINDS.map((k) => (
                <li key={k}>
                  <strong>{t(`configHub.import.kind.${k}`)}</strong>: {t(`configHub.import.who.${k}`)}
                </li>
              ))}
            </ul>
            <p className="m-0">{t("configHub.import.ask")}</p>
          </>
        )}
      </div>
    </>
  );
}

/** Modello CSV da scaricare, con le colonne che l'import riconosce. */
function CsvTemplate({ kind }: { kind: ImportWhat }) {
  const t = useT();
  const m = csvModel(kind);
  return (
    <section
      className="flex max-w-3xl flex-col gap-2 border border-hair p-3"
      aria-label={t("configHub.import.modelTitle")}
      data-testid="modello-csv"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2 className="m-0 text-[15px] font-bold">{t("configHub.import.modelTitle")}</h2>
        <button type="button" className="btn btn-primary ml-auto" onClick={() => downloadCsv(kind)}>
          {t("configHub.import.download", { file: m.file })}
        </button>
      </div>
      <p className="m-0 text-[12.5px] text-muted">{t(`configHub.import.help.${kind}`)}</p>
      <p className="m-0 font-mono text-[12px] break-words">{m.header.join(";")}</p>
    </section>
  );
}

function CostsPanel() {
  const t = useT();
  const ov = useQuery({ queryKey: ["finance", "overview"], queryFn: financeApi.overview, retry: false });
  if (ov.isPending) return <Loading className="m-0 text-muted" />;
  if (!ov.data) return <ErrorNote error={ov.error} />;
  return (
    <>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        <Trans
          k="configHub.import.costsNote"
          slots={{
            link: (
              <Link to="/finance" search={{ tab: "costs" }}>
                {t("configHub.import.costsLink")}
              </Link>
            ),
          }}
        />
      </p>
      <CostsImport ov={ov.data} />
    </>
  );
}

/** Applicazioni da CSV: prova (senza scrivere), poi conferma. */
function ApplicationsImport() {
  const t = useT();
  const qc = useQueryClient();
  const file = useRef<HTMLInputElement>(null);
  const [csv, setCsv] = useState<string | null>(null);
  const [report, setReport] = useState<ImportReport | null>(null);
  const run = useMutation({
    mutationFn: ({ text, dry }: { text: string; dry: boolean }) => api.importApplications(text, dry),
    onSuccess: (r) => {
      setReport(r);
      if (!r.dry_run) {
        setCsv(null);
        qc.invalidateQueries({ queryKey: ["applications"] });
        qc.invalidateQueries({ queryKey: ["assets"] });
        qc.invalidateQueries({ queryKey: ["ea"] });
        qc.invalidateQueries({ queryKey: ["teams"] });
      }
    },
  });
  return (
    <section className="flex flex-col gap-3" aria-label={t("configHub.import.kind.applications")}>
      <SectionTitle>{t("configHub.import.apps.title")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("configHub.import.apps.help")}</p>
      <div className="flex flex-wrap items-center gap-2">
        <input
          ref={file}
          type="file"
          accept=".csv,text/csv"
          className="sr-only"
          aria-label={t("configHub.import.apps.file")}
          onChange={async (e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (!f) return;
            const text = await f.text();
            setCsv(text);
            setReport(null);
            run.mutate({ text, dry: true });
          }}
        />
        <button type="button" className="btn" onClick={() => file.current?.click()} disabled={run.isPending}>
          {t("configHub.import.apps.pick")}
        </button>
      </div>
      <ErrorNote error={run.error} />
      {report && (
        <div className="flex flex-col gap-2 border-l-2 border-accent pl-4" aria-live="polite">
          <p className="m-0">
            {report.dry_run
              ? t("configHub.import.apps.dryResult", { created: report.created, updated: report.updated })
              : t("configHub.import.apps.doneResult", { created: report.created, updated: report.updated })}
            {report.errors > 0 && (
              <span className="font-semibold text-danger">
                {" "}
                {t("configHub.import.apps.errors", { count: report.errors })}
              </span>
            )}
          </p>
          {report.rows
            .filter((r) => r.outcome === "error")
            .map((r) => (
              <p key={r.line} className="m-0 text-[12.5px] text-danger">
                {t("configHub.import.apps.line", { line: r.line })} {r.name && `(${r.name})`}: {r.message}
              </p>
            ))}
          {report.dry_run && csv && (
            <div className="flex gap-2">
              <button
                type="button"
                className="btn btn-primary"
                disabled={run.isPending || report.created + report.updated === 0}
                onClick={() => run.mutate({ text: csv, dry: false })}
              >
                {t("configHub.import.apps.confirm")}
              </button>
              <button
                type="button"
                className="btn"
                onClick={() => {
                  setCsv(null);
                  setReport(null);
                }}
              >
                {t("settings.common.annulla")}
              </button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
