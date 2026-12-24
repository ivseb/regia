// I componenti di un rilascio: da quale versione a quale, quante vulnerabilità gravi, quali prove. Prima quelli che
// chiedono attenzione; gli altri a richiesta, perché un rilascio può averne centinaia.
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import type { Componente, Rilascio } from "../../api/panelsApi";
import { componentsFirst } from "../../lib/releases";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { useFirst } from "./First";
import { giorno, Mono, ServiceName } from "./parts";
import type { GateCoverage } from "./releaseGateChecks";
import { PROOF } from "./releaseWords";

/** «8 → 1»: quante erano e quante restano; senza un'analisi si dice. */
export function BeforeAfter({
  before,
  after,
  grande,
}: {
  before: number | null;
  after: number | null;
  grande?: boolean;
}) {
  if (after === null) return <span className="text-muted">{tr("panels.never_analyzed")}</span>;
  const tono = after > 0 ? "text-flag" : "text-ok";
  return (
    <span className={`tabular ${grande ? `text-[26px] leading-tight font-bold ${tono}` : ""}`}>
      {before !== null && <>{before} → </>}
      <b className={tono}>{after}</b>
    </span>
  );
}

export function ReleaseComponents({ g, coverage }: { g: Rilascio; coverage: GateCoverage }) {
  const components = useFirst(componentsFirst(g.components), 10);
  const expected = useFirst(g.expected, 10);
  return (
    <div className="flex min-w-0 flex-col items-start gap-2">
      <table className="tab-schede">
        <thead>
          <tr>
            <th scope="col">{tr("panels.rel.col.componente")}</th>
            <th scope="col">{tr("panels.rel.col.da")}</th>
            <th scope="col">{tr("panels.rel.col.a")}</th>
            <th scope="col">{tr("panels.rel.col.severe")}</th>
            <th scope="col">{tr("panels.rel.col.prove")}</th>
          </tr>
        </thead>
        <tbody>
          {components.items.map((c) => (
            <ComponentRow key={c.service_id} g={g} c={c} coverage={coverage} />
          ))}
          {expected.items.map((e) => (
            <tr key={e.plan_id} data-testid="atteso">
              <td className="intera">
                <ServiceName name={e.name} app={e.application_ref} title={e.application} />
              </td>
              <td data-l={tr("panels.rel.col.da")}>{e.from && <Mono>{e.from}</Mono>}</td>
              <td data-l={tr("panels.rel.col.a")}>
                <Link
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  to="/releases/$id"
                  params={{ id: e.plan_id }}
                >
                  <Mono>{e.version}</Mono>
                </Link>
              </td>
              <td colSpan={2} className={`intera ${e.arrived ? "text-ok" : "font-semibold text-flag"}`}>
                {tr(
                  e.installed ? "panels.rel.already_installed" : e.arrived ? "panels.rel.arrived" : "panels.rel.attesa",
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {components.more}
      {expected.more}
    </div>
  );
}

function ComponentRow({ g, c, coverage }: { g: Rilascio; c: Componente; coverage: GateCoverage }) {
  const testing = moduleOn(useMe().data, "testing");
  const ok = c.proofs.filter((p) => p.ok).length;
  const mancano = c.proofs.filter((p) => !p.ok);
  const installed = coverage.checks.filter(
    ({ item }) => item.installed && item.service === c.service && item.version === c.to,
  );
  const noAcceptance =
    installed.length > 0 &&
    installed.every((check) => check.gate && !check.gate.accepted && !check.gate.recorded?.overridden);
  return (
    <tr>
      <td className="intera">
        <ServiceName name={c.service} app={c.application_ref} title={c.application} />
      </td>
      <td data-l={tr("panels.rel.col.da")}>
        {c.from ? (
          <Mono>{c.from}</Mono>
        ) : (
          <span className="text-muted whitespace-nowrap">{tr("panels.rel.prima_volta")}</span>
        )}
      </td>
      <td data-l={tr("panels.rel.col.a")}>
        <div>
          {c.release_id ? (
            <Link
              className="touch-44 max-md:inline-flex max-md:items-center"
              to="/releases/$id"
              params={{ id: c.release_id }}
            >
              <Mono>{c.to}</Mono>
            </Link>
          ) : (
            <Mono>{c.to}</Mono>
          )}
          {testing && c.application_ref && g.change && (
            <Link
              className="touch-44 max-md:inline-flex max-md:items-center mt-1 block text-[13px]"
              to="/test/cycles"
              search={{
                app: c.application_ref,
                change: g.change,
                version: c.to,
                kind: "acceptance",
                status: "all",
              }}
            >
              {tr("testing.qa.uat", { version: c.to })}
            </Link>
          )}
          {c.planned && (
            <span className="block text-[13px] text-flag">{tr("panels.rel.was_planned", { version: c.planned })}</span>
          )}
          {c.downgrade && (
            <span className="block text-[13px] font-semibold text-flag" data-testid="componente-indietro">
              {tr("panels.rel.indietro", { from: c.from })}
            </span>
          )}
          {c.elsewhere.length > 0 && (
            <span className="block text-[13px] text-muted">
              {tr("panels.rel.already_in", { envs: c.elsewhere.join(", ") })}
            </span>
          )}
        </div>
      </td>
      <td data-l={tr("panels.rel.col.severe")}>
        <div>
          <BeforeAfter before={c.before} after={c.after} />
          {c.before !== null && c.after !== null && c.after > c.before && (
            <span className="block text-[13px] font-semibold text-flag">
              {tr("panels.rel.more_severe", { count: c.after - c.before })}
            </span>
          )}
        </div>
      </td>
      <td data-l={tr("panels.rel.col.prove")}>
        <div>
          <span className={mancano.length ? "font-semibold text-flag" : "text-ok"}>
            {tr("panels.rel.prove_su", { ok, total: c.proofs.length })}
          </span>
          {mancano.length > 0 && (
            <span className="block text-[13px] text-muted">
              {tr("panels.rel.manca", {
                names: mancano
                  .map((p) => PROOF[p.key]() + (p.state === "failed" ? ` (${tr("panels.dev.fase.failed")})` : ""))
                  .join(", "),
              })}
            </span>
          )}
          {/* con prove che mancano ma versione già installata, dice chi ha accettato di andare avanti (o che nessuno l'ha fatto). */}
          {mancano.length > 0 && c.installed.length > 0 && (g.certified_at || noAcceptance) && (
            <span className="block text-[13px] text-muted" data-testid="prove-accettate">
              {g.certified_at
                ? tr("panels.rel.tests_accepted", {
                    day: giorno(g.certified_at),
                    by: g.certified_by ? tr("panels.rel.certified_by", { by: g.certified_by }) : "",
                  })
                : tr("panels.rel.tests_not_accepted")}
            </span>
          )}
        </div>
      </td>
    </tr>
  );
}
