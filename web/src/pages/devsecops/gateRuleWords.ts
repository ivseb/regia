// Una regola del gate come si direbbe a voce, dopo «Non si va se…»: ogni pezzo è un motivo per cui la regola dice no.
import { lookup, tr } from "../../i18n/core";
import { loc } from "../../i18n/format";
import { checkLabel, type GateRule } from "../../api/gateApi";
import { asList, asNum, asStr } from "./gateParams";
import { ruleWhen } from "./gateConfigModel";

const quoted = (names: string[]) => names.map((n) => `«${n}»`).join(", ");
const named = (values: string[]) => values.map((v) => lookup(`settings.gate.param.v.${v}`) ?? v).join(", ");

/** «critica», «critica o alta», «critica, alta o media»: da quella gravità in su. */
function severityFrom(level: string): string {
  switch (level) {
    case "critical":
      return tr("settings.gatevista.if.sevCritical");
    case "medium":
      return tr("settings.gatevista.if.sevMedium");
    case "low":
      return tr("settings.gatevista.if.sevLow");
    default:
      return tr("settings.gatevista.if.sevHigh");
  }
}

type Params = Record<string, unknown>;

function vulnerabilities(p: Params): string[] {
  const sev = severityFrom(asStr(p.severity, "high"));
  const fix = p.only_fixable === true;
  const sources = asList<string>(p.sources);
  const age = asNum(p.max_age_days, 0);
  return [
    tr(fix ? "settings.gatevista.if.vulnFixable" : "settings.gatevista.if.vuln", { count: asNum(p.max, 0), sev }),
    p.require_report === true || age > 0 || p.require_digest === true ? tr("settings.gatevista.if.noScan") : "",
    age > 0 ? tr("settings.gatevista.if.oldScan", { count: age }) : "",
    p.require_digest === true ? tr("settings.gatevista.if.digest") : "",
    sources.length > 0 ? tr("settings.gatevista.if.sources", { names: sources.join(", ") }) : "",
  ];
}

function change(p: Params): string[] {
  const phases = asList<string>(p.phases);
  const sn = asStr(p.servicenow);
  const missing = p.require_change === true ? tr("settings.gatevista.if.noChange") : "";
  if (sn === "require")
    return [missing, tr("settings.gatevista.if.serviceNow"), ...(phases.length ? [phase(phases)] : [])];
  const open = phases.length
    ? tr("settings.gatevista.if.changeOrPhase", { phases: quoted(phases) })
    : tr("settings.gatevista.if.change");
  return [missing, sn === "accept" ? `${open} ${tr("settings.gatevista.if.serviceNowToo")}` : open];
}
const phase = (phases: string[]) => tr("settings.gatevista.if.phase", { phases: quoted(phases) });

function tests(p: Params): string[] {
  const pct = asNum(p.min_executed_pct, 0);
  const defects = asStr(p.defects_severity);
  return [
    p.require_results === true ? tr("settings.gatevista.if.noTests") : "",
    pct > 0 ? tr("settings.gatevista.if.executed", { pct }) : "",
    tr("settings.gatevista.if.failed", { count: asNum(p.max_failed, 0) }),
    typeof p.max_blocked === "number" ? tr("settings.gatevista.if.blocked", { count: p.max_blocked }) : "",
    defects
      ? tr("settings.gatevista.if.defects", { count: asNum(p.max_open_defects, 0), sev: severityFrom(defects) })
      : "",
  ];
}

/** «lunedì–venerdì» se i giorni sono di fila, altrimenti uno per uno. */
function weekdays(days: number[]): string {
  const name = (n: number) =>
    new Intl.DateTimeFormat(loc(), { weekday: "long", timeZone: "UTC" }).format(new Date(Date.UTC(2024, 0, n)));
  const d = [...days].sort((a, b) => a - b);
  const inARow = d.length > 2 && d.every((x, i) => i === 0 || x === d[i - 1] + 1);
  return inARow ? `${name(d[0])}–${name(d[d.length - 1])}` : d.map(name).join(", ");
}

function releaseWindow(p: Params): string[] {
  const days = asList<number>(p.days);
  const from = asStr(p.from);
  const to = asStr(p.to);
  const hours = from || to ? `${from || "00:00"}–${to || "24:00"}` : "";
  const when = [days.length > 0 && days.length < 7 ? weekdays(days) : "", hours].filter(Boolean).join(", ");
  const blackouts = asList<unknown>(p.blackouts).length;
  const outside = when ? tr("settings.gatevista.if.window", { when }) : "";
  return [
    outside && p.use_change_window === true ? `${outside} ${tr("settings.gatevista.if.changeWindow")}` : outside,
    blackouts > 0 ? tr("settings.gatevista.if.blackout", { count: blackouts }) : "",
  ];
}

function codeFindings(p: Params): string[] {
  const cats = asList<string>(p.categories);
  return [
    tr("settings.gatevista.if.code", {
      count: asNum(p.max, 0),
      sev: severityFrom(asStr(p.severity, "high")),
      what: named(cats.length ? cats : ["secret", "code", "config"]),
    }),
    p.require_scan === true ? tr("settings.gatevista.if.noCodeScan") : "",
    p.valid_only === true && (!cats.length || cats.includes("secret")) ? tr("settings.gatevista.if.validOnly") : "",
  ];
}

function securityTest(p: Params): string[] {
  const kinds = asList<string>(p.kinds);
  const levels = asList<string>(p.block_on);
  return [
    tr("settings.gatevista.if.noSecurityTest", { kinds: named(kinds.length ? kinds : ["pentest"]) }),
    asNum(p.max_age_days, 0) > 0 ? tr("settings.gatevista.if.oldTest", { count: asNum(p.max_age_days, 0) }) : "",
    tr("settings.gatevista.if.openFindings", { sev: named(levels.length ? levels : ["critical", "high"]) }),
  ];
}

function acceptance(p: Params): string[] {
  const kinds = asList<string>(p.kinds);
  const names = (kinds.length ? kinds : ["acceptance"]).map((k) => lookup(`test.kind.${k}`) ?? k).join(", ");
  return [tr("settings.gatevista.if.acceptance", { kinds: names })];
}

function condition(r: GateRule, when: string): string {
  if (!when) return tr("settings.gatevista.if.noCondition");
  return r.label
    ? tr("settings.gatevista.if.namedCondition", { name: r.label, when: ruleWhen(when) })
    : tr("settings.gatevista.if.condition", { when: ruleWhen(when) });
}

function clauses(r: GateRule): string[] {
  const p = (r.params ?? {}) as Params;
  switch (r.kind) {
    case "requirements":
      return [tr("settings.gatevista.if.requirements")];
    case "vulnerabilities":
      return vulnerabilities(p);
    case "change_approved":
      return change(p);
    case "checks": {
      const names = asList<string>(p.names);
      return [
        names.length > 0
          ? tr("settings.gatevista.if.checks", { names: names.map(checkLabel).join(", ") })
          : tr("settings.gatevista.if.noChecks"),
        asNum(p.max_age_days, 0) > 0 ? tr("settings.gatevista.if.oldChecks", { count: asNum(p.max_age_days, 0) }) : "",
      ];
    }
    case "tests":
      return tests(p);
    case "code_quality":
      return [
        tr("settings.gatevista.if.quality"),
        p.require_analysis === true ? tr("settings.gatevista.if.noQuality") : "",
        asNum(p.max_age_days, 0) > 0 ? tr("settings.gatevista.if.oldScan", { count: asNum(p.max_age_days, 0) }) : "",
      ];
    case "acceptance":
      return acceptance(p);
    case "security_test":
      return securityTest(p);
    case "window":
      return releaseWindow(p);
    case "code_findings":
      return codeFindings(p);
    default:
      return [condition(r, asStr(p.when).trim())];
  }
}

/** Quando la regola dice no, in una frase; vuota se così com'è non dice mai no. */
export function failsWhen(r: GateRule): string {
  const text = clauses(r).filter(Boolean).join(tr("settings.gatevista.if.or"));
  const when = r.kind === "condition" ? "" : asStr((r.params as Params | undefined)?.when).trim();
  return text && when ? `${text} (${tr("settings.gatevista.if.only", { when: ruleWhen(when) })})` : text;
}
