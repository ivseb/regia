// Sotto ai rilasci in corso: quelli decisi e non ancora arrivati, il lavoro finito e non rilasciato, le certificazioni.
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import type { ReleasesPanel } from "../../api/panelsApi";
import { useFirst } from "./First";
import { Azione, giorno, Mono, Sezione, ServiceName } from "./parts";
import { releaseName } from "./releaseNotes";

const FIRST = 6;
/** I componenti nominati in una riga: una certificazione può averne centinaia, si leggono tutti nelle prove. */
const NAMED = 3;

export function PlannedOnes({ plans }: { plans: ReleasesPanel["plans"] }) {
  const shown = useFirst(plans, FIRST);
  if (plans.length === 0) return null;
  return (
    <Sezione title={tr("panels.rel.plans")} note={tr("panels.rel.plans.nota")}>
      <ul className="m-0 list-none p-0">
        {shown.items.map((p) => (
          <li key={p.id} className="flex flex-wrap items-baseline gap-x-4 border-b border-hair py-2.5">
            <Link
              className="touch-44 max-md:inline-flex max-md:items-center font-semibold"
              to="/releases/$id"
              params={{ id: p.id }}
            >
              {releaseName(p.application ?? p.space ?? "", p.version)}
            </Link>
            <span className="text-muted">
              {[
                p.environment,
                p.planned_for ? tr("panels.previsto", { day: giorno(p.planned_for) }) : tr("panels.rel.no_date"),
              ]
                .filter(Boolean)
                .join(", ")}
            </span>
          </li>
        ))}
      </ul>
      {shown.more}
    </Sezione>
  );
}

export function Unreleased({ items }: { items: ReleasesPanel["unreleased"] }) {
  const shown = useFirst(items, FIRST);
  if (items.length === 0) return null;
  return (
    <Sezione title={tr("panels.rel.fermo")} note={tr("panels.rel.fermo.nota")} testid="non-rilasciato">
      <table className="tab-schede">
        <thead>
          <tr>
            <th scope="col" className="w-[40%]">
              {tr("panels.col.applicazione")}
            </th>
            <th scope="col">{tr("panels.rel.fermo.versione")}</th>
            <th scope="col">{tr("panels.rel.fermo.commit")}</th>
            <th scope="col">
              <span className="sr-only">{tr("panels.col.azione")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {shown.items.map((u) => (
            <tr key={u.service_id}>
              <td className="intera">
                <ServiceName name={u.service} app={u.application_ref} />
              </td>
              <td data-l={tr("panels.rel.fermo.versione")}>
                <div>
                  <Mono>{u.version}</Mono>{" "}
                  <span className="text-[13px] text-muted">{tr("panels.rel.fermo.del", { day: giorno(u.since) })}</span>
                </div>
              </td>
              <td data-l={tr("panels.rel.fermo.commit")} className="tabular">
                {u.commits}
              </td>
              <td className="fai">
                <Azione r={{ kind: "prepare_release", service: u.service_id }} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {shown.more}
    </Sezione>
  );
}

export function Certifications({ certs }: { certs: ReleasesPanel["certifications"] }) {
  const shown = useFirst(certs, FIRST);
  return (
    <Sezione
      title={tr("panels.rel.certificazioni")}
      note={tr("panels.rel.certificazioni.nota")}
      testid="certificazioni"
    >
      {certs.length === 0 ? (
        <p className="mt-4 mb-0 text-muted">{tr("panels.rel.certificazioni.vuoto")}</p>
      ) : (
        <table className="tab-schede">
          <thead>
            <tr>
              <th scope="col" className="w-[50%]">
                {tr("panels.rel.certificazioni.versioni")}
              </th>
              <th scope="col">{tr("panels.rel.certificazioni.quando")}</th>
              <th scope="col">{tr("panels.rel.change")}</th>
              <th scope="col">
                <span className="sr-only">{tr("panels.col.azione")}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.items.map((c) => (
              <tr key={c.change + c.version}>
                <td className="intera">
                  {c.components.slice(0, NAMED).map((x, i) => (
                    <span key={x.service + x.version}>
                      {i > 0 && ", "}
                      {x.planned ? (
                        <>
                          <b>{releaseName(x.service, x.version)}</b>{" "}
                          <span className="text-muted">{tr("panels.rel.certificazioni.pianificata")}</span>
                        </>
                      ) : (
                        <>
                          <b>{x.service}</b> <Mono>{x.version}</Mono>
                        </>
                      )}
                    </span>
                  ))}
                  {c.components.length > NAMED && (
                    <span className="text-muted">
                      {" "}
                      {tr("panels.and_others", { count: c.components.length - NAMED })}
                    </span>
                  )}
                </td>
                <td data-l={tr("panels.rel.certificazioni.quando")}>
                  <div>
                    {giorno(c.at)}
                    {c.by && <span className="block text-[13px] text-muted">{c.by}</span>}
                  </div>
                </td>
                <td data-l={tr("panels.rel.change")}>
                  {c.own_version ? (
                    <span className="text-muted">{tr("panels.rel.no_change")}</span>
                  ) : (
                    <div>
                      <Mono>{c.change}</Mono>
                      {c.title && <span className="block text-[13px] text-muted">{c.title}</span>}
                    </div>
                  )}
                </td>
                <td className="fai">
                  <Link
                    to="/change/$number/certification"
                    params={{ number: c.change }}
                    search={{ version: c.version }}
                    className="btn py-1.5 no-underline"
                  >
                    {tr("panels.rel.see_tests")}
                  </Link>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {shown.more}
    </Sezione>
  );
}
