// Agenda prenotabile degli organi (ondata 5, C10): finestre pubblicate dall'organo, prenotazioni di chi porta
// un'iniziativa, data promessa dell'esito e consegna.
// Server: internal/api/governance_agenda.go, internal/modules/governance/booking.go e slots.go.
import { call } from "./api";

const q = encodeURIComponent;

/** Una finestra: una seduta pianificata dell'organo con una capienza. */
export type Slot = {
  meeting_id: string;
  body_id: string;
  body: string;
  scheduled_at: string;
  duration_minutes: number | null;
  capacity: number;
  booked: number;
  free: number;
  slot_minutes: number;
  location: string;
  link: string;
  status: string;
  /** Si può ancora prenotare: futura, non annullata, con posti liberi. */
  open: boolean;
  /** Chi ha prenotato (lo vede chi gestisce l'organo). */
  bookers?: { key: string; title: string; by: string }[];
};

export type SlotsBody = { id: string; name: string; slot_minutes: number; outcome_days: number; can_manage: boolean };
export type SlotList = { items: Slot[]; bodies: SlotsBody[] };
export type SlotsResult = {
  created: Slot[];
  existing: number;
  /** Con preview: le date che verrebbero create. */
  dates?: string[];
  /** Le date che cadono in un giorno di festa o di chiusura (saltate se skip_holidays). */
  holidays: { date: string; name: string }[];
  skipped: number;
};
export type SlotMove = {
  meeting_id: string;
  from: string;
  to: string;
  bookings: number;
  is_holiday: boolean;
  holiday?: string;
};
export type SlotsMoveResult = { moves: SlotMove[]; bookings: number; notified: number };

/** Finestre ricorrenti: weekday da 1 (lunedì) a 7 (domenica), time «HH:MM» nel fuso dell'organizzazione. */
export type SlotsInput = {
  from: string;
  weeks: number;
  weekday: number;
  time: string;
  duration: number;
  capacity: number;
  location?: string;
  link?: string;
  /** Non scrive niente: dice quali date verrebbero e quali sono giorni di festa. */
  preview?: boolean;
  skip_holidays?: boolean;
};

export type BookingFile = { id: string; name: string; size_bytes: number; mime_type: string };

export type Booking = {
  id: string;
  meeting_id: string;
  element_id: string;
  key: string;
  title: string;
  type: string;
  type_name: string;
  body_id: string;
  body: string;
  scheduled_at: string;
  meeting_status: string;
  held_at: string | null;
  /** booked: la seduta non c'è ancora stata; held: svolta, si promette e si consegna l'esito; cancelled. */
  status: "booked" | "held" | "cancelled";
  booked_by_id: string | null;
  booked_by: string | null;
  booked_at: string;
  note: string;
  attachments: BookingFile[];
  /** Data promessa per l'esito (AAAA-MM-GG). */
  promised_at: string | null;
  promised_by: string | null;
  promise_note: string;
  /** La data che Regia propone a chi la deve dichiarare. */
  proposed_promise?: string;
  delivered_at: string | null;
  delivered_by: string | null;
  outcome_note: string;
  outcome_page_id: string | null;
  delivered_late: boolean | null;
  late: boolean;
  cancelled_at: string | null;
  cancel_reason: string | null;
  milestone_key: string | null;
  outcome_days: number;
  can_cancel: boolean;
  can_promise: boolean;
  can_deliver: boolean;
  by_admin?: boolean;
  officers?: string;
};

export type MeetingBookings = {
  window: { capacity: number | null; duration_minutes: number | null; booked: number; free: number };
  items: Booking[];
};

/** Una voce di «Da fare» dell'agenda: la data da promettere o l'esito da consegnare. */
export type AgendaTodo = {
  id: string;
  meeting_id: string;
  key: string;
  title: string;
  body: string;
  kind: "promise" | "deliver";
  due: string | null;
  late: boolean;
};

const mp = (id: string) => `/governance/meetings/${q(id)}`;

export const agendaApi = {
  /** Le finestre di tutti gli organi prenotabili (o di uno); open = solo quelle libere. */
  slots: (o: { body?: string; open?: boolean; from?: string; to?: string } = {}) => {
    const p = new URLSearchParams();
    if (o.body) p.set("body", o.body);
    if (o.open) p.set("open", "1");
    if (o.from) p.set("from", o.from);
    if (o.to) p.set("to", o.to);
    const s = p.toString();
    return call<SlotList>("GET", `/governance/slots${s ? `?${s}` : ""}`);
  },
  publish: (body: string, input: SlotsInput) => call<SlotsResult>("POST", `/governance/bodies/${q(body)}/slots`, input),
  /** «Cambia giorno o ora» su una serie: weekday 1-7 (0 = invariato), time «HH:MM» (vuoto = invariata). */
  moveSlots: (input: { meetings: string[]; weekday: number; time: string; note?: string; preview?: boolean }) =>
    call<SlotsMoveResult>("POST", "/governance/slots/move", input),
  cancelSlot: (meeting: string, reason: string) => call<Slot>("POST", `${mp(meeting)}/slot/cancel`, { reason }),
  elementBookings: (ref: string) => call<{ items: Booking[] }>("GET", `/governance/bookings?element=${q(ref)}`),
  meetingBookings: (meeting: string) => call<MeetingBookings>("GET", `${mp(meeting)}/bookings`),
  book: (meeting: string, input: { element: string; note?: string; attachment_ids?: string[] }) =>
    call<Booking>("POST", `${mp(meeting)}/bookings`, input),
  cancel: (meeting: string, booking: string, reason = "") =>
    call<Booking>("POST", `${mp(meeting)}/bookings/${q(booking)}/cancel`, { reason }),
  promise: (meeting: string, booking: string, input: { promised_at: string; note?: string }) =>
    call<Booking>("POST", `${mp(meeting)}/bookings/${q(booking)}/promise`, input),
  deliver: (meeting: string, booking: string, input: { note?: string; page?: string }) =>
    call<Booking>("POST", `${mp(meeting)}/bookings/${q(booking)}/deliver`, input),
};

/** Dopo un'azione sull'agenda si ricaricano finestre, prenotazioni, «Da fare» e le sedute. */
export const AGENDA_KEYS = [
  ["agenda"],
  ["meeting"],
  ["meetings"],
  ["bodies"],
  ["todo"],
  ["element"],
  ["activity"],
] as const;
