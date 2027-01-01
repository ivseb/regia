// «Da fare» riunisce le sezioni nell’ordine della pagina. Ogni sezione legge i propri dati e gestisce le azioni locali.

import { CabInbox } from "../cab/CabFile";
import { moduleOn } from "../../modules";
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { todoApi } from "../../api/todoApi";
import { DoneNote, type DoneMsg } from "./TodoParts";
import { BenefitDeadlines } from "../demand/Benefits";
import { Focus } from "./Priority";
import { openAssigned } from "./priorityTasks";
import { MoreSections } from "./TodoSections";
import { TodoConditions } from "./TodoConditions";
import { DaFareAgenda } from "../agenda/DaFareAgenda";
import { workApi } from "../../api/workApi";
import { AccessTodo } from "../access/AccessTodo";
import { ProgramEntry } from "../programs/ProgramEntry";
import { WhoYouAreForRegia } from "./TodoRole";
import { StalledProjects } from "./TodoStalled";
import { TodoOverview } from "./TodoOverview";
import { JumpBar, EmptyDone } from "./TodoNavigation";
import { Today } from "./TodoToday";
import { Decisions } from "./TodoDecisions";
import { Reviews } from "./TodoReviews";
import { Verifications } from "./TodoVerifications";
import { Impacts } from "./TodoImpacts";
import { TimeAndReports } from "./TodoTimeAndReports";
import { Mentions } from "./TodoMentions";
import { ConfigChanges } from "./TodoConfigChanges";

export function DaFare() {
  const t = useT();
  const todo = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo });
  const data = todo.data;
  const total = data?.counts.total ?? 0;
  const active = useMe().data;
  const withWork = moduleOn(active, "work");
  const mine = useQuery({ queryKey: ["work", "me"], queryFn: workApi.mine, enabled: withWork });
  const todayItems = useMemo(() => openAssigned(mine.data?.items ?? []), [mine.data]);
  const [msg, setMsg] = useState<DoneMsg>("");

  return (
    <>
      <PageHeader
        path={t("todo.path")}
        title={t("todo.title")}
        nota={
          <p className="m-0 text-muted" aria-live="polite">
            {todo.isPending ? (
              t("todo.loading")
            ) : total > 0 ? (
              <strong className="text-fg">{t("todo.summaryDetail", { n: total })}</strong>
            ) : (
              ""
            )}
            {!!data?.counts.waiting && (
              <span className="ml-2 inline-block">{t("todo.waitCount", { n: data.counts.waiting })}</span>
            )}
            {data && todayItems.length > 0 && <> {t("todo.stuckOnes.summaryWork", { count: todayItems.length })}</>}
            <DoneNote msg={msg} />
          </p>
        }
        actions={
          <>
            <ProgramEntry />
            <Link to="/notifications" className="btn no-underline">
              {t("todo.activity")}
            </Link>
          </>
        }
      />
      <div className="ux-todo flex flex-col gap-3 px-4 pb-12 md:gap-4 md:px-7">
        <WhoYouAreForRegia todo={data} />
        <CabInbox />
        <ErrorNote error={todo.error} />
        {todo.isPending && <Loading className="text-muted" />}
        {data && total > 0 && <JumpBar data={data} hasToday={withWork && todayItems.length > 0} />}
        <div className="grid min-w-0 grid-cols-1 gap-x-10 gap-y-3 xl:grid-cols-[minmax(0,64rem)_minmax(220px,280px)]">
          {data && <TodoOverview data={data} />}
          <div className="flex min-w-0 flex-col gap-5 xl:col-start-1 xl:row-start-1">
            {data && (
              <>
                {total === 0 && <EmptyDone data={data} work={withWork ? todayItems.length : 0} />}
                {data.counts.more && <p className="m-0 text-[12.5px] text-muted">{t("todo.more")}</p>}
                {/* Il lavoro di oggi (storie, task, bug assegnati) è il lavoro vero: in cima, non in fondo. */}
                {withWork && todayItems.length > 0 && <Today items={todayItems} loading={false} />}
                <Focus data={data} work={todayItems} />
                {moduleOn(active, "demand") && <BenefitDeadlines />}
                <Decisions items={data.decisions} onDone={setMsg} />
                <MoreSections data={data} only={["requests", "meetings", "deadlines", "risks"]} onDone={setMsg} />
                <TodoConditions items={data.conditions ?? []} />
                <DaFareAgenda items={data.agenda ?? []} />
                <Reviews items={data.reviews} />
                <Verifications items={data.verifications} />
                <Impacts items={data.impacts} />
                <MoreSections data={data} only={["projects"]} onDone={setMsg} />
                <StalledProjects items={data.stalled ?? []} />
                <TimeAndReports weeks={data.time} reports={data.reports} />
                <MoreSections
                  data={data}
                  only={["tests", "security", "audit", "checks", "setup", "readings", "audit_watch", "waiting"]}
                  onDone={setMsg}
                />
                <Mentions data={data} />
                <ConfigChanges items={data.config_proposals} />
                <AccessTodo />
              </>
            )}
            {withWork && todayItems.length === 0 && <Today items={todayItems} loading={mine.isPending} />}
          </div>
        </div>
      </div>
    </>
  );
}
