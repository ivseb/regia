// Le frecce del percorso: che cosa serve per passare da una fase all'altra e che cosa succede se manca.
// Funzioni pure, provate in web/test/element-panel-steps.test.ts.
import type { Definition, Gate, ProcessTransition, Rule } from "../../api";
import { parseClauses, splitOn } from "../processEditor/model.ts";
import { forwardIndex, mainPath, neighbours, rulesIn, same, type PanelState } from "./model.ts";

/** Se una cosa manca: non si passa, si avvisa e si lascia passare, oppure non serve più. */
export type Mode = "stop" | "warn" | "off";

/** Una cosa che serve per passare: un controllo o un dato aggiunto dall'organizzazione. */
export type Need = { id: string; name: string; gate?: Gate; field?: string; mode: Mode; modes: Mode[] };

/** Il passaggio tra due fasi; senza partenza, il primo che una persona può fare per arrivarci. */
export function stepIndex(d: Definition, from: string, to: string): number {
  const arrives = (t: ProcessTransition) => same(t.to, to) && (!from || t.from.some((f) => f === "*" || same(f, from)));
  const byHand = from ? forwardIndex(d, from, to) : -1;
  if (byHand >= 0) return byHand;
  const own = d.transitions.findIndex((t) => !t.system && arrives(t));
  // Certi passaggi li fa solo il programma, per esempio dopo una decisione.
  return own >= 0 ? own : d.transitions.findIndex(arrives);
}

/** Il nome in vigore di una fase che adesso può chiamarsi in un altro modo. */
const wasNamed = (s: PanelState, name: string) =>
  Object.entries(s.renames).find(([, now]) => same(now, name))?.[0] ?? name;

/** Un dato è obbligatorio da una fase: lo si chiede sulla freccia che viene da quella prima. */
const asksFields = (d: Definition, from: string, to: string) =>
  from !== "" && same(neighbours(d, to).prev?.name ?? "", from);

/** Ciò che serve adesso e ciò che serviva e non serve più: chi lo toglie può ripensarci finché non mette in vigore. */
export function needsOf(s: PanelState, base: PanelState, from: string, to: string): Need[] {
  const now = s.def.transitions[stepIndex(s.def, from, to)];
  if (!now) return [];
  const before = base.def.transitions[stepIndex(base.def, wasNamed(s, from), wasNamed(s, to))];
  const gates = [...new Set([...(before?.gates ?? []), ...(now.gates ?? [])])];
  const out: Need[] = gates.flatMap((key) => {
    const gate = s.def.gates?.find((g) => g.key === key) ?? base.def.gates?.find((g) => g.key === key);
    if (!gate) return [];
    const mode: Mode = !now.gates?.includes(key) ? "off" : gate.warn ? "warn" : "stop";
    return [{ id: key, name: gate.name, gate, mode, modes: ["stop", "warn", "off"] as Mode[] }];
  });
  if (!asksFields(s.def, from, to)) return out;
  for (const f of s.fields) {
    const was = base.fields.find((x) => x.key === f.key);
    const on = same(f.from, to);
    if (on || (was && f.from === "" && same(was.from, wasNamed(s, to))))
      out.push({ id: f.key, name: f.name, field: f.key, mode: on ? "stop" : "off", modes: ["stop", "off"] });
  }
  return out;
}

/** Cambia che cosa succede se una cosa manca. */
export function setMode(s: PanelState, base: PanelState, from: string, to: string, need: Need, mode: Mode) {
  if (need.field) {
    const f = s.fields.find((x) => x.key === need.field);
    if (f) f.from = mode === "off" ? "" : to;
    return;
  }
  const t = s.def.transitions[stepIndex(s.def, from, to)];
  if (!t || !need.gate) return;
  const key = need.gate.key;
  const others = (t.gates ?? []).filter((k) => k !== key);
  if (mode === "off") {
    t.gates = others;
    // Un controllo appena creato che non serve più a nessuno non resta in giro.
    const used = s.def.transitions.some((x) => x.gates?.includes(key));
    if (!used && !base.def.gates?.some((g) => g.key === key)) s.def.gates = s.def.gates?.filter((g) => g.key !== key);
    return;
  }
  if (!t.gates?.includes(key)) t.gates = [...others, key];
  let g = s.def.gates?.find((x) => x.key === key);
  if (!g) s.def.gates = [...(s.def.gates ?? []), (g = structuredClone(need.gate))];
  g.warn = mode === "warn" || undefined;
}

/** Dove altro vale lo stesso controllo: cambiarlo qui lo cambia anche lì. */
export function alsoAt(d: Definition, key: string, here: ProcessTransition | undefined): string[] {
  const to = d.transitions.filter((t) => t !== here && t.gates?.includes(key)).map((t) => t.to);
  return [...new Set(to)];
}

/** I dati che un controllo guarda. */
export function factsOf(g: Gate): string[] {
  if (!g.condition) return [];
  try {
    return [...new Set(parseClauses(g.condition).flatMap((a) => a.map((c) => c.key)))];
  } catch {
    return [];
  }
}

/** Il controllo aspetta che le valutazioni siano chiuse: ognuna ha il suo termine e chi la deve fare. */
export const asksReviews = (g: Gate) => factsOf(g).some((k) => /(^|_)assessments$/.test(k));
/** Il controllo aspetta il budget approvato. */
export const asksBudget = (g: Gate) => factsOf(g).includes("budget_status");

/** Ciò che parte da solo quando un elemento arriva in una fase; nella prima ci nasce. */
export function startsIn(d: Definition, phase: string): Rule[] {
  const born = same(mainPath(d)[0]?.name ?? "", phase)
    ? (d.rules ?? []).filter((r) => splitOn(r.on)[0] === "create")
    : [];
  return [...born, ...rulesIn(d, phase)];
}

/** Quante valutazioni si aprono e quante altre cose partono. */
export function startCounts(rules: Rule[]): { reviews: number; others: number } {
  const actions = rules.flatMap((r) => r.actions);
  const reviews = actions.filter((a) => a.kind === "open_review").length;
  return { reviews, others: actions.length - reviews };
}
