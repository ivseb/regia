// I tre livelli di partenza delle regole sulle vulnerabilità: chi non vuole riempire una tabella ne sceglie uno e poi,
// se serve, cambia i singoli valori. Il server riceve sempre la tabella intera.
import type { Crit, Policy, Sev } from "../api/vulnApi";

export const LEVELS = ["strict", "balanced", "basic"] as const;
export type Level = (typeof LEVELS)[number];
type Rules = Pick<Policy, "matrix" | "second_person" | "exploited_days" | "secret_days">;

const row = (critical: number, high: number, medium: number, low: number | null, none: number) =>
  ({ critical, high, medium, low, none }) satisfies Record<Crit, number | null>;

const RULES: Record<Level, Rules> = {
  strict: {
    matrix: {
      critical: row(2, 3, 7, 14, 7),
      high: row(5, 7, 14, 30, 14),
      medium: row(14, 30, 45, 60, 45),
      low: row(60, 90, 120, 180, 120),
    },
    second_person: "high",
    exploited_days: 2,
    secret_days: 1,
  },
  balanced: {
    matrix: {
      critical: row(3, 7, 14, 30, 14),
      high: row(7, 14, 30, 60, 30),
      medium: row(30, 45, 90, 120, 90),
      low: row(90, 120, 180, null, 180),
    },
    second_person: "critical",
    exploited_days: 3,
    secret_days: 2,
  },
  basic: {
    matrix: {
      critical: row(7, 14, 30, 60, 30),
      high: row(14, 30, 60, 90, 60),
      medium: row(60, 90, 120, 180, 120),
      low: row(180, 180, 365, null, 365),
    },
    second_person: "off",
    exploited_days: 7,
    secret_days: 7,
  },
};

export function applyLevel(p: Policy, level: Level): Policy {
  return { ...p, ...structuredClone(RULES[level]) };
}

/** Il livello a cui corrispondono le regole, o niente se sono state cambiate a mano. */
export function levelOf(p: Policy): Level | null {
  const same = (r: Rules) =>
    r.second_person === p.second_person &&
    r.exploited_days === p.exploited_days &&
    // Senza una scelta valgono i giorni della tabella, che sono già quelli del livello.
    (p.secret_days == null || r.secret_days === p.secret_days) &&
    (Object.keys(r.matrix) as Sev[]).every((s) =>
      (Object.keys(r.matrix[s]) as Crit[]).every((c) => (p.matrix[s]?.[c] ?? null) === r.matrix[s][c]),
    );
  return LEVELS.find((l) => same(RULES[l])) ?? null;
}
