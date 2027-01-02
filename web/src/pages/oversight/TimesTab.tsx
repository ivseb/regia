// «Tempi»: quanto ci mettono i team a rispondere e quanto restano i progetti in ogni fase. Mai i nomi delle persone.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { oversightApi, oversightKeys, type PhaseTime, type TeamTime } from "../../api/oversightApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Cell, Head, note, Row, Table } from "./table";
import { days } from "./words";

export function TimesTab({ canConfigure }: { canConfigure: boolean }) {
  const t = useT();
  const q = useQuery({ queryKey: [...oversightKeys.all, "times"], queryFn: oversightApi.times });
  const d = q.data;
  return (
    <div className="flex flex-col gap-8">
      {q.isLoading && <Loading />}
      <ErrorNote error={q.error} />
      {d && !d.teams.length && !d.phases.length && (
        <p className="m-0 text-muted">{t("projects.oversight.times.none")}</p>
      )}
      {d && d.teams.length > 0 && <Teams rows={d.teams} canConfigure={canConfigure} />}
      {d && d.phases.length > 0 && <Phases rows={d.phases} />}
    </div>
  );
}

const title = "m-0 text-[17px] font-bold";
const slow = (x: TeamTime) => x.limit > 0 && x.median > x.limit;

function Teams({ rows, canConfigure }: { rows: TeamTime[]; canConfigure: boolean }) {
  const t = useT();
  const top = Math.max(1, ...rows.map((x) => Math.max(x.median, x.limit)));
  return (
    <section className="flex flex-col gap-2" aria-labelledby="governo-team">
      <h2 id="governo-team" className={title}>
        {t("projects.oversight.teams.title")}
      </h2>
      <p className={`m-0 max-w-[78ch] ${note}`}>{t("projects.oversight.teams.note")}</p>
      <Table
        testId="tempi-dei-team"
        head={[
          [t("projects.oversight.col.team"), "lg:w-[30%]"],
          [t("projects.oversight.col.median"), "lg:w-[34%]"],
          [t("projects.oversight.col.limit"), "lg:w-[14%]"],
          [t("projects.oversight.col.inTime"), "lg:w-[22%]"],
        ]}
      >
        {rows.map((x) => (
          <Row key={`${x.coordinator}${x.team}`}>
            <Head>
              <span className="font-semibold">{x.coordinator ? t("projects.oversight.coordinator") : x.team}</span>
              {x.coordinator && <span className={note}>{t("projects.oversight.teams.compiles")}</span>}
            </Head>
            <Cell name={t("projects.oversight.col.median")}>
              <span className="flex items-center gap-3">
                <Bar value={x.median / top} limit={x.limit / top} over={slow(x)} />
                <span className={slow(x) ? "font-semibold text-danger" : ""}>{days(t, x.median)}</span>
              </span>
            </Cell>
            <Cell name={t("projects.oversight.col.limit")}>
              {x.limit ? days(t, x.limit) : t("projects.oversight.noLimit")}
            </Cell>
            <Cell name={t("projects.oversight.col.inTime")}>
              {t("projects.oversight.ofTotal", { n: x.in_time, total: x.answers })}
            </Cell>
          </Row>
        ))}
      </Table>
      {rows.filter(slow).map((x) => (
        <p key={`${x.coordinator}${x.team}`} className="m-0 max-w-[78ch]">
          {t(x.coordinator ? "projects.oversight.teams.slowCoordinator" : "projects.oversight.teams.slow", {
            team: x.team,
          })}{" "}
          {canConfigure && (
            <Link
              to="/settings/elements/$type"
              params={{ type: "project" }}
              search={{ tab: "reviews", review: x.type }}
              className="text-accent underline"
            >
              {t("projects.oversight.teams.change")}
            </Link>
          )}
        </p>
      ))}
    </section>
  );
}

/** La barra del tempo di solito con una tacca sul termine; il numero accanto dice la stessa cosa a chi non la vede. */
function Bar({ value, limit, over }: { value: number; limit: number; over: boolean }) {
  return (
    <span aria-hidden="true" className="relative h-3 w-36 shrink-0 rounded-[3px] bg-hair">
      <span
        className={`absolute inset-y-0 left-0 rounded-[3px] ${over ? "bg-danger" : "bg-accent"}`}
        style={{ width: `${value * 100}%` }}
      />
      {limit > 0 && (
        <span className="absolute -inset-y-1 w-0.5 bg-fg" style={{ left: `calc(${limit * 100}% - 1px)` }} />
      )}
    </span>
  );
}

function Phases({ rows }: { rows: PhaseTime[] }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-2" aria-labelledby="governo-fasi">
      <h2 id="governo-fasi" className={title}>
        {t("projects.oversight.phases.title")}
      </h2>
      <Table
        testId="tempi-delle-fasi"
        head={[
          [t("projects.oversight.col.phase"), "lg:w-[30%]"],
          [t("projects.oversight.col.usually"), "lg:w-[20%]"],
          [t("projects.oversight.col.max"), "lg:w-[16%]"],
          [t("projects.oversight.col.overNow"), "lg:w-[34%]"],
        ]}
      >
        {rows.map((x) => (
          <Row key={`${x.process}${x.phase}`}>
            <Head>
              <span className="font-semibold">{x.phase}</span>
              {x.process && <span className={note}>{x.process}</span>}
            </Head>
            <Cell
              name={t("projects.oversight.col.usually")}
              className={
                x.median !== null && x.max_days > 0 && x.median > x.max_days ? "font-semibold text-danger" : ""
              }
            >
              {x.median === null ? t("projects.oversight.phases.noneLeft") : days(t, x.median)}
            </Cell>
            <Cell name={t("projects.oversight.col.max")}>
              {x.max_days ? days(t, x.max_days) : t("projects.oversight.noLimit")}
            </Cell>
            <Cell name={t("projects.oversight.col.overNow")}>
              {x.over.length ? x.over.join(", ") : x.max_days ? t("projects.oversight.nobody") : "–"}
            </Cell>
          </Row>
        ))}
      </Table>
    </section>
  );
}
