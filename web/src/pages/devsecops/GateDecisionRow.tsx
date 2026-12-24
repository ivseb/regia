// Una decisione del gate e la storia dello stesso rilascio: scheda dell'applicazione, richiesta ed elenco delle decisioni.
import { useHistoryPage } from "../../components/HistoryPages";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { gateApi, type DecisionView, type GateReason } from "../../api/gateApi";
import { ErrorNote, ago } from "../../components/ui";
import { ProblemActions } from "../../components/ProblemActions";
import { tr } from "../../i18n/core";
import { fmtDateTime } from "../../i18n/format";
import { environmentName } from "../../components/environments";
import { ResultBadge, ReasonList } from "./GateReasons";
import { OVERRIDE_TEXT, OverrideForm } from "./GateOverride";

/**
 * Un solo stato per rilascio: le decisioni sullo stesso rilascio (applicazione, ambiente,
 * versione) si raggruppano e vale l'ultima; le precedenti sono la cronologia, a parte.
 * Le decisioni senza versione non si raggruppano.
 */
export function groupReleases(items: DecisionView[]): { latest: DecisionView; older: DecisionView[] }[] {
  const sorted = [...items].sort((a, b) => b.at.localeCompare(a.at));
  const groups: { latest: DecisionView; older: DecisionView[] }[] = [];
  const byRelease = new Map<string, { latest: DecisionView; older: DecisionView[] }>();
  for (const d of sorted) {
    const k =
      !d.history && d.version
        ? JSON.stringify([d.application.key, d.service, d.environment, d.version, d.change, d.request?.key])
        : "";
    const g = k ? byRelease.get(k) : undefined;
    if (g) {
      g.older.push(d);
      continue;
    }
    const ng = { latest: d, older: [] as DecisionView[] };
    groups.push(ng);
    if (k) byRelease.set(k, ng);
  }
  // Di una versione già installata vale l'ultima risposta data prima di installarla: quelle chieste dopo restano nella storia.
  return groups.map((g) => {
    const all = [g.latest, ...g.older];
    const i = all.findIndex((d) => !d.after_install);
    return i > 0 ? { latest: all[i], older: all.filter((_, j) => j !== i) } : g;
  });
}

export function ReleaseHistory({
  latest,
  older,
  refKey,
  showApp,
}: {
  latest: DecisionView;
  older: DecisionView[];
  refKey?: string;
  showApp: boolean;
}) {
  const [open, setOpen] = useState(false);
  const history = useHistoryPage(latest.id);
  const count = latest.history?.older ?? older.length;
  const prior = useQuery({
    queryKey: ["gate-decisions", "history", latest.id, history.params],
    queryFn: () => gateApi.decisions({ leader: latest.id, ...history.params }),
    enabled: open && !!latest.history && count > 0,
  });
  if (!count) return null;
  return (
    <details className="mt-2 text-[12.5px]" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer text-muted">
        {tr("governance.gatepanel.history_of_this_release", { length: count })}{" "}
        {count === 1 ? tr("governance.gatepanel.previous_decision") : tr("governance.gatepanel.previous_decisions")})
      </summary>
      {open && (
        <>
          <ErrorNote error={prior.error} />
          {history.controls(prior.data?.page?.total, prior.isFetching)}
          <ul className="m-0 mt-1 flex list-none flex-col border-l-2 border-hair p-0 pl-3">
            {(prior.data?.items ?? older).map((o) => (
              <li key={o.id} className="py-2">
                <DecisionRow d={o} refKey={refKey} showApp={showApp} superseded />
              </li>
            ))}
          </ul>
        </>
      )}
    </details>
  );
}

/** Le altre regole non soddisfatte, per nome: chi dice no separato da chi avvisa soltanto. */
function OtherReasons({ reasons }: { reasons: GateReason[] }) {
  const names = (status: GateReason["status"]) =>
    [...new Set(reasons.filter((r) => r.status === status).map((r) => r.label))].join(", ");
  const no = names("fail");
  const warns = names("warn");
  if (!no && !warns) return null;
  return (
    <p className="m-0 pl-5 text-[12.5px] text-muted" data-testid="altri-motivi">
      {[no && tr("gate.reason.others", { names: no }), warns && tr("gate.reason.warns", { names: warns })]
        .filter(Boolean)
        .join(" ")}
    </p>
  );
}

export function DecisionRow({
  d,
  refKey,
  showApp = true,
  superseded = false,
}: {
  d: DecisionView;
  refKey?: string;
  showApp?: boolean;
  superseded?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const [seed, setSeed] = useState("");
  // Prima chi dice no, poi chi avvisa soltanto.
  const firstBad = d.reasons.find((r) => r.status === "fail") ?? d.reasons.find((r) => r.status !== "pass");
  // L'override parte dal motivo del blocco: il modulo lo cita sopra la motivazione, che resta da scrivere.
  const onOverride = d.can_override
    ? (r: GateReason) => {
        setSeed(tr("governance.gatepanel.released_anyway_despite", { label: r.label, message: r.message }));
        setAsking(true);
      }
    : undefined;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <ResultBadge result={d.result} overridden={d.overridden} />
        <span className="min-w-0 [overflow-wrap:anywhere]">
          {/* Nome e codice insieme: «Portale clienti · APP-MOB», non solo il codice. */}
          {showApp && (
            <>
              <Link
                to="/e/$key"
                params={{ key: d.application.key }}
                search={{ tab: "gate" }}
                className="font-semibold no-underline"
              >
                {d.application.title}
                <span className="font-mono text-[12px] font-normal text-muted">
                  {" "}
                  · {d.application.code || d.application.key}
                </span>
              </Link>
              {" · "}
            </>
          )}
          {[d.service, d.version].filter(Boolean).join(" ")}{" "}
          <span className="font-semibold">{tr("releases.gate.in", { env: environmentName(d.environment) })}</span>
        </span>
        {superseded && (
          <span className="text-[12px] text-muted" title={tr("governance.gatepanel.for_the_same_release_c")}>
            {tr("governance.gatepanel.superata")}
          </span>
        )}
        <button
          className="ml-auto text-[12px] text-accent underline"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? tr("governance.gatepanel.hide") : tr("governance.gatepanel.reasons")}
        </button>
      </div>
      {!open && firstBad && (
        <>
          <ReasonList reasons={[firstBad]} onOverride={onOverride} requestKey={d.request?.key} decision={d} />
          <OtherReasons reasons={d.reasons.filter((r) => r !== firstBad)} />
        </>
      )}
      {open && <ReasonList reasons={d.reasons} onOverride={onOverride} requestKey={d.request?.key} decision={d} />}
      {d.override && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.gatepanel.override", {
            p: OVERRIDE_TEXT[d.override.status],
            reason: d.override.reason,
            requested_by: d.override.requested_by,
          })}
        </p>
      )}
      {!d.can_override && d.override_by && firstBad && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="override-chi">
          {d.override_by.length > 0
            ? tr("governance.gatepanel.override_ask", { names: d.override_by.join(", ") })
            : tr("governance.gatepanel.override_ask_whoever_can")}
        </p>
      )}
      {asking && (
        <OverrideForm
          decision={d.id}
          refKey={refKey}
          cited={seed}
          maxHours={d.override_max_hours}
          approvers={d.override_approvers}
          onDone={() => setAsking(false)}
        />
      )}
      <p className="m-0 text-[12px] text-muted" title={fmtDateTime(d.at)}>
        {tr("gate.reason.asked", { who: d.actor, when: ago(d.at) })}
        {d.change && ` · ${d.change}`}
        {d.request && (
          <>
            {" · "}
            <Link to="/e/$key" params={{ key: d.request.key }}>
              {d.request.title} · {d.request.key}
            </Link>
          </>
        )}
        {open && d.artifact_digest && (
          <span className="block font-mono [overflow-wrap:anywhere]">{d.artifact_digest}</span>
        )}
      </p>
      {open && d.result !== "pass" && <ProblemActions kind="gate_decision" refKey={d.id} compact />}
    </div>
  );
}
