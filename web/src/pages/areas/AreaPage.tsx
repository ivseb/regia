import { moduleOn } from "../../modules";
import { useT } from "../../i18n/react";
import { Select } from "../../select";
import { MyConditions } from "./MyConditions";
import { AssignedTests } from "./AssignedTests";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { areasApi } from "../../workAreasApi";
import { ErrorNote, Loading, date } from "../../ui";
import { useLabels, Field, panel } from "./Fields";
import { useMe } from "../../shell";
import { Preparation } from "./Preparation";
import { useAreaScope, refreshArea } from "./AreaScope";
import { Defects } from "./Defects";

export function AreaPage() {
  const l = useLabels();
  const t = useT();
  const me = useMe().data;
  const testing = moduleOn(me, "testing");
  const member = me?.active_tenant?.member_id ?? "";
  const [mine, setMine] = useState(false);
  const { data, error, isPending, area, select } = useAreaScope(member, true);
  const q = useQuery({
    ...refreshArea,
    queryKey: ["areas", "items", area, mine],
    queryFn: () => areasApi.items(area, mine),
    enabled: !!data?.explore,
  });
  if (isPending) return <Loading />;
  if (error || !data) return <ErrorNote error={error} />;
  return (
    <div className="mx-auto grid w-full max-w-5xl gap-5 px-4 py-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="m-0 text-2xl font-bold">{l("title")}</h1>
        {data.admin && (
          <Link className="btn" to="/settings/work-areas">
            {l("manage")}
          </Link>
        )}
      </div>
      <MyConditions items={data.conditions} />
      {testing && <AssignedTests tasks={data.tasks} />}
      {(data.areas.length > 1 || data.explore) && (
        <Field label={t("areas.scope")}>
          <Select
            aria-label={t("areas.scope")}
            className="field min-h-11"
            value={area}
            onChange={(e) => select(e.target.value)}
          >
            <option value="">{l("myAreas")}</option>
            {data.areas.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
            {data.explore && <option value="all">{l("explore")}</option>}
          </Select>
        </Field>
      )}
      {data.areas
        .filter((a) => !area || a.id === area)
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
            <label>
              <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} /> {l("mine")}
            </label>
          </div>
          <ErrorNote error={q.error} />
          {q.isPending && <Loading />}
          {q.data?.length === 0 && <p className="m-0 text-muted">{l("empty")}</p>}
          {q.data?.map((x, i) => (
            <article className="grid gap-1 border-t border-hair pt-3" key={x.ref ?? i}>
              <span className="text-sm text-muted">
                {[x.area, x.owner, x.milestone && date(x.milestone)].filter(Boolean).join(" · ")}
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
      {testing && data.planning && <Preparation area={area} />}
      <Defects areas={data.areas} area={area} />
    </div>
  );
}
