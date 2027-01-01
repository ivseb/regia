// Le valutazioni che il percorso apre, una per riga: in quali casi, quando, in quanto tempo e con chi. Nel processo
// sono azioni sparse nelle regole; qui si leggono e si cambiano insieme.
// Funzioni pure, provate in web/test/element-panel-reviews.test.ts.
import type { Definition, ReviewType, Rule, RuleAction } from "../../api";
import type { ReviewSetting } from "../../api/elementPanelApi";
import { fromGroups, toGroups } from "../../configHub/groups.ts";
import { parseClauses, splitOn, type CondRow } from "../processEditor/model.ts";
import { mainPath, nowNamed, type PanelState } from "./model.ts";
import { factsOf, stepIndex } from "./steps.ts";

/** Tempi e persone di un tipo di valutazione. Zero giorni = nessun termine, nessun avviso in più. */
export type ReviewState = Required<ReviewSetting> & {
  name: string;
  scope: ReviewType["scope"];
  unit: string;
  canEdit: boolean;
};

/** Un caso in cui la valutazione si apre: per quali elementi e quando. */
export type Opening = {
  /** `create`, `declared` (alla nascita o appena il dato lo dice), `review:<tipo>`, `enter:<fase>`, o un altro evento. */
  moment: string;
  when: string;
  /** Condizione della regola quando «per quali» parla delle applicazioni o degli impatti: qui si legge e basta. */
  outer: string;
  sources: { rule: string; action: number }[];
};

const OPEN = "open_review";
/** Dove si aprono le valutazioni dei processi di un tipo: sull'elemento e su ogni cosa che tocca. */
export const SCOPES: Partial<Record<string, readonly [ReviewType["scope"], ReviewType["scope"]]>> = {
  business_request: ["request", "impact"],
  project: ["project", "work_package"],
};
/** La valutazione si apre su ogni applicazione o impatto, non una volta sola. */
export const perItem = (scope: ReviewType["scope"]) => scope === "impact" || scope === "work_package";

export const reviewState = (x: ReviewType): ReviewState => ({
  key: x.key,
  name: x.name,
  scope: x.scope,
  unit: x.unit,
  canEdit: !!x.can_edit,
  unit_id: x.unit_id,
  owner_roles: x.owner_roles,
  compile_days: x.compile_days ?? 0,
  sla_days: x.sla_days,
  escalation_days: x.escalation_days ?? 0,
  watch_days: x.watch_days ?? 0,
  watch_roles: x.watch_roles,
  mandatory: x.mandatory,
});

const SETTINGS = [
  "unit_id",
  "owner_roles",
  "compile_days",
  "sla_days",
  "escalation_days",
  "watch_days",
  "watch_roles",
  "mandatory",
] as const;

/** Le modifiche a tempi e persone, solo i campi che cambiano. */
export function reviewChanges(base: ReviewState[], now: ReviewState[]): ReviewSetting[] {
  const plain = (v: unknown) => JSON.stringify(Array.isArray(v) ? [...v].sort() : v);
  return now.flatMap((x) => {
    const was = base.find((y) => y.key === x.key);
    const diff = SETTINGS.filter((k) => was && plain(was[k]) !== plain(x[k]));
    return diff.length ? [{ key: x.key, ...Object.fromEntries(diff.map((k) => [k, x[k]])) } as ReviewSetting] : [];
  });
}

const opens = (a: RuleAction, type: string) => a.kind === OPEN && a.ref === type;
/** La regola non fa altro che aprire valutazioni: il pannello la racconta nella riga della valutazione. */
export const onlyOpens = (r: Rule) => r.actions.length > 0 && r.actions.every((a) => a.kind === OPEN);

/** I tipi di valutazione che il percorso apre, nell'ordine in cui compaiono. */
export const openedTypes = (d: Definition): string[] => [
  ...new Set((d.rules ?? []).flatMap((r) => r.actions.flatMap((a) => (a.kind === OPEN && a.ref ? [a.ref] : [])))),
];

/** In quali casi si apre una valutazione. */
export function openingsOf(d: Definition, type: string, each: boolean): Opening[] {
  const found = (d.rules ?? []).flatMap((r) =>
    r.actions.flatMap((a, i) =>
      opens(a, type)
        ? [
            {
              moment: r.on,
              when: ((each ? a.when : r.when) ?? "").trim(),
              outer: each ? (r.when ?? "").trim() : "",
              sources: [{ rule: r.key, action: i }],
            },
          ]
        : [],
    ),
  );
  if (each) return found;
  // «Alla nascita» più «quando cambia il dato», con la stessa condizione, è un caso solo: appena lo si dichiara.
  const out: Opening[] = [];
  for (const o of found) {
    const born = o.when !== "" && found.some((x) => x.moment === "create" && x.when === o.when);
    const changes = found.filter((x) => x.when === o.when && splitOn(x.moment)[0] === "change");
    if (!born || !changes.length || (o.moment !== "create" && !changes.includes(o))) {
      out.push(o);
      continue;
    }
    const same = out.find((x) => x.moment === "declared" && x.when === o.when);
    if (same) same.sources.push(...o.sources);
    else out.push({ ...o, moment: "declared", sources: [...o.sources] });
  }
  return out;
}

/** Gli stessi casi com'erano in vigore, con i nomi che le fasi hanno adesso. */
export const openingsBefore = (s: PanelState, base: PanelState, type: string, each: boolean): Opening[] =>
  openingsOf(base.def, type, each).map((o) => {
    const [ev, phase] = splitOn(o.moment);
    return ev === "enter" || ev === "exit" ? { ...o, moment: `${ev}:${nowNamed(s, phase)}` } : o;
  });
export const sameOpenings = (a: Opening[], b: Opening[]): boolean => {
  const key = (x: Opening[]) => JSON.stringify(x.map((o) => [o.moment.toLowerCase(), o.when]).sort());
  return key(a) === key(b);
};

/** I dati di una condizione che, cambiando, la possono rendere vera. */
export function declaredFacts(when: string, fields: readonly { key: string }[]): string[] {
  let keys: string[];
  try {
    keys = [...new Set(parseClauses(when).flatMap((a) => a.map((c) => c.key)))];
  } catch {
    return [];
  }
  return keys.flatMap((k) => fields.find((f) => f.key.toLowerCase() === k)?.key ?? []);
}

/** Gli eventi che servono perché un caso si apra nel momento scelto. */
function eventsOf(moment: string, when: string, fields: readonly { key: string }[]): string[] {
  if (moment !== "declared") return [moment];
  return ["create", ...declaredFacts(when, fields).map((f) => `change:${f}`)];
}

type Writing = {
  /** I campi che possono far scattare «quando cambia». */
  fields: readonly { key: string }[];
  /** Il nome di una regola, scritto dalla sua frase. */
  name: (r: Rule) => string;
};

/** Cambia un caso (o ne aggiunge uno, senza `old`): riscrive le regole che servono e toglie quelle rimaste vuote. */
export function setOpening(
  d: Definition,
  type: string,
  each: boolean,
  old: Opening | undefined,
  next: { moment: string; when: string } | null,
  w: Writing,
) {
  const rules = d.rules ?? [];
  const mine = (old?.sources ?? []).map((x) => ({ ...x, r: rules.find((r) => r.key === x.rule)! })).filter((x) => x.r);
  const model: RuleAction = structuredClone(mine[0]?.r.actions[mine[0].action]) ?? { kind: OPEN, ref: type };
  const spare = mine.filter((x) => x.r.actions.length === 1).map((x) => x.r);
  for (const x of mine) if (!spare.includes(x.r)) x.r.actions = x.r.actions.filter((a) => !opens(a, type));
  const keep: Rule[] = [];
  for (const on of next ? eventsOf(next.moment, next.when, w.fields) : []) {
    const again = spare.find((r) => r.on === on && !keep.includes(r)) ?? spare.find((r) => !keep.includes(r));
    const r: Rule = again ?? { key: freeKey(`opens_${type}`, rules), name: "", on, actions: [] };
    const before = JSON.stringify([r.on, r.when ?? "", r.actions]);
    r.on = on;
    if (each) model.when = next!.when || undefined;
    r.when = (each ? r.when || old?.outer : next!.when) || undefined;
    r.actions = [structuredClone(model)];
    if (before !== JSON.stringify([r.on, r.when ?? "", r.actions])) r.name = w.name(r);
    keep.push(r);
    if (!again) {
      // La regola nuova va vicino alle sue compagne, così l'elenco si legge nello stesso ordine.
      const at = keep.length > 1 ? rules.indexOf(keep[keep.length - 2]) + 1 : rules.length;
      rules.splice(at, 0, r);
    }
  }
  d.rules = rules.filter((r) => r.actions.length > 0 && (!spare.includes(r) || keep.includes(r)));
}

function freeKey(name: string, used: readonly { key: string }[]): string {
  let key = name;
  for (let n = 2; used.some((r) => r.key === key); n++) key = `${name}_${n}`;
  return key;
}

/** Rimette una valutazione com'è in vigore: casi, tempi e persone. */
export function restoreReview(s: PanelState, base: PanelState, type: string) {
  const was = base.reviews.find((x) => x.key === type);
  s.reviews = s.reviews.map((x) => (x.key === type && was ? structuredClone(was) : x));
  for (const r of s.def.rules ?? []) r.actions = r.actions.filter((a) => !opens(a, type));
  const order = (base.def.rules ?? []).map((r) => r.key);
  const rules = (s.def.rules ?? []).filter((r) => r.actions.length > 0);
  for (const r of base.def.rules ?? []) {
    const back = r.actions.filter((a) => opens(a, type));
    if (!back.length) continue;
    const now = rules.find((x) => x.key === r.key);
    if (now) now.actions = [...now.actions, ...structuredClone(back)];
    else {
      const [ev, phase] = splitOn(r.on);
      const on = ev === "enter" || ev === "exit" ? `${ev}:${nowNamed(s, phase)}` : r.on;
      rules.push({ ...structuredClone(r), on, actions: structuredClone(back) });
    }
  }
  const at = (r: Rule) => (order.includes(r.key) ? order.indexOf(r.key) : order.length);
  s.def.rules = rules.sort((a, b) => at(a) - at(b));
}

/** Le fasi in cui non si entra con una valutazione obbligatoria ancora aperta. */
export function gatedPhases(d: Definition, each: boolean): string[] {
  const own = each ? /^open_mandatory(_work_package)?_assessments$/ : /^open_mandatory(_project)?_assessments$/;
  return mainPath(d).flatMap((p, i, all) => {
    const t = i ? d.transitions[stepIndex(d, all[i - 1].name, p.name)] : undefined;
    const stops = (t?.gates ?? []).some((k) => {
      const g = d.gates?.find((x) => x.key === k);
      return !!g && factsOf(g).some((f) => own.test(f));
    });
    return stops ? [p.name] : [];
  });
}

const CLOSED = "-open_mandatory_assessments: >0";

/** Le fasi che possono aspettare le valutazioni: quelle in cui si arriva da un'altra. */
export const waitable = (d: Definition): string[] =>
  mainPath(d).flatMap((p, i, all) => (i && stepIndex(d, all[i - 1].name, p.name) >= 0 ? [p.name] : []));

/** Da adesso non si entra in una fase con una valutazione obbligatoria ancora aperta. */
export function waitAt(d: Definition, phase: string, name: string, message: string) {
  const main = mainPath(d);
  const i = main.findIndex((p) => p.name === phase);
  const step = i > 0 ? d.transitions[stepIndex(d, main[i - 1].name, phase)] : undefined;
  if (!step) return;
  const gates = d.gates ?? [];
  let g = gates.find((x) => (x.condition ?? "").trim() === CLOSED && !x.warn);
  if (!g) {
    g = { key: freeKey("reviews_closed", gates), name, condition: CLOSED, message };
    d.gates = [...gates, g];
  }
  if (!step.gates?.includes(g.key)) step.gates = [...(step.gates ?? []), g.key];
}

// ---------------------------------------------------------------------------
// «Solo in certi casi»: un dato e i suoi valori, oppure un altro

/** Le righe semplici di una condizione; null se chiede di più e serve il costruttore completo. */
export function casesOf(when: string): CondRow[] | null {
  const groups = toGroups(when);
  if (!groups) return null;
  const rows = groups.flat();
  const simple = groups.every((g) => g.length <= 1) && rows.every((r) => ["is", "yes", "no"].includes(r.op));
  return simple ? rows : null;
}
export const whenOf = (rows: CondRow[]): string => fromGroups(rows.map((r) => [r]));
