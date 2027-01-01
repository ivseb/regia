// «Approva il verbale»: da quel momento il testo non cambia più, quindi prima si dice che cosa gli manca. Chi approva può
// comunque proseguire.
import type { MeetingDetail } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { useT } from "../../i18n/react";
import { itemNames, undecided } from "./minutesModel";

export function ApproveMinutes({
  m,
  missing,
  busy,
  onRegenerate,
  onApprove,
}: {
  m: MeetingDetail;
  missing: MeetingDetail["items"];
  busy: boolean;
  onRegenerate: () => void;
  onApprove: () => void;
}) {
  const t = useT();
  const open = undecided(m.items);
  return (
    <ConfirmStep
      label={t("work.governance.approveMinutes")}
      question={t("governance.sedute.minutes.confirmTitle")}
      confirmLabel={t("governance.sedute.minutes.confirm")}
      disabled={busy}
      onConfirm={onApprove}
      testId="verbale"
      effects={[
        t("governance.sedute.minutes.confirmText"),
        missing.length > 0 && (
          <span className="font-semibold text-danger">
            {t("governance.sedute.minutes.missing", { count: missing.length, items: itemNames(missing) })}
          </span>
        ),
        open.length > 0 && t("governance.sedute.minutes.undecided", { count: open.length, items: itemNames(open) }),
        !m.quorum.reached &&
          t("governance.sedute.minutes.noQuorum", { present: m.quorum.present, required: m.quorum.required }),
      ]}
    >
      {missing.length > 0 && (
        <div className="flex flex-col items-start gap-1">
          <button type="button" className="btn touch-44" onClick={onRegenerate}>
            {t("work.governance.regenerate")}
          </button>
          <span className="text-[12px] text-muted">{t("governance.sedute.minutes.regenerateHint")}</span>
        </div>
      )}
    </ConfirmStep>
  );
}
