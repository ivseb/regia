// Le finestre di un organo prenotabile (pages/Governance.tsx, nell'elenco degli organi): chi presiede o
// verbalizza le pubblica a ripetizione e vede quelle in arrivo con i posti liberi. A 375 px sono una lista.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { ErrorNote, SectionTitle, useInvioUnico } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { agendaApi, type Slot } from "../../agendaApi";
import type { GovBody } from "../../api";
import { Chip } from "../DaFareParti";
import { slotWhen } from "./parti";

const pad = (n: number) => String(n).padStart(2, "0");
const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
};

export function FinestreOrgano({ body }: { body: GovBody }) {
  const t = useT();
  const slots = useQuery({ queryKey: ["agenda", "slots", body.id], queryFn: () => agendaApi.slots({ body: body.id }) });
  const items = slots.data?.items ?? [];
  const libere = items.filter((s) => s.open).length;
  const [open, setOpen] = useState(false);
  return (
    <section className="mt-1 flex flex-col gap-2 border-l-2 border-hair pl-3" aria-label={t("agenda.finestre.titolo", { body: body.name })} data-testid="finestre-organo">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <button type="button" className="touch-44 inline-flex items-center text-[13px] font-semibold text-accent underline md:min-h-0" aria-expanded={open} onClick={() => setOpen(!open)}>
          {t("agenda.finestre.titolo", { body: body.name })}
        </button>
        <span className="text-[12.5px] text-muted">{t("agenda.finestre.libere", { count: libere })}</span>
      </div>
      {open && (
        <div className="flex flex-col gap-4">
          {body.can_manage && <Pubblica body={body} />}
          <ErrorNote error={slots.error} />
          {slots.data && items.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("agenda.finestre.nessuna")}</p>}
          {items.length > 0 && (
            <ul className="m-0 flex list-none flex-col p-0">
              {items.map((s) => (
                <Riga key={s.meeting_id} slot={s} canManage={body.can_manage} />
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}

function Riga({ slot, canManage }: { slot: Slot; canManage: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [annulla, setAnnulla] = useState(false);
  const [reason, setReason] = useState("");
  const cancel = useInvioUnico({
    mutationFn: () => agendaApi.cancelSlot(slot.meeting_id, reason),
    onSuccess: () => {
      setAnnulla(false);
      for (const k of [["agenda"], ["meetings"], ["bodies"]]) qc.invalidateQueries({ queryKey: k });
    },
  });
  const chiusa = slot.status !== "planned" && slot.status !== "convened";
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2" data-testid="finestra">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link to="/governance/sedute/$id" params={{ id: slot.meeting_id }} className="text-[14px] font-semibold text-fg no-underline hover:underline">
          <span className="first-letter:uppercase">{slotWhen(slot)}</span>
        </Link>
        {slot.location && <span className="text-[12.5px] text-muted">{slot.location}</span>}
        <Chip tone={slot.free === 0 ? "flag" : ""}>{t("agenda.finestre.posti", { free: slot.free, capacity: slot.capacity })}</Chip>
        {chiusa && <Chip>{t(`lavoro.governance.status.${slot.status as "held"}`)}</Chip>}
        {canManage && !chiusa && (
          <button type="button" className="touch-44 ml-auto inline-flex items-center text-[12px] text-muted underline hover:text-danger md:min-h-0" onClick={() => setAnnulla(!annulla)}>
            {t("agenda.finestre.annulla")}
          </button>
        )}
      </div>
      {annulla && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            cancel.mutate();
          }}
        >
          <label className="flex flex-col gap-1 text-[12.5px]">
            <span className="text-muted">{t("agenda.finestre.perche")}</span>
            <input className="field" required maxLength={2000} value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
          {slot.booked > 0 && <p className="m-0 text-[12.5px] text-muted">{t("agenda.finestre.cadono", { count: slot.booked })}</p>}
          <div className="flex gap-2">
            <button className="btn btn-primary touch-44" disabled={cancel.isPending || !reason.trim()}>
              {t("agenda.finestre.confermaAnnulla")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setAnnulla(false)}>
              {t("agenda.indietro")}
            </button>
          </div>
          <ErrorNote error={cancel.error} />
        </form>
      )}
    </li>
  );
}

/** Pubblica finestre ricorrenti: «ogni martedì alle 10 per 6 settimane, 2 ore, 4 iniziative». */
function Pubblica({ body }: { body: GovBody }) {
  const t = useT();
  const qc = useQueryClient();
  const slotMin = body.slot_minutes ?? 30;
  const [from, setFrom] = useState(today());
  const [weeks, setWeeks] = useState("6");
  const [weekday, setWeekday] = useState("2");
  const [time, setTime] = useState("10:00");
  const [duration, setDuration] = useState("120");
  const [capacity, setCapacity] = useState(String(Math.max(1, Math.floor(120 / slotMin))));
  const [location, setLocation] = useState("");
  const [done, setDone] = useState<{ created: number; existing: number } | null>(null);
  const publish = useMutation({
    mutationFn: () =>
      agendaApi.publish(body.id, { from, weeks: Number(weeks), weekday: Number(weekday), time, duration: Number(duration), capacity: Number(capacity), location: location || undefined }),
    onSuccess: (r) => {
      setDone({ created: r.created.length, existing: r.existing });
      for (const k of [["agenda"], ["meetings"], ["bodies"]]) qc.invalidateQueries({ queryKey: k });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setDone(null);
    publish.mutate();
  };
  return (
    <form className="flex flex-col gap-3" onSubmit={submit} data-testid="pubblica-finestre">
      <SectionTitle>{t("agenda.pubblica.titolo")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("agenda.pubblica.aiuto", { minutes: slotMin })}</p>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.dal")}</span>
          <input className="field" type="date" required value={from} onChange={(e) => setFrom(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.giorno")}</span>
          <Select className="field" value={weekday} onChange={(e) => setWeekday(e.target.value)}>
            {[1, 2, 3, 4, 5, 6, 7].map((d) => (
              <option key={d} value={String(d)}>
                {fmtDate(new Date(2024, 0, d), { weekday: "long" })}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.ora")}</span>
          <input className="field" type="time" required value={time} onChange={(e) => setTime(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.settimane")}</span>
          <input className="field font-mono" type="number" min={1} max={52} required value={weeks} onChange={(e) => setWeeks(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.durata")}</span>
          <input className="field font-mono" type="number" min={5} max={720} required value={duration} onChange={(e) => setDuration(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.posti")}</span>
          <input className="field font-mono" type="number" min={1} max={50} required value={capacity} onChange={(e) => setCapacity(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1 sm:col-span-2">
          <span className="label">{t("agenda.pubblica.luogo")}</span>
          <input className="field" maxLength={200} value={location} onChange={(e) => setLocation(e.target.value)} />
        </label>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <button className="btn btn-primary touch-44" disabled={publish.isPending}>
          {t("agenda.pubblica.invia")}
        </button>
        {done && (
          <span className="text-[12.5px] font-semibold text-ok" role="status" data-testid="finestre-pubblicate">
            {t("agenda.pubblica.fatto", { created: done.created, existing: done.existing })}
          </span>
        )}
      </div>
      <ErrorNote error={publish.error} />
    </form>
  );
}
