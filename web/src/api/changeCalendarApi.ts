// Calendario dei change e blocchi dei rilasci condivisi.
// Server: internal/api/devsecops/change_calendar.go, internal/modules/devsecops/{change_calendar,change_finestra}.go.
import { call } from "./";

export type ChangeClass = "standard" | "normal" | "emergency" | "";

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

export type CalConflict = {
  kind: "blackout" | "overlap" | "no_meeting";
  changes: string[];
  blackout?: string;
  message: string;
};

/** Un rilascio pianificato nel calendario: il giorno previsto e, se si sa, la finestra (dal change o dal piano). */
export type CalRelease = {
  id: string;
  version: string;
  name: string;
  environment: string;
  production: boolean;
  day: string | null;
  scheduled_window: { start: string; end: string | null; source: "change" | "plan" } | null;
  change: string;
};

export type ChangeCalendar = {
  from: string;
  to: string;
  blackouts: CalBlackout[];
  meetings: CalMeeting[];
  changes: CalChange[];
  conflicts: CalConflict[];
  releases?: CalRelease[];
  /** Chi guarda può pianificare un rilascio. */
  can_plan?: boolean;
};

export type BlackoutInput = { from: string; to: string; label: string; environments: string[] };

export const changeCalendarApi = {
  calendar: (from: string, to: string) => call<ChangeCalendar>("GET", `/changes/calendar?from=${from}&to=${to}`),
  createBlackout: (b: BlackoutInput) => call<CalBlackout>("POST", "/change-blackouts", b),
  updateBlackout: (id: string, b: BlackoutInput) => call<CalBlackout>("PUT", `/change-blackouts/${id}`, b),
  deleteBlackout: (id: string) => call<void>("DELETE", `/change-blackouts/${id}`),
};
