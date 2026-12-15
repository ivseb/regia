import { Select } from "../select";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../api";
import { adminApi } from "../adminApi";
import { useT } from "../i18n/react";
import { ErrorNote, SectionTitle } from "../ui";
import { useMe } from "../shell";

type Profile = { scope: "off" | "group" | "all"; group_id: string };
type Gap = { id: string; started_at: string; resumed_at: string | null };
type Info = { profile: Profile; open: number; unowned: number; services: number; gaps: Gap[] };
const url = "/tenant/cve-profile";

function Recovery({ gap }: { gap: Gap }) {
  const t = useT();
  const [note,setNote] = useState("");
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: () => call<void>("POST", "/tenant/cve-gaps/" + gap.id, { evidence: note.trim() }),
    onSuccess: () => qc.invalidateQueries({queryKey: ["cve-profile"]}),
  });
  return <section className="flex flex-col gap-2 border-l-4 border-flag px-3 py-1">
    <strong>{t("adozione.gap")} · {new Date(gap.started_at).toLocaleString()} – {gap.resumed_at ? new Date(gap.resumed_at).toLocaleString() : t("adozione.paused")}</strong>
    {gap.resumed_at && <>
      <span>{t("adozione.check")}</span>
      <Link to="/configurazione/collegamenti">{t("adozione.receipts")}</Link>
      <label className="flex flex-col gap-1">{t("adozione.evidence")}
        <input className="field" value={note} maxLength={500} onChange={e => setNote(e.target.value)} />
      </label>
      <button className="btn self-start" disabled={note.trim().length<5 || save.isPending} onClick={() => save.mutate()}>{t("adozione.confirm")}</button>
      <ErrorNote error={save.error} />
    </>}
  </section>;
}

export function CVEProfile({ on, disabling }: { on: boolean; disabling: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const [draft,setDraft] = useState<Profile>();
  const q = useQuery({ queryKey:["cve-profile"], queryFn:()=>call<Info>("GET",url), enabled:admin });
  const selected = draft ?? q.data?.profile;
  const groups = useQuery({queryKey:["admin","cve-groups"],queryFn:adminApi.groups,enabled:admin && selected?.scope==="group"});
  const save = useMutation({
    mutationFn:(profile:Profile)=>call<Profile>("PUT",url,profile),
    onSuccess:async()=>{ await qc.invalidateQueries({queryKey:["cve-profile"]}); setDraft(undefined); }
  });
  if (!admin || !q.data || !selected) return <ErrorNote error={q.error} />;
  return <section className="flex flex-col gap-3 border border-hair p-4" data-testid="cve-profile">
    <SectionTitle>{t("adozione.title")}</SectionTitle>
    <p className="m-0">{t("adozione.intro")}</p>
    <div className="flex flex-wrap items-end gap-3">
      <label className="flex min-w-0 flex-col gap-1">{t("adozione.scope")}
        <Select className="field" disabled={save.isPending} value={selected.scope} onChange={e=>{setDraft({scope:e.target.value as Profile["scope"], group_id:""});save.reset();}}>
          <option value="off">{t("adozione.off")}</option>
          <option value="group">{t("adozione.group")}</option>
          <option value="all">{t("adozione.all")}</option>
        </Select>
      </label>
      {selected.scope==="group" && <label className="flex min-w-0 flex-col gap-1">{t("adozione.group")}
        <Select className="field" disabled={save.isPending} value={selected.group_id} onChange={e=>setDraft({...selected, group_id:e.target.value})}>
          <option value="">{t("adozione.choose")}</option>
          {(groups.data?.items ?? []).filter(g=>!g.system).map(g=><option key={g.id} value={g.id}>{g.name}</option>)}
        </Select>
      </label>}
      <button className="btn" disabled={!draft || save.isPending || (selected.scope==="group" && !selected.group_id)} onClick={()=>save.mutate(selected)}>{t("adozione.apply")}</button>
    </div>
    {!draft && save.isSuccess && <span role="status" className="text-ok">{t("adozione.saved")}</span>}
    <ErrorNote error={save.error ?? groups.error} />
    <div className="text-muted">{t("adozione.impact",{services:q.data.services,open:q.data.open,unowned:q.data.unowned})}</div>
    {(disabling || !on) && <strong role="alert" className="text-flag">{t("adozione.warning")}</strong>}
    {q.data.gaps.map(gap=><Recovery key={gap.id} gap={gap} />)}
  </section>;
}
