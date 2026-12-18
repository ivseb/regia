// Ciò che «Da fare» dice senza essere lavoro della persona (verifica di usabilità P8, L1, L32): i suoi
// progetti fermi con chi deve decidere, le finestre di seduta ancora quiete in una riga, i rilasci
// pianificati. Nessuna di queste voci entra nel totale.
import { Link } from "@tanstack/react-router";
import { useT } from "../i18n/react";
import type { Todo } from "../dafareApi";
import { fmtDate } from "../i18n/format";
import { Card, Chip, Section, SECTION_ID } from "./DaFareParti";
import { waitingText } from "./DaFareSezioni";
import { racconta, VaiAlPannello } from "./devsecops/Decidere";

/** «I tuoi progetti fermi»: le approvazioni aperte sui progetti di cui sono PM, da quanto e chi manca. */
export function ProgettiFermi({ items }: { items: NonNullable<Todo["stalled"]> }) {
  const t = useT();
  return (
    <Section
      id={SECTION_ID.stalled}
      title={t("dafare.fermi.stalled.title")}
      count={items.length}
      hint={t("dafare.fermi.stalled.hint")}
    >
      {items.map((it) =>
        it.note === "to_ask" ? (
          // L1: il cancello della fase corrente c'è, si può chiedere e nessuno lo ha chiesto.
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
                {t("dafare.fermi.stalled.toAsk", { phase: it.state ?? "" })}
              </span>
            </div>
            {it.key && (
              <Link to="/e/$key" params={{ key: it.key }} className="btn touch-44 self-start no-underline">
                {t("dafare.fermi.stalled.openPlan")}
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
                  t("dafare.s.project", { key: it.context_key ?? "", title: it.context ?? "" }),
                  t("dafare.fermi.stalled.what", { stage: it.state ?? "" }),
                  it.assignee ? t("firma.voce.chi", { who: it.assignee }) : t("firma.voce.nessuno"),
                  it.since ? waitingText(t, it.since) : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </div>
            {it.due && (
              <div className="flex flex-wrap gap-1.5">
                <Chip tone={it.late ? "danger" : "flag"}>
                  {t(it.late ? "dafare.s.late" : "dafare.s.due", { date: fmtDate(it.due) })}
                </Chip>
              </div>
            )}
            {it.key && (
              <Link to="/e/$key" params={{ key: it.key }} className="btn touch-44 self-start no-underline">
                {t("dafare.fermi.stalled.open")}
              </Link>
            )}
          </Card>
        ),
      )}
    </Section>
  );
}

/** Le righe sole: finestre di seduta senza prenotazioni, rilasci pianificati e in ritardo. */
export function RigheSole({ data }: { data: Todo }) {
  const t = useT();
  const quiet = data.quiet_windows ?? 0;
  const rel = data.releases;
  const dec = data.to_decide;
  if (quiet === 0 && !rel && !dec) return null;
  return (
    <div className="flex flex-col gap-3 text-[13px]">
      {quiet > 0 && (
        <p className="m-0" data-testid="finestre-quiete">
          {t("dafare.fermi.quiet", { count: quiet })}{" "}
          <Link to="/governance" className="text-accent underline">
            {t("dafare.fermi.quietLink")}
          </Link>
        </p>
      )}
      {dec && (
        <div className="m-0 flex flex-col gap-1" data-testid="devsecops-da-decidere">
          <p className="m-0">
            <span className="font-semibold">{t("dafare.fermi.decide", { count: dec.count })}</span>{" "}
            {t("dafare.fermi.decideIn", { count: dec.products })}{" "}
            <Link to="/devsecops" className="text-accent underline">
              {t("dafare.fermi.decideLink")}
            </Link>
          </p>
          {/* L32: quale applicazione e quale versione, che cosa si aspetta, e dove si decide (i primi 3, poi il totale). */}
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
                    {[r.che, r.perche].filter(Boolean).join(" ")}{" "}
                    <span className="inline-block">
                      <VaiAlPannello d={d} />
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
          {t("dafare.fermi.releases", { count: rel.planned })}
          {rel.late > 0 && (
            <>
              {" "}
              <span className="font-semibold text-flag">{t("dafare.fermi.releasesLate", { count: rel.late })}</span>
            </>
          )}{" "}
          <Link to="/rilasci" className="text-accent underline">
            {t("dafare.fermi.releasesLink")}
          </Link>
        </p>
      )}
    </div>
  );
}
