// Pezzi comuni alle sintesi: riquadri, numeri, elenco di cosa manca con il pulsante che porta dove si rimedia.
// Li usano la richiesta (Summary.tsx) e la pagina dell'applicazione (ea/application).
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { SummaryAction, SumRisk } from "../../api/summaryApi";
import { SectionTitle, euro } from "../../components/ui";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { RemedyButton, announceRemedy, remedyLabel, remedyTab } from "../../components/Remedy";
import { sentence } from "../../lib/block";

/** Il TabKey di ElementPage che questa sintesi sa aprire (dichiarato qui per non importare la pagina). */
export type SummaryTab = "details" | "analysis" | "assessments" | "requirements" | "approvals" | "production" | "gate";

export const link = "inline-flex min-h-[44px] items-center text-accent underline md:min-h-0";
export const keyCls = "font-mono text-[11.5px] font-medium text-accent";

// ---------------------------------------------------------------------
// Pezzi comuni

export function Block({
  title,
  aside,
  attention,
  children,
}: {
  title: string;
  aside?: ReactNode;
  attention?: boolean;
  children: ReactNode;
}) {
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle aside={aside}>
        {attention && <span aria-hidden="true" className="mr-1.5 inline-block size-1.5 bg-flag align-middle" />}
        {title}
      </SectionTitle>
      {children}
    </section>
  );
}

export function Stat({
  label,
  value,
  tone,
  children,
}: {
  label: string;
  value: ReactNode;
  tone?: "ok" | "flag" | "danger";
  children?: ReactNode;
}) {
  const cls = tone === "ok" ? "text-ok" : tone === "flag" ? "text-flag" : tone === "danger" ? "text-danger" : "";
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="label">{label}</dt>
      <dd className={`m-0 text-[18px] leading-tight font-bold tabular ${cls}`}>{value}</dd>
      {children && <dd className="m-0 flex flex-col text-[12.5px] text-muted">{children}</dd>}
    </div>
  );
}

export function actionText(a: SummaryAction): string {
  // Un blocco che nomina già la fase d'arrivo arriva senza il nome del passaggio: si legge da solo.
  if (a.kind === "blocked" && !a.step) return sentence(a.detail ?? "");
  return (
    lookup(`summary.action.${a.kind}`, {
      count: a.count ?? 0,
      detail: a.detail ?? "",
      who: a.who ?? "",
      step: a.step ?? a.who ?? "",
      amount: euro(a.count ?? 0),
    }) ?? a.kind
  );
}

/** Il pulsante di un blocco: porta dove si rimedia, nella scheda giusta o fuori (budget, ruoli). */
export function RemedyOpen({
  a,
  elementKey,
  onTab,
}: {
  a: SummaryAction;
  elementKey: string;
  onTab: (t: SummaryTab) => void;
}) {
  const t = useT();
  const r = a.remedy;
  if (!r) return <ToTab tab={a.tab} onTab={onTab} />;
  const tab = remedyTab(r);
  if (!tab) return <RemedyButton remedy={r} elementKey={elementKey} className="btn" />;
  return (
    <button
      type="button"
      className="btn"
      onClick={() => {
        onTab(tab as SummaryTab);
        announceRemedy(r);
      }}
    >
      {remedyLabel(r, t)}
    </button>
  );
}

/** Elenco di cosa manca: ogni riga dice che cosa, a chi tocca e porta dove si risolve. */
export function Actions({
  items,
  open,
  empty,
  label,
}: {
  items: SummaryAction[];
  open: (a: SummaryAction) => ReactNode;
  empty: string;
  label: string;
}) {
  const t = useT();
  if (items.length === 0)
    return empty === "" ? null : (
      <p className="m-0 flex items-center gap-2" role="status">
        <span aria-hidden="true" className="text-ok">
          ✓
        </span>
        {empty}
      </p>
    );
  return (
    <ul aria-label={label} className="m-0 flex list-none flex-col p-0">
      {items.map((a, i) => (
        <li
          key={`${a.kind}-${i}`}
          className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 border-b border-hair py-1.5"
        >
          <span aria-hidden="true" className={`size-2 ${a.mine ? "bg-accent" : "border border-flag"}`} />
          <span className="flex min-w-0 flex-col">
            <span className="break-words">{actionText(a)}</span>
            {(a.who && a.kind !== "blocked") || a.mine ? (
              <span className="text-[12.5px] text-muted">
                {a.mine ? t("summary.mine") : t("summary.who", { who: a.who ?? "" })}
              </span>
            ) : null}
          </span>
          {open(a)}
        </li>
      ))}
    </ul>
  );
}

export function ToTab({ tab, onTab, primary }: { tab?: string; onTab: (t: SummaryTab) => void; primary?: boolean }) {
  const t = useT();
  if (!tab) return <span />;
  return (
    <button type="button" className={`btn ${primary ? "btn-primary" : ""}`} onClick={() => onTab(tab as SummaryTab)}>
      {t("summary.open")}
    </button>
  );
}

/** La chiave di un collegato in breve: un collegamento, o solo il testo se chi guarda non può aprirlo. */
export function BriefKey({ k, noAccess }: { k: string; noAccess?: boolean }) {
  const t = useT();
  if (noAccess)
    return (
      <span className={`${keyCls} text-muted`} aria-label={t("reads.link.noAccessAria", { key: k })}>
        {k}
      </span>
    );
  return (
    <Link to="/e/$key" params={{ key: k }} className={`${keyCls} no-underline`}>
      {k}
    </Link>
  );
}

export function RiskList({ items, empty }: { items: SumRisk[]; empty: string }) {
  const t = useT();
  if (items.length === 0) return <p className="m-0 text-muted">{empty}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((r) => (
        <li key={r.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
          <BriefKey k={r.key} noAccess={r.no_access} />
          <span className="min-w-0 flex-[1_1_10rem] break-words">{r.title}</span>
          <span className="text-[12.5px] text-muted">
            {r.phase}
            {r.band && (
              <>
                {" "}
                · <span className={r.over_appetite ? "font-semibold text-danger" : ""}>{r.band}</span>
              </>
            )}
            {r.over_appetite && <> · {t("summary.req.riskOver")}</>}
            {r.via && <> · {t("summary.req.riskVia", { key: r.via })}</>}
            {r.no_access && <> · {t("reads.link.noAccess")}</>}
          </span>
        </li>
      ))}
    </ul>
  );
}
