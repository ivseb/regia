import { moduleOn } from "../../modules";
import { MyConditions } from "./MyConditions";
import { AssignedTests } from "./AssignedTests";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { programsApi } from "../../api/programsApi";
import { ErrorNote, Loading, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useLabels, panel } from "./Fields";
import { PortfolioTabs } from "../../components/portfolio-ui";
import { PageHeader, useMe } from "../../shell";
import { Preparation } from "./Preparation";
import { useHeaderScope, refreshScope } from "./ScopePicker";
import { Defects } from "./Defects";

export function ProgramPage() {
  const l = useLabels();
  const t = useT();
  const me = useMe().data;
  const testing = moduleOn(me, "testing");
  const member = me?.active_tenant?.member_id ?? "";
  const [mine, setMine] = useState(false);
  const { data, error, isPending, program } = useHeaderScope(member, true);
  const q = useQuery({
    ...refreshScope,
    queryKey: ["programs", "items", program, mine],
    queryFn: () => programsApi.items(program, mine),
    enabled: !!data?.explore,
  });
  if (isPending) return <Loading />;
  if (error || !data) return <ErrorNote error={error} />;
  return (
    <>
      <PageHeader
        path={t("programs.path")}
        title={t("programs.title")}
        actions={
          data.admin && (
            <Link className="btn min-h-11" to="/settings/programs">
              {l("manage")}
            </Link>
          )
        }
      />
      <PortfolioTabs />
      <div className="grid w-full max-w-5xl gap-5 px-4 py-6 md:px-7">
        <MyConditions items={data.conditions} />
        {testing && <AssignedTests tasks={data.tasks} />}
        {data.programs
          .filter((a) => !program || a.id === program)
          .map((a) => (
            <div className="flex flex-wrap gap-2 text-sm" key={a.id}>
              <strong>{a.name}</strong>
              {a.duties.map((x) => (
                <span className="text-muted" key={x}>
                  {l(x)}
                </span>
              ))}
            </div>
          ))}
        {data.explore && (
          <section className={panel}>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="m-0 text-lg font-bold">{l("items")}</h2>
              {(mine || q.data?.length !== 0) && (
                <label>
                  <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} /> {l("mine")}
                </label>
              )}
            </div>
            <ErrorNote error={q.error} />
            {q.isPending && <Loading />}
            {q.data?.length === 0 && <p className="m-0 text-muted">{l(mine ? "empty" : "nothingYet")}</p>}
            {q.data?.map((x, i) => (
              <article className="grid gap-1 border-t border-hair pt-3" key={x.ref ?? i}>
                <span className="text-sm text-muted">
                  {[x.program, x.owner, x.milestone && date(x.milestone)].filter(Boolean).join(" · ")}
                </span>
                {x.ref ? (
                  <Link className="font-semibold text-accent underline" to="/e/$key" params={{ key: x.ref }}>
                    {x.ref} · {x.title}
                  </Link>
                ) : (
                  <strong>{x.title}</strong>
                )}
                {x.summary && <span>{x.summary}</span>}
                {!x.ref && <small>{l("onlySummary")}</small>}
              </article>
            ))}
          </section>
        )}
        {testing && data.planning && <Preparation program={program} />}
        <Defects programs={data.programs} program={program} />
      </div>
    </>
  );
}
