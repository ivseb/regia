// «Ricalcola chi firma» su un passo di ruolo aperto, dopo una riorganizzazione: chi amministra l'iter chiede di
// cercare di nuovo il ruolo sull'oggetto, sull'unità responsabile e sopra di essa (internal/engine/approval/signer_level.go).
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { Step } from "../../api";
import { separationApi } from "../../api/separationApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";

export function RecomputeSigners({ step, onDone }: { step: Step; onDone: () => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const close = () => {
    setOpen(false);
    setReason("");
    run.reset();
  };
  const run = useMutation({
    mutationFn: () => separationApi.recompute(step.id, reason.trim()),
    onSuccess: () => {
      close();
      onDone();
    },
  });
  if (!step.can_recompute) return null;
  return (
    <>
      <div className="pl-4 md:pl-7">
        <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(true)}>
          {t("separation.recompute.open")}
        </button>
      </div>
      {open && (
        <Dialog title={t("separation.recompute.title")} onClose={close}>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (reason.trim()) run.mutate();
            }}
          >
            <p className="m-0 text-[13.5px]">{t("separation.recompute.intro", { approver: step.approver })}</p>
            <label className="flex flex-col gap-1">
              <span className="label">{t("separation.recompute.reason")}</span>
              <textarea
                className="field min-h-20"
                required
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
              <span className="text-[12px] text-muted">{t("separation.recompute.reasonHelp")}</span>
            </label>
            <ErrorNote error={run.error} />
            <div className="flex flex-wrap gap-2">
              <button className="btn btn-primary touch-44" disabled={!reason.trim() || run.isPending}>
                {t("separation.recompute.confirm")}
              </button>
              <button type="button" className="btn touch-44" onClick={close}>
                {t("separation.recompute.cancel")}
              </button>
            </div>
          </form>
        </Dialog>
      )}
    </>
  );
}
