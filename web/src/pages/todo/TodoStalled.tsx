// Ciò che «Da fare» dice senza essere lavoro della persona: i suoi
// progetti fermi con chi deve decidere, le finestre di seduta ancora quiete in una riga, i rilasci
// pianificati. Nessuna di queste voci entra nel totale.
import { Link } from "@tanstack/react-router";
import { useMe } from "../../shell";
import { opensGovernance } from "../../lib/orgReach";
import { useT } from "../../i18n/react";
import type { Todo } from "../../api/todoApi";
import { fmtDate } from "../../i18n/format";
import { Card, Chip, Section, SECTION_ID } from "./TodoParts";
import { waitingText } from "./TodoSections";
import { racconta, GoToPanel } from "../devsecops/Decide";

/** «I tuoi progetti fermi»: le approvazioni aperte sui progetti di cui sono PM, da quanto e chi manca. */
export function StalledProjects({ items }: { items: NonNullable<Todo["stalled"]> }) {
  const t = useT();
  return (
    <Section
      id={SECTION_ID.stalled}
      title={t("todo.stuckOnes.stalled.title")}
      count={items.length}
      hint={t("todo.stuckOnes.stalled.hint")}
    >
      {items.map((it) =>
        it.note === "to_ask" || it.note === "to_check" ? (
          // il cancello della fase corrente c'è, si può chiedere e nessuno lo ha chiesto; senza firma, basta controllarlo.
          <Card key={it.id} label={it.key ?? it.title}>
            <div className="flex flex-col gap-0.5" data-testid="dafare-project_gate_to_ask">
              <span className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
                {it.key && (
                  <Link
                    to="/e/$key"
                    params={{ key: it.key }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
                  >
                    {it.key}
                  </Link>
                )}
                <span className="text-[15px] font-semibold">{it.title}</span>
              </span>
              <span className="text-[12.5px] text-muted">
                {t(it.note === "to_check" ? "todo.stuckOnes.stalled.toCheck" : "todo.stuckOnes.stalled.toAsk", {
                  phase: it.state ?? "",
                })}
              </span>
            </div>
            {it.key && (
              <Link to="/e/$key" params={{ key: it.key }} className="btn touch-44 self-start no-underline">
                {t("todo.stuckOnes.stalled.openPlan")}
              </Link>
            )}
          </Card>
        ) : (
          <Card key={it.id} label={it.key ?? it.title}>
            <div className="flex flex-col gap-0.5" data-testid="dafare-project_stalled">
              <span className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
                {it.key && (
                  <Link
                    to="/e/$key"
                    params={{ key: it.key }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
                  >
                    {it.key}
                  </Link>
                )}
                <span className="text-[15px] font-semibold">{it.title}</span>
              </span>
              <span className="text-[12.5px] text-muted">
                {[
                  t("todo.s.project", { key: it.context_key ?? "", title: it.context ?? "" }),
                  t("todo.stuckOnes.stalled.what", { stage: it.state ?? "" }),
                  it.assignee ? t("signature.voce.chi", { who: it.assignee }) : t("signature.voce.nessuno"),
                  it.since ? waitingText(t, it.since) : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </div>
            {it.due && (
              <div className="flex flex-wrap gap-1.5">
                <Chip tone={it.late ? "danger" : "flag"}>
                  {t(it.late ? "todo.s.late" : "todo.s.due", { date: fmtDate(it.due) })}
                </Chip>
              </div>
            )}
            {it.key && (
              <Link to="/e/$key" params={{ key: it.key }} className="btn touch-44 self-start no-underline">
                {t("todo.stuckOnes.stalled.open")}
              </Link>
            )}
          </Card>
        ),
      )}
    </Section>
  );
}

/** Le righe sole: finestre di seduta senza prenotazioni, rilasci pianificati e in ritardo. */
export function OnlyRows({ data }: { data: Todo }) {
  const t = useT();
  const governance = opensGovernance(useMe().data);
  const quiet = data.quiet_windows ?? 0;
  const rel = data.releases;
  const dec = data.to_decide;
  if (quiet === 0 && !rel && !dec) return null;
  return (
    <div className="flex flex-col gap-3 text-[13px]">
      {quiet > 0 && (
        <p className="m-0" data-testid="finestre-quiete">
          {t("todo.stuckOnes.quiet", { count: quiet })}{" "}
          {governance && (
            <Link to="/governance" className="text-accent underline">
              {t("todo.stuckOnes.quietLink")}
            </Link>
          )}
        </p>
      )}
      {dec && (
        <div className="m-0 flex flex-col gap-1" data-testid="devsecops-da-decidere">
          <p className="m-0">
            <span className="font-semibold">{t("todo.stuckOnes.decide", { count: dec.count })}</span>{" "}
            {t("todo.stuckOnes.decideIn", { count: dec.products })}{" "}
            <Link to="/devsecops" className="text-accent underline">
              {t("todo.stuckOnes.decideLink")}
            </Link>
          </p>
          {/* quale applicazione e quale versione, che cosa si aspetta, e dove si decide (i primi 3, poi il totale). */}
          {dec.top && dec.top.length > 0 && (
            <ul
              className="m-0 flex list-none flex-col p-0 [&>li]:border-t [&>li]:border-hair [&>li]:py-1.5 md:[&_.btn]:min-h-0 md:[&_.btn]:border-0 md:[&_.btn]:p-0 md:[&_.btn]:font-normal md:[&_.btn]:text-accent md:[&_.btn]:underline"
              data-testid="devsecops-da-decidere-elenco"
            >
              {dec.top.map((d) => {
                const r = racconta(d);
                return (
                  <li key={d.id}>
                    <span className="font-semibold">{d.application ?? d.service}</span>
                    {d.version ? <span className="font-mono"> {d.version}</span> : null}:{" "}
                    {[r.che, r.why].filter(Boolean).join(" ")}{" "}
                    <span className="inline-block">
                      <GoToPanel d={d} />
                    </span>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      )}
      {rel && (
        <p className="m-0" data-testid="rilasci-pianificati">
          {t("todo.stuckOnes.releases", { count: rel.planned })}
          {rel.late > 0 && (
            <>
              {" "}
              <span className="font-semibold text-flag">{t("todo.stuckOnes.releasesLate", { count: rel.late })}</span>
            </>
          )}{" "}
          <Link to="/releases" className="text-accent underline">
            {t("todo.stuckOnes.releasesLink")}
          </Link>
        </p>
      )}
    </div>
  );
}
