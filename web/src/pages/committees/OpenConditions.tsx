// Condizioni dell'approvazione non ancora soddisfatte:
// nella Sintesi della richiesta e nella Panoramica del progetto (le condizioni delle sue richieste).
// «Avvia l'esecuzione» con condizioni aperte chiede conferma e motivazione (projects/start_conditions.go);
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
export function OpenConditions({ refKey, withRequest = false }: { refKey: string; withRequest?: boolean }) {
  const t = useT();
  const q = useQuery({
    queryKey: openConditionsKey(refKey),
    queryFn: () => call<{ items: OpenCondition[] }>("GET", `/elements/${encodeURIComponent(refKey)}/open-conditions`),
  });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section
      aria-label={t("committees.openConditions.title")}
      className="flex max-w-3xl flex-col gap-1.5 border-l-[3px] border-flag bg-sel/40 px-3 py-2"
      data-testid="condizioni-aperte"
    >
      <span className="font-semibold">{t("committees.openConditions.title")}</span>
      <span className="text-[12.5px] text-muted">{t("committees.openConditions.help", { count: items.length })}</span>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
        {items.map((c) => (
          <li key={c.id} className="flex flex-wrap items-baseline gap-x-2">
            <span className="min-w-0 break-words">«{c.text}»</span>
            <span className="text-[12.5px] text-muted">
              {c.owner
                ? t("committees.openConditions.owner", { owner: c.owner })
                : t("committees.openConditions.noOwner")}
            </span>
            {c.due && (
              <span className={`text-[12.5px] ${c.late ? "font-semibold text-danger" : "text-muted"}`}>
                {c.late
                  ? t("committees.openConditions.late", { due: date(c.due) })
                  : t("committees.openConditions.due", { due: date(c.due) })}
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
          {t("committees.openConditions.open")}
        </Link>
      )}
    </section>
  );
}
