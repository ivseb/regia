import type { Cabina, RankItem, SavedSimulation } from "../api";

const day = (d: string) => Date.parse(d + "T00:00:00Z") / 86400000;
const plus = (date: string, weeks: number) =>
  new Date((day(date) + 7 * weeks) * 86400000).toISOString().slice(0, 10);

// Proiezione in settimane, senza scritture sulle richieste o modifica della graduatoria.
export function simulate(
  cab: Cabina,
  inside: RankItem[],
  item: RankItem,
  offset: number,
) {
  const rows = inside.some((i) => i.id === item.id)
    ? inside
    : [...inside, item];
  const ids = new Set(rows.map((i) => i.id)),
    shifts = new Map([[item.id, offset]]);
  const uncertain = new Set<string>(),
    conflicts = new Set<string>();
  const deps = cab.dependencies ?? {};
  // Visita solo i successori raggiunti. Un ciclo è un'ipotesi da chiarire, non un rinvio infinito.
  const successors = new Map<string, string[]>();
  for (const i of rows)
    for (const prev of deps[i.id] ?? [])
      successors.set(prev, [...(successors.get(prev) ?? []), i.id]);
  const path = new Set<string>(),
    seen = new Set<string>(),
    order: string[] = [];
  function visit(id: string) {
    if (path.has(id)) {
      uncertain.add(id);
      return;
    }
    if (seen.has(id)) return;
    path.add(id);
    seen.add(id);
    for (const next of successors.get(id) ?? []) visit(next);
    path.delete(id);
    order.unshift(id);
  }
  visit(item.id);
  for (const id of order) {
    const w = cab.windows[id];
    if (!w?.start || !w.end) uncertain.add(id);
    for (const dep of deps[id] ?? []) {
      const prev = cab.windows[dep];
      if (!ids.has(dep) || !prev?.end || !w?.start) {
        uncertain.add(id);
        continue;
      }
      const required =
        Math.ceil((day(prev.end) - day(w.start) + 1) / 7) +
        (shifts.get(dep) ?? 0);
      if (id === item.id) {
        if (required > offset) conflicts.add(id);
        continue;
      }
      if (required > 0 && (shifts.get(dep) ?? 0) !== 0)
        shifts.set(id, Math.max(required, shifts.get(id) ?? 0));
    }
  }
  const dates: Record<string, string> = {};
  let outside = 0;
  const loads = new Map(
    cab.teams.map((team) => [
      team.id,
      { base: team.base.slice(), next: team.base.slice(), team },
    ]),
  );
  for (const i of rows) {
    const w = cab.windows[i.id];
    const delta = shifts.get(i.id) ?? 0;
    if (shifts.has(i.id)) {
      if (w?.end) {
        const end = plus(w.end, delta);
        dates[i.key] = end;
        if (
          [
            i.regulatory_deadline,
            i.desired_date,
            cab.release_dates?.[i.id],
          ].some((d) => d && end > d)
        )
          conflicts.add(i.id);
      }
      if (!cab.rows[i.id]?.efforts.length) uncertain.add(i.id);
    }
    for (const effort of cab.rows[i.id]?.efforts ?? []) {
      const l = loads.get(effort.team_id);
      if (!l) {
        if (shifts.has(i.id)) uncertain.add(i.id);
        continue;
      }
      const existing = inside.includes(i);
      effort.weeks.forEach((v, w) => {
        if (existing) l.base[w] += v;
        const dest = w + delta;
        if (dest < 0 || dest >= l.next.length) {
          outside += v;
          if (v > 0) uncertain.add(i.id);
        } else l.next[dest] += v;
      });
      if (
        shifts.has(i.id) &&
        effort.days > effort.weeks.reduce((a, b) => a + b, 0) + 0.05
      )
        uncertain.add(i.id);
    }
  }
  const teams = [...loads.values()]
    .map(({ base, next, team }) => {
      const over = (values: number[]) =>
        values.reduce((s, n, i) => s + Math.max(0, n - team.capacity[i]), 0);
      return {
        name: team.name,
        before: over(base),
        after: over(next),
        weeks: cab.weeks.filter((_, i) => next[i] > team.capacity[i] + 0.05),
      };
    })
    .filter((x) => x.before > 0.05 || x.after > 0.05);
  const summary: SavedSimulation = {
    request: item.key,
    offset,
    dates,
    affected: shifts.size,
    conflicts: conflicts.size,
    outside,
    before: teams.reduce((s, t) => s + t.before, 0),
    overload: teams.reduce((s, t) => s + t.after, 0),
  };
  return {
    summary,
    teams,
    uncertain,
    conflicts,
    changes: rows.filter((i) => shifts.has(i.id) || uncertain.has(i.id)),
  };
}
