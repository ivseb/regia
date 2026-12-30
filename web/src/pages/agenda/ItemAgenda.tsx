import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
// Prenotare la finestra di un organo, dove il processo lo chiede: il blocco che aspetta
// l'organo (cancello, approvazione, valutazione, documento) porta «Prenota la prossima finestra di…» con le date
// libere; per il resto c'è «Porta a un comitato…» in «Altro». Le prenotazioni, con la data promessa per l'esito e
// l'esito consegnato, si vedono dove sta il passo (scheda Avanzamento). La scheda «Agenda degli organi» non c'è più.
import { useState, type ChangeEvent, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { collab } from "../../api";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { opensGovernance } from "../../lib/orgReach";
import { agendaApi, AGENDA_KEYS, type Booking, type Slot, type SlotsBody } from "../../api/agendaApi";
import { Chip } from "../todo/TodoParts";
import { BookingAttachments, DeadlineOutcome, bytesOf, dayOf, slotWhen } from "./parts";

/** Ci sono organi prenotabili? Serve alla scheda per decidere se mostrarsi. */
export function useBookableBodies() {
  const me = useMe().data;
  return useQuery({
    queryKey: ["agenda", "slots", "open"],
    queryFn: () => agendaApi.slots({ open: true }),
    // Le date libere degli organi le legge chi apre «Organi e sedute» (orgReach.ts), come il server.
    enabled: moduleOn(me, "demand") && opensGovernance(me),
    staleTime: 60_000,
  });
}

const norm = (n: string) => n.trim().toLowerCase();

/** Si prenota nel punto del percorso in cui il processo chiede l'organo: il blocco che lo dice porta questa azione. */
export function BookNext({ refKey, organo }: { refKey: string; organo?: string | null }) {
  const t = useT();
  const organi = useBookableBodies();
  const bookings = useQuery({
    queryKey: ["agenda", "element", refKey],
    queryFn: () => agendaApi.elementBookings(refKey),
    enabled: moduleOn(useMe().data, "demand") && !!organo,
  });
  const [open, setOpen] = useState(false);
  const body = organo ? organi.data?.bodies.find((b) => norm(b.name) === norm(organo)) : undefined;
  if (!body || !organi.data) return null;
  const mine = (bookings.data?.items ?? []).filter((b) => b.body_id === body.id && b.status !== "cancelled");
  const slots = organi.data.items.filter((s) => s.body_id === body.id && s.open);
  return (
    <div className="flex min-w-0 flex-col gap-1.5" data-testid="prenota-nel-percorso">
      {mine.length > 0 ? (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("agenda.elemento.bookings")}>
          {mine.map((b) => (
            <Entry key={b.id} b={b} />
          ))}
        </ul>
      ) : slots.length === 0 ? (
        <NoWindow body={body.name} />
      ) : (
        <>
          <button
            type="button"
            className="btn touch-44 self-start"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            data-testid="prenota-organo"
          >
            {t("agenda.percorso.book", { body: body.name })}
          </button>
          {!open && (
            <span className="text-[12.5px] text-muted">
              {t("agenda.percorso.freeOnes", {
                dates: slots
                  .slice(0, 3)
                  .map((x) => slotWhen(x))
                  .join(" · "),
              })}
            </span>
          )}
        </>
      )}
      {open && mine.length === 0 && slots.length > 0 && (
        <Book refKey={refKey} body={body} slots={slots} onDone={() => setOpen(false)} />
      )}
    </div>
  );
}

/** Senza finestre libere non c'è niente da prenotare: si dice chi ne apre di nuove. */
function NoWindow({ body }: { body: string }) {
  const t = useT();
  return (
    <p className="m-0 text-[12.5px] text-muted" data-testid="nessuna-finestra">
      {t("agenda.book.noneFree", { body })}
    </p>
  );
}

/** Le prenotazioni dell'elemento agli organi, con l'esito promesso e consegnato: stanno dove sta il passo (Avanzamento). */
export function ElementBookings({ refKey }: { refKey: string }) {
  const t = useT();
  const bookings = useQuery({
    queryKey: ["agenda", "element", refKey],
    queryFn: () => agendaApi.elementBookings(refKey),
    enabled: moduleOn(useMe().data, "demand"),
  });
  const items = bookings.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-1" aria-label={t("agenda.elemento.bookings")} data-testid="agenda-elemento">
      <SectionTitle>{t("agenda.elemento.sedute")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((b) => (
          <Entry key={b.id} b={b} />
        ))}
      </ul>
    </section>
  );
}

/** Il numero di prenotazioni (non annullate) dell'elemento: decide se la scheda dell'avanzamento le mostra. */
export function useBookingCount(refKey: string): number {
  const q = useQuery({
    queryKey: ["agenda", "element", refKey],
    queryFn: () => agendaApi.elementBookings(refKey),
    enabled: moduleOn(useMe().data, "demand"),
    staleTime: 30_000,
  });
  return (q.data?.items ?? []).length;
}

/** Fuori dal processo: «Porta a un comitato…» da «Altro». Vale per progetto, richiesta e work package ancora aperti. */
export function useBringToCommittee(detail: { element: { type: string; state_category: string } }) {
  const organi = useBookableBodies();
  const el = detail.element;
  const eligible = AGENDA_TYPES.includes(el.type) && el.state_category !== "done" && el.state_category !== "cancelled";
  return { eligible, canBook: eligible && (organi.data?.bodies.length ?? 0) > 0 };
}

export const AGENDA_TYPES = ["project", "business_request", "work_package"];

export function BringToCommittee({
  refKey,
  open,
  setOpen,
  onSeen,
}: {
  refKey: string;
  open: boolean;
  setOpen: (v: boolean) => void;
  onSeen: () => void;
}) {
  const t = useT();
  const organi = useBookableBodies();
  const [bodyId, setBodyId] = useState("");
  const [done, setDone] = useState(false);
  const bodies = organi.data?.bodies ?? [];
  if (!open && !done) return null;
  const body = bodies.find((b) => b.id === (bodyId || bodies[0]?.id));
  return (
    <section
      aria-label={t("agenda.porta.titolo")}
      className="flex max-w-2xl min-w-0 flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]"
      data-testid="porta-comitato"
    >
      {done && !open ? (
        <p role="status" className="m-0 flex flex-wrap items-baseline gap-x-3">
          <span>{t("agenda.porta.fatto")}</span>
          <button
            type="button"
            className="text-accent underline"
            onClick={() => {
              setDone(false);
              onSeen();
            }}
          >
            {t("agenda.porta.vedi")}
          </button>
        </p>
      ) : (
        <>
          <h3 className="m-0 text-[13px] font-semibold">{t("agenda.porta.titolo")}</h3>
          {bodies.length > 1 && (
            <label className="flex max-w-md flex-col gap-1">
              <span className="label">{t("agenda.porta.organo")}</span>
              <Select className="field" value={body?.id ?? ""} onChange={(e) => setBodyId(e.target.value)}>
                {bodies.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.name}
                  </option>
                ))}
              </Select>
            </label>
          )}
          {body && (
            <Book
              key={body.id}
              refKey={refKey}
              body={body}
              slots={(organi.data?.items ?? []).filter((s) => s.body_id === body.id && s.open)}
              onDone={() => {
                setOpen(false);
                setDone(true);
              }}
              onCancel={() => setOpen(false)}
            />
          )}
        </>
      )}
    </section>
  );
}

export function Book({
  refKey,
  body,
  slots,
  onDone,
  onCancel = onDone,
}: {
  refKey: string;
  body: SlotsBody;
  slots: Slot[];
  onDone: () => void;
  /** «Indietro»: chiude senza aver prenotato. */
  onCancel?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [meeting, setMeeting] = useState(slots[0]?.meeting_id ?? "");
  const [note, setNote] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<unknown>(null);
  const atts = useQuery({ queryKey: ["attachments", refKey], queryFn: () => collab.attachments(refKey) });
  const book = useSingleSubmission({
    mutationFn: () => agendaApi.book(meeting, { element: refKey, note, attachment_ids: chosen }),
    onSuccess: () => {
      for (const k of AGENDA_KEYS) qc.invalidateQueries({ queryKey: k });
      onDone();
    },
  });
  const upload = async (e: ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (!files.length) return;
    setUploading(true);
    setUploadError(null);
    try {
      const ids: string[] = [];
      for (const f of files) ids.push((await collab.upload(refKey, f)).id);
      await qc.invalidateQueries({ queryKey: ["attachments", refKey] });
      setChosen((c) => [...c, ...ids]);
    } catch (err) {
      setUploadError(err);
    } finally {
      setUploading(false);
    }
  };
  const toggle = (id: string) => setChosen((c) => (c.includes(id) ? c.filter((x) => x !== id) : [...c, id]));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    book.mutate();
  };
  if (slots.length === 0)
    return (
      <div className="flex flex-col items-start gap-2">
        <NoWindow body={body.name} />
        <button type="button" className="btn touch-44" onClick={onCancel}>
          {t("agenda.indietro")}
        </button>
      </div>
    );
  return (
    <form
      className="flex max-w-2xl flex-col gap-4 border-l-2 border-accent pl-3"
      onSubmit={submit}
      data-testid="prenota-pannello"
    >
      <h4 className="m-0 text-[15px] font-semibold">{t("agenda.book.titolo", { body: body.name })}</h4>
      <fieldset className="m-0 flex flex-col border-0 p-0">
        <legend className="label pb-1">{t("agenda.book.finestra")}</legend>
        {slots.map((s) => (
          <label key={s.meeting_id} className="touch-44 flex items-start gap-2 border-b border-hair py-2 md:min-h-0">
            <input
              type="radio"
              name="finestra"
              className="mt-1"
              checked={meeting === s.meeting_id}
              onChange={() => setMeeting(s.meeting_id)}
            />
            <span className="flex min-w-0 flex-col">
              <span className="font-semibold first-letter:uppercase">{slotWhen(s)}</span>
              <span className="text-[12.5px] text-muted">
                {s.location && <>{s.location} · </>}
                {t("agenda.finestre.seats", { free: s.free, capacity: s.capacity })} ·{" "}
                {t("agenda.book.minuti", { minutes: s.slot_minutes })}
              </span>
            </span>
          </label>
        ))}
      </fieldset>
      <label className="flex flex-col gap-1">
        <span className="label">{t("agenda.book.nota")}</span>
        <textarea
          className="field min-h-20"
          maxLength={2000}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder={t("agenda.book.noteExample")}
        />
      </label>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label pb-1">{t("agenda.book.allegati")}</legend>
        <p className="m-0 text-[12.5px] text-muted">{t("agenda.book.attachmentsHelp")}</p>
        {(atts.data?.items ?? []).map((a) => (
          <label key={a.id} className="flex items-center gap-2 border-b border-hair py-1.5">
            <input type="checkbox" checked={chosen.includes(a.id)} onChange={() => toggle(a.id)} />
            <span className="min-w-0 break-all">{a.name}</span>
            <span className="text-[12px] text-muted tabular">{bytesOf(a.size_bytes)}</span>
          </label>
        ))}
        {atts.data && atts.data.items.length === 0 && (
          <p className="m-0 text-[12.5px] text-muted">{t("agenda.book.noAttachment")}</p>
        )}
        <label className="btn touch-44 mt-1 inline-flex cursor-pointer items-center self-start py-1 text-[12.5px]">
          {uploading ? t("agenda.book.caricamento") : t("agenda.book.carica")}
          <input
            type="file"
            multiple
            className="sr-only"
            onChange={upload}
            disabled={uploading}
            data-testid="prenota-carica"
          />
        </label>
        <ErrorNote error={uploadError} />
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={book.isPending || uploading || !meeting}>
          {t("agenda.book.conferma")}
        </button>
        <button type="button" className="btn touch-44" onClick={onCancel}>
          {t("agenda.indietro")}
        </button>
      </div>
      <ErrorNote error={book.error} />
    </form>
  );
}

const STATO = {
  booked: "agenda.stato.booked",
  held: "agenda.stato.held",
  cancelled: "agenda.stato.cancelled",
} as const;

export function Entry({ b }: { b: Booking }) {
  const t = useT();
  const qc = useQueryClient();
  const cancel = useSingleSubmission({
    mutationFn: () => agendaApi.cancel(b.meeting_id, b.id),
    onSuccess: () => {
      for (const k of AGENDA_KEYS) qc.invalidateQueries({ queryKey: k });
    },
  });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-3" data-testid="prenotazione">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-[15px] font-semibold">{b.body}</span>
        <Link to="/governance/meetings/$id" params={{ id: b.meeting_id }} className="text-[13px] text-accent underline">
          <span className="first-letter:uppercase">
            {slotWhen({ scheduled_at: b.scheduled_at, duration_minutes: null })}
          </span>
        </Link>
        <Chip tone={b.status === "cancelled" ? "danger" : ""}>{t(STATO[b.status])}</Chip>
      </div>
      {b.promised_at && b.status !== "cancelled" && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-2 gap-y-1 text-[13.5px]" data-testid="esito-atteso">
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
          {b.milestone_key && (
            <span className="text-[12.5px] text-muted">{t("agenda.esito.milestone", { key: b.milestone_key })}</span>
          )}
        </p>
      )}
      {b.status === "held" && !b.promised_at && (
        <p className="m-0 text-[13px] text-muted">{t("agenda.esito.notPromised", { body: b.body })}</p>
      )}
      {b.outcome_note && <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13.5px]">{b.outcome_note}</p>}
      {b.note && (
        <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13px] text-muted">
          {t("agenda.ourNote", { note: b.note })}
        </p>
      )}
      <BookingAttachments files={b.attachments} />
      {b.status === "cancelled" && b.cancel_reason && <p className="m-0 text-[12.5px] text-muted">{b.cancel_reason}</p>}
      {b.can_cancel && (
        <button
          type="button"
          className="touch-44 inline-flex items-center self-start text-[12.5px] text-muted underline hover:text-danger md:min-h-0"
          disabled={cancel.isPending}
          onClick={() => window.confirm(t("agenda.cancelConfirm")) && cancel.mutate()}
        >
          {t("agenda.annulla")}
        </button>
      )}
      <ErrorNote error={cancel.error} />
    </li>
  );
}
