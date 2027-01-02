import { useHistoryPage } from "../../components/HistoryPages";
import { useHistorySearch } from "../../components/HistoryPages";
// Correzioni giudicate (DevSecOps, passo 3; internal/modules/devsecops/metrics/fixes.go e remedy/fixview.go): il
// correttore del CI manda il resoconto di un tentativo, la politica lo trasforma in un verdetto
// verde, giallo o rosso con i motivi, Regia ricontrolla sulla scansione e sullo SBOM della nuova
// versione. Giallo e rosso aspettano la firma; una correzione che rompe si ritira. In fondo gli
// override da togliere (forzature entrate nel ramo principale e non ancora tolte).
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { Criticality, ErrorNote, SectionTitle, ago } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import {
  STAGE_NAME,
  vulnApi,
  type FixDetail,
  type FixFilters,
  type FixItem,
  type FixReason,
  type FixStatus,
  type FixStep,
  type Verdict,
} from "../../api/vulnApi";
import { controlli, copertura, reasonsInOrder, peggiorato, signatureStatus } from "./vulnFix";
import { Due, SevBadge, day, num } from "./parts";
import { Markdown } from "../../components/markdown";

const PAGE = 25;

export type FixStage = "open" | "pending" | "withdrawn" | "all";
const STAGES: { key: FixStage; label: string }[] = [
  {
    key: "open",
    get label() {
      return tr("vulnerabilities.fx.filtro.open");
    },
  },
  {
    key: "pending",
    get label() {
      return tr("vulnerabilities.fx.filtro.pending");
    },
  },
  {
    key: "withdrawn",
    get label() {
      return tr("vulnerabilities.fx.filtro.withdrawn");
    },
  },
  {
    key: "all",
    get label() {
      return tr("vulnerabilities.fx.filtro.all");
    },
  },
];

export const VERDICT_NAME: Record<Verdict, string> = {
  get green() {
    return tr("vulnerabilities.fx.verdetto.green");
  },
  get yellow() {
    return tr("vulnerabilities.fx.verdetto.yellow");
  },
  get red() {
    return tr("vulnerabilities.fx.verdetto.red");
  },
};
const VERDICT_MARK: Record<string, string> = { green: "bg-ok", yellow: "bg-flag", red: "bg-danger" };
const VERDICT_TEXT: Record<string, string> = { green: "text-ok", yellow: "text-flag", red: "text-danger" };

export const FIX_STATUS: Record<FixStatus, string> = {
  get proposed() {
    return tr("vulnerabilities.fx.stato.proposed");
  },
  get ready() {
    return tr("vulnerabilities.fx.stato.ready");
  },
  get merged() {
    return tr("vulnerabilities.fx.stato.merged");
  },
  get released() {
    return tr("vulnerabilities.fx.stato.released");
  },
  get failed() {
    return tr("vulnerabilities.fx.stato.failed");
  },
  get abandoned() {
    return tr("vulnerabilities.fx.stato.abandoned");
  },
  get withdrawn() {
    return tr("vulnerabilities.fx.stato.withdrawn");
  },
};

const STRATEGY: Record<string, string> = {
  get update() {
    return tr("vulnerabilities.fx.route.update");
  },
  get major() {
    return tr("vulnerabilities.fx.route.major");
  },
  get override() {
    return tr("vulnerabilities.fx.route.override");
  },
};

/** Come è stata mossa una libreria (le strade del correttore). */
const CHANGE: Record<string, string> = {
  get lockfile() {
    return tr("vulnerabilities.fx.move.lockfile");
  },
  get direct() {
    return tr("vulnerabilities.fx.move.direct");
  },
  get parent() {
    return tr("vulnerabilities.fx.move.parent");
  },
  get major() {
    return tr("vulnerabilities.fx.move.major");
  },
  get override() {
    return tr("vulnerabilities.fx.move.override");
  },
  get base_image() {
    return tr("vulnerabilities.fx.move.base_image");
  },
  get os_packages() {
    return tr("vulnerabilities.fx.move.os_packages");
  },
  get remove() {
    return tr("vulnerabilities.fx.move.remove");
  },
  get undeclared() {
    return tr("vulnerabilities.fx.move.undeclared");
  },
};

const CHECK: Record<string, string> = {
  get passed() {
    return tr("vulnerabilities.fx.controllo.passed");
  },
  get failed() {
    return tr("vulnerabilities.fx.controllo.failed");
  },
  get skipped() {
    return tr("vulnerabilities.fx.controllo.skipped");
  },
};

/** Dopo una firma, un rifiuto o un ritiro: tutte le viste delle vulnerabilità si ricaricano. */
function useRicarica() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-item"] });
  };
}

/** Il verdetto: un quadratino colorato e la parola (il colore non basta da solo). */
export function VerdictBadge({ v }: { v: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold" data-verdetto={v}>
      <span aria-hidden="true" className={`inline-block size-2.5 ${VERDICT_MARK[v] ?? "bg-hair"}`} />
      <span className={VERDICT_TEXT[v] ?? ""}>{VERDICT_NAME[v as Verdict] ?? v}</span>
    </span>
  );
}

/** A che punto è la firma, a parole: «da firmare da chi fa sicurezza (0 di 1)», «firmata», «respinta», «non serve». */
export function SignatureText({ f }: { f: FixItem }) {
  const s = signatureStatus(f);
  if (s.kind === "pending")
    return (
      <span className="font-semibold text-flag">
        {tr("vulnerabilities.fx.firma.pending", {
          done: s.done,
          needed: s.needed,
          who: tr(
            f.sign_by === "security_or_lead"
              ? "vulnerabilities.fx.firma.who.security_or_lead"
              : "vulnerabilities.fx.firma.who.security",
          ),
        })}
      </span>
    );
  if (s.kind === "rejected")
    return <span className="font-semibold text-danger">{tr("vulnerabilities.fx.firma.rejected")}</span>;
  if (s.kind === "signed") return <span className="text-ok">{tr("vulnerabilities.fx.firma.signed")}</span>;
  return <span className="text-muted">{tr("vulnerabilities.fx.firma.none")}</span>;
}

function Applicazione({ f }: { f: FixItem }) {
  return f.application_key ? (
    <>
      <Link to="/e/$key" params={{ key: f.application_key }} search={{ tab: "production" }} className="font-medium">
        {f.application}
      </Link>
      <span className="block text-muted">
        {f.criticality && (
          <>
            <Criticality value={f.criticality} />
            {" · "}
          </>
        )}
        {f.service}
      </span>
    </>
  ) : (
    <span>
      {f.service} <span className="block text-muted">{tr("governance.vulnerabilities.no_application")}</span>
    </span>
  );
}

function FixLine({
  f,
  open,
  onOpen,
  onDone,
}: {
  f: FixItem;
  open: boolean;
  onOpen: () => void;
  onDone: (msg: string) => void;
}) {
  return (
    <li className="border-b border-hair" data-testid="riga-correzione">
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1.2fr)_minmax(0,1fr)_170px]">
        <div className="min-w-0">
          <button
            type="button"
            aria-expanded={open}
            onClick={onOpen}
            className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg"
          >
            <span className="font-mono text-[13px] font-semibold text-accent">{f.code}</span>
            <VerdictBadge v={f.verdict} />
          </button>
          <span className="block text-[12.5px] text-muted">
            {STRATEGY[f.strategy] ?? tr("vulnerabilities.fx.route.none")}
            {f.fixed.length > 0 && (
              <>
                {" · "}
                {f.fixed.length <= 3
                  ? tr("vulnerabilities.fx.fixes_cve", { cves: f.fixed.join(", ") })
                  : tr("vulnerabilities.fx.corregge", { count: f.fixed.length })}
              </>
            )}
          </span>
        </div>
        <div className="min-w-0 text-[12.5px]">
          <Applicazione f={f} />
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className="font-medium">{FIX_STATUS[f.status] ?? f.status}</span>
          <span className="block font-mono tabular text-muted">
            {f.base_version ? `${f.base_version} → ` : ""}
            {f.version || "—"}
          </span>
        </div>
        <div className="text-[12.5px] md:text-right">
          <SignatureText f={f} />
          <span className="block text-muted">{ago(f.updated_at)}</span>
        </div>
      </div>
      {open && <FixPanel id={f.id} onDone={onDone} />}
    </li>
  );
}

/** Un motivo del verdetto: i rossi e i gialli in evidenza, i verdi discreti. */
function Motivo({ r }: { r: FixReason }) {
  const strong = r.level === "red" || r.level === "yellow";
  return (
    <li
      className={`text-[12.5px] ${strong ? `border-l-2 pl-2.5 ${r.level === "red" ? "border-danger" : "border-flag"}` : "text-muted"}`}
      data-livello={r.level}
    >
      {strong && <span className={`label mr-1.5 ${VERDICT_TEXT[r.level]}`}>{VERDICT_NAME[r.level]}</span>}
      {r.text}
    </li>
  );
}

function Riga({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[150px_minmax(0,1fr)] gap-2 text-[12.5px]">
      <span className="text-muted">{label}</span>
      <span className="min-w-0">{children}</span>
    </div>
  );
}

/** «Dettagli tecnici», chiusi: librerie con la strada, controlli prima e dopo, prove, copertura, codice, override. */
function TechnicalDetails({ d }: { d: FixDetail }) {
  const cs = controlli(d.checks);
  const cov = copertura(d.coverage_before, d.coverage_after);
  const th = "border-b-2 border-rule px-2 font-semibold first:pl-0";
  return (
    <details className="border-t border-hair pt-2" data-testid="dettagli-tecnici">
      <summary className="cursor-pointer text-[12.5px] font-semibold text-muted">
        {tr("vulnerabilities.fx.technical.titolo")}
      </summary>
      <div className="mt-3 flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <Riga label={tr("vulnerabilities.fx.technical.ramo")}>
            <span className="font-mono">{d.branch || d.ref || "—"}</span>
          </Riga>
          {d.engine && <Riga label={tr("vulnerabilities.fx.technical.correttore")}>{d.engine}</Riga>}
          {d.url && (
            <Riga label={tr("vulnerabilities.fx.technical.proposta")}>
              <a href={d.url} target="_blank" rel="noreferrer">
                {tr("vulnerabilities.fx.technical.open_proposal")}
              </a>
            </Riga>
          )}
          {d.summary && (
            <Riga label={tr("vulnerabilities.fx.technical.summary")}>
              <Markdown text={d.summary} />
            </Riga>
          )}
          <Riga label={tr("vulnerabilities.fx.technical.prove")}>
            {d.tests_before == null && d.tests_after == null ? (
              <span className="text-muted">{tr("vulnerabilities.fx.technical.non_misurate")}</span>
            ) : (
              <span
                className={`tabular ${(d.tests_after ?? 0) < (d.tests_before ?? 0) ? "font-semibold text-danger" : ""}`}
              >
                {tr("vulnerabilities.fx.technical.before_after", {
                  before: num(d.tests_before),
                  after: num(d.tests_after),
                })}
              </span>
            )}
          </Riga>
          <Riga label={tr("vulnerabilities.fx.technical.copertura")}>
            {cov == null ? (
              <span className="text-muted">{tr("vulnerabilities.fx.technical.non_misurata")}</span>
            ) : (
              <span className="tabular">
                {tr("vulnerabilities.fx.technical.coverage_values", {
                  before: num(d.coverage_before, 1),
                  after: num(d.coverage_after, 1),
                })}
                {cov > 0 && (
                  <span className="text-danger">
                    {" · "}
                    {tr("vulnerabilities.fx.technical.points_lost", { n: num(cov, 1) })}
                  </span>
                )}
              </span>
            )}
          </Riga>
          <Riga label={tr("vulnerabilities.fx.technical.codice")}>
            {d.code_lines == null ? (
              <span className="text-muted">{tr("vulnerabilities.fx.technical.no_code")}</span>
            ) : (
              <span className="tabular">
                {tr("vulnerabilities.fx.technical.righe", { count: d.code_lines, files: num(d.code_files) })}
              </span>
            )}
          </Riga>
          {d.remaining.length > 0 && (
            <Riga label={tr("vulnerabilities.fx.technical.rimaste")}>
              <span className="font-mono">{d.remaining.join(", ")}</span>
            </Riga>
          )}
          {d.overrides.length > 0 && (
            <Riga label={tr("vulnerabilities.fx.technical.override")}>
              <span className="font-mono">{d.overrides.join(", ")}</span>
            </Riga>
          )}
        </div>
        {d.changes.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[12.5px]">
              <caption className="label pb-1 text-left text-muted">
                {tr("vulnerabilities.fx.technical.libraries")}
              </caption>
              <thead>
                <tr className="label h-8 text-left text-muted">
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.libreria")}
                  </th>
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.da_a")}
                  </th>
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.route")}
                  </th>
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.layer")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {d.changes.map((c, i) => (
                  <tr key={i} className="border-b border-hair align-top">
                    <td className="py-1.5 pr-2 font-medium">{c.package}</td>
                    <td className="px-2 py-1.5 font-mono tabular">
                      {c.from || "—"} → {c.to || "—"}
                    </td>
                    <td
                      className={`px-2 py-1.5 ${c.strategy === "override" || c.strategy === "undeclared" ? "font-semibold" : ""}`}
                    >
                      {CHANGE[c.strategy] ?? c.strategy}
                      {c.parent && (
                        <span className="block text-muted">
                          {tr("vulnerabilities.fx.technical.via", { parent: c.parent })}
                        </span>
                      )}
                    </td>
                    <td className="px-2 py-1.5 text-muted">
                      {c.layer === "image"
                        ? tr("vulnerabilities.fx.technical.immagine")
                        : tr("vulnerabilities.fx.technical.applicazione")}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {cs.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[12.5px]">
              <caption className="label pb-1 text-left text-muted">
                {tr("vulnerabilities.fx.technical.controlli")}
              </caption>
              <thead>
                <tr className="label h-8 text-left text-muted">
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.controllo")}
                  </th>
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.prima")}
                  </th>
                  <th scope="col" className={th}>
                    {tr("vulnerabilities.fx.technical.dopo")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {cs.map((c) => (
                  <tr key={c.name} className="border-b border-hair">
                    <td className="py-1.5 pr-2 font-mono">{c.name}</td>
                    <td className="px-2 py-1.5">{CHECK[c.before] ?? "—"}</td>
                    <td className={`px-2 py-1.5 ${peggiorato(c) ? "font-semibold text-danger" : ""}`}>
                      {CHECK[c.after] ?? "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </details>
  );
}

/** Il dettaglio di una correzione: linea del tempo, verdetto con i motivi, vulnerabilità, firme, azioni. */
/** La linea del tempo di una correzione: i passi fatti e quelli da fare. Sta nella correzione e nella pagina della CVE. */
export function LineaDelTempo({ steps }: { steps: FixStep[] }) {
  return (
    <section
      className="flex min-w-0 flex-col gap-1.5"
      aria-label={tr("vulnerabilities.fx.tempo.titolo")}
      data-testid="linea-del-tempo"
    >
      <span className="label text-muted">{tr("vulnerabilities.fx.tempo.titolo")}</span>
      <ol className="m-0 flex list-none flex-col p-0">
        {steps.map((s, i) => (
          <li
            key={i}
            className="relative grid grid-cols-[14px_88px_minmax(0,1fr)] gap-2 pb-2 text-[12.5px]"
            data-passo={s.kind}
          >
            {i < steps.length - 1 && (
              <span aria-hidden="true" className="absolute left-[4.5px] top-3 bottom-0 w-px bg-hair" />
            )}
            <span
              aria-hidden="true"
              className={`relative mt-1 inline-block size-2.5 border ${s.done ? "border-fg bg-fg" : "border-muted bg-bg"}`}
            />
            <span className="text-muted tabular">{s.at ? day(s.at) : ""}</span>
            <span className={s.done ? "" : "text-muted"}>
              {!s.done && <span className="sr-only">{tr("vulnerabilities.fx.tempo.da_fare")} </span>}
              {s.text}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

/** Una correzione sulla pagina di una CVE: codice, esito, chi deve firmare e la sua linea del tempo. */
export function CVEFix({ f }: { f: FixItem }) {
  const q = useQuery({ queryKey: ["vuln", "fix", f.id], queryFn: () => vulnApi.fix(f.id) });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2" data-testid="correzione-della-cve">
      <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "fixes", fx: f.code }}
          className="font-mono font-semibold text-accent underline"
        >
          {f.code}
        </Link>
        <span className="font-medium">{f.service}</span>
        <VerdictBadge v={f.verdict} />
        <span className="text-muted">· {FIX_STATUS[f.status] ?? f.status} ·</span>
        <SignatureText f={f} />
      </span>
      <ErrorNote error={q.error} />
      {q.data && <LineaDelTempo steps={q.data.timeline} />}
    </li>
  );
}

function FixPanel({ id, onDone }: { id: string; onDone: (msg: string) => void }) {
  const q = useQuery({ queryKey: ["vuln", "fix", id], queryFn: () => vulnApi.fix(id) });
  const [dialog, setDialog] = useState<null | "approved" | "rejected" | "withdraw">(null);
  const d = q.data;
  const motivi = reasonsInOrder(d?.reasons);
  return (
    <div
      className="flex flex-col gap-5 border-t border-hair bg-sel/40 px-3 py-3 md:px-4"
      data-testid="dettaglio-correzione"
    >
      <ErrorNote error={q.error} />
      {!d && !q.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {d && (
        <>
          <div className="grid grid-cols-1 gap-x-8 gap-y-5 lg:grid-cols-2">
            <LineaDelTempo steps={d.timeline} />
            <section className="flex min-w-0 flex-col gap-2" aria-label={tr("vulnerabilities.fx.verdetto.titolo")}>
              <span className="label text-muted">{tr("vulnerabilities.fx.verdetto.titolo")}</span>
              <span className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[13px]">
                <VerdictBadge v={d.verdict} />
                <span>{STRATEGY[d.strategy] ?? tr("vulnerabilities.fx.route.none")}</span>
                <SignatureText f={d} />
              </span>
              {motivi.pesano.length > 0 && (
                <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                  {motivi.pesano.map((r, i) => (
                    <Motivo key={`${r.code}-${i}`} r={r} />
                  ))}
                </ul>
              )}
              {motivi.pesano.length === 0 && (
                <p className="m-0 text-[12.5px]">{tr("vulnerabilities.fx.verdetto.no_reason")}</p>
              )}
              {motivi.informativi.length > 0 && (
                <ul className="m-0 flex list-none flex-col gap-1 p-0">
                  {motivi.informativi.map((r, i) => (
                    <Motivo key={`${r.code}-${i}`} r={r} />
                  ))}
                </ul>
              )}
            </section>
          </div>

          <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilities.fx.vulnerabilita.titolo")}>
            <span className="label text-muted">{tr("vulnerabilities.fx.vulnerabilita.titolo")}</span>
            {d.findings.length === 0 && (
              <p className="m-0 text-[12.5px] text-muted">
                {d.fixed.length > 0
                  ? tr("vulnerabilities.fx.vulnerabilita.not_found", { cves: d.fixed.join(", ") })
                  : tr("vulnerabilities.fx.vulnerabilita.nessuna")}
              </p>
            )}
            <ul className="m-0 flex list-none flex-col p-0">
              {d.findings.map((it) => (
                <li
                  key={it.id}
                  className="grid grid-cols-1 gap-x-4 gap-y-0.5 border-b border-hair py-2 text-[12.5px] md:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)_150px]"
                >
                  <span className="min-w-0">
                    <Link
                      to="/devsecops/vulnerabilities"
                      search={{ view: "cve", cve: it.cve }}
                      className="mr-2 font-mono font-semibold"
                    >
                      {it.cve}
                    </Link>
                    <SevBadge sev={it.severity} />
                    <span className="block">
                      <span className="font-medium">{it.package ?? "—"}</span>{" "}
                      <span className="font-mono tabular text-muted">{it.version}</span>
                    </span>
                  </span>
                  <span className="min-w-0">{STAGE_NAME[it.stage] ?? it.stage}</span>
                  <span className="md:text-right">
                    <Due it={it} soon={7} />
                  </span>
                </li>
              ))}
            </ul>
          </section>

          {(d.decisions.length > 0 || d.status === "withdrawn") && (
            <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilities.fx.signatures.titolo")}>
              <span className="label text-muted">{tr("vulnerabilities.fx.signatures.titolo")}</span>
              <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
                {d.decisions.map((x, i) => (
                  <li key={i} className="text-[12.5px]" data-testid="firma">
                    <span className={`font-semibold ${x.decision === "rejected" ? "text-danger" : "text-ok"}`}>
                      {x.decision === "rejected"
                        ? tr("vulnerabilities.fx.signatures.respinta")
                        : tr("vulnerabilities.fx.signatures.firmata")}
                    </span>{" "}
                    {tr("vulnerabilities.fx.signatures.da", { who: x.member ?? "—", when: ago(x.at) })}
                    {VERDICT_NAME[x.level as Verdict] && (
                      <span className="text-muted">
                        {" "}
                        · {tr("vulnerabilities.fx.signatures.livello", { level: VERDICT_NAME[x.level as Verdict] })}
                      </span>
                    )}
                    {x.note && (
                      <div className="text-muted">
                        <Markdown text={x.note} />
                      </div>
                    )}
                  </li>
                ))}
                {d.status === "withdrawn" && (
                  <li className="border-l-2 border-danger pl-2.5 text-[12.5px]">
                    <span className="font-semibold">
                      {tr("vulnerabilities.fx.ritirata.da", { who: d.withdrawn_by ?? "—", day: day(d.withdrawn_at) })}
                    </span>
                    {d.withdraw_note && <span className="block">{d.withdraw_note}</span>}
                  </li>
                )}
              </ul>
            </section>
          )}

          {(d.can_decide || d.can_withdraw) && (
            <div className="flex flex-wrap items-center gap-2">
              {d.can_decide && (
                <>
                  <button type="button" className="btn btn-primary" onClick={() => setDialog("approved")}>
                    {tr("vulnerabilities.fx.azione.firma")}
                  </button>
                  <button type="button" className="btn" onClick={() => setDialog("rejected")}>
                    {tr("vulnerabilities.fx.azione.reject")}
                  </button>
                </>
              )}
              {d.can_withdraw && (
                <button type="button" className="btn ml-auto" onClick={() => setDialog("withdraw")}>
                  {tr("vulnerabilities.fx.azione.ritira")}
                </button>
              )}
            </div>
          )}
          {!d.can_decide && d.approval === "pending" && (
            <p className="m-0 text-[12.5px] text-muted">
              {d.verdict === "red" ? tr("vulnerabilities.fx.who_signs.red") : tr("vulnerabilities.fx.who_signs.yellow")}
            </p>
          )}

          <TechnicalDetails d={d} />
          {(dialog === "approved" || dialog === "rejected") && (
            <DecisionDialog
              d={d}
              decision={dialog}
              onClose={() => setDialog(null)}
              onDone={(m) => {
                setDialog(null);
                onDone(m);
              }}
            />
          )}
          {dialog === "withdraw" && (
            <WithdrawDialog
              d={d}
              onClose={() => setDialog(null)}
              onDone={(m) => {
                setDialog(null);
                onDone(m);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}

function DecisionDialog({
  d,
  decision,
  onClose,
  onDone,
}: {
  d: FixDetail;
  decision: "approved" | "rejected";
  onClose: () => void;
  onDone: (msg: string) => void;
}) {
  const ricarica = useRicarica();
  const [note, setNote] = useState("");
  const reject = decision === "rejected";
  const m = useMutation({
    mutationFn: () => vulnApi.decideFix(d.id, decision, note.trim()),
    onSuccess: (r) => {
      ricarica();
      const s = signatureStatus(r);
      onDone(
        reject
          ? tr("vulnerabilities.fx.esito.respinta", { code: r.code })
          : s.kind === "pending"
            ? tr("vulnerabilities.fx.esito.manca", { code: r.code, count: s.needed - s.done })
            : tr("vulnerabilities.fx.esito.firmata", { code: r.code }),
      );
    },
  });
  const missing = reject && !note.trim();
  return (
    <Dialog
      title={
        reject
          ? tr("vulnerabilities.fx.reject.titolo", { code: d.code })
          : tr("vulnerabilities.fx.firma.titolo", { code: d.code })
      }
      onClose={onClose}
    >
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!missing) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">
          {reject
            ? tr("vulnerabilities.fx.reject.spiega")
            : tr("vulnerabilities.fx.firma.spiega", { verdict: VERDICT_NAME[d.verdict] })}
        </p>
        <label className="flex flex-col gap-1">
          <span className="label">
            {reject ? tr("vulnerabilities.fx.reject.why") : tr("vulnerabilities.fx.firma.nota")}
          </span>
          <textarea
            className="field min-h-20"
            required={reject}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || missing}>
            {reject ? tr("vulnerabilities.fx.reject.conferma") : tr("vulnerabilities.fx.firma.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function WithdrawDialog({ d, onClose, onDone }: { d: FixDetail; onClose: () => void; onDone: (msg: string) => void }) {
  const ricarica = useRicarica();
  const [note, setNote] = useState("");
  const m = useMutation({
    mutationFn: () => vulnApi.withdrawFix(d.id, note.trim()),
    onSuccess: (r) => {
      ricarica();
      onDone(tr("vulnerabilities.fx.esito.ritirata", { code: r.code }));
    },
  });
  return (
    <Dialog title={tr("vulnerabilities.fx.ritira.titolo", { code: d.code })} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (note.trim()) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px]">{tr("vulnerabilities.fx.ritira.spiega")}</p>
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.fx.ritira.counts")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.fx.ritira.why")}</span>
          <textarea
            className="field min-h-20"
            required
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder={tr("vulnerabilities.fx.ritira.esempio")}
          />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || !note.trim()}>
            {tr("vulnerabilities.fx.ritira.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Gli override da togliere: forzature entrate nel ramo principale e non ancora tolte. */
function OverrideDaTogliere({ onOpen }: { onOpen: (fx: string) => void }) {
  const pager = useHistorySearch("override-debts");
  const q = useQuery({
    queryKey: ["vuln", "override-debts", pager.params],
    queryFn: () => vulnApi.overrideDebts(pager.params),
  });
  const items = q.data?.items ?? [];
  const title = tr("vulnerabilities.fx.debt.titolo");
  return (
    <section id="override-da-togliere" className="flex min-w-0 scroll-mt-4 flex-col gap-2" aria-label={title}>
      {pager.controls(q.data?.page.total, q.isFetching)}
      <SectionTitle
        aside={
          q.data ? (
            <span className="text-[12px] text-muted tabular">
              {tr("vulnerabilities.fx.debt.n", { count: q.data.page.total })}
            </span>
          ) : undefined
        }
      >
        {title}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.fx.debt.spiega")}</p>
      <ErrorNote error={q.error} />
      {q.data && !pager.params.search && items.length === 0 && (
        <p className="m-0 text-muted">{tr("vulnerabilities.fx.debt.nessuno")}</p>
      )}
      {items.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[12.5px]">
            <thead>
              <tr className="label h-8 text-left text-muted">
                <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">
                  {tr("governance.devsecops.servizio")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-2 font-semibold">
                  {tr("vulnerabilities.fx.debt.package")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-2 font-semibold">
                  {tr("vulnerabilities.fx.debt.opened_by")}
                </th>
                <th scope="col" className="border-b-2 border-rule pl-2 text-right font-semibold">
                  {tr("vulnerabilities.fx.debt.since_when")}
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((x, i) => (
                <tr key={`${x.service_id}-${x.package}-${i}`} className="border-b border-hair align-top">
                  <td className="py-2 pr-3">
                    <span className="font-medium">{x.service}</span>
                    {x.application_key && (
                      <Link
                        to="/e/$key"
                        params={{ key: x.application_key }}
                        search={{ tab: "production" }}
                        className="block"
                      >
                        {x.application}
                      </Link>
                    )}
                  </td>
                  <td className="px-2 py-2 font-medium">{x.package}</td>
                  <td className="px-2 py-2">
                    {x.fix ? (
                      <button
                        type="button"
                        className="cursor-pointer border-0 bg-transparent p-0 font-mono font-semibold text-accent underline"
                        onClick={() => onOpen(x.fix!)}
                      >
                        {x.fix}
                      </button>
                    ) : (
                      <span className="text-muted">—</span>
                    )}
                  </td>
                  <td className={`py-2 pl-2 text-right tabular ${x.days > 30 ? "font-semibold text-flag" : ""}`}>
                    {tr("vulnerabilities.fx.debt.giorni", { count: x.days })}
                    <span className="block text-[11.5px] text-muted">
                      {tr("governance.vulnerabilities.il", { day: day(x.opened_at) })}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

/** La vista «Correzioni»: elenco filtrabile, il dettaglio della correzione aperta e gli override da togliere. */
export function Fixes({
  base,
  stage,
  setStage,
  openFx,
  onOpen,
}: {
  base: Pick<FixFilters, "application" | "q">;
  stage: FixStage;
  setStage: (s: FixStage) => void;
  openFx: string;
  onOpen: (fx: string) => void;
}) {
  const [verdict, setVerdict] = useState("");
  const [msg, setMsg] = useState("");
  const filters: FixFilters = { ...base, status: stage, verdict };
  const history = useHistoryPage(filters, PAGE);
  const f = { ...filters, ...history.params };
  const list = useQuery({ queryKey: ["vuln", "fixes", f], queryFn: () => vulnApi.fixes(f) });
  const items = list.data?.items ?? [];
  const isOpen = (x: FixItem) =>
    openFx !== "" && (openFx === x.code || openFx === x.id || openFx.toUpperCase() === x.code);
  const title = tr("vulnerabilities.fx.elenco");
  return (
    <div className="flex flex-col gap-8">
      <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.fx.spiega")}</p>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div role="group" aria-label={tr("vulnerabilities.fx.filtro.titolo")} className="flex flex-wrap gap-1">
            {STAGES.map((t) => (
              <button
                key={t.key}
                type="button"
                aria-pressed={stage === t.key}
                onClick={() => setStage(t.key)}
                className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${stage === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}
              >
                {t.label}
              </button>
            ))}
          </div>
          <label className="flex items-center gap-2 text-[12.5px]">
            <span className="label text-muted">{tr("vulnerabilities.fx.verdetto.etichetta")}</span>
            <Select className="field w-auto py-1" value={verdict} onChange={(e) => setVerdict(e.target.value)}>
              <option value="">{tr("governance.risks.tutte")}</option>
              {(Object.keys(VERDICT_NAME) as Verdict[]).map((v) => (
                <option key={v} value={v}>
                  {VERDICT_NAME[v]}
                </option>
              ))}
            </Select>
          </label>
          <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">
            {list.data ? tr("vulnerabilities.fx.n_fixes", { count: list.data.total }) : ""}
          </span>
        </div>
        <ErrorNote error={list.error} />
        {list.data && list.data.total > PAGE && history.controls(list.data.total, list.isFetching)}
        {msg && (
          <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
            {msg}{" "}
            <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>
              {tr("governance.vulnerabilities.close")}
            </button>
          </p>
        )}
        {list.data && items.length === 0 && (
          <p className="m-0 py-6 text-muted">
            {stage === "pending" && !verdict && !base.q && !base.application
              ? tr("vulnerabilities.fx.none_to_sign")
              : tr("vulnerabilities.fx.nessuna")}
          </p>
        )}
        {/* Una correzione aperta dall'indirizzo ma fuori da questo elenco: il dettaglio sta in alto. */}
        {openFx && list.data && !items.some(isOpen) && (
          <div className="border border-hair">
            <div className="flex items-baseline justify-between gap-3 px-3 py-2 md:px-4">
              <span className="font-mono text-[13px] font-semibold text-accent">{openFx}</span>
              <button type="button" className="text-[12px] text-muted underline" onClick={() => onOpen("")}>
                {tr("governance.vulnerabilities.close")}
              </button>
            </div>
            <FixPanel id={openFx} onDone={setMsg} />
          </div>
        )}
        <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
          {items.map((x) => (
            <FixLine key={x.id} f={x} open={isOpen(x)} onOpen={() => onOpen(isOpen(x) ? "" : x.code)} onDone={setMsg} />
          ))}
        </ul>
        {history.controls(list.data?.total, list.isFetching)}
      </section>
      <OverrideDaTogliere onOpen={onOpen} />
    </div>
  );
}

/** Le correzioni di una vulnerabilità, nel suo dettaglio: ognuna apre la vista «Correzioni». */
export function VulnerabilityFixes({ fixes }: { fixes: FixItem[] }) {
  if (fixes.length === 0) return null;
  return (
    <div className="flex flex-col gap-1" data-testid="correzioni-vulnerabilita">
      <span className="label text-muted">{tr("vulnerabilities.fx.titolo")}</span>
      {fixes.map((f) => (
        <span key={f.id} className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <Link
            to="/devsecops/vulnerabilities"
            search={{ view: "fixes", fx: f.code }}
            className="font-mono font-semibold text-accent underline"
          >
            {f.code}
          </Link>
          <VerdictBadge v={f.verdict} />
          <span className="text-muted">· {FIX_STATUS[f.status] ?? f.status} ·</span>
          <SignatureText f={f} />
        </span>
      ))}
    </div>
  );
}
