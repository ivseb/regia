// Mattoni comuni delle quattro viste: la priorità in parole, il perché, da dove si raggiunge.
import type { ReactNode } from "react";
import { Tag } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { getLang, tr } from "../../i18n/core";
import type { Priority, ReachApp } from "../../api/reachApi";
import type { ExposureBlock } from "../../components/environments";
import { reasons } from "../../lib/reach";

const TONE = { now: "danger", soon: "flag", planned: "muted", none: "ok" } as const;

export function PriorityTag({ p }: { p: Priority }) {
  const k = p || "none";
  return <Tag tone={TONE[k]}>{tr(`reach.p.${k}`)}</Tag>;
}

export const whyText = (a: ReachApp, max?: number): string =>
  reasons(a, max)
    .map((w) => tr(`reach.w.${w}`))
    .join(" ");

export const EXPOSURES: Exclude<ExposureBlock, "">[] = ["internet", "restricted", "internal", "isolated"];
export const reachText = (e: ExposureBlock): string => tr(`reach.e.${e || "unknown"}`);

const SOME = 6;
/** Un elenco di nomi in una frase: i primi, e quanti altri. */
export function names(list: string[]): string {
  const rest = list.length - SOME;
  if (rest > 0) return `${list.slice(0, SOME).join(", ")} ${tr("posture.i.others", { count: rest })}`;
  return new Intl.ListFormat(getLang(), { type: "conjunction" }).format(list);
}

export function Labelled({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex min-w-[min(100%,13rem)] flex-1 flex-col gap-1">
      <span className="label">{label}</span>
      {children}
      {hint && <span className="text-[12px] text-muted">{hint}</span>}
    </label>
  );
}

export function Intro({ text, action }: { text: string; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <p className="m-0 max-w-2xl text-muted">{text}</p>
      {action}
    </div>
  );
}

/** «Salva» e «Annulla» in fondo a un modulo. */
export function FormActions({ busy, ready, onClose }: { busy: boolean; ready: boolean; onClose: () => void }) {
  const t = useT();
  return (
    <div className="flex flex-wrap gap-2">
      <button type="submit" className="btn btn-primary" disabled={busy || !ready}>
        {t("reach.pf.save")}
      </button>
      <button type="button" className="btn btn-quiet" onClick={onClose}>
        {t("reach.pf.cancel")}
      </button>
    </div>
  );
}
