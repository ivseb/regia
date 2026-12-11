// Decisioni del gate (/devsecops/gate): che cosa ha risposto il gate alla pipeline. In cima i blocchi ancora aperti
// (la risposta più recente per quel rilascio è «bloccato»), con il perché una versione bloccata può risultare anche
// rilasciata; sotto le altre decisioni, una riga per rilascio. Prima stavano in fondo a «Pianifica un rilascio».
import { useQuery } from "@tanstack/react-query";
import { gateApi, type DecisionView } from "../gateApi";
import { PageHeader } from "../shell";
import { ErrorNote, Loading, SectionTitle, ago } from "../ui";
import { crumbs } from "../crumbs";
import { useT } from "../i18n/react";
import { DevsecopsTabs } from "./portafoglio-ui";
import { DecisionRow, ReleaseHistory, groupReleases } from "./GatePanel";
import { nomeAmbiente } from "../ambienti";

type Group = { latest: DecisionView; older: DecisionView[] };

/** Perché una versione bloccata può risultare anche rilasciata, o non più bloccata: l'ultima risposta e la storia. */
function note(t: ReturnType<typeof useT>, g: Group): string | null {
  const l = g.latest;
  if (l.overridden) return t("gate.decisioni.nota.override");
  if (l.result === "fail" && l.release_id) return t("gate.decisioni.nota.arrivata", { env: nomeAmbiente(l.environment) });
  if (l.result === "warn" && l.raw_result === "fail" && l.mode === "warn") return t("gate.decisioni.nota.avviso", { env: nomeAmbiente(l.environment) });
  if (l.result !== "fail" && g.older.some((o) => o.result === "fail" && !o.after_install)) return t("gate.decisioni.nota.poiPassata", { when: ago(l.at) });
  return null;
}

export function DecisioniGatePage() {
  const t = useT();
  const q = useQuery({ queryKey: ["gate-decisions", "tutte"], queryFn: () => gateApi.decisions({ limit: 200 }) });
  const groups = groupReleases(q.data?.items ?? []);
  const blocchi = groups.filter((g) => g.latest.result === "fail" && !g.latest.overridden);
  const altre = groups.filter((g) => !blocchi.includes(g));
  return (
    <>
      <PageHeader path={crumbs("devsecops")} title={t("gate.decisioni.titolo")} />
      <DevsecopsTabs />
      <div className="flex max-w-6xl min-w-0 flex-col gap-7 px-4 pt-5 pb-10 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("gate.decisioni.intro")}</p>
        <ErrorNote error={q.error} />
        {q.isPending && <Loading rows={4} />}
        {q.data && (
          <>
            <section className="flex min-w-0 flex-col gap-2" aria-label={t("gate.decisioni.bloccati")} data-testid="gate-blocchi">
              <SectionTitle aside={<span className="font-mono text-[12px] text-muted tabular">{t("gate.decisioni.conteggio", { count: blocchi.length })}</span>}>{t("gate.decisioni.bloccati")}</SectionTitle>
              {blocchi.length === 0 && <p className="m-0 text-muted">{t("gate.decisioni.nessunBlocco")}</p>}
              <GroupList groups={blocchi} t={t} />
            </section>
            <section className="flex min-w-0 flex-col gap-2" aria-label={t("gate.decisioni.altre")}>
              <SectionTitle>{t("gate.decisioni.altre")}</SectionTitle>
              {altre.length === 0 && <p className="m-0 text-muted">{t("gate.decisioni.nessuna")}</p>}
              <GroupList groups={altre} t={t} />
            </section>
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
            {n && <p className="m-0 mt-1 text-[12.5px] text-muted" data-testid="gate-nota">{n}</p>}
            <ReleaseHistory older={g.older} showApp />
          </li>
        );
      })}
    </ul>
  );
}
