// «togli» un punto dall'ordine del giorno. Se qualcuno l'aveva prenotato riceve un avviso: prima lo si dice, e si può
// scrivere il motivo che leggerà.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { MeetingDetail } from "../../api";
import { useMeetingApi } from "../../api/cabSessionApi";
import type { AgendaItemMore } from "../../api/committeesApi";
import { ConfirmStep } from "../../components/ConfirmStep";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

export function RemoveAgendaItem({
  meetingId,
  item,
  onDone,
}: {
  meetingId: string;
  item: AgendaItemMore;
  onDone: (m: MeetingDetail) => void;
}) {
  const t = useT();
  const meetings = useMeetingApi();
  const [reason, setReason] = useState("");
  const remove = useMutation({ mutationFn: () => meetings.removeItem(meetingId, item.key, reason), onSuccess: onDone });
  return (
    <div className="flex min-w-0 flex-col items-end gap-1 text-[12px]">
      {item.booked_by ? (
        <ConfirmStep
          link
          danger
          label={t("work.governance.remove")}
          question={t("governance.sedute.remove.question", { item: item.key })}
          confirmLabel={t("governance.sedute.remove.confirm")}
          effects={[t("governance.sedute.remove.booked", { name: item.booked_by })]}
          disabled={remove.isPending}
          onConfirm={() => remove.mutate()}
          testId="togli-punto"
        >
          <label className="flex flex-col gap-1 text-[13px]">
            {t("governance.sedute.remove.reason")}
            <input className="field" maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
        </ConfirmStep>
      ) : (
        <button
          className="text-muted underline hover:text-danger"
          disabled={remove.isPending}
          onClick={() => remove.mutate()}
        >
          {t("work.governance.remove")}
        </button>
      )}
      <ErrorNote error={remove.error} />
    </div>
  );
}
