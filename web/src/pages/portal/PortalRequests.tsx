import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { type MyRequest } from "../../api/reportApi";
import { SectionTitle, ago } from "../../components/ui";
import { usePortalPhase } from "./PortalForm";
import { useT } from "../../i18n/react";

/** Avanzamento a segmenti, come lo stage-gate: la fase in parole, senza numeri. */
function Steps({ step, steps, phase }: { step: number; steps: number; phase: string }) {
  return (
    <span className="flex flex-col gap-1" aria-label={phase}>
      <span className="flex gap-0.5" aria-hidden="true">
        {Array.from({ length: steps }, (_, i) => (
          <span
            key={i}
            className={`h-[5px] w-3 ${step === 0 ? "bg-hair" : i < step - 1 ? "bg-fg" : i === step - 1 ? "bg-accent" : "bg-hair"}`}
          />
        ))}
      </span>
      <span className="text-[12px]">
        <span className={step === 0 ? "font-semibold text-flag" : "font-semibold"}>{phase}</span>
      </span>
    </span>
  );
}

/** Conclusa, respinta o ritirata: non aspetta più nessuno, sta dietro «Mostra le chiuse». */
const isClosedRequest = (r: MyRequest) => r.category === "done" || r.category === "cancelled";

/** Le richieste aperte in vista nella casa del portale; le altre dietro «Mostra tutte (N)». */
const REQUESTS_IN_VIEW = 5;

export function MyRequests({ items }: { items: MyRequest[] }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const [showClosed, setShowClosed] = useState(false);
  const [showAll, setShowAll] = useState(false);
  // Quelle che aspettano il richiedente stanno già in «Tornata da te»; qui le aperte, le più recenti prima.
  const open = items.filter((r) => !isClosedRequest(r)).sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  const visible = showAll ? open : open.slice(0, REQUESTS_IN_VIEW);
  const closed = items.filter(isClosedRequest);
  const row = (r: MyRequest) => (
    <li key={r.id}>
      <Link
        to="/portal/requests/$key"
        params={{ key: r.key }}
        className="grid grid-cols-1 gap-1 border-b border-hair py-1.5 text-fg no-underline hover:bg-sel/60 sm:grid-cols-[minmax(0,1fr)_200px] sm:gap-4"
      >
        <span className="flex min-w-0 flex-col">
          <span className="flex items-baseline gap-2">
            <span className="shrink-0 font-mono text-[12px] text-accent">{r.key}</span>
            <span className="min-w-0 text-[15px] font-semibold break-words">{r.title}</span>
          </span>
          {/* Una riga sola in piccolo: ruolo, aggiornamento, commenti e l'inizio della descrizione (il testo intero è nella pagina della richiesta). */}
          <span className="flex min-w-0 items-baseline gap-1.5 text-[12px] text-muted" title={r.text}>
            <span className="shrink-0">
              {r.role && <span className="font-semibold text-fg">{t("portal.home.myRole", { role: r.role })} · </span>}
              {t("work.portal.updated", { when: ago(r.updated_at) })}
              {r.comments > 0 && ` · ${t("work.portal.comments", { count: r.comments })}`}
            </span>
            {r.text && <span className="min-w-0 truncate">· {r.text}</span>}
          </span>
        </span>
        <Steps step={r.step} steps={r.steps} phase={phaseName(r.phase)} />
      </Link>
    </li>
  );
  return (
    <section
      id="richieste-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-2"
      aria-label={t("work.portal.myRequests")}
    >
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>}>
        {t("work.portal.myRequests")}
      </SectionTitle>
      {items.length === 0 ? (
        <p className="m-0 text-muted">{t("work.portal.noneSent")}</p>
      ) : (
        <>
          {open.length > 0 ? (
            <ul className="m-0 flex list-none flex-col p-0">{visible.map(row)}</ul>
          ) : (
            <p className="m-0 text-muted">{t("portal.home.noneOpen")}</p>
          )}
          {open.length > REQUESTS_IN_VIEW && (
            <button
              type="button"
              className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
              aria-expanded={showAll}
              onClick={() => setShowAll(!showAll)}
            >
              {showAll ? t("portal.home.showFewer") : t("portal.home.showAll", { count: open.length })}
            </button>
          )}
          {closed.length > 0 && (
            <>
              <button
                type="button"
                className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
                aria-expanded={showClosed}
                onClick={() => setShowClosed(!showClosed)}
              >
                {showClosed ? t("portal.home.hideClosed") : t("portal.home.showClosed", { count: closed.length })}
              </button>
              {showClosed && (
                <ul className="m-0 flex list-none flex-col p-0" data-testid="portale-chiuse">
                  {closed.map(row)}
                </ul>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
