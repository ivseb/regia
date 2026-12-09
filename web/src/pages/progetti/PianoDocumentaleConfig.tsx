// Configurazione → Progetti → Piano documentale: quali documenti servono a un progetto secondo i suoi dati. Ogni riga dice
// il documento, a quale condizione serve, entro quale fase, chi lo scrive, chi lo rivede e chi lo approva (facoltativo) e da
// quale modello di pagina nasce. Si esporta e si importa come pacchetto JSON. Scrive chi amministra l'organizzazione.
import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { kb } from "../../knowledgeApi";
import { Select } from "../../select";
import { PageHeader } from "../../shell";
import { EmptyState } from "../../emptyState";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { projectsApi } from "../../projectsApi";
import { pianodocApi, type PlanPackage, type PlanRow, type PlanSettings } from "../../pianodocApi";

const emptyRow = (): PlanRow => ({
  key: "", name: "", condition: "", phase: "", author_role: "", author_group: "", reviewer_role: "", approver_role: "", approver_group: "",
  template: "", source: "", archived: false,
});

function download(name: string, data: unknown) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function PianoDocumentaleConfigPage() {
  const t = useT();
  return (
    <>
      <PageHeader path={t("pianodoc.config.path")} title={t("pianodoc.config.title")} />
      <div className="flex max-w-5xl flex-col gap-6 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-2xl text-[13px] text-muted">{t("pianodoc.config.intro")}</p>
        <PlanForm />
      </div>
    </>
  );
}

function PlanForm() {
  const t = useT();
  const qc = useQueryClient();
  const cfg = useQuery({ queryKey: ["pianodoc", "config"], queryFn: pianodocApi.config });
  const roles = useQuery({ queryKey: ["project-settings"], queryFn: projectsApi.settings, staleTime: 60_000 });
  const spaces = useQuery({ queryKey: ["kb", "spaces"], queryFn: kb.spaces, staleTime: 30_000 });
  const tpls = useQuery({ queryKey: ["kb", "common-templates"], queryFn: kb.commonTemplates, retry: false, staleTime: 60_000 });
  const [pkg, setPkg] = useState<PlanPackage | null>(null);
  const [importError, setImportError] = useState("");
  const file = useRef<HTMLInputElement>(null);
  useEffect(() => setPkg(cfg.data ?? null), [cfg.data]);
  const save = useMutation({
    mutationFn: (p: PlanPackage) => pianodocApi.save({ rows: p.rows, settings: p.settings }),
    onSuccess: (x) => {
      qc.setQueryData(["pianodoc", "config"], x);
      setPkg(x);
    },
  });
  if (cfg.error) return <ErrorNote error={cfg.error} />;
  if (!pkg) return <Loading className="m-0 text-muted" />;
  const ro = !pkg.can_edit;
  const settings: PlanSettings = pkg.settings ?? { space_key: "", gate_mode: "block" };
  const roleList = roles.data?.available_roles ?? [];
  const setRow = (i: number, p: Partial<PlanRow>) => setPkg({ ...pkg, rows: pkg.rows.map((r, j) => (j === i ? { ...r, ...p } : r)) });
  const move = (i: number, d: -1 | 1) => {
    const rows = [...pkg.rows];
    [rows[i], rows[i + d]] = [rows[i + d], rows[i]];
    setPkg({ ...pkg, rows });
  };
  const roleSelect = (i: number, field: "author_role" | "reviewer_role" | "approver_role", label: string) => (
    <label className="flex min-w-44 flex-1 flex-col gap-1">
      <span className="label">{label}</span>
      <Select className="field" disabled={ro} value={pkg.rows[i][field]} onChange={(e) => setRow(i, { [field]: e.target.value } as Partial<PlanRow>)}>
        <option value="">{t("pianodoc.row.none")}</option>
        {roleList.map((r) => <option key={r.key} value={r.key}>{r.name}</option>)}
      </Select>
    </label>
  );
  const onFile = async (f: File | undefined) => {
    setImportError("");
    if (!f) return;
    try {
      const data = JSON.parse(await f.text()) as PlanPackage;
      if (!Array.isArray(data.rows)) throw new Error("rows");
      setPkg({ ...pkg, rows: data.rows.map((r) => ({ ...emptyRow(), ...r })), settings: data.settings ?? pkg.settings });
    } catch {
      setImportError(t("pianodoc.config.importError"));
    }
    if (file.current) file.current.value = "";
  };
  return (
    <section className="flex flex-col gap-6" aria-label={t("pianodoc.config.title")} data-testid="pianodoc-config">
      <div className="flex flex-wrap gap-6">
        <label className="flex flex-col gap-1">
          <span className="label">{t("pianodoc.settings.space")}</span>
          <Select className="field" disabled={ro} value={settings.space_key} onChange={(e) => setPkg({ ...pkg, settings: { ...settings, space_key: e.target.value } })}>
            <option value="">{t("pianodoc.settings.spaceFirst")}</option>
            {(spaces.data?.items ?? []).map((s) => <option key={s.key} value={s.key}>{s.name}</option>)}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("pianodoc.settings.gate")}</span>
          <Select className="field" disabled={ro} value={settings.gate_mode} onChange={(e) => setPkg({ ...pkg, settings: { ...settings, gate_mode: e.target.value as PlanSettings["gate_mode"] } })}>
            <option value="block">{t("pianodoc.settings.gateBlock")}</option>
            <option value="warn">{t("pianodoc.settings.gateWarn")}</option>
          </Select>
        </label>
      </div>
      <p className="m-0 max-w-2xl text-[12px] text-muted">{t("pianodoc.settings.gateHelp")}</p>

      <div className="flex flex-col gap-3">
        <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{pkg.rows.length}</span>}>{t("pianodoc.config.rows")}</SectionTitle>
        {pkg.rows.length === 0 && <EmptyState title={t("pianodoc.config.emptyTitle")} text={t("pianodoc.config.emptyText")} />}
        <datalist id="pianodoc-templates">
          {(tpls.data?.items ?? []).map((x) => <option key={x.key} value={x.key}>{x.name}</option>)}
        </datalist>
        <ul className="m-0 flex list-none flex-col gap-4 p-0">
          {pkg.rows.map((r, i) => (
            <li key={i} className="flex flex-col gap-3 border-l-2 border-hair pl-3" data-testid="pianodoc-row">
              <div className="flex flex-wrap items-end gap-3">
                <label className="flex min-w-56 flex-[2] flex-col gap-1">
                  <span className="label">{t("pianodoc.row.name")}</span>
                  <input className="field" disabled={ro} value={r.name} maxLength={200} onChange={(e) => setRow(i, { name: e.target.value })} />
                </label>
                <label className="flex min-w-40 flex-1 flex-col gap-1">
                  <span className="label">{t("pianodoc.row.key")}</span>
                  <input className="field font-mono" disabled={ro} value={r.key} maxLength={63} onChange={(e) => setRow(i, { key: e.target.value })} />
                </label>
                {!ro && (
                  <span className="flex gap-1">
                    <button type="button" className="btn btn-quiet touch-44" disabled={i === 0} aria-label={t("pianodoc.row.up", { name: r.name || r.key })} onClick={() => move(i, -1)}>↑</button>
                    <button type="button" className="btn btn-quiet touch-44" disabled={i === pkg.rows.length - 1} aria-label={t("pianodoc.row.down", { name: r.name || r.key })} onClick={() => move(i, 1)}>↓</button>
                    <button type="button" className="btn btn-quiet touch-44" aria-label={t("pianodoc.row.remove", { name: r.name || r.key })} onClick={() => setPkg({ ...pkg, rows: pkg.rows.filter((_, j) => j !== i) })}>×</button>
                  </span>
                )}
              </div>
              <label className="flex flex-col gap-1">
                <span className="label">{t("pianodoc.row.condition")}</span>
                <input className="field font-mono" disabled={ro} value={r.condition} maxLength={2000} placeholder={t("pianodoc.row.conditionExample")} onChange={(e) => setRow(i, { condition: e.target.value })} />
                <span className="text-[12px] text-muted">{t("pianodoc.row.conditionHelp")}</span>
              </label>
              <div className="flex flex-wrap gap-3">
                <label className="flex min-w-44 flex-1 flex-col gap-1">
                  <span className="label">{t("pianodoc.row.phase")}</span>
                  <input className="field" disabled={ro} value={r.phase} maxLength={200} onChange={(e) => setRow(i, { phase: e.target.value })} />
                </label>
                <label className="flex min-w-44 flex-1 flex-col gap-1">
                  <span className="label">{t("pianodoc.row.template")}</span>
                  <input className="field font-mono" list="pianodoc-templates" disabled={ro} value={r.template} onChange={(e) => setRow(i, { template: e.target.value })} />
                </label>
                <label className="flex min-w-44 flex-[2] flex-col gap-1">
                  <span className="label">{t("pianodoc.row.source")}</span>
                  <input className="field" disabled={ro} value={r.source} maxLength={500} onChange={(e) => setRow(i, { source: e.target.value })} />
                </label>
              </div>
              <div className="flex flex-wrap gap-3">
                {roleSelect(i, "author_role", t("pianodoc.row.authorRole"))}
                <label className="flex min-w-44 flex-1 flex-col gap-1">
                  <span className="label">{t("pianodoc.row.authorGroup")}</span>
                  <input className="field" disabled={ro} value={r.author_group} onChange={(e) => setRow(i, { author_group: e.target.value })} />
                </label>
                {roleSelect(i, "reviewer_role", t("pianodoc.row.reviewerRole"))}
                {roleSelect(i, "approver_role", t("pianodoc.row.approverRole"))}
                <label className="flex min-w-44 flex-1 flex-col gap-1">
                  <span className="label">{t("pianodoc.row.approverGroup")}</span>
                  <input className="field" disabled={ro} value={r.approver_group} onChange={(e) => setRow(i, { approver_group: e.target.value })} />
                </label>
              </div>
              <p className="m-0 text-[12px] text-muted">{t("pianodoc.row.approverHelp")}</p>
              <label className="flex items-center gap-1.5">
                <input type="checkbox" className="size-5 accent-[var(--accent)]" disabled={ro} checked={r.archived} onChange={(e) => setRow(i, { archived: e.target.checked })} />
                {t("pianodoc.row.archived")}
              </label>
            </li>
          ))}
        </ul>
        {!ro && (
          <div>
            <button type="button" className="btn touch-44" onClick={() => setPkg({ ...pkg, rows: [...pkg.rows, emptyRow()] })}>{t("pianodoc.config.add")}</button>
          </div>
        )}
      </div>

      <ErrorNote error={save.error} />
      {importError && <p className="m-0 text-[12.5px] text-danger" role="alert">{importError}</p>}
      <div className="flex flex-wrap items-center gap-2">
        {!ro && <button className="btn btn-primary touch-44" disabled={save.isPending} onClick={() => save.mutate(pkg)}>{t("pianodoc.config.save")}</button>}
        <button type="button" className="btn touch-44" onClick={() => download("piano-documentale.json", { format: "regia.document-plan/v1", rows: pkg.rows, settings })}>{t("pianodoc.config.export")}</button>
        {!ro && (
          <>
            <button type="button" className="btn touch-44" onClick={() => file.current?.click()}>{t("pianodoc.config.import")}</button>
            <input ref={file} type="file" accept="application/json,.json" className="hidden" aria-label={t("pianodoc.config.import")} onChange={(e) => void onFile(e.target.files?.[0])} />
          </>
        )}
        {save.isSuccess && <span className="text-[12px] text-muted" role="status">{t("pianodoc.config.saved")}</span>}
      </div>
      {ro && <p className="m-0 text-[12px] text-muted">{t("pianodoc.config.readOnly")}</p>}
    </section>
  );
}
