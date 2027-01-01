import { useEffect, useRef, useState } from "react";
import type { ElementDetail, Step } from "../../api";
import { SectionTitle, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ClimbedNote, ReassignStep, ReassignedNote } from "../approvals/ReassignStep";
import { RecomputeSigners } from "../approvals/RecomputeSigners";
import { RemindApproval, WithdrawApproval } from "../approvals/WithdrawApproval";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { BudgetAgain } from "../budget/BudgetAgain";
import { BudgetDecision } from "../budget/BudgetDecision";
import { RequestConditions } from "../committees/RequestConditions";
import { DecideStep, isYourStep } from "../approvals/DecideStep";
import { scrollToDecisionSettled } from "./decisionScroll";
import { BookNext } from "../agenda/ItemAgenda";
import { decisionName } from "./historyText";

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
          {/* Per lo storico senza azioni basta il primo passo. Ogni firma attiva carica i dati col proprio identificativo. */}
          {r.subject === "budget" && r.steps.length > 0 && !r.steps.some((s) => s.can_decide) && (
            <BudgetDecision stepId={r.steps[0].id} historical={r.status !== "pending"} />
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
          <BudgetDecision stepId={subject === "budget" ? step.id : undefined}>
            <DecideStep step={step} onDone={onDone} onOpen={setDeciding} subject={subject} />
          </BudgetDecision>
        </div>
      )}
    </div>
  );
}
