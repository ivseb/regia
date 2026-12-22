import type { ReleaseGate, ReleaseGateItem, ReleaseGateReply } from "../../api/gateApi";
import type { Componente, Rilascio } from "../../api/panelsApi";
import type { ArrivedEnv, ReleaseDetail } from "../../api/releasesApi";

export function releaseDestinations(c: Pick<Componente, "installed" | "waiting" | "replaced">) {
  const targets = new Map<string, { environment?: string; installed: boolean }>();
  for (const installed of [true, false]) {
    for (const name of installed ? c.installed : [...c.waiting, ...(c.replaced ?? []).map((r) => r.environment)]) {
      const environment = name.trim();
      const key = environment.toLowerCase();
      if (key && !targets.has(key)) targets.set(key, { environment, installed });
    }
  }
  // Senza una destinazione esplicita il server sceglie la prima produzione con regole.
  if (!targets.size) targets.set("", { installed: false });
  return [...targets.values()];
}

/** L'identificativo è locale alla fotografia del pannello. Il contenuto completo
 * della richiesta fa parte della chiave di cache, compresi servizio e change. */
export function releaseChecks(group: Pick<Rilascio, "change" | "components">, groupIndex: number): ReleaseGateItem[] {
  return group.components.flatMap((c, i) => {
    return releaseDestinations(c).map((target, j) => ({
      check_id: `${groupIndex}.${i}.${j}`,
      application: c.application_ref ?? "",
      service: c.service,
      version: c.to,
      change: group.change || undefined,
      ...target,
    }));
  });
}

/** Una versione pubblicata senza ambiente non è per questo già installata.
 * Lo storico è riferito agli arrivi effettivi della stessa versione e change. */
export function detailChecks({
  release: r,
  plan,
  arrived,
}: Pick<ReleaseDetail, "release" | "plan" | "arrived">): ReleaseGateItem[] {
  if (plan?.status === "cancelled" || r.voided) return [];
  if (plan?.status === "planned")
    return [
      {
        check_id: "plan",
        application: plan.application_key ?? plan.application_id ?? "",
        service: plan.service || undefined,
        version: plan.version,
        environment: plan.environment || undefined,
        change: plan.change?.number || r.change_number || undefined,
        installed: false,
      },
    ];

  const base = {
    application: r.application_id ?? "",
    service: r.service || undefined,
    version: r.version,
    change: r.change?.number || r.change_number || undefined,
  };
  if (r.environment) return [{ ...base, check_id: "detail", environment: r.environment, installed: true }];
  const matches = (a: ArrivedEnv) =>
    a.production && (!a.change || !base.change || a.change === base.change || r.change?.aliases?.includes(a.change));
  const targets = arrived?.filter(matches);
  if (!targets?.length) return [{ ...base, check_id: "published", installed: false }];
  return targets.map((a, i) => ({
    ...base,
    check_id: `arrival.${i}`,
    environment: a.environment,
    change: a.change || base.change,
    installed: true,
  }));
}

const maxChecks = 60;
export function gateBatches(items: ReleaseGateItem[]): ReleaseGateItem[][] {
  const valid = items.filter((item) => item.application.trim() && item.version.trim());
  const batches: ReleaseGateItem[][] = [];
  for (let i = 0; i < valid.length; i += maxChecks) batches.push(valid.slice(i, i + maxChecks));
  return batches;
}

type Check = {
  item: ReleaseGateItem;
  status: ReleaseGateReply["check_status"] | "pending" | "incomplete";
  gate?: ReleaseGate;
  retry?: () => void;
  canConfigure?: boolean;
};
type GateBatch = {
  data?: { items: ReleaseGateReply[]; can_configure: boolean };
  status: "pending" | "error" | "success";
  refetch: () => void;
};

/** Una risposta mancante, doppia o ambigua lascia scoperta soltanto la sua
 * destinazione. Gli altri lotti conservano anche eventuali blocchi. */
export function gateIndex(batches: ReleaseGateItem[][], replies: GateBatch[]) {
  const index = new Map<string, Check>();
  batches.forEach((batch, i) => {
    const q = replies[i];
    const byID = new Map<string, ReleaseGateReply | null>();
    for (const reply of q.data?.items ?? []) {
      byID.set(reply.check_id, byID.has(reply.check_id) ? null : reply);
    }
    for (const item of batch) {
      const id = item.check_id;
      const reply = byID.get(id);
      if (q.status === "pending") {
        index.set(id, { item, status: "pending" });
      } else if (
        q.status === "error" ||
        !reply ||
        reply.version !== item.version ||
        reply.installed !== !!item.installed ||
        (item.environment && reply.environment?.toLowerCase() !== item.environment.toLowerCase())
      ) {
        index.set(id, { item, status: "unavailable", retry: q.refetch });
      } else if (
        reply.check_status === "evaluated" &&
        reply.environment &&
        reply.application?.id &&
        ["pass", "warn", "fail"].includes(reply.result) &&
        Array.isArray(reply.reasons) &&
        typeof reply.blocked === "boolean" &&
        (!reply.installed || reply.recorded || reply.accepted)
      ) {
        index.set(id, { item, status: "evaluated", gate: reply, canConfigure: q.data?.can_configure });
      } else if (reply.check_status === "no_policy") {
        index.set(id, { item, status: "no_policy" });
      } else {
        index.set(id, { item, status: "unavailable", retry: q.refetch });
      }
    }
  });
  return index;
}

export function gateCoverage(items: ReleaseGateItem[], index: Map<string, Check>) {
  const checks: Check[] = items.map((item) => index.get(item.check_id) ?? { item, status: "incomplete" });
  const gates = checks.flatMap((c) => (c.gate ? [{ ...c.gate, service: c.item.service }] : []));
  const retries = new Set(checks.flatMap((c) => (c.retry ? [c.retry] : [])));
  return {
    checks,
    gates,
    canConfigure: checks.some((c) => c.canConfigure),
    pending: checks.filter((c) => c.status === "pending").length,
    unavailable: checks.filter((c) => c.status === "unavailable" || c.status === "incomplete").length,
    noPolicy: checks.filter((c) => c.status === "no_policy").length,
    unrecorded: gates.filter((g) => g.installed && !g.recorded).length,
    blocked: gates.some((g) => g.blocked),
    warning: gates.some(
      (g) =>
        (!g.installed || g.recorded) && (g.accepted || (g.result !== "pass" && !g.blocked) || g.recorded?.overridden),
    ),
    retry: retries.size ? () => retries.forEach((refetch) => refetch()) : undefined,
  };
}

export type GateCoverage = ReturnType<typeof gateCoverage>;
