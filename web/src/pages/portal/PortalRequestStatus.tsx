import { Link } from "@tanstack/react-router";
import { Markdown } from "../../components/markdown";
import { type PortalRequest } from "../../api/reportApi";
import { date } from "../../components/ui";
import { usePortalPhase } from "./PortalForm";
import { CampaignDecision } from "../../components/CampaignDecision";
import { useT } from "../../i18n/react";
import { currentPhase } from "../projects/currentStage";
import { daysSince } from "../../lib/dates";
import type { PortalProject } from "./portalProject";

/** «da 12 giorni» accanto al passo corrente. */
function timeInStep(t: ReturnType<typeof useT>, iso: string): string {
  const days = daysSince(iso);
  return days === 0 ? t("portal.chiarimento.path.today") : t("portal.chiarimento.path.since", { count: days });
}

type StatusProps = {
  r: PortalRequest;
  active: PortalProject["progress"] | null;
  ended: boolean;
  showNextAsk: boolean;
};

export function PortalRequestStatus({ r, active, ended, showNextAsk }: StatusProps) {
  const t = useT();
  const phaseName = usePortalPhase();
  const phase = active && currentPhase(active.phases);
  return (
    <>
      {/* Una frase sola: com'è finita, dove si è fermata, quando e perché (niente riquadro in alto e testo doppio sotto). */}
      {ended && r.outcome ? (
        <div className="flex flex-col gap-1" data-testid="portale-esito">
          <p className="m-0 text-[18px] leading-snug font-semibold">
            {r.outcome.from
              ? t("portal.esito.in", {
                  phase: phaseName(r.phase),
                  from: phaseName(r.outcome.from),
                  when: date(r.outcome.at),
                })
              : t("portal.esito.noFrom", { phase: phaseName(r.phase), when: date(r.outcome.at) })}
          </p>
          {r.outcome.comment && (
            <div className="max-w-2xl border-l-2 border-hair pl-3 text-[15px]">
              <span className="label text-muted">{t("portal.esito.reason")}</span>
              <Markdown text={r.outcome.comment} />
            </div>
          )}
          {r.continues_in && (
            <Link
              to="/portal/requests/$key"
              params={{ key: r.continues_in.key }}
              className="self-start text-accent underline"
              title={t("portal.esito.continuesTitle", { key: r.continues_in.key, title: r.continues_in.title })}
              data-testid="portale-continua-in"
            >
              {t("portal.esito.continues", { key: r.continues_in.key })}
            </Link>
          )}
        </div>
      ) : (
        <p className="m-0 text-[18px] leading-snug">
          <span className="font-semibold">{phaseName(r.phase)}.</span>{" "}
          {active
            ? phase
              ? t("portal.azione.fase", { key: active.key, fase: phase.name })
              : t("portal.azione.stato", { key: active.key, state: phaseName(active.state) })
            : r.text}
        </p>
      )}
      {r.campaign && !ended && <CampaignDecision r={r.campaign} />}
      {r.delivered && (
        <dl
          className="m-0 flex max-w-2xl flex-col text-[14px]"
          aria-label={t("portal.delivered.title")}
          data-testid="portale-consegnato"
        >
          <dt className="label mb-1 text-muted">{t("portal.delivered.title")}</dt>
          {r.delivered.project && (
            <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
              <dd className="m-0 text-muted">{t("portal.delivered.project")}</dd>
              <dd className="m-0 break-words">
                <span className="font-mono text-[12.5px] text-accent">{r.delivered.project.key}</span>{" "}
                {r.delivered.project.title}
              </dd>
            </div>
          )}
          {r.delivered.release && (
            <div className="grid grid-cols-[90px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
              <dd className="m-0 text-muted">{t("portal.delivered.release")}</dd>
              <dd className="m-0 break-words">
                {r.delivered.released_at
                  ? t("portal.delivered.releaseDate", {
                      version: r.delivered.release,
                      when: date(r.delivered.released_at),
                    })
                  : t("portal.delivered.releaseNoDate", { version: r.delivered.release })}
              </dd>
            </div>
          )}
        </dl>
      )}
      <ol className="m-0 flex list-none flex-col gap-0 p-0">
        {r.path.map((s, i) => (
          <li key={s.name} className="grid grid-cols-[22px_minmax(0,1fr)] items-center gap-2 py-1">
            <span
              aria-hidden="true"
              className={`flex size-[18px] items-center justify-center border font-mono text-[10px] tabular ${
                s.state === "done"
                  ? "border-fg bg-fg text-bg"
                  : s.state === "current"
                    ? "border-accent bg-accent text-accent-fg"
                    : s.state === "stopped"
                      ? "border-flag bg-flag text-bg"
                      : "border-hair text-muted"
              }`}
            >
              {i + 1}
            </span>
            <span
              className={
                s.state === "current" || s.state === "stopped"
                  ? "font-semibold"
                  : s.state === "done"
                    ? ""
                    : "text-muted"
              }
            >
              {phaseName(s.name)}
              <span className="sr-only">
                {s.state === "done"
                  ? ` ${t("work.portal.done")}`
                  : s.state === "current"
                    ? ` ${t("work.portal.now")}`
                    : s.state === "stopped"
                      ? ` ${t("portal.esito.stoppedHere")}`
                      : ""}
              </span>
              {s.state === "stopped" && (
                <span className="ml-2 text-[12px] font-normal text-flag" aria-hidden="true">
                  {t("portal.esito.stoppedHere")}
                </span>
              )}
              {s.at &&
                (s.state === "done" || s.state === "stopped" || (s.state === "current" && r.category === "done")) && (
                  <span className="ml-2 font-mono text-[12px] font-normal text-muted tabular">{date(s.at)}</span>
                )}
              {s.at && s.state === "current" && r.category !== "done" && (
                <span className="ml-2 text-[12px] font-normal text-muted">{timeInStep(t, s.at)}</span>
              )}
            </span>
          </li>
        ))}
      </ol>
      {!active && r.next_step && (
        <p className="m-0 border-l-2 border-accent pl-3">
          <span className="label text-muted">{t("work.portal.nextStep")}</span>
          <br />
          {r.next_step}
          {showNextAsk && r.next_ask && (
            <>
              <br />
              <span className="label text-muted">{t("portal.chiarimento.nextAsk")}</span>
              <br />
              {r.next_ask}
            </>
          )}
        </p>
      )}
    </>
  );
}
