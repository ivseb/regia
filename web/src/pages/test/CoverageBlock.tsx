// Blocco «Test» nella pagina di story, epic, bug e requisiti: i casi che li verificano (per
// un'epic anche quelli delle sue story) con l'ultimo esito. Senza casi e senza permesso di
// scriverne, il blocco non compare. In una story, chi scrive casi può farsene proporre dall'AI.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { testingApi } from "../../api/testingApi";
import { KindTag, OutcomeTag } from "./ui";
import { AiCaseProposals } from "./AiCaseProposals";

export function CoverageBlock({ refKey }: { refKey: string }) {
  const t = useT();
  const cv = useQuery({
    queryKey: ["testing", "coverage", refKey],
    queryFn: () => testingApi.coverage(refKey),
    retry: false,
  });
  if (cv.isPending) return null;
  if (cv.error) return <ErrorNote error={cv.error} />;
  const d = cv.data;
  if (d.cases.length === 0 && !d.can.write) return null;
  const s = d.summary;
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.coverage.title")}>
      <SectionTitle
        aside={
          s.cases > 0 ? (
            <span className="text-[12px] text-muted tabular">
              {t("testing.coverage.summary", { cases: s.cases, passed: s.passed, failed: s.failed, notRun: s.not_run })}
            </span>
          ) : undefined
        }
      >
        {t("testing.coverage.title")}
      </SectionTitle>
      {d.cases.length === 0 && (
        <p className="m-0 text-muted">
          {t("testing.coverage.none")}{" "}
          <Link to="/test" className="text-accent">
            {t("testing.coverage.goPlan")}
          </Link>
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {d.cases.map((c) => (
          <li key={c.id} className="flex flex-wrap items-baseline gap-x-2 gap-y-1 border-b border-hair py-1.5">
            <Link
              to="/e/$key"
              params={{ key: c.key }}
              className="font-mono text-[12px] text-accent no-underline hover:underline"
            >
              {c.key}
            </Link>
            <span className="min-w-0 flex-1 break-words">{c.title}</span>
            {c.via && <span className="text-[11.5px] text-muted">{t("testing.coverage.via", { key: c.via.key })}</span>}
            <KindTag kind={c.kind} />
            <OutcomeTag outcome={c.last_outcome} />
          </li>
        ))}
      </ul>
      {d.element.type === "story" && d.can.write && <AiCaseProposals story={d.element.key} />}
    </section>
  );
}
