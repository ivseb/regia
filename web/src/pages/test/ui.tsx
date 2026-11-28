// Pezzi comuni della gestione dei test: navigazione fra le pagine, esito, tipo di caso.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { Outcome } from "../../testingApi";

export type TestTab = "piano" | "cicli";

/** Schede della gestione dei test. */
export function TestNav({ active }: { active: TestTab }) {
  const t = useT();
  const cls = (on: boolean) => `border-b-2 px-1 pb-1 no-underline ${on ? "border-mc font-semibold text-fg" : "border-transparent text-muted hover:text-fg"}`;
  return (
    <nav className="flex gap-4 text-[13.5px]" aria-label={t("testing.nav.label")}>
      <Link to="/test" className={cls(active === "piano")} aria-current={active === "piano" ? "page" : undefined}>
        {t("testing.nav.plan")}
      </Link>
      <Link to="/test/cicli" className={cls(active === "cicli")} aria-current={active === "cicli" ? "page" : undefined}>
        {t("testing.nav.cycles")}
      </Link>
    </nav>
  );
}

const OUTCOME_CLS: Record<Outcome, string> = {
  passed: "border-ok text-ok",
  failed: "border-danger text-danger",
  blocked: "border-flag text-flag",
  not_completed: "border-flag text-fg",
  no_run: "border-hair text-muted",
  na: "border-hair text-muted",
};

/** Esito di un test (ultimo esito di un caso, esito di un passo). */
export function OutcomeTag({ outcome }: { outcome: Outcome | null | undefined }) {
  const t = useT();
  const o = outcome ?? "no_run";
  return <span className={`inline-block border px-1.5 text-[11px] font-semibold leading-[1.5] ${OUTCOME_CLS[o]}`}>{t(`testing.outcome.${o}`)}</span>;
}

/** Manuale o automatico. */
export function KindTag({ kind }: { kind: "manual" | "automated" }) {
  const t = useT();
  return <span className="font-mono text-[11px] text-muted">{kind === "automated" ? t("testing.kind.automated") : t("testing.kind.manual")}</span>;
}

/** Barra dei numeri di un ciclo: superati, falliti, bloccati, non completati, non eseguiti. */
export function CountsBar({ c }: { c: import("../../testingApi").Counts }) {
  const t = useT();
  const total = Math.max(1, c.planned);
  const parts: [string, number, string][] = [
    ["passed", c.passed, "bg-ok"],
    ["failed", c.failed, "bg-danger"],
    ["blocked", c.blocked, "bg-flag"],
    ["not_completed", c.not_completed, "bg-muted"],
  ];
  return (
    <span className="flex min-w-0 flex-col gap-1">
      <span className="flex h-2 w-full overflow-hidden border border-hair" aria-hidden="true">
        {parts.map(([k, n, cls]) => (n > 0 ? <span key={k} className={cls} style={{ width: `${(n * 100) / total}%` }} /> : null))}
      </span>
      <span className="text-[11.5px] text-muted tabular">
        {t("testing.counts.line", { planned: c.planned, passed: c.passed, failed: c.failed, blocked: c.blocked, noRun: c.no_run + c.not_completed })}
      </span>
    </span>
  );
}
