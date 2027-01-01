// Baseline e change request del progetto (passo 3),
// sotto il Gantt della scheda «Piano». La baseline è una versione immutabile del piano: la prima la
// fissa il PM, le successive nascono da una change request approvata. Quando una modifica porta una
// milestone o la fine oltre le tolleranze, la change request nasce da sola e va in approvazione
// (o resta da inviare, con il motivo, se l'approvazione non può partire). Passo 5: anche il budget oltre la
// tolleranza e le voci aggiunte o tolte dopo la baseline aprono la change request; quella in approvazione si
// ritira; le tolleranze del singolo progetto si cambiano qui.
import { parseAmount } from "../../lib/money";
import { MoneyInput } from "../../components/MoneyInput";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  projectKeys,
  projectsApi,
  type Baseline,
  type ChangeRequest,
  type Deviation,
  type ProjectPlan,
} from "../../api/projectsApi";
import { errorText } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date, euro } from "../../components/ui";
import { ItemLink } from "./shared";
import { ConfirmStep } from "../../components/ConfirmStep";
import { Lucchetto } from "../../components/Blocks";

export function BaselinePanel({ plan, refKey }: { plan: ProjectPlan; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const crs = useQuery({
    queryKey: projectKeys.changeRequests(refKey),
    queryFn: () => projectsApi.changeRequests(refKey),
  });
  const bls = useQuery({
    queryKey: projectKeys.baselines(refKey),
    queryFn: () => projectsApi.baselines(refKey),
    enabled: plan.baseline != null,
  });
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState("");
  const [asking, setAsking] = useState(false);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setErr(null);
    try {
      await fn();
      return true;
    } catch (e) {
      setErr(e);
      return false;
    } finally {
      await Promise.all([
        qc.invalidateQueries({ queryKey: projectKeys.plan(refKey) }),
        qc.invalidateQueries({ queryKey: projectKeys.changeRequests(refKey) }),
        qc.invalidateQueries({ queryKey: projectKeys.baselines(refKey) }),
        qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) }),
      ]);
      setBusy(false);
    }
  };

  const tol = plan.tolerance;
  const list = crs.data?.items ?? [];
  const open = list.some((c) => c.status === "draft" || c.status === "pending");
  const b = plan.baseline;
  return (
    <section className="flex flex-col gap-3" aria-label={t("projects.baseline.title")}>
      <SectionTitle>{t("projects.baseline.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {t("projects.baseline.tolerance", { days: tol.days, pct: tol.budget_pct })}
      </p>
      <ToleranceRow plan={plan} refKey={refKey} busy={busy} run={run} />
      {b ? (
        <>
          <p className="m-0" data-testid="baseline-corrente">
            {t("projects.baseline.current", {
              number: b.number,
              date: date(b.created_at),
              who: b.created_by ?? t("projects.common.none"),
            })}
          </p>
          {/* Lo stesso linguaggio dei campi bloccati per fase: date e stime cambiano con una change request. */}
          <p className="m-0 flex items-start gap-1.5 text-[12.5px] text-muted" data-testid="baseline-bloccata">
            <Lucchetto className="mt-[3px]" />
            <span>{t("blocks.baseline", { number: b.number })}</span>
          </p>
        </>
      ) : (
        // Si fissa un piano che c'è già, e lo fa chi pianifica: agli altri non serve sapere che manca.
        plan.can_edit &&
        plan.items.length > 0 && (
          <div className="flex flex-col gap-2">
            <p className="m-0">{t("projects.baseline.none")}</p>
            <div className="flex flex-wrap items-end gap-2">
              <label className="flex min-w-64 flex-1 flex-col gap-1">
                <span className="label">{t("projects.baseline.noteLabel")}</span>
                <input className="field" value={note} maxLength={2000} onChange={(e) => setNote(e.target.value)} />
              </label>
              <ConfirmStep
                testId="baseline-fissa"
                label={t("projects.baseline.set")}
                question={t("projects.governance.baseline.question")}
                confirmLabel={t("projects.governance.baseline.go")}
                disabled={busy}
                onConfirm={() =>
                  void run(() => projectsApi.createBaseline(refKey, note)).then((ok) => ok && setNote(""))
                }
              />
            </div>
          </div>
        )
      )}
      <ErrorNote error={err} />

      {list.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("projects.baseline.changeRequests")}>
          {list.map((c) => (
            <CRRow key={c.id} cr={c} busy={busy} run={run} />
          ))}
        </ul>
      )}
      <ErrorNote error={crs.error} />

      {b &&
        (plan.can_edit || plan.can_ask_change) &&
        !open &&
        (asking ? (
          <AskForm
            busy={busy}
            inForce={crs.data?.budget_in_force_cents ?? null}
            onCancel={() => setAsking(false)}
            onSubmit={(body) =>
              run(() => projectsApi.createChangeRequest(refKey, body)).then((ok) => ok && setAsking(false))
            }
          />
        ) : (
          <button className="btn touch-44 self-start" onClick={() => setAsking(true)}>
            {t("projects.baseline.ask")}
          </button>
        ))}

      {b && bls.data && bls.data.items.length > 0 && (
        <details className="text-[13px]">
          <summary className="cursor-pointer text-muted">
            {t("projects.baseline.history", { count: bls.data.items.length })}
          </summary>
          <ul className="m-0 mt-2 flex list-none flex-col p-0">
            {bls.data.items.map((x) => (
              <BaselineRow key={x.id} b={x} />
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}

function BaselineRow({ b }: { b: Baseline }) {
  const t = useT();
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5">
      <span className="font-semibold">{t("projects.baseline.number", { number: b.number })}</span>
      {b.current && <span className="text-[12px] font-semibold">{t("projects.baseline.inForce")}</span>}
      <span className="tabular text-muted">
        {t("projects.baseline.span", { from: date(b.start), to: date(b.end) })}
      </span>
      <span className="text-muted">
        {t("projects.baseline.by", { date: date(b.created_at), who: b.created_by ?? t("projects.common.none") })}
      </span>
      {b.change_request && <ItemLink itemKey={b.change_request.key} />}
      {b.from_budget && <span className="text-muted">{t("projects.baseline.fromBudget")}</span>}
      {b.note && <span className="basis-full text-muted">{b.note}</span>}
    </li>
  );
}

function CRRow({
  cr,
  busy,
  run,
}: {
  cr: ChangeRequest;
  busy: boolean;
  run: (fn: () => Promise<unknown>) => Promise<boolean>;
}) {
  const t = useT();
  const [reason, setReason] = useState("");
  const blocked = cr.blocked
    ? errorText(
        cr.blocked.code,
        String(cr.blocked.params?.detail ?? ""),
        cr.blocked.params as Record<string, string | number>,
      )
    : null;
  const tone = cr.status === "pending" || cr.status === "draft" ? "font-semibold" : "text-muted";
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2.5" data-testid="change-request">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
        <ItemLink itemKey={cr.key} />
        <span className="font-semibold">{cr.title}</span>
        <span className={`text-[12.5px] ${tone}`}>{t(`projects.baseline.status.${cr.status}`)}</span>
        <span className="text-[12px] text-muted">{t(`projects.baseline.origin.${cr.origin}`)}</span>
        <span className="ml-auto text-[12px] text-muted">{date(cr.created_at)}</span>
      </div>
      {cr.reason && (
        <p className="m-0 text-[13px]" data-testid="cr-motivo">
          <span className="label mr-1.5 text-muted">{t("projects.governance.cr.reason")}</span>
          {cr.reason}
        </p>
      )}
      <CRProposal cr={cr} />
      {cr.deviations.length > 0 && (
        <ul className="m-0 list-none p-0 text-[13px]">
          {cr.deviations.map((d) => (
            <li key={d.kind + d.id} className="flex flex-wrap gap-x-2" data-kind={d.kind}>
              <DeviationText d={d} />
            </li>
          ))}
        </ul>
      )}
      {cr.budget_pct != null && cr.budget_pct !== 0 && (
        <p className="m-0 text-[13px] text-muted">
          {t("projects.baseline.budgetVariance", { pct: cr.budget_pct > 0 ? `+${cr.budget_pct}` : `${cr.budget_pct}` })}
        </p>
      )}
      {cr.status === "approved" && cr.new_baseline != null && (
        <p className="m-0 text-[13px] text-muted">{t("projects.baseline.became", { number: cr.new_baseline })}</p>
      )}
      {cr.status === "draft" && blocked && (
        <p role="status" className="m-0 text-[13px] text-danger">
          {t("projects.baseline.blocked")} {blocked}
        </p>
      )}
      {cr.can_submit && (
        <div className="flex flex-wrap items-end gap-2">
          <label className="flex min-w-64 flex-1 flex-col gap-1">
            <span className="label">{t("projects.baseline.reasonLabel")}</span>
            <input
              className="field"
              value={reason}
              maxLength={4000}
              placeholder={cr.reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button
            className="btn btn-primary touch-44"
            disabled={busy}
            onClick={() => run(() => projectsApi.submitChangeRequest(cr.id, reason))}
          >
            {t("projects.baseline.submit")}
          </button>
          <button
            className="btn touch-44"
            disabled={busy}
            onClick={() => run(() => projectsApi.withdrawChangeRequest(cr.id))}
          >
            {t("projects.baseline.withdraw")}
          </button>
        </div>
      )}
      {cr.status === "pending" && cr.can_withdraw && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-[12.5px] text-muted">{t("projects.passo5.cr.pendingHelp")}</span>
          <button
            className="btn touch-44"
            disabled={busy}
            onClick={() =>
              window.confirm(t("projects.passo5.cr.withdrawConfirm")) &&
              void run(() => projectsApi.withdrawChangeRequest(cr.id))
            }
          >
            {t("projects.passo5.cr.withdrawPending")}
          </button>
        </div>
      )}
    </li>
  );
}

/** Uno scostamento della change request: date (milestone o fine), perimetro o budget. */
export function DeviationText({ d }: { d: Deviation }) {
  const t = useT();
  switch (d.kind) {
    case "scope_added":
    case "scope_removed":
      return (
        <>
          <span className="font-medium">{d.title || d.key}</span>
          <span className="text-muted">
            {t(`projects.passo5.scope.${d.kind === "scope_added" ? "added" : "removed"}`)}
          </span>
          {(d.kind === "scope_added" ? d.end : d.baseline_end) && (
            <span className="tabular text-muted">{date(d.kind === "scope_added" ? d.end : d.baseline_end)}</span>
          )}
        </>
      );
    case "budget":
      return (
        <>
          <span className="font-medium">{t("projects.passo5.cr.budget")}</span>
          <span className="tabular font-semibold text-danger">
            {t("projects.passo5.cr.budgetPct", { pct: d.pct != null && d.pct > 0 ? `+${d.pct}` : `${d.pct ?? 0}` })}
          </span>
        </>
      );
  }
  return (
    <>
      <span className="font-medium">{d.kind === "project" ? t("projects.baseline.projectEnd") : d.title}</span>
      <span className="tabular text-muted">
        {t("projects.baseline.deviation", { from: date(d.baseline_end), to: date(d.end) })}
      </span>
      <span className="tabular font-semibold text-danger">
        {t("projects.baseline.shift", { sign: "+", count: d.days })}
      </span>
    </>
  );
}

/**
 * Tolleranze del singolo progetto (passo 5): le vede chiunque legga il piano; le cambia chi governa il
 * progetto (PMO, sponsor, governo del portafoglio). Vuoto vuol dire quella del tenant.
 */
function ToleranceRow({
  plan,
  refKey,
  busy,
  run,
}: {
  plan: ProjectPlan;
  refKey: string;
  busy: boolean;
  run: (fn: () => Promise<unknown>) => Promise<boolean>;
}) {
  const t = useT();
  const own = plan.project_tolerance ?? { days: null, budget_pct: null };
  const [editing, setEditing] = useState(false);
  const [days, setDays] = useState(own.days == null ? "" : String(own.days));
  const [pct, setPct] = useState(own.budget_pct == null ? "" : String(own.budget_pct));
  const custom = own.days != null || own.budget_pct != null;
  if (!editing) {
    return (
      <p
        className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-muted"
        data-testid="tolleranze-progetto"
      >
        <span>{custom ? t("projects.passo5.tol.own") : t("projects.passo5.tol.tenant")}</span>
        {/* Il link solo a chi modifica il piano: chi ha la sola lettura (anche uno sponsor «Lettore») non lo vede. */}
        {plan.can_edit_tolerance && plan.can_edit && (
          <button type="button" className="btn btn-quiet px-0 text-[12.5px] underline" onClick={() => setEditing(true)}>
            {t("projects.passo5.tol.edit")}
          </button>
        )}
      </p>
    );
  }
  const num = (v: string) => (v.trim() === "" ? null : Number(v));
  return (
    <form
      className="flex flex-wrap items-end gap-3 border border-hair p-3"
      aria-label={t("projects.passo5.tol.title")}
      onSubmit={(e) => {
        e.preventDefault();
        void run(() => projectsApi.setTolerance(refKey, { days: num(days), budget_pct: num(pct) })).then(
          (ok) => ok && setEditing(false),
        );
      }}
    >
      <p className="m-0 basis-full text-[12.5px] text-muted">{t("projects.passo5.tol.help")}</p>
      <label className="flex flex-col gap-1">
        <span className="label">{t("projects.baseline.settings.days")}</span>
        <input
          className="field w-32"
          type="number"
          min={0}
          max={365}
          step={1}
          value={days}
          placeholder={t("projects.passo5.tol.inherit")}
          onChange={(e) => setDays(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("projects.baseline.settings.budget")}</span>
        <input
          className="field w-32"
          type="number"
          min={0}
          max={100}
          step={0.5}
          value={pct}
          placeholder={t("projects.passo5.tol.inherit")}
          onChange={(e) => setPct(e.target.value)}
        />
      </label>
      <button type="submit" className="btn btn-primary touch-44" disabled={busy}>
        {t("projects.passo5.tol.save")}
      </button>
      <button type="button" className="btn touch-44" onClick={() => setEditing(false)}>
        {t("projects.piano.cancel")}
      </button>
    </form>
  );
}

/** Scadenza e budget chiesti dalla change request: «dal … al …», «da … a …» e il rimando alla Finanza. */
export function CRProposal({ cr, signing = false }: { cr: ChangeRequest; signing?: boolean }) {
  const t = useT();
  const end = cr.proposed_end;
  const budget = cr.proposed_budget_cents;
  if (!end && budget == null) return null;
  return (
    <ul
      className="m-0 list-none p-0 text-[13px]"
      aria-label={t("projects.baseline.changeRequests")}
      data-testid="cr-proposta"
    >
      {end && (
        <li data-testid="cr-scadenza" className="tabular">
          {cr.current_target
            ? t("projects.governance.cr.deadline", { from: date(cr.current_target), to: date(end) })
            : t("projects.governance.cr.deadlineNew", { to: date(end) })}
          {cr.status === "approved" && (
            <span className="ml-2 text-muted">{t("projects.governance.cr.deadlineApplied")}</span>
          )}
        </li>
      )}
      {budget != null && (
        <li data-testid="cr-budget" className="flex flex-col">
          <span className="tabular">
            {cr.current_budget_cents != null
              ? t("projects.governance.cr.budget", { from: euro(cr.current_budget_cents), to: euro(budget) })
              : t("projects.governance.cr.budgetNew", { to: euro(budget) })}
          </span>
          {/* Chi sta firmando lo legge già accanto ai pulsanti. */}
          {!signing && cr.status !== "rejected" && cr.status !== "withdrawn" && cr.status !== "approved" && (
            <span className="text-[12.5px] text-muted">
              {t(
                cr.current_budget_cents != null
                  ? "projects.governance.cr.oneSignature"
                  : "projects.governance.cr.noBudget",
              )}
            </span>
          )}
        </li>
      )}
    </ul>
  );
}

function AskForm({
  busy,
  inForce,
  onCancel,
  onSubmit,
}: {
  busy: boolean;
  /** Quanto ha oggi il progetto in tutto; null se non ha un budget approvato o chi guarda non lo vede. */
  inForce: number | null;
  onCancel: () => void;
  onSubmit: (body: { title?: string; reason: string; proposed_end?: string; proposed_budget_cents?: number }) => void;
}) {
  const t = useT();
  const [title, setTitle] = useState("");
  const [reason, setReason] = useState("");
  const [end, setEnd] = useState("");
  const [budget, setBudget] = useState("");
  const cents = parseAmount(budget);
  const budgetOk = budget.trim() === "" || (cents != null && cents >= 0);
  return (
    <form
      className="flex flex-col gap-2 border border-hair p-3"
      aria-label={t("projects.baseline.ask")}
      onSubmit={(e) => {
        e.preventDefault();
        if (!reason.trim() || !budgetOk) return;
        onSubmit({
          title: title.trim(),
          reason: reason.trim(),
          ...(end ? { proposed_end: end } : {}),
          ...(cents != null ? { proposed_budget_cents: cents } : {}),
        });
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{t("projects.baseline.askHelp")}</p>
      <label className="flex flex-col gap-1">
        <span className="label">{t("projects.baseline.titleLabel")}</span>
        <input className="field" value={title} maxLength={500} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("projects.baseline.reasonLabel")}</span>
        <textarea
          className="field min-h-20"
          required
          value={reason}
          maxLength={4000}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("projects.governance.cr.proposedEnd")}</span>
          <input
            type="date"
            className="field"
            value={end}
            onChange={(e) => setEnd(e.target.value)}
            aria-describedby="cr-end-help"
          />
          <span id="cr-end-help" className="text-[12px] text-muted">
            {t("projects.governance.cr.endHelp")}
          </span>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("projects.governance.cr.proposedBudget")}</span>
          <MoneyInput value={budget} onValue={setBudget} aria-describedby="cr-budget-help" />
          <span id="cr-budget-help" className="text-[12px] text-muted">
            {inForce != null
              ? t("projects.governance.cr.budgetHelp", { amount: euro(inForce) })
              : t("projects.governance.cr.noBudget")}
          </span>
        </label>
      </div>
      <div className="flex gap-2">
        <button type="submit" className="btn btn-primary touch-44" disabled={busy || !reason.trim() || !budgetOk}>
          {t("projects.baseline.askGo")}
        </button>
        <button type="button" className="btn touch-44" onClick={onCancel}>
          {t("projects.piano.cancel")}
        </button>
      </div>
    </form>
  );
}
