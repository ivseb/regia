// I conteggi per installazione e per rilievo restano separati dai gruppi di lavoro.
// L'istante di riferimento arriva da Regia, come il termine SLA del singolo caso.
export type CVEInstall = {
  service_id: string;
  service: string;
  application_ref: string | null;
  application: string | null;
  environment: string;
  version: string;
  production: boolean;
  since: string;
  has_source: boolean;
  reports: { scanner: string; at: string; received: string; findings: number }[];
};
export type CriticalCase = {
  id: string;
  service: string;
  application_ref: string | null;
  application: string | null;
  cve: string;
  package: string;
  stage: string;
  first_seen: string;
  due_at: string | null;
  closed_at: string | null;
  assignee: string | null;
  team: string | null;
  exception_until: string | null;
  production: number;
  evidence: number;
  exposed: number;
};
export type CVEOperations = {
  as_of: string;
  scan_days: number;
  days: number;
  truncated: boolean;
  installs: CVEInstall[];
  cases: CriticalCase[];
};
export const HOUR = 3_600_000;
export const sampleDeadline = (first: string) => Date.parse(first) + 48 * HOUR;
export type Coverage = "missing" | "unseen" | "stale" | "future" | "findings" | "clear";
export function coverage(i: CVEInstall, now: number, days: number): Coverage {
  if (!i.reports.length) return i.has_source ? "unseen" : "missing";
  if (i.reports.some((r) => Date.parse(r.at) > now)) return "future";
  if (i.reports.some((r) => Date.parse(r.at) < now - days * 24 * HOUR)) return "stale";
  return i.reports.some((r) => r.findings > 0) ? "findings" : "clear";
}
export type Timing = "inTime" | "soon" | "late" | "exception" | "met" | "missed";
export function timing(c: CriticalCase, now: number): Timing {
  if (c.stage === "exception") return "exception";
  const due = sampleDeadline(c.first_seen);
  if (c.closed_at && ["closed", "resolved"].includes(c.stage)) return Date.parse(c.closed_at) <= due ? "met" : "missed";
  if (now > due) return "late";
  return due - now <= 12 * HOUR ? "soon" : "inTime";
}
export function incomplete(c: CriticalCase) {
  return !c.production || c.evidence < c.production;
}
export function scheduleConflict(i: { planned_for: string | null; due_at: string | null; critical_since?: string }) {
  if (!i.planned_for) return false;
  const planned = Date.parse(i.planned_for);
  return !!(
    (i.due_at && planned > Date.parse(i.due_at)) ||
    (i.critical_since && planned > sampleDeadline(i.critical_since))
  );
}
