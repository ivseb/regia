import { ExposureBlock } from "./ExposureBlock";
// DevSecOps, «Vulnerabilità» (/devsecops/vulnerabilities): per intervento, cioè per cosa da fare, non per
// singola segnalazione (internal/modules/devsecops/remedy/interventions.go). Ogni vulnerabilità sta in un posto solo:
// da fare, già corretta e in attesa del rilascio, senza correzione, decisa. L'elenco delle singole CVE, le
// correzioni, le eccezioni e le campagne si aprono da qui (pages/vulnerabilities/Vulnerabilities.tsx).
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { SourceFilter, useSource } from "../../components/environments";
import { tr } from "../../i18n/core";
import { panelsApi, type Intervento, type InterventionStatus } from "../../api/panelsApi";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { AssignFinding } from "./Assign";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { OperationalCycle } from "../vulnerabilities/OperationalCycle";
import { sampleDeadline, scheduleConflict } from "../vulnerabilities/vulnOperations";
import { dataOra, SevBadge } from "../vulnerabilities/parts";
import { isKind, KindFilter, placeText, Validity } from "../vulnerabilities/FindingKind";
import { Apri, Azione, ServiceName, Panel, Sezione, giorno, gravi } from "./parts";

export const STATI: InterventionStatus[] = ["todo", "ready", "nofix", "decided"];
const TITOLO: Record<InterventionStatus, () => string> = {
  todo: () => tr("panels.vul.todo"),
  ready: () => tr("cveOps.ready"),
  nofix: () => tr("panels.vul.nofix"),
  decided: () => tr("panels.vul.decided"),
};
const NOTA: Record<InterventionStatus, () => string> = {
  todo: () => tr("panels.vul.todo.nota"),
  ready: () => tr("cveOps.readyNote"),
  nofix: () => tr("panels.vul.nofix.nota"),
  decided: () => tr("panels.vul.decided.nota"),
};
const COLORE: Record<InterventionStatus, string> = {
  todo: "bg-danger",
  ready: "bg-accent",
  nofix: "bg-flag",
  decided: "bg-muted",
};
const TIPO: Record<Intervento["kind"], () => string> = {
  library: () => tr("panels.vul.tipo.library"),
  image: () => tr("panels.vul.tipo.image"),
  vendor: () => tr("panels.vul.tipo.vendor"),
  version: () => tr("panels.vul.tipo.version"),
  secret: () => tr("panels.vul.tipo.secret"),
  code: () => tr("panels.vul.tipo.code"),
  config: () => tr("panels.vul.tipo.config"),
  license: () => tr("panels.vul.tipo.license"),
  manual: () => tr("panels.vul.tipo.manual"),
  decision: () => tr("panels.vul.tipo.library"),
};
// i18n-ok: nomi di prodotti.
const MOTORE: Record<string, string> = { renovate: "Renovate", dependabot: "Dependabot" };

/** Che cosa c'è da fare, in poche parole. */
export function interventionTitle(i: Intervento): string {
  switch (i.kind) {
    case "image":
      if (i.image) return tr("vulnerabilities.kind.base_image.update", { image: i.image });
      return tr(i.state === "nofix" ? "panels.vul.image_without" : "panels.vul.rebuild");
    case "vendor":
      return i.target
        ? tr("panels.vul.install", { version: i.target })
        : tr("panels.vul.prodotto", { version: i.current });
    case "version":
      return tr("panels.vul.versione", { version: i.target });
    case "library":
      return i.target
        ? `${i.package}, ${i.current ? `${i.current} → ` : ""}${i.target}`
        : `${i.package} ${i.current}`.trim();
    case "decision":
      return i.package || i.title;
    case "secret":
      return i.test ? tr("vulnerabilities.kind.test.title", { count: i.count }) : i.title || i.package;
    default:
      return i.title || i.package;
  }
}

/** Chi lo sta già facendo, o perché non si muove. */
export function interventionDetail(i: Intervento): string {
  if (i.state === "ready") {
    return [
      i.where.length > 0 ? tr("panels.vul.runs_in", { envs: i.where.join(", ") }) : "",
      i.release_title && i.release_title !== `${i.service} ${i.target}`
        ? tr("panels.vul.with_release", { title: i.release_title })
        : "",
      i.planned_for ? tr("panels.previsto", { day: giorno(i.planned_for) }) : "",
    ]
      .filter(Boolean)
      .join(". ");
  }
  if (i.state === "decided")
    return [i.decision, i.until ? tr("panels.vul.until_date", { day: giorno(i.until) }) : ""]
      .filter(Boolean)
      .join(". ");
  if (i.count > 1 && i.places?.length)
    return [tr("vulnerabilities.kind.places", { count: i.count }), i.in_progress ? tr("panels.vul.in_work") : ""]
      .filter(Boolean)
      .join(". ");
  if (i.file) return tr("panels.vul.file", { file: i.line > 0 ? `${i.file}:${i.line}` : i.file });
  const out: string[] = [];
  const u = i.update;
  if (u) {
    const chi = MOTORE[u.engine] ?? tr("panels.dev.other_tool");
    if (u.state === "open")
      out.push(
        u.failed
          ? tr("panels.vul.proposal_stalled", { chi, ref: u.ref, count: u.days })
          : tr("panels.vul.proposal_open", { chi, ref: u.ref }),
      );
    else
      out.push(
        u.packages > 1
          ? tr("panels.vul.in_group_queue", { chi, count: u.packages })
          : tr("panels.vul.in_coda", { chi }),
      );
  } else if (i.kind === "library" && i.target) {
    out.push(
      i.path?.kind === "transitive" && i.path.via?.length
        ? tr("panels.vul.carried_by", { via: i.path.via[0] })
        : tr("panels.vul.none_proposes"),
    );
  } else if (i.image) {
    if (i.image_files?.length)
      out.push(tr("vulnerabilities.kind.base_image.files", { files: i.image_files.join(", ") }));
    out.push(tr("vulnerabilities.kind.base_image.fixes", { count: i.image_fixes ?? 0 }));
  } else if (i.kind === "image")
    out.push(tr(i.state === "nofix" ? "panels.vul.image_without.p" : "panels.dec.rebuild.p"));
  else if (i.kind === "vendor") out.push(i.target ? tr("panels.dec.third") : tr("panels.vul.no_version"));
  if (i.in_progress) out.push(tr("panels.vul.in_work"));
  return out.join(". ");
}

export function DoIntervention({ i }: { i: Intervento }): ReactNode {
  const me = useMe().data;
  const only = !featureOn(me, i.state === "ready" ? "releases" : "operations");
  const assegna = i.finding_ids.length ? <AssignFinding ids={i.finding_ids} /> : null;
  if (i.state === "decided") return null;
  if (only || i.state === "nofix") return assegna;
  if (i.state === "ready")
    return i.release ? (
      <Link to="/releases" search={{ release: i.release }} className="btn py-1.5 no-underline">
        {tr("panels.vai.releases")}
      </Link>
    ) : (
      assegna
    );
  if (i.state !== "todo" || i.in_progress) return null;

  if (i.update?.state === "pending_approval")
    return (
      <Azione
        r={{ kind: "renovate", service: i.service_id, update: i.update.id }}
        otherwise={assegna}
        label={tr("panels.vul.chiedi")}
      />
    );
  if (i.update?.url) return <Apri url={i.update.url} label={tr("panels.vul.open_proposal")} />;
  if (i.kind === "image") return <Azione r={{ kind: "rebuild_image", service: i.service_id }} otherwise={assegna} />;
  if (i.kind === "library" && i.target && i.finding_ids[0])
    return <Azione r={{ kind: "prepare_fix", service: i.service_id, finding: i.finding_ids[0] }} otherwise={assegna} />;
  return assegna;
}

/** Per un segreto se funziona ancora e che cosa farne; per ciò che sta nel codice, i punti da correggere. */
function CodeWork({ i }: { i: Intervento }) {
  const v = i.validity === "valid" || i.validity === "invalid" ? i.validity : "unknown";
  const places = i.places ?? [];
  const told = places.some((p) => p.expected || p.actual);
  return (
    <>
      {i.kind === "secret" && (
        <span className="block text-[13.5px]" data-testid="segreto-che-fare">
          {!i.test && <Validity v={v} />}{" "}
          {tr(i.test ? "vulnerabilities.kind.test.do" : `vulnerabilities.validity.${v}.do`)}
        </span>
      )}
      {(places.length > 1 || told) && (
        <details className="text-[13.5px]">
          <summary className="cursor-pointer text-muted">{tr("vulnerabilities.kind.where")}</summary>
          <ul className="m-0 mt-1 flex list-none flex-col gap-1.5 p-0">
            {places.map((p) => (
              <li key={p.id} className="[overflow-wrap:anywhere]">
                <span className="font-mono text-[12.5px]">{placeText(p)}</span>
                {p.expected && (
                  <span className="block text-muted">
                    {tr("vulnerabilities.kind.expected")}: {p.expected}
                  </span>
                )}
                {p.actual && (
                  <span className="block text-muted">
                    {tr("vulnerabilities.kind.actual")}: {p.actual}
                  </span>
                )}
              </li>
            ))}
            {i.count > places.length && (
              <li className="text-muted">
                {tr("vulnerabilities.kind.places.more", { count: i.count - places.length })}
              </li>
            )}
          </ul>
        </details>
      )}
      {(i.count > 1 || i.kind === "secret") && (
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "list", category: i.kind, q: i.service }}
          className="block w-fit text-[13.5px]"
        >
          {tr(i.test ? "vulnerabilities.kind.open.test" : "vulnerabilities.kind.open")}
        </Link>
      )}
    </>
  );
}

const IN_CODE = ["secret", "code", "config", "license"];

function Rows({ stato, items }: { stato: InterventionStatus; items: Intervento[] }) {
  const only = !featureOn(useMe().data, "releases");
  const howMany = stato === "nofix" || stato === "decided" ? tr("panels.vul.col.howMany") : tr("panels.vul.col.chiude");
  return (
    <table className="tab-schede" data-testid={`interventi-${stato}`}>
      <thead>
        <tr>
          <th scope="col" className="w-[38%]">
            {tr(
              stato === "ready"
                ? "panels.vul.col.dove"
                : stato === "todo"
                  ? "panels.vul.col.intervento"
                  : "panels.vul.col.che",
            )}
          </th>
          <th scope="col">{tr("panels.col.applicazione")}</th>
          <th scope="col">{tr("panels.vul.col.tipo")}</th>
          <th scope="col">{howMany}</th>
          <th scope="col">{tr("panels.col.scadenza")}</th>
          <th scope="col">
            <span className="sr-only">{tr("panels.col.azione")}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {items.map((i) => {
          const det = interventionDetail(i);
          const cve = IN_CODE.includes(i.kind) ? [] : i.cves;
          return (
            <tr key={i.id} data-testid="intervento" data-tipo={i.kind}>
              <td className="intera">
                <b className="[overflow-wrap:anywhere]">{interventionTitle(i)}</b>
                {i.kev && (
                  <span className="ml-2 text-[13px] font-semibold text-danger" title={tr("vulnerabilities.kev.title")}>
                    {tr("vulnerabilities.kev.label")}
                  </span>
                )}
                {det && <span className="block text-[13.5px] text-muted [overflow-wrap:anywhere]">{det}</span>}
                {IN_CODE.includes(i.kind) && <CodeWork i={i} />}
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
                    {i.jump === "major" && <span className="text-flag">{tr("panels.vul.important")} </span>}
                    {i.notes && (
                      <a href={i.notes.url} target="_blank" rel="noreferrer">
                        {tr("panels.vul.note_rilascio")}
                      </a>
                    )}
                  </span>
                )}
                {cve.length > 0 && (
                  <details className="text-[13.5px]">
                    <summary className="cursor-pointer text-muted">
                      {tr("panels.vul.quali", { count: i.cve_count })}
                    </summary>
                    <span className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 font-mono text-[12.5px]">
                      {cve.map((c) => (
                        <Link key={c} to="/devsecops/vulnerabilities" search={{ view: "cve", cve: c }}>
                          {c}
                        </Link>
                      ))}
                      {i.cve_count > cve.length && (
                        <span className="font-sans text-muted">
                          {tr("panels.and_others", { count: i.cve_count - cve.length })}
                        </span>
                      )}
                    </span>
                  </details>
                )}
              </td>
              <td data-l={tr("panels.col.applicazione")}>
                <div>
                  <ServiceName name={i.service} app={i.application_ref} title={i.application} origin={i.origin} />
                  {(i.assignees?.length || i.team) && (
                    <span className="block text-[13px] text-muted">{i.assignees?.join(", ") || i.team}</span>
                  )}
                  {i.supplier && <span className="block text-[13px] text-muted">{i.supplier}</span>}
                </div>
              </td>
              <td className="corta" data-l={tr("panels.vul.col.tipo")}>
                {TIPO[i.kind]()}
              </td>
              <td data-l={howMany}>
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
              <td data-l={tr("panels.col.scadenza")}>
                {i.due_at && i.state !== "decided" ? (
                  <span className={i.overdue ? "font-semibold text-danger" : ""}>
                    {i.overdue ? tr("panels.scaduta", { day: dataOra(i.due_at) }) : dataOra(i.due_at)}
                  </span>
                ) : (
                  <span className="text-muted">{i.until ? giorno(i.until) : tr("panels.nessuna")}</span>
                )}
                {i.critical_since && (
                  <span className="block text-[12.5px] text-muted">
                    {tr("cveOps.sample", { day: dataOra(new Date(sampleDeadline(i.critical_since)).toISOString()) })}
                  </span>
                )}
              </td>
              <td className="fai">
                <DoIntervention i={i} />
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

const PRIME = 40;

export type InterventionsSearch = {
  app?: string;
  all?: boolean;
  category?: string;
  exposure?: "open";
  mine?: boolean;
  unowned?: boolean;
};
/** Le righe di un tipo: librerie, prodotti di terzi e versioni nuove parlano tutte di librerie. */
const ofKind = (i: Intervento, k: string) =>
  !k || i.kind === k || (k === "library" && !IN_CODE.includes(i.kind) && i.kind !== "image" && i.kind !== "manual");

export function InterventiPage({
  search,
  onSearch,
}: {
  search: InterventionsSearch;
  onSearch: (s: InterventionsSearch) => void;
}) {
  const only = !featureOn(useMe().data, "operations");
  const { origine, setSource } = useSource({
    chiave: "regia.vulnerabilita.origine",
    soloPagina: !!(search.app || search.exposure || search.unowned),
  });
  const [view, setView] = useState<"work" | "release" | "decisions">("work");
  const [intere, setIntere] = useState<InterventionStatus[]>([]);
  // L'elenco intero serve anche alla scelta dell'applicazione: i filtri si applicano qui.
  const q = useQuery({
    queryKey: ["pannelli", "interventi", origine],
    queryFn: () => panelsApi.interventi({ origin: origine || undefined }),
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
  const kind = isKind(search.category) ? search.category : "";
  const ofApps = (d?.items ?? []).filter((i) => (!search.app || i.application_ref === search.app) && ofKind(i, kind));
  const narrowed = !!(search.app || kind || origine || search.unowned);
  // Di partenza critiche e alte, più i rilievi del codice: le altre si vedono se si chiedono.
  const importantOnes = ofApps.filter((i) => i.important);
  const items = search.unowned
    ? ofApps.filter((i) => i.unowned > 0).map((i) => ({ ...i, distinct: i.unowned_distinct }))
    : search.all
      ? ofApps
      : importantOnes.map((i) => ({ ...i, distinct: i.priority_distinct ?? i.distinct }));
  const n = (s: InterventionStatus) => items.filter((i) => i.state === s).reduce((a, i) => a + i.distinct, 0);
  // Una riga può rappresentare riscontri già contati altrove: resta consultabile anche con distinct=0.
  const stati = STATI.filter(
    (s) =>
      items.some((i) => i.state === s) && (view === "work" || (view === "release" ? s === "ready" : s === "decided")),
  );
  const totale = items.reduce((a, i) => a + i.distinct, 0);
  // Vulnerabilità da correggere (non righe): lo stesso conto di «Da fare».
  const daFare = n("todo");
  const minori = search.all || search.unowned ? 0 : ofApps.length - importantOnes.length;
  // Nessuna vulnerabilità né installazione, e nessun filtro scelto: non c'è niente da filtrare né da esporre.
  const nothing = !!d && d.items.length === 0 && !d.operations?.installs.length && !narrowed && !search.all;
  return (
    <Panel
      title={tr("panels.vulnerabilita")}
      testid="pannello-vulnerabilita"
      actions={
        <Link to="/devsecops/vulnerabilities/prepare" className="btn no-underline" data-testid="vai-prepara">
          {tr("prepare.link")}
        </Link>
      }
    >
      <div className="flex flex-col gap-4">
        {d && (
          <p className="m-0 max-w-[72ch] text-[16px] text-muted" data-testid="interventi-riepilogo">
            {items.length === 0 ? (
              <>
                {minori > 0
                  ? tr("panels.vul.none_severe")
                  : tr(narrowed ? "panels.vul.none_filtered" : "panels.vul.vuoto")}
                {ofApps.length === 0 && !d.operations?.installs.length && !narrowed && (
                  <>
                    {" "}
                    <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
                  </>
                )}
              </>
            ) : (
              <>
                <b className="text-fg">
                  {tr("panels.vul.reports", { count: totale })}, {tr("panels.vul.da_fare", { count: daFare })}.
                </b>
                {n("ready") > 0 && <> {tr("cveOps.waiting", { n: n("ready") })}</>}
                {!search.all && !search.app && !search.unowned && (d.unowned?.open ?? 0) > 0 && (
                  <> {tr("panels.vul.no_owner", { count: d.unowned!.open })}</>
                )}
                {minori > 0 && <> {tr("panels.vul.hidden", { count: minori })}</>}
              </>
            )}
          </p>
        )}
        {!nothing && (
          <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
            {(apps.length > 1 || search.app) && (
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label text-muted">{tr("panels.col.applicazione")}</span>
                <Select
                  className="field py-1.5"
                  value={search.app ?? ""}
                  onChange={(e) => onSearch({ ...search, app: e.target.value || undefined })}
                >
                  <option value="">{tr("governance.vulnerabilities.all_applications")}</option>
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
            <KindFilter value={kind} onChange={(k) => onSearch({ ...search, category: k || undefined })} />
            <SourceFilter origine={origine} setSource={setSource} />
            <label className="flex items-center gap-2 pb-1.5 text-[13.5px]">
              <input
                type="checkbox"
                checked={!!search.all}
                onChange={(e) => onSearch({ ...search, all: e.target.checked || undefined })}
              />
              {tr("panels.vul.also_minor")}
            </label>
            {(search.unowned || (d?.unowned?.open ?? 0) > 0) && (
              <label className="flex items-center gap-2 pb-1.5 text-[13.5px]">
                <input
                  type="checkbox"
                  checked={!!search.unowned}
                  onChange={(e) => onSearch({ ...search, unowned: e.target.checked || undefined })}
                />
                {tr("panels.vul.only_unowned")}
              </label>
            )}
          </div>
        )}
        {!!items.length && (
          <span className="text-[13px] text-muted">
            {tr("cveOps.counts")} {!search.all && tr("cveOps.priority")}
          </span>
        )}
      </div>
      {d && (!nothing || search.exposure) && (
        <ExposureBlock
          key={JSON.stringify([search.app, origine, search.mine])}
          application={search.app}
          origin={origine}
          opened={search.exposure}
          mine={search.mine}
          onAll={() => onSearch({ ...search, mine: undefined })}
        />
      )}
      {d?.operations && !nothing && (
        <OperationalCycle key={JSON.stringify([search.app, origine])} data={d.operations} app={search.app} />
      )}
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      <div className="flex flex-col gap-2 text-[13.5px] text-muted">
        <nav
          aria-label={tr("panels.vul.altro")}
          className="flex flex-wrap gap-x-5 gap-y-1.5"
          data-testid="vulnerabilita-altro"
        >
          <Link to="/devsecops/vulnerabilities" search={{ view: "list" }}>
            {tr("panels.vul.vai.elenco")}
          </Link>
          <Link to="/devsecops/vulnerabilities" search={{ view: "cve" }}>
            {tr("panels.vul.vai.cve")}
          </Link>
          <Link to="/devsecops/vulnerabilities" search={{ view: "fixes" }}>
            {tr("panels.vul.vai.fixes")}
          </Link>
          <Link to="/devsecops/vulnerabilities" search={{ view: "exceptions" }}>
            {tr("panels.vul.vai.exceptions")}
          </Link>
          <Link to="/devsecops/vulnerabilities" search={{ view: "campaigns" }}>
            {tr("panels.vul.vai.campagne")}
          </Link>
          {!only && (
            <Link to="/devsecops/vulnerabilities" search={{ view: "operations" }}>
              {tr("panels.vul.vai.operazioni")}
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
                  ? tr("panels.qa.allWork")
                  : v === "release"
                    ? tr("panels.qa.waitRelease")
                    : tr("panels.qa.decisions")}
              </button>
            ))}
            <Link
              className="inline-flex min-h-11 items-center"
              to="/devsecops/environments"
              search={{ app: search.app, kind: "all" }}
            >
              {tr("panels.qa.compareEnv")}
            </Link>
          </div>
          <p className="m-0 max-w-[86ch] text-[13.5px] text-muted">
            {tr("cveOps.groups", { n: items.filter((i) => stati.includes(i.state)).length, total: items.length })}{" "}
            {view === "decisions"
              ? tr("panels.qa.decisionScope")
              : view === "release"
                ? tr("panels.qa.readyScope")
                : tr("panels.qa.workScope")}
          </p>
          {stati.length === 0 && <span role="status">{tr("panels.qa.noneInView")}</span>}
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
                  {s === "ready" ? tr("cveOps.readyShort") : tr(`panels.vul.legenda.${s}`, { count: n(s) })}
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
                  {tr("panels.vul.perimetro", {
                    shown: vista.length,
                    groups: tutti.length,
                    n: tutti.reduce((sum, i) => sum + i.distinct, 0),
                  })}
                </span>
              )}
              <Rows stato={s} items={vista} />
              {tutti.length > vista.length && (
                <button
                  type="button"
                  className="btn mt-3 self-start py-1.5"
                  onClick={() => setIntere((l) => [...l, s])}
                >
                  {tr("panels.vul.show_more", { count: tutti.length - vista.length })}
                </button>
              )}
            </Sezione>
          </div>
        );
      })}
    </Panel>
  );
}
