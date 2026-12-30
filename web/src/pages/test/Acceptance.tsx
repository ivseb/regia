// Accettazione del business sui test: criteri di uscita riga per riga, stato della firma e richiesta nel ciclo;
// tipo e progetto nel dialogo del ciclo; matrice di tracciabilità (scheda del progetto e riepilogo da firmare).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { Dialog } from "../../components/work-ui";
import {
  CYCLE_KINDS,
  testingApi,
  type CycleInput,
  type CycleView,
  type ExitCriteria,
  type ExitResult,
  type TraceRow,
} from "../../api/testingApi";

/** Nome del tipo di ciclo; «senza tipo» per i cicli importati o di prima. */
export function kindName(t: (k: Key) => string, kind: string | null | undefined): string {
  return kind ? t(`test.kind.${kind}` as Key) : t("test.kind.none" as Key);
}

/** Una riga per criterio, con la frase già scritta dal server e l'esito. */
export function ExitLines({ exit }: { exit: ExitResult }) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-col p-0" data-testid="criteri-uscita">
      {exit.lines.map((l) => (
        <li
          key={l.key}
          className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5"
          data-testid={`criterio-${l.key}`}
        >
          <span className={`w-24 shrink-0 text-[12px] font-semibold ${l.ok ? "text-ok" : "text-danger"}`}>
            {l.ok ? t("test.exit.ok") : t("test.exit.no")}
          </span>
          <span className="min-w-0 flex-1 break-words text-[13.5px]">{l.text}</span>
          {!l.ok && l.items.length > 0 && (
            <span className="basis-full pl-[6.75rem] font-mono text-[11.5px] text-muted">{l.items.join(", ")}</span>
          )}
        </li>
      ))}
    </ul>
  );
}

/**
 * La frase d'insieme dei criteri. «Soddisfatti» da solo, con un caso fallito, uno da eseguire o
 * l'accettazione respinta, sembrava contraddire la pagina: si dice cosa resta
 * dentro le soglie tollerate.
 */
function ExitSummary({ d }: { d: CycleView }) {
  const t = useT();
  if (!d.exit) return null;
  if (!d.exit.met) return <p className="m-0 text-[13px] font-semibold text-muted">{t("test.exit.unmet")}</p>;
  const c = d.counts;
  const left: string[] = [];
  if (c.failed > 0) left.push(t("test.exit.left.failed", { count: c.failed }));
  if (c.blocked > 0) left.push(t("test.exit.left.blocked", { count: c.blocked }));
  const notRun = c.no_run + c.not_completed;
  if (notRun > 0) left.push(t("test.exit.left.notRun", { count: notRun }));
  const rejected = d.kind === "acceptance" && d.acceptance?.status === "rejected";
  if (left.length === 0 && !rejected)
    return <p className="m-0 text-[13px] font-semibold text-ok">{t("test.exit.met")}</p>;
  return (
    <p className="m-0 text-[13px]" data-testid="criteri-sintesi">
      <span className="font-semibold">{t("test.exit.metWithin")}</span>{" "}
      {left.length > 0 && t("test.exit.leftList", { list: left.join(", ") })}
      {rejected && <> {t("test.exit.butRejected")}</>}
    </p>
  );
}

/** Stato dell'accettazione e criteri di uscita, nella pagina del ciclo. */
export function AcceptanceBlock({ d }: { d: CycleView }) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [asked, setAsked] = useState(false);
  const request = useSingleSubmission({
    mutationFn: () => testingApi.requestAcceptance(d.id),
    onSuccess: (r) => {
      setAsked(true);
      qc.setQueryData(["testing", "cycle", d.id], r);
      void qc.invalidateQueries({ queryKey: ["testing", "cycles"] });
    },
  });
  if (d.origin !== "native") return null;
  const a = d.acceptance;
  const isAcc = d.kind === "acceptance";
  const changed = d.items.filter((it) => it.tested_revision && it.revision && it.tested_revision !== it.revision);
  const states = [...new Set(d.items.map((it) => it.case_state).filter(Boolean))];
  return (
    <section
      className="flex flex-col gap-3 border border-rule p-3"
      aria-label={t("test.exit.title")}
      data-testid="acceptance"
    >
      <SectionTitle
        aside={
          d.can.edit && d.status === "open" ? (
            <button type="button" className="text-[12px] text-accent underline" onClick={() => setEditing(true)}>
              {t("test.exit.edit")}
            </button>
          ) : undefined
        }
      >
        {t("test.exit.title")}
      </SectionTitle>
      {d.exit && (
        <>
          <p className="m-0 text-[12.5px] text-muted">{t("test.exit.intro")}</p>
          <ExitLines exit={d.exit} />
          <ExitSummary d={d} />
        </>
      )}
      {isAcc && a && (
        <div className="flex flex-col gap-2 border-t border-hair pt-3" data-testid="accettazione-stato">
          <span className="label">{t("test.acc.title")}</span>
          <span className="text-[14px] font-semibold" data-testid="accettazione-esito">
            {t(`test.acc.status.${a.status}` as Key)}
          </span>
          {a.status === "signed" && a.signed_by && (
            <span className="text-[13px]">{t("test.acc.signedBy", { who: a.signed_by, day: date(a.signed_at) })}</span>
          )}
          {a.note && <span className="text-[13px]">{t("test.acc.note", { note: a.note })}</span>}
          {a.status === "rejected" && <span className="text-[12.5px] text-muted">{t("test.acc.rejectedHint")}</span>}
          {a.status === "signed" && <span className="text-[12.5px] text-muted">{t("test.acc.lapseHint")}</span>}
          {asked && a.status === "requested" && (
            <span role="status" className="text-[13px] text-ok">
              {t("test.acc.requested")}
            </span>
          )}
          {isAcc && d.items.length > 0 && (
            <details className="max-w-3xl break-words text-[14px]" data-testid="revisioni-collaudo">
              <summary className="cursor-pointer py-2 font-semibold">
                {t("testing.qa.revisions")} · {states.join(", ") || t("testing.qa.unknownState")}
                {changed.length > 0 && (
                  <span className="text-flag"> · {t("testing.qa.toCheck", { n: changed.length })}</span>
                )}
              </summary>
              <p className="my-1">{t("testing.qa.revisionsNote")}</p>
              <ul className="max-h-64 list-none overflow-y-auto p-0">
                {d.items.map((it) => (
                  <li key={it.id} className="border-t border-hair py-2">
                    <b>
                      {it.case_key} · {it.case_title}
                    </b>{" "}
                    {it.variant} · {it.case_state || t("testing.qa.unknownState")}
                    {it.tested_revision ? <> · {t("testing.qa.tested", { n: it.tested_revision })}</> : null}
                    {it.tested_revision && it.revision && it.tested_revision !== it.revision ? (
                      <strong className="block text-flag">{t("testing.qa.changed", { n: it.revision })}</strong>
                    ) : null}
                  </li>
                ))}
              </ul>
            </details>
          )}
          {a.can_request && (
            <button
              type="button"
              className="btn btn-primary min-h-[44px] self-start"
              disabled={request.isPending}
              onClick={() => request.mutate()}
            >
              {t("test.acc.request")}
            </button>
          )}
          {!a.can_request && a.why && ["kind", "project", "permission", "empty", "requested"].includes(a.why) && (
            <span className="text-[12.5px] text-muted">{t(`test.acc.why.${a.why}` as Key)}</span>
          )}
          {a.step_id && (
            <Link to="/portal/signature/$step" params={{ step: a.step_id }} className="btn self-start no-underline">
              {t("test.acc.sign")}
            </Link>
          )}
          <ErrorNote error={request.error} />
        </div>
      )}
      {editing && <ExitDialog d={d} onClose={() => setEditing(false)} />}
    </section>
  );
}

const num = (s: string): number | undefined => (s.trim() === "" ? undefined : Math.max(0, Math.floor(Number(s))));

/** Criteri di uscita propri del ciclo: i campi lasciati vuoti seguono il predefinito del tipo. */
function ExitDialog({ d, onClose }: { d: CycleView; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const c = d.exit_criteria ?? {};
  const [v, setV] = useState({
    pct: c.min_executed_pct?.toString() ?? "",
    failed: c.max_failed?.toString() ?? "",
    blocked: c.max_blocked?.toString() ?? "",
    crit: c.max_open_defects?.critical?.toString() ?? "",
    high: c.max_open_defects?.high?.toString() ?? "",
    med: c.max_open_defects?.medium?.toString() ?? "",
    req: c.requirements_covered === undefined ? "" : c.requirements_covered ? "yes" : "no",
  });
  const set = (k: keyof typeof v, x: string) => setV((o) => ({ ...o, [k]: x }));
  const build = (): ExitCriteria => {
    const out: ExitCriteria = {};
    const p = num(v.pct);
    if (p !== undefined) out.min_executed_pct = Math.min(100, p);
    if (num(v.failed) !== undefined) out.max_failed = num(v.failed);
    if (num(v.blocked) !== undefined) out.max_blocked = num(v.blocked);
    const dl = { critical: num(v.crit), high: num(v.high), medium: num(v.med) };
    if (Object.values(dl).some((x) => x !== undefined)) out.max_open_defects = dl;
    if (v.req) out.requirements_covered = v.req === "yes";
    return out;
  };
  const m = useSingleSubmission({
    mutationFn: (criteria: ExitCriteria) => testingApi.updateCycle(d.id, { exit_criteria: criteria } as CycleInput),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "cycle", d.id], r);
      onClose();
    },
  });
  const f = (k: keyof typeof v, label: string) => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <input
        className="field"
        type="number"
        min={0}
        inputMode="numeric"
        value={v[k]}
        placeholder={t("test.exit.default")}
        onChange={(e) => set(k, e.target.value)}
      />
    </label>
  );
  return (
    <Dialog title={t("test.exit.editTitle")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate(build());
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{t("test.exit.editHint")}</p>
        <div className="grid gap-3 md:grid-cols-2">
          {f("pct", t("test.exit.minExecuted"))}
          {f("failed", t("test.exit.maxFailed"))}
          {f("blocked", t("test.exit.maxBlocked"))}
          {f("crit", t("test.exit.defectsCritical"))}
          {f("high", t("test.exit.defectsHigh"))}
          {f("med", t("test.exit.defectsMedium"))}
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{t("test.exit.requirements")}</span>
          <Select className="field" value={v.req} onChange={(e) => set("req", e.target.value)}>
            <option value="">{t("test.exit.default")}</option>
            <option value="yes">{t("test.exit.ok")}</option>
            <option value="no">{t("test.exit.no")}</option>
          </Select>
        </label>
        <ErrorNote error={m.error} />
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending}>
            {t("testing.common.save")}
          </button>
          <button type="button" className="btn min-h-[44px]" disabled={m.isPending} onClick={() => m.mutate({})}>
            {t("test.exit.reset")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Tipo e progetto del ciclo, nel dialogo del ciclo. */
export function KindProjectFields({
  f,
  set,
  cycle,
}: {
  f: CycleInput;
  set: (k: "kind" | "project", v: string) => void;
  cycle?: CycleView;
}) {
  const t = useT();
  const locked = cycle?.acceptance?.status === "requested" || cycle?.acceptance?.status === "signed";
  const sug = cycle?.suggested_project;
  return (
    <>
      <label className="flex flex-col gap-1">
        <span className="label">{t("test.kind.label")}</span>
        <Select className="field" value={f.kind ?? ""} disabled={locked} onChange={(e) => set("kind", e.target.value)}>
          <option value="">{t("test.kind.none")}</option>
          {CYCLE_KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`test.kind.${k}` as Key)}
            </option>
          ))}
        </Select>
        <span className="text-[12px] text-muted">{t("test.kind.hint")}</span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("test.project.label")}</span>
        <EntitySelect
          kind="element"
          types={["project"]}
          className="field"
          noneLabel={t("test.project.none")}
          placeholder={t("test.project.search")}
          hints={cycle?.project ? { [cycle.project.id]: `${cycle.project.key} ${cycle.project.title}` } : undefined}
          value={f.project ?? ""}
          onChange={(v) => set("project", v)}
        />
        <span className="text-[12px] text-muted">{t("test.project.hint")}</span>
        {sug && !f.project && (
          <span className="flex flex-wrap items-center gap-2 text-[12.5px]">
            {t("test.project.suggested", { title: `${sug.key} ${sug.title}` })}
            <button type="button" className="text-accent underline" onClick={() => set("project", sug.id)}>
              {t("test.project.useSuggested")}
            </button>
          </span>
        )}
      </label>
    </>
  );
}

/** La matrice: una riga per elemento, con i casi che lo provano e l'esito per tipo di ciclo. */
const TRACE_ROWS = 30;

export function TraceTable({ rows, kinds, links = true }: { rows: TraceRow[]; kinds: string[]; links?: boolean }) {
  const t = useT();
  const key = (r: { key: string; title: string }) =>
    links ? (
      <Link
        to="/e/$key"
        params={{ key: r.key }}
        className="font-mono text-[12px] text-accent no-underline hover:underline"
      >
        {r.key}
      </Link>
    ) : (
      <span className="font-mono text-[12px] text-muted">{r.key}</span>
    );
  // Un progetto grande ha centinaia di righe: se ne vedono trenta (i non coperti in cima), le altre a richiesta.
  const [all, setAll] = useState(false);
  const outcome = (o: string | undefined) => (o ? t(`test.casi.${o}` as Key) : "—");
  if (rows.length === 0) return null;
  const shown = all || rows.length <= TRACE_ROWS + 5 ? rows : rows.slice(0, TRACE_ROWS);
  return (
    <>
      <ul className="m-0 flex list-none flex-col p-0" data-testid="matrice">
        {shown.map((r) => (
          <li
            key={r.element.key}
            className={`grid gap-x-4 gap-y-1 border-b border-hair py-2 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_auto] ${r.covered || r.verification_method ? "" : "border-l-[3px] border-l-flag pl-2"}`}
            data-testid={`matrice-${r.element.key}`}
            data-covered={r.covered}
          >
            <span className="flex min-w-0 flex-col">
              <span className="flex flex-wrap items-baseline gap-2">
                {key(r.element)}
                <span className="min-w-0 break-words">{r.element.title}</span>
              </span>
              <span className="text-[12px] text-muted">
                {r.type_name}
                {r.source_key && ` · ${r.source_key}`}
                {r.verification_method && ` · ${t(`traceability.metodo.${r.verification_method}`)}`}
                {r.business && r.business.key !== r.element.key && ` · ${r.business.key} ${r.business.title}`}
              </span>
            </span>
            <span className="flex min-w-0 flex-col text-[12.5px]">
              {(r.cases ?? []).length === 0 ? (
                r.verification_method ? (
                  <span className="text-muted">{t("traceability.senza")}</span>
                ) : (
                  <span className="font-semibold text-flag">{t("traceability.notCovered")}</span>
                )
              ) : (
                (r.cases ?? []).map((c) => (
                  <span key={c.key} className="break-words">
                    <span className="font-mono text-[11.5px] text-muted">{c.key}</span> {c.title}
                  </span>
                ))
              )}
              {(r.open_defects ?? []).length > 0 && (
                <span className="text-danger">
                  {t("traceability.defects", { list: r.open_defects.map((x) => x.key).join(", ") })}
                </span>
              )}
            </span>
            <span className="flex flex-wrap gap-x-4 gap-y-0.5 text-[12px]">
              {kinds.map((k) => (
                <span key={k} className="flex flex-col">
                  <span className="text-muted">{t(`test.kind.${k}` as Key)}</span>
                  <span
                    className={
                      r.outcomes?.[k] === "failed" || r.outcomes?.[k] === "blocked" ? "font-semibold text-danger" : ""
                    }
                  >
                    {outcome(r.outcomes?.[k])}
                  </span>
                </span>
              ))}
            </span>
          </li>
        ))}
      </ul>
      {shown.length < rows.length && (
        <button type="button" className="btn self-start" onClick={() => setAll(true)} data-testid="matrice-tutte">
          {t("traceability.showAllF", { count: rows.length })}
        </button>
      )}
    </>
  );
}

/** Scheda «Tracciabilità» del progetto: i requisiti con i casi che li provano; i non coperti in cima; scarica CSV. */
export function TraceabilityTab({ refKey }: { refKey: string }) {
  const t = useT();
  const [term, setTerm] = useState("");
  const [uncovered, setUncovered] = useState(false);
  const [defects, setDefects] = useState(false);
  const q = useQuery({
    queryKey: ["testing", "traceability", refKey, uncovered, defects],
    queryFn: () => testingApi.traceability(refKey, { uncovered, defects }),
  });
  const m = q.data;
  const needle = term.trim().toLowerCase();
  const shown = (m?.rows ?? []).filter(
    (r) =>
      !needle ||
      [r.element.key, r.element.title, r.source_key, r.type_name, r.verification_method, ...r.cases.map((c) => c.key)]
        .join(" ")
        .toLowerCase()
        .includes(needle),
  );
  const req = shown.filter((r) => r.type === "requirement").length;
  // Senza requisiti né lavoro non c'è niente da cercare o da contare.
  if (m && !uncovered && !defects && m.rows.length === 0)
    return (
      <p className="m-0 text-muted" data-testid="tracciabilita">
        {t("traceability.vuota")}
      </p>
    );
  return (
    <section className="flex flex-col gap-3" aria-label={t("traceability.title")} data-testid="tracciabilita">
      <p className="m-0 max-w-3xl text-[13.5px] text-muted">{t("traceability.intro")}</p>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
        <label className="flex items-center gap-2 text-[13px]">
          <input
            className="field min-w-0 max-w-full sm:w-72"
            type="search"
            value={term}
            onChange={(e) => setTerm(e.target.value)}
            aria-label={t("traceability.cerca")}
            placeholder={t("traceability.cerca")}
          />
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          <input type="checkbox" checked={uncovered} onChange={(e) => setUncovered(e.target.checked)} />
          {t("traceability.onlyUncovered")}
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          <input type="checkbox" checked={defects} onChange={(e) => setDefects(e.target.checked)} />
          {t("traceability.onlyDefects")}
        </label>
        <a className="btn no-underline" href={testingApi.traceabilityCsv(refKey)} download data-testid="matrice-csv">
          {t("traceability.intero")}
        </a>
      </div>
      {q.isPending && <Loading />}
      <ErrorNote error={q.error} />
      {m && (
        <>
          {m.truncated && (
            <p className="m-0 text-flag" role="status">
              {t("traceability.parziale")}
            </p>
          )}
          <p className="m-0 text-[13px] tabular" data-testid="matrice-totali">
            {t("traceability.totals", {
              total: m.summary.total,
              uncovered: m.summary.uncovered,
              defects: m.summary.with_defects,
            })}
          </p>
          <strong aria-live="polite" className="text-[13px] tabular">
            {t("traceability.tipi", { req, work: shown.length - req })}
          </strong>
          {m.rows.length === 0 ? (
            <p className="m-0 text-muted">{t("traceability.vuota")}</p>
          ) : (
            <TraceTable key={refKey} rows={shown} kinds={m.kinds} />
          )}
        </>
      )}
    </section>
  );
}
