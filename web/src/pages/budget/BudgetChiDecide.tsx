// Chi decide un budget inviato, e il comando per deciderlo: in Finanza e in «Budget e costi» della richiesta. Chi può
// decidere (o amministra l'organizzazione, e decide d'ufficio) lo fa lì, senza cercare la scheda Approvazioni.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api, type AllocationTransfer, type Step } from "../../api";
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { BudgetDecision } from "./BudgetDecision";
import { DecideStep } from "../approvals/DecideStep";
import { useRefreshElement } from "../elements/ElementSections";
import { RemindApproval, WithdrawApproval } from "../approvals/WithdrawApproval";

/**
 * «In approvazione: decide Marta Ferri (Sponsor).» dai passi aperti della richiesta di approvazione. Il passo si
 * legge «Sponsor · Marta Ferri» (ruolo e persone) o con il solo nome; senza passi leggibili resta la frase generale.
 */
export function BudgetChiDecide({
  elementKey,
  requestId,
  onDone,
}: {
  elementKey: string;
  requestId: string | null;
  onDone?: () => void;
}) {
  const t = useT();
  const refresh = useRefreshElement(elementKey);
  const el = useQuery({
    queryKey: ["element", elementKey],
    queryFn: () => api.element(elementKey),
    enabled: !!requestId,
    retry: false,
  });
  const approval = el.data?.approvals.find((a) => a.id === requestId) as ApprovalRequestMore | undefined;
  const done = () => {
    refresh();
    onDone?.();
  };
  const open = (approval?.steps ?? []).filter((s) => s.decision === "pending" || s.decision === "");
  const step = open.find((s) => s.can_decide);
  if (open.length === 0) {
    return (
      <p className="m-0 text-[13px] text-muted">
        <Trans
          k="budget.fin.inApproval"
          slots={{
            link: (
              <Link to="/approvals" className="text-accent underline">
                {t("budget.fin.myApprovals")}
              </Link>
            ),
          }}
        />
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-2 text-[13px]" data-testid="budget-chi-decide">
      <p className="m-0 flex flex-col gap-0.5">
        <span className="font-semibold">{t("budget.whoDecides.decides", { who: chi(t, open) })}</span>
        {!step && <span className="text-[12.5px] text-muted">{t("budget.whoDecides.decidesHint")}</span>}
      </p>
      {step && (
        <BudgetDecision key={step.id} stepId={step.id}>
          <DecideStep step={step} subject="budget" outcome={false} onDone={done} />
        </BudgetDecision>
      )}
      {approval?.can_withdraw && (
        <div>
          <WithdrawApproval requestId={approval.id} kind="budget" onDone={done} />
        </div>
      )}
    </div>
  );
}

/** «Marta Ferri (Sponsor)»: chi decide i passi aperti. */
function chi(t: ReturnType<typeof useT>, open: Step[]): string {
  return open
    .map((s) => {
      const [role, names] = s.approver.split(" · ");
      return names ? t("budget.whoDecides.approverRole", { name: names, role }) : s.approver;
    })
    .join(", ");
}

/**
 * Un trasferimento tra due aree in attesa: chi decide, il comando per deciderlo e quelli di chi l'ha chiesto
 * («Sollecita», «Ritira»). Non riguarda nessuna richiesta: si decide qui e in «Da fare».
 */
export function DecideTransfer({
  approval,
  onDone,
}: {
  approval: NonNullable<AllocationTransfer["approval"]>;
  onDone: () => void;
}) {
  const t = useT();
  const open = approval.steps.filter((s) => s.decision === "pending");
  const step = open.find((s) => s.can_decide);
  return (
    <div className="flex flex-col gap-2 border-l-2 border-accent pl-3 text-[13px]" data-testid="trasferimento-decidi">
      {open.length > 0 && <p className="m-0 font-semibold">{t("separation.transfer", { who: chi(t, open) })}</p>}
      {step && <DecideStep key={step.id} step={step} outcome={false} conditions={false} onDone={onDone} />}
      {(approval.can_remind || approval.can_withdraw) && (
        <div className="flex flex-wrap items-center gap-2">
          {approval.can_remind && <RemindApproval request={approval} onDone={onDone} />}
          {approval.can_withdraw && <WithdrawApproval requestId={approval.id} kind="transfer" onDone={onDone} short />}
        </div>
      )}
    </div>
  );
}

/** Il rimando all'approvazione di un trasferimento: chi può decidere trova lì i pulsanti. */
export function OpenApproval({ elementKey }: { elementKey: string }) {
  const t = useT();
  return (
    <Link
      to="/e/$key"
      params={{ key: elementKey }}
      search={{ tab: "approvals" }}
      className="block text-[12px] text-accent underline"
    >
      {t("separation.open")}
    </Link>
  );
}
