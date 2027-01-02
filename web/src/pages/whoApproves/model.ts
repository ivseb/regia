// «Chi approva»: funzioni pure su soglie, passi e cambiamenti, provate con `pnpm test`
// (web/test/who-approves.test.ts). I testi arrivano dalla funzione `say` (la t della pagina),
// così qui non si importa il catalogo.
import type { Approver, Area, PolicyChange, Rule, Step, Thresholds, When } from "../../api/whoApprovesApi.ts";

/** Un livello di rischio con nome (deroghe ai requisiti, vulnerabilità): punteggio → nome. */
export type Level = { score: number; name: string };
export type Say = (key: string, params?: Record<string, string | number>) => string;

export type Fmt = {
  say: Say;
  /** Importo in centesimi → «50.000 €». */
  money: (cents: number) => string;
  kind: Thresholds;
  levels?: Level[];
  /** Le soglie della bozza: la soglia «tutto il resto» si legge «Oltre <il limite più alto>». */
  context?: Rule[];
  /** La condizione libera di una regola a parole («Se Dimensione è grande»); senza, si legge com'è scritta. */
  ifText?: (src: string) => string;
  /** di cosa si decide (documenti, richieste, change…): le frasi del riquadro usano il nome della cosa. */
  area?: Area;
};

/** il nome della cosa su cui si decide, con l'accordo («3 documenti», «aperti»). */
export function whatOf(f: Pick<Fmt, "say" | "area">, count: number): { cosa: string; aperti: string } {
  const a = f.area ?? "other";
  return {
    cosa: f.say(`whoApproves.approva.cosa.${a}`, { count }),
    aperti: f.say(`whoApproves.approva.cosa.${a}.aperti`, { count }),
  };
}

/** I confini della soglia sulla dimensione della politica (importo o rischio). */
export function boundsOf(w: When, kind: Thresholds): { lte?: number; gt?: number } {
  return kind === "risk" ? { lte: w.risk_lte, gt: w.risk_gt } : { lte: w.amount_lte, gt: w.amount_gt };
}

/** Senza soglie né driver (la condizione libera si guarda a parte: vedi hasIf). */
export function isBare(w: When): boolean {
  return w.amount_lte == null && w.amount_gt == null && w.risk_lte == null && w.risk_gt == null && !w.driver;
}

/** La regola ha una condizione libera (anche ancora da scrivere). */
export function hasIf(w: When): boolean {
  return w.if !== undefined;
}

/** Vale per tutti i casi: nessuna soglia, nessun driver, nessuna condizione libera. */
export function isCatchAll(w: When): boolean {
  return isBare(w) && !hasIf(w);
}

/** Il valore di un confine come si legge: importo, livello di rischio o punteggio. */
export function boundText(v: number, f: Fmt): string {
  if (f.kind === "risk") {
    const l = f.levels?.find((x) => x.score === v);
    return l ? l.name : f.say("whoApproves.approva.rischio", { n: v });
  }
  return f.money(v);
}

/** Etichetta di una condizione presa da sola (anteprima): «Fino a 50.000 €», «In tutti gli altri casi». */
export function whenText(w: When, f: Fmt): string {
  const { lte, gt } = boundsOf(w, f.kind);
  const cond = w.if?.trim() ? (f.ifText ? f.ifText(w.if) : w.if) : "";
  let s: string;
  if (lte != null && gt != null)
    s = f.say("whoApproves.approva.threshold.tra", { da: boundText(gt, f), a: boundText(lte, f) });
  else if (lte != null) s = f.say("whoApproves.approva.threshold.fino", { v: boundText(lte, f) });
  else if (gt != null) s = f.say("whoApproves.approva.threshold.beyond", { v: boundText(gt, f) });
  else if (hasIf(w) && !w.driver) s = "";
  else {
    const tops = (f.context ?? []).map((r) => boundsOf(r.when, f.kind).lte).filter((x): x is number => x != null);
    // «In tutti gli altri casi» solo se ci sono altri casi; con una regola sola vale sempre.
    const others = (f.context?.length ?? 0) > 1;
    s =
      tops.length > 0 && !w.driver
        ? f.say("whoApproves.approva.threshold.beyond", { v: boundText(Math.max(...tops), f) })
        : others || w.driver
          ? f.say("whoApproves.approva.threshold.otherwise")
          : f.say("whoApproves.approva.threshold.sempre");
  }
  // una regola appena creata non ha ancora né limiti né condizione: «Nuovo caso», non un titolo vuoto.
  return (
    [s, w.driver ? f.say("whoApproves.approva.threshold.driver", { driver: w.driver }) : "", cond]
      .filter(Boolean)
      .join(" · ") || f.say("whoApproves.approva.newCase")
  );
}

/**
 * Etichetta della soglia i nella tabella: come whenText, ma l'ultima soglia senza limiti dopo
 * altre si legge «Oltre <il limite più alto prima>», e una sola soglia senza limiti «Sempre».
 */
export function thresholdLabel(rules: Rule[], i: number, f: Fmt): string {
  const w = rules[i].when;
  if (isCatchAll(w)) {
    if (rules.length === 1) return f.say("whoApproves.approva.threshold.sempre");
    const before = rules
      .slice(0, i)
      .map((r) => boundsOf(r.when, f.kind).lte)
      .filter((x): x is number => x != null);
    if (before.length > 0)
      return f.say("whoApproves.approva.threshold.beyond", { v: boundText(Math.max(...before), f) });
  }
  return whenText(w, { ...f, context: f.context ?? rules });
}

export function approverKey(a: Approver): string {
  if (a.role !== undefined) return `role:${a.role}`;
  if (a.body !== undefined) return `body:${a.body}`;
  if (a.group !== undefined) return `group:${a.group}`;
  return `member:${a.member ?? ""}`;
}

const BODY_KINDS = ["investment_committee", "steering", "architecture_board", "cab", "cab_emergency"];

/**
 * Che cosa manca al posto di chi approva: il comitato, il ruolo, il gruppo o la persona che la regola cita e
 * che non c'è (o non c'è più). Le regole di partenza citano il tipo di comitato: allora se ne dice il nome.
 */
export function missingText(a: Approver, say: Say): string {
  if (!(a.role ?? a.body ?? a.group ?? a.member ?? "").trim()) return say("whoApproves.approva.missing.choose");
  if (a.body !== undefined)
    return say(
      BODY_KINDS.includes(a.body)
        ? `whoApproves.approva.missing.body.${a.body}`
        : "whoApproves.approva.missing.body.any",
    );
  if (a.role !== undefined) return say("whoApproves.approva.missing.role");
  return say(a.group !== undefined ? "whoApproves.approva.missing.group" : "whoApproves.approva.missing.member");
}

/** La regola cita qualcuno che non c'è (chi non è ancora stato scelto in una bozza non conta). */
export function hasMissing(rules: Rule[], names: Record<string, string>): boolean {
  return rules.some((r) =>
    r.steps.some((s) => s.approvers.some((a) => !!(a.role ?? a.body ?? a.group ?? a.member) && !names[approverKey(a)])),
  );
}

/** Le firme di una regola in una forma che si confronta: stessi passi, stessi approvatori, stesso modo. */
function signature(steps: Step[]): string {
  return JSON.stringify(
    steps.map((s) => [
      s.approvers.map(approverKey).sort(),
      s.approvers.length > 1 || s.approvers[0]?.role ? (s.mode ?? "all") : "",
      !!s.independent,
    ]),
  );
}

/** L'intervallo di una regola fatta solo di soglie; null se ha anche un driver, una condizione o l'altra dimensione. */
function rangeOf(w: When, kind: Thresholds): { gt: number; lte: number } | null {
  const other = kind === "risk" ? (w.amount_lte ?? w.amount_gt) : (w.risk_lte ?? w.risk_gt);
  if (hasIf(w) || w.driver || other != null) return null;
  const b = boundsOf(w, kind);
  return { gt: b.gt ?? -Infinity, lte: b.lte ?? Infinity };
}

/**
 * Le regole come si leggono: due soglie vicine con le stesse firme sono un caso solo («Sempre: Titolare del
 * rischio», non due righe uguali che fanno cercare la differenza). La regola salvata non cambia: vale la prima
 * che corrisponde, quindi unire due intervalli attigui e vicini nell'ordine dà lo stesso risultato.
 */
export function mergeSameSteps(rules: Rule[], kind: Thresholds): Rule[] {
  const out: Rule[] = [];
  for (const r of rules) {
    const last = out.at(-1);
    const a = last && rangeOf(last.when, kind);
    const b = rangeOf(r.when, kind);
    if (
      !last ||
      !a ||
      !b ||
      Math.max(a.gt, b.gt) > Math.min(a.lte, b.lte) ||
      !!last.automatic !== !!r.automatic ||
      signature(last.steps) !== signature(r.steps)
    ) {
      out.push(r);
      continue;
    }
    const lte = Math.max(a.lte, b.lte);
    const gt = Math.min(a.gt, b.gt);
    const upper = setBound({}, "lte", kind, lte === Infinity ? undefined : lte);
    out[out.length - 1] = { ...last, when: setBound(upper, "gt", kind, gt === -Infinity ? undefined : gt) };
  }
  return out;
}

/** la frase del passo, «Devono firmare tutti: A, B» / «Ne basta uno fra: A, B»; con un ruolo solo, senza ripetere il nome; un solo nome senza ruolo: nessuna scelta da dire. */
export function modeText(s: Step, names: string[], say: Say): string {
  if (names.length === 0) return "";
  const hasRole = s.approvers.some((a) => a.role !== undefined && a.role !== "");
  if (names.length < 2 && !hasRole) return "";
  // Un ruolo solo ripeterebbe il nome scritto subito sopra («Sponsor» e «Devono firmare tutti: Sponsor»), ma può
  // essere coperto da più persone e «tutti / ne basta uno» conta ancora: la regola si scrive senza il nome.
  if (names.length === 1)
    return (s.mode ?? "all") === "any"
      ? say("whoApproves.approva.modo.amongOneRole")
      : say("whoApproves.approva.modo.amongAllRole");
  const list = names.join(say("whoApproves.approva.e"));
  return (s.mode ?? "all") === "any"
    ? say("whoApproves.approva.modo.amongOne", { names: list })
    : say("whoApproves.approva.modo.fraTutti", { names: list });
}

/** Che cosa si legge al posto di chi firma: «nessuna firma» scelta per un cancello di fase, o nessun passo. */
export function noStepsText(r: Pick<Rule, "automatic">, say: Say): string {
  return say(r.automatic ? "whoApproves.approva.automatic.short" : "whoApproves.approva.noApproval");
}

/** La regola che non chiede firme: il cancello di fase si apre da solo. */
export function withoutSignature(r: Rule): Rule {
  return { when: r.when, steps: [], automatic: true };
}

/** La regola torna a chiedere una firma, con i passi di prima o con uno da scegliere. */
export function withSignature(r: Rule, before: Step[]): Rule {
  return { when: r.when, steps: before.length > 0 ? before : [{ approvers: [{ role: "" }], mode: "all" }] };
}

/** I passi in una riga: «Sponsor → PMO e Finanza → Comitato investimenti». */
export function stepsLine(steps: string[][], say: Say): string {
  if (steps.length === 0) return say("whoApproves.approva.noApproval");
  return steps.map((s) => s.join(say("whoApproves.approva.e"))).join(" → ");
}

export function stepNames(steps: Step[], nameOf: (a: Approver) => string): string[][] {
  return steps.map((s) => s.approvers.map(nameOf));
}

const asWhen = (v: unknown): When => (v && typeof v === "object" ? (v as When) : {});
const asSteps = (v: unknown): string[][] => (Array.isArray(v) ? (v as string[][]) : []);

const asStrings = (v: unknown): string[] => (Array.isArray(v) ? (v as string[]) : []);

/** «Il passo 2 (PMO) non ha nessuno su 12 documenti: …»; il rimedio dipende da cosa c'è nel passo. */
export function stepWithoutPeopleText(p: Record<string, unknown>, say: Say): string {
  const kind = p.kind === "group" || p.kind === "body" ? p.kind : "member";
  return say(`whoApproves.approva.cambia.passoVuoto.${kind}`, {
    n: Number(p.step ?? 1),
    name: String(p.name ?? ""),
    count: Number(p.count ?? 0),
  });
}

/** Dove si rimedia a un passo senza nessuno: il gruppo, l'organo o la persona. */
export function stepWithoutPeopleLink(p: Record<string, unknown>): { to: string; search?: Record<string, string> } {
  const id = String(p.id ?? "");
  if (p.kind === "group") return { to: "/settings/people", search: { tab: "groups", ...(id ? { sel: id } : {}) } };
  if (p.kind === "body") return { to: "/governance" };
  return { to: "/settings/people", search: { tab: "members", ...(id ? { sel: id } : {}) } };
}

/** La frase di un cambiamento dell'anteprima («Cosa cambia se pubblichi»). */
export function changeText(c: PolicyChange, f: Fmt): string {
  const p = c.params ?? {};
  const line = (v: unknown) => (p.automatic ? noStepsText({ automatic: true }, f.say) : stepsLine(asSteps(v), f.say));
  const phase = (v: unknown) => (typeof v === "string" && v ? v : f.say("whoApproves.approva.esito.nessuna"));
  switch (c.code) {
    case "rule_added":
      return f.say("whoApproves.approva.cambia.added", {
        soglia: whenText(asWhen(p.when), f),
        passi: line(p.steps),
      });
    case "rule_removed":
      return f.say("whoApproves.approva.cambia.tolta", { soglia: whenText(asWhen(p.when), f), passi: line(p.steps) });
    case "threshold_changed":
      return p.steps_after !== undefined
        ? f.say("whoApproves.approva.cambia.thresholdSteps", {
            prima: whenText(asWhen(p.before), f),
            dopo: whenText(asWhen(p.after), f),
            passiPrima: line(p.steps_before),
            passiDopo: line(p.steps_after),
          })
        : f.say("whoApproves.approva.cambia.threshold", {
            prima: whenText(asWhen(p.before), f),
            dopo: whenText(asWhen(p.after), f),
          });
    case "steps_changed":
      return f.say("whoApproves.approva.cambia.passi", {
        soglia: whenText(asWhen(p.when), f),
        prima: line(p.steps_before),
        dopo: line(p.steps_after),
      });
    case "signature_dropped":
      return f.say("whoApproves.approva.cambia.signatureDropped", {
        soglia: whenText(asWhen(p.when), f),
        prima: line(p.steps),
      });
    case "signature_required":
      return f.say("whoApproves.approva.cambia.signatureRequired", {
        soglia: whenText(asWhen(p.when), f),
        dopo: line(p.steps),
      });
    case "outcome_changed": {
      const o = p.outcome === "reject" ? "reject" : p.outcome === "defer" ? "defer" : "approve";
      return f.say(`whoApproves.approva.cambia.esito.${o}`, { prima: phase(p.before), dopo: phase(p.after) });
    }
    case "open_requests":
      return f.say("whoApproves.approva.cambia.aperte", {
        count: Number(p.count ?? 0),
        ...whatOf(f, Number(p.count ?? 0)),
      });
    case "due_days_changed":
      return Number(p.after ?? 0) > 0
        ? f.say("whoApproves.approva.cambia.scadenza", { prima: Number(p.before ?? 0), dopo: Number(p.after ?? 0) })
        : f.say("whoApproves.approva.cambia.deadlineRemoved");
    case "role_missing_open":
      return f.say("whoApproves.approva.cambia.roleMissing", {
        role: String(p.role ?? ""),
        count: Number(p.count ?? 0),
        ...whatOf(f, Number(p.count ?? 0)),
      });
    case "step_independence_changed":
      return f.say(p.after ? "projects.governance.reviewAdded" : "projects.governance.reviewRemoved", {
        n: Number(p.step ?? 1),
        rule: whenText(asWhen(p.when), f),
      });
    case "step_mode_changed":
      return f.say(p.after === "any" ? "whoApproves.approva.cambia.modeOne" : "whoApproves.approva.cambia.modeAll", {
        n: Number(p.step ?? 1),
        names: asStrings(p.names).join(f.say("whoApproves.approva.e")),
      });
    case "step_without_people":
      return stepWithoutPeopleText(p, f.say);
    default:
      return f.say("whoApproves.approva.cambia.nessuno");
  }
}

/** Una copia profonda delle regole (la bozza non tocca i dati letti). */
export function copyRules(rules: Rule[]): Rule[] {
  return rules.map((r) => ({
    ...(r.automatic ? { automatic: true } : {}),
    when: { ...r.when },
    steps: r.steps.map((s) => ({
      approvers: s.approvers.map((a) => ({ ...a })),
      ...(s.mode ? { mode: s.mode } : {}),
      ...(s.independent ? { independent: true } : {}),
    })),
  }));
}

/**
 * Una soglia in più. Se l'ultima soglia vale per «tutto il resto», la nuova va subito prima,
 * con un limite oltre quelli che ci sono (il doppio dell'importo più alto, o il livello dopo);
 * altrimenti si aggiunge in fondo una soglia per «tutto il resto». I passi si copiano
 * dall'ultima soglia, così si parte da qualcosa di sensato.
 */
export function addThreshold(rules: Rule[], f: Pick<Fmt, "kind" | "levels">): Rule[] {
  const out = copyRules(rules);
  const last = out.at(-1);
  const steps = last ? copyRules([last])[0].steps : [];
  if (last && !isCatchAll(last.when)) {
    out.push({ when: {}, steps });
    return out;
  }
  const highest = out
    .slice(0, -1)
    .map((r) => boundsOf(r.when, f.kind).lte)
    .filter((x): x is number => x != null);
  const top = highest.length > 0 ? Math.max(...highest) : undefined;
  let v: number;
  if (f.kind === "risk") {
    const next = f.levels
      ?.map((l) => l.score)
      .sort((a, b) => a - b)
      .find((s) => top === undefined || s > top);
    v = next ?? (top ?? 0) + 1;
  } else {
    v = top ? top * 2 : 5_000_000;
  }
  const when: When = f.kind === "risk" ? { risk_lte: v } : { amount_lte: v };
  out.splice(Math.max(out.length - 1, 0), 0, { when, steps });
  return out;
}

/** La soglia con il confine cambiato (undefined lo toglie). */
export function setBound(w: When, which: "lte" | "gt", kind: Thresholds, v: number | undefined): When {
  const key = (
    kind === "risk" ? (which === "lte" ? "risk_lte" : "risk_gt") : which === "lte" ? "amount_lte" : "amount_gt"
  ) as keyof When;
  const out: When = { ...w };
  if (v === undefined || Number.isNaN(v)) delete out[key];
  else (out as Record<string, unknown>)[key] = v;
  return out;
}

/** «50.000», «50000», «1.250,50» → centesimi; testo vuoto o non numerico → undefined. */
export function parseEuro(s: string): number | undefined {
  const clean = s.replace(/[^\d,]/g, "").replace(",", ".");
  if (!clean) return undefined;
  const n = Number(clean);
  return Number.isFinite(n) ? Math.round(n * 100) : undefined;
}

/** Centesimi → testo per il campo (euro interi, senza separatori). */
export function euroInput(cents: number | undefined): string {
  if (cents == null) return "";
  const v = cents / 100;
  return Number.isInteger(v) ? String(v) : v.toFixed(2).replace(".", ",");
}

/** Passi senza approvatori vuoti (un approvatore senza scelta si scarta, poi i passi vuoti). */
export function cleanRules(rules: Rule[]): Rule[] {
  return rules.map((r) => ({
    ...(r.automatic ? { automatic: true } : {}),
    when: r.when.if !== undefined && r.when.if.trim() === "" ? omitIf(r.when) : r.when,
    steps: r.steps
      .map((s) => ({
        approvers: s.approvers.filter((a) => (a.role ?? a.body ?? a.group ?? a.member ?? "").trim() !== ""),
        ...(s.mode ? { mode: s.mode } : {}),
        ...(s.independent ? { independent: true } : {}),
      }))
      .filter((s) => s.approvers.length > 0),
  }));
}

/**
 * I ruoli con un nome solo: due moduli possono chiamare allo stesso modo due ruoli diversi («Compliance»).
 * Di un nome resta il ruolo già scelto nel passo, altrimenti il primo dell'elenco.
 */
export function uniqueRoleNames<R extends { key: string; name: string }>(roles: R[], picked?: string): R[] {
  const chosen = new Map<string, R>();
  for (const r of roles) {
    const n = r.name.trim().toLowerCase();
    if (!chosen.has(n) || r.key === picked) chosen.set(n, r);
  }
  const keep = new Set(chosen.values());
  return roles.filter((r) => keep.has(r));
}

function omitIf(w: When): When {
  const { if: _unused, ...rest } = w;
  return rest;
}

/** Una regola con una condizione libera ancora vuota: la bozza non è completa. */
export function hasEmptyIf(rules: Rule[]): boolean {
  return rules.some((r) => r.when.if !== undefined && r.when.if.trim() === "");
}

/**
 * Una regola per un caso particolare (condizione libera), messa prima dell'ultima: dove non ci sono soglie
 * (cancelli di fase) le regole con condizione vengono prima e l'ultima vale per tutto il resto. I passi si
 * copiano dall'ultima regola, così si parte da qualcosa di sensato.
 */
export function addConditionRule(rules: Rule[]): Rule[] {
  const out = copyRules(rules);
  const last = out.at(-1);
  const from: Rule = last ? copyRules([last])[0] : { when: {}, steps: [{ approvers: [{ role: "" }], mode: "all" }] };
  out.splice(Math.max(out.length - 1, 0), 0, { ...from, when: { if: "" } });
  return out;
}

// La regola è inserita prima dei casi generali. Le firme della regola di
// chiusura vengono copiate nella bozza e restano modificabili.
export const planPhaseNames = [
  "Requisiti",
  "Analisi funzionale",
  "Analisi tecnica",
  "Sviluppo",
  "Test e accettazione",
  "Deployment",
  "Verifiche post-deployment",
];
export function addPhaseRule(rules: Rule[], phase: string): Rule[] {
  if (!planPhaseNames.includes(phase)) return rules;
  const next = addConditionRule(rules);
  const [created] = next.splice(Math.max(0, next.length - 2), 1);
  created.when.if = `plan_phase: "${phase}"`;
  return [created, ...next];
}

export function changeOrder(rules: Rule[], at: number, by: -1 | 1): Rule[] {
  const to = at + by;
  if (!rules[at]?.when.if?.trim() || !rules[to]?.when.if?.trim()) return rules;
  const next = [...rules];
  [next[at], next[to]] = [next[to], next[at]];
  return next;
}
