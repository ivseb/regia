import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { GovBody } from "../../api";
import { CabContext, cabSession } from "../../cabSessionApi";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { managesAll } from "../../responsabiliApi";
import { useT } from "../../i18n/react";
import { dayTime, BodyForm, DaRatificare, NewMeeting } from "../Governance";
import { CabInbox } from "./CabFile";

export function CabDesk(){
  const t=useT();
  const me=useMe();
  const bodies=useQuery({queryKey:["bodies","cab"],queryFn:cabSession.bodies});
  const meetings=useQuery({queryKey:["meetings","cab"],queryFn:cabSession.meetings});
  const manageable=(bodies.data?.items??[]).filter(b=>b.can_manage && !b.archived);
  const canCreate=me.data?.active_tenant?.permissions.some(p=>p==="*"||p==="portfolio.admin") || managesAll(me.data,"governance");
  const [creating,show]=useState(false);
  const [edit,setEdit]=useState<GovBody | "new">();
  const sessions=meetings.data?.items??[];
  const closed=sessions.filter(m=>m.status==="minuted"||m.status==="cancelled");
  const open=sessions.filter(m=>!closed.includes(m));
  return <CabContext.Provider value={true}>
    <PageHeader path={t("rilasci.desk.change")} title={t("rilasci.desk.cab")} />
    <main className="flex max-w-6xl flex-col gap-5 px-4 py-5 md:px-7" data-testid="cab-desk">
      <div className="flex flex-wrap items-center gap-2">
        {!!manageable.length && <button className="btn btn-primary" onClick={()=>show(!creating)}>{t("rilasci.desk.createSession")}</button>}
        <Link className="btn no-underline" to="/change/calendario">{t("rilasci.desk.calendar")}</Link>
        <Link className="btn no-underline" to="/configurazione/change/modelli">{t("rilasci.desk.models")}</Link>
        {canCreate && <button className="btn" onClick={()=>setEdit("new")}>{t("rilasci.desk.createBody")}</button>}
      </div>
      <ErrorNote error={bodies.error || meetings.error}/>
      {creating && <NewMeeting bodies={manageable} onDone={()=>show(false)}/>}
      {edit && <BodyForm key={edit==="new"?"new":edit.id} body={edit==="new"?undefined:edit} onDone={()=>setEdit(undefined)}/>}
      <CabInbox/>
      {(meetings.isPending||bodies.isPending) && <Loading/>}
      <section className="grid gap-4 md:grid-cols-2">
        {bodies.data?.items.map(b=><div key={b.id} className="flex min-w-0 flex-col gap-1 border-l-2 border-accent pl-3 [overflow-wrap:anywhere]">
          <strong>{b.name}</strong>
          <span>{[b.chair,b.secretary].filter(Boolean).join(" · ")}</span>
          <span>{t("lavoro.governance.quorum")} · {b.quorum_required}</span>
          {b.ratify_offsession && <><span>{t("rilasci.desk.ratify")}</span><DaRatificare bodyId={b.id} cab/></>}
          {b.can_edit && <button className="self-start text-accent underline" onClick={()=>setEdit(b)}>{t("rilasci.desk.configure")}</button>}
        </div>)}
      </section>
      {[open,closed.reverse()].map((group,i)=><section key={i} className="flex flex-col gap-2">
        <h2>{t(i?"rilasci.desk.historyTitle":"rilasci.desk.pending")}</h2>
        {!group.length && <span className="text-muted">{t("rilasci.desk.noMeetings")}</span>}
        {group.map(m=><Link className="flex min-w-0 flex-wrap items-center justify-between gap-2 border-t border-hair py-3 [overflow-wrap:anywhere]" key={m.id} to="/change/cab/sedute/$id" params={{id:m.id}}>
          <span>{m.body} · {m.title || dayTime(m.scheduled_at)}</span>
          <span>{dayTime(m.scheduled_at)} · {t(`lavoro.governance.status.${m.status}`)} · {m.decided}/{m.items}</span>
        </Link>)}
      </section>)}
    </main>
  </CabContext.Provider>;
}
