// I rami e le modifiche di un'applicazione, di tutte le sue parti insieme e divisi per chi deve muoversi: prima il
// ramo principale rotto, poi ciò che aspetta una persona. Quelli su cui si lavora ancora restano chiusi se sono tanti.
import { useEffect, useRef } from "react";
import { tr } from "../../i18n/core";
import type { DependencyPath, Ramo } from "../../api/panelsApi";
import { byBranchTurn, type BranchTurn } from "../../lib/pipelines";
import { environmentName } from "../../components/environments";
import { fmtNumber } from "../../i18n/format";
import { BranchName, Difference, DoOnBranch, PipelineOutcome } from "./Development";
import { Mono, Severe, Sezione, giorno, quando } from "./parts";

type Row = Ramo & { service: string };
const MANY = 5;

/** Dove gira il ramo, o che cosa manca perché giri. */
function Rilasciato({ b }: { b: Ramo }) {
  return (
    <>
      {b.runs.map((r) => (
        <span key={r.environment + r.version} className="block">
          {environmentName(r.environment)}: <Mono>{r.version}</Mono>
          {r.exact && <span className="text-[13px] text-ok"> {tr("panels.cru.ramo.aggiornato")}</span>}
          {r.temporary && <span className="text-[13px] text-muted"> {tr("panels.cru.ramo.temporary")}</span>}
        </span>
      ))}
      {b.runs.length === 0 && (
        <span className="text-muted">
          {b.released
            ? tr("panels.cru.ramo.pubblicata", { version: b.released, day: giorno(b.released_at) })
            : tr("panels.cru.ramo.does_not_run")}
        </span>
      )}
      {b.unreleased > 0 && (
        <span className="block text-[13px] font-semibold text-flag">
          {tr("panels.cru.ramo.to_release", { count: b.unreleased })}
        </span>
      )}
    </>
  );
}

function TabellaRami({ rami, many }: { rami: Row[]; many: boolean }) {
  const col = {
    ramo: tr("panels.dev.col.ramo"),
    dove: tr("panels.cru.col.released"),
    sicurezza: tr("panels.cru.col.oggi"),
    pipeline: tr("panels.dev.col.pipeline"),
    analisi: tr("panels.cru.col.analisi"),
  };
  return (
    <table className="tab-schede" data-testid="stato-rami">
      <thead>
        <tr>
          <th scope="col" className="w-[25%]">
            {col.ramo}
          </th>
          <th scope="col" className="w-[21%]">
            {col.dove}
          </th>
          <th scope="col" className="w-[17%]">
            {col.sicurezza}
          </th>
          <th scope="col">{col.pipeline}</th>
          <th scope="col">{col.analisi}</th>
          <th scope="col">
            <span className="sr-only">{tr("panels.col.azione")}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rami.map((b) => (
          <tr key={b.id} data-testid={`ramo-${b.ref}`}>
            <td className="intera">
              <BranchName b={b} />
              {many && <span className="block text-[13px] text-muted">{b.service}</span>}
            </td>
            <td data-l={col.dove}>
              <span className="min-w-0">
                <Rilasciato b={b} />
              </span>
            </td>
            <td data-l={col.sicurezza}>
              <span className="min-w-0">
                <Severe analyzed={b.vulns.analyzed} critical={b.vulns.critical} high={b.vulns.high} />
                {b.vulns.version ? (
                  <span className="block text-[13px] text-muted">
                    {tr("panels.dev.of_version", { version: b.vulns.version })}
                  </span>
                ) : (
                  b.vulns.analyzed &&
                  b.vulns.base && (
                    <span className="block text-[13px]">
                      <Difference v={b.vulns} />
                    </span>
                  )
                )}
              </span>
            </td>
            <td data-l={col.pipeline}>
              <span className="min-w-0">
                <PipelineOutcome p={b.pipeline} />
                <span className="block text-[13px] text-muted">
                  {tr("panels.per.last_job", { quando: quando(b.last_at) })}
                </span>
              </span>
            </td>
            <td data-l={col.analisi}>
              {b.vulns.scanned_at ? (
                <span className="whitespace-nowrap">{quando(b.vulns.scanned_at)}</span>
              ) : (
                <span className="text-muted">{tr("panels.cru.no_analysis")}</span>
              )}
            </td>
            <td className="fai">
              <DoOnBranch b={b} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const label = (turn: BranchTurn) => turn || "lasting";

export function ApplicationBranches({ services }: { services: DependencyPath[] }) {
  const all = services.flatMap((s) => s.branches.map((b): Row => ({ ...b, service: s.service })));
  const here = useRef<HTMLDivElement>(null);
  const ready = all.length > 0;
  // Chi arriva da «Pipeline» cerca i rami: quando la pagina si apre non ci sono ancora, il browser non li trova.
  useEffect(() => {
    if (ready && window.location.hash === "#branches") here.current?.scrollIntoView();
  }, [ready]);
  if (!ready) return null;
  return (
    <div ref={here} id="branches" className="scroll-mt-4">
      <Sezione title={tr("pipelines.b.title")} testid="application-branches">
        <div className="mt-4 flex flex-col gap-7">
          {byBranchTurn(all).map((g) => (
            <Turn key={g.turn} {...g} many={services.length > 1} />
          ))}
        </div>
      </Sezione>
    </div>
  );
}

function Turn({ turn, items, many }: { turn: BranchTurn; items: Row[]; many: boolean }) {
  const name = (
    <>
      <span className="font-bold">{tr(`pipelines.b.${label(turn)}`)}</span>{" "}
      <span className="tabular">{fmtNumber(items.length)}</span>
      <span className="text-[13px] text-muted"> · {tr(`pipelines.b.${label(turn)}Note`)}</span>
    </>
  );
  const table = <TabellaRami rami={items} many={many} />;
  if (turn === "going" && items.length > MANY)
    return (
      <details data-testid={`branches-${label(turn)}`}>
        <summary className="touch-44 cursor-pointer">{name}</summary>
        {table}
      </details>
    );
  return (
    <div data-testid={`branches-${label(turn)}`}>
      <h3 className={`m-0 text-[15px] font-normal ${turn === "broken" ? "text-danger" : ""}`}>{name}</h3>
      {table}
    </div>
  );
}
