// Schede di dettaglio di rischio, incidente e fornitore ICT nella pagina dell'elemento
// (piano, passo 20). Si caricano solo per questi tipi.
import { DecisionPath } from "../approvals/DecisionPath";
import { useRegulations } from "../../lib/regulations";
import { EntitySelect, Select } from "../../components/select";
import { useReadOnlyGate } from "../../components/fields";
import { Suspense, lazy, useEffect, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { ErrorNote, SectionTitle, date, Loading, useSingleSubmission } from "../../components/ui";
import {
  EVENT_KINDS,
  NOTIFICATION_STATUS,
  TREATMENTS,
  SUBSTITUTABILITY,
  riskApi,
  type Contract,
  type ContractInput,
  type IncidentInput,
  type IncidentView,
  type Notification,
  type NoticePrefill,
  type PhaseMove,
  type ProviderView,
  type RiskView,
} from "../../api/riskApi";
import { RiskControlsPanel } from "../grc/ControlLiving";
import { moneyExact } from "../../lib/money";
import {
  Countdown,
  Fact,
  Facts,
  Heatmap,
  RefList,
  ScoreBadge,
  dateTime,
  euroCents,
  fromLocalInput,
  toLocalInput,
} from "../../components/riskUi";
import { tr } from "../../i18n/core";
import { fmtNumber, loc } from "../../i18n/format";
import { fmtMinutes } from "../continuity/continuityModel";
import { DurationInput } from "../continuity/ui";
import { IncidentBreach } from "./IncidentBreach";
import { REMEDY_EVENT, RISK_FORM_HASH, takeRemedy, type RemedyEvent } from "../../components/Remedy";
import { Markdown } from "../../components/markdown";
import { ConfirmStep } from "../../components/ConfirmStep";

export default function GrcDetail({ refKey, type }: { refKey: string; type: string }) {
  if (type === "risk") return <RiskDetail refKey={refKey} />;
  if (type === "incident") return <IncidentDetail refKey={refKey} />;
  if (type === "ict_provider") return <ProviderDetail refKey={refKey} />;
  return null;
}

function useRefresh(refKey: string) {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["risk"] });
    qc.invalidateQueries({ queryKey: ["grc", "risk-controls"] });
    qc.invalidateQueries({ queryKey: ["element", refKey] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    qc.invalidateQueries({ queryKey: ["links", refKey] });
  };
}

function Edit({
  on,
  onClick,
  label = tr("governance.compliancesections.modifica"),
}: {
  on: boolean;
  onClick: () => void;
  label?: string;
}) {
  if (!on) return null;
  return (
    <button className="text-[12px] text-accent underline" onClick={onClick}>
      {label}
    </button>
  );
}

// ---------------------------------------------------------------------
// Rischio

function RiskDetail({ refKey }: { refKey: string }) {
  const view = useQuery({ queryKey: ["risk", "risk", refKey], queryFn: () => riskApi.risk(refKey) });
  const r0 = useReadOnlyGate(view.data);
  // «Apri “Valuta e tratta”» (rimedio dei controlli del ciclo del rischio, o il pannello Campi):
  // arrivati qui da un'altra scheda il modulo si apre subito; già qui, all'evento.
  const [editing, setEditing] = useState<"" | "assessment" | "accept">("");
  useEffect(() => {
    // Dopo il disegno (un disegno scartato non consuma il rimedio annunciato). L'indirizzo con
    // #valuta-e-tratta vale anche se la scheda arriva tardi (prima apertura, rete lenta).
    if (takeRemedy("risk_assessment") || window.location.hash === `#${RISK_FORM_HASH}`) setEditing("assessment");
    const on = (e: Event) => {
      if ((e as RemedyEvent).detail?.kind !== "risk_assessment") return;
      takeRemedy("risk_assessment");
      setEditing("assessment");
    };
    window.addEventListener(REMEDY_EVENT, on);
    return () => window.removeEventListener(REMEDY_EVENT, on);
  }, []);
  const r = r0;
  if (view.error) return <ErrorNote error={view.error} />;
  if (!r) return <Loading className="m-0 text-muted" />;
  const cells = (s: RiskView["inherent"]) =>
    r.matrix.likelihood.flatMap((l) =>
      r.matrix.impact.map((i) => {
        const score = l.value * i.value;
        const band = r.matrix.bands.find((b) => score >= b.min && score <= b.max);
        const here = s && s.likelihood === l.value && s.impact === i.value;
        return {
          likelihood: l.value,
          impact: i.value,
          score,
          band: band?.key ?? "",
          tone: band?.tone ?? "neutral",
          count: here ? 1 : 0,
          keys: here ? [r.key] : [],
        };
      }),
    );
  return (
    <>
      <section
        id={RISK_FORM_HASH}
        className="flex scroll-mt-24 flex-col gap-2"
        aria-label={tr("governance.riskdetail.valutazione")}
        data-rimedio="risk_assessment"
      >
        <SectionTitle
          aside={
            <Edit
              on={r.can.treat && editing === ""}
              onClick={() => setEditing("assessment")}
              label={tr("governance.riskdetail.assess_and_treat")}
            />
          }
        >
          {tr("governance.riskdetail.assessment_2", { name: r.matrix.name })}
        </SectionTitle>
        {r.can.treat && editing === "" && <NextRiskStep r={r} onOpen={() => setEditing("assessment")} />}
        {/* A chi non può valutarlo si dice in una riga che la valutazione manca; agli altri lo dice il prossimo passo. */}
        {!r.inherent && !(r.can.treat && r.can.edit) && editing === "" && (
          <p className="m-0 text-[13px] text-muted">{tr("risks.detail.notAssessed")}</p>
        )}
        {editing === "assessment" && r.can.treat ? (
          <AssessmentForm r={r} refKey={refKey} onDone={() => setEditing("")} />
        ) : (
          <Facts>
            {r.category && <Fact k={tr("governance.requirements.categoria")}>{r.category}</Fact>}
            {r.inherent && (
              <Fact k={tr("governance.riskdetail.inerente")}>
                <ScoreBadge score={r.inherent} matrix={r.matrix} />
                <span className="block text-[12px] text-muted">
                  {r.inherent.likelihood_name} × {r.inherent.impact_name}
                </span>
              </Fact>
            )}
            {r.residual && (
              <Fact k={tr("governance.riskdetail.residuo")}>
                <ScoreBadge score={r.residual} matrix={r.matrix} />
                <span className="block text-[12px] text-muted">
                  {r.residual.likelihood_name} × {r.residual.impact_name}
                </span>
              </Fact>
            )}
            {r.treatment_name && <Fact k={tr("governance.riskdetail.trattamento")}>{r.treatment_name}</Fact>}
            {r.treatment_plan && (
              <Fact k={tr("governance.riskdetail.piano")}>
                <Markdown text={r.treatment_plan} />
              </Fact>
            )}
            {r.treatment_due && <Fact k={tr("governance.riskdetail.treatment_deadline")}>{date(r.treatment_due)}</Fact>}
            {r.review_due && <Fact k={tr("governance.riskdetail.next_review")}>{date(r.review_due)}</Fact>}
            {r.owner && <Fact k={tr("governance.riskdetail.holder")}>{r.owner}</Fact>}
            {/* «Nessuna» conta solo quando il trattamento scelto è accettare il rischio: l'accettazione è ciò che manca. */}
            {(r.acceptance !== "none" || r.treatment === "accept") && (
              <Fact k={tr("governance.riskdetail.accettazione")}>
                {r.acceptance_name}
                {r.accepted_until && r.acceptance !== "none" && (
                  <span className="text-muted tabular">
                    {tr("governance.riskdetail.until_date", { date: date(r.accepted_until) })}
                  </span>
                )}
              </Fact>
            )}
          </Facts>
        )}
        {r.route && <DecisionPath route={r.route} />}
        {r.acceptance === "pending" && (
          <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.decisions_are_in_tab")}</p>
        )}
        {r.can.request_acceptance && editing === "" && (
          <button className="btn self-start" onClick={() => setEditing("accept")}>
            {tr("governance.riskdetail.request_residual_acceptance")}
          </button>
        )}
        {editing === "accept" && <AcceptForm refKey={refKey} onDone={() => setEditing("")} />}
      </section>
      {(r.inherent || r.residual) && (
        <section
          className="grid grid-cols-1 gap-6 sm:grid-cols-2"
          aria-label={tr("governance.riskdetail.position_on_matrix")}
        >
          {r.inherent && (
            <Heatmap
              matrix={r.matrix}
              cells={cells(r.inherent)}
              label={tr("governance.riskdetail.inherent_risk")}
              title={tr("governance.riskdetail.inerente")}
              legend={false}
            />
          )}
          {r.residual && (
            <Heatmap
              matrix={r.matrix}
              cells={cells(r.residual)}
              label={tr("governance.requirements.residual_risk")}
              title={tr("governance.riskdetail.residuo")}
              legend={false}
            />
          )}
        </section>
      )}
      <RiskLinks r={r} refKey={refKey} />
    </>
  );
}

/**
 * Il passo successivo del rischio: «Valuta» è un passaggio di fase,
 * ma probabilità, impatto e trattamento si scrivono in «Valuta e tratta». Qui si dice cosa manca
 * perché il ciclo vada avanti, con il pulsante che apre il modulo.
 */
function NextRiskStep({ r, onOpen }: { r: RiskView; onOpen: () => void }) {
  if (r.acceptance === "pending") return null;
  let what = "";
  if (!r.inherent) {
    // La valutazione inerente la scrive chi amministra i rischi (nel modulo è in sola lettura per gli altri).
    if (!r.can.edit) return null;
    what = tr("risks.detail.next.inerente");
  } else if (!r.treatment) what = tr("risks.detail.next.trattamento");
  else if (r.treatment === "accept" && !r.residual) what = tr("risks.detail.next.residuo");
  else if (r.treatment !== "accept" && (!r.treatment_plan || !r.treatment_due)) what = tr("risks.detail.next.piano");
  if (!what) return null;
  return (
    <div
      className="flex flex-wrap items-center gap-x-3 gap-y-1.5 border-l-2 border-accent pl-3 text-[13px]"
      data-testid="rischio-prossimo-passo"
    >
      <span className="flex min-w-0 flex-[1_1_18rem] flex-col">
        <span className="label text-accent">{tr("risks.detail.next")}</span>
        <span>{what}</span>
      </span>
      <button type="button" className="btn btn-primary" onClick={onOpen}>
        {tr("governance.riskdetail.assess_and_treat")}
      </button>
    </div>
  );
}

function AssessmentForm({ r, refKey, onDone }: { r: RiskView; refKey: string; onDone: () => void }) {
  const refresh = useRefresh(refKey);
  const [f, setF] = useState({
    category: r.category,
    il: r.inherent?.likelihood ?? 0,
    ii: r.inherent?.impact ?? 0,
    rl: r.residual?.likelihood ?? 0,
    ri: r.residual?.impact ?? 0,
    treatment: r.treatment ?? "",
    plan: r.treatment_plan,
    due: r.treatment_due ?? "",
    review: r.review_due ?? "",
    owner: r.owner_id ?? "",
  });
  const save = useMutation({
    mutationFn: () =>
      riskApi.updateRisk(refKey, {
        ...(r.can.edit
          ? {
              category: f.category,
              inherent_likelihood: f.il,
              inherent_impact: f.ii,
              ...(f.owner !== (r.owner_id ?? "") ? { owner_id: f.owner } : {}),
            }
          : {}),
        residual_likelihood: f.rl,
        residual_impact: f.ri,
        treatment: f.treatment,
        treatment_plan: f.plan,
        treatment_due: f.due,
        review_due: f.review,
      }),
    onSuccess: () => {
      refresh();
      onDone();
    },
  });
  const sel = (
    label: string,
    v: number,
    set: (n: number) => void,
    levels: { value: number; name: string }[],
    disabled = false,
  ) => (
    <label className="flex w-44 flex-col gap-1">
      <span className="label">{label}</span>
      <Select className="field" value={v} disabled={disabled} onChange={(e) => set(Number(e.target.value))}>
        <option value={0}>{tr("governance.riskdetail.to_assess")}</option>
        {levels.map((x) => (
          <option key={x.value} value={x.value}>
            {x.value} · {x.name}
          </option>
        ))}
      </Select>
    </label>
  );
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        {sel(
          tr("governance.riskdetail.inherent_likelihood"),
          f.il,
          (n) => setF({ ...f, il: n }),
          r.matrix.likelihood,
          !r.can.edit,
        )}
        {sel(
          tr("governance.riskdetail.inherent_impact"),
          f.ii,
          (n) => setF({ ...f, ii: n }),
          r.matrix.impact,
          !r.can.edit,
        )}
        {sel(tr("governance.riskdetail.residual_likelihood"), f.rl, (n) => setF({ ...f, rl: n }), r.matrix.likelihood)}
        {sel(tr("governance.riskdetail.residual_impact"), f.ri, (n) => setF({ ...f, ri: n }), r.matrix.impact)}
      </div>
      <div className="flex flex-wrap gap-3">
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.trattamento")}</span>
          <Select className="field" value={f.treatment} onChange={(e) => setF({ ...f, treatment: e.target.value })}>
            <option value="">—</option>
            {Object.entries(TREATMENTS).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.treatment_deadline")}</span>
          <input className="field" type="date" value={f.due} onChange={(e) => setF({ ...f, due: e.target.value })} />
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.next_review")}</span>
          <input
            className="field"
            type="date"
            value={f.review}
            onChange={(e) => setF({ ...f, review: e.target.value })}
          />
        </label>
        {r.can.edit && (
          <>
            <label className="flex min-w-0 flex-[1_1_160px] flex-col gap-1">
              <span className="label">{tr("governance.requirements.categoria")}</span>
              <input className="field" value={f.category} onChange={(e) => setF({ ...f, category: e.target.value })} />
            </label>
            <label className="flex w-48 flex-col gap-1">
              <span className="label">{tr("governance.riskdetail.holder")}</span>
              <EntitySelect
                kind="member"
                noneLabel="—"
                className="field"
                value={f.owner}
                onChange={(v) => setF({ ...f, owner: v })}
              />
            </label>
          </>
        )}
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.riskdetail.treatment_plan")}</span>
        <textarea
          className="field min-h-20"
          value={f.plan}
          onChange={(e) => setF({ ...f, plan: e.target.value })}
          placeholder={tr("governance.riskdetail.controls_to_introduce_who")}
        />
      </label>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {tr("governance.compliancesections.salva")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

function AcceptForm({ refKey, onDone }: { refKey: string; onDone: () => void }) {
  const refresh = useRefresh(refKey);
  const [until, setUntil] = useState("");
  const [comment, setComment] = useState("");
  const run = useMutation({
    mutationFn: () => riskApi.requestAcceptance(refKey, until, comment),
    onSuccess: () => {
      refresh();
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        run.mutate();
      }}
    >
      <p className="m-0 text-[13px] text-muted">{tr("governance.riskdetail.approval_follows_policy")}</p>
      <div className="flex flex-wrap gap-3">
        <label className="flex w-48 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.accepted_until")}</span>
          <input className="field" type="date" required value={until} onChange={(e) => setUntil(e.target.value)} />
        </label>
        <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
          <span className="label">{tr("governance.requirements.motivazione")}</span>
          <input className="field" value={comment} onChange={(e) => setComment(e.target.value)} />
        </label>
      </div>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={run.isPending}>
          {tr("governance.requirements.request_approval")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={run.error} />
    </form>
  );
}

/** Collegamento per nome: cerca fra gli elementi dei tipi ammessi, niente chiavi da digitare. */
function LinkPicker({
  placeholder,
  types,
  onPick,
  busy,
  testId,
}: {
  placeholder: string;
  types: string[];
  onPick: (ref: string) => void;
  busy?: boolean;
  testId?: string;
}) {
  const [v, setV] = useState("");
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (v) onPick(v);
        setV("");
      }}
    >
      <EntitySelect
        kind="element"
        types={types}
        className="field max-w-sm"
        aria-label={placeholder}
        placeholder={placeholder}
        value={v}
        onChange={setV}
        data-testid={testId}
      />
      <button className="btn" disabled={busy || !v}>
        {tr("governance.riskdetail.collega")}
      </button>
    </form>
  );
}

function RiskLinks({ r, refKey }: { r: RiskView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const link = useMutation({ mutationFn: (t: string) => riskApi.linkRisk(refKey, t), onSuccess: refresh });
  const unlink = useMutation({ mutationFn: (t: string) => riskApi.unlinkRisk(refKey, t), onSuccess: refresh });
  // Senza niente di collegato resta solo ciò che si può fare: il selettore, a chi può collegare.
  if (r.targets.length === 0 && !r.can.edit) return <RiskControlsPanel refKey={refKey} />;
  return (
    <section className="flex flex-col gap-3" aria-label={tr("governance.riskdetail.risk_links")}>
      <SectionTitle>{tr("governance.riskdetail.exposed_to_risk")}</SectionTitle>
      <RefList
        items={r.targets}
        empty=""
        onRemove={r.can.edit ? (x) => unlink.mutate(x.key) : undefined}
        busy={unlink.isPending}
      />
      {r.can.edit && (
        <LinkPicker
          placeholder={tr("selectors.rischio.exposed")}
          types={["application", "logical_asset", "ict_provider", "project", "business_request", "control"]}
          onPick={(k) => link.mutate(k)}
          busy={link.isPending}
          testId="collega-esposto"
        />
      )}
      <RiskControlsPanel
        refKey={refKey}
        onUnlink={r.can.edit ? (k) => unlink.mutate(k) : undefined}
        busy={unlink.isPending}
      />
      <ErrorNote error={link.error ?? unlink.error} />
    </section>
  );
}

// ---------------------------------------------------------------------
// Incidente

const LOSS: Record<string, string> = {
  get availability() {
    return tr("governance.riskdetail.availability");
  },
  get integrity() {
    return tr("governance.riskdetail.integrity");
  },
  get confidentiality() {
    return tr("governance.riskdetail.riservatezza");
  },
  get authenticity() {
    return tr("governance.riskdetail.authenticity");
  },
};

// In italiano «4200» non ha il punto delle migliaia per default: qui si vuole sempre («4.200»).
const ALWAYS_GROUPED = { useGrouping: "always" } as unknown as Intl.NumberFormatOptions;

function IncidentDetail({ refKey }: { refKey: string }) {
  const view = useQuery({ queryKey: ["risk", "incident", refKey], queryFn: () => riskApi.incident(refKey) });
  const x0 = useReadOnlyGate(view.data);
  const [editing, setEditing] = useState(false);
  const [moveRaw, setMove] = useState<{ move: PhaseMove; at: string } | null>(null);
  const x = x0;
  if (view.error) return <ErrorNote error={view.error} />;
  if (!x) return <Loading className="m-0 text-muted" />;
  const manage = x.can.manage;
  // Il riquadro serve solo finché l'incidente è nella fase in cui è stato mostrato (scelta) o in
  // quella di risoluzione (conferma): quando passa oltre non ha più senso.
  const move =
    moveRaw &&
    (moveRaw.move.status === "moved" ? x.element.state === moveRaw.move.phase : x.element.state === moveRaw.at)
      ? moveRaw.move
      : null;
  return (
    <>
      {move && <PhaseMovePanel move={move} x={x} refKey={refKey} onClose={() => setMove(null)} />}
      {x.privacy && <IncidentBreach p={x.privacy} />}
      <section className="flex flex-col gap-2" aria-label={tr("governance.riskdetail.impatto")}>
        <SectionTitle aside={<Edit on={manage && !editing} onClick={() => setEditing(true)} />}>
          {tr("governance.riskdetail.impact_and_criteria")}
        </SectionTitle>
        {editing ? (
          <ImpactForm
            x={x}
            refKey={refKey}
            onDone={(saved) => {
              setEditing(false);
              if (saved?.phase_move) setMove({ move: saved.phase_move, at: x.element.state });
            }}
          />
        ) : (
          <Facts>
            <Fact k={tr("governance.riskdetail.detected")}>{dateTime(x.detected_at)}</Fact>
            {x.classified_at && <Fact k={tr("governance.riskdetail.classified")}>{dateTime(x.classified_at)}</Fact>}
            {x.contained_at && <Fact k={tr("governance.riskdetail.contenuto")}>{dateTime(x.contained_at)}</Fact>}
            {x.resolved_at && <Fact k={tr("governance.riskdetail.risolto")}>{dateTime(x.resolved_at)}</Fact>}
            <Fact k={tr("governance.riskdetail.durata")}>
              <span className="tabular">
                {tr("governance.riskdetail.ore", {
                  duration_hours: fmtNumber(x.duration_hours, { maximumFractionDigits: 1 }),
                })}
              </span>
              {x.downtime_minutes != null && (
                <span className="ml-1 text-muted tabular">
                  {tr("governance.riskdetail.stuck_min", {
                    downtime_minutes: fmtNumber(x.downtime_minutes, ALWAYS_GROUPED),
                  })}
                </span>
              )}
            </Fact>
            {(x.clients_affected != null || x.clients_affected_pct != null) && (
              <Fact k={tr("governance.riskdetail.clienti_coinvolti")}>
                <span className="tabular">
                  {x.clients_affected != null ? x.clients_affected.toLocaleString(loc(), ALWAYS_GROUPED) : "—"}
                  {x.clients_affected_pct != null && ` (${x.clients_affected_pct.toLocaleString(loc())}%)`}
                </span>
              </Fact>
            )}
            {/* «Nessuna» e «no» sono risposte: prima della classificazione nessuno le ha ancora date. */}
            <Fact k={tr("governance.riskdetail.data_loss")}>
              {x.data_loss.length
                ? x.data_loss.map((d) => LOSS[d] ?? d).join(", ")
                : tr(x.classified_at ? "governance.riskdetail.nessuna" : "governance.riskdetail.to_assess")}
            </Fact>
            {x.economic_impact_cents != null && (
              <Fact k={tr("governance.riskdetail.economic_impact_2")}>{euroCents(x.economic_impact_cents)}</Fact>
            )}
            {x.member_states != null && <Fact k={tr("governance.riskdetail.stati_membri")}>{x.member_states}</Fact>}
            {(x.reputational || x.classified_at) && (
              <Fact k={tr("governance.riskdetail.reputazione")}>
                {x.reputational ? tr("governance.riskdetail.si") : tr("governance.riskdetail.no")}
              </Fact>
            )}
            {(x.cause_name || x.cause_provider || x.recurring) && (
              <Fact k={tr("governance.riskdetail.causa")}>
                {x.cause_name || "—"}
                {x.cause_provider && (
                  <>
                    {" · "}
                    <Link to="/e/$key" params={{ key: x.cause_provider.key }} className="text-accent">
                      {x.cause_provider.title}
                    </Link>
                  </>
                )}
                {x.recurring && <span className="text-muted">{tr("governance.riskdetail.ricorrente")}</span>}
              </Fact>
            )}
            {(x.lead || x.can.manage) && <Fact k={tr("governance.compliance.responsabile")}>{x.lead ?? "—"}</Fact>}
          </Facts>
        )}
      </section>
      <Classification x={x} refKey={refKey} />
      <Notifications x={x} refKey={refKey} />
      <Impacted x={x} refKey={refKey} />
      <Timeline x={x} refKey={refKey} />
      <PostmortemSection x={x} refKey={refKey} />
    </>
  );
}

function num(v: string): number | undefined {
  if (v.trim() === "") return undefined;
  const n = Number(v.replace(",", "."));
  return Number.isFinite(n) ? n : undefined;
}

/**
 * Dopo aver registrato la data di risoluzione: dice se l'incidente è passato alla fase di
 * risoluzione, oppure chiede in quale fase portarlo (il processo non lo consente da lì).
 */
function PhaseMovePanel({
  move,
  x,
  refKey,
  onClose,
}: {
  move: PhaseMove;
  x: IncidentView;
  refKey: string;
  onClose: () => void;
}) {
  const refresh = useRefresh(refKey);
  const go = useMutation({
    mutationFn: (to: string) => api.transition(x.element.id, to),
    onSuccess: () => {
      refresh();
      onClose();
    },
  });
  return (
    <section
      role="status"
      aria-label={tr("governance.riskdetail.stage_after_resolution")}
      className={`flex flex-col gap-2 border-l-4 px-3 py-3 ${move.status === "moved" ? "border-ok" : "border-flag"} bg-sel`}
    >
      <p className="m-0 text-[13.5px] font-semibold">{move.message}</p>
      {move.status === "choose" && move.options.length > 0 && (
        <div className="flex flex-wrap gap-2" role="group" aria-label={tr("governance.riskdetail.which_stage_to_move")}>
          {move.options.map((o) => (
            <button
              key={o.to}
              className="btn min-h-[44px] justify-center"
              disabled={go.isPending}
              onClick={() => go.mutate(o.to)}
            >
              {o.label} → {o.to}
            </button>
          ))}
        </div>
      )}
      <button className="self-start text-[12.5px] text-muted underline" onClick={onClose}>
        {move.status === "choose" ? tr("governance.riskdetail.leave_stage_as_is") : tr("governance.compliance.close")}
      </button>
      <ErrorNote error={go.error} />
    </section>
  );
}

function ImpactForm({
  x,
  refKey,
  onDone,
}: {
  x: IncidentView;
  refKey: string;
  onDone: (saved?: IncidentView) => void;
}) {
  const refresh = useRefresh(refKey);
  const providers = useQuery({
    queryKey: ["risk", "providers", ""],
    queryFn: () => riskApi.providers(""),
    staleTime: 60_000,
  });
  const [f, setF] = useState({
    detected: toLocalInput(x.detected_at),
    contained: toLocalInput(x.contained_at),
    resolved: toLocalInput(x.resolved_at),
    clients: x.clients_affected?.toString() ?? "",
    pct: x.clients_affected_pct?.toString() ?? "",
    downtime: x.downtime_minutes?.toString() ?? "",
    loss: x.data_loss,
    euro: x.economic_impact_cents != null ? String(x.economic_impact_cents / 100) : "",
    states: x.member_states?.toString() ?? "",
    reputational: x.reputational,
    recurring: x.recurring,
    cause: x.cause ?? "",
    provider: x.cause_provider?.key ?? "",
    lead: x.lead_id ?? "",
  });
  const save = useMutation({
    mutationFn: () => {
      const body: IncidentInput = {
        detected_at: fromLocalInput(f.detected),
        clients_affected: num(f.clients),
        clients_affected_pct: num(f.pct),
        downtime_minutes: num(f.downtime),
        data_loss: f.loss,
        economic_impact_cents: num(f.euro) != null ? Math.round(num(f.euro)! * 100) : undefined,
        member_states: num(f.states),
        reputational: f.reputational,
        recurring: f.recurring,
        cause: f.cause,
      };
      // La causa «fornitore terzo» si sceglie dall'elenco dei fornitori ICT; con un'altra causa il fornitore si toglie.
      if (f.cause === "provider") body.cause_provider = f.provider;
      // Un valore cancellato si svuota davvero, date e numeri: prima restava quello vecchio, senza dirlo.
      if (f.contained || x.contained_at) body.contained_at = f.contained ? fromLocalInput(f.contained) : "";
      if (f.resolved || x.resolved_at) body.resolved_at = f.resolved ? fromLocalInput(f.resolved) : "";
      const emptied = (
        [
          ["clients_affected", f.clients, x.clients_affected],
          ["clients_affected_pct", f.pct, x.clients_affected_pct],
          ["downtime_minutes", f.downtime, x.downtime_minutes],
          ["economic_impact_cents", f.euro, x.economic_impact_cents],
          ["member_states", f.states, x.member_states],
        ] as const
      )
        .filter(([, now, was]) => now.trim() === "" && was != null)
        .map(([name]) => name);
      if (emptied.length > 0) body.clear = emptied;
      // «—» toglie il responsabile: prima il vuoto non veniva mandato e la persona restava.
      if (f.lead !== (x.lead_id ?? "")) body.lead_id = f.lead;
      return riskApi.updateIncident(refKey, body);
    },
    onSuccess: (saved) => {
      refresh();
      onDone(saved);
    },
  });
  const field = (label: string, k: keyof typeof f, props: Record<string, unknown> = {}) => (
    <label className="flex w-44 flex-col gap-1">
      <span className="label">{label}</span>
      <input
        className="field"
        value={f[k] as string}
        onChange={(e) => setF({ ...f, [k]: e.target.value })}
        {...props}
      />
    </label>
  );
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        {field(tr("governance.riskdetail.detected_on"), "detected", {
          type: "datetime-local",
          required: true,
          className: "field w-full" /* i18n-ok: classi CSS */,
        })}
        {field(tr("governance.riskdetail.content_on"), "contained", { type: "datetime-local" })}
        {field(tr("governance.riskdetail.resolved_on"), "resolved", { type: "datetime-local" })}
      </div>
      <div className="flex flex-wrap gap-3">
        {field(tr("governance.riskdetail.clienti_coinvolti"), "clients", { inputMode: "numeric" })}
        {field(tr("governance.riskdetail.clienti"), "pct", { inputMode: "decimal" })}
        {field(tr("governance.riskdetail.fermo_minuti"), "downtime", { inputMode: "numeric" })}
        {field(tr("governance.riskdetail.impatto_economico"), "euro", { inputMode: "decimal" })}
        {field(tr("governance.riskdetail.stati_membri"), "states", { inputMode: "numeric" })}
      </div>
      <fieldset className="m-0 flex flex-wrap gap-x-4 gap-y-1 border-0 p-0">
        <legend className="label mb-1">{tr("governance.riskdetail.data_loss")}</legend>
        {Object.entries(LOSS).map(([k, v]) => (
          <label key={k} className="flex items-baseline gap-1.5 text-[13px]">
            <input
              type="checkbox"
              checked={f.loss.includes(k)}
              onChange={() => setF({ ...f, loss: f.loss.includes(k) ? f.loss.filter((y) => y !== k) : [...f.loss, k] })}
            />
            {v}
          </label>
        ))}
      </fieldset>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex w-52 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.causa")}</span>
          <Select className="field" value={f.cause} onChange={(e) => setF({ ...f, cause: e.target.value })}>
            <option value="">—</option>
            {Object.entries(x.options.cause).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </label>
        {f.cause === "provider" && (
          <label className="flex w-56 flex-col gap-1">
            <span className="label">{tr("governance.riskdetail.fornitore")}</span>
            <Select className="field" value={f.provider} onChange={(e) => setF({ ...f, provider: e.target.value })}>
              <option value="">{tr("governance.riskdetail.choose_supplier")}</option>
              {providers.data?.items.map((p) => (
                <option key={p.id} value={p.key}>
                  {p.name} ({p.key})
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex w-48 flex-col gap-1">
          <span className="label">{tr("governance.compliance.responsabile")}</span>
          <EntitySelect
            kind="member"
            noneLabel="—"
            className="field"
            value={f.lead}
            onChange={(v) => setF({ ...f, lead: v })}
          />
        </label>
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input
            type="checkbox"
            checked={f.reputational}
            onChange={(e) => setF({ ...f, reputational: e.target.checked })}
          />
          {tr("governance.riskdetail.impatto_reputazionale")}
        </label>
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input type="checkbox" checked={f.recurring} onChange={(e) => setF({ ...f, recurring: e.target.checked })} />
          {tr("governance.riskdetail.recurring_2")}
        </label>
      </div>
      <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.if_incident_already")}</p>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {tr("governance.compliancesections.salva")}
        </button>
        <button type="button" className="btn" onClick={() => onDone()}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

function Classification({ x, refKey }: { x: IncidentView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const preview = useMutation({ mutationFn: () => riskApi.classify(refKey, true) });
  const run = useMutation({ mutationFn: () => riskApi.classify(refKey, false), onSuccess: refresh });
  const results = preview.data?.results ?? x.classification;
  return (
    <section className="flex flex-col gap-2" aria-label={tr("governance.riskdetail.regulatory_classification")}>
      <SectionTitle
        aside={
          x.can.manage ? (
            <span className="flex gap-3 text-[12px]">
              <button className="text-accent underline" disabled={preview.isPending} onClick={() => preview.mutate()}>
                {tr("governance.riskdetail.anteprima")}
              </button>
              {x.classified_at && (
                <button className="text-accent underline" disabled={run.isPending} onClick={() => run.mutate()}>
                  {tr("governance.riskdetail.reclassify")}
                </button>
              )}
            </span>
          ) : undefined
        }
      >
        {tr("governance.riskdetail.regulatory_classification")}
      </SectionTitle>
      {!x.classified_at && !preview.data && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.riskdetail.not_yet_classified_the_classification")}
        </p>
      )}
      {preview.data && (
        <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.preview_on_current_data_not")}</p>
      )}
      {results.map((r) => (
        <div key={r.key} className="flex flex-col gap-1 border-b border-hair pb-2">
          <p className="m-0 flex flex-wrap items-baseline gap-x-3 text-[13px]">
            <span className="font-semibold">{r.name}</span>
            <span className={r.positive ? "border border-flag px-1 text-[11px] font-semibold text-flag" : "text-muted"}>
              {r.outcome}
            </span>
          </p>
          <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-0.5 p-0 text-[12.5px]">
            {r.criteria.map((c) => (
              <li key={c.key} className={c.met ? "font-medium" : "text-muted"}>
                <span aria-hidden="true">{c.met ? "■" : "□"}</span> {c.name}
                {c.primary && <span className="text-muted">{tr("governance.riskdetail.principale")}</span>}
                <span className="sr-only">
                  {c.met ? tr("governance.riskdetail.fulfilled") : tr("governance.riskdetail.not_met_m")}
                </span>
              </li>
            ))}
          </ul>
          {r.reference && <p className="m-0 text-[11.5px] text-muted">{r.reference}</p>}
        </div>
      ))}
      <ErrorNote error={preview.error ?? run.error} />
    </section>
  );
}

function Notifications({ x, refKey }: { x: IncidentView; refKey: string }) {
  // Un regime spento nella configurazione non si nomina nemmeno: senza DORA la pagina non parla di DORA.
  const voluntary = x.can.manage ? (x.voluntary ?? []).filter((o) => o.reason !== "regime_inactive") : [];
  if (x.notifications.length === 0 && voluntary.length === 0) return null;
  return (
    <section
      id="notifiche"
      data-rimedio="incident_notifications"
      className="flex scroll-mt-4 flex-col gap-2"
      aria-label={tr("governance.riskdetail.regulatory_notifications")}
    >
      <SectionTitle>{tr("governance.riskdetail.regulatory_notifications")}</SectionTitle>
      {x.notifications.map((n) => (
        <NotificationCard key={n.id} n={n} refKey={refKey} manage={x.can.manage} />
      ))}
      {voluntary.length > 0 && <VoluntaryNotices x={x} options={voluntary} refKey={refKey} />}
    </section>
  );
}

// Notifiche volontarie (DORA, art. 19, par. 2; NIS2, art. 30): senza scadenza, le crea a mano chi
// gestisce l'incidente; il server dice quali si possono preparare e perché le altre no.
function VoluntaryNotices({
  options,
  refKey,
}: {
  x: IncidentView;
  options: NonNullable<IncidentView["voluntary"]>;
  refKey: string;
}) {
  const refresh = useRefresh(refKey);
  const create = useSingleSubmission({
    mutationFn: (kind: string) => riskApi.createVoluntary(refKey, kind),
    onSuccess: refresh,
  });
  return (
    <div className="mt-2 flex flex-col gap-1.5" data-testid="notifiche-volontarie">
      <p className="label m-0">{tr("notifications.voluntary.title")}</p>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("notifications.voluntary.intro")}</p>
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {options.map((o) => (
          <li key={o.key} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[13px]">
            <span className="font-medium">{tr(`notifications.voluntary.${o.key}`)}</span>
            {o.available ? (
              <button
                className="text-[12.5px] text-accent underline"
                disabled={create.isPending}
                onClick={() => create.mutate(o.key)}
              >
                {tr("notifications.voluntary.create")}
              </button>
            ) : (
              <span className="text-[12.5px] text-muted">{tr(`notifications.voluntary.${o.reason ?? "exists"}`)}</span>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={create.error} />
    </div>
  );
}

// Modelli che il server sa precompilare (notice_templates.go).
const TEMPLATED = ["dora", "nis2", "dora_voluntary", "nis2_voluntary"];

// Bozza DORA con l'assistente: caricata solo aprendo una notifica DORA; senza AI
// mostra al più le versioni salvate (che esistono solo se l'assistente è stato usato).
const DoraNoticeAssist = lazy(() => import("../ai/GrcAssistant").then((m) => ({ default: m.DoraNoticeAssist })));

/** Correggere un invio già registrato o tornare indietro da «non dovuta»: motivo obbligatorio, resta nella storia. */
function FixNotification({ n, refKey }: { n: Notification; refKey: string }) {
  const refresh = useRefresh(refKey);
  const [open, setOpen] = useState(false);
  const sent = n.status === "submitted";
  const [at, setAt] = useState(toLocalInput(n.submitted_at));
  const [ref, setRef] = useState(n.reference ?? "");
  const [channel, setChannel] = useState(n.channel ?? "");
  const [reason, setReason] = useState("");
  const m = useMutation({
    mutationFn: () =>
      sent
        ? riskApi.correctNotice(n.id, { submitted_at: fromLocalInput(at), reference: ref, channel, reason })
        : riskApi.reopenNotice(n.id, reason),
    onSuccess: () => {
      setOpen(false);
      setReason("");
      refresh();
    },
  });
  if (!open)
    return (
      <button
        type="button"
        className="touch-44 self-start text-[12.5px] text-accent underline"
        onClick={() => setOpen(true)}
        data-testid="correggi-notifica"
      >
        {sent ? tr("manageable.notifica.fix") : tr("manageable.notifica.riapri")}
      </button>
    );
  return (
    <div
      role="alertdialog"
      aria-labelledby={`corr-${n.id}`}
      className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
      data-testid="correggi-notifica-form"
    >
      <p id={`corr-${n.id}`} className="m-0 font-semibold">
        {sent ? tr("manageable.notifica.fix_title") : tr("manageable.notifica.reopen_title")}
      </p>
      <p className="m-0 text-[13px] text-muted">
        {sent ? tr("manageable.notifica.fix_text") : tr("manageable.notifica.reopen_text")}
      </p>
      {sent && (
        <div className="flex flex-wrap items-end gap-2">
          <input
            className="field w-52"
            type="datetime-local"
            aria-label={tr("governance.riskdetail.sent_on")}
            value={at}
            onChange={(e) => setAt(e.target.value)}
          />
          <input
            className="field w-40"
            placeholder={tr("governance.riskdetail.protocollo")}
            aria-label={tr("governance.compliance.riferimento")}
            value={ref}
            onChange={(e) => setRef(e.target.value)}
          />
          <input
            className="field w-48"
            placeholder={tr("governance.architecture.canale")}
            aria-label={tr("governance.riskdetail.canale")}
            value={channel}
            onChange={(e) => setChannel(e.target.value)}
          />
        </div>
      )}
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{tr("manageable.notifica.motivo")}</span>
        <input
          className="field"
          required
          maxLength={2000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          data-testid="motivo-correzione-notifica"
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={!reason.trim() || m.isPending}
          onClick={() => m.mutate()}
        >
          {sent ? tr("manageable.notifica.fix_yes") : tr("manageable.notifica.reopen_yes")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {tr("manageable.notifica.no")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </div>
  );
}

function NotificationCard({ n, refKey, manage }: { n: Notification; refKey: string; manage: boolean }) {
  const refresh = useRefresh(refKey);
  const [open, setOpen] = useState(false);
  const [content, setContent] = useState(n.content);
  const [ref, setRef] = useState("");
  const [channel, setChannel] = useState("");
  const [at, setAt] = useState("");
  const [note, setNote] = useState("");
  const done = n.status === "submitted" || n.status === "not_required";
  const draft = useMutation({ mutationFn: () => riskApi.saveDraft(n.id, content), onSuccess: refresh });
  const submit = useMutation({
    mutationFn: () => riskApi.submit(n.id, { content, reference: ref, channel, submitted_at: fromLocalInput(at) }),
    onSuccess: () => {
      refresh();
      setOpen(false);
    },
  });
  const skip = useMutation({ mutationFn: () => riskApi.notRequired(n.id, note), onSuccess: refresh });
  const [prefilled, setPrefilled] = useState<NoticePrefill | null>(null);
  const prefill = useMutation({
    mutationFn: () => riskApi.noticeTemplate(n.id),
    onSuccess: (p) => {
      setPrefilled(p);
      setContent(p.markdown);
    },
  });
  const voluntary = n.stage_key === "voluntary";
  return (
    <article className={`flex flex-col gap-2 border-l-2 pl-3 ${done ? "border-hair" : "border-flag"}`}>
      <p className="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-0.5 text-[13px]">
        <span className="font-semibold">{n.stage_name}</span>
        <span className="text-muted">{n.scheme_name}</span>
        {voluntary && <span className="text-[12px] text-muted">{tr("notifications.voluntary.badge")}</span>}
        <span className={done ? "text-ok" : "text-muted"}>{NOTIFICATION_STATUS[n.status]}</span>
        <span className="ml-auto">
          {done ? (
            <span className="text-[12.5px] text-muted tabular">
              {n.status === "submitted"
                ? tr("governance.riskdetail.inviata", {
                    dateTime: dateTime(n.submitted_at),
                    p: n.reference ? ` · ${n.reference}` : "",
                  })
                : n.note}
            </span>
          ) : (
            <>
              {n.due_at && (
                <span className="mr-2 text-[12.5px] text-muted tabular">
                  {tr("governance.riskdetail.within", { dateTime: dateTime(n.due_at) })}
                </span>
              )}
              <Countdown due={n.due_at} />
            </>
          )}
        </span>
      </p>
      {n.hint && !done && <p className="m-0 text-[12.5px] text-muted">{n.hint}</p>}
      {manage && !done && !open && (
        <button className="self-start text-[12.5px] text-accent underline" onClick={() => setOpen(true)}>
          {n.status === "draft" ? tr("governance.riskdetail.resume_the_draft") : tr("governance.riskdetail.prepara")}
        </button>
      )}
      {manage && done && <FixNotification n={n} refKey={refKey} />}
      {done && n.content && (
        <details className="text-[13px]">
          <summary className="cursor-pointer text-muted">{tr("governance.riskdetail.content_sent")}</summary>
          <div className="mt-1">
            <Markdown text={n.content} />
          </div>
        </details>
      )}
      {open && (
        <div className="flex flex-col gap-2">
          {n.scheme_key === "dora" && (
            <Suspense fallback={null}>
              <DoraNoticeAssist
                notification={n.id}
                onSaved={(c) => {
                  setContent(c);
                  refresh();
                }}
              />
            </Suspense>
          )}
          {TEMPLATED.includes(n.scheme_key) && (
            <div className="flex flex-col gap-1">
              <button
                type="button"
                className="btn self-start"
                disabled={prefill.isPending}
                onClick={() => prefill.mutate()}
              >
                {prefill.isPending ? tr("notifications.prefill_busy") : tr("notifications.prefill")}
              </button>
              {prefilled && (
                <p className="m-0 max-w-3xl text-[12.5px] text-muted" role="status" data-testid="bozza-dal-modello">
                  {tr("notifications.prefilled", { count: prefilled.missing, name: prefilled.template.name })}{" "}
                  {tr("notifications.recipient", { recipient: prefilled.template.recipient })}{" "}
                  {tr("notifications.check")}
                </p>
              )}
            </div>
          )}
          <label className="flex flex-col gap-1">
            <span className="label">{tr("governance.riskdetail.contenuto")}</span>
            <textarea className="field min-h-28" value={content} onChange={(e) => setContent(e.target.value)} />
          </label>
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={draft.isPending} onClick={() => draft.mutate()}>
              {tr("governance.riskdetail.save_the_draft")}
            </button>
            <button className="btn" onClick={() => setOpen(false)}>
              {tr("governance.compliance.close")}
            </button>
          </div>
          <fieldset className="m-0 flex flex-wrap items-end gap-2 border-0 p-0">
            <legend className="label mb-1">{tr("governance.riskdetail.record_dispatch_done_outside")}</legend>
            <input
              className="field w-52"
              type="datetime-local"
              aria-label={tr("governance.riskdetail.sent_on")}
              value={at}
              onChange={(e) => setAt(e.target.value)}
            />
            <input
              className="field w-40"
              placeholder={tr("governance.riskdetail.protocollo")}
              aria-label={tr("governance.compliance.riferimento")}
              value={ref}
              onChange={(e) => setRef(e.target.value)}
            />
            <input
              className="field w-48"
              placeholder={tr("governance.architecture.canale")}
              aria-label={tr("governance.riskdetail.canale")}
              value={channel}
              onChange={(e) => setChannel(e.target.value)}
            />
            <button className="btn btn-primary" disabled={submit.isPending} onClick={() => submit.mutate()}>
              {tr("governance.riskdetail.record_the_dispatch")}
            </button>
          </fieldset>
          <fieldset className="m-0 flex flex-wrap items-end gap-2 border-0 p-0">
            <legend className="label mb-1">{tr("governance.riskdetail.or_not_due")}</legend>
            <input
              className="field min-w-0 flex-[1_1_260px]"
              placeholder={tr("governance.riskdetail.why_not_due")}
              aria-label={tr("governance.requirements.motivazione")}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
            <button className="btn" disabled={skip.isPending} onClick={() => skip.mutate()}>
              {tr("governance.riskdetail.declare_not_due")}
            </button>
          </fieldset>
          <ErrorNote error={draft.error ?? submit.error ?? skip.error ?? prefill.error} />
        </div>
      )}
    </article>
  );
}

function Impacted({ x, refKey }: { x: IncidentView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const link = useMutation({ mutationFn: (t: string) => riskApi.linkIncident(refKey, t), onSuccess: refresh });
  const unlink = useMutation({ mutationFn: (t: string) => riskApi.unlinkIncident(refKey, t), onSuccess: refresh });
  if (x.impacted.length === 0 && x.risks.length === 0 && !x.can.manage) return null;
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={tr("governance.riskdetail.impacted_applications_and_services")}
    >
      <SectionTitle>{tr("governance.riskdetail.impacted_applications_and_services")}</SectionTitle>
      <RefList
        items={x.impacted}
        empty=""
        onRemove={x.can.manage ? (r) => unlink.mutate(r.key) : undefined}
        busy={unlink.isPending}
      />
      {x.risks.length > 0 && (
        <>
          <h4 className="label m-0 mt-1 text-muted">{tr("governance.riskdetail.materialized_risks")}</h4>
          <RefList items={x.risks} empty="" onRemove={x.can.manage ? (r) => unlink.mutate(r.key) : undefined} />
        </>
      )}
      {x.can.manage && (
        <LinkPicker
          placeholder={tr("selectors.rischio.impacted")}
          types={["application", "logical_asset", "risk"]}
          onPick={(k) => link.mutate(k)}
          busy={link.isPending}
          testId="collega-impattato"
        />
      )}
      <ErrorNote error={link.error ?? unlink.error} />
    </section>
  );
}

function Timeline({ x, refKey }: { x: IncidentView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const [text, setText] = useState("");
  const [kind, setKind] = useState("update");
  const [at, setAt] = useState("");
  const add = useSingleSubmission({
    mutationFn: () => riskApi.addEvent(refKey, { kind, text, at: fromLocalInput(at) }),
    onSuccess: () => {
      setText("");
      setAt("");
      refresh();
    },
  });
  return (
    <section className="flex flex-col gap-2" aria-label={tr("governance.riskdetail.timeline")}>
      <SectionTitle>{tr("governance.riskdetail.timeline")}</SectionTitle>
      <ol className="m-0 flex list-none flex-col p-0">
        {x.events.map((e) => (
          <li
            key={e.id}
            className="grid grid-cols-[110px_minmax(0,1fr)] gap-x-3 border-b border-hair py-1.5 text-[13px] sm:grid-cols-[130px_110px_minmax(0,1fr)]"
          >
            <span className="font-mono text-[12px] text-muted tabular">{dateTime(e.at)}</span>
            <span className={`text-[12px] ${e.kind === "notification" ? "font-semibold text-flag" : "text-muted"}`}>
              {EVENT_KINDS[e.kind] ?? e.kind}
            </span>
            <span className="col-span-2 min-w-0 sm:col-span-1">
              {e.text}
              {!e.system && e.created_by && <span className="text-muted"> · {e.created_by}</span>}
            </span>
          </li>
        ))}
      </ol>
      {/* Il registro non si riscrive: fa prova. */}
      {x.events.length > 0 && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">
          {x.can.manage ? tr("manageable.timeline.prova") : tr("manageable.timeline.test_read")}
        </p>
      )}
      {x.can.manage && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <Select
            className="field w-40"
            aria-label={tr("governance.riskdetail.event_type")}
            value={kind}
            onChange={(e) => setKind(e.target.value)}
          >
            {["update", "contained", "communication", "action"].map((k) => (
              <option key={k} value={k}>
                {EVENT_KINDS[k]}
              </option>
            ))}
          </Select>
          <input
            className="field w-52"
            type="datetime-local"
            aria-label={tr("governance.riskdetail.when_empty_now")}
            value={at}
            onChange={(e) => setAt(e.target.value)}
          />
          <input
            className="field min-w-0 flex-[1_1_240px]"
            required
            aria-label={tr("governance.riskdetail.evento")}
            placeholder={tr("governance.riskdetail.what_happened")}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <button className="btn" disabled={add.isPending}>
            {tr("governance.compliance.add")}
          </button>
        </form>
      )}
      <ErrorNote error={add.error} />
    </section>
  );
}

function PostmortemSection({ x, refKey }: { x: IncidentView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const [editing, setEditing] = useState(false);
  const [early, setEarly] = useState(false);
  const [pm, setPm] = useState(x.postmortem ?? { summary: "", root_cause: "", lessons: "" });
  const save = useMutation({
    mutationFn: () => riskApi.savePostmortem(refKey, pm),
    onSuccess: () => {
      refresh();
      setEditing(false);
    },
  });
  const [a, setA] = useState({ title: "", assignee: "", team: "", due: "" });
  const addAction = useSingleSubmission({
    mutationFn: () =>
      riskApi.addAction(refKey, {
        title: a.title,
        assignee_id: a.assignee || undefined,
        team_id: a.team || undefined,
        due: a.due || undefined,
      }),
    onSuccess: () => {
      setA({ title: "", assignee: "", team: "", due: "" });
      refresh();
    },
  });
  const area = (label: string, k: keyof typeof pm, rows = "min-h-16") => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <textarea className={`field ${rows}`} value={pm[k]} onChange={(e) => setPm({ ...pm, [k]: e.target.value })} />
    </label>
  );
  const show = (label: string, v: string): ReactNode =>
    v ? (
      <Fact k={label}>
        <Markdown text={v} />
      </Fact>
    ) : null;
  // Mentre l'incidente è in corso il postmortem non serve ancora: chi lo gestisce può comunque aprirlo per
  // assegnare subito un'azione, e il rimedio di un controllo («Compila il postmortem») trova qui il suo bersaglio.
  if (!x.resolved_at && !x.postmortem && x.actions.length === 0 && !early)
    return x.can.manage ? (
      <button
        type="button"
        className="btn self-start"
        data-rimedio="incident_postmortem"
        data-testid="apri-postmortem"
        onClick={() => setEarly(true)}
      >
        {tr("risks.detail.openPostmortem")}
      </button>
    ) : null;
  return (
    <section
      className="flex flex-col gap-2"
      data-rimedio="incident_postmortem"
      aria-label={tr("governance.riskdetail.postmortem")}
    >
      <SectionTitle
        aside={
          <Edit
            on={x.can.manage && !editing}
            onClick={() => setEditing(true)}
            label={x.postmortem ? tr("governance.compliancesections.modifica") : tr("governance.riskdetail.fill_in")}
          />
        }
      >
        {tr("governance.riskdetail.postmortem")}
      </SectionTitle>
      {editing ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          {area(tr("governance.riskdetail.riepilogo"), "summary", "min-h-20")}
          {area(tr("governance.riskdetail.root_cause"), "root_cause")}
          {area(tr("governance.riskdetail.lessons_learned"), "lessons")}
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {tr("governance.compliancesections.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEditing(false)}>
              {tr("governance.compliance.annulla")}
            </button>
          </div>
          <ErrorNote error={save.error} />
        </form>
      ) : x.postmortem ? (
        <Facts>
          {show(tr("governance.riskdetail.riepilogo"), x.postmortem.summary)}
          {show(tr("governance.riskdetail.root_cause"), x.postmortem.root_cause)}
          {show(tr("governance.riskdetail.lessons_learned"), x.postmortem.lessons)}
          <Fact k={tr("governance.riskdetail.compilato")}>
            {dateTime(x.postmortem_at)}
            {x.postmortem_by && ` · ${x.postmortem_by}`}
          </Fact>
        </Facts>
      ) : (
        !x.can.manage && <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.not_yet_filled")}</p>
      )}
      {(x.actions.length > 0 || x.can.manage) && (
        <h4 className="label m-0 mt-2">{tr("governance.riskdetail.azioni_correttive")}</h4>
      )}
      {x.actions.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {x.actions.map((t) => (
            <li key={t.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1.5 text-[13px]">
              <Link
                to="/e/$key"
                params={{ key: t.key }}
                className="font-mono text-[12px] text-accent no-underline hover:underline"
              >
                {t.key}
              </Link>
              <span className="min-w-[11rem] flex-1">{t.title}</span>
              <span className="text-[12px] text-muted">{t.assignee ?? tr("governance.riskdetail.no_assignee")}</span>
              {t.due && (
                <span className="text-[12px] text-muted tabular">
                  {tr("governance.riskdetail.within_2", { date: date(t.due) })}
                </span>
              )}
              <span className={`text-[12px] ${t.state_category === "done" ? "text-ok" : "text-muted"}`}>{t.state}</span>
            </li>
          ))}
        </ul>
      )}
      {x.can.manage && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            addAction.mutate();
          }}
        >
          <input
            className="field min-w-0 flex-[1_1_240px]"
            required
            aria-label={tr("governance.riskdetail.corrective_action")}
            placeholder={tr("governance.riskdetail.new_corrective_action")}
            value={a.title}
            onChange={(e) => setA({ ...a, title: e.target.value })}
          />
          <EntitySelect
            kind="team"
            className="field w-44"
            aria-label={tr("governance.requirements.team")}
            noneLabel={tr("governance.riskdetail.incident_space")}
            value={a.team}
            onChange={(v) => setA({ ...a, team: v })}
          />
          <EntitySelect
            kind="member"
            noneLabel={tr("governance.riskdetail.assignee_2")}
            className="field w-44"
            aria-label={tr("governance.riskdetail.assegnatario")}
            value={a.assignee}
            onChange={(v) => setA({ ...a, assignee: v })}
          />
          <input
            className="field w-40"
            type="date"
            aria-label={tr("governance.riskdetail.within_3")}
            value={a.due}
            onChange={(e) => setA({ ...a, due: e.target.value })}
          />
          <button className="btn" disabled={addAction.isPending}>
            {tr("governance.riskdetail.crea_il_task")}
          </button>
        </form>
      )}
      <ErrorNote error={addAction.error} />
    </section>
  );
}

// ---------------------------------------------------------------------
// Fornitore ICT

function ProviderDetail({ refKey }: { refKey: string }) {
  const norme = useRegulations();
  const view = useQuery({ queryKey: ["risk", "provider", refKey], queryFn: () => riskApi.provider(refKey) });
  const p0 = useReadOnlyGate(view.data);
  const [editing, setEditing] = useState(false);
  const p = p0;
  if (view.error) return <ErrorNote error={view.error} />;
  if (!p) return <Loading className="m-0 text-muted" />;
  return (
    <>
      <section className="flex flex-col gap-2" aria-label={tr("governance.riskdetail.the_supplier")}>
        <SectionTitle aside={<Edit on={p.can.edit && !editing} onClick={() => setEditing(true)} />}>
          {tr("governance.riskdetail.the_supplier")}
        </SectionTitle>
        {p.critical && (
          <p className="m-0 self-start border border-flag px-2 py-0.5 text-[12.5px] font-semibold text-flag">
            {norme.dora
              ? tr("governance.riskdetail.critical_supplier_dora", { critical_reason: p.critical_reason })
              : tr("shell.tweaks.criticalSupplier", { critical_reason: p.critical_reason })}
          </p>
        )}
        {editing ? (
          <ProviderForm p={p} refKey={refKey} onDone={() => setEditing(false)} />
        ) : (
          <Facts>
            <Fact k={tr("governance.riskdetail.company_name")}>{p.legal_name}</Fact>
            {/* Un dato che manca resta in vista solo a chi lo può scrivere qui con «Modifica». */}
            {(p.lei || p.can.edit) && (
              <Fact k={tr("governance.riskdetail.lei_code")}>
                <span className="font-mono">{p.lei || "—"}</span>
              </Fact>
            )}
            {(p.country || p.can.edit) && <Fact k={tr("governance.riskdetail.paese")}>{p.country || "—"}</Fact>}
            {(p.provider_type || p.can.edit) && (
              <Fact k={tr("governance.compliance.tipo")}>{p.provider_type || "—"}</Fact>
            )}
            <Fact k={tr("governance.riskdetail.intragroup_2")}>
              {p.is_intragroup ? tr("common.yes") : tr("common.no")}
            </Fact>
            {(p.substitutability_name || p.can.edit) && (
              <Fact k={tr("governance.riskdetail.sostituibilita")}>{p.substitutability_name || "—"}</Fact>
            )}
            {(p.owner || p.can.edit) && <Fact k={tr("governance.riskdetail.referente")}>{p.owner ?? "—"}</Fact>}
          </Facts>
        )}
      </section>
      <ProviderApps p={p} refKey={refKey} />
      <section className="flex flex-col gap-3" aria-label={tr("governance.riskdetail.contratti")}>
        <SectionTitle>{tr("governance.riskdetail.contratti")}</SectionTitle>
        {p.contract_list.length === 0 && !p.can.edit && (
          <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.no_contract")}</p>
        )}
        {p.contract_list.map((c) => (
          <ContractBlock key={c.id} c={c} p={p} refKey={refKey} />
        ))}
        {p.can.edit && <ContractForm p={p} refKey={refKey} />}
      </section>
      {p.risks.length > 0 && (
        <section className="flex flex-col gap-2">
          <SectionTitle>{tr("governance.riskdetail.supplier_risks")}</SectionTitle>
          <RefList items={p.risks} empty="" />
        </section>
      )}
    </>
  );
}

function ProviderForm({ p, refKey, onDone }: { p: ProviderView; refKey: string; onDone: () => void }) {
  const refresh = useRefresh(refKey);
  const [f, setF] = useState({
    legal_name: p.legal_name,
    lei: p.lei ?? "",
    country: p.country ?? "",
    provider_type: p.provider_type ?? "",
    is_intragroup: p.is_intragroup,
    substitutability: p.substitutability ?? "",
    owner: p.owner_id ?? "",
  });
  const save = useMutation({
    mutationFn: () =>
      riskApi.updateProvider(refKey, {
        legal_name: f.legal_name,
        lei: f.lei,
        country: f.country,
        provider_type: f.provider_type,
        is_intragroup: f.is_intragroup,
        substitutability: f.substitutability,
        // «—» toglie il referente: prima il vuoto non veniva mandato e la persona restava.
        ...(f.owner !== (p.owner_id ?? "") ? { owner_id: f.owner } : {}),
      }),
    onSuccess: () => {
      refresh();
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.company_name")}</span>
          <input className="field" value={f.legal_name} onChange={(e) => setF({ ...f, legal_name: e.target.value })} />
        </label>
        <label className="flex w-56 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.lei_code")}</span>
          <input
            className="field font-mono"
            maxLength={20}
            value={f.lei}
            onChange={(e) => setF({ ...f, lei: e.target.value.toUpperCase() })}
          />
        </label>
        <label className="flex w-20 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.paese")}</span>
          <input
            className="field font-mono uppercase"
            maxLength={2}
            value={f.country}
            onChange={(e) => setF({ ...f, country: e.target.value })}
          />
        </label>
      </div>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("governance.compliance.tipo")}</span>
          <input
            className="field"
            value={f.provider_type}
            onChange={(e) => setF({ ...f, provider_type: e.target.value })}
          />
        </label>
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.sostituibilita")}</span>
          <Select
            className="field"
            value={f.substitutability}
            onChange={(e) => setF({ ...f, substitutability: e.target.value })}
          >
            <option value="">—</option>
            {Object.keys(SUBSTITUTABILITY).map((s) => (
              <option key={s} value={s}>
                {SUBSTITUTABILITY[s]}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex w-48 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.referente")}</span>
          <EntitySelect
            kind="member"
            noneLabel="—"
            className="field"
            value={f.owner}
            onChange={(v) => setF({ ...f, owner: v })}
          />
        </label>
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input
            type="checkbox"
            checked={f.is_intragroup}
            onChange={(e) => setF({ ...f, is_intragroup: e.target.checked })}
          />
          {tr("governance.riskdetail.intragruppo")}
        </label>
      </div>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {tr("governance.compliancesections.salva")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

function ProviderApps({ p, refKey }: { p: ProviderView; refKey: string }) {
  const refresh = useRefresh(refKey);
  const [app, setApp] = useState("");
  const link = useMutation({
    mutationFn: () => riskApi.linkApp(refKey, app),
    onSuccess: () => (setApp(""), refresh()),
  });
  const unlink = useMutation({ mutationFn: (k: string) => riskApi.unlinkApp(refKey, k), onSuccess: refresh });
  const linked = new Set(p.application_refs.map((a) => a.id));
  if (p.application_refs.length === 0 && !p.can.edit) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={tr("governance.riskdetail.served_applications")}>
      <SectionTitle>{tr("governance.riskdetail.served_applications")}</SectionTitle>
      <RefList
        items={p.application_refs}
        empty=""
        onRemove={p.can.edit ? (r) => unlink.mutate(r.key) : undefined}
        busy={unlink.isPending}
      />
      {p.can.edit && (
        <form
          className="flex flex-wrap gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            link.mutate();
          }}
        >
          <EntitySelect
            kind="application"
            className="field max-w-sm"
            aria-label={tr("governance.requirements.applicazione")}
            required
            noneLabel={tr("governance.riskdetail.choose_an_application")}
            filter={(o) => !linked.has(o.value)}
            value={app}
            onChange={setApp}
          />
          <button className="btn" disabled={link.isPending}>
            {tr("governance.riskdetail.collega")}
          </button>
        </form>
      )}
      <ErrorNote error={link.error ?? unlink.error} />
    </section>
  );
}

function ContractBlock({ c, p, refKey }: { c: Contract; p: ProviderView; refKey: string }) {
  const [editing, setEditing] = useState(false);
  const norme = useRegulations();
  const refresh = useRefresh(refKey);
  const del = useMutation({ mutationFn: () => riskApi.deleteContract(c.id), onSuccess: refresh });
  if (editing) return <ContractForm p={p} refKey={refKey} c={c} onDone={() => setEditing(false)} />;
  return (
    <article className="flex flex-col gap-1">
      <div className="flex flex-wrap items-baseline gap-x-3 border-b border-hair pb-1 text-[13px]">
        <span className="font-mono font-semibold">{c.reference}</span>
        <span className="min-w-[11rem] flex-1">{c.service_type || c.services || "—"}</span>
        {c.end_date && (
          <span
            className={`tabular ${c.expired ? "font-semibold text-danger" : c.expiring ? "font-semibold text-flag" : "text-muted"}`}
          >
            {c.expired ? tr("governance.riskdetail.expired_on") : tr("governance.riskdetail.expires_on")}{" "}
            {date(c.end_date)}
          </span>
        )}
        {p.can.edit && (
          <div className="flex flex-wrap gap-3 text-[12px]">
            <button className="text-accent underline" onClick={() => setEditing(true)}>
              {tr("governance.riskdetail.modifica")}
            </button>
            <ConfirmStep
              link
              danger
              label={tr("governance.riskdetail.delete")}
              question={tr("governance.riskdetail.deleting_the_contract_is_not", { reference: c.reference })}
              confirmLabel={tr("governance.riskdetail.contract_delete_confirm")}
              effects={[
                norme.dora
                  ? tr("governance.riskdetail.contract_leaves_dora")
                  : tr("governance.riskdetail.contract_leaves_register"),
                c.applications.length > 0
                  ? tr("governance.riskdetail.contract_loses_apps", { count: c.applications.length })
                  : "",
                c.entities.length > 0
                  ? tr("governance.riskdetail.contract_loses_entities", { count: c.entities.length })
                  : "",
              ]}
              disabled={del.isPending}
              onConfirm={() => del.mutate()}
            />
          </div>
        )}
      </div>
      {/* Un dato vuoto resta solo a chi può compilarlo; la strategia di uscita sempre, perché la sua assenza pesa sulla scelta. */}
      <Facts>
        {(c.services || p.can.edit) && <Fact k={tr("governance.devsecops.servizi")}>{c.services || "—"}</Fact>}
        {(c.functions || c.supports_critical_function || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.supported_functions")}>
            {c.functions || "—"}
            {c.supports_critical_function && (
              <span className="ml-1.5 border border-flag px-1 text-[10.5px] font-semibold text-flag">
                {tr("governance.riskdetail.funzione_critica")}
              </span>
            )}
          </Fact>
        )}
        {(c.criticality_name || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.criticita")}>{c.criticality_name || "—"}</Fact>
        )}
        <Fact k={tr("governance.riskdetail.durata")}>
          {date(c.start_date)} – {date(c.end_date)}
          {c.notice_days != null && (
            <span className="text-muted">
              {tr("governance.riskdetail.notice_days", { notice_days: c.notice_days })}
            </span>
          )}
          {c.auto_renewal && <span className="text-muted">{tr("governance.riskdetail.auto_renewal")}</span>}
        </Fact>
        {(c.annual_cost_cents != null || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.annual_cost")}>
            {c.annual_cost_cents != null ? moneyExact(c.annual_cost_cents, c.currency ?? "EUR") : "—"}
          </Fact>
        )}
        {(c.data_locations.length > 0 || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.data_stored_in")}>{c.data_locations.join(", ") || "—"}</Fact>
        )}
        {(c.processing_locations.length > 0 || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.data_processed_in")}>{c.processing_locations.join(", ") || "—"}</Fact>
        )}
        {(c.subcontractors.length > 0 || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.subcontracting")}>
            {c.subcontractors.length
              ? c.subcontractors
                  .map((s) => `${s.name}${s.country ? ` (${s.country})` : ""}${s.service ? `: ${s.service}` : ""}`)
                  .join("; ")
              : "—"}
          </Fact>
        )}
        <Fact k={tr("governance.riskdetail.exit_strategy")}>
          {c.exit_strategy ? <Markdown text={c.exit_strategy} /> : "—"}
          {c.exit_tested_on && (
            <span className="block text-[12px] text-muted">
              {tr("governance.riskdetail.tested_on", { date: date(c.exit_tested_on) })}
            </span>
          )}
        </Fact>
        {(c.governing_law || p.can.edit) && (
          <Fact k={tr("governance.riskdetail.applicable_law")}>{c.governing_law ?? "—"}</Fact>
        )}
        {(c.rto_minutes != null || c.rpo_minutes != null || p.can.edit) && (
          <Fact k={tr("continuity.contract.commitment")}>
            {tr("continuity.contract.values", { rto: fmtMinutes(c.rto_minutes), rpo: fmtMinutes(c.rpo_minutes) })}
          </Fact>
        )}
        {(c.applications.length > 0 || p.can.edit) && (
          <Fact k={tr("governance.compliance.applicazioni")}>
            {c.applications.map((a) => a.title).join(", ") || "—"}
          </Fact>
        )}
        {(c.entities.length > 0 || p.can.edit) && (
          <Fact k={tr("entities.contract.fact")}>{c.entities.map((e) => e.name).join(", ") || "—"}</Fact>
        )}
      </Facts>
      <ErrorNote error={del.error} />
    </article>
  );
}

const list = (s: string) =>
  s
    .split(/[,\s]+/)
    .map((x) => x.trim().toUpperCase())
    .filter(Boolean);

function ContractForm({
  p,
  refKey,
  c,
  onDone,
}: {
  p: ProviderView;
  refKey: string;
  c?: Contract;
  onDone?: () => void;
}) {
  const refresh = useRefresh(refKey);
  const [open, setOpen] = useState(!!c);
  const entities = useQuery({ queryKey: ["risk", "entities"], queryFn: riskApi.entities, enabled: open });
  const [f, setF] = useState({
    reference: c?.reference ?? "",
    service_type: c?.service_type ?? "",
    services: c?.services ?? "",
    functions: c?.functions ?? "",
    critical: c?.supports_critical_function ?? false,
    criticality: c?.criticality ?? "",
    start: c?.start_date ?? "",
    end: c?.end_date ?? "",
    notice: c?.notice_days?.toString() ?? "",
    cost: c?.annual_cost_cents != null ? String(c.annual_cost_cents / 100) : "",
    currency: c?.currency ?? "EUR",
    data: c?.data_locations.join(", ") ?? "",
    processing: c?.processing_locations.join(", ") ?? "",
    subs: c?.subcontractors.map((s) => [s.name, s.country ?? "", s.service ?? ""].join(" | ")).join("\n") ?? "",
    exit: c?.exit_strategy ?? "",
    tested: c?.exit_tested_on ?? "",
    law: c?.governing_law ?? "",
    renewal: c?.auto_renewal ?? false,
    apps: c?.applications.map((a) => a.id) ?? [],
    ents: c?.entities.map((e) => e.id) ?? [],
    rto: c?.rto_minutes ?? null,
    rpo: c?.rpo_minutes ?? null,
  });
  const save = useSingleSubmission({
    mutationFn: () => {
      const body: ContractInput = {
        reference: f.reference,
        service_type: f.service_type,
        services: f.services,
        functions: f.functions,
        supports_critical_function: f.critical,
        criticality: f.criticality,
        start_date: f.start,
        end_date: f.end,
        notice_days: num(f.notice),
        annual_cost_cents: num(f.cost) != null ? Math.round(num(f.cost)! * 100) : undefined,
        currency: f.currency,
        data_locations: list(f.data),
        processing_locations: list(f.processing),
        subcontractors: f.subs
          .split("\n")
          .map((l) => l.split("|").map((x) => x.trim()))
          .filter((x) => x[0])
          .map(([name, country, service]) => ({ name, country, service })),
        exit_strategy: f.exit,
        exit_tested_on: f.tested,
        governing_law: f.law,
        auto_renewal: f.renewal,
        applications: f.apps,
        // Le entità si mandano solo se l'elenco è arrivato: così non si cancellano per sbaglio.
        entities: entities.data ? f.ents : undefined,
        rto_minutes: f.rto,
        rpo_minutes: f.rpo,
      };
      // Preavviso e costo cancellati dal campo si svuotano: prima restavano quelli vecchi, senza dirlo.
      if (c) {
        const emptied = (
          [
            ["notice_days", f.notice, c.notice_days],
            ["annual_cost_cents", f.cost, c.annual_cost_cents],
          ] as const
        )
          .filter(([, now, was]) => now.trim() === "" && was != null)
          .map(([name]) => name);
        if (emptied.length > 0) body.clear = emptied;
      }
      return c ? riskApi.updateContract(c.id, body) : riskApi.createContract(refKey, body);
    },
    onSuccess: () => {
      refresh();
      if (c) onDone?.();
      else setOpen(false);
    },
  });
  if (!open)
    return (
      <button className="btn self-start" onClick={() => setOpen(true)}>
        {tr("governance.riskdetail.new_contract")}
      </button>
    );
  const input = (label: string, k: keyof typeof f, props: Record<string, unknown> = {}, w = "w-44") => (
    <label className={`flex ${w} flex-col gap-1`}>
      <span className="label">{label}</span>
      <input
        className="field"
        value={f[k] as string}
        onChange={(e) => setF({ ...f, [k]: e.target.value })}
        {...props}
      />
    </label>
  );
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        {input(tr("governance.compliance.riferimento"), "reference", { required: true }, "w-40")}
        {input(
          tr("governance.riskdetail.ict_service_type"),
          "service_type",
          {},
          "min-w-0 flex-[1_1_200px]" /* i18n-ok: classi CSS */,
        )}
        {input(tr("governance.riskdetail.inizio"), "start", { type: "date" })}
        {input(tr("governance.requirements.scadenza"), "end", { type: "date" })}
        {input(tr("governance.riskdetail.notice_days_2"), "notice", { inputMode: "numeric" }, "w-36")}
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.riskdetail.services_provided")}</span>
        <textarea
          className="field min-h-12"
          value={f.services}
          onChange={(e) => setF({ ...f, services: e.target.value })}
        />
      </label>
      <div className="flex flex-wrap items-end gap-3">
        {input(
          tr("governance.riskdetail.supported_functions"),
          "functions",
          {},
          "min-w-0 flex-[1_1_260px]" /* i18n-ok: classi CSS */,
        )}
        <label className="flex w-36 flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.criticita")}</span>
          <Select className="field" value={f.criticality} onChange={(e) => setF({ ...f, criticality: e.target.value })}>
            <option value="">—</option>
            {Object.entries({
              low: tr("governance.pipelinepolicy.bassa"),
              medium: tr("governance.pipelinepolicy.media"),
              high: tr("governance.pipelinepolicy.alta"),
              critical: tr("governance.pipelinepolicy.critica"),
            }).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input type="checkbox" checked={f.critical} onChange={(e) => setF({ ...f, critical: e.target.checked })} />
          {tr("governance.riskdetail.supports_a_critical_function_or")}
        </label>
      </div>
      <div className="flex flex-wrap gap-3">
        {input(tr("governance.riskdetail.data_countries_storage"), "data", { placeholder: "IT, DE" }, "w-56")}
        {input(tr("governance.riskdetail.data_countries_processing"), "processing", { placeholder: "IT" }, "w-56")}
        {input(tr("governance.riskdetail.annual_cost"), "cost", { inputMode: "decimal" }, "w-36")}
        {input(tr("governance.riskdetail.valuta"), "currency", { maxLength: 3 }, "w-20")}
        {input(tr("governance.riskdetail.applicable_law"), "law", {}, "w-40")}
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.riskdetail.subcontractors_one_per_line_name")}</span>
        <textarea
          className="field min-h-12 font-mono text-[12.5px]"
          value={f.subs}
          onChange={(e) => setF({ ...f, subs: e.target.value })}
        />
      </label>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-0 flex-[1_1_320px] flex-col gap-1">
          <span className="label">{tr("governance.riskdetail.exit_strategy")}</span>
          <textarea className="field min-h-12" value={f.exit} onChange={(e) => setF({ ...f, exit: e.target.value })} />
        </label>
        {input(tr("governance.riskdetail.exit_tested_on"), "tested", { type: "date" })}
        <label className="flex items-center gap-2 pb-2 text-[13px]">
          <input type="checkbox" checked={f.renewal} onChange={(e) => setF({ ...f, renewal: e.target.checked })} />
          {tr("governance.riskdetail.auto_renewal_2")}
        </label>
      </div>
      {/* Impegno di ripristino del fornitore: lo legge la continuità operativa. */}
      <div className="flex flex-wrap items-end gap-4">
        <DurationInput label={tr("continuity.contract.rto")} value={f.rto} onChange={(m) => setF({ ...f, rto: m })} />
        <DurationInput label={tr("continuity.contract.rpo")} value={f.rpo} onChange={(m) => setF({ ...f, rpo: m })} />
      </div>
      {p.application_refs.length > 0 && (
        <fieldset className="m-0 flex flex-wrap gap-x-4 gap-y-1 border-0 p-0">
          <legend className="label mb-1">{tr("governance.riskdetail.covered_applications")}</legend>
          {p.application_refs.map((a) => (
            <label key={a.id} className="flex items-baseline gap-1.5 text-[13px]">
              <input
                type="checkbox"
                checked={f.apps.includes(a.id)}
                onChange={() =>
                  setF({ ...f, apps: f.apps.includes(a.id) ? f.apps.filter((x) => x !== a.id) : [...f.apps, a.id] })
                }
              />
              {a.title}
            </label>
          ))}
        </fieldset>
      )}
      {entities.data && (
        <fieldset className="m-0 flex flex-wrap gap-x-4 gap-y-1 border-0 p-0">
          <legend className="label mb-1">{tr("entities.contract.legend")}</legend>
          {entities.data.items.length === 0 && (
            <p className="m-0 text-[12.5px] text-muted">{tr("entities.contract.none_defined")}</p>
          )}
          {entities.data.items.map((e) => (
            <label key={e.id} className="flex items-baseline gap-1.5 text-[13px]">
              <input
                type="checkbox"
                checked={f.ents.includes(e.id)}
                onChange={() =>
                  setF({ ...f, ents: f.ents.includes(e.id) ? f.ents.filter((x) => x !== e.id) : [...f.ents, e.id] })
                }
              />
              {e.name}
            </label>
          ))}
        </fieldset>
      )}
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {c ? tr("governance.compliancesections.salva") : tr("governance.riskdetail.add_the_contract")}
        </button>
        <button type="button" className="btn" onClick={() => (c ? onDone?.() : setOpen(false))}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
