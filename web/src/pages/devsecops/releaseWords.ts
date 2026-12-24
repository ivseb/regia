// Le frasi con cui si legge un rilascio: a che punto è, che cosa fare adesso, che cosa manca.
import { tr } from "../../i18n/core";
import type { Componente, Rilascio } from "../../api/panelsApi";
import { replaced, turnOf } from "../../lib/releases";
import { releaseDestinations, type GateCoverage } from "./releaseGateChecks";
import { giorno } from "./parts";

const SOME = 3;
/** I primi nomi e quanti altri: un rilascio può avere centinaia di componenti. */
export function few(names: string[]): string {
  const rest = names.length - SOME;
  return names.slice(0, SOME).join(", ") + (rest > 0 ? ` ${tr("panels.and_others", { count: rest })}` : "");
}

export const PROOF: Record<Componente["proofs"][number]["key"], () => string> = {
  scan: () => tr("panels.rel.prova.scan"),
  tests: () => tr("panels.rel.prova.tests"),
  quality: () => tr("panels.rel.prova.quality"),
  review: () => tr("panels.rel.prova.review"),
};

export function missingText(m: Rilascio["missing"][number]): string {
  const names = few(m.names);
  switch (m.code) {
    case "expected":
      return tr("panels.rel.manca.expected", { names });
    case "hotfix":
      return tr("panels.rel.manca.hotfix", { names });
    case "provisional":
      return tr("panels.rel.manca.provisional", { names });
    case "scan":
      return tr("panels.rel.manca.scan", { names });
    case "tests":
      return tr("panels.rel.manca.tests", { names });
    case "quality":
      return tr("panels.rel.manca.quality", { names });
    case "review":
      return tr("panels.rel.manca.review", { names });
    case "approval":
      return tr("panels.rel.manca.approval");
    case "install":
      return names ? tr("panels.rel.manca.install_di", { names }) : tr("panels.rel.manca.install");
    default:
      return m.text ?? "";
  }
}

/** Quanti componenti ci sono e quanti ne sono arrivati. */
export function readyOnes(g: Rilascio): { n: number; total: number } {
  const total = g.components.length + g.expected.length;
  return { n: total - g.expected.filter((e) => !e.arrived).length, total };
}

/** Un componente può essere già installato in una produzione e atteso in un'altra. */
function installation(g: Rilascio): { fatti: string[]; mancano: string[] } {
  const fatti: string[] = [];
  const mancano: string[] = [];
  for (const c of g.components) {
    const targets = releaseDestinations(c);
    for (const target of targets) {
      const label = targets.length > 1 && target.environment ? `${c.service} (${target.environment})` : c.service;
      const replacement = c.replaced?.find((x) => x.environment === target.environment);
      (target.installed ? fatti : mancano).push(
        replacement ? tr("releases.desk.now", { service: label, version: replacement.version }) : label,
      );
    }
  }
  for (const e of g.expected) (e.installed ? fatti : mancano).push(e.name);
  if (!mancano.length) mancano.push(tr("releases.gate.otherTargets"));
  return { fatti, mancano };
}

/** Lo stato del rilascio, uno solo: è ciò che si legge per primo. */
export function statusOf(g: Rilascio): string {
  if (replaced(g))
    return tr("releases.desk.current", {
      current: g.components.filter((c) => c.installed.length > 0).length + g.expected.filter((e) => e.installed).length,
      total: g.components.length + g.expected.length,
    });
  switch (turnOf(g)) {
    case "done":
      return tr("panels.rel.stato.fatto");
    case "partial": {
      const { fatti, mancano } = installation(g);
      return tr("panels.rel.stato.parte", { fatti: few(fatti), mancano: few(mancano) });
    }
    case "prepare":
      return tr("panels.rel.stato.preparazione", readyOnes(g));
    case "approve":
      return tr("panels.rel.stato.approvare");
    default:
      return tr("panels.rel.stato.install");
  }
}

/** Ciò che chiede attenzione anche se il resto va bene: ritorni indietro di versione, vulnerabilità gravi in più. */
export function attentions(g: Rilascio): string[] {
  const out: string[] = [];
  const indietro = g.components.filter((c) => c.downgrade);
  if (indietro.length > 0)
    out.push(
      tr("panels.rel.att.indietro", {
        names: few(indietro.map((c) => `${c.service} (${c.from} → ${c.to})`)),
        count: indietro.length,
      }),
    );
  const more = g.components.filter((c) => c.before !== null && c.after !== null && c.after > c.before);
  if (more.length > 0)
    out.push(
      tr("panels.rel.att.severe", {
        names: few(more.map((c) => `${c.service} (${c.before} → ${c.after})`)),
        count: more.length,
      }),
    );
  return out;
}

export function stageText(g: Rilascio, f: Rilascio["phases"][number]): string {
  if (f.done >= 1) return f.at ? giorno(f.at) : tr("panels.rel.fase.fatto");
  if (f.key === "prepared" && f.done > 0) return tr("panels.rel.fase.ready_on", readyOnes(g));
  if (f.key === "installed") {
    const { fatti, mancano } = installation(g);
    if (f.done > 0) return tr("panels.rel.fase.in_part", { fatti: few(fatti), mancano: few(mancano) });
    if (g.planned_for) return tr("panels.rel.fase.previsto", { day: giorno(g.planned_for) });
  }
  return tr("panels.rel.fase.non_ancora");
}
export const STAGE: Record<Rilascio["phases"][number]["key"], () => string> = {
  prepared: () => tr("panels.rel.fase.prepared"),
  approved: () => tr("panels.rel.fase.approved"),
  installed: () => tr("panels.rel.fase.installed"),
};

/** Che cosa fare adesso, in una frase. */
export function nextStep(g: Rilascio): string {
  const names = few(g.missing.find((m) => m.code === (turnOf(g) === "prepare" ? "expected" : "install"))?.names ?? []);
  switch (turnOf(g)) {
    case "done":
      return tr("panels.rel.next.done", { day: giorno(g.phases.find((f) => f.key === "installed")?.at ?? g.at) });
    case "prepare":
      return names ? tr("panels.rel.next.wait", { names }) : tr("panels.rel.next.waitAny");
    case "approve":
      return g.change ? tr("panels.rel.next.approve", { change: g.change }) : tr("panels.rel.next.approveAny");
    case "partial":
      if (replaced(g)) return tr("panels.rel.next.replaced");
      return names ? tr("panels.rel.next.rest", { names }) : tr("panels.rel.next.restAny");
    default:
      return names ? tr("panels.rel.next.install", { names }) : tr("panels.rel.next.installAny");
  }
}

const isProof = (code: string): code is keyof typeof PROOF => code in PROOF;

/** Che cos'altro manca, oltre al passo da fare adesso: in breve, i nomi dei componenti stanno dentro il rilascio. */
export const alsoMissing = (g: Rilascio): string =>
  g.missing
    .filter((m) => !["expected", "approval", "install"].includes(m.code))
    .map((m) => (isProof(m.code) ? PROOF[m.code]() : missingText(m)))
    .filter(Boolean)
    .join(", ");

/** Che cosa dice no al gate: i nomi delle regole, una volta sola. */
export const stoppedBy = (gates: GateCoverage["gates"]): string =>
  few([
    ...new Set(
      gates.filter((x) => x.blocked).flatMap((x) => x.reasons.filter((r) => r.status === "fail").map((r) => r.label)),
    ),
  ]);
