// Parti senza schermo della configurazione del gate: le modalità, i parametri a parole, il nome
// leggibile dell'ambiente e quale ambiente aprire per primo. Le usano la pagina delle regole, la
// vista d'insieme («Gate di produzione: che cosa controlla») e lo storico delle versioni.
import { lookup, tr } from "../../i18n/core";
import { RULE_NAMES, type GateConfig, type GatePolicy, type GateRule } from "../../api/gateApi";
import { phrase } from "../../configHub/groups";
import { factValueNames, humanFact, type ValueNames } from "../processEditor/model";
import { environmentName } from "../../components/environments";
import { loc } from "../../i18n/format";

// I nomi dei dati (chiave → nome) e dei loro valori che sono codici, per scrivere le condizioni a
// parole. Li registra chi ha letto la configurazione del gate (la pagina e la vista d'insieme) prima
// di disegnare le righe.
let dataNames: Record<string, string> = {};
let valueNames: ValueNames = {};
export function recordDataNames(facts: GateConfig["facts"] | undefined): void {
  const m: Record<string, string> = {};
  const lists = Object.values(facts ?? {});
  for (const list of lists) for (const f of list) if (!(f.key in m)) m[f.key] = f.name || humanFact(f.key);
  dataNames = m;
  valueNames = factValueNames(lists.flat());
}

export const MODES: { key: GatePolicy["mode"]; name: string; help: string }[] = [
  {
    key: "warn",
    get name() {
      return tr("settings.gate.mode.warn");
    },
    get help() {
      return tr("settings.gate.mode.warnHelp");
    },
  },
  {
    key: "block",
    get name() {
      return tr("settings.gate.mode.block");
    },
    get help() {
      return tr("settings.gate.mode.blockHelp");
    },
  },
  {
    key: "off",
    get name() {
      return tr("settings.gate.mode.off");
    },
    get help() {
      return tr("settings.gate.mode.offHelp");
    },
  },
];

export const modeName = (m: GatePolicy["mode"]): string => MODES.find((x) => x.key === m)?.name ?? m;

/**
 * I parametri di una regola a parole: «età massima dell'analisi: 30 giorni»
 * al posto di {"max_age_days":30}. Una chiave senza testo resta col suo nome.
 */
export function paramsText(params: Record<string, unknown> | undefined): string {
  const value = (v: unknown): string => {
    if (typeof v === "boolean") return v ? tr("settings.gate.param.yes") : tr("settings.gate.param.no");
    if (Array.isArray(v))
      return v.length === 0
        ? tr("settings.gate.param.none")
        : v.every((x) => typeof x !== "object")
          ? v.map((x) => lookup(`settings.gate.param.v.${String(x)}`) ?? String(x)).join(", ")
          : tr("settings.gate.param.count", { count: v.length });
    if (v == null || v === "") return tr("settings.gate.param.none");
    if (typeof v === "object") return tr("settings.gate.param.count", { count: Object.keys(v).length });
    return lookup(`settings.gate.param.v.${String(v)}`) ?? String(v);
  };
  // I giorni si scrivono con il nome (1 = lunedì); un elenco vuoto non dice niente e non si mostra; «dalle» prima di «alle».
  const weekday = (n: unknown) =>
    new Intl.DateTimeFormat(loc(), { weekday: "long", timeZone: "UTC" }).format(new Date(Date.UTC(2024, 0, Number(n))));
  const vuoto = (v: unknown) => v == null || v === "" || (Array.isArray(v) && v.length === 0);
  const ordine = (k: string) => (k === "days" ? 0 : k === "from" ? 1 : k === "to" ? 2 : 3);
  return Object.entries(params ?? {})
    .filter(([, v]) => !vuoto(v))
    .sort(([a], [b]) => ordine(a) - ordine(b))
    .map(
      ([k, v]) =>
        `${lookup(`settings.gate.param.k.${k}`) ?? k.replace(/_/g, " ")}: ${k === "when" && typeof v === "string" && v.trim() ? phrase(v, dataNames, valueNames) : k === "days" && Array.isArray(v) ? v.map(weekday).join(", ") : value(v)}`,
    )
    .join("; ");
}

/** Una condizione del gate in parole, con i nomi dei dati. */
export const ruleWhen = (src: string): string => phrase(src, dataNames, valueNames);

/** Lo stato di una regola: «blocca», «avvisa» o «spenta». */
export function ruleState(r: GateRule): string {
  return r.enabled ? modeName(r.level === "block" ? "block" : "warn").toLowerCase() : tr("configHub.gate.ruleOff");
}
/** Una regola in una riga: «blocca · gravità: critical; quante se ne tollerano: 0», oppure «spenta». */
export function ruleLine(r: GateRule): string {
  const p = paramsText(r.params);
  return `${ruleState(r)}${p ? ` · ${p}` : ""}`;
}
export const ruleName = (r: GateRule): string => (r.kind === "condition" && r.label ? r.label : RULE_NAMES[r.kind]);

/** Nome dell'ambiente come si legge: l'iniziale maiuscola, «Tutti gli altri» per il jolly. */
export function envLabel(name: string): string {
  if (name === "*") return tr("settings.gate.allOthers");
  const n = environmentName(name);
  return n.charAt(0).toUpperCase() + n.slice(1);
}

export const isProductionEnv = (cfg: GateConfig, env: string): boolean =>
  cfg.environments.find((e) => e.name === env)?.production ?? /^prod/.test(env);

/**
 * L'ambiente che conta per il rilascio: la produzione con regole che bloccano; altrimenti la
 * produzione con regole, altrimenti il primo ambiente che blocca, altrimenti il primo.
 */
export function blockingEnv(cfg: GateConfig, names: string[]): string | null {
  const pol = (n: string) => cfg.policies.find((p) => p.environment === n);
  const blocks = (n: string) => pol(n)?.mode === "block";
  return (
    names.find((n) => isProductionEnv(cfg, n) && blocks(n)) ??
    names.find((n) => isProductionEnv(cfg, n) && pol(n)) ??
    names.find((n) => blocks(n)) ??
    names[0] ??
    null
  );
}

/** Le applicazioni toccate dalle regole di un ambiente: per «*» quelle degli ambienti senza regole proprie. */
export function appsTouched(cfg: GateConfig, env: string): number {
  const by = cfg.apps_by_env ?? {};
  if (env !== "*") return new Set(by[env] ?? []).size;
  const own = new Set(cfg.policies.map((p) => p.environment));
  const ids = new Set<string>();
  for (const [e, apps] of Object.entries(by)) if (!own.has(e)) for (const a of apps) ids.add(a);
  return ids.size;
}
