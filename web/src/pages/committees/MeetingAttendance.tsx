import { useMeetingApi } from "../../api/cabSessionApi";
import { useMutation } from "@tanstack/react-query";
import type { MeetingDetail } from "../../api";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

/** Da quando la seduta inizia contano presenze, quorum, decisioni e verbale. */
export function meetingStarted(m: MeetingDetail): boolean {
  return m.status === "held" || m.status === "minuted";
}

export function Attendance({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const portfolioApi = useMeetingApi();
  const t = useT();
  const save = useMutation({
    mutationFn: (p: { member_id: string; present: boolean }) => portfolioApi.attendance(m.id, [p]),
    onSuccess: onDone,
  });
  const editable = m.can_manage && (m.status === "planned" || m.status === "convened" || m.status === "held");
  const q = m.quorum;
  // Prima dell'inizio nessuno è assente e il quorum non è mancato: si leggono i convocati e quanti ne serviranno.
  const started = meetingStarted(m);
  return (
    <section className="flex flex-col gap-2" data-testid="presenze-seduta">
      <SectionTitle>{started ? t("work.governance.attendance") : t("work.governance.invited")}</SectionTitle>
      {started ? (
        <p className={`m-0 flex items-baseline gap-2 ${q.reached ? "text-ok" : "text-danger"}`}>
          <span className="font-mono text-[22px] font-bold tabular">{q.present}</span>
          <span className="text-[12.5px]">
            {t("work.governance.quorumLine", {
              count: q.present,
              required: q.required,
              voting: q.voting,
              status: q.reached ? t("work.governance.quorumReached") : t("work.governance.quorumNot"),
            })}
          </span>
        </p>
      ) : (
        m.status !== "cancelled" && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("work.governance.quorumNeeded", { count: q.required, voting: q.voting })}
          </p>
        )
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {m.attendance.map((a) => (
          <li key={a.member_id} className="flex items-center gap-2 border-b border-hair py-1.5">
            <label className="flex flex-1 items-center gap-2">
              <input
                type="checkbox"
                checked={a.present}
                disabled={!editable || save.isPending}
                onChange={(e) => save.mutate({ member_id: a.member_id, present: e.target.checked })}
              />
              <span>{a.name}</span>
              <span className="text-[12px] text-muted">
                {a.member_id === m.chair_id
                  ? t("work.governance.roleChair")
                  : a.member_id === m.secretary_id
                    ? t("work.governance.roleSecretary")
                    : ""}
                {!a.voting ? t("work.governance.noVote") : ""}
              </span>
            </label>
            {(started || a.present) && (
              <span className={`text-[12px] ${a.present ? "font-semibold" : "text-muted"}`}>
                {a.present ? t("work.governance.present") : t("work.governance.absent")}
              </span>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={save.error} />
    </section>
  );
}
