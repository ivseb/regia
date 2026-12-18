import { ExposureBlock } from "./ExposureBlock";
// DevSecOps, «Vulnerabilità» (/devsecops/vulnerabilita): per intervento, cioè per cosa da fare, non per
// singola segnalazione (internal/modules/devsecops/interventions.go). Ogni vulnerabilità sta in un posto solo:
// da fare, già corretta e in attesa del rilascio, senza correzione, decisa. L'elenco delle singole CVE, le
// correzioni, le eccezioni e le campagne si aprono da qui (pages/Vulnerabilities.tsx).
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { FiltroOrigine, useOrigine } from "../../environments";
import { tr } from "../../i18n/core";
import { pannelliApi, type Intervento, type StatoIntervento } from "../../panelsApi";
import { Select } from "../../select";
import { ErrorNote, Loading } from "../../ui";
import { AssegnaRilievo } from "./Assign";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { OperationalCycle } from "../vulnerabilities/OperationalCycle";
import { sampleDeadline, scheduleConflict } from "../../vulnOperations";
import { dataOra, SevBadge } from "../vulnerabilities/parts";
import { Apri, Azione, NomeServizio, Pannello, Sezione, giorno, gravi } from "./parts";

export const STATI: StatoIntervento[] = ["todo", "ready", "nofix", "decided"];
const TITOLO: Record<StatoIntervento, () => string> = {
  todo: () => tr("pannelli.vul.todo"),
  ready: () => tr("cveOps.ready"),
  nofix: () => tr("pannelli.vul.nofix"),
  decided: () => tr("pannelli.vul.decided"),
};
const NOTA: Record<StatoIntervento, () => string> = {
  todo: () => tr("pannelli.vul.todo.nota"),
  ready: () => tr("cveOps.readyNote"),
  nofix: () => tr("pannelli.vul.nofix.nota"),
  decided: () => tr("pannelli.vul.decided.nota"),
};
const COLORE: Record<StatoIntervento, string> = {
  todo: "bg-danger",
  ready: "bg-accent",
  nofix: "bg-flag",
  decided: "bg-muted",
};
const TIPO: Record<Intervento["kind"], () => string> = {
  library: () => tr("pannelli.vul.tipo.library"),
  image: () => tr("pannelli.vul.tipo.image"),
  vendor: () => tr("pannelli.vul.tipo.vendor"),
  version: () => tr("pannelli.vul.tipo.version"),
  secret: () => tr("pannelli.vul.tipo.secret"),
  code: () => tr("pannelli.vul.tipo.code"),
  config: () => tr("pannelli.vul.tipo.config"),
  license: () => tr("pannelli.vul.tipo.license"),
  manual: () => tr("pannelli.vul.tipo.manual"),
  decision: () => tr("pannelli.vul.tipo.library"),
};
// i18n-ok: nomi di prodotti.
const MOTORE: Record<string, string> = { renovate: "Renovate", dependabot: "Dependabot" };

/** Che cosa c'è da fare, in poche parole. */
export function titoloIntervento(i: Intervento): string {
  switch (i.kind) {
    case "image":
      return tr(i.state === "nofix" ? "pannelli.vul.immagine_senza" : "pannelli.vul.ricostruire");
    case "vendor":
      return i.target
        ? tr("pannelli.vul.installare", { version: i.target })
        : tr("pannelli.vul.prodotto", { version: i.current });
    case "version":
      return tr("pannelli.vul.versione", { version: i.target });
    case "library":
      return i.target
        ? `${i.package}, ${i.current ? `${i.current} → ` : ""}${i.target}`
        : `${i.package} ${i.current}`.trim();
    case "decision":
      return i.package || i.title;
    default:
      return i.title || i.package;
  }
}

/** Chi lo sta già facendo, o perché non si muove. */
export function dettaglioIntervento(i: Intervento): string {
  if (i.state === "ready") {
    return [
      i.where.length > 0 ? tr("pannelli.vul.gira_in", { envs: i.where.join(", ") }) : "",
      i.release_title && i.release_title !== `${i.service} ${i.target}`
        ? tr("pannelli.vul.con_rilascio", { title: i.release_title })
        : "",
      i.planned_for ? tr("pannelli.previsto", { day: giorno(i.planned_for) }) : "",
    ]
      .filter(Boolean)
      .join(". ");
  }
  if (i.state === "decided")
    return [i.decision, i.until ? tr("pannelli.vul.fino_al", { day: giorno(i.until) }) : ""].filter(Boolean).join(". ");
  if (i.file) return tr("pannelli.vul.file", { file: i.line > 0 ? `${i.file}:${i.line}` : i.file });
  const out: string[] = [];
  const u = i.update;
  if (u) {
    const chi = MOTORE[u.engine] ?? tr("pannelli.svi.altro_strumento");
    if (u.state === "open")
      out.push(
        u.failed
          ? tr("pannelli.vul.proposta_ferma", { chi, ref: u.ref, count: u.days })
          : tr("pannelli.vul.proposta_aperta", { chi, ref: u.ref }),
      );
    else
      out.push(
        u.packages > 1
          ? tr("pannelli.vul.in_coda_gruppo", { chi, count: u.packages })
          : tr("pannelli.vul.in_coda", { chi }),
      );
  } else if (i.kind === "library" && i.target) {
    out.push(
      i.path?.kind === "transitive" && i.path.via?.length
        ? tr("pannelli.vul.portata_da", { via: i.path.via[0] })
        : tr("pannelli.vul.nessuno_propone"),
    );
  } else if (i.kind === "image")
    out.push(tr(i.state === "nofix" ? "pannelli.vul.immagine_senza.p" : "pannelli.dec.rebuild.p"));
  else if (i.kind === "vendor") out.push(i.target ? tr("pannelli.dec.terze") : tr("pannelli.vul.nessuna_versione"));
  if (i.in_progress) out.push(tr("pannelli.vul.in_lavorazione"));
  return out.join(". ");
}

export function FaiIntervento({ i }: { i: Intervento }): ReactNode {
  const me = useMe().data;
  const only = !featureOn(me, i.state === "ready" ? "releases" : "operations");
  const assegna = i.finding_ids.length ? <AssegnaRilievo ids={i.finding_ids} /> : null;
  if (i.state === "decided") return null;
  if (only || i.state === "nofix") return assegna;
  if (i.state === "ready")
    return i.release ? (
      <Link to="/rilasci" search={{ rilascio: i.release }} className="btn py-1.5 no-underline">
        {tr("pannelli.vai.rilasci")}
      </Link>
    ) : (
      assegna
    );
  if (i.state !== "todo" || i.in_progress) return null;

  if (i.update?.state === "pending_approval")
    return (
      <Azione
        r={{ kind: "renovate", service: i.service_id, update: i.update.id }}
        altrimenti={assegna}
        label={tr("pannelli.vul.chiedi")}
      />
    );
  if (i.update?.url) return <Apri url={i.update.url} label={tr("pannelli.vul.apri_proposta")} />;
  if (i.kind === "image") return <Azione r={{ kind: "rebuild_image", service: i.service_id }} altrimenti={assegna} />;
  if (i.kind === "library" && i.target && i.finding_ids[0])
    return (
      <Azione r={{ kind: "prepare_fix", service: i.service_id, finding: i.finding_ids[0] }} altrimenti={assegna} />
    );
  return assegna;
}

function Righe({ stato, items }: { stato: StatoIntervento; items: Intervento[] }) {
  const only = !featureOn(useMe().data, "releases");
  const quante =
    stato === "nofix" || stato === "decided" ? tr("pannelli.vul.col.quante") : tr("pannelli.vul.col.chiude");
  return (
    <table className="tab-schede" data-testid={`interventi-${stato}`}>
      <thead>
        <tr>
          <th scope="col" className="w-[38%]">
            {tr(
              stato === "ready"
                ? "pannelli.vul.col.dove"
                : stato === "todo"
                  ? "pannelli.vul.col.intervento"
                  : "pannelli.vul.col.che",
            )}
          </th>
          <th scope="col">{tr("pannelli.col.applicazione")}</th>
          <th scope="col">{tr("pannelli.vul.col.tipo")}</th>
          <th scope="col">{quante}</th>
          <th scope="col">{tr("pannelli.col.scadenza")}</th>
          <th scope="col">
            <span className="sr-only">{tr("pannelli.col.azione")}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {items.map((i) => {
          const det = dettaglioIntervento(i);
          const cve =
            i.kind === "secret" || i.kind === "code" || i.kind === "config" || i.kind === "license" ? [] : i.cves;
          return (
            <tr key={i.id} data-testid="intervento" data-tipo={i.kind}>
              <td className="intera">
                <b className="[overflow-wrap:anywhere]">{titoloIntervento(i)}</b>
                {i.kev && (
                  <span className="ml-2 text-[13px] font-semibold text-danger" title={tr("vulnerabilita.kev.title")}>
                    {tr("vulnerabilita.kev.label")}
                  </span>
                )}
                {det && <span className="block text-[13.5px] text-muted [overflow-wrap:anywhere]">{det}</span>}
                {i.state === "ready" && !only && (
                  <>
                    {i.change && <span className="block text-[13px]">{tr("cveOps.change", { key: i.change })}</span>}
                    {i.release_owners?.map((o) => (
                      <span className="block text-[13px] [overflow-wrap:anywhere]" key={JSON.stringify(o)}>
                        {o.environment && <b>{o.environment} · </b>}
                        {tr("cveOps.executor", { who: o.executor })} ·{" "}
                        {tr("cveOps.backup", { who: o.substitute || "—" })}
                      </span>
                    ))}
                  </>
                )}
                {scheduleConflict(i) && (
                  <span className="block text-[13px] font-medium text-flag">{tr("cveOps.window")}</span>
                )}
                {i.state === "todo" && i.kind === "library" && (i.jump === "major" || i.notes) && (
                  <span className="block text-[13.5px]">
                    {i.jump === "major" && <span className="text-flag">{tr("pannelli.vul.importante")} </span>}
                    {i.notes && (
                      <a href={i.notes.url} target="_blank" rel="noreferrer">
                        {tr("pannelli.vul.note_rilascio")}
                      </a>
                    )}
                  </span>
                )}
                {cve.length > 0 && (
                  <details className="text-[13.5px]">
                    <summary className="cursor-pointer text-muted">
                      {tr("pannelli.vul.quali", { count: i.cve_count })}
                    </summary>
                    <span className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[12.5px]">
                      {cve.map((c) => (
                        <Link key={c} to="/devsecops/vulnerabilita" search={{ vista: "cve", cve: c }}>
                          {c}
                        </Link>
                      ))}
                      {i.cve_count > cve.length && (
                        <span className="font-sans text-muted">
                          {tr("pannelli.e_altri", { count: i.cve_count - cve.length })}
                        </span>
                      )}
                    </span>
                  </details>
                )}
              </td>
              <td data-l={tr("pannelli.col.applicazione")}>
                <div>
                  <NomeServizio name={i.service} app={i.application_ref} title={i.application} origin={i.origin} />
                  {(i.assignees?.length || i.team) && (
                    <span className="block text-[13px] text-muted">{i.assignees?.join(", ") || i.team}</span>
                  )}
                  {i.supplier && <span className="block text-[13px] text-muted">{i.supplier}</span>}
                </div>
              </td>
              <td className="corta" data-l={tr("pannelli.vul.col.tipo")}>
                {TIPO[i.kind]()}
              </td>
              <td data-l={quante}>
                <div>
                  <b className="tabular">{i.count}</b>
                  {i.max_severity && (
                    <span className="block text-[13px]" data-testid="gravita-intervento" data-gravita={i.max_severity}>
                      <SevBadge sev={i.max_severity} />
                    </span>
                  )}
                  {i.critical + i.high > 0 && i.count > 1 && (
                    <span className="block text-[13px] text-muted">{gravi(i.critical, i.high)}</span>
                  )}
                </div>
              </td>
              <td data-l={tr("pannelli.col.scadenza")}>
                {i.due_at && i.state !== "decided" ? (
                  <span className={i.overdue ? "font-semibold text-danger" : ""}>
                    {i.overdue ? tr("pannelli.scaduta", { day: dataOra(i.due_at) }) : dataOra(i.due_at)}
                  </span>
                ) : (
                  <span className="text-muted">{i.until ? giorno(i.until) : tr("pannelli.nessuna")}</span>
                )}
                {i.critical_since && (
                  <span className="block text-[12.5px] text-muted">
                    {tr("cveOps.sample", { day: dataOra(new Date(sampleDeadline(i.critical_since)).toISOString()) })}
                  </span>
                )}
              </td>
              <td className="fai">
                <FaiIntervento i={i} />
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

const PRIME = 40;

export type InterventiSearch = { app?: string; tutte?: boolean };

export function InterventiPage({
  search,
  onSearch,
}: {
  search: InterventiSearch;
  onSearch: (s: InterventiSearch) => void;
}) {
  const only = !featureOn(useMe().data, "operations");
  const { origine, setOrigine } = useOrigine({ chiave: "regia.vulnerabilita.origine", soloPagina: !!search.app });
  const [view, setView] = useState<"work" | "release" | "decisions">("work");
  const [intere, setIntere] = useState<StatoIntervento[]>([]);
  // L'elenco intero serve anche alla scelta dell'applicazione: i filtri si applicano qui.
  const q = useQuery({
    queryKey: ["pannelli", "interventi", origine],
    queryFn: () => pannelliApi.interventi({ origin: origine || undefined }),
    refetchInterval: 60_000,
  });
  const d = q.data;
  const apps = [
    ...new Map(
      [...(d?.items ?? []), ...(d?.operations?.installs ?? []), ...(d?.operations?.cases ?? [])]
        .filter((i) => i.application_ref)
        .map((i) => [i.application_ref!, i.application ?? i.service]),
    ),
  ].sort((a, b) => a[1].localeCompare(b[1]));
  const delleApp = (d?.items ?? []).filter((i) => !search.app || i.application_ref === search.app);
  // Di partenza critiche e alte, più i rilievi del codice: le altre si vedono se si chiedono.
  const importanti = delleApp.filter((i) => i.important);
  const items = search.tutte
    ? delleApp
    : importanti.map((i) => ({ ...i, distinct: i.priority_distinct ?? i.distinct }));
  const n = (s: StatoIntervento) => items.filter((i) => i.state === s).reduce((a, i) => a + i.distinct, 0);
  // Una riga può rappresentare riscontri già contati altrove: resta consultabile anche con distinct=0.
  const stati = STATI.filter(
    (s) =>
      items.some((i) => i.state === s) && (view === "work" || (view === "release" ? s === "ready" : s === "decided")),
  );
  const totale = items.reduce((a, i) => a + i.distinct, 0);
  // Vulnerabilità da correggere (non righe): lo stesso conto di «Da fare».
  const daFare = n("todo");
  const minori = delleApp.length - importanti.length;
  return (
    <Pannello
      title={tr("pannelli.vulnerabilita")}
      testid="pannello-vulnerabilita"
      actions={
        <Link to="/devsecops/vulnerabilita/prepara" className="btn no-underline" data-testid="vai-prepara">
          {tr("prepara.link")}
        </Link>
      }
    >
      <div className="flex flex-col gap-4">
        {d && (
          <p className="m-0 max-w-[72ch] text-[16px] text-muted" data-testid="interventi-riepilogo">
            {items.length === 0 ? (
              <>
                {minori > 0 ? tr("pannelli.vul.nessuna_grave") : tr("pannelli.vul.vuoto")}
                {delleApp.length === 0 && !d.operations?.installs.length && !search.app && (
                  <>
                    {" "}
                    <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
                  </>
                )}
              </>
            ) : (
              <>
                <b className="text-fg">
                  {tr("pannelli.vul.segnalazioni", { count: totale })}, {tr("pannelli.vul.da_fare", { count: daFare })}.
                </b>
                {n("ready") > 0 && <> {tr("cveOps.waiting", { n: n("ready") })}</>}
                {!search.tutte && !search.app && (d.unowned?.open ?? 0) > 0 && (
                  <> {tr("pannelli.vul.senza_responsabile", { count: d.unowned!.open })}</>
                )}
                {minori > 0 && !search.tutte && <> {tr("pannelli.vul.nascoste", { count: minori })}</>}
              </>
            )}
          </p>
        )}
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          {(apps.length > 1 || search.app) && (
            <label className="flex min-w-0 flex-col gap-1 text-[13px] text-muted">
              {tr("pannelli.col.applicazione")}
              <Select
                className="field py-1.5 text-fg"
                value={search.app ?? ""}
                onChange={(e) => onSearch({ ...search, app: e.target.value || undefined })}
              >
                <option value="">{tr("governance.vulnerabilities.tutte_le_applicazioni")}</option>
                {search.app && !apps.some(([k]) => k === search.app) && (
                  <option value={search.app}>{search.app}</option>
                )}
                {apps.map(([k, name]) => (
                  <option key={k} value={k}>
                    {name}
                  </option>
                ))}
              </Select>
            </label>
          )}
          <FiltroOrigine origine={origine} setOrigine={setOrigine} />
          <label className="flex items-center gap-2 pb-1.5 text-[13.5px]">
            <input
              type="checkbox"
              checked={!!search.tutte}
              onChange={(e) => onSearch({ ...search, tutte: e.target.checked || undefined })}
            />
            {tr("pannelli.vul.anche_minori")}
          </label>
        </div>
        {!!items.length && (
          <span className="text-[13px] text-muted">
            {tr("cveOps.counts")} {!search.tutte && tr("cveOps.priority")}
          </span>
        )}
      </div>
      {d?.truncated && <p className="m-0 text-[13.5px] text-flag">{tr("pannelli.troncato")}</p>}
      {d && <ExposureBlock key={JSON.stringify([search.app, origine])} application={search.app} origin={origine} />}
      {d?.operations && (
        <OperationalCycle key={JSON.stringify([search.app, origine])} data={d.operations} app={search.app} />
      )}
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      <div className="flex flex-col gap-2 text-[13.5px] text-muted">
        <nav
          aria-label={tr("pannelli.vul.altro")}
          className="flex flex-wrap gap-x-5 gap-y-1.5"
          data-testid="vulnerabilita-altro"
        >
          <Link to="/devsecops/vulnerabilita" search={{ vista: "elenco" }}>
            {tr("pannelli.vul.vai.elenco")}
          </Link>
          <Link to="/devsecops/vulnerabilita" search={{ vista: "cve" }}>
            {tr("pannelli.vul.vai.cve")}
          </Link>
          <Link to="/devsecops/vulnerabilita" search={{ vista: "correzioni" }}>
            {tr("pannelli.vul.vai.correzioni")}
          </Link>
          <Link to="/devsecops/vulnerabilita" search={{ vista: "eccezioni" }}>
            {tr("pannelli.vul.vai.eccezioni")}
          </Link>
          <Link to="/devsecops/vulnerabilita" search={{ vista: "campagne" }}>
            {tr("pannelli.vul.vai.campagne")}
          </Link>
          {!only && (
            <Link to="/devsecops/vulnerabilita" search={{ vista: "operazioni" }}>
              {tr("pannelli.vul.vai.operazioni")}
            </Link>
          )}
        </nav>
        <p className="m-0 max-w-[100ch] text-[12.5px]">{tr("cveOps.navigation")}</p>
      </div>
      {items.length > 0 && (
        <div className="flex flex-col gap-2" data-testid="viste-interventi">
          <div className="flex flex-wrap gap-2">
            {(["work", "release", "decisions"] as const).map((v) => (
              <button
                type="button"
                className={view === v ? "btn btn-primary min-h-11" : "btn min-h-11"}
                aria-pressed={view === v}
                key={v}
                onClick={() => setView(v)}
              >
                {v === "work"
                  ? tr("pannelli.qa.allWork")
                  : v === "release"
                    ? tr("pannelli.qa.waitRelease")
                    : tr("pannelli.qa.decisions")}
              </button>
            ))}
            <Link
              className="inline-flex min-h-11 items-center"
              to="/devsecops/ambienti"
              search={{ app: search.app, tipo: "tutti" }}
            >
              {tr("pannelli.qa.compareEnv")}
            </Link>
          </div>
          <p className="m-0 max-w-[86ch] text-[13.5px] text-muted">
            {tr("cveOps.groups", { n: items.filter((i) => stati.includes(i.state)).length, total: items.length })}{" "}
            {view === "decisions"
              ? tr("pannelli.qa.decisionScope")
              : view === "release"
                ? tr("pannelli.qa.readyScope")
                : tr("pannelli.qa.workScope")}
          </p>
          {stati.length === 0 && <span role="status">{tr("pannelli.qa.noneInView")}</span>}
        </div>
      )}
      {stati.length > 0 && view === "work" && (
        <div className="flex flex-col gap-2.5">
          <div
            className="flex h-4 max-w-[760px] gap-[3px]"
            role="img"
            aria-label={stati.map((s) => `${TITOLO[s]()}: ${n(s)}`).join(", ")}
          >
            {stati.map((s) => (
              <span key={s} className={`min-w-1 ${COLORE[s]}`} style={{ flex: n(s) }} />
            ))}
          </div>
          <ul className="m-0 flex list-none flex-wrap gap-x-6 gap-y-1 p-0">
            {stati.map((s) => (
              <li key={s} className="inline-flex items-baseline gap-1.5">
                <a href={"#stato-" + s} className="inline-flex min-h-11 items-center gap-1.5 underline">
                  <span aria-hidden="true" className={`inline-block size-2.5 ${COLORE[s]}`} />
                  <b className="tabular">{n(s)}</b>{" "}
                  {s === "ready" ? tr("cveOps.readyShort") : tr(`pannelli.vul.legenda.${s}`, { count: n(s) })}
                </a>
              </li>
            ))}
          </ul>
        </div>
      )}
      {stati.map((s) => {
        const tutti = items.filter((i) => i.state === s);
        const vista = intere.includes(s) ? tutti : tutti.slice(0, PRIME);
        return (
          <div key={s} id={"stato-" + s} className="min-w-0 scroll-mt-24">
            <Sezione title={TITOLO[s]()} note={NOTA[s]()}>
              {tutti.length > 0 && (
                <span className="text-[12.5px] text-muted">
                  {tr("pannelli.vul.perimetro", {
                    shown: vista.length,
                    groups: tutti.length,
                    n: tutti.reduce((sum, i) => sum + i.distinct, 0),
                  })}
                </span>
              )}
              <Righe stato={s} items={vista} />
              {tutti.length > vista.length && (
                <button
                  type="button"
                  className="btn mt-3 self-start py-1.5"
                  onClick={() => setIntere((l) => [...l, s])}
                >
                  {tr("pannelli.vul.mostra_altri", { count: tutti.length - vista.length })}
                </button>
              )}
            </Sezione>
          </div>
        );
      })}
    </Pannello>
  );
}
