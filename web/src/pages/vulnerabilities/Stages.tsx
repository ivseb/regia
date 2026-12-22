import { useFilteredPages } from "../../components/Pages";
// Orologio per fase (DevSecOps, passo 2; internal/modules/devsecops/remedy/vulncve.go): la barra delle
// fasi nel dettaglio di una vulnerabilità e le mediane per fase nel cruscotto, in tutto e per team.
// Il tempo si divide in smistamento, correzione, approvazione e rilascio: il confronto tra team
// non punisce chi aspetta la firma di un altro.
import { tr } from "../../i18n/core";
import { SectionTitle } from "../../components/ui";
import type { PhaseStats } from "../../api/vulnApi";
import { FASI, stageLegend, stageSegments, type Fase, type Fasi } from "./vulnTriage";
import { FASE_NAME, durationText } from "./parts";

const FASE_TONE: Record<Fase, string> = { triage: "bg-fg/25", fix: "bg-fg/50", approval: "bg-fg/75", release: "bg-fg" };

/** La barra orizzontale delle fasi di una vulnerabilità, con le durate a parole e la fase in corso evidenziata. */
export function StageBar({ p }: { p: Fasi }) {
  const seg = stageSegments(p);
  const leg = stageLegend(p);
  return (
    <section
      className="flex min-w-0 flex-col gap-1.5"
      aria-label={tr("vulnerabilities.fasi.titolo")}
      data-testid="fasi"
    >
      <span className="label text-muted">{tr("vulnerabilities.fasi.titolo")}</span>
      {seg.length > 0 && (
        <div className="flex h-3 w-full gap-px bg-hair/50" aria-hidden="true">
          {seg.map((s) => (
            <span
              key={s.fase}
              data-fase={s.fase}
              className={`h-full ${s.inProgress ? "bg-accent" : FASE_TONE[s.fase]}`}
              style={{ width: `${s.percent}%` }}
            />
          ))}
        </div>
      )}
      {leg.length === 0 && <span className="text-[12.5px] text-muted">{tr("vulnerabilities.fasi.no_time")}</span>}
      <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 text-[12.5px]">
        {leg.map((l) => (
          <li key={l.fase} className={`inline-flex items-center gap-1.5 ${l.inProgress ? "font-semibold" : ""}`}>
            <span
              aria-hidden="true"
              className={`inline-block size-2.5 ${l.inProgress ? "bg-accent" : FASE_TONE[l.fase]}`}
            />
            {FASE_NAME[l.fase]}
            <span className="tabular">{durationText(l.ore)}</span>
            {l.inProgress && <span className="text-accent">{tr("vulnerabilities.fasi.in_progress")}</span>}
          </li>
        ))}
      </ul>
      {p.current === "exception" && <span className="text-[12px] text-muted">{tr("vulnerabilities.fasi.ferma")}</span>}
      {p.current === "done" && leg.length > 0 && (
        <span className="text-[12px] text-muted">{tr("vulnerabilities.fasi.conclusa")}</span>
      )}
    </section>
  );
}

const ORE: Record<Fase, (s: PhaseStats) => number | null> = {
  triage: (s) => s.triage_hours,
  fix: (s) => s.fix_hours,
  approval: (s) => s.approval_hours,
  release: (s) => s.release_hours,
};

function Critiche({ s }: { s: PhaseStats }) {
  if (s.critical === 0) return <span className="text-muted">—</span>;
  return (
    <span className="tabular">{tr("vulnerabilities.fasi.x_su_y", { x: s.critical_within_48h, y: s.critical })}</span>
  );
}

/** «Tempo per fase (ultimi 90 giorni)»: mediane in tutto e per team, e le critiche chiuse entro 48 ore. */
export function TimePerStage({ all, teams, days }: { all: PhaseStats; teams: PhaseStats[]; days: number }) {
  const pager = useFilteredPages(teams, (t) => [t.name], 25);
  const title = tr("vulnerabilities.fasi.medians_title", { days });
  return (
    <section className="flex min-w-0 flex-col gap-2 lg:col-span-2" aria-label={title}>
      <SectionTitle
        aside={
          all.count > 0 && (
            <span className="text-[12px] text-muted tabular">
              {tr("vulnerabilities.fasi.chiuse", { count: all.count })}
            </span>
          )
        }
      >
        {title}
      </SectionTitle>
      {pager.controls}
      {all.count === 0 ? (
        <p className="m-0 text-muted">{tr("vulnerabilities.fasi.none_closed", { days })}</p>
      ) : (
        <>
          <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.fasi.spiega")}</p>
          {all.critical > 0 && (
            <p className="m-0 text-[13px]">
              {tr("vulnerabilities.fasi.critical48")}{" "}
              <span className="font-semibold tabular">
                {tr("vulnerabilities.fasi.x_su_y", { x: all.critical_within_48h, y: all.critical })}
              </span>
            </p>
          )}
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-[13px]">
              <thead>
                <tr className="label h-8 text-left text-muted">
                  <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">
                    {tr("governance.requirements.team")}
                  </th>
                  {FASI.map((f) => (
                    <th key={f} scope="col" className="border-b-2 border-rule px-2 text-right font-semibold">
                      {FASE_NAME[f]}
                    </th>
                  ))}
                  <th scope="col" className="border-b-2 border-rule px-2 text-right font-semibold">
                    {tr("vulnerabilities.fasi.col_closed")}
                  </th>
                  <th scope="col" className="border-b-2 border-rule pl-2 text-right font-semibold">
                    {tr("vulnerabilities.fasi.col_critical")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {[{ ...all, id: "*", name: tr("vulnerabilities.fasi.in_total") }, ...pager.items].map((s) => (
                  <tr key={s.id || "none"} className={`border-b border-hair ${s.id === "*" ? "font-semibold" : ""}`}>
                    <th scope="row" className="py-2 pr-3 text-left font-medium">
                      {s.name || tr("governance.vulnerabilities.no_team")}
                    </th>
                    {FASI.map((f) => (
                      <td key={f} className="px-2 py-2 text-right tabular">
                        {durationText(ORE[f](s))}
                      </td>
                    ))}
                    <td className="px-2 py-2 text-right font-mono tabular">{s.count}</td>
                    <td className="py-2 pl-2 text-right">
                      <Critiche s={s} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}
