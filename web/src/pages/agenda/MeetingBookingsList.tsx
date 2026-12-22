// Le prenotazioni di una seduta (pages/committees/Governance.tsx, MeetingPage): per ogni punto prenotato chi l'ha
// prenotato, la nota e gli allegati scaricabili; a seduta svolta chi presiede o verbalizza promette entro
// quando darà l'esito e, a suo tempo, lo consegna.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { agendaApi, AGENDA_KEYS, type Booking } from "../../api/agendaApi";
import { Chip } from "../todo/TodoParts";
import { BookingAttachments, DeadlineOutcome, dayOf } from "./parts";

export function MeetingBookingsList({ meetingId }: { meetingId: string }) {
  const t = useT();
  const list = useQuery({
    queryKey: ["agenda", "meeting", meetingId],
    queryFn: () => agendaApi.meetingBookings(meetingId),
  });
  const d = list.data;
  if (list.error) return <ErrorNote error={list.error} />;
  if (!d || (d.window.capacity == null && d.items.length === 0)) return null;
  const attive = d.items.filter((b) => b.status !== "cancelled");
  const annullate = d.items.filter((b) => b.status === "cancelled");
  return (
    <section className="flex flex-col gap-2" aria-label={t("agenda.seduta.titolo")} data-testid="prenotazioni-seduta">
      <SectionTitle
        aside={
          d.window.capacity != null && (
            <span className="font-mono text-[12px] text-muted tabular">
              {t("agenda.seduta.seats", { booked: d.window.booked, capacity: d.window.capacity })}
            </span>
          )
        }
      >
        {t("agenda.seduta.titolo")}
      </SectionTitle>
      {attive.length === 0 && <p className="m-0 text-[13px] text-muted">{t("agenda.seduta.nessuna")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {attive.map((b) => (
          <Riga key={b.id} b={b} />
        ))}
      </ul>
      {annullate.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("agenda.seduta.annullate", { count: annullate.length, keys: annullate.map((b) => b.key).join(", ") })}
        </p>
      )}
    </section>
  );
}

function Riga({ b }: { b: Booking }) {
  const t = useT();
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-3" data-testid="prenotazione-seduta">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link
          to="/e/$key"
          params={{ key: b.key }}
          className="font-mono text-[13px] font-medium text-accent no-underline hover:underline"
        >
          {b.key}
        </Link>
        <span className="min-w-0 text-[15px] font-semibold [overflow-wrap:anywhere]">{b.title}</span>
        {b.booked_by && (
          <span className="text-[12.5px] text-muted">{t("agenda.seduta.bookedBy", { name: b.booked_by })}</span>
        )}
      </div>
      {b.note && <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13.5px]">{b.note}</p>}
      <BookingAttachments files={b.attachments} />
      {b.promised_at && (
        <p
          className="m-0 flex flex-wrap items-baseline gap-x-2 gap-y-1 text-[13.5px]"
          data-testid="esito-atteso-seduta"
        >
          <span className="font-semibold">
            {b.delivered_at
              ? t("agenda.esito.deliveredBy", { body: b.body })
              : t("agenda.esito.atteso", { body: b.body, date: dayOf(b.promised_at) })}
          </span>
          <DeadlineOutcome
            date={b.promised_at}
            late={b.late}
            delivered={!!b.delivered_at}
            deliveredLate={b.delivered_late}
          />
        </p>
      )}
      {b.outcome_note && <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13.5px] text-muted">{b.outcome_note}</p>}
      {b.status === "held" && b.delivered_at == null && b.can_promise && <Promise b={b} />}
      {b.status === "held" && !b.promised_at && !b.can_promise && (
        <Chip>{t("agenda.esito.notPromised", { body: b.body })}</Chip>
      )}
    </li>
  );
}

/** Chi presiede o verbalizza: la data promessa e la consegna dell'esito. */
function Promise({ b }: { b: Booking }) {
  const t = useT();
  const qc = useQueryClient();
  const [date, setDate] = useState(b.promised_at ?? b.proposed_promise ?? "");
  const [note, setNote] = useState("");
  const [esito, setOutcome] = useState("");
  const [apri, setOpenAction] = useState(false);
  const refresh = () => {
    for (const k of AGENDA_KEYS) qc.invalidateQueries({ queryKey: k });
  };
  const promise = useSingleSubmission({
    mutationFn: () => agendaApi.promise(b.meeting_id, b.id, { promised_at: date, note }),
    onSuccess: refresh,
  });
  const deliver = useSingleSubmission({
    mutationFn: () => agendaApi.deliver(b.meeting_id, b.id, { note: esito }),
    onSuccess: refresh,
  });
  const prom = (e: FormEvent) => {
    e.preventDefault();
    promise.mutate();
  };
  const cons = (e: FormEvent) => {
    e.preventDefault();
    deliver.mutate();
  };
  return (
    <div className="flex max-w-2xl flex-col gap-3 border-l-2 border-accent pl-3">
      {b.by_admin && (
        <p className="m-0 text-[12.5px] text-muted">{t("agenda.seduta.automatically", { who: b.officers ?? "" })}</p>
      )}
      <form className="flex flex-col gap-2" onSubmit={prom} data-testid="promessa-esito">
        <div className="flex flex-wrap items-end gap-3">
          <label className="flex flex-col gap-1">
            <span className="label">
              {b.promised_at ? t("agenda.seduta.changeDate") : t("agenda.seduta.promiseWithin")}
            </span>
            <input
              className="field"
              type="date"
              required
              value={date}
              onChange={(e) => setDate(e.target.value)}
              data-testid="promessa-data"
            />
          </label>
          <button className="btn btn-primary touch-44" disabled={promise.isPending || !date}>
            {b.promised_at ? t("agenda.seduta.updateDate") : t("agenda.seduta.promise")}
          </button>
        </div>
        {!b.promised_at && b.proposed_promise && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("agenda.seduta.proposta", { days: b.outcome_days, date: dayOf(b.proposed_promise) })}
          </p>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{b.by_admin ? t("agenda.seduta.motivazione") : t("agenda.seduta.promisedNote")}</span>
          <input
            className="field"
            maxLength={2000}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            required={b.by_admin}
          />
        </label>
        <ErrorNote error={promise.error} />
      </form>
      {apri ? (
        <form className="flex flex-col gap-2" onSubmit={cons} data-testid="consegna-esito">
          <label className="flex flex-col gap-1">
            <span className="label">{b.by_admin ? t("agenda.seduta.outcomeReason") : t("agenda.seduta.esito")}</span>
            <textarea
              className="field min-h-20"
              maxLength={4000}
              value={esito}
              onChange={(e) => setOutcome(e.target.value)}
              placeholder={t("agenda.seduta.outcomeExample")}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary touch-44" disabled={deliver.isPending}>
              {t("agenda.seduta.delivery")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setOpenAction(false)}>
              {t("agenda.indietro")}
            </button>
          </div>
          <ErrorNote error={deliver.error} />
        </form>
      ) : (
        <button
          type="button"
          className="btn touch-44 self-start"
          onClick={() => setOpenAction(true)}
          data-testid="apri-consegna"
        >
          {t("agenda.seduta.deliveryOpen")}
        </button>
      )}
    </div>
  );
}
