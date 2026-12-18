import { Priorita } from "./Presidio";
// DevSecOps, «Da decidere» (/devsecops): l'ingresso. Solo ciò che chiede una decisione a qualcuno,
// una riga per servizio e motivo (internal/modules/devsecops/decisions.go). Chi non chiede niente non
// compare. I codici del server diventano frasi qui sotto, in `racconta`.
import { usePages } from "../../components/Pages";
import { useMemo, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { pannelliApi, type Decisione } from "../../panelsApi";
import { ErrorNote, Loading } from "../../ui";
import { AssegnaRilievo } from "./Assign";
import { Apri, Azione, NomeServizio, Pannello, Scelta, Sezione, giorno, gravi } from "./parts";
import { nomeAmbiente } from "../../environments";

type Gruppo = "urgenza" | "prodotto" | "responsabile" | "fornitore";

/** Che cosa succede e perché conta, a parole. */
export function racconta(d: Decisione): { che: string; perche: string } {
  const terze = tr("pannelli.dec.terze");
  switch (d.code) {
    case "kev":
      return {
        che: tr("pannelli.dec.kev"),
        perche: [tr("pannelli.dec.kev.p", { count: d.n }), d.origin === "third_party" ? terze : ""]
          .filter(Boolean)
          .join(" "),
      };
    case "late_release":
      return {
        che: tr("pannelli.dec.late_release", { due: giorno(d.due_at), planned: giorno(d.planned_for) }),
        perche: tr("pannelli.dec.late_release.p", { count: d.n, version: d.version }),
      };
    case "waiting":
      return {
        che: d.current
          ? tr("pannelli.dec.waiting", { version: d.version, env: nomeAmbiente(d.environment), current: d.current })
          : tr("pannelli.dec.waiting.vuoto", { version: d.version, env: nomeAmbiente(d.environment) }),
        perche: [
          d.name && `${d.name}.`,
          gravi(d.critical, d.high) && tr("pannelli.dec.waiting.p", { gravi: gravi(d.critical, d.high) }),
        ]
          .filter(Boolean)
          .join(" "),
      };
    case "hotfix":
      return { che: tr("pannelli.dec.hotfix"), perche: tr("pannelli.dec.hotfix.p", { branch: d.name }) };
    case "secret":
      return { che: tr("pannelli.dec.secret"), perche: tr("pannelli.dec.secret.p", { name: d.name }) };
    case "vendor":
      return {
        che: d.version
          ? tr("pannelli.dec.vendor", { version: d.version, count: d.n })
          : tr("pannelli.dec.vendor.senza", { count: d.n }),
        perche: terze,
      };
    case "due":
      return {
        che: d.n === 1 && d.name ? d.name : tr("pannelli.dec.due", { count: d.n }),
        perche: tr(d.n === 1 ? "pannelli.dec.due.p1" : "pannelli.dec.due.p"),
      };
    case "rebuild":
      return { che: tr("pannelli.dec.rebuild", { count: d.n }), perche: tr("pannelli.dec.rebuild.p") };
    case "updates":
      return d.n === 1
        ? {
            che: tr("pannelli.dec.updates.uno", { name: d.name, from: d.current, to: d.version, count: d.count }),
            perche: d.action ? tr("pannelli.dec.updates.coda") : tr("pannelli.dec.updates.chiedere"),
          }
        : { che: tr("pannelli.dec.updates", { n: d.n, count: d.count }), perche: gravi(d.critical, d.high) };
    case "release":
      return {
        che: tr("pannelli.dec.release", { name: d.name, count: d.n }),
        perche: d.count > 0 ? tr("pannelli.dec.release.p", { count: d.count }) : "",
      };
    case "failed":
      return {
        che: d.name
          ? tr("pannelli.dec.failed", { branch: d.branch ?? "", stage: d.name })
          : tr("pannelli.dec.failed.senza", { branch: d.branch ?? "" }),
        perche: tr("pannelli.dec.failed.p"),
      };
    case "blocked":
      return {
        che: tr("pannelli.dec.blocked", { count: d.n }),
        perche: d.count > 0 ? tr("pannelli.dec.blocked.p", { count: d.count }) : "",
      };
    case "never_ran":
      return { che: tr("pannelli.dec.never_ran", { count: d.n }), perche: tr("pannelli.dec.never_ran.p") };
    case "ready":
      return { che: tr("pannelli.dec.ready", { count: d.n }), perche: "" };
    case "new_vulns":
      return {
        che: tr("pannelli.dec.new_vulns", { branch: d.name, count: d.n }),
        perche: tr("pannelli.dec.new_vulns.p"),
      };
    case "unmerged":
      return {
        che: tr("pannelli.dec.unmerged", { version: d.version, branch: d.name }),
        perche: d.n > 0 ? tr("pannelli.dec.unmerged.p", { count: d.n }) : "",
      };
    case "temporary":
      return {
        che: tr("pannelli.dec.temporary", { name: d.name }),
        perche: d.days > 0 ? tr("pannelli.dec.temporary.p", { count: d.days }) : "",
      };
    case "never_scanned":
      return d.environment
        ? {
            che: tr("pannelli.dec.never_scanned", { env: nomeAmbiente(d.environment), version: d.version }),
            perche: tr("pannelli.dec.never_scanned.p"),
          }
        : {
            che: tr("pannelli.dec.never_scanned.ramo", { branch: d.branch ?? "" }),
            perche: tr("pannelli.dec.never_scanned.p"),
          };
    case "degraded":
      return {
        che: tr("pannelli.dec.degraded", { env: nomeAmbiente(d.environment) }),
        perche: tr("pannelli.dec.degraded.p", { version: d.version }),
      };
  }
}

/** Entro quando, o da quando. */
function scadenza(d: Decisione): string {
  if (d.due_at)
    return new Date(d.due_at).getTime() < Date.now()
      ? tr("pannelli.scaduta", { day: giorno(d.due_at) })
      : tr("pannelli.entro", { day: giorno(d.due_at) });
  if (d.planned_for) return tr("pannelli.previsto", { day: giorno(d.planned_for) });
  return d.since
    ? tr("pannelli.dal", { day: giorno(d.since) })
    : d.days > 0
      ? tr("pannelli.da_giorni", { count: d.days })
      : "";
}

/** Il rimando al pannello che ha il dettaglio, già filtrato sull'applicazione. */
export function VaiAlPannello({
  d,
  primary,
}: {
  d: Pick<Decisione, "panel" | "application_ref" | "release">;
  primary?: boolean;
}) {
  const cls = `btn py-1.5 no-underline ${primary ? "btn-primary" : ""}`;
  const app = d.application_ref ?? undefined;
  switch (d.panel) {
    case "sviluppo":
      return (
        <Link to="/devsecops/sviluppo" search={{ app }} className={cls}>
          {tr("pannelli.vai.sviluppo")}
        </Link>
      );
    case "rilasci":
      return (
        <Link to="/rilasci" search={{ rilascio: d.release || undefined }} className={cls}>
          {tr("pannelli.vai.rilasci")}
        </Link>
      );
    case "ambienti":
      return (
        <Link to="/devsecops/ambienti" search={{ app }} className={cls}>
          {tr("pannelli.vai.ambienti")}
        </Link>
      );
    default:
      return (
        <Link to="/devsecops/vulnerabilita" search={{ app }} className={cls}>
          {tr("pannelli.vai.vulnerabilita")}
        </Link>
      );
  }
}

function Fai({ d, primary }: { d: Decisione; primary: boolean }): ReactNode {
  const vai =
    d.panel === "sviluppo" && d.url && !d.action ? <Apri url={d.url} /> : <VaiAlPannello d={d} primary={primary} />;
  if (!d.action) return vai;
  if (d.action === "assign")
    return d.finding ? <AssegnaRilievo id={d.finding} primary={primary} altrimenti={vai} /> : vai;
  return (
    <Azione
      primary={primary}
      altrimenti={vai}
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

export function DeciderePage() {
  const [per, setPer] = useState<Gruppo>("urgenza");
  const [mine, setMine] = useState(false);
  const [filter, setFilter] = useState("");
  const q = useQuery({
    queryKey: ["pannelli", "decisioni", mine],
    queryFn: () => pannelliApi.decisioni({ mine }),
    placeholderData: keepPreviousData,
  });
  const d = q.data;
  const query = filter.trim().toLocaleLowerCase();
  const found = (d?.items ?? []).filter((x) =>
    [x.application, x.service, x.team, x.supplier].join(" ").toLocaleLowerCase().includes(query),
  );
  const page = usePages(found, JSON.stringify([per, filter, mine]));
  const gruppi = useMemo<{ key: string; title: string; items: Decisione[] }[]>(() => {
    const items = page.items;
    if (per === "urgenza") {
      return [
        { key: "vicine", title: tr("pannelli.dec.vicine"), items: items.filter((x) => x.urgent) },
        { key: "altre", title: tr("pannelli.dec.altre"), items: items.filter((x) => !x.urgent) },
      ].filter((g) => g.items.length > 0);
    }
    const nome = (x: Decisione) =>
      per === "prodotto"
        ? (x.application ?? x.service)
        : per === "responsabile"
          ? (x.team ?? tr("pannelli.dec.senza_team"))
          : (x.supplier ??
            (x.origin === "third_party" ? tr("ambienti.origine.third_party") : tr("pannelli.dec.interno")));
    const by = new Map<string, Decisione[]>();
    for (const x of items) by.set(nome(x), [...(by.get(nome(x)) ?? []), x]);
    return [...by]
      .sort((a, b) => a[0].localeCompare(b[0]))
      .map(([title, list]) => ({ key: title, title, items: list }));
  }, [page.items, per]);
  return (
    <Pannello title={tr("pannelli.decidere")} testid="pannello-decidere">
      <Priorita mine={mine} />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={5} />}
      {d && (
        <>
          <div className="flex flex-col gap-4">
            <p className="ux-panel m-0 text-[16px] text-muted" data-testid="decidere-riepilogo">
              {d.total === 0 ? (
                tr(mine ? "pannelli.dec.vuoto_miei" : "pannelli.dec.vuoto")
              ) : d.items.length === 0 ? (
                <b className="text-fg">{tr("pannelli.dec.niente", { count: d.total })}</b>
              ) : (
                <>
                  <b className="text-fg">
                    {tr("pannelli.dec.cose", { count: d.items.length })}{" "}
                    {d.total === 1
                      ? tr("pannelli.dec.in_unico")
                      : tr("pannelli.dec.in_prodotti", { count: d.products, total: d.total })}
                  </b>
                  {d.total > d.products && <> {tr("pannelli.dec.gli_altri", { count: d.total - d.products })}</>}
                </>
              )}
              {d.total === 0 && !mine && (
                <>
                  {" "}
                  <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
                </>
              )}
            </p>
            {(d.total > 0 || mine) && (
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Scelta
                  label={tr("pannelli.dec.raggruppa")}
                  value={per}
                  onChange={setPer}
                  testid="decidere-gruppi"
                  options={[
                    { key: "urgenza", label: tr("pannelli.dec.per_urgenza") },
                    { key: "prodotto", label: tr("pannelli.dec.per_prodotto") },
                    { key: "responsabile", label: tr("pannelli.dec.per_responsabile") },
                    { key: "fornitore", label: tr("pannelli.dec.per_fornitore") },
                  ]}
                />
                <label className="flex items-center gap-2 text-[13.5px]">
                  <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} />
                  {tr("ambienti.matrice.solo_miei")}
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
                  const quandoTesto = scadenza(x);
                  return (
                    <li
                      key={x.id}
                      data-testid="decisione"
                      data-codice={x.code}
                      data-urgent={x.urgent || undefined}
                      className="ux-decision grid grid-cols-1 items-center gap-x-6 gap-y-1.5 border-b border-hair py-3.5 md:grid-cols-[180px_minmax(0,1fr)_auto]"
                    >
                      <span className="min-w-0">
                        <NomeServizio name={x.service} app={x.application_ref} title={x.application} />
                        <span className="block text-[13px] text-muted">
                          {x.application && x.application !== x.service ? x.application : ""}
                        </span>
                      </span>
                      <span className="min-w-0 [overflow-wrap:anywhere]">
                        <b className="block">{r.che}</b>
                        {r.perche && <span className="block text-muted">{r.perche}</span>}
                        <span className="block text-[13px] text-muted">
                          {x.team ? tr("pannelli.qa.team", { team: x.team }) : tr("pannelli.qa.noTeam")}
                          {x.supplier && x.supplier !== x.team ? " · " + x.supplier : ""}
                        </span>
                        {quandoTesto && (
                          <span
                            className={`block text-[13.5px] ${x.urgent && x.due_at ? "font-semibold text-danger" : "text-muted"}`}
                          >
                            {quandoTesto}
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
    </Pannello>
  );
}
