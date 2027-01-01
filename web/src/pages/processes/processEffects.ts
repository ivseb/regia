// Che cosa succede agli elementi quando un processo si archivia o si pubblica una versione nuova: le frasi
// delle conferme, senza interfaccia, per provarle da sole.
import type { ProcessInfo, PublishPreview } from "../../api";
import { tr } from "../../i18n/core.ts";

type Candidate = Pick<ProcessInfo, "key" | "name" | "type" | "priority" | "applies_when" | "archived"> & {
  versions?: { status: string; elements?: number }[];
};

const inForce = (p: Candidate) => !p.archived && !!p.versions?.some((v) => v.status === "published");

/** I processi in vigore dello stesso tipo nell'ordine in cui il server li prova (engine/process, StartProcess). */
function candidates(all: Candidate[], type: string): Candidate[] {
  return all
    .filter((p) => p.type === type && inForce(p))
    .sort((a, b) => a.priority - b.priority || (a.key < b.key ? -1 : 1));
}

/** Chi prende gli elementi: i processi con una condizione, poi il primo che vale per tutti. */
function takers(list: Candidate[]): { some: Candidate[]; rest?: Candidate } {
  const i = list.findIndex((p) => !p.applies_when.trim());
  return i < 0 ? { some: list } : { some: list.slice(0, i), rest: list[i] };
}

const names = (list: Candidate[]) => list.map((p) => `«${p.name}»`).join(", ");

/** Archiviare un processo: quale processo prenderà gli elementi nuovi, e che cosa fanno quelli già avviati. */
export function archiveEffects(proc: Candidate & { type_name: string }, all: Candidate[]): string[] {
  if (!inForce(proc)) return [];
  const before = takers(candidates(all, proc.type));
  const used = [...before.some, ...(before.rest ? [before.rest] : [])].some((p) => p.key === proc.key);
  const out: string[] = [];
  if (!used) out.push(tr("settings.processEffects.archive.unused", { type: proc.type_name }));
  else {
    const after = takers(
      candidates(
        all.filter((p) => p.key !== proc.key),
        proc.type,
      ),
    );
    const p = { type: proc.type_name, some: names(after.some), rest: after.rest?.name ?? "" };
    if (after.rest && after.some.length) out.push(tr("settings.processEffects.archive.someThenRest", p));
    else if (after.rest) out.push(tr("settings.processEffects.archive.rest", p));
    else if (after.some.length) out.push(tr("settings.processEffects.archive.someOnly", p));
    else out.push(tr("settings.processEffects.archive.nobody", p));
  }
  const started = (proc.versions ?? []).reduce((n, v) => n + (v.elements ?? 0), 0);
  if (started > 0) out.push(tr("settings.processEffects.archive.started", { count: started }));
  return out;
}

/** Pubblicare la bozza adesso: che versione sostituisce e, fase per fase, che cosa fanno gli elementi già avviati. */
export function publishEffects(p: PublishPreview): string[] {
  const version = `v${p.version}`;
  const out = [
    p.in_force
      ? tr("settings.processEffects.publish.replaces", { version, current: `v${p.in_force}` })
      : tr("settings.processEffects.publish.first", { version }),
  ];
  if (p.withdrawn) out.push(tr("settings.versioni.withdraws", { version: `v${p.withdrawn}` }));
  for (const g of p.plan.groups) {
    if (g.mode === "stay") continue;
    const row = { count: g.count, phase: g.phase, from: `v${g.from_version}`, version, target: g.target_phase ?? "" };
    if (g.mode === "auto")
      out.push(
        tr(
          row.target && row.target.toLowerCase() !== g.phase.toLowerCase()
            ? "settings.processEffects.publish.movesTo"
            : "settings.processEffects.publish.moves",
          row,
        ),
      );
    else out.push(tr("settings.processEffects.publish.manual", row));
  }
  if (p.plan.stay > 0) out.push(tr("settings.processEffects.publish.stay", { count: p.plan.stay }));
  return out;
}
