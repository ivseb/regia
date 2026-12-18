// L'ordine del giorno di una seduta raggruppato per scopo (ondata 3, C7): decisioni, revisioni a posteriori,
// controlli a campione, informazioni, proposte di revoca. Un punto di decisione si decide come sempre; gli
// altri hanno esiti con il loro nome («confermata», «conforme», «modello revocato»).
import { Link } from "@tanstack/react-router";
import { PURPOSES, type Purpose } from "../../cabApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

/** Lo scopo noto di un punto; un punto senza scopo (server vecchio) è una decisione. */
export const purposeOf = (p: string | undefined): Purpose =>
  (PURPOSES as readonly string[]).includes(p ?? "") ? (p as Purpose) : "decisione";

export type Gruppo<T> = { purpose: Purpose; items: T[]; first: number };

/** I punti raggruppati per scopo, nell'ordine fisso degli scopi; `first` è il numero del primo punto del gruppo. */
export function groupByPurpose<T extends { purpose?: string }>(items: T[]): Gruppo<T>[] {
  const out: Gruppo<T>[] = [];
  let n = 1;
  for (const purpose of PURPOSES) {
    const list = items.filter((i) => purposeOf(i.purpose) === purpose);
    if (list.length === 0) continue;
    out.push({ purpose, items: list, first: n });
    n += list.length;
  }
  return out;
}

/** Le intestazioni dei gruppi servono se c'è più di uno scopo, o se l'unico non è la decisione. */
export const showHeads = (g: Gruppo<unknown>[]) => g.length > 1 || (g.length === 1 && g[0].purpose !== "decisione");

export function IntestazioneScopo({ purpose, count }: { purpose: Purpose; count: number }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-0.5 border-b-2 border-rule pb-1 pt-2" data-testid={`scopo-${purpose}`}>
      <h3 className="m-0 flex items-baseline gap-2 text-[15px] font-bold">
        {t(`cab.scopo.${purpose}` as Key)}
        <span className="font-mono text-[12px] font-normal text-muted tabular">{count}</span>
      </h3>
      <span className="text-[12.5px] text-muted">{t(`cab.scopo.${purpose}.aiuto` as Key)}</span>
    </div>
  );
}

/** Il nome dell'esito di un punto con uno scopo particolare; undefined se vale il nome di sempre. */
export function esitoScopo(purpose: string | undefined, outcome: string): Key | undefined {
  const p = purposeOf(purpose);
  if (p === "decisione" || p === "informazione") return undefined;
  return `cab.esito.${p}.${outcome}` as Key;
}

/** Gli esiti che il punto ammette senza passare dal modulo delle condizioni: approvata, respinta e rinviata. */
const SCELTE: Partial<Record<Purpose, { outcome: string; primary?: boolean; danger?: boolean; reason?: boolean }[]>> = {
  revisione_a_posteriori: [
    { outcome: "approved", primary: true },
    { outcome: "rejected", danger: true, reason: true },
    { outcome: "deferred", reason: true },
  ],
  campione: [
    { outcome: "approved", primary: true },
    { outcome: "rejected", danger: true, reason: true },
    { outcome: "deferred", reason: true },
  ],
  ratifica: [
    { outcome: "approved", primary: true },
    { outcome: "rejected", danger: true, reason: true },
    { outcome: "deferred", reason: true },
  ],
  revoca: [
    { outcome: "approved", danger: true },
    { outcome: "rejected", primary: true, reason: true },
    { outcome: "deferred", reason: true },
  ],
};

/** I pulsanti di decisione di un punto che non è una decisione di approvazione. */
export function EsitiScopo({
  purpose,
  quorumReached,
  pending,
  attempt,
  setMode,
}: {
  purpose: Purpose;
  quorumReached: boolean;
  pending: boolean;
  attempt: (decision: string) => void;
  setMode: (mode: string) => void;
}) {
  const t = useT();
  if (purpose === "informazione") {
    return (
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={pending} onClick={() => attempt("informational")}>
          {t("lavoro.governance.acknowledge")}
        </button>
      </div>
    );
  }
  const scelte = SCELTE[purpose] ?? [];
  return (
    <div className="decisioni">
      {scelte.map((s) => (
        <button
          key={s.outcome}
          className={`btn py-1.5 ${s.primary ? "btn-primary" : ""} ${s.danger ? "btn-danger" : ""}`}
          disabled={pending || !quorumReached}
          onClick={() => (s.reason ? setMode(s.outcome) : attempt(s.outcome))}
        >
          {t(`cab.azione.${purpose}.${s.outcome}` as Key)}
        </button>
      ))}
      {!quorumReached && <span className="self-center text-[12px] text-danger">{t("lavoro.governance.noQuorum")}</span>}
    </div>
  );
}

/** Che cosa è il punto e, per un change, il suo fascicolo (la certificazione del change). */
export function TipoPunto({ type, typeName, itemKey }: { type?: string; typeName?: string; itemKey: string }) {
  const t = useT();
  if (!type || type === "business_request") return null;
  return (
    <span className="flex flex-wrap items-center gap-x-2">
      <span className="border border-rule px-1 text-[10.5px] font-semibold text-muted">{typeName ?? type}</span>
      {type === "change" && (
        <Link to="/change/$numero/certificazione" params={{ numero: itemKey }} className="text-[12px]">
          {t("cab.fascicolo")}
        </Link>
      )}
    </span>
  );
}
