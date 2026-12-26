// «Adesso»: una riga per area, solo se ha qualcosa da dire, con il collegamento alla scheda che la racconta. Sotto, di
// che cosa fa parte l'applicazione e dove sta sulla mappa.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../../api";
import { continuityApi } from "../../../api/continuityApi";
import { canReadMap } from "../../../api/eaApi";
import type { App360 } from "../../../api/summaryApi";
import { ago } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { moduleOn } from "../../../modules";
import type { TabKey } from "../../../routeSearch";
import { useMe } from "../../../shell";
import { useAround } from "./data";

type Row = { tab: TabKey; label: string; value: ReactNode; note?: string; tone?: "flag" | "danger" };

export function Now({ detail, onTab }: { detail: ElementDetail; onTab: (t: TabKey) => void }) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const me = useMe().data;
  const s = useAround(key).data;
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets, staleTime: 30_000 });
  const mine = (assets.data?.items ?? []).filter((a) =>
    a.components.some((c) => c.application_id === detail.element.id),
  );
  const onMap = moduleOn(me, "architecture") && canReadMap(me?.active_tenant?.permissions ?? []);
  const rows = useRows(s, key);
  return (
    <>
      {rows.length > 0 && (
        <section className="flex flex-col gap-1" aria-label={t("ea.application.now")} data-testid="application-now">
          <h2 className="label m-0 border-b-2 border-rule pb-1.5">{t("ea.application.now")}</h2>
          {rows.map((r) => (
            <button
              key={r.label}
              type="button"
              className="flex flex-col border-b border-hair py-1.5 text-left hover:bg-sel"
              onClick={() => onTab(r.tab)}
            >
              <span className="text-[12px] text-muted">{r.label}</span>
              <span
                className={`font-semibold ${r.tone === "danger" ? "text-danger" : r.tone === "flag" ? "text-flag" : ""}`}
              >
                {r.value}
              </span>
              {r.note && <span className="text-[12px] text-muted">{r.note}</span>}
            </button>
          ))}
        </section>
      )}
      {(mine.length > 0 || onMap) && (
        <section className="flex flex-col gap-1.5" aria-label={t("ea.landscape.partOf")}>
          <h2 className="label m-0 border-b-2 border-rule pb-1.5">{t("ea.landscape.partOf")}</h2>
          {mine.length === 0 && <span className="text-muted">{t("ea.landscape.ungrouped")}</span>}
          {mine.map((a) => (
            <Link key={a.id} to="/e/$key" params={{ key: a.key }}>
              {a.name}
            </Link>
          ))}
          {onMap && (
            <Link to="/architecture/map" search={{ node: key }} className="btn mt-1 self-start no-underline">
              {t("ea.application.onMap")}
            </Link>
          )}
        </section>
      )}
    </>
  );
}

function useRows(s: App360 | undefined, key: string): Row[] {
  const t = useT();
  const on = moduleOn(useMe().data, "continuity");
  // La stessa lettura della scheda «Sicurezza e continuità»: aprirla dopo non costa niente.
  const continuity = useQuery({
    queryKey: ["continuity", "application", key],
    queryFn: () => continuityApi.application(key),
    enabled: on,
    retry: false,
  });
  if (!s) return [];
  const rows: Row[] = [];
  const live = s.releases?.latest.find((r) => r.production);
  if (live)
    rows.push({ tab: "production", label: t("ea.application.now.live"), value: live.version, note: ago(live.at) });
  if (s.gate && s.gate.failing > 0)
    rows.push({
      tab: "gate",
      label: t("ea.application.now.gate"),
      value: t("ea.application.now.blocked", { count: s.gate.failing }),
      tone: "danger",
    });
  if (s.requests_open + s.incidents_open > 0)
    rows.push({
      tab: "projects",
      label: t("ea.application.tab.work"),
      value: [
        s.requests_open > 0 && t("ea.application.now.requests", { count: s.requests_open }),
        s.incidents_open > 0 && t("ea.application.now.incidents", { count: s.incidents_open }),
      ]
        .filter(Boolean)
        .join(", "),
      tone: s.incidents_open > 0 ? "flag" : undefined,
    });
  if (s.vulns && s.vulns.open > 0)
    rows.push({
      tab: "security",
      label: t("ea.application.now.security"),
      value: t("ea.application.now.vulns", { count: s.vulns.open }),
      note: s.vulns.overdue > 0 ? t("ea.application.now.overdue", { count: s.vulns.overdue }) : undefined,
      tone: s.vulns.overdue > 0 ? "danger" : s.vulns.critical_open > 0 ? "flag" : undefined,
    });
  if (s.risks_open > 0)
    rows.push({
      tab: "security",
      label: t("summary.app.risks"),
      value: t("ea.application.now.risks", { count: s.risks_open }),
    });
  if (s.compliance && s.compliance.applicable > 0)
    rows.push({
      tab: "security",
      label: t("ea.application.now.norms"),
      value: t("ea.application.now.covered", { covered: s.compliance.covered, applicable: s.compliance.applicable }),
      tone: s.compliance.gaps > 0 ? "flag" : undefined,
    });
  const issues = continuity.data?.issues.length ?? 0;
  if (issues > 0)
    rows.push({
      tab: "security",
      label: t("continuity.block.title"),
      value: t("ea.application.now.issues", { count: issues }),
      tone: "flag",
    });
  return rows;
}
