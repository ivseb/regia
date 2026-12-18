// Parti condivise della pagina delle vulnerabilità (pages/Vulnerabilities.tsx) e delle sue viste
// per CVE e di triage: gravità, scadenza, segni «usata in attacchi nel mondo» ed EPSS, durate e ambito a parole.
// Le regole stanno in vulnTriage.ts (funzioni pure, con le prove); qui solo i testi e la forma.
import { tr } from "../../i18n/core";
import { loc } from "../../i18n/format";
import { SEV_NAME, type Item } from "../../vulnApi";
import { ambito, durata, epssPercento, type Fase } from "../../vulnTriage";

export const SEV_MARK: Record<string, string> = {
  critical: "bg-danger",
  high: "bg-fg",
  medium: "bg-muted",
  low: "bg-hair",
  info: "bg-hair",
};

/** Gli stadi chiusi: niente scadenza da mostrare. */
export const CLOSED_STAGES = ["resolved", "closed", "false_positive", "not_affected"];

export function day(iso: string | null | undefined): string {
  return iso ? new Date(iso).toLocaleDateString(loc(), { day: "2-digit", month: "2-digit", year: "numeric" }) : "—";
}

export function dataOra(iso: string | null | undefined): string {
  return iso ? new Date(iso).toLocaleString(loc(), { dateStyle: "short", timeStyle: "short" }) : "—";
}

export function num(n: number | null | undefined, digits = 0): string {
  return n == null ? "—" : n.toLocaleString(loc(), { maximumFractionDigits: digits });
}

export function SevBadge({ sev }: { sev: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold">
      <span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK[sev] ?? "bg-hair"}`} />
      {SEV_NAME[sev] ?? sev}
    </span>
  );
}

/** Scadenza in parole: scaduta da N giorni (rosso), tra N giorni (arancio se vicina). */
export function Due({ it, soon }: { it: Item; soon: number }) {
  if (it.stage === "exception")
    return (
      <span className="text-muted">
        {tr("governance.vulnerabilities.eccezione_fino_al", { day: day(it.exception_until) })}
      </span>
    );
  if (CLOSED_STAGES.includes(it.stage))
    return (
      <span className="text-muted">
        {it.closed_at
          ? tr("governance.vulnerabilities.chiusa_il", { day: day(it.closed_at) })
          : tr("governance.vulnerabilities.chiusa")}
      </span>
    );
  if (it.due_at == null || it.days_left == null)
    return <span className="text-muted">{tr("governance.vulnerabilities.nessuno_sla")}</span>;
  const d = it.days_left;
  if (it.overdue) {
    return (
      <span className="font-semibold text-danger tabular">
        {tr("governance.vulnerabilities.scaduta_da_giorni", { count: -d })}
      </span>
    );
  }
  return (
    <span className={`tabular ${d <= soon ? "font-semibold text-flag" : "text-muted"}`}>
      {d === 0
        ? tr("governance.vulnerabilities.scade_oggi")
        : tr("governance.vulnerabilities.tra_giorni", { count: d })}
      <span className="block text-[11.5px] font-normal text-muted">
        {tr("governance.vulnerabilities.il", { day: day(it.due_at) })}
      </span>
    </span>
  );
}

/** L'EPSS in percentuale, già scritto («90%», «1,2%», «meno di 0,1%»); null se non c'è. */
export function testoEpss(e: number | null | undefined): string | null {
  const p = epssPercento(e);
  if (!p) return null;
  const n = p.n.toLocaleString(loc(), { maximumFractionDigits: 1 });
  return p.meno ? tr("vulnerabilities.epss.meno", { n }) : tr("vulnerabilities.epss.valore", { n });
}

/** Una durata in ore a parole: «meno di un'ora», «5 ore», «3 giorni»; «—» senza dati. */
export function testoDurata(h: number | null | undefined): string {
  const d = durata(h);
  if (d.unit === "lt1h") return tr("vulnerabilities.durata.lt1h");
  if (d.unit === "hours") return tr("vulnerabilities.durata.ore", { count: d.n });
  if (d.unit === "days") return tr("vulnerabilities.durata.giorni", { count: d.n });
  return "—";
}

/** L'ambito di una dichiarazione a parole: «tutte le applicazioni», «Sinistri, solo il pacchetto lodash»… */
export function testoAmbito(st: {
  application?: string | null;
  application_key?: string | null;
  package?: string | null;
}): string {
  const a = ambito(st);
  if (a.kind === "all") return tr("vulnerabilities.ambito.all");
  if (a.kind === "allPkg") return tr("vulnerabilities.ambito.allPkg", { pkg: a.pkg });
  if (a.kind === "appPkg") return tr("vulnerabilities.ambito.appPkg", { app: a.app, pkg: a.pkg });
  return tr("vulnerabilities.ambito.app", { app: a.app });
}

export const FASE_NAME: Record<Fase, string> = {
  get triage() {
    return tr("vulnerabilities.fase.triage");
  },
  get fix() {
    return tr("vulnerabilities.fase.fix");
  },
  get approval() {
    return tr("vulnerabilities.fase.approval");
  },
  get release() {
    return tr("vulnerabilities.fase.release");
  },
};

/** I motivi standard di «non ci riguarda» (VEX), detti a parole. */
export const JUSTIFICATION: Record<string, string> = {
  get component_not_present() {
    return tr("vulnerabilities.motivo.component_not_present");
  },
  get vulnerable_code_not_present() {
    return tr("vulnerabilities.motivo.vulnerable_code_not_present");
  },
  get vulnerable_code_not_in_execute_path() {
    return tr("vulnerabilities.motivo.vulnerable_code_not_in_execute_path");
  },
  get vulnerable_code_cannot_be_controlled_by_adversary() {
    return tr("vulnerabilities.motivo.vulnerable_code_cannot_be_controlled_by_adversary");
  },
  get inline_mitigations_already_exist() {
    return tr("vulnerabilities.motivo.inline_mitigations_already_exist");
  },
};

/** La risposta del triage: «non ci riguarda» o «ci riguarda». */
export function testoRisposta(status: string | null | undefined): string {
  return status === "not_affected"
    ? tr("vulnerabilities.risposta.not_affected")
    : tr("vulnerabilities.risposta.affected");
}

/**
 * I segni accanto a una vulnerabilità: «Usata in attacchi nel mondo» (KEV, con la sigla nel title), la
 * probabilità di attacco (EPSS) e la dichiarazione di triage che la riguarda.
 */
export function Segni({
  kev,
  epss,
  statement,
  statementStatus,
}: {
  kev: boolean;
  epss: number | null;
  statement?: string | null;
  statementStatus?: string | null;
}) {
  const e = testoEpss(epss);
  if (!kev && !e && !statement) return null;
  return (
    <span className="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[11.5px]">
      {kev && (
        <span title={tr("vulnerabilities.kev.title")} className="border border-danger px-1.5 font-semibold text-danger">
          {tr("vulnerabilities.kev.label")}
        </span>
      )}
      {e && (
        <span title={tr("vulnerabilities.epss.title")} className="tabular text-muted">
          {tr("vulnerabilities.epss.breve", { p: e })}
        </span>
      )}
      {statement && (
        <span className={statementStatus === "not_affected" ? "text-ok" : "text-fg"}>
          <span className="font-mono font-semibold">{statement}</span>
          {" · "}
          {testoRisposta(statementStatus)}
        </span>
      )}
    </span>
  );
}
