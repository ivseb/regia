// Chi decide un budget inviato, e il comando per deciderlo: in Finanza e in «Budget e costi» della richiesta. Chi può
// decidere (o amministra l'organizzazione, e decide d'ufficio) lo fa lì, senza cercare la scheda Approvazioni.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { useT } from "../i18n/react";
import { Trans } from "../i18n/Trans";
import { DecidiPasso } from "./DecidiPasso";
import { useRefreshElement } from "./ElementSections";

/**
 * «In approvazione: decide Marta Ferri (Sponsor).» dai passi aperti della richiesta di approvazione. Il passo si
 * legge «Sponsor · Marta Ferri» (ruolo e persone) o con il solo nome; senza passi leggibili resta la frase generale.
 */
export function BudgetChiDecide({ elementKey, requestId, onDone }: { elementKey: string; requestId: string | null; onDone?: () => void }) {
  const t = useT();
  const refresh = useRefreshElement(elementKey);
  const el = useQuery({ queryKey: ["element", elementKey], queryFn: () => api.element(elementKey), enabled: !!requestId, retry: false });
  const open = (el.data?.approvals.find((a) => a.id === requestId)?.steps ?? []).filter((s) => s.decision === "pending" || s.decision === "");
  const step = open.find((s) => s.can_decide);
  if (open.length === 0) {
    return (
      <p className="m-0 text-[13px] text-muted">
        <Trans k="budget.fin.inApproval" slots={{ link: <Link to="/approvazioni" className="text-accent underline">{t("budget.fin.leMieApprovazioni")}</Link> }} />
      </p>
    );
  }
  const who = open.map((s) => {
    const [role, names] = s.approver.split(" · ");
    return names ? t("ondata2.c.budget.approverRole", { name: names, role }) : s.approver;
  });
  return (
    <div className="flex flex-col gap-2 text-[13px]" data-testid="budget-chi-decide">
      <p className="m-0 flex flex-col gap-0.5">
        <span className="font-semibold">{t("ondata2.c.budget.decides", { who: who.join(", ") })}</span>
        {!step && <span className="text-[12.5px] text-muted">{t("ondata2.c.budget.decidesHint")}</span>}
      </p>
      {step && (
        <DecidiPasso
          key={step.id}
          step={step}
          outcome={false}
          onDone={() => {
            refresh();
            onDone?.();
          }}
        />
      )}
    </div>
  );
}

/** Il rimando all'approvazione di un trasferimento: chi può decidere trova lì i pulsanti. */
export function ApriApprovazione({ elementKey }: { elementKey: string }) {
  const t = useT();
  return (
    <Link to="/e/$key" params={{ key: elementKey }} search={{ scheda: "approvazioni" }} className="block text-[12px] text-accent underline">
      {t("separazione.apri")}
    </Link>
  );
}
