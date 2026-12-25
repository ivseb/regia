// I conti del calendario degli organi, senza interfaccia: giorni, ore, durate e posizione delle sedute nella settimana.
// Le ore sono quelle del dispositivo di chi guarda, come nel resto di Regia.

/** Durata mostrata per una seduta che non l'ha indicata (la stessa del calendario di Outlook, governance/ics.go). */
export const DEFAULT_MINUTES = 60;
export const MIN_MINUTES = 5;
export const MAX_MINUTES = 720;

const DAY = 24 * 60;
const pad = (n: number) => String(n).padStart(2, "0");

export const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
export const dateOf = (day: string) => {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y, m - 1, d);
};
export const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
/** Il lunedì della settimana. */
export const mondayOf = (d: Date) => addDays(d, -((d.getDay() + 6) % 7));

/** «HH:MM» di un numero di minuti dalla mezzanotte. */
export const hhmm = (minutes: number) => {
  const m = ((minutes % DAY) + DAY) % DAY;
  return `${pad(Math.floor(m / 60))}:${pad(m % 60)}`;
};
export const minutesOf = (time: string) => {
  const [h, m] = time.split(":").map(Number);
  return h * 60 + m;
};
export const startMinutes = (iso: string) => {
  const d = new Date(iso);
  return d.getHours() * 60 + d.getMinutes();
};

/** I minuti tra due ore del giorno; una fine prima dell'inizio cade il giorno dopo. null se la durata non è ammessa. */
export function minutesBetween(from: string, to: string): number | null {
  if (!/^\d{2}:\d{2}$/.test(from) || !/^\d{2}:\d{2}$/.test(to)) return null;
  const n = (minutesOf(to) - minutesOf(from) + DAY) % DAY;
  return n >= MIN_MINUTES && n <= MAX_MINUTES ? n : null;
}

/** L'istante di un giorno e di un'ora locali. */
export function instant(day: string, minutes: number): string {
  const d = dateOf(day);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate(), 0, minutes).toISOString();
}

export const snap = (minutes: number, step: number) => Math.round(minutes / step) * step;

type Timed = { id: string; scheduled_at: string; duration_minutes: number | null };

/** Le ore mostrate nella settimana: la giornata di lavoro, allargata se una seduta comincia prima o finisce dopo. */
export function weekHours(sessions: Timed[]): [number, number] {
  let [from, to] = [8, 19];
  for (const s of sessions) {
    const start = startMinutes(s.scheduled_at);
    from = Math.min(from, Math.floor(start / 60));
    to = Math.max(to, Math.min(24, Math.ceil((start + (s.duration_minutes ?? DEFAULT_MINUTES)) / 60)));
  }
  return [from, to];
}

export type Placed<T> = { session: T; start: number; minutes: number; lane: number; lanes: number };

/** Le sedute di un giorno affiancate quando si sovrappongono. */
export function placeDay<T extends Timed>(sessions: T[]): Placed<T>[] {
  const out: Placed<T>[] = [];
  let group: Placed<T>[] = [];
  let groupEnd = -1;
  const close = () => {
    const lanes = Math.max(0, ...group.map((p) => p.lane)) + 1;
    for (const p of group) p.lanes = lanes;
    group = [];
  };
  for (const session of [...sessions].sort((a, b) => a.scheduled_at.localeCompare(b.scheduled_at))) {
    const start = startMinutes(session.scheduled_at);
    const minutes = session.duration_minutes ?? DEFAULT_MINUTES;
    if (start >= groupEnd) close();
    // La prima colonna libera: quella in cui l'ultima seduta è già finita.
    let lane = 0;
    while (group.some((p) => p.lane === lane && p.start + p.minutes > start)) lane++;
    const placed = { session, start, minutes, lane, lanes: 1 };
    group.push(placed);
    out.push(placed);
    groupEnd = Math.max(groupEnd, start + minutes);
  }
  close();
  return out;
}

/** Che posto ha il giorno nel mese: 1–4, oppure 5 per l'ultimo (il quinto non c'è in tutti i mesi). */
export const weekOfMonth = (day: string) => Math.ceil(dateOf(day).getDate() / 7);

export type View = "month" | "week" | "list";

/** Il periodo da leggere per una vista, con l'ultimo giorno escluso; l'elenco di oggi in avanti non ha fine. */
export function periodOf(view: View, day: Date, today = new Date()): { from: string; to?: string } {
  if (view === "week") return { from: ymd(mondayOf(day)), to: ymd(addDays(mondayOf(day), 7)) };
  const first = new Date(day.getFullYear(), day.getMonth(), 1);
  const next = new Date(day.getFullYear(), day.getMonth() + 1, 1);
  const current = today >= first && today < next;
  return view === "list" && current ? { from: ymd(first) } : { from: ymd(first), to: ymd(next) };
}

/** Il periodo prima o dopo. */
export const shift = (view: View, day: Date, by: 1 | -1) =>
  view === "week" ? addDays(day, 7 * by) : new Date(day.getFullYear(), day.getMonth() + by, 1);
