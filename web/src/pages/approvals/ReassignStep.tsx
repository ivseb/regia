// Riassegnare un passo di approvazione fermo, dalla scheda Approvazioni della richiesta (ElementApprovals.tsx).
// Chi amministra l'iter sceglie una persona precisa e scrive perché; il passo resta con la riga
// «Riassegnato da … a … il …» (internal/engine/approval/reassign.go, reassignApi.ts). Qui anche la riga del
// passo salito di livello perché nessuno poteva firmare (internal/engine/approval/signer_climb.go).
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { Step } from "../../api";
import { riassegnaApi } from "../../api/reassignApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { Dialog } from "../../components/work-ui";

/** La riga sotto un passo riassegnato: da chi a chi, quando, chi l'ha fatto e perché. */
export function ReassignedNote({ step }: { step: Step }) {
  const t = useT();
  if (!step.reassigned_at) return null;
  return (
    <p className="m-0 pl-4 md:pl-7 text-[12.5px] text-muted [overflow-wrap:anywhere]" data-testid="passo-riassegnato">
      {t("reassign.note", {
        from: step.reassigned_from ?? "?",
        to: step.approver,
        date: fmtDate(step.reassigned_at),
        by: step.reassigned_by ?? "?",
        reason: step.reassign_reason ?? "",
      })}
    </p>
  );
}

/** La riga sotto un passo salito di livello: da dove e perché (separazione dei compiti). */
export function ClimbedNote({ step }: { step: Step }) {
  const t = useT();
  if (!step.climbed_from) return null;
  const text =
    step.climbed_from === "element"
      ? t("reassign.climbed.element")
      : t("reassign.climbed.unit", { unit: step.climbed_from_unit ?? "?" });
  return (
    <p className="m-0 pl-4 md:pl-7 text-[12.5px] text-muted [overflow-wrap:anywhere]" data-testid="passo-salito">
      {text}
    </p>
  );
}

/** Il pulsante «Riassegna…» su un passo aperto e il dialogo con la persona e la motivazione. */
export function ReassignStep({ step, onDone, escalate }: { step: Step; onDone: () => void; escalate?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [member, setMember] = useState("");
  const [reason, setReason] = useState("");
  const close = () => {
    setOpen(false);
    setMember("");
    setReason("");
    run.reset();
  };
  const run = useMutation({
    mutationFn: () => riassegnaApi.reassign(step.id, member, reason.trim()),
    onSuccess: () => {
      close();
      onDone();
    },
  });
  if (!step.can_reassign) return null;
  const ready = member !== "" && reason.trim() !== "";
  return (
    <>
      <div className={escalate ? "" : "pl-4 md:pl-7"}>
        <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(true)}>
          {escalate ? t("signature.scala") : t("reassign.open")}
        </button>
      </div>
      {open && (
        <Dialog title={t("reassign.title")} onClose={close}>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (ready) run.mutate();
            }}
          >
            <p className="m-0 text-[13.5px]">{t("reassign.intro", { approver: step.approver })}</p>
            <div className="flex flex-col gap-1">
              <span className="label" aria-hidden="true">
                {t("reassign.who")}
              </span>
              <EntitySelect
                kind="member"
                aria-label={t("reassign.who")}
                memory="riassegna.persona"
                filter={(o) => !o.requester}
                value={member}
                onChange={(v) => setMember(v)}
              />
            </div>
            <label className="flex flex-col gap-1">
              <span className="label">{t("reassign.reason")}</span>
              <textarea
                className="field min-h-20"
                required
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
              <span className="text-[12px] text-muted">{t("reassign.reasonHelp")}</span>
            </label>
            <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5 text-[12.5px] text-muted">
              <li>{t("reassign.p.inbox")}</li>
              <li>{t("reassign.p.history")}</li>
              <li>{t("reassign.p.decisions")}</li>
            </ul>
            <ErrorNote error={run.error} />
            <div className="flex flex-wrap gap-2">
              <button className="btn btn-primary touch-44" disabled={!ready || run.isPending}>
                {t("reassign.confirm")}
              </button>
              <button type="button" className="btn touch-44" onClick={close}>
                {t("reassign.cancel")}
              </button>
            </div>
          </form>
        </Dialog>
      )}
    </>
  );
}
