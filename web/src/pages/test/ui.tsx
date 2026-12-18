// Pezzi comuni della gestione dei test: navigazione fra le pagine, esito, tipo di caso.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { AttachmentLink, Outcome } from "../../testingApi";
import { useMe } from "../../shell";
import { grantorsText, useGrantors } from "../../chiConcede";

/**
 * In testa a «Piano dei test» e «Cicli», per chi può solo consultare: quale ruolo serve e chi lo
 * concede (seconda verifica per compiti, ondata B). Prima si leggeva solo dentro un ciclo.
 */
export function RoleNote({ text }: { text: string }) {
  const t = useT();
  const who = useGrantors();
  return (
    <p
      role="note"
      className="m-0 flex max-w-3xl flex-col gap-0.5 border-l-2 border-flag pl-3 text-[13px]"
      data-testid="test-ruolo-serve"
    >
      <span>{text}</span>
      <span className="text-muted">{t("ondata2.b.test.concede", { nomi: grantorsText(who.data?.names) })}</span>
    </p>
  );
}

export type TestTab = "piano" | "cicli" | "migrazione";

/** Schede della gestione dei test. */
export function TestNav({ active }: { active: TestTab }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin") || perms.includes("testing.admin");
  const cls = (on: boolean) =>
    `border-b-2 px-1 pb-1 no-underline ${on ? "border-mc font-semibold text-fg" : "border-transparent text-muted hover:text-fg"}`;
  return (
    <nav className="flex gap-4 text-[13.5px]" aria-label={t("testing.nav.label")}>
      <Link to="/test" className={cls(active === "piano")} aria-current={active === "piano" ? "page" : undefined}>
        {t("testing.nav.plan")}
      </Link>
      <Link to="/test/cicli" className={cls(active === "cicli")} aria-current={active === "cicli" ? "page" : undefined}>
        {t("testing.nav.cycles")}
      </Link>
      {admin && (
        <Link
          to="/test/migrazione"
          className={cls(active === "migrazione")}
          aria-current={active === "migrazione" ? "page" : undefined}
        >
          {t("testing.nav.migration")}
        </Link>
      )}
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
  return (
    <span className={`inline-block border px-1.5 text-[11px] font-semibold leading-[1.5] ${OUTCOME_CLS[o]}`}>
      {t(`testing.outcome.${o}`)}
    </span>
  );
}

/** Manuale o automatico. */
export function KindTag({ kind }: { kind: "manual" | "automated" }) {
  const t = useT();
  return (
    <span className="font-mono text-[11px] text-muted">
      {kind === "automated" ? t("testing.kind.automated") : t("testing.kind.manual")}
    </span>
  );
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
      <span className="flex h-2 w-full overflow-hidden rounded-full border border-hair" aria-hidden="true">
        {parts.map(([k, n, cls]) =>
          n > 0 ? <span key={k} className={cls} style={{ width: `${(n * 100) / total}%` }} /> : null,
        )}
      </span>
      <span className="text-[12.5px] text-muted tabular">
        {t("testing.counts.line", {
          planned: c.planned,
          passed: c.passed,
          failed: c.failed,
          blocked: c.blocked,
          noRun: c.no_run + c.not_completed,
        })}
      </span>
    </span>
  );
}

/** Allegati rimasti in ALM: si aprono in ALM, non si copiano. */
export function AttachmentLinks({ links }: { links: AttachmentLink[] }) {
  const t = useT();
  if (!links?.length) return null;
  return (
    <section className="flex flex-col gap-1" aria-label={t("testing.links.title")}>
      <span className="label">{t("testing.links.title")}</span>
      <ul className="m-0 flex list-none flex-col p-0 text-[13px]">
        {links.map((l) => (
          <li key={l.url}>
            <a href={l.url} target="_blank" rel="noreferrer noopener">
              {l.name}
            </a>{" "}
            <span className="text-[11.5px] text-muted">
              {t("testing.links.size", { kb: Math.max(1, Math.round(l.size / 1024)) })}
            </span>
          </li>
        ))}
      </ul>
      <span className="text-[11.5px] text-muted">{t("testing.links.hint")}</span>
    </section>
  );
}
