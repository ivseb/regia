// Calendario dei change e blocchi dei rilasci condivisi.
// Server: internal/api/change_calendario.go, internal/modules/devsecops/{change_calendar,change_finestra}.go.
import { call } from "./api";

export type ChangeClass = "standard" | "normale" | "emergenza" | "";

export type CalBlackout = {
  id?: string;
  from: string;
  to: string;
  label: string;
  environments: string[];
  source: "shared" | "rule";
};

export type CalMeeting = {
  id: string;
  body_id: string;
  body: string;
  kind: string;
  emergency: boolean;
  scheduled_at: string;
  status: string;
  items: number;
};

export type CalChange = {
  id: string;
  key: string;
  number?: string;
  title: string;
  phase: string;
  class: ChangeClass;
  start: string;
  end: string;
  authorized: boolean;
  authorized_via?: string;
  applications: { id: string; code: string; name: string }[];
};

export type CalConflict = { kind: "blackout" | "overlap" | "no_meeting"; changes: string[]; blackout?: string; message: string };

export type ChangeCalendar = {
  from: string;
  to: string;
  blackouts: CalBlackout[];
  meetings: CalMeeting[];
  changes: CalChange[];
  conflicts: CalConflict[];
};

export type BlackoutInput = { from: string; to: string; label: string; environments: string[] };

export const calendarioChangeApi = {
  calendar: (from: string, to: string) => call<ChangeCalendar>("GET", `/changes/calendar?from=${from}&to=${to}`),
  createBlackout: (b: BlackoutInput) => call<CalBlackout>("POST", "/changes/blackouts", b),
  updateBlackout: (id: string, b: BlackoutInput) => call<CalBlackout>("PUT", `/changes/blackouts/${id}`, b),
  deleteBlackout: (id: string) => call<void>("DELETE", `/changes/blackouts/${id}`),
};
