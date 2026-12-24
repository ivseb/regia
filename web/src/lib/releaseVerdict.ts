// Che cosa si legge per primo di un rilascio: se si può installare o dove gira già, e che cosa ne dice il gate.
import type { ReleaseGate } from "../api/gateApi";
import type { ReleaseDetail } from "../api/releasesApi";

export type VerdictGate = {
  pending: number;
  unavailable: number;
  noPolicy: number;
  gates: Pick<ReleaseGate, "environment" | "blocked" | "installed" | "accepted" | "recorded" | "result" | "reasons">[];
};

/** Dove sta la versione: da installare, installata, sostituita, pubblicata ma ferma. */
export type VerdictPlace =
  | { is: "planned"; environment: string }
  | { is: "running"; environments: string[]; since: string }
  | { is: "replaced"; environment: string; version: string }
  | { is: "waiting" };

/** Che cosa dice il gate: prima di installare (`no`, `yes`…) o della versione già installata (`was…`). */
export type VerdictAnswer =
  | "no"
  | "yes"
  | "warn"
  | "override"
  | "free"
  | "unknown"
  | "noChange"
  | "wasYes"
  | "wasWarn"
  | "wasNo"
  | "wasOverride"
  | "wasNotAsked";

export type Verdict = {
  place: VerdictPlace;
  answer: VerdictAnswer | null;
  /** L'ambiente di cui parla il gate, se non è già quello del rilascio. */
  environment: string;
  /** Le regole che dicono no o avvisano. */
  rules: string[];
  tone: "ok" | "flag" | "danger" | "plain";
};

function placeOf(d: Pick<ReleaseDetail, "release" | "plan" | "arrived">): VerdictPlace {
  if (d.plan?.status === "planned") return { is: "planned", environment: d.plan.environment };
  const here = (d.arrived ?? []).filter((a) => a.current);
  if (here.length > 0)
    return {
      is: "running",
      environments: here.map((a) => a.environment),
      since: here.reduce((min, a) => (a.at < min ? a.at : min), here[0].at),
    };
  const gone = (d.arrived ?? []).filter((a) => a.replaced_by);
  const last = gone.find((a) => a.production) ?? gone[0];
  if (last) return { is: "replaced", environment: last.environment, version: last.replaced_by! };
  if (d.release.environment) return { is: "running", environments: [d.release.environment], since: d.release.at };
  return { is: "waiting" };
}

function installedAnswer(gates: VerdictGate["gates"]): VerdictAnswer {
  const how = (g: VerdictGate["gates"][number]): VerdictAnswer => {
    if (g.recorded?.overridden || g.accepted?.how === "override") return "wasOverride";
    if (g.accepted?.how === "ignored" || g.recorded?.outcome === "fail") return "wasNo";
    if (g.accepted?.how === "no_decision" || !g.recorded) return g.accepted?.how === "warn" ? "wasWarn" : "wasNotAsked";
    return g.recorded.outcome === "warn" || g.accepted?.how === "warn" ? "wasWarn" : "wasYes";
  };
  const all = gates.map(how);
  // Con più ambienti si dice la risposta che pesa di più.
  return (["wasNo", "wasOverride", "wasNotAsked", "wasWarn", "wasYes"] as const).find((x) => all.includes(x))!;
}

function gateAnswer(place: VerdictPlace, g: VerdictGate, next?: string): VerdictAnswer | null {
  if (g.pending > 0) return null;
  if (g.gates.length === 0) {
    // Di una versione che gira già non serve dire che non si sa se si può installare.
    if (g.unavailable) return place.is === "running" ? null : "unknown";
    return g.noPolicy && place.is === "planned" ? "free" : null;
  }
  if (g.gates.every((x) => x.installed)) return installedAnswer(g.gates);
  const open = g.gates.filter((x) => !x.installed);
  if (open.some((x) => x.blocked)) return "no";
  // Il gate può non chiedere il change, ma senza autorizzazione il rilascio non esce lo stesso.
  if (place.is === "planned" && (next === "change" || next === "authorize")) return "noChange";
  if (open.some((x) => x.accepted?.how === "override")) return "override";
  return open.some((x) => x.result !== "pass") ? "warn" : "yes";
}

const TONE: Record<VerdictAnswer, Verdict["tone"]> = {
  no: "danger",
  yes: "ok",
  warn: "flag",
  override: "flag",
  free: "plain",
  unknown: "flag",
  noChange: "flag",
  wasYes: "ok",
  wasWarn: "flag",
  wasNo: "danger",
  wasOverride: "flag",
  wasNotAsked: "flag",
};

/** Nullo per un rilascio annullato: lo dice già la sua riga. */
export function verdictOf(
  d: Pick<ReleaseDetail, "release" | "plan" | "arrived" | "next">,
  g: VerdictGate,
): Verdict | null {
  if (d.release.voided || d.plan?.status === "cancelled") return null;
  const place = placeOf(d);
  const answer = place.is === "replaced" ? null : gateAnswer(place, g, d.next?.kind);
  const said = g.gates.filter((x) => (answer === "no" ? x.blocked : x.result !== "pass"));
  const rules =
    answer === "no" || answer === "warn"
      ? said.flatMap((x) => x.reasons.filter((r) => answer !== "no" || r.status === "fail").map((r) => r.label))
      : [];
  return {
    place,
    answer,
    environment: (said[0] ?? g.gates[0])?.environment ?? "",
    rules: [...new Set(rules)],
    tone: answer ? TONE[answer] : "plain",
  };
}
