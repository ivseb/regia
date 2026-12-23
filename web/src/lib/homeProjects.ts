// Che cosa mostrare dei progetti nella pagina iniziale: i propri, quelli in difficoltà per primi, le prossime tappe.
import type { PortfolioProject, Signal } from "../api/projectsApi";

type P = Pick<PortfolioProject, "key" | "title" | "mine" | "signal" | "end" | "milestones">;

/** I progetti di cui la persona è project manager; se non ne guida nessuno, tutti quelli che vede. */
export function ownProjects<T extends Pick<P, "mine">>(projects: T[]): { items: T[]; mine: boolean } {
  const own = projects.filter((p) => p.mine);
  return own.length > 0 ? { items: own, mine: true } : { items: projects, mine: false };
}

export const inTrouble = (p: Pick<P, "signal">) => p.signal === "red" || p.signal === "amber";

const WEIGHT: Record<Signal, number> = { red: 0, amber: 1, none: 2, green: 3 };

/** Prima chi sta peggio, poi chi finisce prima. */
export const bySignal = (a: Pick<P, "signal" | "end">, b: Pick<P, "signal" | "end">) =>
  WEIGHT[a.signal] - WEIGHT[b.signal] || (a.end ?? "9999").localeCompare(b.end ?? "9999");

export type NextMilestone = { id: string; title: string; date: string; project: { key: string; title: string } };

/** Le milestone ancora da raggiungere, da oggi in avanti. Quelle riservate non hanno un titolo da mostrare. */
export function nextMilestones(projects: P[], today: string): NextMilestone[] {
  return projects
    .flatMap((p) =>
      p.milestones.flatMap((m) =>
        m.date && m.date.slice(0, 10) >= today && m.state_category !== "done" && !m.restricted
          ? [{ id: m.id, title: m.title, date: m.date.slice(0, 10), project: { key: p.key, title: p.title } }]
          : [],
      ),
    )
    .sort((a, b) => a.date.localeCompare(b.date));
}
