import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api } from "../../api";
import { type PortalRequest } from "../../api/reportApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { CorrectionBox, ReturnReply } from "./PortalClarifications";
import { WithdrawBox } from "./PortalWithdrawal";

type RequestAction = PortalRequest["actions"][number];

// Per un rinvio con una domanda il comando di invio vive accanto alla risposta.
export function PortalRequestActions({
  r,
  sendAction,
  canEdit,
  onEdit,
  onTransition,
  onWithdraw,
}: {
  r: PortalRequest;
  sendAction?: RequestAction;
  canEdit: boolean;
  onEdit: () => void;
  onTransition: () => void;
  onWithdraw: () => void;
}) {
  const t = useT();
  const [comment, setComment] = useState("");
  // «Riprendi» riporta in Bozza e va reinviata a mano: prima si legge e si conferma.
  const [resuming, setResuming] = useState<string | null>(null);
  const act = useMutation({
    mutationFn: ({ to, comment }: { to: string; comment?: string }) => api.transition(r.id, to, comment),
    onSuccess: () => {
      setComment("");
      onTransition();
    },
  });
  const replyToSend = r.returned?.kind === "back" && !!r.edit && !!sendAction;

  const actions = r.actions.filter((a) => !(replyToSend && a.to === sendAction.to));
  const needsComment = actions.some((a) => a.comment_required);
  return (
    <>
      {r.edit && (
        <div className="flex flex-col gap-1.5">
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={!canEdit}
            onClick={onEdit}
            data-testid="portale-correggi"
          >
            {r.edit.sent ? t("portal.fix.button") : t("portal.return.edit")}
          </button>
          <span className="text-[12.5px] text-muted">
            {r.edit.sent ? t("portal.fix.hint") : t("portal.return.editHint")}
          </span>
        </div>
      )}
      {replyToSend && <ReturnReply r={r} sendTo={sendAction.to} onDone={onTransition} />}
      {actions.length > 0 && (
        <div className="flex flex-col gap-2">
          {needsComment && (
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{t("work.portal.reason")}</span>
              <textarea className="field min-h-16" value={comment} onChange={(e) => setComment(e.target.value)} />
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            {actions.map((a) => (
              <button
                key={a.to}
                className={`btn ${a.to === r.path.find((p) => p.state === "todo")?.name ? "btn-primary" : ""}`}
                disabled={act.isPending || !!a.blocked || (a.comment_required && !comment.trim())}
                title={a.blocked}
                onClick={() =>
                  r.category === "cancelled"
                    ? setResuming(a.to)
                    : act.mutate({ to: a.to, comment: a.comment_required ? comment : undefined })
                }
              >
                {a.label}
              </button>
            ))}
          </div>
          {/* un pulsante spento dice perché, con i nomi dei campi. */}
          {actions
            .filter((a) => a.blocked)
            .map((a) => (
              <p key={a.to} className="m-0 max-w-2xl text-[13px] text-muted" data-testid="portale-azione-bloccata">
                {a.missing && a.missing.length > 0
                  ? r.path[0]?.state === "current" && a.to === r.path[1]?.name
                    ? t("portal.azione.missingSubmission", { fields: a.missing.join(", ") })
                    : t("portal.azione.manca", { label: a.label, fields: a.missing.join(", ") })
                  : t("portal.azione.blocked", { label: a.label, why: (a.blocked ?? "").replace(/\.$/, "") })}
              </p>
            ))}
          {resuming && (
            <div className="flex max-w-2xl flex-col gap-2 border-l-2 border-flag pl-3" data-testid="riprendi-conferma">
              <p className="m-0 text-[13px]">{t("requesterWithdrawal.resume.what")}</p>
              <div className="flex flex-wrap gap-2">
                <button
                  className="btn btn-primary min-h-[44px] md:min-h-0"
                  disabled={act.isPending}
                  onClick={() => act.mutate({ to: resuming }, { onSuccess: () => setResuming(null) })}
                >
                  {t("requesterWithdrawal.resume.confirm")}
                </button>
                <button type="button" className="btn min-h-[44px] md:min-h-0" onClick={() => setResuming(null)}>
                  {t("requesterWithdrawal.cancel")}
                </button>
              </div>
            </div>
          )}
          <ErrorNote error={act.error} />
        </div>
      )}
      {r.withdraw && !r.edit && r.path.findIndex((x) => x.state === "current") >= 1 && <CorrectionBox r={r} />}
      {r.withdraw && <WithdrawBox r={r} onDone={onWithdraw} />}
    </>
  );
}
