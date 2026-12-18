import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi } from "../../api";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { moneyShort } from "../../money";
import { EntitySelect, OptionSelect } from "../../select";
import { ErrorNote, Loading, SectionTitle, useInvioUnico } from "../../ui";
import { campagnaApi, type CampagnaPagina } from "../../campagnaApi";

// Candidature: le richieste della campagna per gruppo e sottogruppo, chi è stato invitato al portale,
// le richieste ancora fuori dalla campagna e il workshop (le richieste di un gruppo all'ordine del giorno).

export function CampagnaCandidature({ c }: { c: CampagnaPagina }) {
  const editable = c.can_manage && c.status !== "closed";
  return (
    <>
      <PerGruppo c={c} />
      <Inviti c={c} editable={editable} />
      {editable && <InCampagna c={c} />}
      {editable && <DaPortare c={c} />}
      {c.can_manage && c.status !== "draft" && <Workshop c={c} />}
    </>
  );
}

function PerGruppo({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", c.id, "censimento"], queryFn: () => campagnaApi.census(c.id) });
  return (
    <section className="flex flex-col gap-3" aria-label={t("campagna.cand.titolo")}>
      <SectionTitle>{t("campagna.cand.titolo")}</SectionTitle>
      {q.isLoading && <Loading />}
      {q.error && <ErrorNote error={q.error} />}
      {q.data && q.data.groups.length === 0 && (
        <p className="m-0 text-[13.5px] text-muted">{t("campagna.cand.nessuna")}</p>
      )}
      {q.data && q.data.groups.length > 0 && (
        <ul className="m-0 grid list-none gap-3 p-0 md:grid-cols-2 xl:grid-cols-3" data-testid="gruppi">
          {q.data.groups.map((g) => (
            <li key={g.value ?? "-"} className="flex min-w-0 flex-col gap-1.5 border border-hair p-3">
              <span className="font-semibold break-words">{g.value ? g.label : t("campagna.cand.senzaGruppo")}</span>
              <span className="tabular text-[13px]">
                {t("campagna.richieste", { count: g.count })} · {moneyShort(g.amount_cents)}
              </span>
              <span className="text-[12.5px] text-muted">
                {t("campagna.cand.dentroOltre", { inside: g.inside_count, over: g.over_count })}
              </span>
              {g.without_estimate > 0 && (
                <span className="text-[12.5px] text-flag">
                  {t("campagna.cand.senzaStima", { count: g.without_estimate })}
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
  const invite = useInvioUnico({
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
  return (
    <section className="flex flex-col gap-3" aria-label={t("campagna.inv.titolo")}>
      <SectionTitle>{t("campagna.inv.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">
        {c.status === "draft" ? t("campagna.inv.aiutoBozza") : t("campagna.inv.aiuto")}
      </p>
      {c.invites.length === 0 && <p className="m-0 text-[13.5px] text-muted">{t("campagna.inv.nessuno")}</p>}
      {c.invites.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="elenco-inviti">
          {c.invites.map((i) => (
            <li key={i.member_id} className="flex flex-wrap items-center gap-x-4 gap-y-1 border border-hair p-2.5">
              <span className="min-w-0 flex-1 font-medium break-words">{i.name}</span>
              <span className="text-[12.5px] text-muted">
                {i.group_value ? i.group_label : t("campagna.inv.tutti")}
              </span>
              <span className="text-[12px] text-muted">
                {t("campagna.inv.il", { when: fmtDateTime(i.invited_at) })}
              </span>
              {editable && (
                <button
                  className="btn px-2 py-0.5"
                  onClick={() => remove.mutate(i.member_id)}
                  aria-label={t("campagna.inv.togli", { name: i.name })}
                >
                  {t("campagna.scad.rimuovi")}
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
          aria-label={t("campagna.inv.nuovo")}
          onSubmit={(e) => {
            e.preventDefault();
            invite.mutate();
          }}
          data-testid="form-invito"
        >
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("campagna.inv.persona")}</span>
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
              <span className="label text-muted">{t("campagna.inv.gruppo")}</span>
              <OptionSelect
                className="field"
                value={group}
                onChange={setGroup}
                noneLabel={t("campagna.inv.tutti")}
                options={groups.data?.groups.map((g) => ({ value: g.value, label: g.label })) ?? []}
              />
            </label>
          </div>
          <ErrorNote error={invite.error} />
          <div>
            <button className="btn btn-primary" disabled={invite.isPending || !member}>
              {t("campagna.inv.invita")}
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
  const togli = useInvioUnico({
    mutationFn: (key: string) => campagnaApi.removeRequest(c.id, key),
    onSuccess: async () => {
      setAsk(null);
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campagna.togli.titolo")}>
      <SectionTitle>{t("campagna.togli.titolo")}</SectionTitle>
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
                  aria-label={t("campagna.togli.apri", { key: i.key })}
                >
                  {t("campagna.togli.bottone")}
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
                  {t("campagna.togli.conferma", { key: i.key })}
                </p>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    className="btn btn-primary touch-44"
                    disabled={togli.isPending}
                    onClick={() => togli.mutate(i.key)}
                  >
                    {t("campagna.togli.si")}
                  </button>
                  <button type="button" className="btn touch-44" onClick={() => setAsk(null)}>
                    {t("campagna.togli.annulla")}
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

function DaPortare({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["campagne", c.id, "candidate"], queryFn: () => campagnaApi.candidates(c.id) });
  const [sel, setSel] = useState<string[]>([]);
  const add = useInvioUnico({
    mutationFn: (b: { refs?: string[]; all?: boolean }) => campagnaApi.addRequests(c.id, b),
    onSuccess: async () => {
      setSel([]);
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  const items = q.data?.items ?? [];
  const senza = items.filter((i) => !i.campaign).length;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campagna.port.titolo")}>
      <SectionTitle>{t("campagna.port.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campagna.port.aiuto")}</p>
      {q.isLoading && <Loading />}
      {q.error && <ErrorNote error={q.error} />}
      {q.data && items.length === 0 && <p className="m-0 text-[13.5px] text-muted">{t("campagna.port.nessuna")}</p>}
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
                      {i.campaign ? ` · ${t("campagna.port.sposta", { name: i.campaign })}` : ""}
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
              {t("campagna.port.portaScelte", { count: sel.length })}
            </button>
            <button className="btn" disabled={add.isPending || senza === 0} onClick={() => add.mutate({ all: true })}>
              {t("campagna.port.portaTutte", { count: senza })}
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
  const go = useInvioUnico({
    mutationFn: () => campagnaApi.workshop(c.id, { meeting_id: meeting, group_value: group || null }),
  });
  const aperte = (meetings.data?.items ?? []).filter((m) => m.status === "planned" || m.status === "convened");
  return (
    <section className="flex flex-col gap-3" aria-label={t("campagna.ws.titolo")}>
      <SectionTitle>{t("campagna.ws.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campagna.ws.aiuto")}</p>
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
            <span className="label text-muted">{t("campagna.ws.seduta")}</span>
            <OptionSelect
              className="field"
              required
              value={meeting}
              onChange={setMeeting}
              placeholder={t("campagna.ws.scegli")}
              options={aperte.map((m) => ({ value: m.id, label: `${m.body} · ${fmtDateTime(m.scheduled_at)}` }))}
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label text-muted">{t("campagna.ws.gruppo")}</span>
            <OptionSelect
              className="field"
              value={group}
              onChange={setGroup}
              noneLabel={t("campagna.scad.tutti")}
              options={groups.data?.groups.map((g) => ({ value: g.value, label: g.label })) ?? []}
            />
          </label>
        </div>
        {meetings.data && aperte.length === 0 && (
          <p className="m-0 text-[13px] text-flag">{t("campagna.ws.nessunaSeduta")}</p>
        )}
        <ErrorNote error={go.error} />
        {go.data && (
          <p role="status" className="m-0 text-[13px]" data-testid="esito-workshop">
            {t("campagna.ws.esito", { added: go.data.added.length, already: go.data.already.length })}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-3">
          <button className="btn btn-primary" disabled={go.isPending || !meeting}>
            {t("campagna.ws.porta")}
          </button>
          <Link to="/governance" className="text-[13px]">
            {t("campagna.ws.vaiSedute")}
          </Link>
        </div>
      </form>
    </section>
  );
}
