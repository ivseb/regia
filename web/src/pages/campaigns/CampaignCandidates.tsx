import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi } from "../../api";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { moneyShort } from "../../lib/money";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";

// Candidature: le richieste della campagna per gruppo e sottogruppo, chi è stato invitato al portale,
// le richieste ancora fuori dalla campagna e il workshop (le richieste di un gruppo all'ordine del giorno).

export function CampaignCandidates({ c }: { c: CampagnaPagina }) {
  const editable = c.can_manage && c.status !== "closed";
  return (
    <>
      <ByGroup c={c} editable={editable} />
      <Inviti c={c} editable={editable} />
      {editable && <InCampagna c={c} />}
      {editable && <ToBring c={c} />}
      {editable && c.status !== "draft" && <Workshop c={c} />}
    </>
  );
}

function ByGroup({ c, editable }: { c: CampagnaPagina; editable: boolean }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", c.id, "censimento"], queryFn: () => campagnaApi.census(c.id) });
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.cand.titolo")}>
      <SectionTitle>{t("campaign.cand.titolo")}</SectionTitle>
      {q.isLoading && <Loading />}
      {q.error && <ErrorNote error={q.error} />}
      {q.data && q.data.groups.length === 0 && (
        <p className="m-0 text-[13.5px] text-muted">{t(editable ? "campaign.cand.nessuna" : "campaign.cand.none")}</p>
      )}
      {q.data && q.data.groups.length > 0 && (
        <ul className="m-0 grid list-none gap-3 p-0 md:grid-cols-2 xl:grid-cols-3" data-testid="gruppi">
          {q.data.groups.map((g) => (
            <li key={g.value ?? "-"} className="flex min-w-0 flex-col gap-1.5 border border-hair p-3">
              <span className="font-semibold break-words">{g.value ? g.label : t("campaign.cand.noGroup")}</span>
              <span className="tabular text-[13px]">
                {t("campaign.richieste", { count: g.count })} · {moneyShort(g.amount_cents)}
              </span>
              <span className="text-[12.5px] text-muted">
                {t("campaign.cand.insideBeyond", { inside: g.inside_count, over: g.over_count })}
              </span>
              {g.without_estimate > 0 && (
                <span className="text-[12.5px] text-flag">
                  {t("campaign.cand.noEstimate", { count: g.without_estimate })}
                </span>
              )}
              {g.subgroups.length > 0 && (
                <ul className="m-0 mt-1 flex list-none flex-col gap-0.5 border-t border-hair p-0 pt-1.5 text-[12.5px]">
                  {g.subgroups.map((s) => (
                    <li key={s.value ?? "-"} className="flex justify-between gap-3">
                      <span className="min-w-0 break-words">{s.label}</span>
                      <span className="tabular shrink-0 text-muted">
                        {s.count} · {moneyShort(s.amount_cents)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Inviti({ c, editable }: { c: CampagnaPagina; editable: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const groups = useQuery({
    queryKey: ["campagne", c.id, "gruppi"],
    queryFn: () => campagnaApi.groups(c.id),
    enabled: editable,
  });
  const [member, setMember] = useState("");
  const [group, setGroup] = useState("");
  const invite = useSingleSubmission({
    mutationFn: () => campagnaApi.invite(c.id, { member_id: member, group_value: group || null }),
    onSuccess: async () => {
      setMember("");
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  const remove = useMutation({
    mutationFn: (m: string) => campagnaApi.uninvite(c.id, m),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["campagne"] }),
  });
  if (!editable && c.invites.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.inv.titolo")}>
      <SectionTitle>{t("campaign.inv.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">
        {c.status === "draft" ? t("campaign.inv.helpDraft") : t("campaign.inv.aiuto")}
      </p>
      {c.invites.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="elenco-inviti">
          {c.invites.map((i) => (
            <li key={i.member_id} className="flex flex-wrap items-center gap-x-4 gap-y-1 border border-hair p-2.5">
              <span className="min-w-0 flex-1 font-medium break-words">{i.name}</span>
              <span className="text-[12.5px] text-muted">
                {i.group_value ? i.group_label : t("campaign.inv.tutti")}
              </span>
              <span className="text-[12px] text-muted">
                {t("campaign.inv.il", { when: fmtDateTime(i.invited_at) })}
              </span>
              {editable && (
                <button
                  className="btn px-2 py-0.5"
                  onClick={() => remove.mutate(i.member_id)}
                  aria-label={t("campaign.inv.drop", { name: i.name })}
                >
                  {t("campaign.scad.remove")}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      <ErrorNote error={remove.error} />
      {editable && (
        <form
          className="flex flex-col gap-3 border border-hair p-3"
          aria-label={t("campaign.inv.nuovo")}
          onSubmit={(e) => {
            e.preventDefault();
            invite.mutate();
          }}
          data-testid="form-invito"
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("campaign.inv.persona")}</span>
              <EntitySelect
                kind="member"
                className="field"
                required
                noneLabel="—"
                value={member}
                onChange={setMember}
              />
            </label>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("campaign.inv.gruppo")}</span>
              <OptionSelect
                className="field"
                value={group}
                onChange={setGroup}
                noneLabel={t("campaign.inv.tutti")}
                options={groups.data?.groups.map((g) => ({ value: g.value, label: g.label })) ?? []}
              />
            </label>
          </div>
          <ErrorNote error={invite.error} />
          <div>
            <button className="btn btn-primary" disabled={invite.isPending || !member}>
              {t("campaign.inv.invite")}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}

/** Le richieste che sono nella campagna, con «Togli dalla campagna» (conferma in pagina). */
function InCampagna({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["campagne", c.id, "censimento"], queryFn: () => campagnaApi.census(c.id) });
  const [ask, setAsk] = useState<string | null>(null);
  const togli = useSingleSubmission({
    mutationFn: (key: string) => campagnaApi.removeRequest(c.id, key),
    onSuccess: async () => {
      setAsk(null);
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.drop.titolo")}>
      <SectionTitle>{t("campaign.drop.titolo")}</SectionTitle>
      <ul className="m-0 flex max-h-72 list-none flex-col gap-1 overflow-y-auto p-0" data-testid="in-campagna">
        {items.map((i) => (
          <li key={i.id} className="flex flex-col gap-1.5 border border-hair p-2">
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="min-w-0 flex-1 break-words">
                <span className="font-mono text-[12px] text-muted">{i.key}</span> {i.title}
              </span>
              {ask !== i.key && (
                <button
                  type="button"
                  className="btn touch-44 px-2 py-0.5"
                  onClick={() => setAsk(i.key)}
                  aria-label={t("campaign.drop.open", { key: i.key })}
                >
                  {t("campaign.drop.button")}
                </button>
              )}
            </span>
            {ask === i.key && (
              <div
                role="alertdialog"
                aria-labelledby={`togli-${i.id}`}
                className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
                data-testid="togli-conferma"
              >
                <p id={`togli-${i.id}`} className="m-0 text-[13px]">
                  {t("campaign.drop.conferma", { key: i.key })}
                </p>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    className="btn btn-primary touch-44"
                    disabled={togli.isPending}
                    onClick={() => togli.mutate(i.key)}
                  >
                    {t("campaign.drop.si")}
                  </button>
                  <button type="button" className="btn touch-44" onClick={() => setAsk(null)}>
                    {t("campaign.drop.annulla")}
                  </button>
                </div>
              </div>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={togli.error} />
    </section>
  );
}

function ToBring({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["campagne", c.id, "candidate"], queryFn: () => campagnaApi.candidates(c.id) });
  const [sel, setSel] = useState<string[]>([]);
  const add = useSingleSubmission({
    mutationFn: (b: { refs?: string[]; all?: boolean }) => campagnaApi.addRequests(c.id, b),
    onSuccess: async () => {
      setSel([]);
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  const items = q.data?.items ?? [];
  const senza = items.filter((i) => !i.campaign).length;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.port.titolo")}>
      <SectionTitle>{t("campaign.port.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.port.aiuto")}</p>
      {q.isLoading && <Loading />}
      {q.error && <ErrorNote error={q.error} />}
      {q.data && items.length === 0 && <p className="m-0 text-[13.5px] text-muted">{t("campaign.port.nessuna")}</p>}
      {items.length > 0 && (
        <>
          <ul className="m-0 flex max-h-72 list-none flex-col gap-1 overflow-y-auto p-0" data-testid="candidate">
            {items.map((i) => (
              <li key={i.id}>
                <label className="flex min-h-11 items-start gap-2 border border-hair p-2">
                  <input
                    type="checkbox"
                    className="mt-1"
                    checked={sel.includes(i.key)}
                    onChange={(e) => setSel((s) => (e.target.checked ? [...s, i.key] : s.filter((x) => x !== i.key)))}
                  />
                  <span className="flex min-w-0 flex-col">
                    <span className="break-words">
                      <span className="font-mono text-[12px] text-muted">{i.key}</span> {i.title}
                    </span>
                    <span className="text-[12px] text-muted">
                      {i.state}
                      {i.campaign ? ` · ${t("campaign.port.sposta", { name: i.campaign })}` : ""}
                    </span>
                  </span>
                </label>
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary"
              disabled={add.isPending || sel.length === 0}
              onClick={() => add.mutate({ refs: sel })}
            >
              {t("campaign.port.carriesChoices", { count: sel.length })}
            </button>
            <button className="btn" disabled={add.isPending || senza === 0} onClick={() => add.mutate({ all: true })}>
              {t("campaign.port.carryAll", { count: senza })}
            </button>
          </div>
        </>
      )}
      <ErrorNote error={add.error} />
    </section>
  );
}

function Workshop({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const groups = useQuery({ queryKey: ["campagne", c.id, "gruppi"], queryFn: () => campagnaApi.groups(c.id) });
  const today = new Date().toISOString().slice(0, 10);
  const meetings = useQuery({ queryKey: ["sedute", "da", today], queryFn: () => portfolioApi.meetings(today) });
  const [meeting, setMeeting] = useState("");
  const [group, setGroup] = useState("");
  const go = useSingleSubmission({
    mutationFn: () => campagnaApi.workshop(c.id, { meeting_id: meeting, group_value: group || null }),
  });
  const bodies = useQuery({ queryKey: ["bodies"], queryFn: portfolioApi.bodies });
  // Solo le sedute che la persona gestisce: nelle altre il server non accetterebbe i punti.
  const mine = new Set((bodies.data?.items ?? []).filter((b) => b.can_manage).map((b) => b.id));
  const aperte = (meetings.data?.items ?? []).filter(
    (m) => mine.has(m.body_id) && (m.status === "planned" || m.status === "convened"),
  );
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.ws.titolo")}>
      <SectionTitle>{t("campaign.ws.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.ws.aiuto")}</p>
      {meetings.data && bodies.data && aperte.length === 0 && !go.data && (
        <p className="m-0 text-[13px] text-flag">
          {t("campaign.ws.noMeeting")} <Link to="/governance">{t("campaign.ws.goToMeetings")}</Link>
        </p>
      )}
      {(aperte.length > 0 || go.data) && (
        <form
          className="flex flex-col gap-3 border border-hair p-3"
          onSubmit={(e) => {
            e.preventDefault();
            go.mutate();
          }}
          data-testid="form-workshop"
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("campaign.ws.seduta")}</span>
              <OptionSelect
                className="field"
                required
                value={meeting}
                onChange={setMeeting}
                placeholder={t("campaign.ws.choose")}
                options={aperte.map((m) => ({ value: m.id, label: `${m.body} · ${fmtDateTime(m.scheduled_at)}` }))}
              />
            </label>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("campaign.ws.gruppo")}</span>
              <OptionSelect
                className="field"
                value={group}
                onChange={setGroup}
                noneLabel={t("campaign.scad.tutti")}
                options={groups.data?.groups.map((g) => ({ value: g.value, label: g.label })) ?? []}
              />
            </label>
          </div>
          <ErrorNote error={go.error} />
          {go.data && (
            <p role="status" className="m-0 text-[13px]" data-testid="esito-workshop">
              {t("campaign.ws.esito", { added: go.data.added.length, already: go.data.already.length })}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-3">
            <button className="btn btn-primary" disabled={go.isPending || !meeting}>
              {t("campaign.ws.porta")}
            </button>
            <Link to="/governance" className="text-[13px]">
              {t("campaign.ws.goToMeetings")}
            </Link>
          </div>
        </form>
      )}
    </section>
  );
}
