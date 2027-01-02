// «Chi aspetta chi»: le risposte, i questionari, le decisioni e i passaggi attesi. Di partenza solo quelli in ritardo.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { oversightApi, type OverseenProject, type Wait } from "../../api/oversightApi";
import { usePages } from "../../components/Pages";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Cell, Head, note, Row, Table } from "./table";
import { days, holdsText, team, termText, waitText } from "./words";

type Props = { scope: string; waits: Wait[]; names: Map<string, OverseenProject>; canAct: boolean };

export function WaitsTab({ scope, waits, names, canAct }: Props) {
  const t = useT();
  const [onlyLate, setOnlyLate] = useState(true);
  const rows = waits.filter((w) => !onlyLate || w.late > 0);
  const paged = usePages(rows, scope + onlyLate);
  const late = waits.some((w) => w.late > 0);
  return (
    <div className="flex flex-col gap-3">
      {waits.length > 0 && (
        <label className="touch-44 flex items-center gap-2 self-start">
          <input type="checkbox" checked={onlyLate} onChange={(e) => setOnlyLate(e.target.checked)} />
          {t("projects.oversight.waits.onlyLate")}
        </label>
      )}
      {rows.length === 0 && (
        <p className="m-0 text-muted">
          {t(waits.length ? "projects.oversight.waits.noneLate" : "projects.oversight.waits.none")}
        </p>
      )}
      {rows.length > 0 && (
        <Table
          testId="chi-aspetta-chi"
          head={[
            [t("projects.oversight.col.who"), "lg:w-[22%]"],
            [t("projects.oversight.col.missing"), "lg:w-[27%]"],
            [t("projects.oversight.col.since"), "lg:w-[16%]"],
            [t("projects.oversight.col.holds"), "lg:w-[21%]"],
            ...(canAct && late ? [["", "lg:w-[14%]"] as [string, string]] : []),
          ]}
        >
          {paged.items.map((w) => (
            <WaitRow key={w.kind + w.id} w={w} project={names.get(w.project_id)} action={canAct && late} />
          ))}
        </Table>
      )}
      {rows.length > 25 && paged.controls}
    </div>
  );
}

function WaitRow({ w, project, action }: { w: Wait; project?: OverseenProject; action: boolean }) {
  const t = useT();
  const remind = useMutation({ mutationFn: () => oversightApi.remind(w) });
  const title = project?.title ?? "";
  return (
    <Row testId={`attesa-${w.kind}-${project?.key ?? ""}`}>
      <Head>
        <span className="font-semibold">{team(t, w)}</span>
        {w.late > 0 && !!w.people?.length && <span className={note}>{w.people.join(", ")}</span>}
      </Head>
      <Cell name={t("projects.oversight.col.missing")}>
        {waitText(t, w)}
        <span className={note}>{title}</span>
      </Cell>
      <Cell name={t("projects.oversight.col.since")}>
        {days(t, w.days)}
        <span className={`block text-[13px] ${w.late > 0 ? "text-danger" : "text-muted"}`}>{termText(t, w)}</span>
      </Cell>
      <Cell name={t("projects.oversight.col.holds")}>{holdsText(t, w)}</Cell>
      {action && (
        <Cell>
          {w.late > 0 && !w.reminded && !remind.isSuccess && (
            <button
              type="button"
              className="btn"
              disabled={remind.isPending}
              aria-label={t("projects.oversight.waits.remindFor", { what: waitText(t, w), project: title })}
              onClick={() => remind.mutate()}
            >
              {t("projects.oversight.waits.remind")}
            </button>
          )}
          <span role="status" className={remind.isSuccess ? "text-ok" : "text-muted"}>
            {remind.isSuccess
              ? t("projects.oversight.waits.reminded")
              : w.reminded
                ? t("projects.oversight.waits.recent")
                : ""}
          </span>
          <ErrorNote error={remind.error} />
        </Cell>
      )}
    </Row>
  );
}
