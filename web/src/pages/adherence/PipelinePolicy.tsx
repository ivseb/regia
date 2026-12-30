import { useHistoryPage } from "../../components/HistoryPages";
import { useFilteredPages } from "../../components/Pages";
import { TabRail } from "../../components/TabRail";
// Politica centrale della pipeline: quali controlli
// sono obbligatori, e in quale modalità, per ogni classe di applicazione. Si modifica con una
// matrice classi × controlli, con l'anteprima di quante applicazioni e servizi cambiano stato.
// - Matrice: l'editor; Versioni: lo storico con le differenze leggibili;
// - Adozione: i template che Regia propone ai repository (sezione «adoption» del profilo).
import { Select } from "../../components/select";
import { Suspense, lazy, useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import {
  MODES,
  MODE_NAME,
  PREFILL_KEY,
  STATUS_NAME,
  polApi,
  type AdoptionSpec,
  type Change,
  type Control,
  type Counts,
  type Impact,
  type Mode,
  type PolicyClass,
  type PolicyDef,
  type PolicyState,
  type ProfileItem,
  type Status,
} from "../../api/policyApi";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle, Loading } from "../../components/ui";
import { useNarrow } from "../../components/timeline";
import { getLang, tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { fmtDateTime } from "../../i18n/format";
import { crumbs } from "../../lib/crumbs";
import { useDebounced } from "../../lib/useDebounced";

export type PolicyTab = "matrix" | "versions" | "adoption" | "adherence";
// Caricata a parte: PipelineAdherence importa da qui.
const Adherence = lazy(() => import("./PipelineAdherence").then((m) => ({ default: m.Adherence })));
const TABS: { key: PolicyTab; label: string }[] = [
  {
    key: "matrix",
    get label() {
      return tr("governance.risks.matrice");
    },
  },
  {
    key: "versions",
    get label() {
      return tr("governance.compliance.versioni");
    },
  },
  {
    key: "adoption",
    get label() {
      return tr("governance.pipelinepolicy.adoption");
    },
  },
  {
    key: "adherence",
    get label() {
      return tr("panels.col.chi_segue");
    },
  },
];
const crit = (): [string, string][] => [
  ["low", tr("governance.pipelinepolicy.bassa")],
  ["medium", tr("governance.pipelinepolicy.media")],
  ["high", tr("governance.pipelinepolicy.alta")],
  ["critical", tr("governance.pipelinepolicy.critica")],
];

function slug(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 30);
}

// ---------------------------------------------------------------------
// Pezzi comuni

export function StatusBadge({ status }: { status: Status | "" }) {
  if (!status) return null;
  const tone: Record<Status, string> = {
    adherent: "border-ok text-ok",
    partial: "border-rule text-fg",
    out_of_policy: "border-danger text-danger",
    not_on_pipeline: "border-hair text-muted",
  };
  return (
    <span className={`inline-block border px-1.5 text-[11.5px] font-semibold whitespace-nowrap ${tone[status]}`}>
      {STATUS_NAME[status]}
    </span>
  );
}

/** I quattro stati con i numeri: la distribuzione di applicazioni o servizi. */
export function StatusCounts({ c, label }: { c: Counts; label: string }) {
  const order: Status[] = ["adherent", "partial", "out_of_policy", "not_on_pipeline"];
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <span className="label text-muted">{label}</span>
      <div className="flex flex-wrap gap-x-5 gap-y-1">
        {order.map((s) => (
          <span key={s} className="flex items-baseline gap-1.5">
            <span className={`font-mono text-[22px] leading-none font-semibold tabular ${c[s] ? "" : "text-muted"}`}>
              {c[s]}
            </span>
            <span className="text-[12px] text-muted">{STATUS_NAME[s].toLowerCase()}</span>
          </span>
        ))}
      </div>
    </div>
  );
}

function modeClass(m: Mode): string {
  return m === "block" ? "border-fg bg-fg text-bg" : m === "warn" ? "border-rule text-fg" : "border-hair text-muted";
}

/** Un controllo nella matrice: un tocco passa a spento → avviso → blocca. */
function ModeCell({ value, onChange, label }: { value: Mode; onChange: (m: Mode) => void; label: string }) {
  const next = MODES[(MODES.indexOf(value) + 1) % MODES.length] as Mode;
  return (
    <button
      type="button"
      className={`min-w-[78px] border px-2 py-1 text-[12.5px] font-semibold ${modeClass(value)}`}
      onClick={() => onChange(next)}
      aria-label={tr("governance.pipelinepolicy.change_to", { label, p: MODE_NAME[value], p2: MODE_NAME[next] })}
      title={tr("governance.pipelinepolicy.switch_to", { p: MODE_NAME[next].toLowerCase() })}
    >
      {MODE_NAME[value]}
    </button>
  );
}

function ModeSegment({ value, onChange, label }: { value: Mode; onChange: (m: Mode) => void; label: string }) {
  return (
    <div role="radiogroup" aria-label={label} className="flex">
      {MODES.map((m) => (
        <button
          key={m}
          type="button"
          role="radio"
          aria-checked={value === m}
          onClick={() => onChange(m)}
          className={`-ml-px flex-1 border px-2 py-1.5 text-[12.5px] font-semibold first:ml-0 ${value === m ? modeClass(m) + " relative z-10" : "border-hair text-muted"}`}
        >
          {MODE_NAME[m]}
        </button>
      ))}
    </div>
  );
}

function Chips({
  options,
  value,
  onChange,
  label,
  addable,
}: {
  options: [string, string][];
  value: string[];
  onChange: (v: string[]) => void;
  label: string;
  addable?: boolean;
}) {
  const [text, setText] = useState("");
  const all: [string, string][] = [
    ...options,
    ...value.filter((v) => !options.some(([k]) => k === v)).map((v): [string, string] => [v, v]),
  ];
  const toggle = (k: string) => onChange(value.includes(k) ? value.filter((x) => x !== k) : [...value, k]);
  return (
    <div className="flex flex-col gap-1.5">
      <span className="label">{label}</span>
      <div className="flex flex-wrap gap-1.5">
        {all.map(([k, n]) => (
          <button
            key={k}
            type="button"
            aria-pressed={value.includes(k)}
            onClick={() => toggle(k)}
            className={`border px-2 py-1 text-[12.5px] ${value.includes(k) ? "border-accent bg-sel font-semibold text-accent" : "border-hair text-muted hover:text-fg"}`}
          >
            {n}
          </button>
        ))}
        {all.length === 0 && !addable && (
          <span className="text-[12.5px] text-muted">{tr("governance.pipelinepolicy.no_value")}</span>
        )}
      </div>
      {addable && (
        <input
          className="field max-w-[260px] py-1.5 text-[12.5px]"
          placeholder={tr("governance.pipelinepolicy.other_value_then_enter")}
          value={text}
          aria-label={tr("governance.pipelinepolicy.add_a_value_to", { label })}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Enter") return;
            e.preventDefault();
            const v = text.trim().toLowerCase();
            if (v && !value.includes(v)) onChange([...value, v]);
            setText("");
          }}
        />
      )}
    </div>
  );
}

function condSummary(c: PolicyClass, exposureOn: boolean): string {
  const p: string[] = [];
  if (c.criticality?.length)
    p.push(
      tr("governance.pipelinepolicy.criticita", {
        values: c.criticality
          .map((k) => crit().find(([x]) => x === k)?.[1] ?? k)
          .join(tr("governance.pipelinepolicy.o")),
      }),
    );
  if (c.critical_function === "yes") p.push(tr("governance.pipelinepolicy.critical_function_dora"));
  if (c.critical_function === "no") p.push(tr("governance.pipelinepolicy.no_critical_function"));
  if (c.data?.length)
    p.push(tr("governance.pipelinepolicy.dati", { values: c.data.join(tr("governance.pipelinepolicy.o")) }));
  if (exposureOn && c.exposure?.length)
    p.push(tr("governance.pipelinepolicy.exposure_2", { values: c.exposure.join(tr("governance.pipelinepolicy.o")) }));
  return p.length ? p.join(", ") : tr("governance.pipelinepolicy.all_the_others");
}

// ---------------------------------------------------------------------
// Pagina

export function PipelinePolicyPage({ tab, from }: { tab: PolicyTab; from?: number }) {
  const st = useQuery({ queryKey: ["pol-policy"], queryFn: polApi.policy });
  return (
    <>
      <PageHeader
        path={crumbs("configuration", "devsecops", "policy")}
        title={tr("governance.pipelinepolicy.pipeline_policy")}
      />
      <TabRail>
        <div
          role="tablist"
          aria-label={tr("governance.compliance.sections")}
          className="flex gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        >
          {TABS.map((t) => (
            <Link
              key={t.key}
              to="/settings/devsecops/policy"
              search={{ tab: t.key }}
              role="tab"
              aria-selected={tab === t.key}
              className={`shrink-0 pb-2.5 no-underline ${tab === t.key ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
            >
              {t.label}
            </Link>
          ))}
        </div>
      </TabRail>
      <div className="flex max-w-6xl flex-col gap-7 px-4 py-6 pb-10 md:px-7">
        <ErrorNote error={st.error} />
        {st.isPending && <Loading className="m-0 text-muted" />}
        {st.data && tab === "matrix" && <MatrixTab state={st.data} fromVersion={from} />}
        {st.data && tab === "versions" && <VersionsTab state={st.data} />}
        {st.data && tab === "adoption" && <AdoptionTab state={st.data} />}
        {tab === "adherence" && (
          <Suspense fallback={<Loading />}>
            <Adherence />
          </Suspense>
        )}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// Matrice

/** La politica precompilata dall'aderenza («Crea la politica da quello che vedo»), se c'è. */
function readPrefill(): PolicyDef | null {
  try {
    const raw = sessionStorage.getItem(PREFILL_KEY);
    return raw ? (JSON.parse(raw) as PolicyDef) : null;
  } catch {
    return null;
  }
}

function MatrixTab({ state, fromVersion }: { state: PolicyState; fromVersion?: number }) {
  const old = useQuery({
    queryKey: ["pol-version", fromVersion],
    queryFn: () => polApi.version(fromVersion!),
    enabled: !!fromVersion,
  });
  // La precompilazione vale una volta: si legge all'apertura e si toglie subito.
  const [prefill] = useState(() => (fromVersion ? null : readPrefill()));
  // Salvata la politica, l'editor torna quello normale sulla versione nuova.
  const [baseVersion] = useState(state.version);
  useEffect(() => {
    if (prefill) sessionStorage.removeItem(PREFILL_KEY);
  }, [prefill]);
  if (fromVersion && old.isPending)
    return <p className="m-0 text-muted">{tr("governance.pipelinepolicy.loading_the_version", { fromVersion })}</p>;
  if (prefill && state.version === baseVersion) {
    return (
      <>
        <p className="m-0 max-w-3xl border-l-2 border-accent pl-3" data-testid="politica-precompilata">
          {tr("adherence.osservata.prefilled")}
        </p>
        <MatrixEditor
          key={`${state.version}-precompilata`}
          state={state}
          initial={prefill}
          note={tr("adherence.osservata.nota")}
        />
      </>
    );
  }
  const initial = (fromVersion && old.data?.definition) || state.definition;
  return (
    <MatrixEditor
      key={`${state.version}-${fromVersion ?? ""}`}
      state={state}
      initial={initial}
      restored={fromVersion && old.data ? fromVersion : undefined}
    />
  );
}

function MatrixEditor({
  state,
  initial,
  restored,
  note: initialNote,
}: {
  state: PolicyState;
  initial: PolicyDef;
  restored?: number;
  note?: string;
}) {
  const qc = useQueryClient();
  const narrow = useNarrow();
  const [draft, setDraft] = useState<PolicyDef>(() => structuredClone(initial));
  const [sel, setSel] = useState(0); // classe aperta nelle condizioni; classes.length = quella di ripiego
  const [note, setNote] = useState(
    restored ? tr("governance.pipelinepolicy.restore_the_version", { restored }) : (initialNote ?? ""),
  );
  const edit = (fn: (d: PolicyDef) => void) =>
    setDraft((d) => {
      const n = structuredClone(d);
      fn(n);
      return n;
    });
  const dirty = JSON.stringify(draft) !== JSON.stringify(state.definition) || !state.configured;
  const delayed = useDebounced(draft, 500);
  const impact = useQuery({
    queryKey: ["pol-impact", JSON.stringify(delayed)],
    queryFn: () => polApi.impact(delayed),
    enabled: dirty,
    placeholderData: keepPreviousData,
    staleTime: 15_000,
  });
  const save = useMutation({
    mutationFn: () => polApi.save(draft, note),
    onSuccess: (s) => {
      qc.setQueryData(["pol-policy"], s);
      for (const k of ["pol-adherence", "dso-panel", "pol-pipeline"]) qc.invalidateQueries({ queryKey: [k] });
    },
  });
  const ro = !state.can_edit;
  const exposureOn = !!draft.exposure_field;
  const classes = [...draft.classes, draft.fallback];
  const classAt = (i: number): PolicyClass => classes[i] ?? draft.fallback;
  const setMode = (ci: number, key: string, m: Mode) =>
    edit((d) => {
      (ci < d.classes.length ? d.classes[ci]! : d.fallback).modes[key] = m;
    });
  const patchClass = (ci: number, fn: (c: PolicyClass) => void) =>
    edit((d) => fn(ci < d.classes.length ? d.classes[ci]! : d.fallback));
  const addClass = () => {
    edit((d) => {
      let n = d.classes.length + 1;
      while (d.classes.some((c) => c.key === `classe_${n}`) || d.fallback.key === `classe_${n}`) n++;
      d.classes.push({
        key: `classe_${n}`,
        name: tr("governance.pipelinepolicy.new_class", { n }),
        modes: { ...d.fallback.modes },
      });
    });
    setSel(draft.classes.length);
  };
  const removeClass = (ci: number) => {
    edit((d) => void d.classes.splice(ci, 1));
    setSel(0);
  };
  const moveClass = (ci: number, by: number) =>
    edit((d) => {
      const j = ci + by;
      if (j < 0 || j >= d.classes.length) return;
      const a = d.classes[ci]!;
      d.classes[ci] = d.classes[j]!;
      d.classes[j] = a;
    });
  const selClass = classAt(sel);
  const isFallback = sel >= draft.classes.length;

  return (
    <div className="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,1fr)_340px]">
      <div className="flex min-w-0 flex-col gap-7">
        <p className="m-0 max-w-2xl text-muted">
          <Trans
            k="governance.pipelinepolicy.for_each_application_class_choose"
            slots={{
              block: <strong className="text-fg">{tr("governance.pipelinepolicy.blocca")}</strong>,
              warn: <strong className="text-fg">{tr("governance.pipelinepolicy.avviso")}</strong>,
              off: <strong className="text-fg">{tr("governance.pipelinepolicy.spento")}</strong>,
            }}
          />
          {!state.configured && tr("governance.pipelinepolicy.this_is_a_proposal_of")}
        </p>
        {restored && (
          <p className="m-0 border-l-2 border-accent pl-3">
            {tr("governance.pipelinepolicy.you_are_editing_a_copy_of_the", { restored })}
          </p>
        )}

        <section className="flex flex-col gap-3" aria-label={tr("governance.pipelinepolicy.controls_matrix")}>
          <SectionTitle>{tr("governance.pipelinepolicy.classes_and_controls")}</SectionTitle>
          {narrow ? (
            <div className="flex flex-col gap-3">
              <label className="flex flex-col gap-1">
                <span className="label">{tr("governance.pipelinepolicy.classe")}</span>
                <Select className="field" value={sel} onChange={(e) => setSel(Number(e.target.value))}>
                  {classes.map((c, i) => (
                    <option key={c.key} value={i}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              </label>
              <p className="m-0 text-[12.5px] text-muted">{condSummary(selClass, exposureOn)}</p>
              <ul className="m-0 flex list-none flex-col p-0">
                {draft.controls.map((c) => (
                  <li key={c.key} className="flex flex-col gap-1.5 border-b border-hair py-2.5">
                    <span className="font-medium">{c.name}</span>
                    <ModeSegment
                      value={selClass.modes[c.key] ?? "off"}
                      label={tr("governance.pipelinepolicy.per", { name: c.name, name2: selClass.name })}
                      onChange={(m) => !ro && setMode(sel, c.key, m)}
                    />
                  </li>
                ))}
              </ul>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr>
                    <th scope="col" className="label border-b-2 border-rule py-2 pr-3 text-muted">
                      {tr("governance.compliance.controllo")}
                    </th>
                    {classes.map((c, i) => (
                      <th
                        key={c.key}
                        scope="col"
                        className={`border-b-2 px-2 py-2 align-bottom ${sel === i ? "border-accent" : "border-rule"}`}
                      >
                        <button
                          type="button"
                          className={`flex w-full flex-col items-start gap-0.5 bg-transparent p-0 text-left ${sel === i ? "text-accent" : "text-fg"}`}
                          onClick={() => setSel(i)}
                          aria-pressed={sel === i}
                          title={tr("governance.pipelinepolicy.edit_conditions_of_this")}
                        >
                          <span className="text-[13px] font-semibold">{c.name}</span>
                          <span className="max-w-[170px] text-[11.5px] font-normal text-muted">
                            {condSummary(c, exposureOn)}
                          </span>
                        </button>
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {draft.controls.map((c) => (
                    <tr key={c.key} className="border-b border-hair">
                      <th scope="row" className="py-2 pr-3 font-medium">
                        {c.name}
                      </th>
                      {classes.map((k, i) => (
                        <td key={k.key} className="px-2 py-2">
                          <ModeCell
                            value={k.modes[c.key] ?? "off"}
                            label={tr("governance.pipelinepolicy.per", { name: c.name, name2: k.name })}
                            onChange={(m) => !ro && setMode(i, c.key, m)}
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {!ro && (
            <div>
              <button type="button" className="btn" onClick={addClass} disabled={draft.classes.length >= 12}>
                {tr("governance.pipelinepolicy.add_a_class")}
              </button>
            </div>
          )}
        </section>

        <section className="flex flex-col gap-3" aria-label={tr("governance.pipelinepolicy.selected_class")}>
          <SectionTitle>{tr("governance.pipelinepolicy.class_2", { name: selClass.name })}</SectionTitle>
          <label className="flex max-w-sm flex-col gap-1">
            <span className="label">{tr("governance.compliance.nome")}</span>
            <input
              className="field"
              disabled={ro}
              value={selClass.name}
              onChange={(e) => patchClass(sel, (c) => void (c.name = e.target.value))}
            />
          </label>
          {isFallback ? (
            <p className="m-0 max-w-xl text-muted">{tr("governance.pipelinepolicy.applies_to_applications_that")}</p>
          ) : (
            <div className="flex flex-col gap-4">
              <Chips
                label={tr("governance.riskdetail.criticita")}
                options={crit()}
                value={selClass.criticality ?? []}
                onChange={(v) => patchClass(sel, (c) => void (c.criticality = v))}
              />
              <div className="flex flex-col gap-1.5">
                <span className="label">{tr("governance.pipelinepolicy.critical_function_dora_2")}</span>
                <div
                  role="radiogroup"
                  aria-label={tr("governance.pipelinepolicy.critical_function_dora_2")}
                  className="flex max-w-sm"
                >
                  {(
                    [
                      ["", tr("governance.pipelinepolicy.qualsiasi")],
                      ["yes", "Sì"],
                      ["no", "No"],
                    ] as const
                  ).map(([k, n]) => (
                    <button
                      key={k}
                      type="button"
                      role="radio"
                      aria-checked={(selClass.critical_function ?? "") === k}
                      onClick={() => patchClass(sel, (c) => void (c.critical_function = k))}
                      className={`-ml-px flex-1 border px-2 py-1.5 text-[12.5px] first:ml-0 ${(selClass.critical_function ?? "") === k ? "relative z-10 border-accent bg-sel font-semibold text-accent" : "border-hair text-muted"}`}
                    >
                      {n}
                    </button>
                  ))}
                </div>
              </div>
              <Chips
                label={tr("governance.pipelinepolicy.data_classification")}
                addable
                options={state.observed.data.map((v): [string, string] => [v, v])}
                value={selClass.data ?? []}
                onChange={(v) => patchClass(sel, (c) => void (c.data = v))}
              />
              {exposureOn && (
                <Chips
                  label={tr("governance.pipelinepolicy.esposizione")}
                  addable
                  options={state.observed.exposure.map((v): [string, string] => [v, v])}
                  value={selClass.exposure ?? []}
                  onChange={(v) => patchClass(sel, (c) => void (c.exposure = v))}
                />
              )}
              {!ro && (
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    className="btn"
                    disabled={sel === 0}
                    onClick={() => {
                      moveClass(sel, -1);
                      setSel(sel - 1);
                    }}
                  >
                    {tr("governance.pipelinepolicy.move_before")}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    disabled={sel >= draft.classes.length - 1}
                    onClick={() => {
                      moveClass(sel, 1);
                      setSel(sel + 1);
                    }}
                  >
                    {tr("governance.pipelinepolicy.move_after")}
                  </button>
                  <button type="button" className="btn btn-danger" onClick={() => removeClass(sel)}>
                    {tr("governance.pipelinepolicy.delete_class")}
                  </button>
                </div>
              )}
            </div>
          )}
        </section>

        <ControlsEditor draft={draft} edit={edit} state={state} ro={ro} />

        {!ro && (
          <form
            className="flex flex-col gap-3 border-t-2 border-rule pt-4"
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate();
            }}
          >
            <label className="flex max-w-xl flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.version_note_optional")}</span>
              <input
                className="field"
                value={note}
                maxLength={500}
                onChange={(e) => setNote(e.target.value)}
                placeholder={tr("governance.pipelinepolicy.for_example_sast_becomes")}
              />
            </label>
            <PolicyError error={save.error} />
            <div className="flex flex-wrap items-center gap-3">
              <button className="btn btn-primary" disabled={!dirty || save.isPending}>
                {save.isPending
                  ? tr("governance.pipelinepolicy.salvo")
                  : state.configured
                    ? tr("governance.pipelinepolicy.save_as_version", { p: state.version + 1 })
                    : tr("governance.pipelinepolicy.save_first_version")}
              </button>
              {dirty && state.configured && (
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setDraft(structuredClone(state.definition));
                    setSel(0);
                  }}
                >
                  {tr("governance.pipelinepolicy.discard_changes")}
                </button>
              )}
              {!dirty && state.configured && (
                <span className="text-muted">
                  {tr("governance.pipelinepolicy.no_change_from_version", { version: state.version })}
                </span>
              )}
            </div>
          </form>
        )}
        {ro && <p className="m-0 text-muted">{tr("governance.pipelinepolicy.need_manage_permission")}</p>}
      </div>

      <aside
        className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-4 lg:self-start"
        aria-label={tr("governance.pipelinepolicy.what_changes")}
      >
        <ImpactPanel
          impact={impact.data}
          loading={impact.isFetching}
          dirty={dirty}
          configured={state.configured}
          error={impact.error}
        />
      </aside>
    </div>
  );
}

function PolicyError({ error }: { error: unknown }) {
  if (!error) return null;
  const probs = error instanceof ApiError ? error.problems : undefined;
  return (
    <div className="flex flex-col gap-1">
      <ErrorNote error={error} />
      {probs && probs.length > 0 && (
        <ul className="m-0 pl-5 text-[12.5px] text-danger">
          {probs.slice(0, 8).map((p, i) => (
            <li key={i}>
              <span className="font-mono">{p.path}</span>: {p.message}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function ControlsEditor({
  draft,
  edit,
  state,
  ro,
}: {
  draft: PolicyDef;
  edit: (fn: (d: PolicyDef) => void) => void;
  state: PolicyState;
  ro: boolean;
}) {
  const [name, setName] = useState("");
  const known = new Set(draft.controls.flatMap((c) => [c.key, ...(c.aliases ?? [])]));
  const unknown = state.observed.checks.filter((n) => !known.has(n.toLowerCase()));
  const add = () => {
    const n = name.trim();
    if (!n) return;
    let key = slug(n) || "controllo";
    if (!/^[a-z]/.test(key)) key = "c_" + key;
    while (draft.controls.some((c) => c.key === key)) key += "_2";
    edit((d) => {
      d.controls.push({ key, name: n, aliases: [] });
      for (const c of [...d.classes, d.fallback]) c.modes[key] = "off";
    });
    setName("");
  };
  return (
    <section className="flex flex-col gap-3" aria-label={tr("governance.compliance.controlli")}>
      <SectionTitle>{tr("governance.compliance.controlli")}</SectionTitle>
      <p className="m-0 max-w-2xl text-muted">{tr("governance.pipelinepolicy.pipelines_report_controls")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {draft.controls.map((c: Control, i) => (
          <li
            key={c.key}
            className="grid grid-cols-1 gap-2 border-b border-hair py-2.5 md:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)_auto] md:items-end"
          >
            <label className="flex flex-col gap-1">
              <span className="label">
                {tr("governance.compliance.controllo")}{" "}
                <span className="font-mono normal-case text-muted">{c.key}</span>
              </span>
              <input
                className="field"
                disabled={ro}
                value={c.name}
                onChange={(e) => edit((d) => void (d.controls[i]!.name = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.alternative_names")}</span>
              <input
                className="field font-mono"
                disabled={ro}
                defaultValue={(c.aliases ?? []).join(", ")}
                onBlur={(e) =>
                  edit(
                    (d) =>
                      void (d.controls[i]!.aliases = e.target.value
                        .split(",")
                        .map((x) => x.trim().toLowerCase())
                        .filter(Boolean)),
                  )
                }
              />
            </label>
            {!ro && (
              <button
                type="button"
                className="btn btn-danger"
                disabled={draft.controls.length <= 1}
                onClick={() =>
                  edit((d) => {
                    d.controls.splice(i, 1);
                    for (const k of [...d.classes, d.fallback]) delete k.modes[c.key];
                  })
                }
              >
                {tr("governance.pipelinepolicy.drop")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {unknown.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.pipelinepolicy.controls_that_pipelines_report")}{" "}
          <span className="font-mono">{unknown.slice(0, 12).join(", ")}</span>
        </p>
      )}
      {!ro && (
        <form
          className="flex max-w-xl gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            add();
          }}
        >
          <input
            className="field"
            placeholder={tr("governance.pipelinepolicy.new_control_for_example_licenses")}
            value={name}
            onChange={(e) => setName(e.target.value)}
            aria-label={tr("governance.pipelinepolicy.name_of_new_control")}
          />
          <button className="btn" disabled={!name.trim() || draft.controls.length >= 30}>
            {tr("governance.compliance.add")}
          </button>
        </form>
      )}
      <label className="flex max-w-sm flex-col gap-1">
        <span className="label">{tr("governance.pipelinepolicy.exposure_field")}</span>
        <Select
          className="field"
          disabled={ro}
          value={draft.exposure_field ?? ""}
          onChange={(e) => edit((d) => void (d.exposure_field = e.target.value || undefined))}
        >
          <option value="">{tr("governance.pipelinepolicy.do_not_use_exposure")}</option>
          {state.fields.map((f) => (
            <option key={f.key} value={f.key}>
              {f.name}
            </option>
          ))}
        </Select>
        <span className="text-[12px] text-muted">{tr("governance.pipelinepolicy.a_custom_application_field")}</span>
      </label>
    </section>
  );
}

function ImpactPanel({
  impact,
  loading,
  dirty,
  configured,
  error,
}: {
  impact?: Impact;
  loading: boolean;
  dirty: boolean;
  configured: boolean;
  error: unknown;
}) {
  const changed = useFilteredPages(impact?.items ?? [], (x) => [x.name, x.key, x.of], 15);
  const review = useFilteredPages(impact?.review ?? [], (x) => [x.key, x.name, x.team], 15);
  return (
    <section
      className="flex flex-col gap-3 border-t-2 border-rule pt-3"
      aria-label={tr("governance.pipelinepolicy.impact_preview")}
      aria-busy={loading}
    >
      <h3 className="label m-0">{tr("governance.pipelinepolicy.what_changes")}</h3>
      <ErrorNote error={error} />
      {!dirty && <p className="m-0 text-muted">{tr("governance.pipelinepolicy.edit_matrix_here_see")}</p>}
      {dirty && !impact && <p className="m-0 text-muted">{tr("governance.compliance.calcolo")}</p>}
      {dirty && impact && (
        <div className={`flex flex-col gap-4 ${loading ? "opacity-60" : ""}`}>
          {impact.problems.length > 0 ? (
            <ul className="m-0 pl-5 text-danger">
              {impact.problems.slice(0, 6).map((p, i) => (
                <li key={i}>
                  <span className="font-mono">{p.path}</span>: {p.message}
                </li>
              ))}
            </ul>
          ) : (
            <>
              {impact.before_configured ? (
                <p className="m-0 text-[15px] font-semibold">
                  {impact.changed_apps + impact.changed_services === 0
                    ? tr("governance.pipelinepolicy.no_application_or_service_changes")
                    : tr("governance.pipelinepolicy.change_status", {
                        apps: tr("governance.pipelinepolicy.n_applications", { count: impact.changed_apps }),
                        services: tr("governance.pipelinepolicy.n_services_change", {
                          count: impact.changed_services,
                        }),
                      })}
                </p>
              ) : (
                <p className="m-0 text-[15px] font-semibold">
                  {configured ? "" : tr("governance.pipelinepolicy.first_version_here_is_how")}
                </p>
              )}
              <StatusCounts c={impact.after.apps} label={tr("governance.pipelinepolicy.applications_after")} />
              <StatusCounts c={impact.after.services} label={tr("governance.pipelinepolicy.services_after")} />
              <div className="flex flex-col gap-2 border-l-2 border-rule pl-3" data-testid="policy-impact">
                <strong>{tr("oversight.dry")}</strong>
                <span>
                  {[
                    [tr("oversight.affected"), impact.review.length] as const,
                    [tr("oversight.plans"), impact.plans] as const,
                    [tr("oversight.teams"), impact.teams] as const,
                    [tr("oversight.missingTeams"), impact.unowned] as const,
                  ]
                    .filter(([, n]) => n > 0)
                    .map(([label, n]) => `${label} · ${n}`)
                    .join(" · ") || tr("oversight.nothingToReview")}
                </span>
                <span className="text-sm text-muted">{tr("oversight.dryNote")}</span>
                {impact.review.length > 0 && (
                  <details>
                    <summary className="cursor-pointer">{tr("oversight.serviceRisk")}</summary>
                    {review.controls}
                    {review.items.map((a) => (
                      <div key={a.key} className="border-b border-hair py-1 text-sm">
                        {a.key} · {a.name} · {a.team || tr("oversight.noOwner")} · {tr("oversight.plans")} {a.plans}
                      </div>
                    ))}
                  </details>
                )}
              </div>
              {impact.transitions.length > 0 && (
                <ul className="m-0 flex list-none flex-col gap-1 p-0">
                  {impact.transitions.map((t) => (
                    <li key={t.from + t.to} className="text-[12.5px]">
                      {STATUS_NAME[t.from as Status] ?? t.from} → <strong>{STATUS_NAME[t.to as Status] ?? t.to}</strong>
                      :{" "}
                      <Trans
                        k="governance.pipelinepolicy.appl_serv"
                        slots={{
                          apps: <span className="tabular">{t.apps}</span>,
                          services: <span className="tabular">{t.services}</span>,
                        }}
                      />
                    </li>
                  ))}
                </ul>
              )}
              {impact.items.length > 0 && (
                <details>
                  <summary className="cursor-pointer text-[12.5px] text-muted">
                    {tr("governance.pipelinepolicy.elenco", { length: impact.items.length })})
                  </summary>
                  {changed.controls}
                  <ul className="m-0 mt-1 flex list-none flex-col p-0">
                    {changed.items.map((i) => (
                      <li key={i.kind + i.id} className="border-b border-hair py-1 text-[12.5px]">
                        <span className="font-medium">{i.name}</span>{" "}
                        <span className="text-muted">
                          {i.kind === "service"
                            ? tr("governance.pipelinepolicy.service_of", { of: i.of ?? "" })
                            : i.key}
                        </span>
                        <span className="block text-muted">
                          {STATUS_NAME[i.from as Status] ?? i.from} → {STATUS_NAME[i.to as Status] ?? i.to}
                        </span>
                      </li>
                    ))}
                  </ul>
                </details>
              )}
              <ChangeList changes={impact.changes} title={tr("governance.pipelinepolicy.policy_changes")} />
            </>
          )}
        </div>
      )}
    </section>
  );
}

export function ChangeList({ changes, title }: { changes: Change[]; title: string }) {
  if (changes.length === 0) return null;
  return (
    <div className="flex flex-col gap-1.5">
      <span className="label text-muted">{title}</span>
      <ul className="m-0 flex list-none flex-col p-0">
        {changes.map((c, i) => (
          <li key={i} className="border-b border-hair py-1.5 text-[12.5px]">
            {c.text}
            {c.stricter !== undefined && (
              <span className={`ml-1.5 text-[11.5px] font-semibold ${c.stricter ? "text-fg" : "text-muted"}`}>
                {c.stricter ? tr("governance.pipelinepolicy.stricter") : tr("governance.pipelinepolicy.softer")}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

// ---------------------------------------------------------------------
// Versioni

function VersionsTab({ state }: { state: PolicyState }) {
  const history = useHistoryPage(state.version);
  const versions = useQuery({
    queryKey: ["pol-versions", state.version, history.params],
    queryFn: () => polApi.versions(history.params),
    enabled: state.configured,
  });
  const vs = versions.data?.items ?? [];
  const [to, setTo] = useState(state.version);
  // Le versioni sono consecutive e immutabili. Anche l'ultima della
  // pagina si confronta con la precedente nella pagina successiva.
  const prev = Math.max(0, to - 1);
  const [from, setFrom] = useState<number | null>(null);
  const f = from ?? prev;
  const diff = useQuery({ queryKey: ["pol-diff", f, to], queryFn: () => polApi.diff(f, to), enabled: to > 0 });
  if (!state.configured)
    return <p className="m-0 text-muted">{tr("governance.pipelinepolicy.no_version_saved_the_first")}</p>;
  return (
    <div className="grid grid-cols-1 gap-8 md:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
      <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.pipelinepolicy.storico")}>
        <SectionTitle>{tr("governance.pipelinepolicy.storico")}</SectionTitle>
        <ErrorNote error={versions.error} />
        {history.controls(versions.data?.page.total, versions.isFetching)}
        <ul className="m-0 flex list-none flex-col p-0">
          {vs.map((v) => (
            <li key={v.version} className={`border-b border-hair py-2 ${v.version === to ? "bg-sel" : ""}`}>
              <button
                type="button"
                className="flex w-full flex-col items-start gap-0.5 bg-transparent p-1 text-left"
                onClick={() => {
                  setTo(v.version);
                  setFrom(null);
                }}
                aria-pressed={v.version === to}
              >
                <span>
                  <span className="font-mono font-semibold tabular">v{v.version}</span>
                  {v.version === state.version && (
                    <span className="ml-2 border border-accent px-1 text-[11px] font-semibold text-accent">
                      {tr("governance.pipelinepolicy.corrente")}
                    </span>
                  )}
                  <span className="ml-2 text-[12.5px] text-muted">
                    {fmtDateTime(v.created_at)}
                    {v.created_by ? ` · ${v.created_by}` : ""}
                  </span>
                </span>
                {v.note && <span className="text-[12.5px]">{v.note}</span>}
              </button>
            </li>
          ))}
        </ul>
      </section>
      <section className="flex min-w-0 flex-col gap-3" aria-label={tr("governance.pipelinepolicy.differences")}>
        <SectionTitle>
          {to > 0
            ? tr("governance.pipelinepolicy.version_differences", { to })
            : tr("governance.pipelinepolicy.differences")}
        </SectionTitle>
        {to > 0 && (
          <label className="flex max-w-xs items-center gap-2">
            <span className="whitespace-nowrap text-muted">{tr("governance.pipelinepolicy.compared_to")}</span>
            <Select className="field" value={f} onChange={(e) => setFrom(Number(e.target.value))}>
              <option value={0}>{tr("governance.pipelinepolicy.none_all_is_new")}</option>
              {[...new Set([prev, f, ...vs.map((v) => v.version)])]
                .filter((n) => n > 0 && n < to)
                .sort((a, b) => b - a)
                .map((version) => (
                  <option key={version} value={version}>
                    {tr("governance.pipelinepolicy.versione", { version })}
                  </option>
                ))}
            </Select>
          </label>
        )}
        <ErrorNote error={diff.error} />
        {diff.data && diff.data.changes.length === 0 && (
          <p className="m-0 text-muted">{tr("governance.pipelinepolicy.no_difference")}</p>
        )}
        {diff.data && (
          <ChangeList
            changes={diff.data.changes}
            title={
              diff.data.changes.length === 1
                ? tr("governance.pipelinepolicy.1_edit")
                : tr("governance.pipelinepolicy.modifiche", { length: diff.data.changes.length })
            }
          />
        )}
        {state.can_edit && to > 0 && to !== state.version && (
          <div>
            <Link to="/settings/devsecops/policy" search={{ tab: "matrix", from: to }} className="btn no-underline">
              {tr("governance.pipelinepolicy.restore_in_matrix")}
            </Link>
          </div>
        )}
      </section>
    </div>
  );
}

// ---------------------------------------------------------------------
// Adozione: i template che Regia propone ai repository

const EMPTY_SPEC: AdoptionSpec = { templates: [] };

function AdoptionTab({ state }: { state: PolicyState }) {
  const profiles = useQuery({ queryKey: ["pol-profiles"], queryFn: polApi.profiles });
  const [sel, setSel] = useState<string>("");
  if (profiles.error instanceof ApiError && profiles.error.status === 403) {
    return <p className="m-0 text-muted">{tr("governance.pipelinepolicy.need_admin_permission_for")}</p>;
  }
  const items = profiles.data?.items ?? [];
  const cur =
    items.find((p) => p.id === sel) ?? items.find((p) => (p.definition as { adoption?: unknown }).adoption) ?? items[0];
  return (
    <div className="flex flex-col gap-5">
      <p className="m-0 max-w-3xl text-muted">
        <Trans
          k="governance.pipelinepolicy.regia_does_not_know_the_content_of"
          slots={{
            workflows: <strong className="text-fg">{tr("governance.pipelinepolicy.reusable_workflows")}</strong>,
          }}
        />
      </p>
      <ErrorNote error={profiles.error} />
      {profiles.data && items.length === 0 && (
        <p className="m-0">
          <Trans
            k="governance.pipelinepolicy.there_is_no_profile_of"
            slots={{
              link: (
                <Link to="/settings/integrations/github" search={{ tab: "profiles" }}>
                  {tr("governance.pipelinepolicy.github_configuration_pipeline_profiles")}
                </Link>
              ),
            }}
          />
        </p>
      )}
      {cur && (
        <>
          {items.length > 1 && (
            <label className="flex max-w-sm flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.profilo")}</span>
              <Select className="field" value={cur.id} onChange={(e) => setSel(e.target.value)}>
                {items.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </label>
          )}
          <AdoptionEditor key={cur.id + ":" + cur.version} profile={cur} controls={state.definition.controls} />
        </>
      )}
    </div>
  );
}

function AdoptionEditor({ profile, controls }: { profile: ProfileItem; controls: Control[] }) {
  const qc = useQueryClient();
  const initial = ((profile.definition as { adoption?: AdoptionSpec }).adoption ?? EMPTY_SPEC) as AdoptionSpec;
  const [spec, setSpec] = useState<AdoptionSpec>(() => structuredClone(initial));
  const [withText, setWithText] = useState<string[]>(() =>
    initial.templates.map((t) =>
      Object.entries(t.with ?? {})
        .map(([k, v]) => `${k}=${v}`)
        .join("\n"),
    ),
  );
  const edit = (fn: (s: AdoptionSpec) => void) =>
    setSpec((s) => {
      const n = structuredClone(s);
      fn(n);
      return n;
    });
  const dirty = JSON.stringify(spec) !== JSON.stringify(initial);
  const save = useMutation({
    mutationFn: () => {
      const clean: AdoptionSpec = structuredClone(spec);
      clean.templates = clean.templates.map((t, i) => ({
        ...t,
        with: Object.fromEntries(
          (withText[i] ?? "")
            .split("\n")
            .map((l) => l.trim())
            .filter((l) => l.includes("="))
            .map((l) => [l.slice(0, l.indexOf("=")).trim(), l.slice(l.indexOf("=") + 1).trim()]),
        ),
      }));
      return polApi.saveProfile(
        profile.id,
        profile.name,
        { ...profile.definition, adoption: clean },
        tr("governance.pipelinepolicy.adoption_template"),
      );
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["pol-profiles"] });
      qc.invalidateQueries({ queryKey: ["pol-adoption"] });
    },
  });
  const add = () => {
    edit((s) => {
      let n = s.templates.length + 1;
      while (s.templates.some((t) => t.key === `template_${n}`)) n++;
      s.templates.push({
        key: `template_${n}`,
        name: tr("governance.pipelinepolicy.new_template"),
        uses: "",
        default: s.templates.length === 0,
      });
    });
    setWithText((w) => [...w, ""]);
  };
  const others = (i: number) => spec.templates.filter((_, j) => j !== i);
  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <section className="flex flex-col gap-3">
        <SectionTitle>{tr("governance.pipelinepolicy.generated_files")}</SectionTitle>
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.pipelinepolicy.workflow")}</span>
            <input
              className="field font-mono"
              placeholder=".github/workflows/regia-pipeline.yml"
              value={spec.workflow_path ?? ""}
              onChange={(e) => edit((s) => void (s.workflow_path = e.target.value || undefined))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.pipelinepolicy.controls_file")}</span>
            <input
              className="field font-mono"
              placeholder=".github/pipeline.yml"
              value={spec.config_path ?? ""}
              onChange={(e) => edit((s) => void (s.config_path = e.target.value || undefined))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.pipelinepolicy.control_keys_in_file")}</span>
            <input
              className="field font-mono"
              /* i18n-ok: chiave del file di configurazione */ placeholder="checks"
              value={spec.config_key ?? ""}
              onChange={(e) => edit((s) => void (s.config_key = e.target.value || undefined))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.pipelinepolicy.branches_that_start_the_workflow")}</span>
            <input
              className="field font-mono"
              placeholder={tr("governance.pipelinepolicy.default_branch")}
              value={(spec.branches ?? []).join(", ")}
              onChange={(e) =>
                edit(
                  (s) =>
                    void (s.branches = e.target.value
                      .split(",")
                      .map((x) => x.trim())
                      .filter(Boolean)),
                )
              }
            />
          </label>
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <SectionTitle>{tr("governance.pipelinepolicy.parameters_asked_in_procedure")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.pipelinepolicy.used_in_template_values", {
            example: getLang() === "en" ? "{name}" : "{nome}",
            available: "{application}, {service}, {repository}, {default_branch}",
          })}
        </p>
        {(spec.params ?? []).map((p, i) => (
          <div
            key={i}
            className="grid grid-cols-1 gap-2 border-b border-hair pb-3 md:grid-cols-[1fr_1.2fr_1fr_1.4fr_auto] md:items-end"
          >
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.compliance.nome")}</span>
              <input
                className="field font-mono"
                value={p.key}
                onChange={(e) => edit((s) => void (s.params![i]!.key = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.etichetta")}</span>
              <input
                className="field"
                value={p.label}
                onChange={(e) => edit((s) => void (s.params![i]!.label = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.default")}</span>
              <input
                className="field"
                value={p.default ?? ""}
                onChange={(e) => edit((s) => void (s.params![i]!.default = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.options_commas")}</span>
              <input
                className="field"
                value={(p.options ?? []).join(", ")}
                onChange={(e) =>
                  edit(
                    (s) =>
                      void (s.params![i]!.options = e.target.value
                        .split(",")
                        .map((x) => x.trim())
                        .filter(Boolean)),
                  )
                }
              />
            </label>
            <button type="button" className="btn btn-danger" onClick={() => edit((s) => void s.params!.splice(i, 1))}>
              {tr("governance.pipelinepolicy.drop")}
            </button>
          </div>
        ))}
        <div>
          <button
            type="button"
            className="btn"
            onClick={() => edit((s) => void (s.params = [...(s.params ?? []), { key: "stack", label: "Stack" }]))}
          >
            {tr("governance.pipelinepolicy.add_a_parameter")}
          </button>
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <SectionTitle>{tr("governance.pipelineadherence.template")}</SectionTitle>
        {spec.templates.length === 0 && (
          <p className="m-0 text-muted">{tr("governance.pipelinepolicy.no_template_add_the_first")}</p>
        )}
        {spec.templates.map((t, i) => (
          <fieldset key={i} className="m-0 flex flex-col gap-3 border border-hair p-3">
            <legend className="px-1 font-semibold">{t.name || tr("governance.pipelineadherence.template")}</legend>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-[1fr_1fr]">
              <label className="flex flex-col gap-1">
                <span className="label">{tr("governance.compliance.nome")}</span>
                <input
                  className="field"
                  value={t.name}
                  onChange={(e) => edit((s) => void (s.templates[i]!.name = e.target.value))}
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("governance.pipelinepolicy.job_name_key")}</span>
                <input
                  className="field font-mono"
                  value={t.key}
                  onChange={(e) => edit((s) => void (s.templates[i]!.key = e.target.value))}
                />
              </label>
            </div>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.workflow_reusable_uses")}</span>
              <input
                className="field font-mono"
                placeholder="organizzazione/repository/.github/workflows/ci.yml@v1"
                value={t.uses}
                onChange={(e) => edit((s) => void (s.templates[i]!.uses = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.risks.descrizione")}</span>
              <input
                className="field"
                value={t.description ?? ""}
                onChange={(e) => edit((s) => void (s.templates[i]!.description = e.target.value))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{tr("governance.pipelinepolicy.parameters_passed_to_template_one")}</span>
              <textarea
                className="field min-h-[72px] font-mono text-[12.5px]"
                value={withText[i] ?? ""}
                onChange={(e) => setWithText((w) => w.map((x, j) => (j === i ? e.target.value : x)))}
              />
            </label>
            <Chips
              label={tr("governance.pipelinepolicy.controls_it_runs")}
              options={controls.map((c): [string, string] => [c.key, c.name])}
              value={t.controls ?? []}
              onChange={(v) => edit((s) => void (s.templates[i]!.controls = v))}
            />
            {others(i).length > 0 && (
              <Chips
                label={tr("governance.pipelinepolicy.dipende_da")}
                options={others(i).map((o): [string, string] => [o.key, o.name])}
                value={t.needs ?? []}
                onChange={(v) => edit((s) => void (s.templates[i]!.needs = v))}
              />
            )}
            <div className="flex flex-wrap items-center gap-5">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={!!t.default}
                  onChange={(e) => edit((s) => void (s.templates[i]!.default = e.target.checked))}
                />{" "}
                {tr("governance.pipelinepolicy.preselected")}
              </label>
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={!!t.inherit_secrets}
                  onChange={(e) => edit((s) => void (s.templates[i]!.inherit_secrets = e.target.checked))}
                />{" "}
                {tr("governance.pipelinepolicy.pass_repository_secrets")}
              </label>
              <button
                type="button"
                className="btn btn-danger ml-auto"
                onClick={() => {
                  edit((s) => void s.templates.splice(i, 1));
                  setWithText((w) => w.filter((_, j) => j !== i));
                }}
              >
                {tr("governance.pipelinepolicy.drop_template")}
              </button>
            </div>
          </fieldset>
        ))}
        <div>
          <button type="button" className="btn" onClick={add}>
            {tr("governance.pipelinepolicy.add_a_template")}
          </button>
        </div>
      </section>

      <PolicyError error={save.error} />
      <div className="flex flex-wrap items-center gap-3 border-t-2 border-rule pt-4">
        <button className="btn btn-primary" disabled={!dirty || save.isPending}>
          {save.isPending ? tr("governance.pipelinepolicy.salvo") : tr("governance.pipelinepolicy.save_in_profile")}
        </button>
        {save.isSuccess && !dirty && (
          <span className="text-ok">{tr("governance.pipelinepolicy.saved_new_profile_version")}</span>
        )}
        <span className="text-[12.5px] text-muted">
          {tr("governance.pipelinepolicy.profile_version", { name: profile.name, version: profile.version })}
        </span>
      </div>
    </form>
  );
}
