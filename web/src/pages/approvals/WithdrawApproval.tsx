// Ritiro e sollecito di una richiesta di approvazione (approvalsApi.ts).
// Si usano nella sezione Approvazioni di una richiesta (ElementApprovals.tsx) e nella finanza (Finance.tsx)
// per i budget inviati e i trasferimenti in attesa.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { approvalsApi, type ApprovalRequestMore } from "../../api/approvalsApi";
import { ErrorNote, ago, date } from "../../components/ui";
import { useT } from "../../i18n/react";

export type WithdrawKind = "stage" | "budget" | "transfer" | "campaign";

/** «Ritira la richiesta di approvazione», o «Ritira il budget per correggerlo»: chiede la motivazione, poi chiude l'approvazione come ritirata. */
export function WithdrawApproval({
  requestId,
  kind,
  onDone,
  short,
}: {
  requestId: string;
  kind: WithdrawKind;
  onDone: () => void;
  short?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const qc = useQueryClient();
  const run = useMutation({
    mutationFn: () => approvalsApi.withdraw(requestId, reason),
    onSuccess: () => {
      setOpen(false);
      setReason("");
      // Il budget ritirato torna una bozza: chi apre subito la sua scheda deve trovarlo già da scrivere.
      if (kind !== "stage") void qc.invalidateQueries({ queryKey: ["finance"] });
      onDone();
    },
  });
  const hint =
    kind === "stage"
      ? t("withdrawal.hintStage")
      : kind === "budget"
        ? t("withdrawal.hintBudget")
        : t(kind === "campaign" ? "withdrawal.hintCampaign" : "withdrawal.hintTransfer");
  if (!open)
    return (
      <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(true)}>
        {t(short ? "withdrawal.buttonShort" : kind === "budget" ? "withdrawal.buttonBudget" : "withdrawal.button")}
      </button>
    );
  return (
    <form
      className="flex w-full flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        run.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{hint}</p>
      <label className="flex flex-col gap-1">
        <span className="label">{t("withdrawal.reason")}</span>
        <textarea className="field min-h-16" required value={reason} onChange={(e) => setReason(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-danger touch-44" disabled={run.isPending || !reason.trim()}>
          {t("withdrawal.confirm")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("withdrawal.cancel")}
        </button>
      </div>
      <ErrorNote error={run.error} />
    </form>
  );
}

/** Scadenza della decisione e pulsante «Sollecita» per chi può sollecitare. */
export function RemindApproval({
  request,
  onDone,
  noDueText,
}: {
  request: ApprovalRequestMore;
  onDone: () => void;
  noDueText?: string;
}) {
  const t = useT();
  // Chi ha ricevuto il sollecito: «mandato a Anna, Bruno» invece di «mandato a chi deve decidere».
  const [sent, setSent] = useState<string[] | null>(null);
  const run = useMutation({
    mutationFn: () => approvalsApi.remind(request.id),
    onSuccess: (r) => {
      setSent(r?.to ?? []);
      onDone();
    },
  });
  if (request.status !== "pending") return null;
  const due = request.due_at ? new Date(new Date(request.due_at).getTime() - 86_400_000).toISOString() : null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
      {due && (
        <span className={request.overdue ? "font-semibold text-danger" : "text-muted"}>
          {request.overdue ? t("reminder.overdue", { date: date(due) }) : t("reminder.due", { date: date(due) })}
        </span>
      )}
      {!due && noDueText && (
        <span className="text-muted" data-testid="firma-senza-scadenza">
          {noDueText}
        </span>
      )}
      {request.reminded_at && (
        <span className="text-muted">{t("reminder.last", { when: ago(request.reminded_at) })}</span>
      )}
      {request.can_remind && !sent && (
        <button type="button" className="btn touch-44" disabled={run.isPending} onClick={() => run.mutate()}>
          {t("reminder.button")}
        </button>
      )}
      {sent && (
        <span role="status" className="text-ok" data-testid="sollecito-mandato">
          {sent.length === 0
            ? t("reminder.done")
            : sent.length === 1
              ? t("reminder.doneOne", { names: sent[0] })
              : t("reminder.doneMany", { count: sent.length, names: sent.join(", ") })}
        </span>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}
