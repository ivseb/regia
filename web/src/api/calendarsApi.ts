// Calendario aziendale (internal/api/calendar/calendars.go, docs/development/company-calendar.md):
// tipi e chiamate. I calendari dicono quali giorni si lavora (settimana, festività, chiusure,
// santo patrono) e a chi si applicano (sedi, team, persone).
import { call } from "./";

export type DayKind = "holiday" | "patron" | "closure" | "working";
export const DAY_KINDS: DayKind[] = ["patron", "closure", "holiday", "working"];

/** Un giorno o un periodo speciale (le date sono AAAA-MM-GG; `to` vuoto = solo il giorno). */
export type SpecialDay = { id?: string; kind: DayKind; name: string; from: string; to: string; yearly: boolean };

export type LinkKind = "org_unit" | "team" | "member";
export type CalLink = { kind: LinkKind; id: string; name?: string };

export type CalendarDef = {
  id: string;
  name: string;
  country: string;
  national: boolean;
  /** 1 = lunedì ... 7 = domenica. */
  week: number[];
  is_default: boolean;
  days: SpecialDay[];
  links: CalLink[];
  applies: number;
};

export type CalendarList = { items: CalendarDef[]; can_edit: boolean };

/** La bozza che si modifica e si salva (senza id e senza i nomi dei destinatari). */
export type CalendarInput = Pick<CalendarDef, "name" | "country" | "national" | "week" | "days" | "links">;

export type MonthDay = {
  date: string;
  /** 1 = lunedì ... 7 = domenica. */
  weekday: number;
  workday: boolean;
  /** "" lavorativo, weekend, national, holiday, patron, closure, working. */
  kind: string;
  name: string;
};
export type MonthPreview = { month: string; days: MonthDay[]; workdays: number };

/** Il corpo da inviare: niente id dei giorni, nomi dei destinatari o campi calcolati. */
export function toInput(c: CalendarInput): CalendarInput {
  return {
    name: c.name.trim(),
    country: c.country,
    national: c.national,
    week: [...c.week].sort((a, b) => a - b),
    days: c.days.map((d) => ({
      kind: d.kind,
      name: d.name.trim(),
      from: d.from,
      to: d.to || d.from,
      yearly: d.yearly,
    })),
    links: c.links.map((l) => ({ kind: l.kind, id: l.id })),
  };
}

export const calendarsApi = {
  list: () => call<CalendarList>("GET", "/calendars"),
  create: (c: CalendarInput) => call<CalendarDef>("POST", "/calendars", toInput(c)),
  save: (id: string, c: CalendarInput) => call<CalendarDef>("PUT", `/calendars/${encodeURIComponent(id)}`, toInput(c)),
  remove: (id: string) => call<void>("DELETE", `/calendars/${encodeURIComponent(id)}`),
  preview: (c: CalendarInput, month: string) =>
    call<MonthPreview>("POST", "/calendars/preview", { calendar: toInput(c), month }),
};
