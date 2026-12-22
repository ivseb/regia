// «Firma in attesa»: per una richiesta di approvazione aperta dice chi la aspetta,
// da quando, entro quando, e dà le azioni: «Sollecita», «Scala a…» (riassegna il passo) e «Ritira». È un
// componente unico, fatto dei pezzi che c'erano già sui cancelli di fase (WithdrawApproval.tsx,
// ReassignStep.tsx); lo usa il documento controllato (Knowledge.tsx). Il server dice chi può cosa
// (can_remind, can_withdraw, can_reassign): qui si mostra solo ciò che chi guarda può fare.
import type { ApprovalRequestMore } from "../../api/approvalsApi";
import { ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ReassignStep } from "./ReassignStep";
import { RemindApproval, WithdrawApproval } from "./WithdrawApproval";
import { useDocumentRule } from "../knowledge/useDocumentRule";

export function WaitingSignature({ request, onDone }: { request: ApprovalRequestMore; onDone: () => void }) {
  const t = useT();
  const regola = useDocumentRule();
  if (request.status !== "pending") return null;
  const open = request.steps.filter((s) => s.decision === "pending");
  const when = ago(request.requested_at);
  const managers = regola.data?.managers ?? [];
  return (
    <div className="flex flex-col gap-1.5 border-l-2 border-hair pl-3 text-[12.5px]" data-testid="firma-in-attesa">
      <p className="m-0 text-muted">
        {request.requested_by
          ? t("signature.chiesta", { name: request.requested_by, when })
          : t("signature.requestedNoName", { when })}
      </p>
      <RemindApproval request={request} onDone={onDone} noDueText={t("signature.noDeadline")} />
      {open.length > 0 && !open.some((s) => s.can_reassign) && (
        <p className="m-0 text-muted" data-testid="firma-scala-chi">
          {managers.length > 0
            ? t("signature.escalateWhoName", { names: managers.join(", ") })
            : t("signature.escalateWho")}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {/* «Scala a…»: chi amministra l'iter sposta il passo su un'altra persona, con il motivo. */}
        {open.map((s) => (
          <ReassignStep key={s.id} step={s} onDone={onDone} escalate />
        ))}
        {request.can_withdraw && <WithdrawApproval requestId={request.id} kind="stage" onDone={onDone} />}
      </div>
      {/* «Scala a…» dice di chi è il passo e che la persona la sceglie chi scala. */}
      {open
        .filter((s) => s.can_reassign)
        .map((s) => (
          <p key={s.id} className="m-0 text-muted" data-testid="firma-scala-a">
            {t("signature.scalaA", { approver: s.approver })}
          </p>
        ))}
    </div>
  );
}
