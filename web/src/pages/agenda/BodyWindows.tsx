// Le finestre di un organo prenotabile (pages/Governance.tsx, nell'elenco degli organi): chi presiede o
// verbalizza le pubblica a ripetizione e vede quelle in arrivo con i posti liberi. A 375 px sono una lista.
// Le prossime date si leggono già a elenco chiuso; «Cambia giorno o ora» sposta una serie intera con le sue
// prenotazioni e avvisa gli interessati; la pubblicazione avvisa se una data cade in un giorno di festa.
import { useMemo, useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { agendaApi, type Slot } from "../../agendaApi";
import type { GovBody } from "../../api";
import { Chip } from "../TodoParts";
import { dayOf, slotWhen } from "./parts";

const pad = (n: number) => String(n).padStart(2, "0");
const today = () => {
  const d = new Date();
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
};
const refresh = (qc: ReturnType<typeof useQueryClient>) => {
  for (const k of [["agenda"], ["meetings"], ["bodies"]]) qc.invalidateQueries({ queryKey: k });
};
/** Giorno della settimana da 1 (lunedì) a 7 (domenica) e ora «HH:MM» di una finestra, come si leggono a schermo. */
const whenParts = (s: Slot) => {
  const d = new Date(s.scheduled_at);
  return { weekday: ((d.getDay() + 6) % 7) + 1, time: `${pad(d.getHours())}:${pad(d.getMinutes())}` };
};
const weekdayName = (n: number) => fmtDate(new Date(2024, 0, n), { weekday: "long" });

export function BodyWindows({ body, defaultOpen = false }: { body: GovBody; defaultOpen?: boolean }) {
  const t = useT();
  const slots = useQuery({ queryKey: ["agenda", "slots", body.id], queryFn: () => agendaApi.slots({ body: body.id }) });
  const items = slots.data?.items ?? [];
  const freeOnes = items.filter((s) => s.open).length;
  const [open, setOpen] = useState(defaultOpen);
  const [sposta, setMove] = useState<{ only?: Slot } | null>(null);
  // Le prossime date si leggono senza aprire niente: sono la prima cosa che chi presiede cerca.
  const upcoming = items.filter((s) => s.status === "planned" || s.status === "convened");
  // Il luogo dell'ultima serie: la prossima si propone nello stesso posto.
  const luogo = [...upcoming].reverse().find((s) => s.location)?.location ?? "";
  return (
    <section
      className="mt-1 flex flex-col gap-2 border-l-2 border-hair pl-3"
      aria-label={t("agenda.finestre.titolo", { body: body.name })}
      data-testid="finestre-organo"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <button
          type="button"
          className="touch-44 inline-flex items-center text-[13px] font-semibold text-accent underline md:min-h-0"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {t("agenda.finestre.titolo", { body: body.name })}
        </button>
        <span className="text-[12.5px] text-muted">{t("agenda.finestre.libere", { count: freeOnes })}</span>
      </div>
      {!open && upcoming.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="finestre-prossime">
          {t("bodies.finestre.prossime", {
            dates: upcoming
              .slice(0, 3)
              .map((s) => slotWhen({ scheduled_at: s.scheduled_at, duration_minutes: null }))
              .join(" · "),
          })}
          {upcoming.length > 3 ? t("bodies.finestre.altre", { count: upcoming.length - 3 }) : ""}
        </p>
      )}
      {open && (
        <div className="flex flex-col gap-4">
          {body.can_manage && <Pubblica body={body} luogo={luogo} />}
          <ErrorNote error={slots.error} />
          {slots.data && items.length === 0 && (
            <p className="m-0 text-[12.5px] text-muted">{t("agenda.finestre.nessuna")}</p>
          )}
          {body.can_manage && upcoming.length > 0 && (
            <div className="flex flex-col gap-2">
              <button
                type="button"
                className="touch-44 inline-flex w-fit items-center text-[13px] text-accent underline md:min-h-0"
                aria-expanded={!!sposta && !sposta.only}
                data-testid="cambia-serie"
                onClick={() => setMove(sposta && !sposta.only ? null : {})}
              >
                {t("bodies.sposta.apri")}
              </button>
              {sposta && (
                <MoveSeries
                  key={sposta.only?.meeting_id ?? "serie"}
                  slots={upcoming}
                  only={sposta.only}
                  onDone={() => setMove(null)}
                />
              )}
            </div>
          )}
          {items.length > 0 && (
            <ul className="m-0 flex list-none flex-col p-0">
              {items.map((s) => (
                <Riga key={s.meeting_id} slot={s} canManage={body.can_manage} onMove={() => setMove({ only: s })} />
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  );
}

function Riga({ slot, canManage, onMove }: { slot: Slot; canManage: boolean; onMove: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [annulla, setCancel] = useState(false);
  const [reason, setReason] = useState("");
  const cancel = useSingleSubmission({
    mutationFn: () => agendaApi.cancelSlot(slot.meeting_id, reason),
    onSuccess: () => {
      setCancel(false);
      refresh(qc);
    },
  });
  const chiusa = slot.status !== "planned" && slot.status !== "convened";
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2" data-testid="finestra">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link
          to="/governance/meetings/$id"
          params={{ id: slot.meeting_id }}
          className="text-[14px] font-semibold text-fg no-underline hover:underline"
        >
          <span className="first-letter:uppercase">{slotWhen(slot)}</span>
        </Link>
        {slot.location && <span className="text-[12.5px] text-muted">{slot.location}</span>}
        <Chip tone={slot.free === 0 ? "flag" : ""}>
          {t("agenda.finestre.posti", { free: slot.free, capacity: slot.capacity })}
        </Chip>
        {chiusa && <Chip>{t(`work.governance.status.${slot.status as "held"}`)}</Chip>}
        {canManage && !chiusa && (
          <button
            type="button"
            className="touch-44 ml-auto inline-flex items-center text-[12px] text-muted underline hover:text-danger md:min-h-0"
            onClick={() => setCancel(!annulla)}
          >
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
          {slot.booked > 0 && (
            <div className="flex flex-col gap-1 text-[12.5px]" data-testid="finestra-cadono">
              <p className="m-0 font-semibold">{t("agenda.finestre.cadono", { count: slot.booked })}</p>
              {(slot.bookers ?? []).length > 0 && (
                <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {(slot.bookers ?? []).map((b) => (
                    <li key={b.key}>
                      <span className="font-mono">{b.key}</span> {b.title}
                      {b.by ? <span className="text-muted"> · {t("bodies.finestre.da", { name: b.by })}</span> : null}
                    </li>
                  ))}
                </ul>
              )}
              <p className="m-0 text-muted">
                {t("bodies.finestre.spostaInvece")}{" "}
                <button type="button" className="text-accent underline" onClick={onMove} data-testid="sposta-invece">
                  {t("bodies.finestre.spostaQuesta")}
                </button>
              </p>
            </div>
          )}
          <label className="flex flex-col gap-1 text-[12.5px]">
            <span className="text-muted">{t("agenda.finestre.perche")}</span>
            <input
              className="field"
              required
              maxLength={2000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary touch-44" disabled={cancel.isPending || !reason.trim()}>
              {t("agenda.finestre.confermaAnnulla")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setCancel(false)}>
              {t("agenda.indietro")}
            </button>
          </div>
          <ErrorNote error={cancel.error} />
        </form>
      )}
    </li>
  );
}

/**
 * «Cambia giorno o ora»: una serie di finestre (stesso giorno e stessa ora) passa a un altro giorno o a un'altra ora.
 * Le finestre restano le stesse, con le prenotazioni; si vede prima cosa cambia e chi viene avvisato.
 */
function MoveSeries({ slots, only, onDone }: { slots: Slot[]; only?: Slot; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  // Le serie: finestre che condividono giorno della settimana e ora.
  const serie = useMemo(() => {
    const m = new Map<string, { weekday: number; time: string; list: Slot[] }>();
    for (const s of slots) {
      const p = whenParts(s);
      const k = `${p.weekday}|${p.time}`;
      m.set(k, { ...p, list: [...(m.get(k)?.list ?? []), s] });
    }
    return [...m.entries()].sort((a, b) => b[1].list.length - a[1].list.length);
  }, [slots]);
  const first = only ? whenParts(only) : null;
  const [key, setKey] = useState(first ? `${first.weekday}|${first.time}` : (serie[0]?.[0] ?? ""));
  const cur = first ?? serie.find(([k]) => k === key)?.[1];
  const [weekday, setWeekday] = useState(String(cur?.weekday ?? 1));
  const [time, setTime] = useState(cur?.time ?? "10:00");
  const meetings = only ? [only.meeting_id] : (serie.find(([k]) => k === key)?.[1].list ?? []).map((s) => s.meeting_id);
  const changed = !!cur && (Number(weekday) !== cur.weekday || time !== cur.time);
  const input = {
    meetings,
    weekday: Number(weekday) === cur?.weekday ? 0 : Number(weekday),
    time: time === cur?.time ? "" : time,
  };
  const preview = useQuery({
    queryKey: ["agenda", "sposta", meetings.join(","), input.weekday, input.time],
    queryFn: () => agendaApi.moveSlots({ ...input, preview: true }),
    enabled: changed && meetings.length > 0 && /^\d{2}:\d{2}$/.test(time),
    retry: false,
  });
  const [done, setDone] = useState<{ moves: number; notified: number } | null>(null);
  const run = useSingleSubmission({
    mutationFn: () => agendaApi.moveSlots(input),
    onSuccess: (r) => {
      setDone({ moves: r.moves.length, notified: r.notified });
      refresh(qc);
    },
  });
  const p = preview.data;
  const feste = (p?.moves ?? []).filter((m) => m.is_holiday);
  if (done) {
    return (
      <div className="flex flex-col gap-2" role="status" data-testid="serie-spostata">
        <p className="m-0 text-[13px] font-semibold text-ok">
          {t("bodies.sposta.fatto", { count: done.moves, notified: done.notified })}
        </p>
        <button type="button" className="btn touch-44 w-fit" onClick={onDone}>
          {t("bodies.sposta.chiudi")}
        </button>
      </div>
    );
  }
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-3"
      data-testid="sposta-serie"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        run.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{only ? t("bodies.sposta.aiutoUna") : t("bodies.sposta.aiuto")}</p>
      {!only && serie.length > 1 && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.sposta.quale")}</span>
          <Select
            className="field"
            value={key}
            onChange={(e) => {
              const s = serie.find(([k]) => k === e.target.value)?.[1];
              setKey(e.target.value);
              if (s) (setWeekday(String(s.weekday)), setTime(s.time));
            }}
          >
            {serie.map(([k, s]) => (
              <option key={k} value={k}>
                {t("bodies.sposta.serie", { day: weekdayName(s.weekday), time: s.time, count: s.list.length })}
              </option>
            ))}
          </Select>
        </label>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.sposta.nuovoGiorno")}</span>
          <Select className="field" value={weekday} onChange={(e) => setWeekday(e.target.value)}>
            {[1, 2, 3, 4, 5, 6, 7].map((d) => (
              <option key={d} value={String(d)}>
                {weekdayName(d)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.sposta.nuovaOra")}</span>
          <input className="field" type="time" required value={time} onChange={(e) => setTime(e.target.value)} />
        </label>
      </div>
      {changed && preview.isFetching && <p className="m-0 text-[12.5px] text-muted">{t("bodies.sposta.calcolo")}</p>}
      <ErrorNote error={preview.error} />
      {p && changed && (
        <div className="flex flex-col gap-1 text-[12.5px]" data-testid="sposta-anteprima">
          <p className="m-0">
            {t("bodies.sposta.anteprima", {
              count: p.moves.length,
              from: dayOf(p.moves[0]?.from),
              to: dayOf(p.moves[0]?.to),
              last: dayOf(p.moves[p.moves.length - 1]?.to),
            })}{" "}
            {p.bookings > 0
              ? t("bodies.sposta.prenotazioni", { count: p.bookings })
              : t("bodies.sposta.nessunaPrenotazione")}{" "}
            {t("bodies.sposta.avvisati", { count: p.notified })}
          </p>
          {feste.length > 0 && (
            <p className="m-0 font-semibold text-flag" role="alert" data-testid="sposta-feste">
              {t("bodies.sposta.feste", {
                dates: feste
                  .map((m) => dayOf(m.to, { day: "numeric", month: "short" }) + (m.holiday ? ` (${m.holiday})` : ""))
                  .join(", "),
              })}
            </p>
          )}
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary touch-44"
          disabled={run.isPending || !changed || !p}
          data-testid="sposta-conferma"
        >
          {t("bodies.sposta.conferma", { count: meetings.length })}
        </button>
        <button type="button" className="btn touch-44" onClick={onDone}>
          {t("agenda.indietro")}
        </button>
      </div>
      <ErrorNote error={run.error} />
    </form>
  );
}

/** Pubblica finestre ricorrenti: «ogni martedì alle 10 per 6 settimane, 2 ore, 4 iniziative». */
function Pubblica({ body, luogo }: { body: GovBody; luogo: string }) {
  const t = useT();
  const qc = useQueryClient();
  const slotMin = body.slot_minutes ?? 30;
  const [from, setFrom] = useState(today());
  const [weeks, setWeeks] = useState("6");
  const [weekday, setWeekday] = useState("2");
  const [time, setTime] = useState("10:00");
  const [duration, setDuration] = useState("120");
  const [capacity, setCapacity] = useState(String(Math.max(1, Math.floor(120 / slotMin))));
  // Il luogo si propone uguale a quello delle finestre già pubblicate, finché non lo si scrive a mano.
  const [place, setPlace] = useState<string | null>(null);
  const location = place ?? luogo;
  const [skip, setSkip] = useState(false);
  const [done, setDone] = useState<{ created: number; existing: number; skipped: number } | null>(null);
  const input = {
    from,
    weeks: Number(weeks),
    weekday: Number(weekday),
    time,
    duration: Number(duration),
    capacity: Number(capacity),
    location: location || undefined,
  };
  // Le date che cadono in una festa o in una chiusura dell'organizzazione si vedono prima di pubblicare.
  const check = useQuery({
    queryKey: ["agenda", "feste", body.id, from, weeks, weekday, time],
    queryFn: () => agendaApi.publish(body.id, { ...input, preview: true }),
    enabled: !!from && Number(weeks) >= 1 && Number(weeks) <= 52 && /^\d{2}:\d{2}$/.test(time),
    retry: false,
  });
  const feste = check.data?.holidays ?? [];
  const publish = useMutation({
    mutationFn: () => agendaApi.publish(body.id, { ...input, skip_holidays: skip }),
    onSuccess: (r) => {
      setDone({ created: r.created.length, existing: r.existing, skipped: r.skipped });
      refresh(qc);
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
                {weekdayName(d)}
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
          <input
            className="field font-mono"
            type="number"
            min={1}
            max={52}
            required
            value={weeks}
            onChange={(e) => setWeeks(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.durata")}</span>
          <input
            className="field font-mono"
            type="number"
            min={5}
            max={720}
            required
            value={duration}
            onChange={(e) => setDuration(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("agenda.pubblica.posti")}</span>
          <input
            className="field font-mono"
            type="number"
            min={1}
            max={50}
            required
            value={capacity}
            onChange={(e) => setCapacity(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 sm:col-span-2">
          <span className="label">{t("agenda.pubblica.luogo")}</span>
          <input className="field" maxLength={200} value={location} onChange={(e) => setPlace(e.target.value)} />
        </label>
      </div>
      {feste.length > 0 && (
        <div className="flex flex-col gap-1.5 text-[12.5px]" role="alert" data-testid="pubblica-feste">
          <p className="m-0 font-semibold text-flag">
            {t("bodies.pubblica.feste", {
              count: feste.length,
              dates: feste
                .map(
                  (h) =>
                    dayOf(h.date, { weekday: "short", day: "numeric", month: "short" }) +
                    (h.name ? ` (${h.name})` : ""),
                )
                .join(", "),
            })}
          </p>
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={skip}
              onChange={(e) => setSkip(e.target.checked)}
              data-testid="pubblica-salta-feste"
            />
            {t("bodies.pubblica.salta")}
          </label>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <button className="btn btn-primary touch-44" disabled={publish.isPending}>
          {t("agenda.pubblica.invia")}
        </button>
        {done && (
          <span className="text-[12.5px] font-semibold text-ok" role="status" data-testid="finestre-pubblicate">
            {t("agenda.pubblica.fatto", { created: done.created, existing: done.existing })}
            {done.skipped > 0 ? ` ${t("bodies.pubblica.saltate", { count: done.skipped })}` : ""}
          </span>
        )}
      </div>
      <ErrorNote error={publish.error} />
    </form>
  );
}
