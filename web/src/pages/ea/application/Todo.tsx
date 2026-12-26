// «Da sistemare»: ciò che le altre aree chiedono per questa applicazione, con il pulsante che porta dove si rimedia.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { App360, SummaryAction } from "../../../api/summaryApi";
import { useT } from "../../../i18n/react";
import { Actions, Block, ToTab, type SummaryTab } from "../../demand/summaryParts";

export function Todo({ s, name, onTab }: { s: App360; name: string; onTab: (t: SummaryTab) => void }) {
  const t = useT();
  // Dove porta ogni azione: una scheda della stessa pagina o la pagina che la risolve.
  const open = (a: SummaryAction): ReactNode => {
    switch (a.kind) {
      case "vuln_overdue":
      case "vuln_critical":
      case "vuln_kev":
        return (
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "pipeline_gap":
        return (
          <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "incident_open":
        return s.incidents[0] && !s.incidents[0].no_access ? (
          <Link to="/e/$key" params={{ key: s.incidents[0].key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      case "risk_over": {
        const r = s.risks.find((x) => x.over_appetite);
        return r && !r.no_access ? (
          <Link to="/e/$key" params={{ key: r.key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      }
      case "controls_invalid":
      case "compliance_gap":
        return (
          <Link
            to="/compliance"
            search={{ tab: "applications", perimeter: `application:${s.key}` }}
            className="btn no-underline"
          >
            {t("summary.open")}
          </Link>
        );
      default:
        return <ToTab tab={a.tab} onTab={onTab} />;
    }
  };
  if (s.actions.length === 0) return null;
  return (
    <Block title={t("ea.application.todo")} attention>
      <Actions items={s.actions} empty="" label={t("ea.application.todo")} open={open} />
    </Block>
  );
}
