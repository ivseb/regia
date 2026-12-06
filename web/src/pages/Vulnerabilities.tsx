// Vulnerabilità governate (DevSecOps, fase 2; replica/devsecops.md §3.2): cruscotto con
// anzianità, scadute e in scadenza per team e applicazione, andamento, elenco filtrabile con
// azioni in blocco (prendi in carico, assegna, chiedi un'eccezione) e registro delle eccezioni.
// Passo 2: segni «sfruttata davvero» ed EPSS, triage riusabile (dichiarazioni VEX), vista per CVE
// e orologio per fase (le parti nuove stanno in pages/vulnerabilita/). Passo 3: correzioni giudicate
// (vista «Correzioni», indicatori nel cruscotto e correzioni nel dettaglio della vulnerabilità).
// I dati vengono dai report delle pipeline: Regia non esegue scansioni.
import { Select } from "../select";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { Markdown } from "../markdown";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  SEVERITIES,
  SEV_NAME,
  STAGE_NAME,
  vulnApi,
  type Aging,
  type Dashboard,
  type Detail,
  type Exception,
  type Filters,
  type Group,
  type Item,
  type TrendPoint,
} from "../vulnApi";
import { PageHeader } from "../shell";
import { ModuleChip } from "../moduleIcon";
import { Criticality, ErrorNote, SectionTitle, ago } from "../ui";
import { useNarrow } from "./timeline";
import { Dialog } from "./work-ui";
import { ProblemActions } from "./ProblemActions";
import { tr } from "../i18n/core";
import { loc } from "../i18n/format";
import { crumbs } from "../crumbs";
import { DevsecopsTabs } from "./portafoglio-ui";
import { Due, SEV_MARK, Segni, SevBadge, day, num, testoEpss } from "./vulnerabilita/parti";
import { BarraFasi, TempoPerFase } from "./vulnerabilita/Fasi";
import { PerCVE, type CVEStage } from "./vulnerabilita/PerCVE";
import { StatementsRegistry } from "./vulnerabilita/Triage";
import { Correzioni, CorrezioniDellaVulnerabilita, type FixStage } from "./vulnerabilita/Correzioni";
import { Operazioni, PreparaCorrezione } from "./vulnerabilita/Operazioni";
import { Avviso } from "./vulnerabilita/Avviso";
import { Rimedi } from "./vulnerabilita/Rimedi";
import { Percorso } from "./vulnerabilita/Percorso";
import { accorpaStessaCVE, altroveRaggruppato } from "../vulnRimedi";
import { Campagne } from "./vulnerabilita/Campagne";
import { campaignApi } from "../vulnCampaignApi";
import { AggiornamentiDipendenze } from "./vulnerabilita/AggiornamentiDipendenze";
import type { CVEFilters } from "../vulnApi";
import { ALL_ENVS, AmbienteScelto, EtichettaTerzeParti, FiltroOrigine, useAmbiente, useOrigine } from "../ambienti";
import { PerAmbiente } from "./vulnerabilita/PerAmbiente";
import { NuovoRilievo, RilievoInfo } from "./vulnerabilita/RilievoManuale";
import { ChiPuoFarlo } from "./ChiPuoFarlo";

// ---------------------------------------------------------------------
// Numeri in alto

function Kpi({ label, value, tone, note, onClick, active, className = "", i, title }: { i?: number; label: string; value: ReactNode; tone?: string; note?: ReactNode; onClick?: () => void; active?: boolean; className?: string; title?: string }) {
  const body = (
    <>
      <span aria-hidden="true" className="absolute -left-px -right-px -top-px h-1 bg-mc" />
      <span className="label flex items-center gap-2 text-muted"><ModuleChip module="devsecops" size="sm" />{label}</span>
      <span className={`font-mono text-[30px] leading-none font-semibold tabular ${tone ?? "text-fg"}`}>{value}</span>
      {note && <span className="text-[12px] text-muted">{note}</span>}
    </>
  );
  const tile = "entra relative flex min-w-0 flex-col gap-1.5 border border-hair px-3.5 pb-3 pt-3 m-devsecops";
  const st = { background: "linear-gradient(color-mix(in srgb, var(--mc) 6%, var(--bg)), var(--bg))", animationDelay: `${(i ?? 0) * 60}ms` };
  if (!onClick) return <div className={`${tile} ${className}`} style={st} title={title}>{body}</div>;
  return (
    <button type="button" onClick={onClick} aria-pressed={active} title={title}
      style={st} className={`${tile} cursor-pointer items-start text-left text-fg ${active ? "outline outline-2 -outline-offset-2 outline-accent" : ""} ${className}`}>
      {body}
    </button>
  );
}

// ---------------------------------------------------------------------
// Anzianità e andamento

const buckets = () => [tr("governance.vulnerabilities.fino_a_7_giorni"), "8–30", "31–90", tr("governance.vulnerabilities.oltre_90")];
const BUCKET_TONE = ["bg-fg/20", "bg-fg/40", "bg-fg/65", "bg-fg"];

function AgingChart({ rows }: { rows: Aging[] }) {
  const max = Math.max(1, ...rows.map((r) => r.total));
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.vulnerabilities.anzianita_delle_vulnerabilita_da_correggere")}>
      <SectionTitle>{tr("governance.vulnerabilities.anzianita")}</SectionTitle>
      <div className="flex flex-col gap-2.5">
        {rows.map((r) => (
          <div key={r.severity} className="grid grid-cols-[84px_minmax(0,1fr)_auto] items-center gap-3">
            <SevBadge sev={r.severity} />
            <div className="flex h-4 w-full bg-hair/50" role="img"
              aria-label={`${SEV_NAME[r.severity]}: ${buckets().map((b, i) => `${r.buckets[i]} ${b}`).join(", ")}`}>
              {r.buckets.map((n, i) => (n > 0 ? <span key={i} title={`${n} · ${buckets()[i]}`} className={`h-full ${BUCKET_TONE[i]}`} style={{ width: `${(n / max) * 100}%` }} /> : null))}
            </div>
            <span className="min-w-[70px] text-right text-[12.5px] tabular">
              <span className="font-mono font-semibold">{r.total}</span>
              {r.overdue > 0 && <span className="ml-1 text-danger">{tr("governance.vulnerabilities.scadute", { count: r.overdue })}</span>}
            </span>
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11.5px] text-muted">
        <span>{tr("governance.vulnerabilities.dalla_prima_rilevazione")}</span>
        {buckets().map((b, i) => (
          <span key={b} className="inline-flex items-center gap-1.5">
            <span aria-hidden="true" className={`inline-block size-2.5 ${BUCKET_TONE[i]}`} />
            {b}
          </span>
        ))}
      </div>
    </section>
  );
}

function TrendChart({ points }: { points: TrendPoint[] }) {
  const W = 480, H = 130, L = 30, B = 20, T = 8, R = 6;
  const max = Math.max(4, ...points.map((p) => p.open));
  const x = (i: number) => L + (i * (W - L - R)) / Math.max(1, points.length - 1);
  const y = (v: number) => T + (1 - v / max) * (H - T - B);
  const line = (f: (p: TrendPoint) => number) => points.map((p, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)} ${y(f(p)).toFixed(1)}`).join(" ");
  const last = points[points.length - 1];
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.vulnerabilities.andamento_delle_ultime_dodici_settimane")}>
      <SectionTitle aside={last && <span className="text-[12px] text-muted tabular">{tr("governance.vulnerabilities.ultima_settimana_nuove_chiuse", { opened: last.opened, closed: last.closed })}</span>}>{tr("governance.vulnerabilities.andamento_12_settimane")}</SectionTitle>
      {points.length > 1 ? (
        <svg viewBox={`0 0 ${W} ${H}`} className="h-auto w-full" role="img"
          aria-label={tr("governance.vulnerabilities.aperte_da_a_scadute_da", { p: points[0].open, open: last.open, p2: points[0].overdue, overdue: last.overdue })}>
          {[0, 0.5, 1].map((f) => (
            <g key={f}>
              <line x1={L} x2={W - R} y1={y(max * f)} y2={y(max * f)} className="stroke-hair" strokeWidth="1" />
              <text x={L - 5} y={y(max * f) + 4} textAnchor="end" className="fill-muted font-mono" fontSize="10">{Math.round(max * f)}</text>
            </g>
          ))}
          <path d={line((p) => p.open)} fill="none" className="stroke-fg" strokeWidth="2" />
          <path d={line((p) => p.overdue)} fill="none" className="stroke-danger" strokeWidth="2" strokeDasharray="5 3" />
          {last && <circle cx={x(points.length - 1)} cy={y(last.open)} r="3.5" className="fill-fg" />}
          {last && <circle cx={x(points.length - 1)} cy={y(last.overdue)} r="3.5" className="fill-danger" />}
          <text x={L} y={H - 4} className="fill-muted" fontSize="10">{new Date(points[0].at).toLocaleDateString(loc(), { day: "2-digit", month: "short" })}</text>
          <text x={W - R} y={H - 4} textAnchor="end" className="fill-muted" fontSize="10">{new Date(last.at).toLocaleDateString(loc(), { day: "2-digit", month: "short" })}</text>
        </svg>
      ) : (
        <p className="m-0 text-muted">{tr("governance.vulnerabilities.l_andamento_comparira_con_i")}</p>
      )}
      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11.5px] text-muted">
        <span className="inline-flex items-center gap-1.5"><span aria-hidden="true" className="inline-block h-0.5 w-5 bg-fg" />{tr("governance.vulnerabilities.da_correggere")}</span>
        <span className="inline-flex items-center gap-1.5"><span aria-hidden="true" className="inline-block h-0.5 w-5 border-t-2 border-dashed border-danger" />{tr("governance.vulnerabilities.oltre_la_scadenza")}</span>
      </div>
    </section>
  );
}

// ---------------------------------------------------------------------
// Team e applicazioni

function Count({ n, tone }: { n: number; tone?: string }) {
  return <span className={`font-mono tabular ${n > 0 ? tone ?? "" : "text-muted"}`}>{n}</span>;
}

function GroupTable({ title, rows, kind, onPick, active, narrow, hint, intro, id }: { title: string; rows: Group[]; kind: "team" | "app"; onPick: (g: Group) => void; active?: string; narrow: boolean; hint?: string; intro?: string; id?: string }) {
  return (
    <section id={id} className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle aside={<span className="text-[12px] text-muted">{hint ?? tr("governance.vulnerabilities.tocca_una_riga_per_filtrare")}</span>}>{title}</SectionTitle>
      {intro && <p className="m-0 text-[12.5px] text-muted">{intro}</p>}
      {rows.length === 0 && <p className="m-0 text-muted">{tr("governance.vulnerabilities.nessuna_vulnerabilita_da_correggere")}</p>}
      {rows.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr className="label h-8 text-left text-muted">
                <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">{kind === "team" ? tr("governance.requirements.team") : tr("governance.requirements.applicazione")}</th>
                <th scope="col" className="border-b-2 border-rule px-2 text-right font-semibold">{tr("governance.vulnerabilities.aperte")}</th>
                <th scope="col" className="border-b-2 border-rule px-2 text-right font-semibold">{tr("governance.vulnerabilities.scadute_2")}</th>
                <th scope="col" className="border-b-2 border-rule px-2 text-right font-semibold">{tr("governance.vulnerabilities.in_scad")}</th>
                {!narrow && <th scope="col" className="border-b-2 border-rule px-2 text-right font-semibold" title={tr("governance.vulnerabilities.critiche_e_alte")}>C+A</th>}
                {!narrow && kind === "app" && <th scope="col" className="border-b-2 border-rule pl-2 text-right font-semibold">{tr("governance.vulnerabilities.ecc")}</th>}
              </tr>
            </thead>
            <tbody>
              {rows.map((g) => (
                <tr key={g.id || g.name} className={`cursor-pointer border-b border-hair hover:bg-sel ${active && active === (g.id || "none") ? "bg-sel" : ""}`} onClick={() => onPick(g)}>
                  <td className="py-2 pr-3">
                    <button type="button" className="cursor-pointer border-0 bg-transparent p-0 text-left font-medium text-fg" onClick={(e) => { e.stopPropagation(); onPick(g); }}>
                      {g.name}
                    </button>
                    {kind === "app" && <>{" "}<EtichettaTerzeParti origin={g.origin} /></>}
                    {kind === "app" && (
                      <span className="block text-[11.5px] text-muted">
                        <span className="font-mono">{g.key}</span>
                        {g.team ? ` · ${g.team}` : ""}
                        {g.criticality ? <> · <Criticality value={g.criticality} critical={g.dora} /></> : ""}
                      </span>
                    )}
                    {g.oldest_overdue_days > 0 && <span className="block text-[11.5px] text-danger">{tr("governance.vulnerabilities.la_piu_vecchia_scaduta_da", { oldest_overdue_days: g.oldest_overdue_days })}</span>}
                  </td>
                  <td className="px-2 py-2 text-right"><Count n={g.open} /></td>
                  <td className="px-2 py-2 text-right"><Count n={g.overdue} tone="font-semibold text-danger" /></td>
                  <td className="px-2 py-2 text-right"><Count n={g.soon} tone="font-semibold text-flag" /></td>
                  {!narrow && <td className="px-2 py-2 text-right"><Count n={g.critical} /></td>}
                  {!narrow && kind === "app" && <td className="py-2 pl-2 text-right"><Count n={g.exceptions} /></td>}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Dettaglio di una vulnerabilità

const EVENT_TEXT: Record<string, string> = {
  get take() { return tr("governance.vulnerabilities.presa_in_carico"); },
  get start() { return tr("governance.vulnerabilities.messa_in_correzione"); },
  get resolve() { return tr("governance.vulnerabilities.segnata_come_risolta"); },
  get reopen() { return tr("governance.vulnerabilities.riaperta"); },
  get assign() { return tr("governance.vulnerabilities.assegnata"); },
  get false_positive() { return tr("governance.vulnerabilities.segnata_come_falso_positivo"); },
  get closed_auto() { return tr("governance.vulnerabilities.chiusa_non_compare_piu_nei"); },
  get reopened_auto() { return tr("governance.vulnerabilities.riaperta_e_ricomparsa_nei_report"); },
  get escalation() { return tr("governance.vulnerabilities.avviso_di_escalation"); },
  get exception_requested() { return tr("governance.vulnerabilities.eccezione_richiesta"); },
  get exception_approved() { return tr("governance.vulnerabilities.eccezione_approvata"); },
  get exception_rejected() { return tr("governance.vulnerabilities.eccezione_non_approvata"); },
  get exception_expired() { return tr("governance.vulnerabilities.eccezione_scaduta"); },
  get exception_revoked() { return tr("governance.vulnerabilities.eccezione_revocata"); },
  get vex() { return tr("vulnerabilita.evento.vex"); },
  get vex_ended() { return tr("vulnerabilita.evento.vex_ended"); },
  get fix_attempt() { return tr("vulnerabilita.evento.fix_attempt"); },
  get fix_decision() { return tr("vulnerabilita.evento.fix_decision"); },
  get fix_withdrawn() { return tr("vulnerabilita.evento.fix_withdrawn"); },
  get campaign() { return tr("vulnerabilita.evento.campaign"); },
  get manual_created() { return tr("rilievi.evento"); },
};

function DetailPanel({ id, canAct, canSecure }: { id: string; canAct: boolean; canSecure: boolean }) {
  const [msg, setMsg] = useState("");
  const d = useQuery({ queryKey: ["vuln-item", id], queryFn: () => vulnApi.item(id) });
  const x: Detail | undefined = d.data;
  return (
    <div className="flex flex-col gap-3 border-t border-hair bg-sel/40 px-3 py-3 md:px-4">
      <ErrorNote error={d.error} />
      {!x && !d.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {x && (
        <div className="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-2">
          <div className="flex min-w-0 flex-col gap-2 text-[13px]">
            <div className="flex flex-wrap gap-x-5 gap-y-1">
              <span><span className="label mr-1.5 text-muted">{tr("governance.devsecops.servizio")}</span>{x.service ?? "—"}</span>
              <span><span className="label mr-1.5 text-muted">{tr("governance.vulnerabilities.strato")}</span>{x.layer === "image" ? tr("accordatura3.vulnerabilita.dettaglio.strato_immagine") : x.layer === "app" ? tr("accordatura3.vulnerabilita.dettaglio.strato_applicazione") : "—"}</span>
              <span><span className="label mr-1.5 text-muted">{tr("governance.vulnerabilities.prima_rilevazione")}</span>{day(x.first_seen)}</span>
              {x.sla_days != null && <span><span className="label mr-1.5 text-muted">SLA</span>{tr("governance.vulnerabilities.sla_giorni", { count: x.sla_days })}</span>}
            </div>
            {(x.kev || x.epss != null) && (
              <div className="flex flex-wrap gap-x-5 gap-y-1">
                {x.kev && <span className="font-semibold text-danger" title={tr("vulnerabilita.kev.title")}>{tr("vulnerabilita.kev.label")}</span>}
                {x.epss != null && <span title={tr("vulnerabilita.epss.title")}><span className="label mr-1.5 text-muted">{tr("vulnerabilita.epss.etichetta")}</span>{testoEpss(x.epss)}</span>}
              </div>
            )}
            {x.statement && (
              <span className="text-[12.5px]"><span className="label text-muted">{tr("vulnerabilita.dettaglio.triage")}</span>{" "}<span className="font-mono font-semibold">{x.statement}</span>{" · "}{x.statement_status === "not_affected" ? tr("vulnerabilita.risposta.not_affected") : tr("vulnerabilita.risposta.affected")}</span>
            )}
            {x.manual ? <RilievoInfo manual={x.manual} /> : <><Avviso items={[x]} /><Percorso path={x.path} /></>}
            {x.phases && <BarraFasi p={x.phases} />}
            {x.aliases.length > 0 && <span className="text-[12.5px] text-muted">{tr("governance.vulnerabilities.anche")}{" "}<span className="font-mono">{x.aliases.join(", ")}</span></span>}
            {x.application_key && (
              <Link to="/e/$key" params={{ key: x.application_key }} search={{ scheda: "produzione" }} className="self-start text-[12.5px]">{tr("governance.vulnerabilities.apri_in_produzione", { application: x.application ?? "" })}</Link>
            )}
            {x.exceptions.length > 0 && (
              <div className="flex flex-col gap-1">
                <span className="label text-muted">{tr("governance.vulnerabilities.eccezioni")}</span>
                {x.exceptions.map((e) => (
                  <div key={e.id} className="text-[12.5px]">
                    <span className="font-mono font-semibold">{e.key}</span>{" "}{tr("governance.vulnerabilities.fino_al", { p: EXC_STATUS[e.status], day: day(e.until) })}{e.risk_key && <>{" "}{tr("governance.vulnerabilities.rischio")}{" "}<Link to="/e/$key" params={{ key: e.risk_key }}>{e.risk_key}</Link></>}
                    <div className="text-muted"><Markdown text={e.reason} /></div>
                  </div>
                ))}
              </div>
            )}
            {x.fixes && <CorrezioniDellaVulnerabilita fixes={x.fixes} />}
            <PreparaCorrezione origin={x.application_origin} finding={id} />
            {x.others.length > 0 && (
              <div className="flex flex-col gap-1">
                <span className="label text-muted">{tr("governance.vulnerabilities.stessa_vulnerabilita_altrove")}</span>
                {altroveRaggruppato(x.others).map((o) => (
                  <span key={o.nome} className="text-[12.5px]">{o.nome} <span className="text-muted">· {o.packages.join(", ")}</span></span>
                ))}
              </div>
            )}
            {canAct && (
              <div className="flex flex-col gap-2 border-t border-hair pt-2" role="group" aria-label={tr("accordatura3.vulnerabilita.dettaglio.azioni")} data-testid="azioni-dettaglio">
                {msg && <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">{msg} <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>{tr("governance.vulnerabilities.chiudi")}</button></p>}
                <Azioni ids={[id]} canSecure={canSecure} stage={CHIUSE.includes(x.stage) ? "closed" : "open"} current={x.stage} onDone={setMsg} />
              </div>
            )}
            <ProblemActions kind="finding" refKey={id} actions={["work_item", "exception"]} canException={canAct} />
          </div>
          <div className="flex min-w-0 flex-col gap-1.5">
            <span className="label text-muted">{tr("governance.vulnerabilities.storia")}</span>
            {x.events.length === 0 && <span className="text-[12.5px] text-muted">{tr("governance.vulnerabilities.nessun_passaggio_e_aperta_dalla")}</span>}
            <ol className="m-0 flex list-none flex-col gap-1 p-0">
              {x.events.map((e, i) => (
                <li key={i} className="grid grid-cols-[88px_minmax(0,1fr)] gap-2 text-[12.5px]">
                  <span className="text-muted tabular">{day(e.at)}</span>
                  <div>
                    {EVENT_TEXT[e.kind] ?? e.kind}
                    {e.actor && <span className="text-muted"> · {e.actor}</span>}
                    {e.note && <div className="text-muted"><Markdown text={e.note} /></div>}
                  </div>
                </li>
              ))}
            </ol>
          </div>
        </div>
      )}
    </div>
  );
}

/** Gli stadi di una vulnerabilità chiusa: per loro l'unica azione è riaprirla (gli stessi dell'elenco «Chiuse e risolte»). */
const CHIUSE: string[] = ["resolved", "closed", "false_positive", "not_affected"];

const EXC_STATUS: Record<string, string> = { get pending() { return tr("governance.vulnerabilities.in_approvazione"); }, get approved() { return tr("governance.vulnerabilities.in_vigore"); }, get rejected() { return tr("governance.vulnerabilities.non_approvata"); }, get expired() { return tr("governance.vulnerabilities.scaduta"); }, get revoked() { return tr("governance.vulnerabilities.revocata"); } };

// ---------------------------------------------------------------------
// Elenco

/**
 * «C'è una PR che la chiude»: un aggiornamento delle dipendenze aperto sullo stesso servizio tocca
 * il pacchetto della vulnerabilità. Si mostra il primo (con la versione verso cui porta, se nota),
 * gli altri come numero; il segno sta sotto il pacchetto e non allarga la riga sul telefono.
 */
function PrAperta({ updates }: { updates?: Item["updates"] }) {
  if (!updates || updates.length === 0) return null;
  const u = updates[0];
  const testo = u.to ? tr("vulnerabilita.schede.pr_aperta_verso", { to: u.to }) : tr("vulnerabilita.schede.pr_aperta");
  const title = tr("vulnerabilita.schede.pr_title", { title: u.title });
  return (
    <span className="mt-1 flex min-w-0 flex-wrap items-center gap-x-2 text-[11.5px]" data-testid="pr-aperta">
      {u.url ? (
        <a href={u.url} target="_blank" rel="noopener noreferrer" title={title} className="min-w-0 break-words border border-ok px-1.5 font-semibold text-ok no-underline">{testo}</a>
      ) : (
        <span title={title} className="min-w-0 break-words border border-ok px-1.5 font-semibold text-ok">{testo}</span>
      )}
      {updates.length > 1 && <span className="text-muted tabular">{tr("vulnerabilita.schede.pr_altre", { count: updates.length - 1 })}</span>}
    </span>
  );
}

/** Dove gira: gli ambienti con la versione del servizio che contiene la vulnerabilità. */
function DoveGira({ where }: { where?: Item["where"] }) {
  if (!where) return null;
  if (where.length === 0) return <span className="block text-muted" data-testid="dove-gira">{tr("ambienti.vuln.riga.non_gira")}</span>;
  return (
    <span className="block" data-testid="dove-gira">
      {tr("governance.vulnerabilities.gira_in")}{" "}
      {where.map((w, i) => (
        <span key={w.environment}>
          {i > 0 && " · "}
          <span className={w.production ? "font-semibold" : ""}>{w.environment}</span> <span className="font-mono tabular">{w.version}</span>
        </span>
      ))}
    </span>
  );
}

/**
 * Con un ambiente scelto l'elenco comprende le vulnerabilità già chiuse secondo la produzione
 * (risolte, o chiuse da sole perché la versione in produzione non le ha più) che girano ancora
 * lì: una nota discreta lo dice.
 */
function NotaAmbiente({ it, env }: { it: Item; env: string }) {
  if (!env || env === ALL_ENVS) return null;
  const qui = it.where?.find((w) => w.environment.toLowerCase() === env.toLowerCase());
  if (!qui || qui.production) return null;
  const auto = it.stage === "closed" && it.closed_reason === "auto";
  if (!auto && it.stage !== "resolved") return null;
  return (
    <span className="block text-[11.5px] text-muted" data-testid="corretta-in-produzione">
      {auto ? tr("ambienti.vuln.riga.corretta_in_prod") : tr("ambienti.vuln.riga.risolta_qui_gira")}
    </span>
  );
}

function Row({ it, altri, soon, selected, onSelect, canAct, canSecure, narrow, open, onOpen, env }: { it: Item; altri: Item[]; soon: number; selected: boolean; onSelect: () => void; canAct: boolean; canSecure: boolean; narrow: boolean; open: boolean; onOpen: () => void; env: string }) {
  return (
    <li className={`border-b border-hair ${selected ? "bg-sel" : ""}`}>
      <div className="grid grid-cols-[22px_minmax(0,1fr)] items-start gap-x-2 gap-y-1 px-1 py-2.5 md:grid-cols-[22px_minmax(0,1.2fr)_minmax(0,1.3fr)_minmax(0,1fr)_150px] md:gap-x-4">
        {canAct ? (
          <input type="checkbox" aria-label={tr("governance.vulnerabilities.seleziona", { cve: it.cve })} className="mt-1 size-4" checked={selected} onChange={onSelect} />
        ) : (
          <span />
        )}
        <div className="min-w-0">
          <button type="button" aria-expanded={open} onClick={onOpen} className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg">
            <span className="font-mono text-[13px] font-semibold text-accent">{it.cve}</span>
            <SevBadge sev={it.severity} />
          </button>
          <span className="block min-w-0 text-[12.5px]">
            <span className="font-medium">{it.package ?? "—"}</span> <span className="font-mono tabular text-muted">{it.version}</span>
            {it.fixed_in ? <span className="block text-ok">{tr("governance.vulnerabilities.correggi_con")}{" "}<span className="font-mono">{it.fixed_in}</span></span> : <span className="block text-muted">{tr("governance.devsecops.nessuna_correzione_disponibile")}</span>}
          </span>
          {altri.length > 0 && (
            <span className="mt-0.5 block min-w-0 break-words text-[12.5px] text-muted" data-testid="stessa-cve-altri-pacchetti">
              {tr("rimedi.stessa_cve", { count: altri.length })}{" "}
              <span className="font-medium text-fg">{altri.map((a) => a.package ?? "—").join(", ")}</span>
            </span>
          )}
          <Segni kev={it.kev} epss={it.epss} statement={it.statement} statementStatus={it.statement_status} />
          <PrAperta updates={it.updates} />
        </div>
        <div className={`min-w-0 text-[12.5px] ${narrow ? "col-start-2" : ""}`}>
          {it.application_key ? (
            <>
              <Link to="/e/$key" params={{ key: it.application_key }} search={{ scheda: "produzione" }} className="font-medium no-underline">{it.application}</Link>{" "}
              <EtichettaTerzeParti origin={it.application_origin} />
              <span className="block text-muted">
                {tr("governance.vulnerabilities.servizio", { servizio: it.service ?? "—" })}
                {it.criticality && <> · <Criticality value={it.criticality} critical={it.dora} /></>}
              </span>
            </>
          ) : (
            <span className="text-muted">{it.service ?? "—"}{" "}{tr("governance.vulnerabilities.senza_applicazione")}</span>
          )}
          <DoveGira where={it.where} />
          <NotaAmbiente it={it} env={env} />
        </div>
        <div className={`min-w-0 text-[12.5px] ${narrow ? "col-start-2" : ""}`}>
          <span className="font-medium">{STAGE_NAME[it.stage] ?? it.stage}</span>
          <span className="block text-muted">
            {it.team ?? tr("governance.vulnerabilities.senza_team")}{it.team_manual ? tr("governance.vulnerabilities.a_mano") : ""}
            {it.assignee ? ` · ${it.assignee}` : ""}
          </span>
          {it.exception && it.stage !== "exception" && <span className="block text-flag">{tr("governance.vulnerabilities.eccezione_in_approvazione", { exception: it.exception })}</span>}
        </div>
        <div className={`text-[12.5px] md:text-right ${narrow ? "col-start-2" : ""}`}><Due it={it} soon={soon} /></div>
      </div>
      {open && <DetailPanel id={it.id} canAct={canAct} canSecure={canSecure} />}
    </li>
  );
}

type StageTab = "open" | "exception" | "closed";
const STAGE_TABS: { key: StageTab; label: string }[] = [
  { key: "open", get label() { return tr("governance.vulnerabilities.da_correggere_2"); } },
  { key: "exception", get label() { return tr("governance.vulnerabilities.in_eccezione"); } },
  { key: "closed", get label() { return tr("governance.vulnerabilities.chiuse_e_risolte"); } },
];

// ---------------------------------------------------------------------
// Azioni in blocco

type Panel = null | "assign" | "exception" | "false_positive" | "resolve" | "reopen";
type BulkDone = { changed: number; skipped: number; notes: string[]; reserved?: number };

/** I pulsanti delle azioni e le finestre che aprono: servono alla barra di selezione e al dettaglio di una vulnerabilità. */
/** `current` è lo stadio della singola vulnerabilità aperta nel dettaglio: toglie i passi già fatti. */
function Azioni({ ids, canSecure, stage, current, onDone, lead, trail }: { ids: string[]; canSecure: boolean; stage: StageTab; current?: string; onDone: (msg: string) => void; lead?: ReactNode; trail?: ReactNode }) {
  const qc = useQueryClient();
  const [panel, setPanel] = useState<Panel>(null);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-item"] });
  };
  const done = (r: BulkDone) => {
    refresh();
    const notes = [...r.notes, ...(r.reserved ? [tr("governance.vulnerabilities.riservate", { count: r.reserved })] : [])];
    onDone(tr("governance.vulnerabilities.n_cambiate", { count: r.changed, extra: r.skipped ? tr("governance.vulnerabilities.no", { skipped: r.skipped, notes: notes.join(" ") }) : "" }));
  };
  const act = useMutation({ mutationFn: (action: string) => vulnApi.bulk({ ids, action }), onSuccess: done });
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        {lead}
        {stage === "closed" ? (
          <button type="button" className="btn btn-primary py-1.5" onClick={() => setPanel("reopen")}>{tr("governance.vulnerabilities.riapri")}</button>
        ) : (
          <>
            {current !== "taken" && current !== "in_progress" && (
              <button type="button" className="btn btn-primary py-1.5" disabled={act.isPending} onClick={() => act.mutate("take")}>{tr("governance.vulnerabilities.prendi_in_carico")}</button>
            )}
            {current !== "in_progress" && (
              <button type="button" className={`btn py-1.5 ${current === "taken" ? "btn-primary" : ""}`} disabled={act.isPending} onClick={() => act.mutate("start")}>{tr("governance.vulnerabilities.in_correzione")}</button>
            )}
            <button type="button" className="btn py-1.5" onClick={() => setPanel("assign")}>{tr("governance.vulnerabilities.assegna")}</button>
            {/* Nel dettaglio l'eccezione si chiede da «Lavoro e azioni collegate», col motivo già avviato: qui resta solo per più vulnerabilità insieme. */}
            {current === undefined && <button type="button" className="btn py-1.5" onClick={() => setPanel("exception")}>{tr("governance.vulnerabilities.chiedi_eccezione")}</button>}
            <button type="button" className="btn py-1.5" onClick={() => setPanel("resolve")}>{tr("governance.vulnerabilities.risolta")}</button>
            <button type="button" className="btn py-1.5" onClick={() => setPanel("false_positive")}>{tr("governance.vulnerabilities.falso_positivo")}</button>
          </>
        )}
        {trail}
      </div>
      <ErrorNote error={act.error} />
      {panel === "assign" && <AssignDialog ids={ids} onClose={() => setPanel(null)} onDone={(r) => { setPanel(null); done(r); }} />}
      {panel === "exception" && <ExceptionDialog ids={ids} onClose={() => setPanel(null)} onDone={(msg) => { setPanel(null); refresh(); onDone(msg); }} />}
      {(panel === "false_positive" || panel === "resolve" || panel === "reopen") && (
        <NoteDialog ids={ids} action={panel} canSecure={canSecure} onClose={() => setPanel(null)} onDone={(r) => { setPanel(null); done(r); }} />
      )}
    </>
  );
}

function BulkBar({ ids, canAct, canSecure, stage, onDone, onClear }: { ids: string[]; canAct: boolean; canSecure: boolean; stage: StageTab; onDone: (msg: string) => void; onClear: () => void }) {
  if (ids.length === 0 || !canAct) return null;
  return (
    <div className="sticky bottom-0 z-20 flex flex-col gap-2 border-t-2 border-rule bg-bg px-3 py-3 md:px-4" role="region" aria-label={tr("governance.vulnerabilities.azioni_sulle_vulnerabilita_selezionate")}>
      <Azioni ids={ids} canSecure={canSecure} stage={stage} onDone={onDone}
        lead={<span className="mr-1 text-[13px] font-semibold tabular">{tr("governance.vulnerabilities.n_selezionate", { count: ids.length })}</span>}
        trail={<button type="button" className="ml-auto text-[12.5px] text-muted underline hover:text-fg" onClick={onClear}>{tr("governance.vulnerabilities.deseleziona")}</button>} />
    </div>
  );
}

function AssignDialog({ ids, onClose, onDone }: { ids: string[]; onClose: () => void; onDone: (r: { changed: number; skipped: number; notes: string[] }) => void }) {
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config });
  const [team, setTeam] = useState("");
  const [who, setWho] = useState("");
  const m = useMutation({ mutationFn: () => vulnApi.bulk({ ids, action: "assign", team, assignee: who }), onSuccess: onDone });
  return (
    <Dialog title={tr("governance.vulnerabilities.assegna_n", { count: ids.length })} onClose={onClose}>
      <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); m.mutate(); }}>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.requirements.team")}</span>
          <Select className="field" value={team} onChange={(e) => setTeam(e.target.value)}>
            <option value="">{tr("governance.vulnerabilities.non_cambiare")}</option>
            <option value="auto">{tr("governance.vulnerabilities.quello_proprietario_dell_applicazione_automatico")}</option>
            {cfg.data?.teams.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.vulnerabilities.persona")}</span>
          <Select className="field" value={who} onChange={(e) => setWho(e.target.value)}>
            <option value="">{tr("governance.vulnerabilities.non_cambiare")}</option>
            {cfg.data?.members.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
          </Select>
          <span className="text-[12px] text-muted">{tr("governance.vulnerabilities.una_vulnerabilita_aperta_a_cui")}</span>
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2"><button className="btn btn-primary" disabled={m.isPending || (!team && !who)}>{tr("governance.vulnerabilities.assegna_3")}</button><button type="button" className="btn" onClick={onClose}>{tr("governance.compliance.annulla")}</button></div>
      </form>
    </Dialog>
  );
}

function NoteDialog({ ids, action, canSecure, onClose, onDone }: { ids: string[]; action: "false_positive" | "resolve" | "reopen"; canSecure: boolean; onClose: () => void; onDone: (r: BulkDone) => void }) {
  const [note, setNote] = useState("");
  const fp = action === "false_positive";
  const reopen = action === "reopen";
  const required = fp || reopen;
  const m = useMutation({ mutationFn: () => vulnApi.bulk({ ids, action, note }), onSuccess: onDone });
  return (
    <Dialog title={reopen ? tr("governance.vulnerabilities.riapri_titolo") : fp ? tr("governance.vulnerabilities.falso_positivo_2") : tr("governance.vulnerabilities.segna_come_risolta")} onClose={onClose}>
      <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); m.mutate(); }}>
        <label className="flex flex-col gap-1">
          <span className="label">{reopen ? tr("governance.vulnerabilities.perche_la_riapri") : fp ? tr("governance.vulnerabilities.perche_e_un_falso_positivo") : tr("governance.requirements.cosa_e_stato_fatto_facoltativo")}</span>
          <textarea className="field min-h-20" required={required} value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        {action === "resolve" && <p className="m-0 text-[12.5px] text-muted">{tr("governance.vulnerabilities.resta_risolta_finche_compare_nei")}</p>}
        {!reopen && !canSecure && <p className="m-0 text-[12.5px] text-muted">{fp ? tr("governance.vulnerabilities.fp_riservato") : tr("governance.vulnerabilities.critiche_riservate")}</p>}
        {reopen && <p className="m-0 text-[12.5px] text-muted">{tr("governance.vulnerabilities.riapri_aiuto")}</p>}
        <ErrorNote error={m.error} />
        <div className="flex gap-2"><button className="btn btn-primary" disabled={m.isPending || (required && !note.trim())}>{reopen ? tr("governance.vulnerabilities.riapri_conferma") : tr("governance.vulnerabilities.conferma")}</button><button type="button" className="btn" onClick={onClose}>{tr("governance.compliance.annulla")}</button></div>
      </form>
    </Dialog>
  );
}

function plusDays(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return d.toISOString().slice(0, 10);
}

function ExceptionDialog({ ids, onClose, onDone }: { ids: string[]; onClose: () => void; onDone: (msg: string) => void }) {
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config });
  const risks = useQuery({ queryKey: ["vuln-risks"], queryFn: () => vulnApi.risks() });
  const maxDays = cfg.data?.policy.max_exception_days ?? 180;
  const [reason, setReason] = useState("");
  const [comp, setComp] = useState("");
  const [until, setUntil] = useState(plusDays(30));
  const [risk, setRisk] = useState("");
  const m = useMutation({
    mutationFn: () => vulnApi.requestException({ ids, reason, until, compensating: comp, risk }),
    onSuccess: (r) => onDone(tr("governance.vulnerabilities.eccezioni_richieste_ora_attendono", { count: r.items.length, keys: r.items.map((e) => e.key).join(", ") })),
  });
  return (
    <Dialog title={tr("governance.vulnerabilities.chiedi_un_eccezione")} onClose={onClose} wide>
      <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); m.mutate(); }}>
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.vulnerabilities.l_eccezione_accetta_il_rischio", { count: ids.length })}
        </p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.requirements.motivazione")}</span>
          <textarea className="field min-h-24" required value={reason} onChange={(e) => setReason(e.target.value)} placeholder={tr("governance.vulnerabilities.perche_non_si_corregge_ora")} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.vulnerabilities.misure_compensative_facoltative")}</span>
          <textarea className="field min-h-16" value={comp} onChange={(e) => setComp(e.target.value)} placeholder={tr("governance.vulnerabilities.per_esempio_componente_non_raggiungibile")} />
        </label>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.compliance.valida_fino_al")}</span>
            <input className="field" type="date" required min={plusDays(1)} max={plusDays(maxDays)} value={until} onChange={(e) => setUntil(e.target.value)} />
            <span className="text-[12px] text-muted">{tr("governance.vulnerabilities.al_massimo_giorni", { maxDays })}</span>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.vulnerabilities.rischio_del_registro_facoltativo")}</span>
            <Select className="field" value={risk} onChange={(e) => setRisk(e.target.value)}>
              <option value="">{tr("governance.devsecops.nessuno")}</option>
              {risks.data?.items.map((r) => <option key={r.id} value={r.key}>{r.key} · {r.name}</option>)}
            </Select>
          </label>
        </div>
        <ErrorNote error={m.error} />
        <div className="flex gap-2"><button className="btn btn-primary" disabled={m.isPending || !reason.trim()}>{tr("governance.requirements.chiedi_l_approvazione")}</button><button type="button" className="btn" onClick={onClose}>{tr("governance.compliance.annulla")}</button></div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Registro delle eccezioni

function ExceptionsRegistry({ canAct }: { canAct: boolean }) {
  const qc = useQueryClient();
  const [status, setStatus] = useState("");
  const q = useQuery({ queryKey: ["vuln", "exceptions", status], queryFn: () => vulnApi.exceptions(status) });
  const [link, setLink] = useState<Exception | null>(null);
  const revoke = useMutation({
    mutationFn: (e: Exception) => vulnApi.revoke(e.id, ""),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["vuln"] }),
  });
  const items = q.data?.items ?? [];
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.vulnerabilities.eccezioni")}>
      <SectionTitle aside={
        <Select aria-label={tr("governance.vulnerabilities.stato_delle_eccezioni")} className="field w-auto py-1 text-[12.5px]" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="">{tr("governance.risks.tutte")}</option>
          {Object.entries(EXC_STATUS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </Select>
      }>{tr("governance.vulnerabilities.eccezioni_sulle_vulnerabilita")}</SectionTitle>
      <ErrorNote error={q.error || revoke.error} />
      {q.data && items.length === 0 && <p className="m-0 text-muted">{tr("governance.vulnerabilities.nessuna_eccezione_si_chiedono_dall")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((e) => (
          <li key={e.id} className="grid grid-cols-1 gap-x-4 gap-y-1 border-b border-hair py-3 md:grid-cols-[90px_minmax(0,1.2fr)_minmax(0,1.5fr)_170px]">
            <span className="font-mono text-[13px] font-semibold">{e.key}</span>
            <span className="min-w-0 text-[12.5px]">
              <Link to="/e/$key" params={{ key: e.application_key }} search={{ scheda: "approvazioni" }} className="font-medium">{e.application}</Link>
              <span className="block text-muted">{tr("governance.vulnerabilities.n_vulnerabilita", { count: e.findings })}{" "}{tr("governance.vulnerabilities.la_piu_grave", { p: SEV_NAME[e.worst] ?? e.worst })}</span>
              <span className="block text-muted">{tr("governance.vulnerabilities.chiesta_da")}{" "}{e.requested_by ?? "—"} · {ago(e.requested_at)}</span>
            </span>
            <div className="min-w-0 text-[12.5px]">
              <Markdown text={e.reason} />
              {e.compensating && <div className="text-muted"><Markdown text={tr("governance.vulnerabilities.misure", { compensating: e.compensating })} /></div>}
              <span className="block">
                {e.risk_key ? <>{tr("governance.vulnerabilities.rischio_2")}{" "}<Link to="/e/$key" params={{ key: e.risk_key }}>{e.risk_key}</Link> <span className="text-muted">{e.risk_title}</span></> : <span className="text-muted">{tr("governance.vulnerabilities.nessun_rischio_collegato")}</span>}
                {canAct && ["pending", "approved"].includes(e.status) && (
                  <>{" "}<button type="button" className="ml-2 text-[12px] text-accent underline" onClick={() => setLink(e)}>{e.risk_key ? tr("governance.vulnerabilities.cambia") : tr("governance.vulnerabilities.collega")}</button></>
                )}
              </span>
            </div>
            <span className="text-[12.5px] md:text-right">
              <span className={`font-semibold ${e.status === "approved" ? "text-ok" : e.status === "pending" ? "text-flag" : "text-muted"}`}>{EXC_STATUS[e.status]}</span>
              <span className="block text-muted tabular">{tr("governance.vulnerabilities.fino_al_2", { day: day(e.until) })}{e.status === "approved" && e.days_left >= 0 ? tr("governance.vulnerabilities.giorni", { count: e.days_left }) : ""}</span>
              {e.status === "pending" && e.waiting.length > 0 && <span className="block text-muted">{tr("governance.vulnerabilities.attende")}{" "}{e.waiting.join(", ")}</span>}
              {canAct && ["pending", "approved"].includes(e.status) && (
                <button type="button" className="text-[12px] text-muted underline hover:text-danger" disabled={revoke.isPending} onClick={() => confirm(tr("governance.vulnerabilities.revocare_l_eccezione_le_vulnerabilita", { key: e.key })) && revoke.mutate(e)}>{tr("governance.vulnerabilities.revoca")}</button>
              )}
            </span>
          </li>
        ))}
      </ul>
      {link && <RiskLinkDialog e={link} onClose={() => setLink(null)} />}
    </section>
  );
}

function RiskLinkDialog({ e, onClose }: { e: Exception; onClose: () => void }) {
  const qc = useQueryClient();
  const risks = useQuery({ queryKey: ["vuln-risks"], queryFn: () => vulnApi.risks() });
  const [risk, setRisk] = useState(e.risk_key ?? "");
  const m = useMutation({ mutationFn: () => vulnApi.setRisk(e.id, risk), onSuccess: () => { qc.invalidateQueries({ queryKey: ["vuln"] }); onClose(); } });
  return (
    <Dialog title={tr("governance.vulnerabilities.rischio_collegato_a", { key: e.key })} onClose={onClose}>
      <form className="flex flex-col gap-3" onSubmit={(ev) => { ev.preventDefault(); m.mutate(); }}>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.vulnerabilities.rischio_del_registro")}</span>
          <Select className="field" value={risk} onChange={(ev) => setRisk(ev.target.value)}>
            <option value="">{tr("governance.devsecops.nessuno")}</option>
            {risks.data?.items.map((r) => <option key={r.id} value={r.key}>{r.key} · {r.name}</option>)}
          </Select>
          <span className="text-[12px] text-muted">{tr("governance.vulnerabilities.il_collegamento_unisce_il_rischio")}</span>
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2"><button className="btn btn-primary" disabled={m.isPending}>{tr("governance.compliancesections.salva")}</button><button type="button" className="btn" onClick={onClose}>{tr("governance.compliance.annulla")}</button></div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// La pagina

const PAGE = 50;
const CHIAVE_CRUSCOTTO = "regia.vulnerabilita.cruscotto";

type Vista = "vulnerabilita" | "cve" | "ambienti" | "correzioni" | "eccezioni" | "operazioni" | "campagne" | "aggiornamenti";
/** Le viste i cui numeri seguono l'ambiente scelto in «Stai guardando». */
const VISTE_PER_AMBIENTE: Vista[] = ["vulnerabilita", "ambienti"];
/** Indirizzo della pagina: q (filtro iniziale), vista, la CVE, la correzione, l'operazione e la campagna aperte. */
type PageSearch = { q?: string; vista?: "cve" | "ambienti" | "correzioni" | "eccezioni" | "operazioni" | "campagne" | "aggiornamenti"; cve?: string; fx?: string; op?: string; cmp?: string };

/**
 * Le schede: cinque fisse, più «Campagne» solo se ce n'è almeno una. Le viste dell'indirizzo restano
 * tutte valide (link vecchi e altre pagine): «aggiornamenti» è la seconda sezione di «Correzioni in
 * corso», «eccezioni» è la scheda «Decisioni», «operazioni» si apre da un collegamento e non ha scheda.
 */
type Scheda = Exclude<Vista, "aggiornamenti" | "operazioni">;
const schedaDi = (v: Vista): Scheda | null => (v === "aggiornamenti" ? "correzioni" : v === "operazioni" ? null : v);
const SCHEDE: { key: Scheda; label: string }[] = [
  { key: "vulnerabilita", get label() { return tr("vulnerabilita.schede.vulnerabilita"); } },
  { key: "cve", get label() { return tr("vulnerabilita.schede.cve"); } },
  { key: "ambienti", get label() { return tr("vulnerabilita.schede.ambienti"); } },
  { key: "correzioni", get label() { return tr("vulnerabilita.schede.correzioni"); } },
  { key: "eccezioni", get label() { return tr("vulnerabilita.schede.decisioni"); } },
  { key: "campagne", get label() { return tr("vulnerabilita.schede.campagne"); } },
];
/** Le due sezioni di «Correzioni in corso»: ognuna è una vista dell'indirizzo. */
const SEZIONI_CORREZIONI: { key: "correzioni" | "aggiornamenti"; label: string }[] = [
  { key: "correzioni", get label() { return tr("vulnerabilita.schede.sez_correzioni"); } },
  { key: "aggiornamenti", get label() { return tr("vulnerabilita.schede.sez_aggiornamenti"); } },
];

export function VulnerabilitiesPage() {
  const narrow = useNarrow();
  const search = useSearch({ strict: false }) as PageSearch;
  const navigate = useNavigate();
  const view: Vista = search.vista ?? "vulnerabilita";
  const openCve = search.cve ?? "";
  const openFx = search.fx ?? "";
  const openCmp = search.cmp ?? "";
  // La vista, la CVE e la correzione aperte stanno nell'indirizzo: si condividono e tornano con «indietro».
  const go = (v: Vista, open = "") =>
    navigate({ to: "/devsecops/vulnerabilita", search: { q: search.q, vista: v === "vulnerabilita" ? undefined : v, cve: v === "cve" && open ? open : undefined, fx: v === "correzioni" && open ? open : undefined, op: v === "operazioni" && open ? open : undefined, cmp: v === "campagne" && open ? open : undefined } });
  const setView = (v: Vista) => { if (v !== view) go(v, v === "cve" ? openCve : v === "correzioni" ? openFx : v === "operazioni" ? (search.op ?? "") : v === "campagne" ? openCmp : ""); };
  const [fixStage, setFixStage] = useState<FixStage>("open");
  const toFixes = (s: FixStage) => { setFixStage(s); setView("correzioni"); };
  // L'ambiente guardato: ricordato per la sessione, «*» (tutti) in partenza; «Azzera i filtri» non lo tocca.
  const { env, setEnv, envs } = useAmbiente();
  const envProd = envs.find((e) => e.name.toLowerCase() === env.toLowerCase())?.production ?? false;
  // Si guardano in partenza le applicazioni sviluppate da noi; il software di terze parti (migliaia di
  // voci) le sommergerebbe. Aperta su un'applicazione precisa (q nell'indirizzo): tutte.
  const { origine, setOrigine, predefinito: origineBase } = useOrigine({ chiave: "regia.vulnerabilita.origine", predefinito: "internal", soloPagina: !!search.q });
  const [team, setTeam] = useState("");
  const [app, setApp] = useState("");
  const [sevs, setSevs] = useState<string[]>([]);
  const initialQ = search.q ?? "";
  const [text, setText] = useState(initialQ);
  const [typed, setTyped] = useState(initialQ);
  const [mine, setMine] = useState(false);
  const [kev, setKev] = useState(false);
  const [cveStage, setCveStage] = useState<CVEStage>("");
  const [cveDue, setCveDue] = useState<"" | "overdue">("");
  const [cveSort, setCveSort] = useState<CVEFilters["sort"]>("");
  const [stage, setStage] = useState<StageTab>("open");
  const [due, setDue] = useState("");
  const [sort, setSort] = useState("");
  const [limit, setLimit] = useState(PAGE);
  const [sel, setSel] = useState<string[]>([]);
  // Le «da correggere» si leggono per vulnerabilità o raggruppate per rimedio (l'intervento che le chiude).
  const [raggruppa, setRaggruppa] = useState<"vulnerabilita" | "rimedio">("vulnerabilita");
  const [openId, setOpenId] = useState<string | null>(null);
  const [msg, setMsg] = useState("");
  const [showFilters, setShowFilters] = useState(false);
  // Il cruscotto (indicatori secondari e grafici) è chiuso in partenza; la scelta resta nel browser.
  const [dashOpen, setDashOpen] = useState(() => {
    try { return localStorage.getItem(CHIAVE_CRUSCOTTO) === "1"; } catch { return false; }
  });
  const toggleDash = () => setDashOpen((v) => {
    try { localStorage.setItem(CHIAVE_CRUSCOTTO, v ? "0" : "1"); } catch { /* memoria del browser non disponibile */ }
    return !v;
  });
  useEffect(() => {
    const t = setTimeout(() => setText(typed), 300);
    return () => clearTimeout(t);
  }, [typed]);
  const base: Filters = { team, application: app, severity: sevs.join(","), q: text, mine, origin: origine };
  // Il cruscotto e l'elenco seguono l'ambiente scelto; le altre viste restano sulla produzione.
  const dashF: Filters = { ...base, env };
  const dash = useQuery({ queryKey: ["vuln", "dashboard", dashF], queryFn: () => vulnApi.dashboard(dashF), placeholderData: keepPreviousData });
  const listF: Filters = { ...dashF, kev, stage: stage === "closed" ? "closed" : stage, due: stage === "open" ? due : "", sort, limit };
  const list = useQuery({ queryKey: ["vuln", "items", listF], queryFn: () => vulnApi.items(listF), placeholderData: keepPreviousData });
  const d: Dashboard | undefined = dash.data;
  const soon = d?.kpis.soon_days ?? 7;
  useEffect(() => setLimit(PAGE), [team, app, sevs, text, mine, kev, origine, stage, due, sort, env]);
  useEffect(() => setSel([]), [team, app, sevs, text, mine, kev, origine, stage, due, sort, env]);
  const items = list.data?.items ?? [];
  const perRimedio = raggruppa === "rimedio" && stage === "open";
  // Una riga può valere più vulnerabilità (la stessa CVE su più pacchetti): si seleziona tutto il gruppo.
  const righe = useMemo(() => accorpaStessaCVE(items), [items]);
  const toggleGruppo = (ids: string[]) => setSel((s) => (ids.every((i) => s.includes(i)) ? s.filter((x) => !ids.includes(x)) : [...new Set([...s, ...ids])]));
  const allSel = items.length > 0 && items.every((i) => sel.includes(i.id));
  const filtered = !!(team || app || sevs.length || text || mine || kev || origine !== origineBase);
  const pickGroup = (kind: "team" | "app", g: Group) => {
    if (kind === "team") setTeam((t) => (t === (g.id || "none") ? "" : g.id || "none"));
    else setApp((a) => (a === g.id ? "" : g.id));
    if (view === "eccezioni") setView("vulnerabilita");
  };
  const toList = (s: StageTab, dd: string) => { setView("vulnerabilita"); setStage(s); setDue(dd); };
  // Dalla vista «Per ambiente»: l'elenco di un ambiente, o di un team in un ambiente (id vuoto: senza team).
  const toEnvList = (e: string) => { setEnv(e); toList("open", ""); };
  const toCell = (teamId: string, e: string) => { setTeam(teamId || "none"); toEnvList(e); };
  const k = d?.kpis;
  const verso = (id: string) => setTimeout(() => document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" }), 150);
  const toDebts = () => { setView("correzioni"); verso("override-da-togliere"); };
  const toUntriaged = () => { setCveStage("untriaged"); setView("cve"); };
  const toOwnerless = () => { if (!dashOpen) toggleDash(); verso("senza-padrone"); };
  const richiami = [
    { key: "senza-triage", n: k?.untriaged ?? 0, label: (n: number) => tr("accordatura3.vulnerabilita.cruscotto.senza_triage", { count: n }), onClick: toUntriaged },
    { key: "da-firmare", n: d?.fixes?.pending ?? 0, label: (n: number) => tr("accordatura3.vulnerabilita.cruscotto.da_firmare", { count: n }), onClick: () => toFixes("pending") },
    { key: "override", n: d?.fixes?.override_debts ?? 0, label: (n: number) => tr("accordatura3.vulnerabilita.cruscotto.override", { count: n }), onClick: toDebts },
  ].filter((r) => r.n > 0).map((r) => ({ key: r.key, label: r.label(r.n), onClick: r.onClick }));
  const sevName = useMemo(() => SEVERITIES.map((s) => ({ key: s, label: SEV_NAME[s] })), []);
  // «Campagne» compare solo se ne esiste almeno una (aperta o chiusa), o se la si sta già guardando.
  const campagne = useQuery({ queryKey: ["vuln-campaigns", "list", "all"], queryFn: () => campaignApi.campaigns("all") });
  const conCampagne = (campagne.data?.items.length ?? 0) > 0 || view === "campagne";
  const scheda = schedaDi(view);
  const schede = SCHEDE.filter((s) => s.key !== "campagne" || conCampagne);
  return (
    <>
      <PageHeader path={crumbs("devsecops", "vulnerabilities")} title={tr("governance.vulnerabilities.vulnerabilita")} actions={
        <>
          <Link to="/devsecops/vulnerabilita/prepara" className="btn no-underline" data-testid="vai-prepara">{tr("prepara.link")}</Link>
          <Link to="/devsecops" className="btn no-underline">{tr("governance.vulnerabilities.pannello_devsecops")}</Link>
          {d?.can_configure && <Link to="/configurazione/vulnerabilita" className="btn no-underline">{tr("governance.vulnerabilities.politica_e_sla")}</Link>}
        </>
      } />
      <DevsecopsTabs />
      <div className="flex max-w-[1400px] flex-col gap-7 px-4 pb-24 md:px-7">
        <p className="m-0 max-w-3xl text-muted max-md:hidden">{tr("governance.vulnerabilities.le_vulnerabilita_che_le_pipeline")}</p>
        {/* Il cruscotto è lungo: chi viene per l'elenco ci salta senza scorrere. */}
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
          <a href="#vulnerabilita-schede" className="text-[12.5px] text-accent underline" data-testid="vai-elenco">{tr("vulnerabilita.schede.vai_elenco")}</a>
          {/* Quello che uno scanner non trova (penetration test, audit) lo aggiunge chi fa sicurezza. */}
          {d?.can_secure && <NuovoRilievo onDone={(r) => setMsg(tr("rilievi.registrato", { code: r.cve }))} />}
        </div>
        <ErrorNote error={dash.error} />

        {/* L'ambiente guardato sta fuori dal pannello dei filtri: sul telefono è la prima cosa. */}
        <div className="flex flex-col gap-1.5 border-l-2 border-accent pl-3 max-md:order-first md:flex-row md:flex-wrap md:items-center md:gap-x-5">
          <AmbienteScelto env={env} setEnv={setEnv} envs={envs} />
          <p className="m-0 text-[12.5px]" data-testid="numeri-di" aria-live="polite">
            <span className="font-semibold">
              {env === ALL_ENVS ? tr("ambienti.vuln.numeri_di_tutti") : envProd ? tr("ambienti.vuln.numeri_di_prod", { env }) : tr("ambienti.vuln.numeri_di", { env })}
            </span>
            <span className="text-muted">
              {" · "}
              {!VISTE_PER_AMBIENTE.includes(view) ? tr("ambienti.vuln.vista_non_segue") : env === ALL_ENVS ? tr("ambienti.vuln.spiega_tutti") : tr("ambienti.vuln.spiega_env", { env })}
            </span>
          </p>
        </div>

        {/* Sul telefono i filtri stanno dietro un pulsante e vengono dopo gli indicatori. */}
        <button type="button" className="btn max-md:order-[-5] min-h-[44px] justify-center self-start md:hidden" aria-expanded={showFilters} aria-controls="filtri-vulnerabilita" onClick={() => setShowFilters((v) => !v)}>{tr("governance.vulnerabilities.filtri")}{filtered ? tr("governance.vulnerabilities.attivi") : ""}
        </button>
        <section id="filtri-vulnerabilita" aria-label={tr("governance.vulnerabilities.filtri")} className={`${showFilters ? "flex" : "max-md:hidden md:flex"} flex-col gap-2.5 border-b border-hair pb-4 max-md:order-[-4]`}>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,0.8fr)_minmax(0,1.2fr)_auto]">
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{tr("governance.requirements.team")}</span>
              <Select className="field py-1.5" value={team} onChange={(e) => setTeam(e.target.value)}>
                <option value="">{tr("governance.vulnerabilities.tutti_i_team")}</option>
                <option value="none">{tr("governance.vulnerabilities.senza_team")}</option>
                {d?.filters.teams.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{tr("governance.requirements.applicazione")}</span>
              <Select className="field py-1.5" value={app} onChange={(e) => setApp(e.target.value)}>
                <option value="">{tr("governance.vulnerabilities.tutte_le_applicazioni")}</option>
                {d?.filters.applications.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
              </Select>
            </label>
            <FiltroOrigine origine={origine} setOrigine={setOrigine} />
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{tr("governance.risks.cerca")}</span>
              <input className="field py-1.5" type="search" placeholder={tr("governance.vulnerabilities.cve_pacchetto_servizio")} value={typed} onChange={(e) => setTyped(e.target.value)} />
            </label>
            <div className="flex flex-col justify-end gap-1.5 pb-1 text-[13px]">
              <label className="flex items-center gap-2">
                <input type="checkbox" className="size-4" checked={mine} onChange={(e) => setMine(e.target.checked)} />{tr("governance.vulnerabilities.solo_quelle_assegnate_a_me")}</label>
              <label className="flex items-center gap-2" title={tr("vulnerabilita.kev.title")}>
                <input type="checkbox" className="size-4" checked={kev} onChange={(e) => setKev(e.target.checked)} />{tr("vulnerabilita.filtro.solo_sfruttate")}</label>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2" role="group" aria-label={tr("governance.vulnerabilities.gravita")}>
            <span className="label text-muted">{tr("governance.vulnerabilities.gravita")}</span>
            {sevName.map((s) => {
              const on = sevs.includes(s.key);
              return (
                <button key={s.key} type="button" aria-pressed={on} onClick={() => setSevs((v) => (on ? v.filter((x) => x !== s.key) : [...v, s.key]))}
                  className={`inline-flex cursor-pointer items-center gap-1.5 border px-2 py-1 text-[12.5px] font-semibold ${on ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}>
                  <span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK[s.key]}`} />
                  {s.label}
                </button>
              );
            })}
            {filtered && (
              <button type="button" className="ml-1 text-[12.5px] text-muted underline hover:text-fg" onClick={() => { setTeam(""); setApp(""); setSevs([]); setTyped(""); setMine(false); setKev(false); setOrigine(origineBase); }}>{tr("governance.vulnerabilities.azzera_i_filtri")}</button>
            )}
          </div>
        </section>

        {k && (
          <section aria-label={tr("governance.compliance.in_sintesi")} className="grid grid-cols-2 gap-3 max-md:order-first md:grid-cols-3 lg:grid-cols-6">
            <Kpi i={0} label={tr("governance.vulnerabilities.da_correggere_2")} value={k.open} note={<>{tr(filtered || (env !== ALL_ENVS && !envProd) ? "governance.vulnerabilities.critiche_di_cui_in_produzione" : "governance.vulnerabilities.critiche_di_cui_sulla_versione", { critical_open: k.critical_open, p: k.critical_prod ?? 0 })}</>} onClick={() => toList("open", "")} active={view === "vulnerabilita" && stage === "open" && due === ""} />
            <Kpi i={1} className="max-md:order-first" label={tr("governance.vulnerabilities.oltre_la_scadenza_2")} value={k.overdue} tone={k.overdue > 0 ? "text-danger" : "text-muted"} note={k.no_sla > 0 ? tr("governance.vulnerabilities.senza_sla", { no_sla: k.no_sla }) : tr("governance.vulnerabilities.rispetto_allo_sla")}
              onClick={() => toList("open", "overdue")} active={view === "vulnerabilita" && stage === "open" && due === "overdue"} />
            <Kpi i={2} label={tr("governance.vulnerabilities.in_scadenza_giorni", { soon_days: k.soon_days })} value={k.soon} tone={k.soon > 0 ? "text-flag" : "text-muted"}
              onClick={() => toList("open", "soon")} active={view === "vulnerabilita" && stage === "open" && due === "soon"} />
            <Kpi i={3} label={tr("governance.vulnerabilities.eccezioni_in_vigore")} value={k.exceptions} note={k.exceptions_pending > 0 ? tr("governance.vulnerabilities.in_approvazione_2", { exceptions_pending: k.exceptions_pending }) : tr("governance.vulnerabilities.nessuna_in_attesa")} onClick={() => setView("eccezioni")} active={view === "eccezioni"} />
            <Kpi i={4} label={tr("governance.vulnerabilities.tempo_di_correzione")} value={k.mttr_days == null ? "—" : tr("governance.vulnerabilities.gg", { days: num(k.mttr_days, 0) })} note={tr("governance.vulnerabilities.chiuse_in_30_giorni", { count: k.resolved_30d })} />
            <Kpi i={5} label={tr("vulnerabilita.kpi.kev")} title={tr("vulnerabilita.kev.title")} value={k.kev_open ?? 0} tone={(k.kev_open ?? 0) > 0 ? "text-danger" : "text-muted"} note={tr("vulnerabilita.kpi.kev_nota")}
              onClick={() => { if (kev && view === "vulnerabilita") setKev(false); else { setKev(true); toList("open", ""); } }} active={kev && view === "vulnerabilita"} />
          </section>
        )}

        {origine === "internal" && (d?.third_party?.open ?? 0) > 0 && (
          <p className="text-[12.5px] text-muted max-md:order-first" data-testid="riga-terze-parti">
            {tr("ambienti.origine.terze_riga", { open: d?.third_party?.open ?? 0, critical: d?.third_party?.critical ?? 0, high: d?.third_party?.high ?? 0 })}{" "}
            <button type="button" className="underline hover:text-fg" onClick={() => setOrigine("third_party")}>{tr("ambienti.origine.mostra")}</button>
          </p>
        )}

        {k && (
          <div className="flex flex-wrap items-center gap-x-5 gap-y-2 max-md:order-[-3]" data-testid="barra-cruscotto">
            <button type="button" className="btn py-1.5" aria-expanded={dashOpen} aria-controls="cruscotto-vulnerabilita" onClick={toggleDash}>
              {dashOpen ? tr("accordatura3.vulnerabilita.cruscotto.nascondi") : tr("accordatura3.vulnerabilita.cruscotto.mostra")}
            </button>
            {richiami.length > 0 && (
              <ul className="m-0 flex list-none flex-wrap items-center gap-x-4 gap-y-1 p-0 text-[12.5px]" aria-label={tr("accordatura3.vulnerabilita.cruscotto.richiami")}>
                {richiami.map((r) => (
                  <li key={r.key} className="tabular">
                    <button type="button" className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-flag underline" onClick={r.onClick}>{r.label}</button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {d && k && dashOpen && (
          <div id="cruscotto-vulnerabilita" className="flex flex-col gap-7 max-md:order-[-2]" role="region" aria-label={tr("accordatura3.vulnerabilita.cruscotto.titolo")}>
            <section aria-label={tr("accordatura3.vulnerabilita.cruscotto.titolo")} className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-6">
            <Kpi i={6} label={tr("vulnerabilita.kpi.untriaged")} value={k.untriaged ?? 0} tone={(k.untriaged ?? 0) > 0 ? "text-flag" : "text-muted"} note={tr("vulnerabilita.kpi.untriaged_nota")}
              onClick={toUntriaged} active={view === "cve" && cveStage === "untriaged"} />
            <Kpi i={7} label={tr("vulnerabilita.kpi.ownerless")} value={k.ownerless ?? 0} tone={(k.ownerless ?? 0) > 0 ? "text-flag" : "text-muted"} note={tr("vulnerabilita.kpi.ownerless_nota")}
              onClick={(d?.ownerless?.length ?? 0) > 0 ? toOwnerless : undefined} />
            <Kpi i={8} label={tr("vulnerabilita.kpi.not_affected")} value={k.not_affected ?? 0} tone={(k.not_affected ?? 0) > 0 ? "text-fg" : "text-muted"} note={tr("vulnerabilita.kpi.not_affected_nota")}
              onClick={() => { setCveStage(""); setView("cve"); }} active={view === "cve" && cveStage === ""} />
            {d?.fixes && (
              <>
                <Kpi i={9} label={tr("vulnerabilita.fx.kpi.pending")} value={d.fixes.pending} tone={d.fixes.pending > 0 ? "text-flag" : "text-muted"} note={tr("vulnerabilita.fx.kpi.pending_nota")}
                  onClick={() => toFixes("pending")} active={view === "correzioni" && fixStage === "pending"} />
                <Kpi i={10} label={tr("vulnerabilita.fx.kpi.withdrawn")} value={d.fixes.withdrawn} tone={d.fixes.withdrawn > 0 ? "text-fg" : "text-muted"} note={tr("vulnerabilita.fx.kpi.withdrawn_nota", { count: d.fixes.total })}
                  onClick={() => toFixes("withdrawn")} active={view === "correzioni" && fixStage === "withdrawn"} />
                <Kpi i={11} label={tr("vulnerabilita.fx.kpi.debts")} value={d.fixes.override_debts} tone={d.fixes.override_debts > 0 ? "text-flag" : "text-muted"} note={tr("vulnerabilita.fx.kpi.debts_nota")}
                  onClick={toDebts} />
              </>
            )}
            </section>
            <div className="grid grid-cols-1 gap-x-10 gap-y-7 lg:grid-cols-2">
            <AgingChart rows={d.aging} />
            <TrendChart points={d.trend} />
            <GroupTable title={tr("governance.vulnerabilities.per_team")} rows={d.teams} kind="team" narrow={narrow} onPick={(g) => pickGroup("team", g)} active={team} />
            <GroupTable title={tr("governance.vulnerabilities.per_applicazione")} rows={d.applications} kind="app" narrow={narrow} onPick={(g) => pickGroup("app", g)} active={app} />
            {(d.ownerless?.length ?? 0) > 0 && (
              <GroupTable id="senza-padrone" title={tr("vulnerabilita.padrone.titolo")} intro={tr("vulnerabilita.padrone.spiega")} hint={tr("vulnerabilita.padrone.tocca")}
                rows={d.ownerless ?? []} kind="app" narrow={narrow} onPick={(g) => g.key && navigate({ to: "/e/$key", params: { key: g.key } })} />
            )}
            {d.phases && <TempoPerFase all={d.phases} teams={d.phase_teams ?? []} days={d.phase_days ?? 90} />}
          </div>
          </div>
        )}

        {/* La riga delle schede; «Tutte le operazioni» sta a destra, fuori dalla tablist. */}
        <div id="vulnerabilita-schede" className="flex scroll-mt-16 flex-wrap items-end justify-between gap-x-4 border-b-2 border-rule md:sticky md:top-0 md:z-20 md:bg-bg">
          <div role="tablist" aria-label={tr("governance.vulnerabilities.vista")} className="flex flex-wrap gap-x-1">
            {schede.map(({ key, label }) => (
              <button key={key} role="tab" aria-selected={scheda === key} type="button" onClick={() => { if (scheda !== key) setView(key); }}
                className={`-mb-0.5 cursor-pointer border-0 border-b-2 bg-transparent px-3 py-2 text-[13.5px] font-semibold ${scheda === key ? "border-accent text-accent" : "border-transparent text-muted"}`}>
                {label}
              </button>
            ))}
          </div>
          {view !== "operazioni" && (
            <button type="button" className="cursor-pointer border-0 bg-transparent px-1 py-2 text-[12.5px] text-muted underline hover:text-fg" onClick={() => setView("operazioni")} data-testid="vai-operazioni">
              {tr("vulnerabilita.schede.tutte_operazioni")}
            </button>
          )}
        </div>

        {view === "eccezioni" && (
          <div className="flex flex-col gap-8">
            <p className="m-0 max-w-3xl text-[12.5px] text-muted" data-testid="decisioni-spiega">{tr("vulnerabilita.schede.decisioni_spiega")}</p>
            <ExceptionsRegistry canAct={!!d?.can_act} />
            <StatementsRegistry />
          </div>
        )}

        {(view === "correzioni" || view === "aggiornamenti") && (
          <div className="flex flex-col gap-3" data-testid="correzioni-in-corso">
            <div role="group" aria-label={tr("vulnerabilita.schede.sezione")} className="flex flex-wrap gap-1">
              {SEZIONI_CORREZIONI.map((t) => (
                <button key={t.key} type="button" aria-pressed={view === t.key} onClick={() => setView(t.key)}
                  className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${view === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}>
                  {t.label}
                </button>
              ))}
            </div>
            <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilita.schede.correzioni_spiega")}</p>
            {view === "correzioni" ? (
              <Correzioni base={{ application: app, q: text }} stage={fixStage} setStage={setFixStage} openFx={openFx} onOpen={(fx) => go("correzioni", fx)} />
            ) : (
              <AggiornamentiDipendenze application={app} />
            )}
          </div>
        )}

        {view === "operazioni" && (
          <div className="flex flex-col gap-3">
            <SectionTitle aside={
              <button type="button" className="cursor-pointer border-0 bg-transparent p-0 text-[12.5px] text-muted underline hover:text-fg" onClick={() => setView("vulnerabilita")}>
                {tr("vulnerabilita.schede.torna")}
              </button>
            }>{tr("vulnerabilita.schede.operazioni_titolo")}</SectionTitle>
            <Operazioni base={{ application: app, q: text }} openOp={search.op ?? ""} onOpen={(op) => go("operazioni", op)} />
          </div>
        )}
        {view === "campagne" && <Campagne openCmp={openCmp} onOpen={(c) => go("campagne", c)} />}
        {view === "ambienti" && (
          <PerAmbiente filtri={{ team, application: app, severity: sevs.join(","), q: text, mine, kev, origin: origine }} env={env} narrow={narrow} onCella={toCell} onAmbiente={toEnvList} />
        )}

        {view === "cve" && (
          <PerCVE base={{ ...base, kev }} stage={cveStage} setStage={setCveStage} due={cveDue} setDue={setCveDue} sort={cveSort} setSort={setCveSort}
            soon={soon} openCve={openCve} onOpen={(c) => go("cve", c)} />
        )}

        {view === "vulnerabilita" && (
          <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.vulnerabilities.elenco_delle_vulnerabilita")}>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
              <div role="group" aria-label={tr("governance.vulnerabilities.stadio")} className="flex flex-wrap gap-1">
                {STAGE_TABS.map((t) => (
                  <button key={t.key} type="button" aria-pressed={stage === t.key} onClick={() => setStage(t.key)}
                    className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${stage === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}>
                    {t.label}
                  </button>
                ))}
              </div>
              {stage === "open" && (
                <div role="group" aria-label={tr("rimedi.raggruppa.titolo")} className="flex flex-wrap gap-1" data-testid="raggruppa">
                  {(["vulnerabilita", "rimedio"] as const).map((g) => (
                    <button key={g} type="button" aria-pressed={raggruppa === g} onClick={() => setRaggruppa(g)}
                      className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${raggruppa === g ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}>
                      {g === "rimedio" ? tr("rimedi.raggruppa.per_rimedio") : tr("rimedi.raggruppa.per_vulnerabilita")}
                    </button>
                  ))}
                </div>
              )}
              {stage === "open" && !perRimedio && (
                <label className="flex items-center gap-2 text-[12.5px]">
                  <span className="label text-muted">{tr("governance.requirements.scadenza")}</span>
                  <Select className="field w-auto py-1" value={due} onChange={(e) => setDue(e.target.value)}>
                    <option value="">{tr("governance.risks.tutte")}</option>
                    <option value="overdue">{tr("governance.vulnerabilities.oltre_la_scadenza")}</option>
                    <option value="soon">{tr("governance.vulnerabilities.in_scadenza")}</option>
                    <option value="nosla">{tr("governance.vulnerabilities.senza_sla_2")}</option>
                  </Select>
                </label>
              )}
              {!perRimedio && <label className="flex items-center gap-2 text-[12.5px]">
                <span className="label text-muted">{tr("governance.vulnerabilities.ordina")}</span>
                <Select className="field w-auto py-1" value={sort} onChange={(e) => setSort(e.target.value)}>
                  <option value="">{tr("governance.vulnerabilities.per_scadenza")}</option>
                  <option value="severity">{tr("governance.vulnerabilities.per_gravita")}</option>
                  <option value="age">{tr("governance.vulnerabilities.per_anzianita")}</option>
                  <option value="application">{tr("governance.vulnerabilities.per_applicazione_2")}</option>
                </Select>
              </label>}
              <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">{list.data && !perRimedio ? tr("governance.vulnerabilities.n_vulnerabilita", { count: list.data.total }) : ""}</span>
            </div>
            {perRimedio && <Rimedi filtri={{ ...dashF, kev }} />}
            {!perRimedio && <>
            <ErrorNote error={list.error} />
            {msg && <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">{msg} <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>{tr("governance.vulnerabilities.chiudi")}</button></p>}
            {/* Chi vede le vulnerabilità senza poterle prendere in carico: chi lo fa e a chi chiedere il ruolo. */}
            {d && !d.can_secure && items.length > 0 && <ChiPuoFarlo perm="devsecops.vuln" what={tr("chifacosa.what.vuln")} />}
            {d?.can_act && items.length > 0 && (
              <label className="flex items-center gap-2 border-b-2 border-rule pb-1.5 text-[12.5px]">
                <input type="checkbox" className="size-4" checked={allSel} onChange={() => setSel(allSel ? [] : items.map((i) => i.id))} />
                <span className="label text-muted">{tr("governance.vulnerabilities.seleziona_le_in_vista", { length: items.length })}</span>
              </label>
            )}
            {list.data && items.length === 0 && (
              <p className="m-0 py-6 text-muted">
                {stage === "open" && !filtered && !due ? tr("governance.vulnerabilities.nessuna_vulnerabilita_da_correggere_i") : tr("governance.vulnerabilities.nessuna_vulnerabilita_con_questi_filtri")}
              </p>
            )}
            <ul className="m-0 flex list-none flex-col p-0">
              {righe.map(({ principale: it, altri }) => (
                <Row key={it.id} it={it} altri={altri} soon={soon} selected={[it, ...altri].every((x) => sel.includes(x.id))} onSelect={() => toggleGruppo([it, ...altri].map((x) => x.id))} canAct={!!d?.can_act} canSecure={!!d?.can_secure} narrow={narrow}
                  open={openId === it.id} onOpen={() => setOpenId((o) => (o === it.id ? null : it.id))} env={env} />
              ))}
            </ul>
            {list.data && list.data.total > items.length && (
              <button type="button" className="btn self-start" onClick={() => setLimit((l) => l + PAGE)}>{tr("governance.vulnerabilities.mostra_altre", { p: list.data.total - items.length })}</button>
            )}
            </>}
          </section>
        )}
      </div>
      <BulkBar ids={view === "vulnerabilita" ? sel : []} canAct={!!d?.can_act} canSecure={!!d?.can_secure} stage={stage} onClear={() => setSel([])} onDone={(m) => { setMsg(m); setSel([]); }} />
    </>
  );
}
