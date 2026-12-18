// Riquadro «Qualità del codice» nella scheda «Produzione» di un'applicazione: l'ultima lettura
// del connettore Sonar in sola lettura (quality gate, condizioni non superate, metriche
// principali, data dell'ultima analisi) per ogni progetto Sonar associato. Compare solo se c'è
// almeno un progetto letto. Solo classi e variabili del tema.
import { useQuery } from "@tanstack/react-query";
import { sonarApi, type SonarGate, type SonarQuality, type SonarRating } from "../sonarApi";
import { SectionTitle, ago } from "../ui";
import { Tag } from "./adminUi";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { fmtNumber } from "../i18n/format";

const GATE: Record<SonarGate, { label: Key; tone: "ok" | "flag" | "danger" | "muted" }> = {
  ok: { label: "altro.sonar.qg.ok", tone: "ok" },
  warn: { label: "altro.sonar.qg.warn", tone: "flag" },
  error: { label: "altro.sonar.qg.error", tone: "danger" },
  none: { label: "altro.sonar.qg.none", tone: "muted" },
};

/** Lo stato del quality gate di Sonar come etichetta. */
export function SonarGateTag({ gate }: { gate: SonarGate | null }) {
  const t = useT();
  if (!gate) return <Tag>{t("altro.sonar.qg.unread")}</Tag>;
  const g = GATE[gate] ?? GATE.none;
  return <Tag tone={g.tone}>{t(g.label)}</Tag>;
}

const RATING_TONE: Record<string, string> = {
  A: "text-ok",
  B: "text-ok",
  C: "text-flag",
  D: "text-danger",
  E: "text-danger",
};

function Metric({ label, value, tone }: { label: string; value: string; tone?: string }) {
  return (
    <div className="flex min-w-[96px] flex-col">
      <dt className="text-[11.5px] text-muted">{label}</dt>
      <dd className={`m-0 font-mono text-[15px] tabular ${tone ?? ""}`}>{value}</dd>
    </div>
  );
}

const n = (v: number | null) => (v === null ? "—" : fmtNumber(v));
const pct = (v: number | null) => (v === null ? "—" : `${fmtNumber(v, { maximumFractionDigits: 1 })}%`);

function Rating({ label, r }: { label: string; r: SonarRating }) {
  return <Metric label={label} value={r || "—"} tone={RATING_TONE[r]} />;
}

function QualityRow({ x }: { x: SonarQuality }) {
  const t = useT();
  const failing = x.conditions.filter((c) => c.status.toUpperCase() === "ERROR");
  return (
    <li className="flex min-w-0 flex-col gap-2 border-b border-hair py-3" data-testid="qualita-progetto">
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <span className="break-words font-medium">{x.name}</span>
        <SonarGateTag gate={x.gate} />
        <span className="min-w-0 [overflow-wrap:anywhere] font-mono text-[11.5px] text-muted">{x.key}</span>
        {x.branch && <span className="font-mono text-[11.5px] text-muted">· {x.branch}</span>}
        <span className="ml-auto text-[12px] text-muted">
          {x.analysis_at
            ? t("altro.sonar.app.analyzed", { when: ago(x.analysis_at) })
            : t("altro.sonar.app.neverAnalyzed")}
        </span>
      </div>
      {failing.length > 0 && (
        <ul
          className="m-0 flex list-none flex-col gap-0.5 border-l-2 border-danger p-0 pl-3 text-[12.5px]"
          aria-label={t("altro.sonar.app.failing")}
        >
          {failing.map((c) => (
            <li key={c.metric} className="break-words">
              <span className="font-mono">{c.metric}</span> {c.actual ?? "—"}{" "}
              <span className="text-muted">
                {c.comparator === "LT"
                  ? t("altro.sonar.app.min", { value: c.threshold ?? "" })
                  : c.comparator === "GT"
                    ? t("altro.sonar.app.max", { value: c.threshold ?? "" })
                    : t("altro.sonar.app.threshold", { value: c.threshold ?? "" })}
              </span>
            </li>
          ))}
        </ul>
      )}
      <dl className="m-0 flex flex-wrap gap-x-5 gap-y-2">
        <Metric label={t("altro.sonar.m.bugs")} value={n(x.bugs)} tone={x.bugs ? "text-danger" : undefined} />
        <Metric
          label={t("altro.sonar.m.vulnerabilities")}
          value={n(x.vulnerabilities)}
          tone={x.vulnerabilities ? "text-danger" : undefined}
        />
        <Metric label={t("altro.sonar.m.hotspots")} value={n(x.hotspots)} tone={x.hotspots ? "text-flag" : undefined} />
        <Metric label={t("altro.sonar.m.smells")} value={n(x.code_smells)} />
        <Metric label={t("altro.sonar.m.coverage")} value={pct(x.coverage)} />
        <Metric label={t("altro.sonar.m.duplications")} value={pct(x.duplications)} />
        <Rating label={t("altro.sonar.m.reliability")} r={x.ratings.reliability} />
        <Rating label={t("altro.sonar.m.security")} r={x.ratings.security} />
        <Rating label={t("altro.sonar.m.maintainability")} r={x.ratings.maintainability} />
      </dl>
      <span className="flex flex-wrap gap-x-3 text-[12px] text-muted">
        <span>{t("altro.sonar.app.readAt", { when: ago(x.read_at), integration: x.integration })}</span>
        {x.url && (
          <a href={x.url} target="_blank" rel="noreferrer">
            {t("altro.sonar.app.open")}
          </a>
        )}
      </span>
    </li>
  );
}

export function SonarAppSection({ applicationId }: { applicationId: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["sonar-quality", "app", applicationId],
    queryFn: () => sonarApi.quality({ application: applicationId }),
    retry: false,
    staleTime: 60_000,
  });
  const items = q.data?.items ?? [];
  if (items.length === 0) return null;
  const failing = items.filter((x) => x.gate === "error").length;
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={t("altro.sonar.app.title")}
      data-testid="qualita-codice"
    >
      <SectionTitle
        aside={
          <span className={`font-mono text-[11.5px] tabular ${failing > 0 ? "text-danger" : "text-muted"}`}>
            {failing > 0
              ? t("altro.sonar.app.failingCount", { count: failing })
              : t("altro.sonar.app.projects", { count: items.length })}
          </span>
        }
      >
        {t("altro.sonar.app.title")}
      </SectionTitle>
      <p className="m-0 max-w-[720px] text-[12.5px] text-muted">{t("altro.sonar.app.note")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((x) => (
          <QualityRow key={x.project_id} x={x} />
        ))}
      </ul>
    </section>
  );
}
