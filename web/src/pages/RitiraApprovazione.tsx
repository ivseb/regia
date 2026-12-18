// Ritiro e sollecito di una richiesta di approvazione (approvazioniApi.ts; verifica di usabilità, B1 e G8).
// Si usano nella sezione Approvazioni di una richiesta (ElementSections.tsx) e nella finanza (Finance.tsx)
// per i budget inviati e i trasferimenti in attesa.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { approvazioniApi, type ApprovalRequestMore } from "../approvazioniApi";
import { ErrorNote, ago, date } from "../ui";
import { useT } from "../i18n/react";

export type WithdrawKind = "stage" | "budget" | "transfer";

/** «Ritira la richiesta di approvazione»: chiede la motivazione, poi chiude l'approvazione come ritirata. */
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
  const run = useMutation({
    mutationFn: () => approvazioniApi.withdraw(requestId, reason),
    onSuccess: () => {
      setOpen(false);
      setReason("");
      onDone();
    },
  });
  const hint =
    kind === "stage" ? t("ritiro.hintStage") : kind === "budget" ? t("ritiro.hintBudget") : t("ritiro.hintTransfer");
  if (!open)
    return (
      <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(true)}>
        {short ? t("ritiro.buttonShort") : t("ritiro.button")}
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
        <span className="label">{t("ritiro.reason")}</span>
        <textarea className="field min-h-16" required value={reason} onChange={(e) => setReason(e.target.value)} />
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-danger touch-44" disabled={run.isPending || !reason.trim()}>
          {t("ritiro.confirm")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("ritiro.cancel")}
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
  // Chi ha ricevuto il sollecito (L8): «mandato a Anna, Bruno» invece di «mandato a chi deve decidere».
  const [sent, setSent] = useState<string[] | null>(null);
  const run = useMutation({
    mutationFn: () => approvazioniApi.remind(request.id),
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
          {request.overdue ? t("sollecito.overdue", { date: date(due) }) : t("sollecito.due", { date: date(due) })}
        </span>
      )}
      {!due && noDueText && (
        <span className="text-muted" data-testid="firma-senza-scadenza">
          {noDueText}
        </span>
      )}
      {request.reminded_at && (
        <span className="text-muted">{t("sollecito.last", { when: ago(request.reminded_at) })}</span>
      )}
      {request.can_remind && !sent && (
        <button type="button" className="btn touch-44" disabled={run.isPending} onClick={() => run.mutate()}>
          {t("sollecito.button")}
        </button>
      )}
      {sent && (
        <span role="status" className="text-ok" data-testid="sollecito-mandato">
          {sent.length === 0
            ? t("sollecito.done")
            : sent.length === 1
              ? t("sollecito.doneOne", { names: sent[0] })
              : t("sollecito.doneMany", { count: sent.length, names: sent.join(", ") })}
        </span>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}
