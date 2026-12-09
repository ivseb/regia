// «Agenda degli organi» nella scheda di un progetto, di una richiesta o di un work package: il pulsante per
// prenotare la finestra di un organo prenotabile (con la nota e gli allegati dell'elemento, o uno caricato
// al volo), poi le prenotazioni con la data promessa per l'esito e l'esito consegnato.
import { useState, type ChangeEvent, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { collab } from "../../api";
import { ErrorNote, SectionTitle, useInvioUnico } from "../../ui";
import { useT } from "../../i18n/react";
import { agendaApi, AGENDA_KEYS, type Booking, type Slot, type SlotsBody } from "../../agendaApi";
import { Chip } from "../DaFareParti";
import { AllegatiPrenotazione, ScadenzaEsito, bytesOf, dayOf, slotWhen } from "./parti";

/** Ci sono organi prenotabili? Serve alla scheda per decidere se mostrarsi. */
export function useOrganiPrenotabili() {
  return useQuery({ queryKey: ["agenda", "slots", "open"], queryFn: () => agendaApi.slots({ open: true }), staleTime: 60_000 });
}

export function AgendaElemento({ refKey }: { refKey: string }) {
  const t = useT();
  const organi = useOrganiPrenotabili();
  const bookings = useQuery({ queryKey: ["agenda", "element", refKey], queryFn: () => agendaApi.elementBookings(refKey) });
  const [scelto, setScelto] = useState<string | null>(null);
  const bodies = organi.data?.bodies ?? [];
  const items = bookings.data?.items ?? [];
  return (
    <section className="flex flex-col gap-4" aria-label={t("agenda.elemento.titolo")} data-testid="agenda-elemento">
      <SectionTitle>{t("agenda.elemento.titolo")}</SectionTitle>
      <p className="m-0 max-w-2xl text-[13px] text-muted">{t("agenda.elemento.aiuto")}</p>
      <ErrorNote error={organi.error ?? bookings.error} />
      {bodies.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {bodies.map((b) => (
            <button
              key={b.id}
              type="button"
              className={`btn touch-44 ${scelto === b.id ? "" : "btn-primary"}`}
              aria-expanded={scelto === b.id}
              onClick={() => setScelto(scelto === b.id ? null : b.id)}
              data-testid="prenota-organo"
            >
              {t("agenda.elemento.prenota", { body: b.name })}
            </button>
          ))}
        </div>
      )}
      {organi.data && bodies.length === 0 && <p className="m-0 text-[13px] text-muted">{t("agenda.elemento.nessunOrgano")}</p>}
      {scelto && (
        <Prenota
          key={scelto}
          refKey={refKey}
          body={bodies.find((b) => b.id === scelto)!}
          slots={(organi.data?.items ?? []).filter((s) => s.body_id === scelto && s.open)}
          onDone={() => setScelto(null)}
        />
      )}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("agenda.elemento.prenotazioni")}>
          {items.map((b) => (
            <Voce key={b.id} b={b} />
          ))}
        </ul>
      )}
      {bookings.data && items.length === 0 && <p className="m-0 text-[13px] text-muted">{t("agenda.elemento.nessuna")}</p>}
    </section>
  );
}

function Prenota({ refKey, body, slots, onDone }: { refKey: string; body: SlotsBody; slots: Slot[]; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [meeting, setMeeting] = useState(slots[0]?.meeting_id ?? "");
  const [note, setNote] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<unknown>(null);
  const atts = useQuery({ queryKey: ["attachments", refKey], queryFn: () => collab.attachments(refKey) });
  const book = useInvioUnico({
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
  return (
    <form className="flex max-w-2xl flex-col gap-4 border-l-2 border-accent pl-3" onSubmit={submit} data-testid="prenota-pannello">
      <h4 className="m-0 text-[15px] font-semibold">{t("agenda.prenota.titolo", { body: body.name })}</h4>
      <fieldset className="m-0 flex flex-col border-0 p-0">
        <legend className="label pb-1">{t("agenda.prenota.finestra")}</legend>
        {slots.length === 0 && <p className="m-0 text-[13px] text-muted">{t("agenda.prenota.nessunaLibera")}</p>}
        {slots.map((s) => (
          <label key={s.meeting_id} className="touch-44 flex items-start gap-2 border-b border-hair py-2 md:min-h-0">
            <input type="radio" name="finestra" className="mt-1" checked={meeting === s.meeting_id} onChange={() => setMeeting(s.meeting_id)} />
            <span className="flex min-w-0 flex-col">
              <span className="font-semibold first-letter:uppercase">{slotWhen(s)}</span>
              <span className="text-[12.5px] text-muted">
                {s.location && <>{s.location} · </>}
                {t("agenda.finestre.posti", { free: s.free, capacity: s.capacity })} · {t("agenda.prenota.minuti", { minutes: s.slot_minutes })}
              </span>
            </span>
          </label>
        ))}
      </fieldset>
      <label className="flex flex-col gap-1">
        <span className="label">{t("agenda.prenota.nota")}</span>
        <textarea className="field min-h-20" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} placeholder={t("agenda.prenota.notaEsempio")} />
      </label>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label pb-1">{t("agenda.prenota.allegati")}</legend>
        <p className="m-0 text-[12.5px] text-muted">{t("agenda.prenota.allegatiAiuto")}</p>
        {(atts.data?.items ?? []).map((a) => (
          <label key={a.id} className="flex items-center gap-2 border-b border-hair py-1.5">
            <input type="checkbox" checked={chosen.includes(a.id)} onChange={() => toggle(a.id)} />
            <span className="min-w-0 break-all">{a.name}</span>
            <span className="text-[12px] text-muted tabular">{bytesOf(a.size_bytes)}</span>
          </label>
        ))}
        {atts.data && atts.data.items.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("agenda.prenota.nessunAllegato")}</p>}
        <label className="btn touch-44 mt-1 inline-flex cursor-pointer items-center self-start py-1 text-[12.5px]">
          {uploading ? t("agenda.prenota.caricamento") : t("agenda.prenota.carica")}
          <input type="file" multiple className="sr-only" onChange={upload} disabled={uploading} data-testid="prenota-carica" />
        </label>
        <ErrorNote error={uploadError} />
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={book.isPending || uploading || !meeting}>
          {t("agenda.prenota.conferma")}
        </button>
        <button type="button" className="btn touch-44" onClick={onDone}>
          {t("agenda.indietro")}
        </button>
      </div>
      <ErrorNote error={book.error} />
    </form>
  );
}

const STATO = { booked: "agenda.stato.booked", held: "agenda.stato.held", cancelled: "agenda.stato.cancelled" } as const;

function Voce({ b }: { b: Booking }) {
  const t = useT();
  const qc = useQueryClient();
  const cancel = useInvioUnico({
    mutationFn: () => agendaApi.cancel(b.meeting_id, b.id),
    onSuccess: () => {
      for (const k of AGENDA_KEYS) qc.invalidateQueries({ queryKey: k });
    },
  });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-3" data-testid="prenotazione">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-[15px] font-semibold">{b.body}</span>
        <Link to="/governance/sedute/$id" params={{ id: b.meeting_id }} className="text-[13px] text-accent underline">
          <span className="first-letter:uppercase">{slotWhen({ scheduled_at: b.scheduled_at, duration_minutes: null })}</span>
        </Link>
        <Chip tone={b.status === "cancelled" ? "danger" : ""}>{t(STATO[b.status])}</Chip>
      </div>
      {b.promised_at && b.status !== "cancelled" && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-2 gap-y-1 text-[13.5px]" data-testid="esito-atteso">
          <span className="font-semibold">
            {b.delivered_at ? t("agenda.esito.consegnatoDa", { body: b.body }) : t("agenda.esito.atteso", { body: b.body, date: dayOf(b.promised_at) })}
          </span>
          <ScadenzaEsito date={b.promised_at} late={b.late} delivered={!!b.delivered_at} deliveredLate={b.delivered_late} />
          {b.milestone_key && <span className="text-[12.5px] text-muted">{t("agenda.esito.milestone", { key: b.milestone_key })}</span>}
        </p>
      )}
      {b.status === "held" && !b.promised_at && <p className="m-0 text-[13px] text-muted">{t("agenda.esito.nonPromesso", { body: b.body })}</p>}
      {b.outcome_note && <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13.5px]">{b.outcome_note}</p>}
      {b.note && <p className="m-0 max-w-2xl whitespace-pre-wrap text-[13px] text-muted">{t("agenda.nostraNota", { note: b.note })}</p>}
      <AllegatiPrenotazione files={b.attachments} />
      {b.status === "cancelled" && b.cancel_reason && <p className="m-0 text-[12.5px] text-muted">{b.cancel_reason}</p>}
      {b.can_cancel && (
        <button type="button" className="touch-44 inline-flex items-center self-start text-[12.5px] text-muted underline hover:text-danger md:min-h-0" disabled={cancel.isPending} onClick={() => window.confirm(t("agenda.annullaConferma")) && cancel.mutate()}>
          {t("agenda.annulla")}
        </button>
      )}
      <ErrorNote error={cancel.error} />
    </li>
  );
}
