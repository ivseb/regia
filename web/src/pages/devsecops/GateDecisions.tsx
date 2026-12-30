// Decisioni del gate (/devsecops/gate): che cosa ha risposto il gate alla pipeline. In cima i blocchi ancora aperti
// (la risposta più recente per quel rilascio è «bloccato»), con il perché una versione bloccata può risultare anche
// rilasciata; sotto le altre decisioni, una riga per rilascio. Prima stavano in fondo a «Pianifica un rilascio».
import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { gateApi, type DecisionView } from "../../api/gateApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, ago } from "../../components/ui";
import { useDebounced } from "../../lib/useDebounced";
import { crumbs } from "../../lib/crumbs";
import { useT } from "../../i18n/react";
import { DevsecopsTabs } from "../../components/portfolio-ui";
import { DecisionRow, ReleaseHistory, groupReleases } from "./GateDecisionRow";
import { environmentName } from "../../components/environments";

type Group = { latest: DecisionView; older: DecisionView[] };

/** Perché una versione bloccata può risultare anche rilasciata, o non più bloccata: l'ultima risposta e la storia. */
function note(t: ReturnType<typeof useT>, g: Group): string | null {
  const l = g.latest;
  if (l.overridden) return t("gate.decisioni.nota.override");
  if (l.result === "fail" && l.release_id)
    return t("gate.decisioni.nota.arrived", { env: environmentName(l.environment) });
  if (l.result === "warn" && l.raw_result === "fail" && l.mode === "warn")
    return t("gate.decisioni.nota.avviso", { env: environmentName(l.environment) });
  if (l.result !== "fail" && (l.history?.prior_failed || g.older.some((o) => o.result === "fail" && !o.after_install)))
    return t("gate.decisioni.nota.thenPassed", { when: ago(l.at) });
  return null;
}

export function DecisioniGatePage() {
  const t = useT();
  const [offset, setOffset] = useState(0);
  const [typed, setTyped] = useState("");
  const search = useDebounced(typed.trim(), 300);
  const size = 20;
  const q = useQuery({
    queryKey: ["gate-decisions", "tutte", offset, search],
    queryFn: () => gateApi.decisions({ limit: size, offset, q: search }),
    placeholderData: keepPreviousData,
  });
  const page = q.data?.page;
  const groups = groupReleases(q.data?.items ?? []);
  const blocchi = groups.filter((g) => g.latest.result === "fail" && !g.latest.overridden);
  const altre = groups.filter((g) => !blocchi.includes(g));
  return (
    <>
      <PageHeader path={crumbs("devsecops")} title={t("gate.decisioni.titolo")} aiuto={t("gate.decisioni.intro")} />
      <DevsecopsTabs />
      <div className="flex max-w-6xl min-w-0 flex-col gap-7 px-4 pt-5 pb-10 md:px-7">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading rows={4} />}
        {q.data && (
          <>
            {page && (search || page.total > 0) && (
              <div className="flex flex-wrap items-center gap-3 text-sm" data-testid="gate-portfolio">
                <input
                  type="search"
                  className="field w-full sm:w-96"
                  aria-label={t("gate.decisioni.search")}
                  placeholder={t("gate.decisioni.search")}
                  value={typed}
                  onChange={(e) => {
                    setTyped(e.target.value);
                    setOffset(0);
                  }}
                />
                <strong>{t("oversight.groups", { count: page.total })}</strong>
                {offset > 0 && (
                  <button className="btn" onClick={() => setOffset(offset - size)}>
                    {t("oversight.prev")}
                  </button>
                )}
                {page.total > size && (
                  <span>
                    {Math.floor(offset / size) + 1} / {Math.ceil(page.total / size)}
                  </span>
                )}
                {offset + size < page.total && (
                  <button className="btn" onClick={() => setOffset(offset + size)}>
                    {t("oversight.next")}
                  </button>
                )}
              </div>
            )}
            <section
              className="flex min-w-0 flex-col gap-2"
              aria-label={t("gate.decisioni.blocked_pl")}
              data-testid="gate-blocchi"
            >
              <SectionTitle
                aside={
                  (page?.blocks ?? blocchi.length) > 0 && (
                    <span className="font-mono text-[12px] text-muted tabular">
                      {t("gate.decisioni.count", { count: page?.blocks ?? blocchi.length })}
                    </span>
                  )
                }
              >
                {t("gate.decisioni.blocked_pl")}
              </SectionTitle>
              {(page?.blocks ?? blocchi.length) === 0 && (
                <p className="m-0 text-muted">{t(search ? "gate.decisioni.noMatch" : "gate.decisioni.noBlock")}</p>
              )}
              {page && page.blocks > 0 && blocchi.length === 0 && (
                <button className="btn self-start" onClick={() => setOffset(0)}>
                  {t("oversight.first")}
                </button>
              )}
              <GroupList groups={blocchi} t={t} />
            </section>
            {(altre.length > 0 || search) && (
              <section className="flex min-w-0 flex-col gap-2" aria-label={t("gate.decisioni.altre")}>
                <SectionTitle>{t("gate.decisioni.altre")}</SectionTitle>
                {altre.length === 0 && <p className="m-0 text-muted">{t("gate.decisioni.noMatch")}</p>}
                <GroupList groups={altre} t={t} />
              </section>
            )}
          </>
        )}
      </div>
    </>
  );
}

function GroupList({ groups, t }: { groups: Group[]; t: ReturnType<typeof useT> }) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {groups.map((g) => {
        const n = note(t, g);
        return (
          <li key={g.latest.id} className="border-b border-hair py-2.5">
            <DecisionRow d={g.latest} />
            {n && (
              <p className="m-0 mt-1 text-[12.5px] text-muted" data-testid="gate-nota">
                {n}
              </p>
            )}
            <ReleaseHistory latest={g.latest} older={g.older} showApp />
          </li>
        );
      })}
    </ul>
  );
}
