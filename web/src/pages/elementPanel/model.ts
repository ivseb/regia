// Il pannello di un elemento come stato unico: percorso, dati e legami si modificano insieme e il
// server riceve la differenza con ciò che è in vigore. Funzioni pure, provate con `pnpm test`.
import type { Definition, Gate, Phase, ProcessTransition, Rule } from "../../api";
import type { FieldChange, LinkState, VersionChanges } from "../../api/elementPanelApi";
import type { AssocInput, DataType, FieldView } from "../../api/fieldsApi";
import type { TypeLockItem } from "../../api/blocksApi";
import { reviewChanges, type ReviewState } from "./reviews.ts";
import {
  addStep,
  clean,
  fromModel,
  keyFrom,
  movePhase,
  normalize,
  parseClauses,
  removePhase,
  renamePhase,
  splitOn,
  toModel,
} from "../processEditor/model.ts";

/** Un dato aggiunto dall'organizzazione. */
export type CustomField = {
  key: string;
  name: string;
  type: DataType;
  /** Opzioni di un elenco: si scrivono qui solo per un dato nuovo. */
  values: string[];
  /** Fase da cui è obbligatorio ("" = facoltativo) e ultima fase in cui si cambia ("" = sempre). */
  from: string;
  until: string;
  isNew?: boolean;
  rules: Omit<AssocInput, "required" | "required_from" | "editable_until">;
};
export type PanelState = {
  def: Definition;
  /** Nome in vigore → nome di adesso, o fase che ha preso il posto di quella tolta. */
  renames: Record<string, string>;
  fields: CustomField[];
  /** Fino a quale fase si cambiano i dati di base ("" = sempre). */
  locks: Record<string, string>;
  /** Chi corregge sul posto un dato bloccato, aggiunto o di base (nessuno = si torna indietro di fase). */
  corrections: Record<string, string[]>;
  links: LinkState[];
  /** Tempi e persone delle valutazioni che si possono aprire da qui. */
  reviews: ReviewState[];
};

export const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
export const mainPath = (d: Definition) => d.phases.filter((p) => !p.off_path);
export const offPath = (d: Definition) => d.phases.filter((p) => p.off_path);
/** Il nome di adesso di una fase in vigore. */
export const nowNamed = (s: Pick<PanelState, "renames">, name: string) =>
  Object.entries(s.renames).find(([from]) => same(from, name))?.[1] ?? name;

/** Lo stato in vigore. */
export function published(
  current: Definition | undefined,
  fields: FieldView[],
  locks: TypeLockItem[],
  links: LinkState[],
  reviews: ReviewState[] = [],
): PanelState {
  const def = normalize(current);
  const first = mainPath(def)[0]?.name ?? "";
  return {
    def,
    renames: {},
    fields: fields
      .filter((f) => !f.archived)
      .map((f) => ({
        key: f.key,
        name: f.name,
        type: f.data_type,
        values: (f.options ?? []).filter((o) => !o.archived).map((o) => o.name),
        from: f.required ? first : (f.required_from ?? ""),
        until: f.editable_until ?? "",
        rules: { visible_when: f.visible_when ?? "", section: f.section, ordinal: f.ordinal },
      })),
    locks: Object.fromEntries(locks.filter((l) => l.kind === "data").map((l) => [l.key, l.until])),
    corrections: Object.fromEntries(locks.filter((l) => l.correct_by?.length).map((l) => [l.key, l.correct_by!])),
    links,
    reviews,
  };
}

/** Lo stato di una bozza salvata sul server: ciò che è in vigore con le sue modifiche. */
export function withDraft(base: PanelState, draft: Definition | undefined, changes: VersionChanges = {}): PanelState {
  const s = structuredClone(base);
  if (draft) s.def = normalize(draft);
  s.renames = { ...changes.phase_map };
  for (const f of s.fields) [f.from, f.until] = [nowNamed(s, f.from), nowNamed(s, f.until)];
  for (const k of Object.keys(s.locks)) s.locks[k] = nowNamed(s, s.locks[k]);
  const first = mainPath(s.def)[0]?.name ?? "";
  const phaseOf = (r?: AssocInput) => (r?.required ? first : (r?.required_from ?? ""));
  for (const c of changes.fields ?? []) {
    if (c.remove) s.fields = s.fields.filter((f) => f.key !== c.key);
    else if (c.new)
      s.fields.unshift({
        key: c.new.key ?? c.key,
        name: c.new.name ?? "",
        type: c.new.data_type ?? "string",
        values: (c.new.options ?? []).map((o) => o.name),
        from: phaseOf(c.rules),
        until: c.rules?.editable_until ?? "",
        isNew: true,
        rules: { visible_when: "", section: "" },
      });
    else {
      const f = s.fields.find((x) => x.key === c.key);
      if (f && c.name) f.name = c.name;
      if (f && c.rules) [f.from, f.until] = [phaseOf(c.rules), c.rules.editable_until ?? ""];
    }
  }
  Object.assign(s.locks, changes.locks);
  Object.assign(s.corrections, changes.corrections);
  for (const c of changes.links ?? []) Object.assign(s.links.find((l) => l.key === c.key) ?? {}, c);
  for (const c of changes.reviews ?? []) Object.assign(s.reviews.find((x) => x.key === c.key) ?? {}, c);
  return s;
}

function rulesOf(f: CustomField, first: string): AssocInput {
  const always = f.from !== "" && same(f.from, first);
  return { ...f.rules, required: always, required_from: always ? "" : f.from, editable_until: f.until };
}

/** Ciò che cambia rispetto a quanto è in vigore, come lo vuole il server. */
export function changesOf(base: PanelState, s: PanelState): VersionChanges {
  const out: VersionChanges = {};
  if (Object.keys(s.renames).length) out.phase_map = s.renames;
  const first = mainPath(s.def)[0]?.name ?? "";
  const fields: FieldChange[] = [];
  for (const f of s.fields) {
    if (f.isNew) {
      const options = f.type === "enum" ? f.values.map((name) => ({ name })) : undefined;
      fields.push({
        key: f.key,
        new: { key: f.key, name: f.name.trim(), data_type: f.type, ...(options ? { options } : {}) },
        rules: rulesOf(f, first),
      });
      continue;
    }
    const o = base.fields.find((x) => x.key === f.key);
    if (!o) continue;
    const c: FieldChange = { key: f.key };
    if (o.name !== f.name) c.name = f.name.trim();
    if (!same(nowNamed(s, o.from), f.from) || !same(nowNamed(s, o.until), f.until)) c.rules = rulesOf(f, first);
    if (c.name !== undefined || c.rules) fields.push(c);
  }
  for (const o of base.fields) if (!s.fields.some((f) => f.key === o.key)) fields.push({ key: o.key, remove: true });
  if (fields.length) out.fields = fields;
  const locks = Object.entries(s.locks).filter(([k, v]) => !same(nowNamed(s, base.locks[k] ?? ""), v));
  if (locks.length) out.locks = Object.fromEntries(locks);
  const roles = (r?: string[]) => [...(r ?? [])].sort().join();
  const corrections = [...Object.keys(s.locks), ...s.fields.map((f) => f.key)]
    .filter((k) => roles(base.corrections[k]) !== roles(s.corrections[k]))
    .map((k) => [k, s.corrections[k] ?? []]);
  if (corrections.length) out.corrections = Object.fromEntries(corrections);
  const links = s.links.filter((l) => {
    const o = base.links.find((x) => x.key === l.key);
    // Una fase che ha solo cambiato nome non è una scelta nuova: la aggiorna il server.
    const kept = (was: string, now: string) => same(was, now) || same(nowNamed(s, was), now);
    return o && (o.enabled !== l.enabled || !kept(o.from_phase, l.from_phase) || !kept(o.to_phase, l.to_phase));
  });
  if (links.length)
    out.links = links.map(({ key, enabled, from_phase, to_phase }) => ({ key, enabled, from_phase, to_phase }));
  const reviews = reviewChanges(base.reviews, s.reviews);
  if (reviews.length) out.reviews = reviews;
  return out;
}

/** I ruoli che il processo nomina: nei passaggi, nei controlli e nelle regole. */
export function rolesNamed(d: Definition): Set<string> {
  const out = new Set<string>();
  const cited = (c?: string) => {
    for (const m of (c ?? "").matchAll(/\brole\.([\w-]+)/gi)) out.add(m[1].toLowerCase());
  };
  for (const x of d.transitions) for (const r of x.roles ?? []) out.add(r.toLowerCase());
  for (const g of d.gates ?? []) cited(g.condition);
  for (const r of d.rules ?? []) {
    cited(r.when);
    for (const a of r.actions) if (typeof a.role === "string" && a.role) out.add(a.role.toLowerCase());
  }
  return out;
}

export const pathChanged = (base: PanelState, s: PanelState) =>
  JSON.stringify(clean(base.def)) !== JSON.stringify(clean(s.def));
export const isEmpty = (c: VersionChanges) => Object.keys(c).length === 0;

// ---------------------------------------------------------------------------
// Fasi

/** Porta una citazione di fase da un nome a un altro in dati e legami dell'elemento. */
function follow(s: PanelState, base: PanelState, typeKey: string, from: string, to: string) {
  const move = (v: string) => (v && same(v, from) ? to : v);
  for (const f of s.fields) [f.from, f.until] = [move(f.from), move(f.until)];
  for (const k of Object.keys(s.locks)) s.locks[k] = move(s.locks[k]);
  for (const [k, v] of Object.entries(s.renames)) if (same(v, from)) s.renames[k] = to;
  const old = base.def.phases.find((p) => same(p.name, from));
  if (old && !Object.keys(s.renames).some((k) => same(k, old.name))) s.renames[old.name] = to;
  for (const [k, v] of Object.entries(s.renames)) if (k === v) delete s.renames[k];
  // La fase scelta per un legame la aggiorna il server con la stessa mappa: qui cambia solo ciò che si legge.
  for (const l of s.links) {
    if (l.from === typeKey) [l.from_phase, l.from_default] = [move(l.from_phase), move(l.from_default)];
    if (l.to === typeKey) [l.to_phase, l.to_default] = [move(l.to_phase), move(l.to_default)];
  }
}

/** Rinomina una fase dappertutto; falso se il nome è vuoto o già usato. */
export function rename(s: PanelState, base: PanelState, typeKey: string, from: string, to: string): boolean {
  const name = to.trim();
  if (!name || (!same(from, name) && s.def.phases.some((p) => same(p.name, name)))) return false;
  renamePhase(s.def, from, name);
  follow(s, base, typeKey, from, name);
  return true;
}

/** Aggiunge una fase dopo un'altra e ne restituisce il nome. */
export const insertAfter = (s: PanelState, after: string, name: string) =>
  addStep(s.def, { after, name, roles: [], when: "", gate: null });

/** Le fasi in cui può finire ciò che sta in una fase da togliere: quella prima e quella dopo. */
export function neighbours(d: Definition, name: string): { prev?: Phase; next?: Phase } {
  const main = mainPath(d);
  const i = main.findIndex((p) => same(p.name, name));
  if (i < 0) return { prev: main.at(-2), next: undefined };
  return { prev: main[i - 1], next: main[i + 1] };
}

/** Toglie una fase: chi ci arrivava prosegue, e ciò che la citava passa alla fase scelta. */
export function drop(s: PanelState, base: PanelState, typeKey: string, name: string, dest: string) {
  const d = s.def;
  const { prev, next } = neighbours(d, name);
  const isMain = mainPath(d).some((p) => same(p.name, name));
  const overlap = (a: ProcessTransition, b: ProcessTransition) =>
    same(a.to, b.to) && (a.when ?? "") === (b.when ?? "") && a.from.some((f) => b.from.some((g) => same(f, g)));
  const joined: ProcessTransition[] = [];
  const add = (t: ProcessTransition) => {
    const kept = { ...t, from: t.from.filter((f) => !same(f, t.to) && !same(f, name)) };
    const all = [...d.transitions.filter((x) => !same(x.to, name)), ...joined];
    if (kept.from.length && !all.some((x) => overlap(x, kept))) joined.push(kept);
  };
  if (isMain && prev && next) {
    const forward = d.transitions.find((t) => !t.system && same(t.to, next.name) && t.from.some((f) => same(f, name)));
    add({ ...(forward ? structuredClone(forward) : { to: next.name, label: next.name }), from: [prev.name] });
  }
  for (const t of d.transitions) {
    // Le altre strade che arrivavano qui portano alla fase scelta; le altre uscite partono da lì.
    if (same(t.to, name) && !(prev && t.from.length === 1 && same(t.from[0], prev.name)))
      add({ ...structuredClone(t), to: dest, from: t.from.filter((f) => !prev || !same(f, prev.name)) });
    else if (!t.system && t.from.some((f) => same(f, name)) && !(next && same(t.to, next.name)))
      add({ ...structuredClone(t), from: [dest] });
  }
  removePhase(d, name);
  d.transitions.push(...joined);
  renamePhase(d, name, dest); // le condizioni e le azioni che la citavano
  follow(s, base, typeKey, name, dest);
}

/** Sposta una fase di un posto; i passaggi seguono il nuovo ordine. */
export function shift(d: Definition, name: string, by: -1 | 1) {
  const i = mainPath(d).findIndex((p) => same(p.name, name));
  if (i < 0) return;
  const order = mainPath(d).map((p) => p.name);
  const entry = order.slice(1).map((n, k) => forwardIndex(d, order[k], n));
  movePhase(d, name, i + by);
  // Il passaggio in avanti verso una fase parte sempre da quella che adesso la precede.
  mainPath(d).forEach((p, k, all) => {
    if (k === 0) return;
    const was = order.findIndex((n) => same(n, p.name));
    const t = was > 0 ? d.transitions[entry[was - 1]] : undefined;
    const prev = all[k - 1].name;
    if (!t) {
      if (forwardIndex(d, prev, p.name) < 0) d.transitions.push({ from: [prev], to: p.name, label: p.name });
      return;
    }
    const old = order[was - 1];
    if (same(old, prev)) return;
    t.from = [...new Set(t.from.map((f) => (same(f, old) ? prev : f)))].filter((f) => !same(f, p.name));
  });
}

/** Il passaggio che porta avanti da una fase alla successiva. */
export const forwardIndex = (d: Definition, from: string, to: string) =>
  d.transitions.findIndex((t) => !t.system && same(t.to, to) && t.from.some((f) => same(f, from)));

/** I passaggi con cui si arriva in una fase; il primo è quello che viene dalla fase prima. */
export function entries(d: Definition, name: string): number[] {
  const prev = neighbours(d, name).prev;
  const main = prev && mainPath(d).some((p) => same(p.name, name)) ? forwardIndex(d, prev.name, name) : -1;
  const all = d.transitions.flatMap((t, i) => (same(t.to, name) && i !== main ? [i] : []));
  return main >= 0 ? [main, ...all] : all;
}

/** I ritorni: passaggi che da una fase riportano a una precedente. */
export function returns(d: Definition): { from: number; to: number; label: string }[] {
  const main = mainPath(d);
  const at = (n: string) => main.findIndex((p) => same(p.name, n));
  const out = new Map<string, { from: number; to: number; label: string }>();
  for (const t of d.transitions) {
    const to = at(t.to);
    const from = Math.max(...t.from.map(at));
    if (to >= 0 && from > to) out.set(`${from}>${to}`, { from, to, label: t.label ?? "" });
  }
  return [...out.values()];
}

// ---------------------------------------------------------------------------
// Dati obbligatori: per i dati di base la regola è un controllo del passaggio

const presence = (key: string) => `${key.toLowerCase()}: presente`;

/** Il controllo chiede solo che il dato ci sia. */
export function onlyNeeds(g: Gate): string | null {
  if (!g.condition) return null;
  const m = toModel(g.condition);
  return m && m.rows.length === 1 && m.rows[0].op === "present" ? m.rows[0].fact : null;
}

/**
 * Quanti dati, controlli e regole ha una fase. Un controllo che chiede solo un dato di base è quel dato
 * obbligatorio: si conta lì e basta, come nelle regole della fase (PhaseRules.tsx).
 */
export function phaseCounts(
  s: Pick<PanelState, "def" | "fields">,
  base: { key: string; requirable: boolean }[],
  name: string,
): { data: number; checks: number; rules: number } {
  const d = s.def;
  const asked = base.filter((b) => b.requirable);
  const data =
    s.fields.filter((f) => same(f.from, name)).length + asked.filter((b) => same(requiredFrom(d, b.key), name)).length;
  const isData = (key: string) => {
    const g = (d.gates ?? []).find((x) => x.key === key);
    const f = g && onlyNeeds(g);
    return !!f && asked.some((b) => b.key.toLowerCase() === f.toLowerCase());
  };
  const checks = entries(d, name)
    .slice(0, 1)
    .flatMap((i) => d.transitions[i].gates ?? [])
    .filter((key) => !isData(key)).length;
  return { data, checks, rules: rulesIn(d, name).length };
}

/** Il controllo, qualunque altra cosa chieda, non passa se il dato manca. */
function needs(g: Gate, key: string): boolean {
  if (!g.condition) return false;
  try {
    const alts = parseClauses(g.condition);
    return (
      alts.length > 0 && alts.every((a) => a.some((c) => c.key === key && !c.negate && c.values[0]?.op === "present"))
    );
  } catch {
    return false;
  }
}

/** Da quale fase un dato di base è obbligatorio ("" = mai): la prima in cui non si entra senza. */
export function requiredFrom(d: Definition, key: string): string {
  const k = key.toLowerCase();
  const gates = new Set((d.gates ?? []).filter((g) => needs(g, k)).map((g) => g.key));
  if (!gates.size) return "";
  return (
    mainPath(d).find((p, i, all) => {
      const t = i ? d.transitions[forwardIndex(d, all[i - 1].name, p.name)] : undefined;
      return t?.gates?.some((g) => gates.has(g));
    })?.name ?? ""
  );
}

/** Rende un dato di base obbligatorio da una fase, o facoltativo con "". */
export function setRequiredFrom(d: Definition, key: string, gate: { name: string; message: string }, phase: string) {
  const k = key.toLowerCase();
  for (const g of d.gates ?? []) {
    if (!needs(g, k)) continue;
    const m = toModel(g.condition ?? "");
    if (!m || (m.join === "any" && m.rows.length > 1)) continue;
    const rest = m.rows.filter((r) => !(r.fact === k && r.op === "present"));
    if (rest.length) g.condition = fromModel({ ...m, rows: rest });
    else {
      for (const t of d.transitions) t.gates = t.gates?.filter((x) => x !== g.key);
      g.condition = "";
      g.check = undefined;
    }
  }
  d.gates = (d.gates ?? []).filter((g) => g.condition || g.check);
  if (!phase) return;
  const main = mainPath(d);
  const i = main.findIndex((p) => same(p.name, phase));
  const t = i > 0 ? d.transitions[forwardIndex(d, main[i - 1].name, phase)] : undefined;
  if (!t) return;
  const id = keyFrom(
    `serve ${k}`,
    d.gates.map((g) => g.key),
  );
  d.gates.push({ key: id, name: gate.name, condition: presence(k), message: gate.message });
  t.gates = [...(t.gates ?? []), id];
}

// ---------------------------------------------------------------------------
// Fino a quando si cambia

/** La fase da cui un dato è bloccato: quella dopo l'ultima in cui si cambia. */
export function lockedFrom(d: Definition, until: string): string {
  const main = mainPath(d);
  const i = main.findIndex((p) => same(p.name, until));
  return i < 0 ? "" : (main[i + 1]?.name ?? "");
}

/** L'inverso: bloccato da una fase vuol dire modificabile fino a quella prima. */
export function untilFor(d: Definition, lockedAt: string): string {
  const main = mainPath(d);
  const i = main.findIndex((p) => same(p.name, lockedAt));
  return i > 0 ? main[i - 1].name : "";
}

// ---------------------------------------------------------------------------
// Regole che partono in una fase

export const rulesIn = (d: Definition, phase: string): Rule[] =>
  (d.rules ?? []).filter((r) => {
    const [ev, p] = splitOn(r.on);
    return (ev === "enter" || ev === "exit") && same(p, phase);
  });
/** Le regole che non dipendono da una fase: alla nascita, quando cambia un dato, a scadenza. */
export const rulesAnytime = (d: Definition): Rule[] =>
  (d.rules ?? []).filter((r) => !["enter", "exit"].includes(splitOn(r.on)[0]));

// ---------------------------------------------------------------------------
// Legami

export const linkFrom = (l: LinkState) => l.from_phase || l.from_default;
export const linkTo = (l: LinkState) => l.to_phase || l.to_default;
