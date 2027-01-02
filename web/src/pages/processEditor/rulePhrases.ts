// Frasi delle regole «Quando… allora…» (docs/development/sentence-rules.md): funzioni pure, senza
// React, provate con `pnpm test`. L'editor (RuleSentence.tsx) le usa per l'elenco e per i menu.
// Gli eventi sono quelli del motore (internal/engine/automation/automation.go): create, enter:<fase>,
// exit:<fase>, change:<campo>, review:<tipo di valutazione>, at:<data>:<±giorni>, every:day, every:week:<1-7>,
// linked:enter:<fase | meaning:<key> | category:<category>> (un elemento collegato entra in una fase).
import type { ActionSchema, FactInfo, NamedKey, Rule, RuleAction } from "../../api";
import type { Key, tr } from "../../i18n/core.ts";
import { CATEGORIES, describeCondition, splitOn, type ValueNames } from "./model.ts";
import { MEANING_NAME } from "./meanings.ts";

type T = typeof tr;

/** Azioni offerte a frase, nell'ordine del menu. Le altre azioni di una regola restano modificabili a campi. */
export const SENTENCE_ACTIONS = [
  "open_review",
  "apply_baseline",
  "assign_role",
  "set_field",
  "set_phase",
  "notify",
  "add_comment",
  "create_linked",
  "webhook",
  "create_project",
  "set_linked_phase",
  "register_in_portfolio",
] as const;
export type SentenceAction = (typeof SENTENCE_ACTIONS)[number];
export const isSentence = (kind: string): kind is SentenceAction =>
  (SENTENCE_ACTIONS as readonly string[]).includes(kind);

/** Elementi che hanno un elemento collegato (la richiesta e il suo progetto): per loro valgono l'evento «linked:» e le azioni sul collegato. */
export const LINKED_TYPES = ["business_request", "project"] as const;
/** Le azioni che hanno senso solo su certi tipi di elemento: le altre valgono per tutti. */
const ACTION_TYPES: Partial<Record<SentenceAction, readonly string[]>> = {
  create_project: ["business_request"],
  register_in_portfolio: ["project"],
  set_linked_phase: LINKED_TYPES,
};
/** Dice se l'azione si offre nel processo di quel tipo di elemento. */
export const actionFits = (kind: string, typeKey: string | undefined): boolean => {
  const only = ACTION_TYPES[kind as SentenceAction];
  return !only || !typeKey || only.includes(typeKey);
};
/** Il nome dell'azione nel menu. */
export const actionTypeKey = (kind: string): Key =>
  isNewKind(kind) ? (`rules.tipo.${kind}` as Key) : (`settings.regole.tipo.${kind}` as Key);
const isNewKind = (kind: string) =>
  kind === "create_project" || kind === "set_linked_phase" || kind === "register_in_portfolio";

export type RuleRefs = {
  reviewTypes: { key: string; name: string; scope: string }[];
  catalogs: { key: string; name: string }[];
  /** Nomi dei dati di ciò su cui l'azione agisce: la condizione di «apri la valutazione su ogni applicazione» parla di quelle, non del progetto. */
  reached?: Partial<Record<string, { facts: Record<string, string>; values: ValueNames }>>;
  /** I nomi sono arrivati (o non si possono leggere): si può scrivere il nome di una regola nuova. */
  loaded: boolean;
};

/** Nomi per leggere la regola: ruoli, schemi delle azioni, fatti, campi, date, tipi, relazioni, spazi. */
export type Names = {
  roles?: NamedKey[];
  schemas?: ActionSchema[];
  facts?: Record<string, string>;
  /** Nomi dei valori che sono codici (chiave del dato → codice → nome). */
  values?: ValueNames;
  fields?: NamedKey[];
  dates?: NamedKey[];
  types?: NamedKey[];
  relations?: NamedKey[];
  spaces?: NamedKey[];
  /** Tipi di valutazione (per l'evento «si conclude la valutazione»). */
  reviewTypes?: NamedKey[];
};

// ---------------------------------------------------------------------------
// Eventi

export type RuleEvent =
  | { kind: "create" }
  | { kind: "enter" | "exit"; phase: string }
  | { kind: "change"; field: string }
  /** Si conclude una valutazione: review è la chiave del tipo, «*» per qualunque. */
  | { kind: "review"; review: string }
  | { kind: "at"; date: string; offset: number }
  /** weekday 0 = ogni giorno, 1-7 = lunedì…domenica. */
  | { kind: "every"; weekday: number }
  /** Un elemento collegato entra in una fase: per nome, per significato o per categoria. */
  | { kind: "linked"; mode: "phase" | "meaning" | "category"; value: string }
  | { kind: "unknown"; raw: string };

/** Scarto massimo, in giorni, di un evento «at:» (come nel motore). */
export const MAX_OFFSET_DAYS = 3650;
const KEY_RE = /^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$/;

/** Il campo «on» di una regola, analizzato come fa il motore; ciò che non si riconosce è «unknown». */
export function parseEvent(on: string): RuleEvent {
  const raw = on.trim();
  const i = raw.indexOf(":");
  const kind = i < 0 ? raw : raw.slice(0, i);
  const rest = i < 0 ? "" : raw.slice(i + 1);
  switch (kind) {
    case "create":
      if (i < 0) return { kind };
      break;
    case "enter":
    case "exit":
      return { kind, phase: splitOn(raw)[1] };
    case "change":
      if (KEY_RE.test(rest)) return { kind, field: rest };
      break;
    case "review":
      if (rest === "*" || KEY_RE.test(rest)) return { kind, review: rest };
      break;
    case "at": {
      const j = rest.lastIndexOf(":");
      if (j <= 0) break;
      const date = rest.slice(0, j);
      const off = rest.slice(j + 1).replace(/^\+/, "");
      const n = /^-?\d+$/.test(off) ? Number(off) : NaN;
      if (KEY_RE.test(date) && Number.isInteger(n) && Math.abs(n) <= MAX_OFFSET_DAYS) return { kind, date, offset: n };
      break;
    }
    case "linked": {
      const v = rest.startsWith("enter:") ? rest.slice(6).trim() : "";
      if (!v) break;
      if (v.startsWith("meaning:")) return { kind, mode: "meaning", value: v.slice(8) };
      if (v.startsWith("category:")) return { kind, mode: "category", value: v.slice(9) };
      return { kind, mode: "phase", value: v };
    }
    case "every": {
      if (rest === "day") return { kind, weekday: 0 };
      const m = /^week:([1-7])$/.exec(rest);
      if (m) return { kind, weekday: Number(m[1]) };
      break;
    }
  }
  return { kind: "unknown", raw: on };
}

/** L'evento torna nel formato salvato. */
export function formatEvent(ev: RuleEvent): string {
  switch (ev.kind) {
    case "create":
      return "create";
    case "enter":
    case "exit":
      return `${ev.kind}:${ev.phase}`;
    case "change":
      return `change:${ev.field}`;
    case "review":
      return `review:${ev.review}`;
    case "at":
      return `at:${ev.date}:${ev.offset}`;
    case "every":
      return ev.weekday ? `every:week:${ev.weekday}` : "every:day";
    case "linked":
      return `linked:enter:${ev.mode === "meaning" ? "meaning:" : ev.mode === "category" ? "category:" : ""}${ev.value}`;
  }
  return ev.raw;
}

/** Il genere dell'evento, com'è nel menu «Quando». */
export function eventChoice(on: string): string {
  const ev = parseEvent(on);
  if (ev.kind === "every") return ev.weekday ? "every:week" : "every:day";
  return ev.kind === "change" || ev.kind === "review" || ev.kind === "at" || ev.kind === "linked" ? ev.kind : on;
}

/**
 * L'evento che si ottiene scegliendo un genere nel menu. `kept` sono gli eventi già scritti in questa
 * regola: chi passa a un altro genere e torna indietro ritrova la sua scelta, non quella di partenza.
 */
export function eventFor(
  choice: string,
  first: { field?: string; date?: string },
  kept: Readonly<Record<string, string>> = {},
): string {
  if (kept[choice]) return kept[choice];
  switch (choice) {
    case "change":
      return formatEvent({ kind: "change", field: first.field ?? "titolo" });
    case "review":
      return formatEvent({ kind: "review", review: "*" });
    case "at":
      return formatEvent({ kind: "at", date: first.date ?? "due", offset: -7 });
    case "every:week":
      return "every:week:1";
    case "linked":
      return formatEvent({ kind: "linked", mode: "meaning", value: "execution" });
  }
  return choice;
}

/** Eventi eseguiti dal lavoratore (a tempo o periodici): hanno l'anteprima sui prossimi giorni e le esecuzioni. */
export const isTimed = (on: string) => {
  const k = parseEvent(on).kind;
  return k === "at" || k === "every";
};

export const WEEKDAYS = [
  "settings.regole.giorno.1",
  "settings.regole.giorno.2",
  "settings.regole.giorno.3",
  "settings.regole.giorno.4",
  "settings.regole.giorno.5",
  "settings.regole.giorno.6",
  "settings.regole.giorno.7",
] as const;

/** Nome di un campo del tipo («titolo» è il titolo dell'elemento). */
export function fieldName(t: T, key: string | undefined, names: Names = {}): string {
  if (!key) return t("settings.regole.chi.nessuno");
  if (key === "titolo") return t("settings.regole.fieldTitle");
  return names.fields?.find((f) => f.key === key)?.name ?? key;
}

/** Nome di una data dell'elemento («scadenza», «campo.fine»…). */
function dateName(t: T, key: string, names: Names): string {
  const d = names.dates?.find((x) => x.key === key)?.name;
  if (d) return d;
  if (key.startsWith("campo.")) return fieldName(t, key.slice(6), names);
  return key;
}

const nameOf = (list: NamedKey[] | undefined, key: string | undefined, none: string) =>
  key ? (list?.find((x) => x.key === key)?.name ?? key) : none;

/** Il nome di ciò che l'evento «linked:» aspetta: il significato o la categoria in parole, la fase com'è scritta. */
export function linkedValueName(t: T, ev: Extract<RuleEvent, { kind: "linked" }>): string {
  if (ev.mode === "meaning") return MEANING_NAME[ev.value] ? t(MEANING_NAME[ev.value]) : ev.value;
  if (ev.mode === "category") return CATEGORIES.find((c) => c.key === ev.value)?.name ?? ev.value;
  return ev.value;
}

/** Il nome di una fase indicata per significato («meaning:execution»), o la fase com'è scritta. */
export function phaseRefName(t: T, ref: string): string {
  const m = ref.startsWith("meaning:") ? ref.slice(8) : "";
  return m && MEANING_NAME[m] ? t(MEANING_NAME[m]) : ref;
}

/** L'evento in parole: «si crea», «entra nella fase «X»», «mancano 30 giorni a «Scadenza»», «ogni lunedì». */
export function eventPhrase(t: T, on: string, names: Names = {}): string {
  const ev = parseEvent(on);
  switch (ev.kind) {
    case "create":
      return t("settings.regole.evento.create");
    case "enter":
      return t("settings.regole.evento.enter", { phase: ev.phase });
    case "exit":
      return t("settings.regole.evento.exit", { phase: ev.phase });
    case "change":
      return t("settings.regole.evento.change", { field: fieldName(t, ev.field, names) });
    case "review":
      return ev.review === "*"
        ? t("settings.regole.evento.assessmentAny")
        : t("settings.regole.evento.valutazione", {
            review: names.reviewTypes?.find((x) => x.key === ev.review)?.name ?? ev.review,
          });
    case "at": {
      const date = dateName(t, ev.date, names);
      if (ev.offset < 0) return t("settings.regole.evento.atPrima", { count: -ev.offset, date });
      if (ev.offset > 0) return t("settings.regole.evento.atAfter", { count: ev.offset, date });
      return t("settings.regole.evento.atDay", { date });
    }
    case "every":
      return ev.weekday
        ? t("settings.regole.evento.everyWeek", { day: t(WEEKDAYS[ev.weekday - 1]) })
        : t("settings.regole.evento.everyDay");
    case "linked":
      return t(`rules.evento.collegato.${ev.mode}`, { value: linkedValueName(t, ev) });
  }
  return ev.raw.trim() || t("settings.regole.chi.nessuno");
}

/** Fatto che porta il valore di un campo degli eventi «change:»: il campo «titolo» è il fatto «title». */
export function factOfChangeField(field: string): string {
  return field === "titolo" ? "title" : field;
}

/**
 * Fatti in più per la condizione di un evento «change:<campo>»: il valore precedente
 * (before.<fatto>) e, se manca, il fatto stesso (il valore nuovo).
 */
export function changeFacts(t: T, on: string, facts: FactInfo[], names: Names = {}): FactInfo[] {
  const ev = parseEvent(on);
  if (ev.kind !== "change") return [];
  const key = factOfChangeField(ev.field);
  const base = facts.find((f) => f.key === key);
  const name = base?.name ?? fieldName(t, ev.field, names);
  const out: FactInfo[] = [];
  if (!base) out.push({ key, name, kind: "text", source: ev.field === "titolo" ? "base" : "field" });
  out.push({
    key: `before.${key}`,
    name: t("settings.regole.evento.prima", { name }),
    kind: base?.kind ?? "text",
    values: base?.values,
    source: base?.source ?? "field",
  });
  return out;
}

// ---------------------------------------------------------------------------
// Azioni

/** Un testo da modello, accorciato per la frase. */
function excerpt(s: string | undefined, n = 60): string {
  const v = (s ?? "").split(/\s+/).filter(Boolean).join(" ");
  if (!v) return "…";
  return v.length <= n ? v : `${v.slice(0, n - 1)}…`;
}

/** I destinatari di una notifica in parole: «il gruppo «X» e chi segue l'elemento». */
function recipients(t: T, a: RuleAction, names: Names): string {
  const parts: string[] = [];
  if (a.member) parts.push(t("settings.regole.chi.membro"));
  if (a.group) parts.push(t("settings.regole.chi.gruppo", { name: a.group }));
  if (a.role) parts.push(t("settings.regole.chi.ruolo", { role: nameOf(names.roles, a.role, "") }));
  if (a.params?.followers === "true") parts.push(t("settings.regole.chi.followers"));
  if (!parts.length) return t("settings.regole.chi.nessuno");
  if (parts.length === 1) return parts[0];
  return t("settings.regole.chi.elenco", { first: parts.slice(0, -1).join(", "), last: parts[parts.length - 1] });
}

/** Un'azione in parole: «apri la valutazione «Sicurezza»», «imposta «Priorità» a «alta»». */
export function actionPhrase(t: T, a: RuleAction, refs: RuleRefs, names: Names = {}): string {
  const reached = refs.reached?.[refs.reviewTypes.find((x) => x.key === a.ref)?.scope ?? "impact"];
  const when = a.when ? describeCondition(a.when, reached?.facts, reached?.values) : "";
  const none = t("settings.regole.chi.nessuno");
  const p = a.params ?? {};
  switch (a.kind) {
    case "open_review": {
      const rt = refs.reviewTypes.find((x) => x.key === a.ref);
      const name = rt?.name ?? (a.ref || none);
      if (when && rt?.scope === "work_package")
        return t("assessments.progetto.regole.open_reviewWp", { name, condition: when });
      return when
        ? t("settings.regole.azione.open_reviewImpacts", { name, condition: when })
        : t("settings.regole.azione.open_review", { name });
    }
    case "apply_baseline": {
      const name = refs.catalogs.find((x) => x.key === a.ref)?.name ?? (a.ref || none);
      return when
        ? t("settings.regole.azione.apply_baselineImpacts", { name, condition: when })
        : t("settings.regole.azione.apply_baseline", { name });
    }
    case "assign_role": {
      const role = names.roles?.find((r) => r.key === a.role)?.name ?? (a.role || none);
      if (a.group) return t("settings.regole.azione.assign_roleGroup", { role, name: a.group });
      return t("settings.regole.azione.assign_role", { role, who: a.member ? t("settings.regole.chi.membro") : none });
    }
    case "set_field": {
      const field = fieldName(t, p.field, names);
      if (p.mode === "clear") return t("settings.regole.azione.set_fieldClear", { field });
      if (p.mode === "today") {
        const days = Number.parseInt(p.days ?? "", 10) || 0;
        if (days > 0) return t("settings.regole.azione.set_fieldTodayPlus", { field, count: days });
        if (days < 0) return t("settings.regole.azione.set_fieldTodayMinus", { field, count: -days });
        return t("settings.regole.azione.set_fieldToday", { field });
      }
      return t("settings.regole.azione.set_field", { field, value: excerpt(p.value) });
    }
    case "notify":
      return t("settings.regole.azione.notify", { who: recipients(t, a, names), message: excerpt(p.message) });
    case "add_comment":
      return t("settings.regole.azione.add_comment", { text: excerpt(p.text) });
    case "create_linked": {
      const args = {
        type: nameOf(names.types, p.type, none),
        title: excerpt(p.title),
        relation: nameOf(names.relations, p.relation, none),
        where: p.space ? " " + t("settings.regole.azione.inSpace", { space: nameOf(names.spaces, p.space, none) }) : "",
      };
      return t(
        p.direction === "in" ? "settings.regole.azione.create_linkedIn" : "settings.regole.azione.create_linked",
        args,
      );
    }
    case "webhook":
      return t("settings.regole.azione.webhook", { name: p.webhook || none });
    case "create_project":
      return t("rules.azione.create_project");
    case "register_in_portfolio":
      return t("rules.azione.register_in_portfolio");
    case "set_linked_phase":
      return t(
        p.phase?.startsWith("meaning:") ? "rules.azione.set_linked_phaseMeaning" : "rules.azione.set_linked_phase",
        { phase: p.phase ? phaseRefName(t, p.phase) : none },
      );
    case "set_phase": {
      const phase = p.phase || none;
      return p.comment?.trim()
        ? t("settings.regole.azione.set_phaseReason", { phase, comment: excerpt(p.comment) })
        : t("settings.regole.azione.set_phase", { phase });
    }
  }
  return t("settings.regole.azione.altra", {
    name: (names.schemas?.find((s) => s.kind === a.kind)?.name ?? a.kind).toLowerCase(),
  });
}

/** La regola intera in una frase. Le regole periodiche iniziano con «Ogni giorno…», le altre con «Quando…». */
export function ruleSentence(
  t: T,
  r: Pick<Rule, "on" | "when" | "actions">,
  refs: RuleRefs,
  names: Names = {},
): string {
  const ev = parseEvent(r.on);
  const event = eventPhrase(t, r.on, names);
  const actions = r.actions.length
    ? r.actions.map((a) => actionPhrase(t, a, refs, names)).join(", ")
    : t("settings.regole.noAction");
  let facts = names.facts;
  if (ev.kind === "change")
    facts = {
      ...facts,
      [`before.${factOfChangeField(ev.field)}`]: t("settings.regole.evento.prima", {
        name: facts?.[factOfChangeField(ev.field)] ?? fieldName(t, ev.field, names),
      }),
    };
  const when = r.when?.trim() ? describeCondition(r.when, facts, names.values) : "";
  if (ev.kind === "every") {
    const Event = event.charAt(0).toUpperCase() + event.slice(1);
    return when
      ? t("settings.regole.periodicPhraseIf", { event: Event, condition: when, actions })
      : t("settings.regole.periodicPhrase", { event: Event, actions });
  }
  return when
    ? t("settings.regole.fraseSe", { event, condition: when, actions })
    : t("settings.regole.frase", { event, actions });
}
