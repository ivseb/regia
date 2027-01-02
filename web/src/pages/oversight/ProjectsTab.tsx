// «Quali progetti guardare»: quelli che hanno bisogno di attenzione con il motivo scritto; quelli in regola a richiesta.
import { useState } from "react";
import type { OverseenProject } from "../../api/oversightApi";
import { usePages } from "../../components/Pages";
import { useT } from "../../i18n/react";
import { PathPanel } from "./PathPanel";
import { Cell, Head, linkButton, note, Row, Table } from "./table";
import { days, nextText, reasonText, type T } from "./words";

type Props = { scope: string; projects: OverseenProject[]; open: string; onOpen: (id: string) => void };

const TONE = { stalled: "text-danger", at_risk: "text-flag", watch: "" } as const;

export function ProjectsTab({ scope, projects, open, onOpen }: Props) {
  const t = useT();
  const bad = projects.filter((p) => p.state !== "ok");
  const good = projects.filter((p) => p.state === "ok");
  const [shown, setShown] = useState(false);
  // Chi arriva da un'altra scheda su un progetto in regola lo trova nella sua riga.
  const all = shown || good.some((p) => p.id === open);
  return (
    <div className="flex flex-wrap items-start gap-x-8 gap-y-6">
      <div className="flex min-w-0 flex-[999_1_600px] flex-col gap-3 max-sm:basis-full">
        {bad.length === 0 && <p className="m-0 text-muted">{t("projects.oversight.projects.none")}</p>}
        {bad.length > 0 && (
          <List scope={scope} rows={bad} open={open} onOpen={onOpen} last={t("projects.oversight.col.why")} />
        )}
        {good.length > 0 && (
          <button
            type="button"
            className={`${linkButton} self-start`}
            aria-expanded={all}
            onClick={() => setShown(!all)}
          >
            {t(all ? "projects.oversight.projects.hideOk" : "projects.oversight.projects.showOk", {
              count: good.length,
            })}
          </button>
        )}
        {all && good.length > 0 && (
          <List scope={scope} rows={good} open={open} onOpen={onOpen} last={t("projects.oversight.col.next")} />
        )}
      </div>
      {open && projects.some((p) => p.id === open) && (
        <PathPanel key={open} id={open} onClose={() => onOpen("")} className="min-w-0 flex-[1_1_360px]" />
      )}
    </div>
  );
}

function List({
  scope,
  rows,
  open,
  onOpen,
  last,
}: Omit<Props, "projects"> & { rows: OverseenProject[]; last: string }) {
  const t = useT();
  const paged = usePages(
    rows,
    scope + last,
    25,
    rows.findIndex((p) => p.id === open),
  );
  return (
    <>
      <Table
        testId="governo-progetti"
        head={[
          [t("projects.oversight.col.project"), "lg:w-[31%]"],
          [t("projects.oversight.col.phase"), "lg:w-[23%]"],
          [last, "lg:w-[46%]"],
        ]}
      >
        {paged.items.map((p) => (
          <Row key={p.id} on={p.id === open} testId={`governo-${p.key}`}>
            <Head>
              <button
                type="button"
                className={linkButton}
                aria-expanded={p.id === open}
                onClick={() => onOpen(p.id === open ? "" : p.id)}
              >
                {p.title}
              </button>
              <span className={note}>{[p.key, ...p.coordinators.map((x) => x.name)].join(" · ")}</span>
            </Head>
            <Cell name={t("projects.oversight.col.phase")}>
              {p.phase}
              <PhaseDays p={p} />
            </Cell>
            <Cell name={last}>{p.state === "ok" ? <Fine t={t} p={p} /> : <Why t={t} p={p} state={p.state} />}</Cell>
          </Row>
        ))}
      </Table>
      {rows.length > 25 && paged.controls}
    </>
  );
}

function PhaseDays({ p }: { p: OverseenProject }) {
  const t = useT();
  const over = p.max_days > 0 && p.days > p.max_days;
  return (
    <span className={`block text-[13px] ${over ? "text-danger" : "text-muted"}`}>
      {t(over ? "projects.oversight.phaseDaysOver" : "projects.oversight.phaseDays", {
        days: days(t, p.days),
        max: p.max_days,
      })}
    </span>
  );
}

function Why({ t, p, state }: { t: T; p: OverseenProject; state: keyof typeof TONE }) {
  return (
    <>
      <span className={`font-semibold ${TONE[state]}`}>{t(`projects.oversight.state.${state}`)}</span>
      {p.change && p.change !== "recovered" && (
        <span className="text-[13px] text-muted"> · {t(`projects.oversight.change.${p.change}`)}</span>
      )}
      {p.reasons.map((r, i) => (
        <span key={i} className="block">
          {reasonText(t, r)}
        </span>
      ))}
    </>
  );
}

function Fine({ t, p }: { t: T; p: OverseenProject }) {
  return (
    <>
      {nextText(t, p.next)}
      {p.change === "recovered" && (
        <span className="block text-[13px] text-ok">{t("projects.oversight.change.recoveredLine")}</span>
      )}
    </>
  );
}
