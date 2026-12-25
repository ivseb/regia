// Il calendario degli organi: sedute create, spostate e annullate da chi siede nell'organo, singole o in serie, e
// l'indirizzo personale da aggiungere a Outlook, Google o Apple.
// Server: internal/api/governance/calendar.go, internal/modules/governance/calendar*.go.
import { call, q } from "./";
import type { SlotsMoveResult } from "./agendaApi";

export type RepeatEvery = "week" | "two_weeks" | "month";
export type Scope = "one" | "series";

export type SessionInput = {
  body_id: string;
  title?: string;
  /** Istante di inizio, RFC 3339. */
  start: string;
  duration: number;
  location?: string;
  link?: string;
  /** Quante iniziative si possono prenotare; assente = la seduta non si prenota. */
  capacity?: number;
  repeat?: { every: RepeatEvery; until: string };
  skip_holidays?: boolean;
};
export type SessionDate = { at: string; is_holiday: boolean; holiday?: string; taken: boolean };
export type SessionsCreated = {
  meetings: string[];
  dates: SessionDate[];
  skipped: number;
  existing: number;
  notified: number;
};

/** Ciò che cambia: quello che manca resta com'è. */
export type SessionChange = {
  scope: Scope;
  start?: string;
  duration?: number;
  title?: string;
  location?: string;
  link?: string;
  /** 0 = non si prenota più. */
  capacity?: number;
};
export type SessionsCancelled = { meetings: number; bookings: number; notified: number };
export type CalendarFeed = { active: boolean; created_at: string | null; last_used_at: string | null };

const session = (id: string) => `/governance/calendar/${q(id)}`;

export const bodyCalendarApi = {
  create: (input: SessionInput) => call<SessionsCreated>("POST", "/governance/calendar", input),
  previewCreate: (input: SessionInput) =>
    call<SessionsCreated>("POST", "/governance/calendar", { ...input, preview: true }),
  change: (id: string, input: SessionChange) => call<SlotsMoveResult>("POST", session(id) + "/change", input),
  previewChange: (id: string, input: SessionChange) =>
    call<SlotsMoveResult>("POST", session(id) + "/change", { ...input, preview: true }),
  cancel: (id: string, input: { scope: Scope; reason: string }) =>
    call<SessionsCancelled>("POST", session(id) + "/cancel", input),
  previewCancel: (id: string, scope: Scope) =>
    call<SessionsCancelled>("POST", session(id) + "/cancel", { scope, reason: "", preview: true }),
  /** La seduta da aprire con il proprio programma di calendario. */
  icsUrl: (id: string) => `/api/v1/governance/meetings/${q(id)}/calendar.ics`,

  feed: () => call<CalendarFeed>("GET", "/governance/calendar-feed"),
  /** L'indirizzo si legge solo qui; quello di prima smette di funzionare. */
  createFeed: () => call<{ url: string }>("POST", "/governance/calendar-feed"),
  dropFeed: () => call<CalendarFeed>("DELETE", "/governance/calendar-feed"),
};
