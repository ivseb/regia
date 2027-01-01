// Vista di crisi dell'incidente, pensata prima per il telefono:
// l'orologio delle notifiche in cima, la prossima azione, e una barra fissa in basso con i comandi
// che si usano con il pollice. Sotto, l'impatto sulle applicazioni (dal grafo), i fornitori,
// decisioni e comunicazioni, la bozza della notifica e la cronologia. Su schermo largo le stesse
// parti stanno in due colonne e la barra torna una riga sotto l'intestazione.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import {
  crisisApi,
  type CrisisApp,
  type CrisisView,
  type DraftField,
  type NextAction,
  type TimelineItem,
} from "../../api/crisisApi";
import { riskApi, EVENT_KINDS, type IncidentPrivacy, type Notification } from "../../api/riskApi";
import { useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle, StageGate, date, useSingleSubmission } from "../../components/ui";
import { Countdown, dateTime, fromLocalInput } from "../../components/riskUi";
import { EntitySelect } from "../../components/select";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { fmtDateTime, fmtDuration, fmtNumber } from "../../i18n/format";
import { Markdown } from "../../components/markdown";
import { environmentName } from "../../components/environments";
import { ConfirmStep } from "../../components/ConfirmStep";
import { StepEffects } from "../../components/StepEffects";
import { needsConfirm } from "../../lib/transitions";
import { useStateName } from "../../lib/stateLabels";
import type { Transition } from "../../api/goBackApi";

type T = ReturnType<typeof useT>;

function useRefresh(refKey: string) {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: ["risk"] });
    void qc.invalidateQueries({ queryKey: ["element", refKey] });
    void qc.invalidateQueries({ queryKey: ["activity"] });
  };
}

function Heading({ id, children }: { id: string; children: ReactNode }) {
  return (
    <div id={id} className="scroll-mt-16">
      <SectionTitle>{children}</SectionTitle>
    </div>
  );
}

const pending = (n: Notification) => n.status === "pending" || n.status === "draft";

export function IncidentCrisisPage({ refKey }: { refKey: string }) {
  const t = useT();
  const view = useQuery({
    queryKey: ["risk", "crisis", refKey],
    queryFn: () => crisisApi.crisis(refKey),
    refetchInterval: 60_000,
  });
  const detail = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) });
  const [recording, setRecording] = useState<null | "choose" | "decision" | "communication" | "update" | "contained">(
    null,
  );
  const [draftOpen, setDraftOpen] = useState(false);
  const x = view.data;
  const d = detail.data;
  if (view.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={view.error} />
      </div>
    );
  if (!x || !d) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  const inc = x.incident;
  const manage = inc.can.manage;
  const closed = d.element.state_category === "done" || d.element.state_category === "cancelled";
  const open = (id: string) =>
    window.setTimeout(() => document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" }), 120);
  const goDraft = () => {
    setDraftOpen(true);
    open("bozza");
  };
  const waiting = inc.notifications
    .filter(pending)
    .sort((a, b) => new Date(a.due_at ?? 8.64e15).getTime() - new Date(b.due_at ?? 8.64e15).getTime());
  return (
    <article
      className="flex min-w-0 flex-1 flex-col break-words pb-28 md:pb-10"
      aria-label={t("crisis.page.label", { key: inc.key })}
    >
      <header className="flex flex-col gap-2 border-b-2 border-rule px-4 pb-3 pt-4 md:px-7">
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <Link to="/e/$key" params={{ key: inc.key }} search={{ tab: "details" }} className="font-mono text-[12.5px]">
            {"← "}
            {inc.key}
          </Link>
          <span className="label text-flag">{t("crisis.page.title")}</span>
          {inc.major && (
            <span className="label border border-flag px-1.5 py-0.5 text-flag">{t("crisis.page.major")}</span>
          )}
        </div>
        <h1 className="m-0 text-[22px] font-bold leading-tight tracking-[-0.02em] md:text-[28px]">
          {inc.element.title}
        </h1>
        <StageGate states={d.phases} current={d.element.state} size="lg" names />
        <p className="m-0 text-[12.5px] text-muted">
          {t("crisis.page.meta", {
            detected: dateTime(inc.detected_at),
            hours: fmtNumber(Math.round(inc.duration_hours * 10) / 10),
          })}
          {inc.lead ? ` · ${t("crisis.page.lead", { name: inc.lead })}` : ""}
        </p>
      </header>

      <Clock
        classified={!!inc.classified_at}
        notifications={waiting}
        privacy={inc.privacy}
        onPrepare={x.draft.notification ? goDraft : undefined}
        incidentKey={inc.key}
        manage={manage}
      />
      <NextCard next={x.next} stale={x.stale_hours} />

      {manage && !closed && (
        <ActionBar
          x={x}
          refKey={refKey}
          elementId={d.element.id}
          forward={(d.transitions as Transition[]).filter(
            (tr) => tr.forward && tr.blocked.length === 0 && !tr.comment_required,
          )}
          onRecord={setRecording}
          onDraft={goDraft}
        />
      )}

      <div className="grid min-w-0 grid-cols-1 gap-x-8 gap-y-6 px-4 py-5 md:px-7 lg:grid-cols-[minmax(0,1fr)_minmax(0,440px)]">
        <div className="flex min-w-0 flex-col gap-6 lg:col-start-1 lg:row-start-1">
          <Impact apps={x.applications} detected={inc.detected_at} refKey={refKey} manage={manage} />
          <Providers x={x} />
        </div>
        <div className="flex min-w-0 flex-col gap-6 lg:col-start-2 lg:row-span-2 lg:row-start-1">
          <Decisions x={x} manage={manage} onRecord={setRecording} />
          <Draft x={x} refKey={refKey} manage={manage} open={draftOpen} onOpen={setDraftOpen} />
        </div>
        <div className="flex min-w-0 flex-col gap-6 lg:col-start-1 lg:row-start-2">
          <Timeline items={x.timeline} />
        </div>
      </div>

      {recording === "choose" && <ChooseDialog onPick={setRecording} onClose={() => setRecording(null)} />}
      {recording && recording !== "choose" && (
        <RecordDialog kind={recording} refKey={refKey} onClose={() => setRecording(null)} />
      )}
    </article>
  );
}

// ---------------------------------------------------------------------
// Orologio e prossima azione

function Clock({
  notifications,
  privacy,
  onPrepare,
  incidentKey,
  manage,
  classified,
}: {
  classified: boolean;
  notifications: Notification[];
  privacy?: IncidentPrivacy | null;
  /** Porta alla bozza di questa pagina; manca quando la notifica si prepara solo dalla scheda dell'incidente. */
  onPrepare?: () => void;
  incidentKey: string;
  manage: boolean;
}) {
  const t = useT();
  // La notifica al Garante (GDPR) conta come le altre: la Vista DPO
  // e la vista di crisi dello stesso incidente dicono la stessa cosa.
  const gdpr = privacy && (privacy.status === "open" || privacy.status === "overdue") ? privacy : null;
  const clockRow = (n: Notification, first: boolean) => (
    <div
      key={n.id}
      className={`flex flex-wrap items-center gap-x-5 gap-y-2 border-l-4 px-4 py-3 md:px-7 ${first ? "border-flag bg-sel" : "border-hair"}`}
    >
      <div className="flex min-w-0 flex-[1_1_14rem] flex-col gap-0.5">
        <span className="label text-flag">{first ? t("crisis.clock.next") : n.scheme_name.split(" · ")[0]}</span>
        <span className="text-[14px] font-semibold">
          {n.scheme_name.split(" · ")[0]} · {n.stage_name}
        </span>
        <span className="text-[12.5px] text-muted tabular">
          {n.due_at
            ? t("crisis.clock.due", { when: dateTime(n.due_at) })
            : n.stage_key === "voluntary"
              ? t("notifications.voluntary.badge")
              : t("crisis.clock.waiting")}
          {n.status === "draft" ? ` · ${t("crisis.clock.draft")}` : ""}
        </span>
      </div>
      <span className={first ? "text-[20px]" : "text-[15px]"}>
        <Countdown due={n.due_at} />
      </span>
      {first && manage && onPrepare && (
        <button type="button" className="btn btn-primary min-h-[44px] justify-center" onClick={onPrepare}>
          {t("crisis.clock.prepare")}
        </button>
      )}
      {first && manage && !onPrepare && (
        <Link
          to="/e/$key"
          params={{ key: incidentKey }}
          search={{ tab: "details" }}
          hash="notifiche"
          className="btn btn-primary min-h-[44px] justify-center no-underline"
        >
          {t("crisis.clock.prepare")}
        </Link>
      )}
    </div>
  );
  return (
    <section id="orologio" aria-label={t("crisis.clock.title")} className="flex flex-col border-b border-hair">
      {gdpr && <GdprRow p={gdpr} first={notifications.length === 0} />}
      {notifications.length === 0 ? (
        !gdpr && (
          <p
            className={`m-0 border-l-4 px-4 py-3 text-[13px] md:px-7 ${classified ? "border-rule text-muted" : "border-flag"}`}
          >
            {t(classified ? "crisis.clock.none" : "crisis.clock.pending")}
          </p>
        )
      ) : (
        <>
          {notifications.slice(0, 1).map((n) => clockRow(n, true))}
          {notifications.length > 1 && (
            <details className="border-t border-hair">
              <summary className="min-h-[44px] cursor-pointer px-4 py-3 text-[13px] text-muted md:min-h-[24px] md:px-7">
                {t("crisis.clock.others", { count: notifications.length - 1 })}
              </summary>
              {notifications.slice(1).map((n) => clockRow(n, false))}
            </details>
          )}
        </>
      )}
    </section>
  );
}

/** La notifica al Garante della violazione di dati personali: la invia il DPO dalla Vista DPO. */
function GdprRow({ p, first }: { p: IncidentPrivacy; first: boolean }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const dpoView = ["*", "privacy.read", "privacy.write"].some((x) => perms.includes(x));
  return (
    <div
      className={`flex flex-wrap items-center gap-x-5 gap-y-2 border-l-4 px-4 py-3 md:px-7 ${p.status === "overdue" ? "border-danger" : "border-flag"} ${first ? "bg-sel" : ""}`}
      data-testid="crisi-gdpr"
    >
      <div className="flex min-w-0 flex-[1_1_14rem] flex-col gap-0.5">
        <span className="label text-flag">{first ? t("crisis.clock.next") : "GDPR"}</span>
        <span className="text-[14px] font-semibold">{t("crisis.incident.gdpr")}</span>
        <span className="text-[12.5px] text-muted tabular">
          {t("crisis.clock.due", { when: dateTime(p.deadline_at) })}
          {" · "}
          {p.dpos.length > 0
            ? t("crisis.incident.gdprWho", { dpos: p.dpos.join(", ") })
            : t("application.breach.noDpo")}
        </span>
        {p.status === "overdue" && (
          <span className="text-[12.5px] font-semibold text-danger">{t("crisis.incident.gdprExpired")}</span>
        )}
      </div>
      <span className={first ? "text-[20px]" : "text-[15px]"}>
        <Countdown due={p.deadline_at} />
      </span>
      {dpoView && (
        <Link to="/privacy" search={{ tab: "breaches" }} className="btn min-h-[44px] justify-center no-underline">
          {t("crisis.incident.gdprOpen")}
        </Link>
      )}
    </div>
  );
}

function NextCard({ next, stale }: { next: NextAction; stale: number }) {
  const t = useT();
  if (next.kind === "none") return null;
  return (
    <section
      aria-label={t("crisis.next.title")}
      className="flex flex-col gap-0.5 border-b border-hair px-4 py-3 md:px-7"
    >
      <span className="label text-muted">{t("crisis.next.title")}</span>
      <p className="m-0 text-[15px] font-semibold">{t(`crisis.next.${next.kind}.text`)}</p>
      {next.kind === "update" && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("crisis.next.update.stale", { hours: fmtNumber(stale, { maximumFractionDigits: 1 }) })}
        </p>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Barra d'azione: fissa in basso sul telefono, in riga sotto l'intestazione su schermo largo.

function ActionBar({
  x,
  refKey,
  elementId,
  forward,
  onRecord,
  onDraft,
}: {
  x: CrisisView;
  refKey: string;
  elementId: string;
  forward: Transition[];
  onRecord: (k: "choose" | "decision" | "communication" | "update" | "contained") => void;
  onDraft: () => void;
}) {
  const t = useT();
  const refresh = useRefresh(refKey);
  const stateName = useStateName();
  const move = useMutation({ mutationFn: (to: string) => api.transition(elementId, to), onSuccess: refresh });
  const classify = useMutation({ mutationFn: () => riskApi.classify(refKey, false), onSuccess: refresh });
  const failed = classify.error ?? move.error;
  const kind = x.next.kind;
  let primary: ReactNode = null;
  const btn = "btn btn-primary min-h-[44px] flex-[1_1_0] justify-center";
  if (kind === "classify")
    primary = (
      <button type="button" className={btn} disabled={classify.isPending} onClick={() => classify.mutate()}>
        {t("crisis.bar.classify")}
      </button>
    );
  else if (kind === "notify")
    primary = (
      <button type="button" className={btn} onClick={onDraft}>
        {t("crisis.bar.notify")}
      </button>
    );
  else if (kind === "contain")
    primary = (
      <button type="button" className={btn} onClick={() => onRecord("contained")}>
        {t("crisis.bar.contain")}
      </button>
    );
  else if (kind === "update")
    primary = (
      <button type="button" className={btn} onClick={() => onRecord("update")}>
        {t("crisis.bar.update")}
      </button>
    );
  else if (kind === "resolve")
    primary = (
      <Link to="/e/$key" params={{ key: x.incident.key }} search={{ tab: "details" }} className={`${btn} no-underline`}>
        {t("crisis.bar.resolve")}
      </Link>
    );
  else if (kind === "close" && forward[0])
    primary = needsConfirm(forward[0]) ? (
      <ConfirmStep
        label={forward[0].label}
        question={t("budgetCheck.confirmTitle", { step: forward[0].label })}
        confirmLabel={t("transitions.go", { label: forward[0].label })}
        disabled={move.isPending}
        className="min-h-[44px] flex-[1_1_0] justify-center"
        onConfirm={() => move.mutate(forward[0].to)}
      >
        <StepEffects step={forward[0]} itemKey={x.incident.key} phase={stateName(forward[0].to)} />
      </ConfirmStep>
    ) : (
      <button type="button" className={btn} disabled={move.isPending} onClick={() => move.mutate(forward[0].to)}>
        {forward[0].label}
      </button>
    );
  else if (kind === "postmortem")
    primary = (
      <Link to="/e/$key" params={{ key: x.incident.key }} search={{ tab: "details" }} className={`${btn} no-underline`}>
        {t("crisis.bar.postmortem")}
      </Link>
    );
  return (
    <nav
      aria-label={t("crisis.bar.label")}
      className="fixed inset-x-0 bottom-0 z-40 flex flex-wrap gap-2 border-t-2 border-rule bg-bg px-4 py-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] md:static md:z-auto md:border-b md:border-t-0 md:border-hair md:px-7 md:py-3"
    >
      {primary}
      <button type="button" className="btn min-h-[44px] flex-[1_1_0] justify-center" onClick={() => onRecord("choose")}>
        {t("crisis.bar.record")}
      </button>
      {x.draft.notification && kind !== "notify" && (
        <button type="button" className="btn min-h-[44px] flex-[1_1_0] justify-center" onClick={onDraft}>
          {t("crisis.bar.draft")}
        </button>
      )}
      {failed != null && (
        <div className="order-first basis-full">
          <ErrorNote error={failed} />
        </div>
      )}
    </nav>
  );
}

function ChooseDialog({
  onPick,
  onClose,
}: {
  onPick: (k: "decision" | "communication" | "update" | "contained") => void;
  onClose: () => void;
}) {
  const t = useT();
  const kinds = ["decision", "communication", "update", "contained"] as const;
  return (
    <Dialog title={t("crisis.record.choose")} onClose={onClose}>
      <div className="flex flex-col gap-2">
        {kinds.map((k) => (
          <button key={k} type="button" className="btn min-h-[44px] justify-start" onClick={() => onPick(k)}>
            <span className="flex flex-col items-start text-left">
              <span>{t(`crisis.record.kind.${k}`)}</span>
              <span className="text-[12px] font-normal text-muted">{t(`crisis.record.hint.${k}`)}</span>
            </span>
          </button>
        ))}
      </div>
    </Dialog>
  );
}

function RecordDialog({
  kind,
  refKey,
  onClose,
}: {
  kind: "decision" | "communication" | "update" | "contained";
  refKey: string;
  onClose: () => void;
}) {
  const t = useT();
  const refresh = useRefresh(refKey);
  const [text, setText] = useState("");
  const [at, setAt] = useState("");
  const add = useSingleSubmission({
    mutationFn: () => riskApi.addEvent(refKey, { kind, text, at: fromLocalInput(at) }),
    onSuccess: () => {
      refresh();
      onClose();
    },
  });
  return (
    <Dialog title={t(`crisis.record.kind.${kind}`)} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("crisis.record.text")}</span>
          <textarea
            className="field min-h-24"
            required
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={t(`crisis.record.placeholder.${kind}`)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("crisis.record.when")}</span>
          <input className="field" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
        </label>
        <ErrorNote error={add.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={add.isPending || !text.trim()}>
            {t("crisis.record.save")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("crisis.record.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

// ---------------------------------------------------------------------
// Impatto: applicazioni colpite e fornitori

function Impact({
  apps,
  detected,
  refKey,
  manage,
}: {
  apps: CrisisApp[];
  detected: string;
  refKey: string;
  manage: boolean;
}) {
  const t = useT();
  const refresh = useRefresh(refKey);
  const [pick, setPick] = useState("");
  const link = useMutation({
    mutationFn: (app: string) => riskApi.linkIncident(refKey, app),
    onSuccess: () => {
      setPick("");
      refresh();
    },
  });
  return (
    <section aria-label={t("crisis.impact.title")} className="flex flex-col gap-3">
      <Heading id="impatto">{t("crisis.impact.title")}</Heading>
      {/* In emergenza l'applicazione colpita si indica qui, senza cercare un'altra scheda. */}
      {apps.length === 0 &&
        (manage ? (
          <form
            className="flex flex-wrap items-end gap-2"
            data-testid="crisi-collega-applicazione"
            onSubmit={(e) => {
              e.preventDefault();
              if (pick) link.mutate(pick);
            }}
          >
            <label className="flex min-w-0 flex-[1_1_14rem] flex-col gap-1">
              <span className="label">{t("crisis.impact.pick")}</span>
              <EntitySelect
                kind="element"
                types={["application"]}
                className="field"
                aria-label={t("crisis.impact.pick")}
                placeholder={t("crisis.impact.search")}
                value={pick}
                onChange={setPick}
              />
            </label>
            <button className="btn min-h-[44px]" disabled={!pick || link.isPending}>
              {t("crisis.impact.link")}
            </button>
          </form>
        ) : (
          <p className="m-0 text-[13px] text-muted">{t("crisis.impact.none")}</p>
        ))}
      <ErrorNote error={link.error} />
      {apps.map((a) => (
        <AppCard key={a.ref.id} a={a} detected={detected} />
      ))}
    </section>
  );
}

function RefLinks({ items }: { items: { key: string; title: string }[] }) {
  return (
    <span className="inline-flex flex-wrap gap-x-3 gap-y-1">
      {items.map((r) => (
        <Link key={r.key} to="/e/$key" params={{ key: r.key }} className="inline-flex min-h-[24px] items-center">
          <span className="font-mono">{r.key}</span>
          <span className="ml-1 min-w-0 break-words">{r.title}</span>
        </Link>
      ))}
    </span>
  );
}

function Row({ k, children }: { k: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[110px_minmax(0,1fr)] gap-x-3 text-[13px]">
      <span className="label text-muted">{k}</span>
      <span className="min-w-0 [overflow-wrap:anywhere]">{children}</span>
    </div>
  );
}

function AppCard({ a, detected }: { a: CrisisApp; detected: string }) {
  const t = useT();
  const r = a.last_release;
  const hoursBefore = r
    ? Math.max(0, Math.round((new Date(detected).getTime() - new Date(r.at).getTime()) / 3_600_000))
    : 0;
  return (
    <article className="flex flex-col gap-1.5 border-l-2 border-rule pl-3">
      <h4 className="m-0 flex flex-wrap items-baseline gap-x-2 text-[15px] font-semibold">
        <Link to="/e/$key" params={{ key: a.ref.key }} search={{ tab: "production" }}>
          <span className="font-mono text-[12.5px]">{a.ref.key}</span> {a.ref.title}
        </Link>
        {a.ref.critical && <span className="label text-flag">{t("crisis.impact.critical")}</span>}
        {a.criticality && <span className="label text-muted">{t(`crisis.crit.${a.criticality as "low"}`)}</span>}
      </h4>
      <Row k={t("crisis.impact.release")}>
        {r ? (
          <span>
            <span className="font-mono">{r.version}</span> · {environmentName(r.environment)} · {fmtDateTime(r.at)}
            {r.suspect && (
              <span className="ml-2 font-semibold text-flag">
                {t("crisis.impact.suspect", { hours: fmtNumber(hoursBefore) })}
              </span>
            )}
          </span>
        ) : (
          <span className="text-muted">{t("crisis.impact.noRelease")}</span>
        )}
      </Row>
      <Row k={t("crisis.impact.vulns")}>
        {a.vulns.open === 0 ? (
          <span className="text-muted">{t("crisis.impact.noVulns")}</span>
        ) : (
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: a.ref.title }}>
            {t("crisis.impact.vulnsText", { open: a.vulns.open, overdue: a.vulns.overdue, critical: a.vulns.critical })}
          </Link>
        )}
      </Row>
      {a.risks.length > 0 && (
        <Row k={t("crisis.impact.risks")}>
          <RefLinks items={a.risks} />
        </Row>
      )}
      {a.other_incidents.length > 0 && (
        <Row k={t("crisis.impact.otherIncidents")}>
          <RefLinks items={a.other_incidents} />
        </Row>
      )}
      {a.dependents.length > 0 && (
        <Row k={t("crisis.impact.dependents")}>
          <RefLinks items={a.dependents} />
        </Row>
      )}
      {a.runbooks.length > 0 && (
        <Row k={t("crisis.impact.runbooks")}>
          <RefLinks items={a.runbooks} />
        </Row>
      )}
      <p className="m-0 text-[12.5px] text-muted">
        {a.team ? t("crisis.impact.team", { team: a.team }) : t("crisis.impact.noTeam")}
        {a.rto_minutes != null ? ` · ${t("crisis.impact.rto", { time: fmtDuration(a.rto_minutes) })}` : ""}
      </p>
    </article>
  );
}

function Providers({ x }: { x: CrisisView }) {
  const t = useT();
  if (x.providers.length === 0) return null;
  return (
    <section aria-label={t("crisis.providers.title")} className="flex flex-col gap-2">
      <Heading id="fornitori">{t("crisis.providers.title")}</Heading>
      {x.providers.map((p) => (
        <p key={p.ref.id} className="m-0 flex flex-col gap-0.5 border-l-2 border-hair pl-3 text-[13px]">
          <span className="flex flex-wrap items-baseline gap-x-2">
            <Link to="/e/$key" params={{ key: p.ref.key }} className="font-semibold">
              {p.ref.title}
            </Link>
            {p.cause && <span className="label text-flag">{t("crisis.providers.cause")}</span>}
            {p.critical && <span className="label text-muted">{t("crisis.providers.critical")}</span>}
          </span>
          <span className="text-muted">
            {p.applications.length > 0
              ? t("crisis.providers.serves", { apps: p.applications.join(", ") })
              : t("crisis.providers.noApps")}
            {p.next_end ? ` · ${t("crisis.providers.contractEnd", { date: date(p.next_end) })}` : ""}
          </span>
        </p>
      ))}
    </section>
  );
}

// ---------------------------------------------------------------------
// Decisioni e comunicazioni

function Decisions({
  x,
  manage,
  onRecord,
}: {
  x: CrisisView;
  manage: boolean;
  onRecord: (k: "decision" | "communication") => void;
}) {
  const t = useT();
  const block = (kind: "decision" | "communication", items: CrisisView["decisions"]) => (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-baseline justify-between gap-2">
        <h4 className="label m-0 text-muted">{t(`crisis.decisions.${kind}`)}</h4>
        {manage && (
          <button
            type="button"
            className="min-h-[24px] text-[12.5px] text-accent underline"
            onClick={() => onRecord(kind)}
          >
            {t("crisis.decisions.add")}
          </button>
        )}
      </div>
      {items.length === 0 && <p className="m-0 text-[13px] text-muted">{t(`crisis.decisions.${kind}None`)}</p>}
      <ol className="m-0 flex list-none flex-col gap-1.5 p-0">
        {items.map((e) => (
          <li key={e.id} className="flex flex-col text-[13px]">
            <span className="font-mono text-[11.5px] text-muted tabular">
              {dateTime(e.at)}
              {e.created_by ? ` · ${e.created_by}` : ""}
            </span>
            <Markdown text={e.text} />
          </li>
        ))}
      </ol>
    </div>
  );
  return (
    <section aria-label={t("crisis.decisions.title")} className="flex flex-col gap-3">
      <Heading id="decisioni">{t("crisis.decisions.title")}</Heading>
      {block("decision", x.decisions)}
      {block("communication", x.communications)}
    </section>
  );
}

// ---------------------------------------------------------------------
// Bozza della notifica

function fieldValue(f: DraftField): string {
  if (f.missing) return "";
  switch (f.kind) {
    case "date":
      return fmtDateTime(f.value);
    case "minutes":
      return fmtDuration(Number(f.value));
    case "money":
      return moneyExact(Number(f.value));
    case "number":
      return fmtNumber(Number(f.value));
    default:
      return f.value;
  }
}

/** Il testo della bozza dai campi: «etichetta: valore», una riga per campo compilato. */
function composeDraft(t: T, fields: DraftField[]): string {
  return fields
    .filter((f) => !f.missing)
    .map((f) => {
      const v = fieldValue(f);
      const label = t(`crisis.draft.field.${f.key as "incident"}`);
      return v.includes("\n")
        ? `${label}:\n${v
            .split("\n")
            .map((l) => `- ${l}`)
            .join("\n")}`
        : `${label}: ${v}`;
    })
    .join("\n");
}

function Draft({
  x,
  refKey,
  manage,
  open,
  onOpen,
}: {
  x: CrisisView;
  refKey: string;
  manage: boolean;
  open: boolean;
  onOpen: (v: boolean) => void;
}) {
  const t = useT();
  const refresh = useRefresh(refKey);
  const n = x.draft.notification;
  const [content, setContent] = useState<string | null>(null);
  const [ref, setRef] = useState("");
  const [channel, setChannel] = useState("");
  const [at, setAt] = useState("");
  const text = content ?? (n?.content || composeDraft(t, x.draft.fields));
  const save = useMutation({ mutationFn: () => riskApi.saveDraft(n!.id, text), onSuccess: refresh });
  const submit = useMutation({
    mutationFn: () =>
      riskApi.submit(n!.id, { content: text, reference: ref, channel, submitted_at: fromLocalInput(at) }),
    onSuccess: () => {
      refresh();
      onOpen(false);
      setContent(null);
    },
  });
  const required = x.draft.fields.filter((f) => f.required);
  const others = x.draft.fields.filter((f) => !f.required);
  const fieldRow = (f: DraftField) => (
    <div
      key={f.key}
      className={`grid grid-cols-[120px_minmax(0,1fr)] gap-x-3 border-l-2 py-1 pl-2 text-[13px] ${f.missing && f.required ? "border-flag bg-sel" : "border-transparent"}`}
      data-missing={f.missing ? "true" : undefined}
    >
      <span className="label text-muted">{t(`crisis.draft.field.${f.key as "incident"}`)}</span>
      {!f.missing && f.kind === "text" ? (
        <div className="min-w-0">
          <Markdown text={f.value} />
        </div>
      ) : (
        <span className="min-w-0 whitespace-pre-wrap">
          {f.missing ? (
            <span className={f.required ? "font-semibold text-flag" : "text-muted"}>
              {f.required ? t("crisis.draft.missing") : t("crisis.draft.optional")}
            </span>
          ) : (
            fieldValue(f)
          )}
        </span>
      )}
    </div>
  );
  // Senza una notifica dovuta non c'è niente da scrivere: i dati mancanti non sono un allarme.
  if (!n) return null;
  return (
    <section aria-label={t("crisis.draft.title")} className="flex flex-col gap-2">
      <Heading id="bozza">{t("crisis.draft.title")}</Heading>
      <p className="m-0 text-[13px]">
        <span className="font-semibold">
          {n.scheme_name.split(" · ")[0]} · {n.stage_name}
        </span>
        {n.due_at && <span className="text-muted"> · {t("crisis.clock.due", { when: dateTime(n.due_at) })}</span>}
      </p>
      <p className={`m-0 text-[12.5px] ${x.draft.missing > 0 ? "font-semibold text-flag" : "text-ok"}`}>
        {x.draft.missing > 0 ? t("crisis.draft.missingCount", { count: x.draft.missing }) : t("crisis.draft.complete")}
      </p>
      <div className="flex flex-col">{required.map(fieldRow)}</div>
      <details className="text-[13px]">
        <summary className="min-h-[24px] cursor-pointer text-muted">
          {t("crisis.draft.more", { count: others.length })}
        </summary>
        <div className="flex flex-col">{others.map(fieldRow)}</div>
      </details>
      {x.draft.missing > 0 && manage && (
        <Link
          to="/e/$key"
          params={{ key: x.incident.key }}
          search={{ tab: "details" }}
          className="self-start text-[12.5px]"
        >
          {t("crisis.draft.fill")}
        </Link>
      )}
      {manage && !open && (
        <button type="button" className="btn btn-primary min-h-[44px] justify-center" onClick={() => onOpen(true)}>
          {n.status === "draft" ? t("crisis.draft.resume") : t("crisis.draft.prepare")}
        </button>
      )}
      {manage && open && (
        <div className="flex flex-col gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("crisis.draft.text")}</span>
            <textarea
              className="field min-h-40 font-mono text-[12.5px]"
              value={text}
              onChange={(e) => setContent(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn min-h-[44px]" disabled={save.isPending} onClick={() => save.mutate()}>
              {t("crisis.draft.save")}
            </button>
            <button
              type="button"
              className="btn min-h-[44px]"
              onClick={() => setContent(composeDraft(t, x.draft.fields))}
            >
              {t("crisis.draft.regenerate")}
            </button>
            <button type="button" className="btn min-h-[44px]" onClick={() => onOpen(false)}>
              {t("crisis.draft.close")}
            </button>
          </div>
          <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
            <legend className="label mb-1">{t("crisis.draft.submitTitle")}</legend>
            <input
              className="field"
              type="datetime-local"
              aria-label={t("crisis.draft.sentAt")}
              value={at}
              onChange={(e) => setAt(e.target.value)}
            />
            <input
              className="field"
              placeholder={t("crisis.draft.reference")}
              aria-label={t("crisis.draft.reference")}
              value={ref}
              onChange={(e) => setRef(e.target.value)}
            />
            <input
              className="field"
              placeholder={t("crisis.draft.channel")}
              aria-label={t("crisis.draft.channel")}
              value={channel}
              onChange={(e) => setChannel(e.target.value)}
            />
            <button
              type="button"
              className="btn btn-primary min-h-[44px] justify-center"
              disabled={submit.isPending}
              onClick={() => submit.mutate()}
            >
              {t("crisis.draft.submit")}
            </button>
          </fieldset>
          <ErrorNote error={save.error ?? submit.error} />
        </div>
      )}
      {n.status === "submitted" && <p className="m-0 text-[13px] text-ok">{t("crisis.draft.sent")}</p>}
    </section>
  );
}

// ---------------------------------------------------------------------
// Cronologia unica

function Timeline({ items }: { items: TimelineItem[] }) {
  const t = useT();
  return (
    <section aria-label={t("crisis.timeline.title")} className="flex flex-col gap-2">
      <Heading id="cronologia">{t("crisis.timeline.title")}</Heading>
      <ol className="m-0 flex list-none flex-col p-0">
        {items.map((it, i) => (
          <li
            key={`${it.kind}-${it.at}-${i}`}
            className={`grid grid-cols-[96px_minmax(0,1fr)] gap-x-3 border-b border-hair py-1.5 text-[13px] sm:grid-cols-[130px_120px_minmax(0,1fr)] ${it.future ? "border-dashed text-muted" : ""}`}
            data-future={it.future ? "true" : undefined}
          >
            <span className="font-mono text-[12px] text-muted tabular">{dateTime(it.at)}</span>
            <span
              className={`text-[12px] ${it.kind === "deadline" || it.kind === "notification" ? "font-semibold text-flag" : "text-muted"}`}
            >
              {kindLabel(t, it)}
            </span>
            <span className="col-span-2 min-w-0 sm:col-span-1">{lineText(it)}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}

function kindLabel(t: T, it: TimelineItem): string {
  if (it.kind === "release") return t("crisis.timeline.release");
  if (it.kind === "cve") return t("crisis.timeline.cve");
  if (it.kind === "deadline")
    return it.future ? t("crisis.timeline.deadlineFuture") : t("crisis.timeline.deadlinePast");
  return EVENT_KINDS[it.kind] ?? it.kind;
}

function lineText(it: TimelineItem): string {
  if (it.kind === "release") return `${it.title} · ${it.detail}`;
  if (it.kind === "cve") return `${it.title} · ${it.detail}`;
  if (it.kind === "deadline") return `${it.detail.split(" · ")[0]} · ${it.title}`;
  return it.detail;
}
