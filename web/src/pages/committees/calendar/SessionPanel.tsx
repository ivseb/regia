// La seduta aperta dal calendario: quando, dove, a che punto è e chi ha prenotato. Chi gestisce il calendario la
// modifica o la annulla da qui; ordine del giorno, decisioni e verbale stanno nella pagina della seduta.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { GovBody, MeetingSummary } from "../../../api";
import { agendaApi } from "../../../api/agendaApi";
import { bodyCalendarApi, type Scope } from "../../../api/bodyCalendarApi";
import { ErrorNote, useSingleSubmission } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { EditSession } from "./EditSession";
import { MEETING_STATUS, ScopeChoice, bodyBeside, canChange, sessionWhen, useCalendarRefresh } from "./calendarParts";

export type Outcome = { kind: "changed" | "cancelled"; count: number };

export function SessionPanel({
  m,
  bodies,
  onDone,
}: {
  m: MeetingSummary;
  bodies: GovBody[];
  onDone: (o: Outcome) => void;
}) {
  const t = useT();
  const [mode, setMode] = useState<"" | "edit" | "cancel">("");
  const editable = canChange(m, bodies);
  const body = bodies.find((b) => b.id === m.body_id);
  if (mode === "edit")
    return (
      <EditSession
        m={m}
        body={body}
        onDone={(count) => onDone({ kind: "changed", count })}
        onLeave={() => setMode("")}
      />
    );
  if (mode === "cancel")
    return <CancelSession m={m} onDone={(count) => onDone({ kind: "cancelled", count })} onLeave={() => setMode("")} />;
  return (
    <div className="flex flex-col gap-3" data-testid="seduta-aperta">
      <div className="flex flex-col gap-0.5">
        <span className="font-semibold first-letter:uppercase">{sessionWhen(m.scheduled_at, m.duration_minutes)}</span>
        {bodyBeside(m) && <span>{m.body}</span>}
        {m.location && <span className="text-muted">{m.location}</span>}
        {m.link && (
          <a href={m.link} target="_blank" rel="noreferrer noopener" className="text-accent">
            {t("work.governance.linkText")}
          </a>
        )}
        <span className="text-[12.5px] text-muted">
          {t(MEETING_STATUS[m.status])}
          {m.series_id && ` · ${t("bodies.cal.repeats")}`}
          {" · "}
          {t("bodies.cal.items", { count: m.items })}
        </span>
      </div>
      {m.capacity !== null && <Seats m={m} />}
      <div className="flex flex-wrap items-center gap-2">
        <Link to="/governance/meetings/$id" params={{ id: m.id }} className="btn btn-primary touch-44 no-underline">
          {t("bodies.cal.open")}
        </Link>
        {editable && (
          <button type="button" className="btn touch-44" onClick={() => setMode("edit")}>
            {t("bodies.cal.edit")}
          </button>
        )}
        {editable && (
          <button type="button" className="btn touch-44" onClick={() => setMode("cancel")}>
            {t("committees.seduta.annulla")}
          </button>
        )}
      </div>
      <a
        href={bodyCalendarApi.icsUrl(m.id)}
        download
        className="touch-44 inline-flex w-fit items-center text-[12.5px] text-accent underline"
      >
        {t("bodies.cal.download")}
      </a>
    </div>
  );
}

/** Quanti posti sono presi e da chi: i nomi arrivano solo a chi gestisce il calendario. */
function Seats({ m }: { m: MeetingSummary }) {
  const t = useT();
  const slots = useQuery({
    queryKey: ["agenda", "slots", m.body_id],
    queryFn: () => agendaApi.slots({ body: m.body_id }),
    enabled: m.booked > 0,
  });
  const bookers = slots.data?.items.find((s) => s.meeting_id === m.id)?.bookers ?? [];
  return (
    <div className="flex flex-col gap-1 text-[12.5px]" data-testid="seduta-posti">
      <span>{t("agenda.seduta.seats", { booked: m.booked, capacity: m.capacity ?? 0 })}</span>
      {bookers.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
          {bookers.map((b) => (
            <li key={b.key}>
              <span className="font-mono">{b.key}</span> {b.title}
              {b.by && <span className="text-muted"> · {t("bodies.finestre.da", { name: b.by })}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function CancelSession({
  m,
  onDone,
  onLeave,
}: {
  m: MeetingSummary;
  onDone: (count: number) => void;
  onLeave: () => void;
}) {
  const t = useT();
  const refresh = useCalendarRefresh();
  const [scope, setScope] = useState<Scope>("one");
  const [reason, setReason] = useState("");
  const preview = useQuery({
    queryKey: ["meetings", "cancel", m.id, scope],
    queryFn: () => bodyCalendarApi.previewCancel(m.id, scope),
    retry: false,
  });
  const cancel = useSingleSubmission({
    mutationFn: () => bodyCalendarApi.cancel(m.id, { scope, reason }),
    onSuccess: (r) => {
      refresh();
      onDone(r.meetings);
    },
  });
  const p = preview.data;
  return (
    <form
      className="flex flex-col gap-3"
      data-testid="annulla-seduta"
      onSubmit={(e) => {
        e.preventDefault();
        cancel.mutate();
      }}
    >
      <p className="m-0 font-semibold">{sessionWhen(m.scheduled_at, m.duration_minutes)}</p>
      {m.series_id && <ScopeChoice value={scope} onChange={setScope} />}
      {p && (
        <p className="m-0 text-[12.5px]" data-testid="annulla-anteprima">
          {p.meetings > 1 && t("bodies.cal.cancelsMany", { count: p.meetings }) + " "}
          {p.bookings > 0 && t("agenda.finestre.fall", { count: p.bookings }) + " "}
          {t("bodies.sposta.notified", { count: p.notified })}
        </p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("committees.seduta.cancelWhy")}</span>
        <textarea
          className="field min-h-14"
          required
          maxLength={2000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <ErrorNote error={cancel.error ?? preview.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-danger touch-44" disabled={!reason.trim() || cancel.isPending}>
          {p && p.meetings > 1
            ? t("bodies.cal.cancelMany", { count: p.meetings })
            : t("committees.seduta.cancelConfirm")}
        </button>
        <button type="button" className="btn touch-44" onClick={onLeave}>
          {t("agenda.indietro")}
        </button>
      </div>
    </form>
  );
}
