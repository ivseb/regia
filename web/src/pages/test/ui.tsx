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
