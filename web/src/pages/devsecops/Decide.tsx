import { Priority } from "./Presidio";
// DevSecOps, «Da decidere» (/devsecops): l'ingresso. Solo ciò che chiede una decisione a qualcuno,
// una riga per servizio e motivo (internal/modules/devsecops/remedy/decisions.go). Chi non chiede niente non
// compare. I codici del server diventano frasi qui sotto, in `racconta`.
import { usePages } from "../../components/Pages";
import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { panelsApi, type Decisione } from "../../api/panelsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { AssignFinding } from "./Assign";
import { Apri, Azione, ServiceName, Panel, Scelta, Sezione, giorno, gravi } from "./parts";
import { environmentName } from "../../components/environments";
import { byGroup, inGroups } from "./decideGroups";

type Gruppo = "urgenza" | "prodotto" | "responsabile" | "fornitore";

/** Che cosa succede e perché conta, a parole. */
export function racconta(d: Decisione): { che: string; why: string } {
  const thirdParty = tr("panels.dec.third");
  switch (d.code) {
    case "kev":
      return {
        che: tr("panels.dec.kev"),
        why: [tr("panels.dec.kev.p", { count: d.n }), d.origin === "third_party" ? thirdParty : ""]
          .filter(Boolean)
          .join(" "),
      };
    case "late_release":
      return {
        che: tr("panels.dec.late_release", { due: giorno(d.due_at), planned: giorno(d.planned_for) }),
        why: tr("panels.dec.late_release.p", { count: d.n, version: d.version }),
      };
    case "waiting":
      return {
        che: d.current
          ? tr("panels.dec.waiting", { version: d.version, env: environmentName(d.environment), current: d.current })
          : tr("panels.dec.waiting.vuoto", { version: d.version, env: environmentName(d.environment) }),
        why: [
          d.name && `${d.name}.`,
          gravi(d.critical, d.high) && tr("panels.dec.waiting.p", { gravi: gravi(d.critical, d.high) }),
        ]
          .filter(Boolean)
          .join(" "),
      };
    case "hotfix":
      return { che: tr("panels.dec.hotfix"), why: tr("panels.dec.hotfix.p", { branch: d.name }) };
    case "secret":
      return { che: tr("panels.dec.secret"), why: tr("panels.dec.secret.p", { name: d.name }) };
    case "live_secret":
      return { che: tr("panels.dec.live_secret", { count: d.n }), why: tr("panels.dec.secret.p", { name: d.name }) };
    case "vendor":
      return {
        che: d.version
          ? tr("panels.dec.vendor", { version: d.version, count: d.n })
          : tr("panels.dec.vendor.senza", { count: d.n }),
        why: thirdParty,
      };
    case "due":
      return {
        che: d.n === 1 && d.name ? d.name : tr("panels.dec.due", { count: d.n }),
        why: tr(d.n === 1 ? "panels.dec.due.p1" : "panels.dec.due.p"),
      };
    case "rebuild":
      return {
        che: d.name
          ? tr("panels.dec.rebuild.image", { name: d.name, count: d.n })
          : tr("panels.dec.rebuild", { count: d.n }),
        why: tr("panels.dec.rebuild.p"),
      };
    case "updates":
      return d.n === 1
        ? {
            che: tr("panels.dec.updates.uno", { name: d.name, from: d.current, to: d.version, count: d.count }),
            why: d.action ? tr("panels.dec.updates.coda") : tr("panels.dec.updates.ask"),
          }
        : { che: tr("panels.dec.updates", { n: d.n, count: d.count }), why: gravi(d.critical, d.high) };
    case "release":
      return {
        che: tr("panels.dec.release", { name: d.name, count: d.n }),
        why: d.count > 0 ? tr("panels.dec.release.p", { count: d.count }) : "",
      };
    case "failed":
      return {
        che: d.name
          ? tr("panels.dec.failed", { branch: d.branch ?? "", stage: d.name })
          : tr("panels.dec.failed.senza", { branch: d.branch ?? "" }),
        why: tr("panels.dec.failed.p"),
      };
    case "blocked":
      return {
        che: tr("panels.dec.blocked", { count: d.n }),
        why: d.count > 0 ? tr("panels.dec.blocked.p", { count: d.count }) : "",
      };
    case "never_ran":
      return { che: tr("panels.dec.never_ran", { count: d.n }), why: tr("panels.dec.never_ran.p") };
    case "ready":
      return { che: tr("panels.dec.ready", { count: d.n }), why: "" };
    case "new_vulns":
      return {
        che: tr("panels.dec.new_vulns", { branch: d.name, count: d.n }),
        why: tr("panels.dec.new_vulns.p"),
      };
    case "unmerged":
      return {
        che: tr("panels.dec.unmerged", { version: d.version, branch: d.name }),
        why: d.n > 0 ? tr("panels.dec.unmerged.p", { count: d.n }) : "",
      };
    case "temporary":
      return {
        che: tr("panels.dec.temporary", { name: d.name }),
        why: d.days > 0 ? tr("panels.dec.temporary.p", { count: d.days }) : "",
      };
    case "never_scanned":
      return d.environment
        ? {
            che: tr("panels.dec.never_scanned", { env: environmentName(d.environment), version: d.version }),
            why: tr("panels.dec.never_scanned.p"),
          }
        : {
            che: tr("panels.dec.never_scanned.ramo", { branch: d.branch ?? "" }),
            why: tr("panels.dec.never_scanned.p"),
          };
    case "degraded":
      return {
        che: tr("panels.dec.degraded", { env: environmentName(d.environment) }),
        why: tr("panels.dec.degraded.p", { version: d.version }),
      };
  }
}

/** Entro quando, o da quando. */
function scadenza(d: Decisione): string {
  if (d.due_at)
    return new Date(d.due_at).getTime() < Date.now()
      ? tr("panels.scaduta", { day: giorno(d.due_at) })
      : tr("panels.within", { day: giorno(d.due_at) });
  if (d.planned_for) return tr("panels.previsto", { day: giorno(d.planned_for) });
  return d.since
    ? tr("panels.dal", { day: giorno(d.since) })
    : d.days > 0
      ? tr("panels.from_days", { count: d.days })
      : "";
}

/** Il rimando al pannello che ha il dettaglio, già filtrato sull'applicazione. */
export function GoToPanel({
  d,
  primary,
}: {
  d: Pick<Decisione, "panel" | "application_ref" | "release">;
  primary?: boolean;
}) {
  const cls = `btn py-1.5 no-underline ${primary ? "btn-primary" : ""}`;
  const app = d.application_ref ?? undefined;
  switch (d.panel) {
    case "development":
      return (
        <Link to="/devsecops/development" search={{ app }} className={cls}>
          {tr("panels.vai.development")}
        </Link>
      );
    case "releases":
      return (
        <Link to="/releases" search={{ release: d.release || undefined }} className={cls}>
          {tr("panels.vai.releases")}
        </Link>
      );
    case "environments":
      return (
        <Link to="/devsecops/environments" search={{ app }} className={cls}>
          {tr("panels.vai.environments")}
        </Link>
      );
    default:
      return (
        <Link to="/devsecops/vulnerabilities" search={{ app }} className={cls}>
          {tr("panels.vai.vulnerabilities")}
        </Link>
      );
  }
}

function Fai({ d, primary }: { d: Decisione; primary: boolean }): ReactNode {
  const vai =
    d.panel === "development" && d.url && !d.action ? <Apri url={d.url} /> : <GoToPanel d={d} primary={primary} />;
  if (!d.action) return vai;
  if (d.action === "assign")
    return d.finding ? <AssignFinding id={d.finding} primary={primary} otherwise={vai} /> : vai;
  return (
    <Azione
      primary={primary}
      otherwise={vai}
      r={{
        kind: d.action,
        service: d.service_id,
        update: d.update,
        branch: d.action === "rerun" || d.action === "rescan" ? d.branch : undefined,
        environment: d.environment_id,
      }}
    />
  );
}

/** Il nome del gruppo di una voce. */
function groupName(x: Decisione, per: Gruppo): string {
  if (per === "prodotto") return x.application ?? x.service;
  if (per === "responsabile") return x.team ?? tr("panels.dec.no_team");
  return x.supplier ?? (x.origin === "third_party" ? tr("environments.origine.third_party") : tr("panels.dec.interno"));
}

export function DeciderePage() {
  const [per, setPer] = useState<Gruppo>("urgenza");
  const [mine, setMine] = useState(false);
  const [filter, setFilter] = useState("");
  const q = useQuery({
    queryKey: ["pannelli", "decisioni", mine],
    queryFn: () => panelsApi.decisioni({ mine }),
    placeholderData: keepPreviousData,
  });
  const d = q.data;
  const query = filter.trim().toLocaleLowerCase();
  const found = (d?.items ?? []).filter((x) =>
    [x.application, x.service, x.team, x.supplier].join(" ").toLocaleLowerCase().includes(query),
  );
  // L'ordine per gruppo viene prima del taglio in pagine; quello per urgenza è già del server.
  const page = usePages(
    per === "urgenza" ? found : inGroups(found, (x) => groupName(x, per)),
    JSON.stringify([per, filter, mine]),
  );
  const gruppi = useMemo<{ key: string; title: string; items: Decisione[] }[]>(() => {
    const items = page.items;
    if (per === "urgenza") {
      return [
        { key: "vicine", title: tr("panels.dec.vicine"), items: items.filter((x) => x.urgent) },
        { key: "altre", title: tr("panels.dec.altre"), items: items.filter((x) => !x.urgent) },
      ].filter((g) => g.items.length > 0);
    }
    return [...byGroup(items, (x) => groupName(x, per))].map(([title, list]) => ({ key: title, title, items: list }));
  }, [page.items, per]);
  return (
    <Panel title={tr("panels.toDecide")} testid="pannello-decidere">
      <Priority mine={mine} />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={5} />}
      {d && (
        <>
          <div className="flex flex-col gap-4">
            <p className="ux-panel m-0 text-[16px] text-muted" data-testid="decidere-riepilogo">
              {d.total === 0 ? (
                tr(mine ? "panels.dec.empty_mine" : "panels.dec.vuoto")
              ) : d.items.length === 0 ? (
                <b className="text-fg">{tr("panels.dec.niente", { count: d.total })}</b>
              ) : (
                <>
                  <b className="text-fg">
                    {tr("panels.dec.things", { count: d.items.length })}{" "}
                    {d.total === 1
                      ? tr("panels.dec.in_single")
                      : tr("panels.dec.in_products", { count: d.products, total: d.total })}
                  </b>
                  {d.total > d.products && <> {tr("panels.dec.the_others", { count: d.total - d.products })}</>}
                </>
              )}
              {d.total === 0 && !mine && (
                <>
                  {" "}
                  <Link to="/settings/links">{tr("panels.how_to_connect")}</Link>
                </>
              )}
            </p>
            {(d.total > 0 || mine) && (
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Scelta
                  label={tr("panels.dec.group")}
                  value={per}
                  onChange={setPer}
                  testid="decidere-gruppi"
                  options={[
                    { key: "urgenza", label: tr("panels.dec.per_urgency") },
                    { key: "prodotto", label: tr("panels.dec.per_product") },
                    { key: "responsabile", label: tr("panels.dec.per_owner") },
                    { key: "fornitore", label: tr("panels.dec.per_supplier") },
                  ]}
                />
                <label className="flex items-center gap-2 text-[13.5px]">
                  <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} />
                  {tr("environments.matrice.only_mine")}
                </label>
              </div>
            )}
          </div>
          {(d.items.length > 1 || filter) && (
            <input
              type="search"
              className="field max-w-xl"
              placeholder={tr("ux.findService")}
              aria-label={tr("ux.findService")}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
          )}
          {filter && gruppi.length === 0 && (
            <p role="status" className="text-muted">
              {tr("ux.none")}
            </p>
          )}
          {page.controls}
          {gruppi.map((g) => (
            <Sezione key={g.key} title={g.title}>
              <ul className="m-0 list-none p-0">
                {g.items.map((x) => {
                  const r = racconta(x);
                  const whenText = scadenza(x);
                  return (
                    <li
                      key={x.id}
                      data-testid="decisione"
                      data-codice={x.code}
                      data-urgent={x.urgent || undefined}
                      className="ux-decision grid grid-cols-1 items-center gap-x-6 gap-y-1.5 border-b border-hair py-3.5 md:grid-cols-[180px_minmax(0,1fr)_auto]"
                    >
                      <span className="min-w-0">
                        <ServiceName name={x.service} app={x.application_ref} title={x.application} />
                        <span className="block text-[13px] text-muted">
                          {x.application && x.application !== x.service ? x.application : ""}
                        </span>
                      </span>
                      <span className="min-w-0 [overflow-wrap:anywhere]">
                        <b className="block">{r.che}</b>
                        {r.why && <span className="block text-muted">{r.why}</span>}
                        <span className="block text-[13px] text-muted">
                          {x.team ? tr("panels.qa.team", { team: x.team }) : tr("panels.qa.noTeam")}
                          {x.supplier && x.supplier !== x.team ? " · " + x.supplier : ""}
                        </span>
                        {whenText && (
                          <span
                            className={`block text-[13.5px] ${x.urgent && x.due_at ? "font-semibold text-danger" : "text-muted"}`}
                          >
                            {whenText}
                          </span>
                        )}
                      </span>
                      <span className="max-md:mt-1.5 md:text-right">
                        <Fai d={x} primary={x.urgent && per === "urgenza"} />
                      </span>
                    </li>
                  );
                })}
              </ul>
            </Sezione>
          ))}
        </>
      )}
    </Panel>
  );
}
