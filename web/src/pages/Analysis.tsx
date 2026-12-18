import { BriefEntry } from "./BriefEntry";
import { tr } from "../i18n/core";
import { EntitySelect, Select } from "../select";
import { useEffect, useState } from "react";
import { moduleOn } from "../modules";
import { useMe } from "../shell";
import { canWriteEA, eaApi } from "../eaApi";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { projectsApi, projectKeys, type PlanItem } from "../projectsApi";
import { api, type ElementDetail, type Impact } from "../api";
import { CHANGE_KINDS, Criticality, ErrorNote, SectionTitle, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";
import { AiImpactProposals } from "./AiImpactProposals";
import { AiSubmitAnalysis } from "./AiSubmitAnalysis";
import { REMEDY_EVENT, takeRemedy, type RemedyEvent } from "./Rimedio";
import { BloccoErrore, NeedNote } from "./Blocchi";
import { Markdown } from "../markdown";
import { useAreeOrdine } from "./AreeOrdine";

// Analisi tecnica della richiesta (sdlc.md §4): asset citati, applicazioni proposte
// dalla composizione, impatti per applicazione con il team owner.

export const deliveryKind = (kind: string) => !["none", "verify", "pending"].includes(kind);

function decisions(): Record<string, string> {
  return {
    ...CHANGE_KINDS,
    none: tr("altro.regia.none"),
    verify: tr("altro.regia.verify"),
    pending: tr("altro.regia.pending"),
  };
}
export function TechnicalAnalysis({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const key = detail.element.key;
  const me = useMe();
  const nav = useNavigate();
  const architecture = moduleOn(me.data, "architecture");
  const permissions = me.data?.active_tenant?.permissions ?? [];
  const viewEA = architecture && (canWriteEA(permissions) || permissions.includes("element.read"));
  const origin = useQuery({
    queryKey: projectKeys.ofRequest(key),
    queryFn: () => projectsApi.ofRequest(key),
    enabled: !!detail.project_led,
    retry: false,
  });
  const project = detail.project_led && !origin.data?.cancelled ? origin.data?.project?.key : undefined;
  const parts = useQuery({
    queryKey: projectKeys.plan(project ?? ""),
    queryFn: () => projectsApi.plan(project!),
    enabled: !!project,
    retry: false,
  });
  const byImpact = new Map<string, PlanItem[]>();
  for (const wp of parts.data?.items ?? []) {
    if (wp.kind !== "work_package" || wp.restricted || !wp.key || !wp.impact?.key) continue;
    const linked = byImpact.get(wp.impact.key) ?? [];
    linked.push(wp);
    byImpact.set(wp.impact.key, linked);
  }
  const an = useQuery({ queryKey: ["analysis", key], queryFn: () => api.analysis(key) });
  const involved = [
    ...new Set(
      (an.data?.impacts ?? [])
        .filter((i) => i.change_kind !== "none" && i.state_category !== "cancelled")
        .map((i) => i.application_id),
    ),
  ];
  const createView = useInvioUnico({
    mutationFn: () =>
      eaApi.createDiagram({
        name: key + " · " + t("altro.regia.variant"),
        ref: key,
        kind: "free",
        layout: { notes: [], nodes: involved.map((id, i) => ({ id, x: (i % 4) * 195, y: Math.floor(i / 4) * 125 })) },
      }),
    onSuccess: (d) => {
      qc.invalidateQueries({ queryKey: ["ea"] });
      nav({ to: "/architettura/diagrammi/$id", params: { id: d.id } });
    },
  });
  const [citing, setCiting] = useState(false);
  const [adding, setAdding] = useState(false);
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets, enabled: citing });
  const [appId, setAppId] = useState("");
  const [kind, setKind] = useState("change");
  const [reason, setReason] = useState("");
  // «Coinvolgi un team» dalla sintesi (Percorso.tsx): la scheda si apre con il modulo del nuovo impatto.
  useEffect(() => {
    if (takeRemedy("add_impact")) setAdding(true);
    const on = (e: Event) => {
      if ((e as RemedyEvent).detail?.kind === "add_impact") setAdding(true);
    };
    window.addEventListener(REMEDY_EVENT, on);
    return () => window.removeEventListener(REMEDY_EVENT, on);
  }, []);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["analysis", key] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    onDone();
  };
  const cite = useMutation({ mutationFn: (id: string) => api.citeAsset(key, id), onSuccess: refresh });
  const uncite = useMutation({ mutationFn: (id: string) => api.unciteAsset(key, id), onSuccess: refresh });
  const createImpact = useInvioUnico({
    mutationFn: ({ application_id, proposed }: { application_id: string; proposed?: boolean }) =>
      api.createImpact(key, {
        application_id,
        change_kind: proposed ? "pending" : kind,
        technical_note: proposed || deliveryKind(kind) ? undefined : reason.trim(),
      }),
    onSuccess: () => {
      setAppId("");
      setReason("");
      setKind("change");
      setAdding(false);
      refresh();
    },
  });
  // L'ordine di priorità delle aree: lo dà chi può modificarle, e in portafoglio è fermo come loro (AreeOrdine.tsx).
  const ordine = useAreeOrdine(key, an.data?.impacts ?? [], !!an.data?.can_edit && !detail.frozen);
  if (!an.data) return <ErrorNote error={an.error} />;
  // In portafoglio il perimetro è fermo (lo dice la testata): le aree toccate si leggono, la stima di ognuna resta sulla sua scheda.
  const frozen = !!detail.frozen;
  const a = frozen ? { ...an.data, can_edit: false } : an.data;
  const cited = new Set(a.assets.map((x) => x.id));
  const impacted = new Set(a.impacts.map((x) => x.application_id));
  const totalDays = a.impacts.reduce(
    (n, i) =>
      n + (!deliveryKind(i.change_kind) || i.state_category === "cancelled" ? 0 : (i.estimate_effort_days ?? 0)),
    0,
  );
  const pending = a.impacts.filter(
    (i) => i.change_kind === "pending" && !["done", "cancelled"].includes(i.state_category),
  ).length;
  const missing = a.impacts.filter(
    (i) =>
      deliveryKind(i.change_kind) &&
      i.estimate_effort_days == null &&
      i.state_category !== "cancelled" &&
      i.state_category !== "done",
  ).length;
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle
        aside={
          a.impacts.length > 0 && (
            <span className="text-[12px] text-muted tabular">
              {t("lavoro.analysis.estimatedDays", { n: totalDays })}
              {pending > 0 && (
                <span className="text-flag">
                  {" "}
                  · {t("altro.regia.pending")} {pending}
                </span>
              )}
              {missing > 0 && <span className="text-flag"> · {t("lavoro.analysis.toEstimate", { n: missing })}</span>}
            </span>
          )
        }
      >
        {detail.project_led ? t("lavoro.elementpage.tabAreas") : t("lavoro.analysis.title")}
      </SectionTitle>
      {project ? (
        <div className="ux-callout">
          <span className="max-w-2xl text-[13px]">{t("progetti.contesto.stima")}</span>
          <Link
            to="/e/$key"
            params={{ key: project }}
            search={{ scheda: "piano" }}
            className="btn btn-primary no-underline"
          >
            {t("progetti.contesto.apri", { key: project })}
          </Link>
        </div>
      ) : (
        a.impacts.some((i) => deliveryKind(i.change_kind) && i.state_category !== "cancelled") && (
          <Link
            to="/richieste/$key/piano"
            params={{ key }}
            className="flex items-center justify-between border border-rule px-3 py-2 text-fg no-underline hover:border-accent hover:text-accent"
          >
            <span>
              <span className="font-semibold">{t("ondata2.c.plan.analysisLink")}</span>{" "}
              <span className="text-[12.5px] text-muted">
                {t("lavoro.analysis.planHint", {
                  n: a.impacts.filter((i) => deliveryKind(i.change_kind) && i.state_category !== "cancelled").length,
                })}
              </span>
            </span>
            <span aria-hidden="true">→</span>
          </Link>
        )
      )}

      <div className="flex flex-wrap items-center gap-2">
        <span className="label mr-1">{t("lavoro.analysis.assets")}</span>
        {a.assets.length === 0 && <span className="text-[12.5px] text-muted">{t("lavoro.analysis.noAssets")}</span>}
        {a.assets.map((x) => (
          <span key={x.id} className="inline-flex items-center gap-1.5 border border-rule px-2 py-0.5 text-[12.5px]">
            {x.name}
            {!frozen && (
              <button
                aria-label={t("lavoro.analysis.remove", { name: x.name })}
                className="text-muted hover:text-danger"
                onClick={() => uncite.mutate(x.id)}
              >
                ×
              </button>
            )}
          </span>
        ))}
        {frozen ? null : !citing ? (
          <button className="text-[12px] text-accent underline" onClick={() => setCiting(true)}>
            {t("lavoro.analysis.cite")}
          </button>
        ) : (
          <Select
            aria-label={t("lavoro.analysis.citeLabel")}
            className="field w-56 py-1"
            value=""
            onChange={(e) => {
              if (e.target.value) cite.mutate(e.target.value);
              setCiting(false);
            }}
          >
            <option value="">{t("lavoro.analysis.choose")}</option>
            {assets.data?.items
              .filter((x) => !cited.has(x.id))
              .map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
          </Select>
        )}
      </div>

      {a.can_edit && a.proposed.length > 0 && (
        <div className="flex flex-col gap-1 border-l-2 border-accent pl-3">
          <span className="text-[12.5px] text-muted">{t("lavoro.analysis.proposedHead")}</span>
          {a.proposed.map((p) => (
            <div key={p.application_id} className="flex flex-wrap items-center gap-2 text-[12.5px]">
              <span className="font-medium">{p.name}</span>
              <span className="text-muted">
                {t(p.relation === "uses" ? "lavoro.analysis.usedBy" : "lavoro.analysis.partOf")} {p.via} ·{" "}
                {p.team ?? t("lavoro.analysis.noTeam")}
              </span>
              <button
                className="text-accent underline"
                disabled={createImpact.isPending}
                onClick={() => createImpact.mutate({ application_id: p.application_id, proposed: true })}
              >
                {t("lavoro.analysis.openImpactLower")}
              </button>
            </div>
          ))}
        </div>
      )}

      {architecture && canWriteEA(permissions) && involved.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" className="btn" disabled={createView.isPending} onClick={() => createView.mutate()}>
            {t("altro.regia.fromRequest")}
          </button>
          <span className="max-w-lg text-[12px] text-muted">{t("altro.regia.fromHint")}</span>
          <ErrorNote error={createView.error} />
        </div>
      )}
      <p className="text-[13px] text-muted">{t("altro.regia.decide")}</p>
      {pending > 0 && <p className="m-0 text-[13px] text-flag">{t("altro.regia.pendingHelp")}</p>}
      {ordine.note}
      {ordine.live}
      {a.impacts.length > 0 && (
        <div className="@container/impatti min-w-0 overflow-x-auto">
          <table className="ux-impacts w-full border-collapse text-[13px]">
            <thead>
              <tr className="label h-8 text-left">
                {ordine.column && (
                  <th scope="col" className="border-b border-rule pr-2">
                    {t("richieste.ordine.col")}
                  </th>
                )}
                <th scope="col" className="border-b border-rule pr-2">
                  {t("lavoro.analysis.colImpact")}
                </th>
                <th scope="col" className="border-b border-rule px-2">
                  {t("lavoro.analysis.colApplication")}
                </th>
                <th scope="col" className="border-b border-rule px-2">
                  {t("lavoro.analysis.colTeam")}
                </th>
                <th scope="col" className="border-b border-rule px-2 text-right">
                  {t("lavoro.analysis.colDays")}
                </th>
                <th scope="col" className="border-b border-rule pl-2">
                  {t("lavoro.analysis.colStage")}
                </th>
              </tr>
            </thead>
            <tbody>
              {a.impacts.map((i) => (
                <tr
                  key={i.id}
                  className={`border-b border-hair ${i.state_category === "cancelled" ? "text-muted line-through" : ""}`}
                >
                  {ordine.column && ordine.cell(i)}
                  <td className="ux-impact-id py-1.5 pr-2 font-mono text-[12px]">
                    <Link to="/e/$key" params={{ key: i.key }} className="text-accent no-underline hover:underline">
                      {i.key}
                    </Link>
                  </td>
                  <td className="ux-impact-name px-2 py-1.5">
                    <span className="font-semibold">{i.application}</span>{" "}
                    <span className="text-muted">· {decisions()[i.change_kind] ?? i.change_kind}</span>
                    <div className="flex flex-wrap gap-3 text-[12px]">
                      {viewEA && (
                        <Link
                          to="/architettura/mappa"
                          search={{ nodo: i.application_key }}
                          className="text-accent underline"
                        >
                          {t("altro.regia.seeMap")}
                        </Link>
                      )}
                      {i.change_kind === "pending" && (
                        <Link
                          to="/e/$key"
                          params={{ key: i.key }}
                          search={{ scheda: "dettagli" }}
                          className="font-semibold text-accent underline"
                        >
                          {t("altro.regia.chooseAction")}
                        </Link>
                      )}
                      {i.change_kind === "verify" && (
                        <Link
                          to="/e/$key"
                          params={{ key: i.key }}
                          search={{ scheda: "requisiti" }}
                          className="text-accent underline"
                        >
                          {t("altro.regia.checks")}
                        </Link>
                      )}
                    </div>
                    {!deliveryKind(i.change_kind) && i.technical_note && (
                      <span className="block text-muted">{i.technical_note}</span>
                    )}
                    {byImpact
                      .get(i.key)
                      ?.some(
                        (w) =>
                          w.state_category !== "cancelled" &&
                          (!deliveryKind(i.change_kind) || w.estimate_effort_days !== i.estimate_effort_days),
                      ) && (
                      <strong className="block text-flag">
                        {t(deliveryKind(i.change_kind) ? "altro.regia.mismatch" : "altro.regia.legacy")}
                      </strong>
                    )}
                    {byImpact.get(i.key)?.map((wp) => (
                      <Link key={wp.id} to="/e/$key" params={{ key: wp.key }} className="ux-wp-link">
                        {t("progetti.contesto.parte", { key: wp.key })} · {wp.state}
                      </Link>
                    ))}
                    {i.depends_on.length > 0 && (
                      <span className="block text-[11.5px] text-muted">
                        {t("lavoro.analysis.after", { list: i.depends_on.join(", ") })}
                      </span>
                    )}
                  </td>
                  <td className="ux-impact-team px-2 py-1.5">
                    <span className="text-muted @min-[40rem]/impatti:hidden">{t("lavoro.analysis.colTeam")} · </span>
                    {i.team ?? <span className="text-flag">{t("lavoro.analysis.none")}</span>}
                  </td>
                  <td className="ux-impact-days px-2 py-1.5 text-right tabular">
                    <span className="text-muted @min-[40rem]/impatti:hidden">{t("ux.days")} · </span>
                    {!deliveryKind(i.change_kind)
                      ? "—"
                      : (i.estimate_effort_days ?? <span className="text-flag">—</span>)}
                  </td>
                  <td className="ux-impact-state py-1.5 pl-2">
                    <span className="ux-tag">{i.state}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {a.can_edit && <BriefEntry analysis={{ request: key, existing: impacted, refresh }} />}
      <AiSubmitAnalysis request={key} canEdit={a.can_edit} onChanged={refresh} />
      <AiImpactProposals request={key} canEdit={a.can_edit} onCreated={refresh} />

      {a.can_edit &&
        (!adding ? (
          <button className="self-start text-[12px] text-accent underline" onClick={() => setAdding(true)}>
            {t("lavoro.analysis.addImpact")}
          </button>
        ) : (
          <form
            className="flex flex-wrap items-end gap-2"
            data-rimedio="add_impact"
            onSubmit={(e) => {
              e.preventDefault();
              createImpact.mutate({ application_id: appId });
            }}
          >
            {/* Etichette visibili sopra i due selettori: chi arriva da «Coinvolgi un team» sa cosa scegliere. */}
            <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
              <span className="label">{t("ondata2.c.analysis.application")}</span>
              <EntitySelect
                kind="application"
                aria-label={t("ondata2.c.analysis.application")}
                className="field min-w-0"
                required
                noneLabel={t("lavoro.analysis.applicationNone")}
                filter={(o) => !impacted.has(o.value)}
                value={appId}
                onChange={setAppId}
              />
            </label>
            {!deliveryKind(kind) && (
              <label className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="label">{t("altro.regia.why")}</span>
                <input
                  className="field"
                  required={kind !== "pending"}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
                <small>{t("altro.regia.whyEdit")}</small>
              </label>
            )}
            <label className="flex w-44 flex-col gap-1">
              <span className="label">{t("ondata2.c.analysis.changeKind")}</span>
              <Select
                aria-label={t("ondata2.c.analysis.changeKind")}
                className="field"
                value={kind}
                onChange={(e) => setKind(e.target.value)}
              >
                {Object.entries(decisions()).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </label>
            <button className="btn btn-primary" disabled={createImpact.isPending}>
              {t("lavoro.analysis.openImpact")}
            </button>
            <button type="button" className="btn" onClick={() => setAdding(false)}>
              {t("lavoro.analysis.cancel")}
            </button>
          </form>
        ))}
      <ErrorNote error={cite.error ?? uncite.error ?? createImpact.error ?? ordine.error} />
    </section>
  );
}

/** Dati dell'impatto nel suo dettaglio: richiesta, applicazione, team, stima, nota tecnica. */
export function ImpactFacts({ impact, onDone }: { impact: Impact; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [days, setDays] = useState(impact.estimate_effort_days?.toString() ?? "");
  const [note, setNote] = useState(impact.technical_note);
  const [kind, setKind] = useState(impact.change_kind);
  const [deps, setDeps] = useState(impact.depends_on.join(", "));
  const save = useMutation({
    mutationFn: () =>
      api.updateImpact(impact.id, {
        estimate_effort_days: !deliveryKind(kind) || days.trim() === "" ? undefined : Number(days.replace(",", ".")),
        // Il campo svuotato toglie la stima: prima restava quella vecchia, senza dirlo.
        clear: days.trim() === "" && impact.estimate_effort_days != null ? ["estimate_effort_days"] : undefined,
        technical_note: note,
        change_kind: kind,
        depends_on: !deliveryKind(kind)
          ? []
          : deps
              .split(/[\s,]+/)
              .map((d) => d.trim())
              .filter(Boolean),
      }),
    onSuccess: () => {
      setEditing(false);
      qc.invalidateQueries({ queryKey: ["analysis"] });
      onDone();
    },
  });
  const rows: [string, React.ReactNode][] = [
    [
      t("lavoro.analysis.request"),
      <Link to="/e/$key" params={{ key: impact.request_key }} className="text-accent no-underline hover:underline">
        {impact.request_key} · {impact.request_title}
      </Link>,
    ],
    [t("lavoro.analysis.colApplication"), impact.application],
    [
      t("lavoro.analysis.criticality"),
      <Criticality value={impact.criticality} critical={impact.supports_critical_function} />,
    ],
    [t("lavoro.analysis.teamOwner"), impact.team ?? "—"],
    [t("lavoro.analysis.intervention"), decisions()[impact.change_kind] ?? impact.change_kind],
    [
      t("lavoro.analysis.estimate"),
      impact.estimate_effort_days != null ? t("lavoro.analysis.personDays", { n: impact.estimate_effort_days }) : "—",
    ],
    [t("lavoro.analysis.dependsOn"), impact.depends_on.join(", ") || "—"],
  ];
  // Il posto nell'ordine di priorità della richiesta: si legge qui, si cambia nella scheda delle aree della richiesta.
  if (impact.priority != null)
    rows.splice(2, 0, [
      t("richieste.ordine.col"),
      <span className="tabular" data-testid="area-priorita-scheda">
        {impact.priority}
      </span>,
    ]);
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={
          !editing && (
            <button className="text-[12px] text-accent underline" onClick={() => setEditing(true)}>
              {t("lavoro.analysis.update")}
            </button>
          )
        }
      >
        {t("lavoro.analysis.colImpact")}
      </SectionTitle>
      {!editing ? (
        <>
          <dl className="m-0 grid grid-cols-[120px_minmax(0,1fr)]">
            {rows.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="border-b border-hair py-1.5 text-muted">{k}</dt>
                <dd className="m-0 border-b border-hair py-1.5">{v}</dd>
              </div>
            ))}
          </dl>
          {impact.technical_note && <Markdown text={impact.technical_note} />}
        </>
      ) : (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <div className="flex flex-wrap gap-2">
            <label className="flex w-32 flex-col gap-1">
              <span className="label">{t("lavoro.analysis.daysPerPerson")}</span>
              <input
                className="field"
                inputMode="decimal"
                disabled={!deliveryKind(kind)}
                value={days}
                onChange={(e) => setDays(e.target.value)}
              />
            </label>
            <label className="flex w-48 flex-col gap-1">
              <span className="label">{t("lavoro.analysis.intervention")}</span>
              <Select className="field" value={kind} onChange={(e) => setKind(e.target.value)}>
                {Object.entries(decisions()).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex min-w-0 flex-[1_1_160px] flex-col gap-1">
              <span className="label">{t("lavoro.analysis.dependsOn")}</span>
              <input
                className="field font-mono"
                disabled={!deliveryKind(kind)}
                value={deps}
                onChange={(e) => setDeps(e.target.value)}
                placeholder="DEM-12, DEM-13"
              />
            </label>
          </div>
          {/* Sotto la riga, a tutta larghezza: nella colonna stretta dei giorni andrebbe a capo parola per parola. */}
          {!deliveryKind(kind) && <p className="text-[13px] text-flag">{t("altro.regia.outside")}</p>}
          {deliveryKind(kind) && impact.estimate_needed && (
            <NeedNote need={impact.estimate_needed} elementKey={impact.key} compact named />
          )}
          <label className="flex flex-col gap-1">
            <span className="label">{t(deliveryKind(kind) ? "lavoro.analysis.title" : "altro.regia.why")}</span>
            <textarea
              className="field min-h-24"
              required={kind === "none" || kind === "verify"}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("lavoro.analysis.save")}
            </button>
            <button type="button" className="btn" onClick={() => setEditing(false)}>
              {t("lavoro.analysis.cancel")}
            </button>
          </div>
          <BloccoErrore error={save.error} elementKey={impact.key} />
        </form>
      )}
    </section>
  );
}
