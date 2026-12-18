// Condizioni dell'approvazione non ancora soddisfatte (rifiniture dopo la quarta ondata; G12 della terza):
// nella Sintesi della richiesta e nella Panoramica del progetto (le condizioni delle sue richieste).
// «Avvia l'esecuzione» con condizioni aperte chiede conferma e motivazione (projects/condizioni_avvio.go);
// qui si vede prima che cosa manca e a chi tocca, con la richiesta da aprire.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { call } from "../../api";
import { useT } from "../../i18n/react";
import { date } from "../../ui";

export type OpenCondition = {
  id: string;
  text: string;
  owner: string | null;
  due: string | null;
  late: boolean;
  request: { id: string; key: string; title: string };
};

export const openConditionsKey = (ref: string) => ["element", ref, "open-conditions"] as const;

/** Riquadro delle condizioni aperte; niente se non ce ne sono. withRequest: mostra la richiesta (progetto). */
export function CondizioniAperte({ refKey, withRequest = false }: { refKey: string; withRequest?: boolean }) {
  const t = useT();
  const q = useQuery({
    queryKey: openConditionsKey(refKey),
    queryFn: () => call<{ items: OpenCondition[] }>("GET", `/elements/${encodeURIComponent(refKey)}/open-conditions`),
  });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section
      aria-label={t("rifiniture.condizioni.title")}
      className="flex max-w-3xl flex-col gap-1.5 border-l-[3px] border-flag bg-sel/40 px-3 py-2"
      data-testid="condizioni-aperte"
    >
      <span className="font-semibold">{t("rifiniture.condizioni.title")}</span>
      <span className="text-[12.5px] text-muted">{t("rifiniture.condizioni.help", { count: items.length })}</span>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
        {items.map((c) => (
          <li key={c.id} className="flex flex-wrap items-baseline gap-x-2">
            <span className="min-w-0 break-words">«{c.text}»</span>
            <span className="text-[12.5px] text-muted">
              {c.owner ? t("rifiniture.condizioni.owner", { owner: c.owner }) : t("rifiniture.condizioni.noOwner")}
            </span>
            {c.due && (
              <span className={`text-[12.5px] ${c.late ? "font-semibold text-danger" : "text-muted"}`}>
                {c.late
                  ? t("rifiniture.condizioni.late", { due: date(c.due) })
                  : t("rifiniture.condizioni.due", { due: date(c.due) })}
              </span>
            )}
            {withRequest && (
              <Link
                to="/e/$key"
                params={{ key: c.request.key }}
                search={{ scheda: "approvazioni" }}
                className="font-mono text-[12px]"
              >
                {c.request.key}
              </Link>
            )}
          </li>
        ))}
      </ul>
      {!withRequest && (
        <Link
          to="/e/$key"
          params={{ key: refKey }}
          search={{ scheda: "approvazioni" }}
          className="self-start text-[12.5px] text-accent underline"
        >
          {t("rifiniture.condizioni.open")}
        </Link>
      )}
    </section>
  );
}
