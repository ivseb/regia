// Le due strade per riempire il catalogo: un'applicazione a mano o un file.
import { EntitySelect, Select } from "../../components/select";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type ImportReport } from "../../api";
import { CRITICALITY, ErrorNote, useSingleSubmission } from "../../components/ui";
import { useCriticalityLabels } from "../../lib/criticality";
import { DataKindsPicker, dataText } from "./ApplicationData";
import { useTypeNames } from "../../api/typesApi";
import { tr } from "../../i18n/core";
import { useRegulations } from "../../lib/regulations";
import { Trans } from "../../i18n/Trans";
import { CreateAssistant } from "../ai/CreateAssistant";

/** `open`: chi arriva da «Nuova applicazione» in un'altra pagina trova il modulo già aperto. */
export function NewApplication({ open: start = false }: { open?: boolean }) {
  useCriticalityLabels();
  const norme = useRegulations();
  const tn = useTypeNames();
  const qc = useQueryClient();
  const [open, setOpen] = useState(start);
  const [f, setF] = useState({
    name: "",
    code: "",
    criticality: "",
    team_id: "",
    critical: false,
    data: "",
    origin: "internal",
  });
  const unit = useOwnerUnit();
  const create = useSingleSubmission({
    mutationFn: () =>
      api.createApplication({
        name: f.name,
        code: f.code || undefined,
        criticality: f.criticality || undefined,
        team_id: f.team_id || undefined,
        supports_critical_function: f.critical,
        data_classification: f.data || undefined,
        origin: f.origin,
        unit_id: unit.unitId,
      } as never),
    onSuccess: () => {
      setF({ name: "", code: "", criticality: "", team_id: "", critical: false, data: "", origin: "internal" });
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["applications"] });
      qc.invalidateQueries({ queryKey: ["ea"] });
    },
  });
  if (!open)
    return (
      <button className="btn btn-primary self-start" onClick={() => setOpen(true)}>
        {tn.create("application", tr("governance.requirements.applicazione"))}
      </button>
    );
  return (
    <form
      className="flex flex-wrap items-end gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">{tr("governance.compliance.nome")}</span>
        <input className="field" required value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
      </label>
      <label className="flex w-32 flex-col gap-1">
        <span className="label">{tr("governance.architecture.codice")}</span>
        <input className="field font-mono" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} />
      </label>
      <label className="flex w-40 flex-col gap-1">
        <span className="label">{tr("governance.architecture.team_owner")}</span>
        <EntitySelect
          kind="team"
          noneLabel="—"
          className="field"
          value={f.team_id}
          onChange={(v) => setF({ ...f, team_id: v })}
        />
      </label>
      <label className="flex w-44 flex-col gap-1">
        <span className="label">{tr("application.origin")}</span>
        <Select className="field" value={f.origin} onChange={(e) => setF({ ...f, origin: e.target.value })}>
          <option value="internal">{tr("application.origin.internal")}</option>
          <option value="third_party">{tr("application.origin.third_party")}</option>
        </Select>
      </label>
      <label className="flex w-32 flex-col gap-1">
        <span className="label">{tr("governance.riskdetail.criticita")}</span>
        <Select className="field" value={f.criticality} onChange={(e) => setF({ ...f, criticality: e.target.value })}>
          <option value="">—</option>
          {Object.entries(CRITICALITY).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </label>
      <OwnerUnitField unit={unit} className="basis-full max-w-[640px]" />
      {/* Tipi di dati come scelta guidata. */}
      <div className="basis-full">
        <DataKindsPicker value={f.data} onChange={(v) => setF({ ...f, data: v })} compact />
      </div>
      <label className="flex items-center gap-2 pb-2">
        <input type="checkbox" checked={f.critical} onChange={(e) => setF({ ...f, critical: e.target.checked })} />
        <span>
          {norme.dora ? tr("governance.architecture.critical_function_dora") : tr("shell.tweaks.criticalFunction")}
        </span>
      </label>
      <button className="btn btn-primary" disabled={create.isPending}>
        {tr("governance.architecture.crea")}
      </button>
      <button type="button" className="btn" onClick={() => setOpen(false)}>
        {tr("governance.compliance.annulla")}
      </button>
      <div className="basis-full">
        <ErrorNote error={create.error} />
      </div>
      {/* Con l'AI accesa: applicazioni simili che potrebbero essere la stessa. */}
      <div className="flex min-w-0 basis-full flex-col">
        <CreateAssistant
          type="application"
          title={f.name}
          description={f.data && dataText({ data_classification: f.data })}
        />
      </div>
    </form>
  );
}

export function ImportCSV() {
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
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-3">
        <input
          ref={file}
          type="file"
          accept=".csv,text/csv"
          className="hidden"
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
        <button className="btn" onClick={() => file.current?.click()} disabled={run.isPending}>
          {tr("governance.architecture.import_from_csv")}
        </button>
        <details className="text-[12.5px] text-muted">
          <summary className="cursor-pointer py-2">{tr("ux.csv")}</summary>
          <Trans
            k="governance.architecture.columns_test_asset"
            slots={{
              cols: (
                /* i18n-ok: nomi delle colonne del file */ <code className="font-mono">
                  codice; nome; criticita; funzione_critica; classificazione_dati; team; asset
                </code>
              ),
            }}
          />
        </details>
      </div>
      {report && (
        <div className="flex flex-col gap-2 border-l-2 border-accent pl-4">
          <p className="m-0">
            {report.dry_run ? tr("governance.architecture.prova") : tr("governance.architecture.imported")}
            <Trans
              k="governance.architecture.new_updated"
              slots={{
                created: <span className="font-semibold">{report.created}</span>,
                updated: <span className="font-semibold">{report.updated}</span>,
              }}
            />
            {report.errors > 0 && (
              <>
                ,{" "}
                <span className="font-semibold text-danger">
                  {tr("governance.architecture.rows_with_errors", { count: report.errors })}
                </span>
              </>
            )}
            {report.teams_created.length > 0 &&
              tr("governance.architecture.new_teams", { p: report.teams_created.join(", ") })}
            {report.assets_created.length > 0 &&
              tr("governance.architecture.new_assets", { p: report.assets_created.join(", ") })}
            .
          </p>
          {report.rows
            .filter((r) => r.outcome === "error")
            .map((r) => (
              <p key={r.line} className="m-0 text-[12.5px] text-danger">
                {tr("governance.architecture.riga", { line: r.line })} {r.name && `(${r.name})`}: {r.message}
              </p>
            ))}
          {report.dry_run && csv && (
            <div className="flex gap-2">
              <button
                className="btn btn-primary"
                disabled={run.isPending || report.created + report.updated === 0}
                onClick={() => run.mutate({ text: csv, dry: false })}
              >
                {tr("governance.architecture.confirm_import")}
              </button>
              <button
                className="btn"
                onClick={() => {
                  setCsv(null);
                  setReport(null);
                }}
              >
                {tr("governance.compliance.annulla")}
              </button>
            </div>
          )}
        </div>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}
