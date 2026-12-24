// I motivi del gate, uno per riga, con il passo che li sistema: usati da pannello, decisioni, rilasci e regole.
import { Link, useRouter } from "@tanstack/react-router";
import { type DecisionView, type GateReason, type GateResult } from "../../api/gateApi";
import { ChangeRequestLink } from "../change/ChangeRequestLink";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { environmentName } from "../../components/environments";

const RESULT_TEXT: Record<GateResult, string> = {
  get pass() {
    return tr("governance.gatepanel.green_light");
  },
  get warn() {
    return tr("governance.gatepanel.with_alerts");
  },
  get fail() {
    return tr("governance.gatepanel.bloccato");
  },
};

export const RESULT_MARK: Record<GateResult, string> = { pass: "✓", warn: "!", fail: "✕" };

const RESULT_TONE: Record<GateResult, string> = {
  pass: "border-ok text-ok",
  warn: "border-flag text-flag",
  fail: "border-danger text-danger",
};

export const TEXT_TONE: Record<GateResult, string> = { pass: "text-ok", warn: "text-flag", fail: "text-danger" };

export function ResultBadge({ result, overridden }: { result: GateResult; overridden?: boolean }) {
  return (
    <span
      className={`inline-flex items-center gap-1 self-start border px-1.5 text-[11.5px] font-semibold whitespace-nowrap ${RESULT_TONE[result]}`}
    >
      <span aria-hidden="true">{RESULT_MARK[result]}</span>
      {overridden ? tr("governance.gatepanel.passed_with_override") : RESULT_TEXT[result]}
    </span>
  );
}

function itLink(url: string | undefined): string | undefined {
  // I link del gate sono assoluti se il tenant ha un indirizzo pubblico: dentro l'app si usa il percorso.
  if (!url) return undefined;
  try {
    const u = new URL(url, window.location.origin);
    return u.pathname + u.search;
  } catch {
    return url;
  }
}

/**
 * Dove si chiede la deroga per un motivo di blocco: i requisiti si derogano nella scheda
 * «Requisiti» della richiesta, le vulnerabilità con un'eccezione nella loro pagina. Gli altri
 * motivi (finestra, change, controlli) non hanno una deroga: restano l'override.
 */
function waiverTarget(
  kind: string,
  requestKey?: string,
  message = "",
  service = "",
): { to: string; search?: Record<string, string>; label: string } | null {
  // accanto a «Chiedi override» (passa una volta, per questo rilascio) il nome dice su cosa vale la deroga.
  // I requisiti di un progetto non stanno sulla richiesta da cui nasce: si va al primo requisito che manca, lì si chiede la deroga.
  const req = /\bREQ-\d+\b/.exec(message)?.[0];
  if (kind === "requirements" && req && !(requestKey && message.includes(`${requestKey}, impatto`)))
    return {
      to: `/e/${req}`,
      search: { tab: "details" },
      label: tr("governance.gatepanel.request_waiver_requirement"),
    };
  if (kind === "requirements" && requestKey)
    return {
      to: `/e/${requestKey}`,
      search: { tab: "requirements" },
      label: tr("governance.gatepanel.request_waiver_requirement"),
    };
  if (kind === "vulnerabilities")
    return {
      to: "/devsecops/vulnerabilities",
      search: service ? { view: "list", q: service } : { view: "list" },
      label: tr("governance.gatepanel.request_waiver_vulnerability"),
    };
  return null;
}

/**
 * L'azione che sistema il motivo «Change autorizzato» (tema «Rilasci»): con il
 * change ma senza richiesta, «Collega a una richiesta» qui; senza change, «Pianifica il rilascio»
 * con il change (il gate lo userà alla prossima domanda); e il rilascio, se la pipeline l'ha già.
 */
function ChangeFix({ d }: { d: DecisionView }) {
  const t = useT();
  return (
    <span className="mt-1 flex flex-col gap-1" data-testid="sistema-change">
      {d.change && !d.request && d.can_link_change && (
        <ChangeRequestLink
          number={d.change}
          request={null}
          canLink
          emptyText={t("releases.manage.gate.change_without_request", { numero: d.change })}
          className="text-[12.5px]"
        />
      )}
      {!d.change && d.can_plan && d.version && (
        <Link
          to="/releases"
          search={{
            plan: true,
            application: d.application.id,
            version: d.version,
            environment: environmentName(d.environment),
          }}
          className="btn min-h-[44px] self-start justify-center py-1 text-[12.5px] no-underline md:min-h-0"
        >
          {t("releases.manage.gate.plan")}
        </Link>
      )}
      {d.release_id && (
        <Link to="/releases/$id" params={{ id: d.release_id }} className="self-start text-[12.5px]">
          {t("releases.manage.gate.open_release")}
        </Link>
      )}
    </span>
  );
}

export function ReasonList({
  reasons,
  onOverride,
  requestKey,
  decision,
}: {
  reasons: GateReason[];
  onOverride?: (r: GateReason) => void;
  requestKey?: string;
  decision?: DecisionView;
}) {
  const router = useRouter();
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
      {reasons.map((r, i) => {
        const to = itLink(r.url);
        const open = r.status !== "pass" && !r.overridden;
        const waiver = open
          ? waiverTarget(r.kind, requestKey, `${r.message} ${r.detail ?? ""}`, decision?.service)
          : null;
        return (
          <li key={r.rule + i} className="flex items-baseline gap-2 text-[13px]">
            <span aria-hidden="true" className={`w-3 shrink-0 text-center font-semibold ${TEXT_TONE[r.status]}`}>
              {RESULT_MARK[r.status]}
            </span>
            <span className="min-w-0">
              <span className="font-semibold">{r.label}</span>
              <span className="text-muted">
                {" "}
                ·{" "}
                {r.status === "pass"
                  ? tr("governance.pipelineadherence.ok")
                  : r.status === "warn"
                    ? tr("governance.gatepanel.avviso")
                    : tr("governance.gatepanel.not_met")}
                {r.overridden ? tr("governance.gatepanel.exceeded_by_override") : ""}
              </span>
              <br />
              <span className={r.status === "pass" ? "text-muted" : ""}>{r.message}</span>
              {to && r.status !== "pass" && (
                <>
                  {" "}
                  <a
                    href={to}
                    className="whitespace-nowrap"
                    onClick={(e) => {
                      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
                      e.preventDefault();
                      router.history.push(to);
                    }}
                  >
                    {tr("governance.gatepanel.open")}
                  </a>
                </>
              )}
              {r.detail && r.status !== "pass" && (
                <details className="mt-0.5 text-[12.5px] text-muted" data-testid="motivo-dettaglio">
                  <summary className="cursor-pointer">{tr("gate.reason.detail")}</summary>
                  <span className="[overflow-wrap:anywhere]">{r.detail}</span>
                </details>
              )}
              {open && (onOverride || waiver) && (
                <span className="mt-1 flex flex-wrap gap-2">
                  {onOverride && (
                    <button
                      type="button"
                      className="btn min-h-[44px] justify-center py-1 text-[12.5px] md:min-h-0"
                      onClick={() => onOverride(r)}
                    >
                      {tr("governance.gatepanel.request_override")}
                    </button>
                  )}
                  {waiver && (
                    <Link
                      to={waiver.to}
                      search={waiver.search as never}
                      className="btn min-h-[44px] justify-center py-1 text-[12.5px] no-underline md:min-h-0"
                    >
                      {waiver.label}
                    </Link>
                  )}
                </span>
              )}
              {open && decision && r.kind === "change_approved" && <ChangeFix d={decision} />}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

// ---------------------------------------------------------------------
// Scheda dell'applicazione e della richiesta
