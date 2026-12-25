// L'elenco delle sedute: la vista del telefono e, per chi la preferisce, anche del computer.
import { Link } from "@tanstack/react-router";
import type { GovBody, MeetingSummary } from "../../../api";
import { useT } from "../../../i18n/react";
import { MEETING_STATUS, bodyBeside, canChange, sessionName, sessionWhen } from "./calendarParts";

export function SessionList({
  sessions,
  bodies,
  onOpen,
}: {
  sessions: MeetingSummary[];
  bodies: GovBody[];
  onOpen: (m: MeetingSummary) => void;
}) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-col p-0" data-testid="calendario-elenco">
      {sessions.map((m) => (
        <li key={m.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-2">
          <span
            className={`shrink-0 font-mono text-[12.5px] tabular sm:w-60 ${m.status === "cancelled" ? "line-through" : ""}`}
          >
            {sessionWhen(m.scheduled_at, m.duration_minutes)}
          </span>
          <Link
            to="/governance/meetings/$id"
            params={{ id: m.id }}
            className="min-w-0 grow basis-full text-fg no-underline hover:underline sm:basis-0"
          >
            <span className="font-semibold">{sessionName(m)}</span>{" "}
            {bodyBeside(m) && <span className="text-[12px] text-muted">{bodyBeside(m)}</span>}
          </Link>
          <span className="text-[12px] text-muted tabular">
            {t("work.governance.decidedCount", { decided: m.decided, total: m.items })} · {t(MEETING_STATUS[m.status])}
          </span>
          {canChange(m, bodies) && (
            <button
              type="button"
              className="touch-44 inline-flex items-center text-[12.5px] text-accent underline md:min-h-0"
              aria-label={t("bodies.cal.changeOf", { name: sessionName(m) })}
              onClick={() => onOpen(m)}
            >
              {t("bodies.cal.change")}
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}
