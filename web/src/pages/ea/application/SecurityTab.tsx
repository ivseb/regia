// «Sicurezza e continuità»: vulnerabilità, rischi, norme e tempi di ripartenza dell'applicazione. Il software di terze
// parti ha la sua scheda, che risponde a «sono aggiornato?»: i numeri delle vulnerabilità sono già lì.
import { Suspense, lazy } from "react";
import { Link } from "@tanstack/react-router";
import type { ElementDetail } from "../../../api";
import type { App360 } from "../../../api/summaryApi";
import { ErrorNote, Loading } from "../../../components/ui";
import { lookup } from "../../../i18n/core";
import { useT } from "../../../i18n/react";
import { moduleOn } from "../../../modules";
import { useMe } from "../../../shell";
import { Block, RiskList, Stat, keyCls } from "../../demand/summaryParts";
import { useAround } from "./data";

const ThirdPartiesTab = lazy(() =>
  import("../../devsecops/ThirdPartiesTab").then((m) => ({ default: m.ThirdPartiesTab })),
);
const ApplicationCompliance = lazy(() =>
  import("../../grc/ComplianceSections").then((m) => ({ default: m.ApplicationCompliance })),
);
const ContinuityBlock = lazy(() =>
  import("../../continuity/ContinuityBlock").then((m) => ({ default: m.ContinuityBlock })),
);

export function SecurityTab({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const me = useMe().data;
  const around = useAround(key);
  const s = around.data;
  if (around.isPending) return <Loading className="text-muted" />;
  if (!s) return <ErrorNote error={around.error} />;
  const bought = detail.application?.origin === "third_party";
  const perms = me?.active_tenant?.permissions ?? [];
  const sheet =
    bought &&
    !detail.application?.joined_into &&
    moduleOn(me, "devsecops") &&
    perms.some((p) => p === "*" || p === "tenant.admin" || p === "element.read");
  const over = s.risks.some((r) => r.over_appetite);
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <Suspense fallback={<Loading className="text-muted" />}>
        {sheet && <ThirdPartiesTab refKey={key} title={detail.element.title} />}
        {!bought && s.vulns && <Vulnerabilities v={s.vulns} name={detail.element.title} />}
        {s.has_risks && s.risks.length > 0 && (
          <Block title={t("summary.app.risks")} attention={over}>
            <RiskList items={s.risks} empty="" />
          </Block>
        )}
        <ContinuityBlock kind="application" refKey={key} />
        <ApplicationCompliance appKey={key} />
        {s.compliance && s.compliance.controls.length > 0 && <Controls c={s.compliance} />}
      </Suspense>
    </div>
  );
}

function Vulnerabilities({ v, name }: { v: NonNullable<App360["vulns"]>; name: string }) {
  const t = useT();
  return (
    <Block
      title={t("summary.app.vulns")}
      attention={v.overdue > 0 || v.critical_open > 0}
      aside={
        <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="text-[12.5px]">
          {t("summary.app.vulnAll")}
        </Link>
      }
    >
      <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-4">
        <Stat label={t("summary.app.vulnOpen")} value={v.open} />
        <Stat label={t("summary.app.vulnOverdue")} value={v.overdue} tone={v.overdue > 0 ? "danger" : undefined} />
        <Stat label={t("summary.app.vulnSoon")} value={v.soon} tone={v.soon > 0 ? "flag" : undefined} />
        <Stat
          label={t("summary.app.vulnCritical")}
          value={v.critical_open}
          tone={v.critical_open > 0 ? "danger" : undefined}
        />
      </dl>
      {v.critical_open > 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t("summary.app.vulnProd", { count: v.critical_prod })}</p>
      )}
      {v.items.length === 0 ? (
        <p className="m-0 text-muted">{t("summary.app.vulnNone")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {v.items.map((i) => (
            <li key={i.id} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
              <Link
                to="/devsecops/vulnerabilities"
                search={{ view: "list", q: i.cve }}
                className={`${keyCls} no-underline`}
              >
                {i.cve}
              </Link>
              <span className="min-w-0 flex-[1_1_10rem] break-words">{i.package ?? ""}</span>
              <span className="text-[12.5px] text-muted">
                {lookup(`summary.app.sev.${i.severity}`) ?? i.severity}
                {i.overdue ? (
                  <>
                    {" "}
                    · <span className="font-semibold text-danger">{t("summary.app.vulnLate")}</span>
                  </>
                ) : i.days_left != null ? (
                  <> · {t("summary.app.vulnDays", { count: i.days_left })}</>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Block>
  );
}

/** I controlli che coprono le norme, con lo stato della loro evidenza. */
function Controls({ c }: { c: NonNullable<App360["compliance"]> }) {
  const t = useT();
  return (
    <Block title={t("ea.application.controls")} attention={c.controls_invalid > 0}>
      <ul className="m-0 flex list-none flex-col p-0">
        {c.controls.map((x) => (
          <li key={x.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
            <Link to="/e/$key" params={{ key: x.key }} className={`${keyCls} no-underline`}>
              {x.key}
            </Link>
            <span className="min-w-0 flex-[1_1_10rem] break-words">{x.title}</span>
            <span className={`text-[12.5px] ${x.valid ? "text-muted" : "font-semibold text-flag"}`}>
              {x.valid ? t("summary.app.controlValid") : t("summary.app.controlInvalid")}
            </span>
          </li>
        ))}
      </ul>
    </Block>
  );
}
