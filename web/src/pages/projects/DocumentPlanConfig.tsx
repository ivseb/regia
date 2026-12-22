// Configurazione → Progetti → Piano documentale: quali documenti servono a un progetto secondo i suoi dati. Una tabella con
// una riga per documento (nome, fase, autore, approvatore, quando serve) che si apre per cambiarlo; la condizione si
// sceglie da tendine. Prima di salvare si vede cosa cambia e quanti documenti già esistenti restano come sono, e le
// versioni precedenti si ripristinano. Si esporta e si importa come pacchetto JSON. Scrive chi amministra l'organizzazione.
import { Fragment, useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { kb } from "../../api/knowledgeApi";
import { Select } from "../../components/select";
import { PageHeader } from "../../shell";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { projectsApi } from "../../api/projectsApi";
import { accessApi } from "../../api/accessApi";
import {
  plandocApi,
  type PlanChange,
  type PlanPackage,
  type PlanRow,
  type PlanSettings,
  type PlanVersion,
} from "../../api/docplanApi";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { factValueNames, humanFact } from "../processEditor/model";
import { phrase } from "../../configHub/groups";
import { useTypeFacts } from "../../api/configHubApi";
import { fmtDateTime } from "../../i18n/format";
import { useDebounced } from "../../lib/useDebounced";

const emptyRow = (): PlanRow => ({
  key: "",
  name: "",
  condition: "",
  phase: "",
  author_role: "",
  author_group: "",
  reviewer_role: "",
  approver_role: "",
  approver_group: "",
  template: "",
  source: "",
  archived: false,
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
      <PageHeader path={t("docplan.config.path")} title={t("docplan.config.title")} aiuto={t("docplan.config.intro")} />
      <div className="flex max-w-5xl flex-col gap-6 px-4 pb-12 md:px-7">
        <PlanForm />
      </div>
    </>
  );
}

/** «Piano di collaudo» → piano_di_collaudo: la chiave tecnica di una riga nuova nasce dal nome, senza chiederla. */
function slug(name: string, taken: Set<string>): string {
  const base =
    name
      .normalize("NFD")
      .replace(/[̀-ͯ]/g, "")
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "_")
      .replace(/^_+|_+$/g, "")
      .replace(/^[0-9]+/, "")
      .slice(0, 55) || "documento";
  let k = base;
  for (let n = 2; taken.has(k); n++) k = `${base}_${n}`;
  taken.add(k);
  return k;
}

const norm = (p: PlanPackage) =>
  JSON.stringify({ rows: p.rows, settings: p.settings ?? { space_key: "", gate_mode: "block" } });

function PlanForm() {
  const t = useT();
  const qc = useQueryClient();
  const cfg = useQuery({ queryKey: ["docplan", "config"], queryFn: plandocApi.config });
  const roles = useQuery({ queryKey: ["project-settings"], queryFn: projectsApi.settings, staleTime: 60_000 });
  const spaces = useQuery({ queryKey: ["kb", "spaces"], queryFn: kb.spaces, staleTime: 30_000 });
  // il gruppo si sceglie da una tendina (prima era testo libero, senza suggerimenti).
  const groups = useQuery({ queryKey: ["groups", "names"], queryFn: accessApi.groups, staleTime: 60_000 });
  const tpls = useQuery({
    queryKey: ["kb", "common-templates"],
    queryFn: kb.commonTemplates,
    retry: false,
    staleTime: 60_000,
  });
  const facts = useTypeFacts("project");
  const [pkg, setPkg] = useState<PlanPackage | null>(null);
  const [importError, setImportError] = useState("");
  // Quale riga è aperta (per posizione) e il filtro di ricerca.
  const [open, setOpen] = useState<number | null>(null);
  const [q, setQ] = useState("");
  const [scope, setScope] = useState("all");
  // «Torna a questa»: la versione da cui è partita la modifica in corso.
  const [restoredFrom, setRestoredFrom] = useState<number | null>(null);
  const [done, setDone] = useState<{ version: number; existing: number } | null>(null);
  const file = useRef<HTMLInputElement>(null);
  useEffect(() => setPkg(cfg.data ?? null), [cfg.data]);
  const dirty = !!pkg && !!cfg.data && norm(pkg) !== norm(cfg.data);
  const ro = !!pkg && !pkg.can_edit;
  const sig = useDebounced(pkg ? norm(pkg) : "", 350);
  const preview = useQuery({
    queryKey: ["docplan", "preview", sig],
    queryFn: () => plandocApi.preview({ rows: pkg!.rows, settings: pkg!.settings }),
    enabled: dirty && !ro && !!pkg,
    retry: false,
  });
  const save = useMutation({
    mutationFn: (p: PlanPackage) => {
      // Le righe nuove prendono la chiave dal nome.
      const taken = new Set(p.rows.map((r) => r.key).filter(Boolean));
      const rows = p.rows.map((r) => (r.key ? r : { ...r, key: slug(r.name, taken) }));
      return plandocApi.save({ rows, settings: p.settings, ...(restoredFrom ? { restored_from: restoredFrom } : {}) });
    },
    onSuccess: (x) => {
      setDone({ version: x.version ?? 0, existing: preview.data?.existing ?? 0 });
      qc.setQueryData(["docplan", "config"], x);
      void qc.invalidateQueries({ queryKey: ["docplan", "history"] });
      setPkg(x);
      setOpen(null);
      setRestoredFrom(null);
    },
  });
  if (cfg.error) return <ErrorNote error={cfg.error} />;
  if (!pkg) return <Loading className="m-0 text-muted" />;
  const settings: PlanSettings = pkg.settings ?? { space_key: "", gate_mode: "block" };
  // Un nome per ruolo: due ruoli con lo stesso nome (es. «Compliance») si distinguono con la chiave.
  const roleList = (roles.data?.available_roles ?? []).map((r, _i, all) =>
    all.filter((x) => x.name === r.name).length > 1 ? { ...r, name: `${r.name} (${r.key})` } : r,
  );
  // Un ruolo può avere ripieghi («project_pmo,project_manager»: vale il primo che ha un titolare): si legge in fila.
  const roleName = (k: string) =>
    k
      .split(",")
      .map((x) => roleList.find((r) => r.key === x.trim())?.name ?? x.trim())
      .join(" → ");
  const groupNames = (groups.data?.items ?? []).map((g) => g.name).sort((a, b) => a.localeCompare(b));
  const factNames = Object.fromEntries(facts.facts.map((f) => [f.key, f.name || humanFact(f.key)]));
  const valueNames = factValueNames(facts.facts);
  const groupSelect = (i: number, field: "author_group" | "approver_group", label: string) => {
    const v = pkg.rows[i][field];
    return (
      <label className="flex min-w-44 flex-1 flex-col gap-1">
        <span className="label">{label}</span>
        <Select
          className="field"
          disabled={ro}
          value={v}
          onChange={(e) => setRow(i, { [field]: e.target.value } as Partial<PlanRow>)}
        >
          <option value="">{t("docplan.row.none")}</option>
          {groupNames.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
          {v && !groupNames.includes(v) && <option value={v}>{t("docplan.row.groupMissing", { name: v })}</option>}
        </Select>
      </label>
    );
  };
  // «Firmano: …»: ruolo e gruppo si sommano, e va scritto.
  const who = (role: string, group: string) =>
    [role && roleName(role), group && t("docplan.row.groupOf", { name: group })]
      .filter(Boolean)
      .join(t("docplan.row.and"));
  const setRow = (i: number, p: Partial<PlanRow>) => {
    // Non perdere l'editor se l'archiviazione o la condizione cambiano il gruppo.
    if (p.archived !== undefined || p.condition !== undefined) setScope("all");
    setPkg({ ...pkg, rows: pkg.rows.map((r, j) => (j === i ? { ...r, ...p } : r)) });
  };
  const move = (i: number, d: -1 | 1) => {
    const rows = [...pkg.rows];
    [rows[i], rows[i + d]] = [rows[i + d], rows[i]];
    setPkg({ ...pkg, rows });
    setOpen(open === i ? i + d : open === i + d ? i : open);
  };
  const roleSelect = (i: number, field: "author_role" | "reviewer_role" | "approver_role", label: string) => (
    <label className="flex min-w-44 flex-1 flex-col gap-1">
      <span className="label">{label}</span>
      <Select
        className="field"
        disabled={ro}
        value={pkg.rows[i][field]}
        onChange={(e) => setRow(i, { [field]: e.target.value } as Partial<PlanRow>)}
      >
        <option value="">{t("docplan.row.none")}</option>
        {pkg.rows[i][field].includes(",") && <option value={pkg.rows[i][field]}>{roleName(pkg.rows[i][field])}</option>}
        {roleList.map((r) => (
          <option key={r.key} value={r.key}>
            {r.name}
          </option>
        ))}
      </Select>
    </label>
  );
  const onFile = async (f: File | undefined) => {
    setImportError("");
    if (!f) return;
    try {
      const data = JSON.parse(await f.text()) as PlanPackage;
      if (!Array.isArray(data.rows)) throw new Error("rows");
      setPkg({
        ...pkg,
        rows: data.rows.map((r) => ({ ...emptyRow(), ...r })),
        settings: data.settings ?? pkg.settings,
      });
    } catch {
      setImportError(t("docplan.config.importError"));
    }
    if (file.current) file.current.value = "";
  };
  const when = (c: string) => (c.trim() ? phrase(c, factNames, valueNames) : t("docplan.row.always"));
  const needle = q.trim().toLowerCase();
  const group = (r: PlanRow) => (r.archived ? "archived" : r.condition.trim() ? "conditional" : "always");
  const scopes = ["all", "always", "conditional", "archived"] as const;
  const visible = pkg.rows
    .map((r, i) => ({ r, i }))
    .filter(({ r }) => scope === "all" || group(r) === scope)
    .filter(
      ({ r }) =>
        !needle ||
        [
          r.name,
          r.key,
          r.phase,
          who(r.author_role, r.author_group),
          who(r.approver_role, r.approver_group),
          when(r.condition),
        ].some((x) => x.toLowerCase().includes(needle)),
    );
  const filtered = needle !== "" || scope !== "all";
  const lines = !dirty ? [] : changeLines(preview.data?.changes ?? [], t);
  return (
    <section className="flex flex-col gap-6" aria-label={t("docplan.config.title")} data-testid="docplan-config">
      <div className="flex flex-wrap gap-6">
        <label className="flex flex-col gap-1">
          <span className="label">{t("docplan.settings.space")}</span>
          <Select
            className="field"
            disabled={ro}
            value={settings.space_key}
            onChange={(e) => setPkg({ ...pkg, settings: { ...settings, space_key: e.target.value } })}
          >
            <option value="">{t("docplan.settings.spaceFirst")}</option>
            {(spaces.data?.items ?? []).map((s) => (
              <option key={s.key} value={s.key}>
                {s.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("docplan.settings.gate")}</span>
          <Select
            className="field"
            disabled={ro}
            value={settings.gate_mode}
            onChange={(e) =>
              setPkg({ ...pkg, settings: { ...settings, gate_mode: e.target.value as PlanSettings["gate_mode"] } })
            }
          >
            <option value="block">{t("docplan.settings.gateBlock")}</option>
            <option value="warn">{t("docplan.settings.gateWarn")}</option>
          </Select>
        </label>
      </div>
      <p className="m-0 max-w-2xl text-[12px] text-muted">{t("docplan.settings.gateHelp")}</p>

      <div className="flex flex-col gap-3">
        <SectionTitle
          aside={
            <span className="font-mono text-[11.5px] text-muted tabular">
              {filtered ? `${visible.length}/${pkg.rows.length}` : pkg.rows.length}
            </span>
          }
        >
          {t("docplan.config.rows")}
        </SectionTitle>
        {pkg.rows.length === 0 && (
          <EmptyState title={t("docplan.config.emptyTitle")} text={t("docplan.config.emptyText")} />
        )}
        <datalist id="docplan-templates">
          {(tpls.data?.items ?? []).map((x) => (
            <option key={x.key} value={x.key}>
              {x.name}
            </option>
          ))}
        </datalist>
        {pkg.rows.length > 0 && (
          <div className="flex flex-wrap gap-2" role="group" aria-label={t("docplan.config.scope")}>
            {scopes.map((s) => (
              <button
                key={s}
                type="button"
                className={scope === s ? "btn btn-primary" : "btn"}
                aria-pressed={scope === s}
                onClick={() => setScope(s)}
              >
                {t(`docplan.config.group.${s}`)} ·{" "}
                {s === "all" ? pkg.rows.length : pkg.rows.filter((r) => group(r) === s).length}
              </button>
            ))}
          </div>
        )}
        {(pkg.rows.length > 6 || q) && (
          <label className="flex max-w-sm flex-col gap-1">
            <span className="label">{t("docplan.config.search")}</span>
            <input
              type="search"
              className="field"
              value={q}
              placeholder={t("docplan.config.searchHint")}
              onChange={(e) => setQ(e.target.value)}
            />
          </label>
        )}
        {pkg.rows.length > 0 && (
          <table className="block w-full border-collapse text-[13px] xl:table" data-testid="docplan-table">
            <thead className="hidden xl:table-header-group">
              <tr>
                <th scope="col" className="label border-b border-rule py-1.5 pr-3 text-left">
                  {t("docplan.col.name")}
                </th>
                <th scope="col" className="label border-b border-rule py-1.5 pr-3 text-left">
                  {t("docplan.col.phase")}
                </th>
                <th scope="col" className="label border-b border-rule py-1.5 pr-3 text-left">
                  {t("docplan.col.author")}
                </th>
                <th scope="col" className="label border-b border-rule py-1.5 pr-3 text-left">
                  {t("docplan.col.approver")}
                </th>
                <th scope="col" className="label border-b border-rule py-1.5 pr-3 text-left">
                  {t("docplan.col.when")}
                </th>
                <th scope="col" className="label border-b border-rule py-1.5 text-left">
                  <span className="sr-only">{t("docplan.col.actions")}</span>
                </th>
              </tr>
            </thead>
            <tbody className="block xl:table-row-group">
              {visible.map(({ r, i }) => {
                const nm = r.name || t("docplan.row.nuovo");
                const isOpen = open === i;
                return (
                  <Fragment key={i}>
                    {/* a schermo stretto la riga chiusa sono tre righe (nome e fase, chi scrive, chi firma) e un solo
                        pulsante; condizione e spostamenti si vedono aprendo la riga. */}
                    <tr
                      className={`grid grid-cols-[minmax(0,1fr)_auto] gap-x-2 border-b border-hair py-1.5 xl:table-row ${r.archived ? "text-muted" : ""}`}
                      data-testid="docplan-row"
                      data-open={isOpen}
                    >
                      <th
                        scope="row"
                        className="col-start-1 block text-left align-top font-semibold xl:table-cell xl:py-2 xl:pr-3"
                      >
                        {nm}
                        {r.phase && (
                          <span className="ml-2 text-[12px] font-normal text-muted xl:hidden">· {r.phase}</span>
                        )}
                        {r.archived && (
                          <span className="ml-2 text-[12px] font-normal text-muted">
                            {t("docplan.row.archivedTag")}
                          </span>
                        )}
                      </th>
                      <td className="hidden align-top xl:table-cell xl:py-2 xl:pr-3">
                        {r.phase || <span className="text-muted">—</span>}
                      </td>
                      <td className="col-start-1 block align-top text-[12.5px] xl:table-cell xl:py-2 xl:pr-3 xl:text-[13px]">
                        <span className="text-muted xl:hidden">{t("docplan.row.scrive")} </span>
                        {who(r.author_role, r.author_group) || <span className="text-muted">—</span>}
                      </td>
                      <td
                        className="col-start-1 block align-top text-[12.5px] xl:table-cell xl:py-2 xl:pr-3 xl:text-[13px]"
                        data-testid="docplan-signers"
                      >
                        <span className="text-muted xl:hidden">{t("docplan.row.firma")} </span>
                        {who(r.approver_role, r.approver_group) || (
                          <span className="text-muted">{t("docplan.row.noApprover")}</span>
                        )}
                      </td>
                      <td className="hidden min-w-0 align-top xl:table-cell xl:py-2 xl:pr-3">{when(r.condition)}</td>
                      <td className="col-start-2 row-span-3 row-start-1 block self-start align-top xl:table-cell xl:py-1.5">
                        <span className="flex flex-nowrap items-center gap-1">
                          <button
                            type="button"
                            className="btn touch-44"
                            aria-expanded={isOpen}
                            onClick={() => setOpen(isOpen ? null : i)}
                          >
                            {isOpen ? t("docplan.row.close") : ro ? t("docplan.row.view") : t("docplan.row.edit")}
                            <span className="sr-only"> {nm}</span>
                          </button>
                          {!ro && (
                            <span className={`${isOpen ? "flex" : "hidden xl:flex"} items-center gap-1`}>
                              <button
                                type="button"
                                className="btn btn-quiet touch-44"
                                disabled={filtered || i === 0}
                                aria-label={t("docplan.row.up", { name: nm })}
                                onClick={() => move(i, -1)}
                              >
                                ↑
                              </button>
                              <button
                                type="button"
                                className="btn btn-quiet touch-44"
                                disabled={filtered || i === pkg.rows.length - 1}
                                aria-label={t("docplan.row.down", { name: nm })}
                                onClick={() => move(i, 1)}
                              >
                                ↓
                              </button>
                              <button
                                type="button"
                                className="btn btn-quiet touch-44"
                                aria-label={t("docplan.row.remove", { name: nm })}
                                onClick={() => {
                                  setPkg({ ...pkg, rows: pkg.rows.filter((_, j) => j !== i) });
                                  setOpen(null);
                                }}
                              >
                                ×
                              </button>
                            </span>
                          )}
                        </span>
                      </td>
                    </tr>
                    {isOpen && (
                      <tr className="block border-b border-hair xl:table-row" data-testid="docplan-editor">
                        <td colSpan={6} className="block pb-4 xl:table-cell">
                          <div className="flex flex-col gap-3 border-l-2 border-accent pl-3 pt-2">
                            <div className="flex flex-wrap gap-3">
                              <label className="flex min-w-56 flex-[2] flex-col gap-1">
                                <span className="label">{t("docplan.row.name")}</span>
                                <input
                                  className="field"
                                  disabled={ro}
                                  value={r.name}
                                  maxLength={200}
                                  onChange={(e) => setRow(i, { name: e.target.value })}
                                />
                              </label>
                              <label className="flex min-w-44 flex-1 flex-col gap-1">
                                <span className="label">{t("docplan.row.phase")}</span>
                                <input
                                  className="field"
                                  disabled={ro}
                                  value={r.phase}
                                  maxLength={200}
                                  onChange={(e) => setRow(i, { phase: e.target.value })}
                                />
                              </label>
                            </div>
                            <div className="flex flex-wrap gap-3">
                              {roleSelect(i, "author_role", t("docplan.row.authorRole"))}
                              {groupSelect(i, "author_group", t("docplan.row.authorGroup"))}
                              {roleSelect(i, "reviewer_role", t("docplan.row.reviewerRole"))}
                              {roleSelect(i, "approver_role", t("docplan.row.approverRole"))}
                              {groupSelect(i, "approver_group", t("docplan.row.approverGroup"))}
                            </div>
                            <p className="m-0 text-[12.5px]">
                              {who(r.approver_role, r.approver_group)
                                ? t("docplan.row.signers", { who: who(r.approver_role, r.approver_group) })
                                : t("docplan.row.approverHelp")}
                            </p>
                            {/* «Serve quando» si sceglie da tendine (dato, è / non è, valore); il testo scritto a mano resta accettato. */}
                            <div data-testid="docplan-condition">
                              {ro ? (
                                <p className="m-0">
                                  {t("docplan.row.condition")}: {when(r.condition)}
                                </p>
                              ) : (
                                <ConditionBuilder
                                  label={t("docplan.row.condition")}
                                  value={r.condition}
                                  type="project"
                                  noun={t("docplan.row.progetti")}
                                  empty={t("docplan.row.always")}
                                  onChange={(v) => setRow(i, { condition: v })}
                                />
                              )}
                            </div>
                            <details className="text-[13px]">
                              <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
                                {t("docplan.row.more")}
                              </summary>
                              <div className="mt-2 flex flex-col gap-3">
                                <div className="flex flex-wrap gap-3">
                                  <label className="flex min-w-44 flex-1 flex-col gap-1">
                                    <span className="label">{t("docplan.row.template")}</span>
                                    <input
                                      className="field font-mono"
                                      list="docplan-templates"
                                      disabled={ro}
                                      value={r.template}
                                      onChange={(e) => setRow(i, { template: e.target.value })}
                                    />
                                  </label>
                                  <label className="flex min-w-44 flex-[2] flex-col gap-1">
                                    <span className="label">{t("docplan.row.source")}</span>
                                    <input
                                      className="field"
                                      disabled={ro}
                                      value={r.source}
                                      maxLength={500}
                                      onChange={(e) => setRow(i, { source: e.target.value })}
                                    />
                                  </label>
                                  <label className="flex min-w-40 flex-1 flex-col gap-1">
                                    <span className="label">{t("docplan.row.key")}</span>
                                    <input
                                      className="field font-mono"
                                      disabled={ro || (cfg.data?.rows.some((x) => x.key === r.key) ?? false)}
                                      value={r.key}
                                      maxLength={63}
                                      placeholder={t("docplan.row.keyAuto")}
                                      onChange={(e) => setRow(i, { key: e.target.value })}
                                    />
                                  </label>
                                </div>
                                <label className="flex items-center gap-1.5">
                                  <input
                                    type="checkbox"
                                    className="size-5 accent-[var(--accent)]"
                                    disabled={ro}
                                    checked={r.archived}
                                    onChange={(e) => setRow(i, { archived: e.target.checked })}
                                  />
                                  {t("docplan.row.archived")}
                                </label>
                              </div>
                            </details>
                          </div>
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        )}
        {filtered && visible.length === 0 && <p className="m-0 text-muted">{t("docplan.config.noMatch")}</p>}
        {!ro && (
          <div>
            <button
              type="button"
              className="btn touch-44"
              onClick={() => {
                setQ("");
                setScope("all");
                setPkg({ ...pkg, rows: [...pkg.rows, emptyRow()] });
                setOpen(pkg.rows.length);
              }}
            >
              {t("docplan.config.add")}
            </button>
          </div>
        )}
      </div>

      {dirty && !ro && (
        <section
          className="flex min-w-0 max-w-3xl flex-col gap-2 border border-hair border-l-2 border-l-accent bg-sel/40 p-3"
          aria-label={t("docplan.cambia.titolo")}
          data-testid="docplan-change"
        >
          <h4 className="m-0 text-[13px] font-semibold">{t("docplan.cambia.titolo")}</h4>
          {preview.isFetching || sig !== norm(pkg) ? (
            <p className="m-0 text-[12.5px] text-muted">{t("docplan.cambia.calcolo")}</p>
          ) : (
            <>
              <ErrorNote error={preview.error} />
              <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px]">
                {lines.map((l, i) => (
                  <li key={i}>{l}</li>
                ))}
                {preview.data && preview.data.existing > 0 && (
                  <li>{t("docplan.cambia.existingOnes", { count: preview.data.existing })}</li>
                )}
                {lines.length === 0 && !preview.error && <li>{t("docplan.cambia.nessuno")}</li>}
              </ul>
            </>
          )}
          {restoredFrom !== null && (
            <p role="status" className="m-0 text-[12.5px] text-muted">
              {t("docplan.cambia.ripristino", { n: restoredFrom })}
            </p>
          )}
        </section>
      )}

      <ErrorNote error={save.error} />
      {importError && (
        <p className="m-0 text-[12.5px] text-danger" role="alert">
          {importError}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {!ro && (
          <button className="btn btn-primary touch-44" disabled={save.isPending} onClick={() => save.mutate(pkg)}>
            {t("docplan.config.save")}
          </button>
        )}
        {!ro && dirty && (
          <button
            type="button"
            className="btn btn-quiet touch-44"
            onClick={() => {
              setPkg(cfg.data ?? null);
              setRestoredFrom(null);
              setOpen(null);
            }}
          >
            {t("docplan.config.discard")}
          </button>
        )}
        <button
          type="button"
          className="btn touch-44"
          onClick={() =>
            download("piano-documentale.json", { format: "regia.document-plan/v1", rows: pkg.rows, settings })
          }
        >
          {t("docplan.config.export")}
        </button>
        {!ro && (
          <>
            <button type="button" className="btn touch-44" onClick={() => file.current?.click()}>
              {t("docplan.config.import")}
            </button>
            <input
              ref={file}
              type="file"
              accept="application/json,.json"
              className="hidden"
              aria-label={t("docplan.config.import")}
              onChange={(e) => void onFile(e.target.files?.[0])}
            />
          </>
        )}
        {save.isSuccess && !dirty && done && (
          <span className="text-[12px] text-muted" role="status">
            {done.version > 0 ? t("docplan.config.savedVersion", { n: done.version }) : t("docplan.config.saved")}
            {done.existing > 0 ? ` ${t("docplan.cambia.existingOnes", { count: done.existing })}` : ""}
          </span>
        )}
      </div>
      {ro && <p className="m-0 text-[12px] text-muted">{t("docplan.config.readOnly")}</p>}
      <History
        version={cfg.data?.version ?? 0}
        canRestore={!ro}
        onRestore={(v) => {
          setPkg({ ...pkg, rows: v.rows.map((r) => ({ ...emptyRow(), ...r })), settings: v.settings });
          setRestoredFrom(v.version);
          setDone(null);
          save.reset();
        }}
      />
    </section>
  );
}

/** Le differenze dell'anteprima in frasi, col nome della cosa che cambia. */
function changeLines(changes: PlanChange[], t: ReturnType<typeof useT>): string[] {
  const out: string[] = [];
  let recalc = false;
  for (const c of changes) {
    const p = c.params ?? {};
    const name = String(p.name ?? "") || t("docplan.row.nuovo");
    switch (c.code) {
      case "row_added":
        out.push(t("docplan.cambia.added_m", { name }));
        break;
      case "row_removed":
        out.push(t("docplan.cambia.tolto", { name }));
        break;
      case "row_changed": {
        const fields = (Array.isArray(p.fields) ? (p.fields as string[]) : []).map((f) =>
          t(`docplan.cambia.campo.${f}` as Key),
        );
        if ((p.fields as string[] | undefined)?.includes("condition")) recalc = true;
        out.push(t("docplan.cambia.cambiato", { name, fields: fields.join(", ") }));
        break;
      }
      case "order_changed":
        out.push(t("docplan.cambia.ordine"));
        break;
      case "settings_changed":
        out.push(t(`docplan.cambia.impostazione.${String(p.field)}` as Key));
        break;
    }
  }
  if (recalc) out.push(t("docplan.cambia.recalculation"));
  return out;
}

/** Le versioni precedenti del piano: chi e quando, quanti documenti e quali; «Torna a questa» le carica nella bozza. */
function History({
  version,
  canRestore,
  onRestore,
}: {
  version: number;
  canRestore: boolean;
  onRestore: (v: PlanVersion) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const h = useQuery({ queryKey: ["docplan", "history", version], queryFn: plandocApi.history, enabled: open });
  return (
    <details
      className="max-w-3xl text-[12.5px]"
      onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}
      data-testid="docplan-history"
    >
      <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
        {t("docplan.storico.titolo")}
      </summary>
      {h.isPending && open && <Loading className="mt-1 text-muted" rows={2} />}
      <ErrorNote error={h.error} />
      {h.data && h.data.items.length === 0 && <p className="m-0 mt-1 text-muted">{t("docplan.storico.nessuna")}</p>}
      {h.data && h.data.items.length > 0 && (
        <ol className="m-0 mt-1 flex list-none flex-col gap-2 p-0">
          {h.data.items.map((v) => {
            const live = v.rows.filter((r) => !r.archived);
            const names = live.slice(0, 6).map((r) => r.name || r.key);
            return (
              <li key={v.version} className="flex flex-col gap-0.5 border-b border-hair pb-2">
                <span className="flex flex-wrap items-center gap-x-2">
                  <span className="font-semibold">{t("docplan.storico.versione", { n: v.version })}</span>
                  {v.current && <span className="text-ok">{t("docplan.storico.inForce")}</span>}
                  <span className="text-muted">
                    {v.at
                      ? t("docplan.storico.writtenBy", {
                          who: v.by ?? t("docplan.storico.someone"),
                          when: fmtDateTime(v.at),
                        })
                      : t("docplan.storico.iniziale")}
                  </span>
                  {v.restored_from ? (
                    <span className="text-muted">{t("docplan.storico.resumed", { n: v.restored_from })}</span>
                  ) : null}
                  {canRestore && !v.current && (
                    <button
                      type="button"
                      className="inline-flex min-h-11 items-center text-accent underline md:min-h-0"
                      onClick={() => onRestore(v)}
                      data-testid={`docplan-back-v${v.version}`}
                    >
                      {t("docplan.storico.torna")}
                      <span className="sr-only"> {t("docplan.storico.versione", { n: v.version })}</span>
                    </button>
                  )}
                </span>
                <span className="text-[12px] text-muted">
                  {t("docplan.storico.contenuto", { count: live.length })}
                  {names.length > 0 ? `: ${names.join(", ")}${live.length > names.length ? "…" : ""}` : ""}
                </span>
              </li>
            );
          })}
        </ol>
      )}
    </details>
  );
}
