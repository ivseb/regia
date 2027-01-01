// Sezioni del dettaglio di un elemento, condivise tra la pagina completa (ElementPage.tsx)
// e l'anteprima veloce nella lista delle richieste (Requests.tsx): passaggi di fase, dati
// della domanda e dell'applicazione, persone, approvazioni, storia.
import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ElementDetail, type GateResult, type Step, type TransitionView } from "../../api";
import { primaryFirst } from "../../lib/transitions";
import { ErrorNote, SectionTitle, ago, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Avatar } from "../../components/moduleIcon";
import { lookup, type Key, type Params } from "../../i18n/core";
import { loc } from "../../i18n/format";
import type { CorrectionValue } from "../../lib/correction";
import { correctionValue } from "../../lib/correctionValue";
import { ClimbedNote, ReassignStep, ReassignedNote } from "../approvals/ReassignStep";
import { RecomputeSigners } from "../approvals/RecomputeSigners";
import { RemindApproval, WithdrawApproval } from "../approvals/WithdrawApproval";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { RemedyButton, type Remedy } from "../../components/Remedy";
import { DemandData } from "../demand/DemandData";
import { BudgetAgain } from "../budget/BudgetAgain";
import { moneyHistory } from "./moneyHistory";
import { AskInDecision } from "../budget/AskInDecision";
import { BudgetInDecision } from "../budget/BudgetInDecision";
import { RequestConditions } from "../committees/RequestConditions";
import { DecideStep, isYourStep } from "../approvals/DecideStep";
import { scrollToDecisionSettled } from "./decisionScroll";
import { BookNext } from "../agenda/ItemAgenda";

// aria-describedby è un elenco di id separati da spazi: «In esecuzione» non può finire
// nell'id così com'è, o il motivo del blocco non arriva ai lettori di schermo.
const gateId = (to: string) => `gate-${to.replace(/\s+/g, "-")}`;

export function Transitions({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const tr = useT();
  const [pending, setPending] = useState<TransitionView | null>(null);
  // Controlli di conferma non superati (gate «warn», es. budget non approvato all'avvio): si chiede prima.
  const [confirming, setConfirming] = useState<TransitionView | null>(null);
  const [comment, setComment] = useState("");
  const warningsOf = (tv: TransitionView) =>
    (tv.gates as (GateResult & { warning?: boolean; remedy?: Remedy | null })[]).filter((g) => g.warning);
  const start = (tv: TransitionView) => (tv.comment_required ? setPending(tv) : run.mutate(tv));
  const run = useMutation({
    mutationFn: (t: TransitionView) => api.transition(detail.element.id, t.to, comment),
    onSuccess: () => {
      setPending(null);
      setComment("");
      onDone();
    },
  });
  if (detail.transitions.length === 0) return null;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        {primaryFirst(detail.transitions).map((t, i) => {
          const blocked = t.blocked.length > 0;
          // Il principale è il passaggio in avanti nel percorso (non «Rimanda» o «Respingi»); se è bloccato
          // non si promuove un'alternativa.
          const primary = i === 0 && !blocked && t.forward !== false;
          // I passaggi indietro o di uscita («Rimanda», «Respingi», «Sospendi») restano raggiungibili ma discreti.
          const quiet = t.forward === false;
          return (
            <button
              key={t.to}
              className={`btn touch-44 ${primary ? "btn-primary" : quiet ? "btn-quiet" : ""}`}
              disabled={run.isPending || blocked}
              aria-describedby={blocked ? gateId(t.to) : undefined}
              title={blocked ? t.blocked.join("; ") : undefined}
              onClick={() => (warningsOf(t).length > 0 ? setConfirming(t) : start(t))}
            >
              {t.label}
            </button>
          );
        })}
      </div>
      {detail.transitions.some((t) => t.blocked.length > 0) && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px]">
          {detail.transitions
            .filter((t) => t.blocked.length > 0)
            .map((t) => {
              // Ogni controllo non superato con il suo rimedio; senza i dettagli, il solo testo.
              const failed = (t.gates as (GateResult & { remedy?: Remedy | null })[]).filter(
                (g) => !g.passed && g.message,
              );
              return (
                <li key={t.to} id={gateId(t.to)} className="text-muted">
                  <span className="font-semibold text-fg">{t.label}</span>:{" "}
                  {failed.length === 0
                    ? t.blocked.join("; ")
                    : failed.map((g, i) => (
                        <span key={g.key + i} className="inline">
                          {i > 0 && "; "}
                          {g.message}{" "}
                          <RemedyButton
                            remedy={g.remedy}
                            gateKey={g.key}
                            elementKey={detail.element.key || detail.element.id}
                          />
                        </span>
                      ))}
                </li>
              );
            })}
        </ul>
      )}
      {confirming && (
        <div
          role="alertdialog"
          aria-labelledby="conferma-passaggio"
          className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="conferma-passaggio"
        >
          <p id="conferma-passaggio" className="m-0 font-semibold">
            {tr("budgetCheck.confirmTitle", { step: confirming.label })}
          </p>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {warningsOf(confirming).map((g) => (
              <li key={g.key}>
                {g.message}{" "}
                <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={detail.element.key || detail.element.id} />
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={run.isPending}
              onClick={() => {
                const tv = confirming;
                setConfirming(null);
                start(tv);
              }}
            >
              {tr("budgetCheck.confirmGo")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setConfirming(null)}>
              {tr("budgetCheck.confirmBack")}
            </button>
          </div>
        </div>
      )}
      {pending && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            run.mutate(pending);
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{tr("work.elementsections.reasonFor", { label: pending.label })}</span>
            <textarea
              className="field min-h-20"
              required
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={run.isPending}>
              {tr("work.elementsections.confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setPending(null)}>
              {tr("work.elementsections.cancel")}
            </button>
          </div>
        </form>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}

/** «Dati della domanda»: tutti modificabili dopo la creazione (DemandData.tsx). */
export const DemandFacts = DemandData;

export function People({ detail, bare }: { detail: ElementDetail; bare?: boolean }) {
  const t = useT();
  if (detail.stakeholders.length === 0) return null;
  const list = (
    <dl
      className={`m-0 grid gap-y-1 ${bare ? "grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]" : "grid-cols-[140px_minmax(0,1fr)]"}`}
    >
      {detail.stakeholders.map((s) => (
        <div key={s.role + s.name} className="contents">
          <dt className="text-muted">{s.role_name}</dt>
          <dd className="m-0 flex min-w-0 items-start gap-1.5 break-words">
            {!s.group_id && <Avatar name={s.name} />}
            <span className="min-w-0 pt-0.5">
              {s.name}
              {s.group_id ? <span className="text-muted"> {t("work.elementsections.group")}</span> : null}
            </span>
          </dd>
        </div>
      ))}
    </dl>
  );
  if (bare) return list;
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("work.elementsections.people")}</SectionTitle>
      {list}
    </section>
  );
}

/** Vero se la persona che guarda deve decidere un passo di approvazione di questo elemento. */
export function awaitsMyDecision(detail: ElementDetail): boolean {
  return detail.approvals.some((r) => r.steps.some(isYourStep)); // il passo di altri, d'ufficio, non è «tocca a te»
}

export function Approvals({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const t = useT();
  const ref = useRef<HTMLElement>(null);
  const mine = awaitsMyDecision(detail);
  // Chi arriva dalla coda delle approvazioni o da una notifica trova i pulsanti in vista, non da cercare.
  useEffect(() => {
    if (!mine) return;
    // Sul telefono «center» portava il titolo fuori dallo schermo: si scorre il minimo, mai oltre il titolo,
    // anche mentre le parti sopra finiscono di caricarsi.
    return scrollToDecisionSettled(ref.current);
  }, [mine]);
  if (detail.approvals.length === 0) return null;
  return (
    <section ref={ref} className="flex flex-col gap-2">
      <SectionTitle>{t("work.elementsections.approvals")}</SectionTitle>
      {(detail.approvals as ApprovalRequestMore[]).map((r) => (
        <div key={r.id} className="flex flex-col gap-1.5">
          <div className="text-[12px] text-muted">
            {/* Il nome del passaggio basta: «Fase Cancello di fase» ripeteva la parola. */}
            {r.stage}
            {/* Un cancello di fase non ha importo: niente «0 €». */}
            {r.amount_cents ? ` · ${euro(r.amount_cents)}` : ""} · {decisionName(r.status)}
            {r.requested_by ? <> · {t("withdrawal.requestedBy", { name: r.requested_by })}</> : null}
          </div>
          {/* Prima ciò che serve per decidere, poi i pulsanti. */}
          {r.subject === "budget" && r.steps[0] && (
            <div className="pl-4 md:pl-7">
              {r.status === "pending" && <AskInDecision stepId={r.steps[0].id} />}
              <BudgetInDecision stepId={r.steps[0].id} />
            </div>
          )}
          {r.steps.map((st) => (
            <StepRow
              key={st.id}
              step={st}
              refKey={detail.element.key || detail.element.id}
              withdrawn={r.status === "cancelled"}
              subject={r.subject ?? "stage_gate"}
              onDone={onDone}
            />
          ))}
          {r.steps.some((st) => st.decision === "approved_with_conditions") && (
            <RequestConditions elementKey={detail.element.key} requestId={r.id} />
          )}
          <BudgetAgain request={r} elementKey={detail.element.key || detail.element.id} />
          {r.status === "pending" && (r.can_withdraw || r.can_remind || r.due_at) && (
            <div className="flex flex-col gap-2 pl-4 md:pl-7">
              <RemindApproval request={r} onDone={onDone} />
              {r.can_withdraw && (
                <WithdrawApproval
                  requestId={r.id}
                  kind={r.subject === "budget" ? "budget" : r.subject === "budget_transfer" ? "transfer" : "stage"}
                  onDone={onDone}
                />
              )}
            </div>
          )}
        </div>
      ))}
    </section>
  );
}

function StepRow({
  step,
  refKey,
  withdrawn,
  subject,
  onDone,
}: {
  step: Step;
  refKey: string;
  withdrawn: boolean;
  subject: string;
  onDone: () => void;
}) {
  const t = useT();
  const [deciding, setDeciding] = useState(false);
  const done = step.decision !== "pending";
  // Un passo «non necessario» (approvata insieme al budget, ritirata) non è un rifiuto: segno neutro.
  const skipped = step.decision === "skipped";
  const mark = done
    ? step.decision.startsWith("approved")
      ? "bg-fg text-bg border-fg"
      : skipped
        ? "border-muted text-muted"
        : "border-danger text-danger"
    : step.can_decide
      ? "border-accent text-accent"
      : "border-muted text-muted";
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center gap-2.5">
        <span
          className={`flex size-[18px] items-center justify-center border-[1.5px] text-[11px] font-bold ${mark}`}
          aria-hidden="true"
        >
          {done ? (step.decision.startsWith("approved") ? "✓" : skipped ? "–" : "×") : step.ordinal}
        </span>
        <span className="flex-1">{step.approver}</span>
        <span className="text-[12.5px] text-muted">
          {/* Un passo chiuso perché l'approvazione è stata ritirata non era «non necessario»: era ritirato. */}
          {withdrawn && step.decision === "skipped"
            ? t("work.elementsections.decision.withdrawn")
            : decisionName(step.decision)}
          {step.decided_by ? ` · ${step.decided_by}` : ""}
        </span>
      </div>
      {!done && step.eligible && (
        <span className="pl-4 text-[12.5px] text-muted md:pl-7">
          {step.eligible.length
            ? t("projects.governance.eligible") + " · " + step.eligible.join(", ")
            : t("projects.governance.uncovered")}
        </span>
      )}
      {(step.comment || step.conditions) && (
        <p className="m-0 pl-4 md:pl-7 text-[12.5px] text-muted">
          {step.conditions ? t("work.elementsections.conditionsText", { text: step.conditions }) : step.comment}
        </p>
      )}
      <ClimbedNote step={step} />
      <ReassignedNote step={step} />
      {/* Il passo aspetta un organo: la prenotazione della sua prossima finestra sta qui. */}
      {!done && !withdrawn && (
        <div className="pl-4 md:pl-7">
          <BookNext refKey={refKey} organo={step.approver} />
        </div>
      )}
      {!deciding && <ReassignStep step={step} onDone={onDone} />}
      {!deciding && <RecomputeSigners step={step} onDone={onDone} />}
      {/* Separazione dei passi: perché questo passo non è tuo, e a chi resta. */}
      {!step.can_decide && step.not_you && (
        <p className="m-0 pl-4 text-[12.5px] text-muted md:pl-7" data-testid="passo-non-tuo">
          {t(`separation.notYou.${step.not_you}`)}
        </p>
      )}
      {step.can_decide && (
        <div className="pl-4 md:pl-7">
          <DecideStep step={step} onDone={onDone} onOpen={setDeciding} subject={subject} />
        </div>
      )}
    </div>
  );
}

/** Aggiorna le viste che dipendono dall'elemento (dopo un passaggio, una decisione, una modifica). */
export function useRefreshElement(refKey: string) {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["element", refKey] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["inbox"] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    qc.invalidateQueries({ queryKey: ["links", refKey] });
    // Nome, descrizione e fase di applicazioni e asset si leggono anche sulla mappa e negli elenchi di Architettura.
    qc.invalidateQueries({ queryKey: ["ea"] });
    qc.invalidateQueries({ queryKey: ["assets"] });
  };
}

/** Nomi dei campi personalizzati per la storia ("ha modificato Canale"). */
export function fieldNamesOf(detail: ElementDetail | undefined): Record<string, string> {
  return Object.fromEntries((detail?.custom_fields ?? []).map((f) => [f.key, f.name]));
}

export function History({ id, fieldNames }: { id: string; fieldNames?: Record<string, string> }) {
  const t = useT();
  const hist = useQuery({ queryKey: ["activity", id], queryFn: () => api.activity(id) });
  if (!hist.data) return null;
  const items = [...hist.data.items].reverse();
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("work.elementsections.history")}</SectionTitle>
      <ol className="m-0 flex list-none flex-col gap-1.5 p-0">
        {items.map((a) => (
          <li key={a.id} className="grid grid-cols-[88px_minmax(0,1fr)] gap-2 text-[12.5px]">
            <span className="text-muted tabular">{ago(a.created_at)}</span>
            <span>
              <span className="font-semibold">{a.actor_name}</span>{" "}
              {describe(t, a.kind, a.field_key, a.added, a.removed, fieldNames, a)}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** Mai una chiave tecnica a vista: se non c'è un nome, la chiave diventa una parola. */
function words(key: string): string {
  return key
    .replace(/\.inverse$|\.attrs$/, "")
    .replace(/[_.]+/g, " ")
    .trim();
}

type T = ReturnType<typeof useT>;
const named = (key: string) => lookup(`work.elementsections.${key}`);

/** Nomi delle decisioni e dei ruoli (le tabelle di ui.tsx, qui con il catalogo di questa area). */
export const decisionName = (d: string) => named(`decision.${d}`) ?? d;
export const roleName = (r: string) => named(`role.${r}`) ?? r;

export function describe(
  t: T,
  kind: string,
  field: string | null,
  added: Record<string, unknown> | null,
  removed: Record<string, unknown> | null,
  fieldNames: Record<string, string> = {},
  extra?: { relation_label?: string; other?: string },
): string {
  const h = (k: string, p?: Params) => t(`work.elementsections.h.${k}` as Key, p);
  const hn = (k: string) => named(`h.${k}`);
  const s = (v: unknown) => String(v);
  const when = (v: unknown) => (v ? new Date(s(v)).toLocaleDateString(loc()) : "");
  const addedS: unknown = added;
  const removedS: unknown = removed;
  switch (kind) {
    case "created":
      return hn(`created.${s(added?.type)}`) ?? h("created.element");
    case "state":
      // Scavalcati d'ufficio i controlli non superati (engine/transitions.go).
      if (added?.by_admin && Array.isArray(added?.gates_overridden))
        return t("byAdmin.history.state", {
          from: s(removed?.name ?? "?"),
          to: s(added?.name ?? "?"),
          gates: (added.gates_overridden as unknown[]).map((g) => s(g).replace(/\.$/, "")).join("; "),
          comment: s(added?.comment ?? ""),
        });
      if (added?.withdrawn)
        return t("withdrawal.stateWithdrawn", {
          from: s(removed?.name ?? "?"),
          to: s(added?.name ?? "?"),
          comment: s(added?.comment ?? ""),
        });
      if (added?.corrected)
        return h("stateCorrected", {
          from: s(removed?.name ?? "?"),
          to: s(added?.name ?? "?"),
          comment: s(added?.comment ?? ""),
        });
      return added?.comment
        ? h("stateComment", { from: s(removed?.name ?? "?"), to: s(added?.name ?? "?"), comment: s(added.comment) })
        : h("state", { from: s(removed?.name ?? "?"), to: s(added?.name ?? "?") });
    case "test":
      if (field === "acceptance_decayed")
        return added?.case
          ? t("test.storia.acceptance_decayed", { case: s(added.case), cycle: s(added?.cycle ?? "") })
          : t("test.storia.acceptance_decayed_none", { cycle: s(added?.cycle ?? "") });
      return t(`test.storia.${field}` as Key, { cycle: s(added?.cycle ?? "") });
    case "confidential":
      return t(
        ("confidentiality.history." +
          (added?.change === "off" ? "off" : added?.change === "list" ? "list" : "on")) as Key,
      );
    case "stakeholder":
    case "stakeholder_removed": {
      // Con la motivazione del cambio (editor dei ruoli, stakeholders.go).
      const text = h(kind === "stakeholder" ? "stakeholder" : "stakeholderRemoved", {
        role: field ? roleName(field) : "",
      });
      return added?.reason ? t("summary.historyReason.motivo", { text, reason: s(added.reason) }) : text;
    }
    case "approval":
      if (field === "withdrawn")
        return added?.to
          ? t("withdrawal.historyBack", {
              stage: s(added?.stage ?? ""),
              to: s(added.to),
              reason: s(added?.reason ?? ""),
            })
          : t("withdrawal.history", { stage: s(added?.stage ?? ""), reason: s(added?.reason ?? "") });
      if (field === "together_partial")
        return t("work.partialSet.storia", {
          covered: ((added?.covered as unknown[]) ?? []).map(s).join(", "),
          remaining: ((added?.remaining as unknown[]) ?? []).map(s).join(", "),
        });
      if (field === "reminded") return t("reminder.history", { stage: s(added?.stage ?? "") });
      if (field === "overdue") return t("reminder.historyOverdue", { stage: s(added?.stage ?? "") });
      if (field === "reassigned")
        return h("approvalReassigned", {
          from: s(added?.from ?? "?"),
          to: s(added?.to ?? "?"),
          reason: s(added?.reason ?? ""),
        });
      // Comitati: decisione riaperta per correggerla, condizioni soddisfatte o riaperte.
      if (field === "reopened")
        return t("committees.storia.reopened", {
          decision: decisionName(s(added?.decision ?? "")),
          stage: s(added?.stage ?? ""),
          reason: s(added?.reason ?? ""),
        });
      if (field === "condition_met")
        return t("committees.storia.conditionMet", { condition: s(added?.condition ?? "") });
      if (field === "condition_reopened")
        return t("committees.storia.conditionReopened", { condition: s(added?.condition ?? "") });
      return field === "requested"
        ? h("approvalRequested")
        : added?.comment
          ? h("approvalDecidedComment", { decision: decisionName(s(added?.decision)), comment: s(added.comment) })
          : h("approvalDecided", { decision: decisionName(s(added?.decision)) });
    case "field":
      if (field === "estimate_over")
        return t("requestData.historyOver", {
          estimate: euro(Number(added?.estimate_cents) || 0),
          excess: euro(Number(added?.excess_cents) || 0),
          reason: s(added?.reason ?? ""),
        });
      if (field === "correction") return correctionLine(t, "correction.history", added, removed);
      if (field === "demand" && Array.isArray(added?.changes) && added.changes.length > 0)
        return demandLine(t, added.changes as DataChange[], s(added.reason ?? ""));
      if (field === "demand" && added?.reason) return t("requestData.history", { reason: s(added.reason) });
      return field === "demand"
        ? h("field.demand")
        : field === "impact"
          ? h("field.impact")
          : field === "application"
            ? h("field.application")
            : field === "title"
              ? typeof addedS === "string"
                ? h("field.titleTo", { title: addedS })
                : h("field.title")
              : field === "body"
                ? h("field.body")
                : field?.startsWith("fields.")
                  ? h("field.custom", { name: fieldNames[field.slice(7)] ?? words(field.slice(7)) })
                  : field === "time_rating"
                    ? (() => {
                        const to = typeof addedS === "string" ? (named(`time.${addedS}`) ?? addedS) : null;
                        const was = typeof removedS === "string" ? (named(`time.${removedS}`) ?? removedS) : null;
                        if (to && was) return h("field.ratingToWas", { to, was });
                        if (to) return h("field.ratingTo", { to });
                        if (was) return h("field.ratingWas", { was });
                        return h("field.rating");
                      })()
                    : field
                      ? hn(`fieldlabel.${field}`) !== undefined
                        ? h("field.other", { what: hn(`fieldlabel.${field}`) ?? "" })
                        : h("field.custom", { name: fieldNames[field] ?? words(field) })
                      : h("field.unknown");
    // Campo calcolato forzato con la motivazione, o tornato al calcolo (engine/fields_computed.go).
    case "computed_override":
      return t("summary.calculated.historyForced", {
        name: fieldNames[field ?? ""] ?? words(field ?? ""),
        value: s(added?.value ?? ""),
        reason: s(added?.reason ?? ""),
      });
    case "computed_revert":
      return t("summary.calculated.historyReverted", { name: fieldNames[field ?? ""] ?? words(field ?? "") });
    // Piano documentale e scelta del processo da un campo (modules/docplan, engine/variant.go).
    case "docplan":
      return t(`docplan.history.${field ?? "required"}` as Key, { document: s(added?.document ?? added?.row ?? "") });
    case "process":
      if (field === "variant")
        return t("docplan.history.variant", { from: s(removed?.process), to: s(added?.process) });
      if (field === "variant_blocked") return t("docplan.history.variantBlocked", { process: s(added?.wanted) });
      return field === "migration"
        ? h("processMigration", { version: s(added?.version), state: s(added?.state) })
        : h("processStart", { process: s(added?.process), version: s(added?.version) });
    case "impact":
      // Le aree toccate messe in ordine di priorità (architecture/impacts_order.go).
      if (field === "reordered")
        return t("requests.ordine.history", { list: ((added?.order as unknown[]) ?? []).map(s).join(", ") });
      return h("impact", { impact: s(added?.impact), application: s(added?.application) });
    case "relation": {
      const other = extra?.other;
      if (field === "removed") return other ? h("relRemovedWith", { other }) : h("relRemoved");
      const rel = extra?.relation_label ?? hn(`rel.${field ?? ""}`) ?? words(field ?? "");
      return field?.endsWith(".attrs")
        ? other
          ? h("relUpdatedWith", { rel, other })
          : h("relUpdated", { rel })
        : h("relLinked", { rel, other: other ?? h("anItem") });
    }
    case "rule":
      return added?.note
        ? h("ruleNote", { rule: s(added?.rule), note: s(added.note) })
        : h("rule", { rule: s(added?.rule) });
    case "comment":
      return field === "deleted" ? h("commentDeleted") : field === "edited" ? h("commentEdited") : h("commented");
    case "attachment":
      return field === "removed"
        ? h("attachmentRemoved", { name: s(added?.name ?? "") })
        : h("attachmentAdded", { name: s(added?.name ?? "") });
    // Valutazione, graduatoria e governance.
    case "score":
      return (
        h("score", { total: Number(added?.total).toLocaleString(loc()), version: s(added?.version) }) +
        (removed?.total != null ? h("scorePrev", { prev: Number(removed.total).toLocaleString(loc()) }) : "") +
        (added?.comment ? h("scoreComment", { comment: s(added.comment) }) : "")
      );
    case "rank":
      return field === "automatic"
        ? h("rankAuto", { reason: s(added?.reason) })
        : h("rankMoved", { from: s(removed?.position), to: s(added?.position), reason: s(added?.reason) });
    case "meeting": {
      const day = when(added?.scheduled_at);
      if (field === "agenda") return h("meetingAgenda", { body: s(added?.body), when: day });
      if (field === "minutes") return h("meetingMinutes", { body: s(added?.body), when: day });
      // Comitati: seduta spostata o annullata, decisione corretta o rettificata.
      if (field === "moved") return t("committees.storia.meetingMoved", { body: s(added?.body), when: day });
      if (field === "cancelled")
        return t("committees.storia.meetingCancelled", {
          body: s(added?.body),
          when: day,
          reason: s(added?.reason ?? ""),
        });
      if (field === "corrected" || field === "rectified") {
        const to = hn(`outcome.${s(added?.decision)}`) ?? s(added?.decision);
        return t(field === "corrected" ? "committees.storia.decisionCorrected" : "committees.storia.decisionAmended", {
          body: s(added?.body),
          when: day,
          outcome: to,
          reason: s(added?.reason ?? ""),
        });
      }
      const outcome = hn(`outcome.${s(added?.decision)}`) ?? s(added?.decision);
      return (
        h("meetingDecision", { body: s(added?.body), when: day, outcome }) +
        (added?.conditions ? h("meetingConditions", { conditions: s(added.conditions) }) : "")
      );
    }
    // Agenda prenotabile degli organi.
    case "booking": {
      const day = when(added?.scheduled_at);
      if (field === "promise")
        return t("agenda.storia.promise", { body: s(added?.body), date: when(added?.promised_at) });
      if (field === "deliver")
        return t(added?.late ? "agenda.storia.deliverLate" : "agenda.storia.deliver", { body: s(added?.body) });
      if (field === "cancel") return t("agenda.storia.cancel", { body: s(added?.body), when: day });
      if (field === "removed") return t("agenda.storia.removed", { body: s(added?.body), when: day });
      return t("agenda.storia.book", { body: s(added?.body), when: day });
    }
    // Valutazioni con questionari (piano, passo 4).
    case "review": {
      const what = `${s(added?.type ?? h("reviewWord"))} ${s(added?.review ?? "")}`.trim();
      if (field === "opened")
        return h("reviewOpened", { what, team: s(added?.team) }) + (added?.rule ? h("withRule") : "");
      if (field === "decided") return h("reviewDecided", { what, outcome: s(added?.outcome) });
      if (field === "cancelled") return h("reviewCancelled", { what });
      if (field === "dispute_opened")
        return h("reviewDisputeOpened", { what, outcome: s(added?.outcome), who: s(added?.who) });
      if (field === "dispute_decided")
        return added?.decision === "changed"
          ? h("reviewDisputeChanged", { what, outcome: s(added?.outcome), previous: s(added?.previous) })
          : h("reviewDisputeConfirmed", { what, outcome: s(added?.outcome) });
      if (field === "fields_written")
        return h("reviewFieldsWritten", { what, fields: ((added?.fields as string[] | undefined) ?? []).join(", ") });
      return h("review", { what });
    }
    case "answers":
      return h("answers", { count: (added?.questions as string[] | undefined)?.length ?? 0 });
    case "assignment":
      return added?.member_id
        ? h("assignmentSet", { section: s(field) })
        : h("assignmentRemoved", { section: s(field) });
    case "prescription":
      return field === "added" ? h("prescriptionAdded", { text: s(added?.text) }) : h("prescriptionUpdated");
    case "sla":
      if (field === "chased") return h("slaChased", { what: s(added?.what) });
      return field === "escalation"
        ? h("slaEscalation", { count: Number(added?.late_days) || 0 })
        : h(field === "compile_overdue" ? "slaCompileLate" : "slaLate", { due: s(added?.due) });
    // Work management: assegnatario, sprint, epic, ore.
    case "work": {
      const ref = (v: Record<string, unknown> | null) => (v?.key ? `${s(v.key)} ${s(v.title ?? "")}`.trim() : "");
      const mins = (m: unknown) => {
        const n = Number(m) || 0;
        return (
          [Math.floor(n / 60) ? `${Math.floor(n / 60)}h` : "", n % 60 ? `${n % 60}m` : ""].filter(Boolean).join(" ") ||
          "0h"
        );
      };
      switch (field) {
        case "assignee":
          return added?.name ? h("workAssigned", { name: s(added.name) }) : h("workUnassigned");
        case "sprint":
          return added
            ? h("workSprint", { ref: ref(added) })
            : removed
              ? h("workBacklogWas", { ref: ref(removed) })
              : h("workBacklog");
        case "sprint.update":
          return h("workSprintUpdate");
        case "parent":
          return added ? h("workParent", { ref: ref(added) }) : h("workNoParent");
        case "epic":
          return h("workEpic", { epic: s(added?.epic ?? "") });
        case "due":
          return added?.date
            ? h("workDue", { date: new Date(s(added.date) + "T00:00:00").toLocaleDateString(loc()) })
            : h("workNoDue");
        case "labels":
          return h("workLabels");
        case "space":
          return h("workSpace", { space: s(added?.space ?? ""), key: s(removed?.key ?? "") });
        case "type":
          return h("workType", { type: s(added?.type ?? added?.name ?? "") });
        case "time":
          return h("workTime", {
            time: mins(added?.minutes),
            date: new Date(s(added?.date) + "T00:00:00").toLocaleDateString(loc()),
          });
        case "time.removed":
          return h("workTimeRemoved");
        default:
          return h("workDefault");
      }
    }
    // Status report (piano, passo 13).
    case "report":
      return h("report", { end: s(added?.period_end), status: hn(`overall.${s(added?.overall)}`) ?? "" });
    // Moduli più recenti: conoscenza, rischi e incidenti, conformità, requisiti, DevSecOps, import.
    case "page":
      if (field === "moved") return h("pageMoved");
      if (field === "reviewed") return h("pageReviewed");
      return (
        h(field === "restored" ? "pageRestored" : "pageSaved", { version: s(added?.version ?? "") }) +
        (added?.note ? h("pageNote", { note: s(added.note) }) : "")
      ).replace("  ", " ");
    case "incident":
      return field === "postmortem"
        ? h("incidentPostmortem")
        : added?.summary
          ? h("incidentClassifiedSummary", { summary: s(added.summary) })
          : h("incidentClassified");
    case "notification":
      if (field === "draft_version")
        return (
          h(added?.source === "assistant" ? "notificationDraftAi" : "notificationDraft", {
            scheme: s(added?.scheme ?? ""),
            version: s(added?.version ?? ""),
          }) + (added?.stage ? ` · ${s(added.stage)}` : "")
        ).trim();
      return (
        h("notification", { scheme: s(added?.scheme ?? "") }) + (added?.stage ? ` · ${s(added.stage)}` : "")
      ).trim();
    case "risk":
      return added?.residual ? h("riskResidual", { residual: s(added.residual) }) : h("risk");
    case "contract":
      return field === "deleted"
        ? h("contractDeleted")
        : added?.reference
          ? h("contractSavedRef", { reference: s(added.reference) })
          : h("contractSaved");
    case "grc":
      return hn(`grc.${field ?? ""}`) ?? h("grcDefault");
    case "requirement":
      return field === "ready"
        ? h("requirementReady")
        : field === "criterion"
          ? h("requirementCriterion")
          : h("requirementCreated");
    case "verification":
      return field === "rejected" ? h("verificationFailed") : h("verificationPassed");
    case "exception":
      return field === "updated"
        ? h("exceptionUpdated")
        : h("exceptionRequested", { exception: s(added?.exception ?? "") }).trim();
    case "gate": {
      const env = s(added?.environment ?? "");
      const envver = env + (added?.version ? " " + s(added.version) : "");
      const known = [
        "pass",
        "warn",
        "fail",
        "override_requested",
        "override_approved",
        "override_rejected",
        "override_revoked",
      ];
      return h(field && known.includes(field) ? `gate.${field}` : "gateDefault", { env, envver });
    }
    // Chiusura con le parole chiave (fixes HL-12 in un commit): fatta, o non possibile dal processo.
    case "commit": {
      const sha = s(added?.sha ?? "").slice(0, 7);
      if (field === "closed")
        return h("commitClosed", { sha, keyword: s(added?.keyword ?? ""), to: s(added?.to ?? "") });
      return h(added?.reason === "ambiguous" ? "commitCloseAmbiguous" : "commitCloseSkipped", {
        sha,
        keyword: s(added?.keyword ?? ""),
      });
    }
    case "release":
      // Senza ambiente è una versione pubblicata; le voci più vecchie senza il campo erano in produzione.
      if (added?.environment === "")
        return t("environments.pubblicata.attivita", {
          service: s(added?.service ?? ""),
          version: s(added?.version ?? ""),
        });
      return h("release", {
        env: s(added?.environment ?? h("production")),
        service: s(added?.service ?? ""),
        version: s(added?.version ?? ""),
      }).trim();
    case "schedule":
      return h("schedule");
    case "by_admin":
      return byAdminLine(t, field, added);
    case "import":
      return h("import", { sprint: s(added?.sprint ?? ""), source: s(added?.source ?? h("otherTool")) }).trim();
    default:
      return moneyHistory(t, field, added) ?? words(kind);
  }
}

/** Un dato bloccato corretto: da che valore a che valore, e perché. */
function correctionLine(
  t: T,
  key: "correction.history" | "correction.historyAdmin",
  added: Record<string, unknown> | null,
  removed: unknown,
): string {
  const kind = String(added?.kind ?? "");
  return t(key, {
    name: String(added?.name ?? ""),
    from: correctionValue(kind, removed as CorrectionValue),
    to: correctionValue(kind, { value: added?.value, label: added?.label as string | undefined }),
    reason: String(added?.reason ?? ""),
  });
}

type DataChange = { key: string; kind: string; from: CorrectionValue; to: CorrectionValue };

/** I dati della richiesta cambiati, uno per uno, con il motivo se c'è. */
function demandLine(t: T, changes: DataChange[], reason: string): string {
  const line = changes
    .map((c) =>
      t("correction.historyChange", {
        name: t(`correction.data.${c.key}` as Key),
        from: correctionValue(c.kind, c.from),
        to: correctionValue(c.kind, c.to),
      }),
    )
    .join("; ");
  return reason ? `${line}. ${t("correction.historyReason", { reason })}` : line;
}

/** Un'azione d'ufficio di chi amministra (engine/by_admin.go): cosa ha fatto, al posto di chi, e perché. */
function byAdminLine(t: ReturnType<typeof useT>, action: string | null, added: Record<string, unknown> | null): string {
  if ((action ?? "").startsWith("field.locked.") && added?.before && added?.name)
    return correctionLine(t, "correction.historyAdmin", added, added.before);
  const a = (action ?? "").startsWith("field.locked.") ? "field.locked" : (action ?? "");
  const what = lookup(`byAdmin.azione.${a}`) ?? t("byAdmin.azione.generic");
  const who = typeof added?.in_place_of === "string" ? added.in_place_of : "";
  const line = who
    ? t("byAdmin.history.line", { action: what, who })
    : t("byAdmin.history.lineNoWho", { action: what });
  return typeof added?.reason === "string" && added.reason
    ? t("byAdmin.history.reason", { line, reason: added.reason })
    : line;
}
