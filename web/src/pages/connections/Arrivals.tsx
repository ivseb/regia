// L'ultimo passo: la pagina aspetta il primo invio e dice che cosa è arrivato e che cosa manca.
import type { Connection } from "../../api/connectionsApi";
import { progress, refused, type Arrival } from "../../lib/connections";
import { deployCommand, SCAN_COMMAND, type Where } from "../../lib/pipelinePieces";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";
import { ago } from "../../components/ui";

function Item({
  name,
  state,
  at,
  children,
}: {
  name: "scans" | "deploys" | "where";
  state: Arrival;
  at?: string | null;
  children?: string;
}) {
  const t = useT();
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair py-2.5" data-testid={`arrivo-${name}`} data-state={state}>
      <span className="flex flex-wrap gap-x-3">
        <strong>{t(`connections.a.${name}`)}</strong>
        {state === "arrived" && (
          <span className="font-semibold text-ok">
            {at ? t("connections.a.arrivedAt", { when: ago(at) }) : t("connections.a.arrived")}
          </span>
        )}
        {state === "before" && <span className="text-muted">{t("connections.a.before", { date: giorno(at) })}</span>}
        {state === "waiting" && <span className="text-muted">{t("connections.a.waiting")}</span>}
      </span>
      {state !== "arrived" && children && (
        <span className="text-[13px] text-muted">
          {t("connections.a.line")} <code className="font-mono [overflow-wrap:anywhere]">{children}</code>
        </span>
      )}
    </li>
  );
}

function headline(all: boolean, some: boolean, used: boolean) {
  if (all) return "connections.a.done" as const;
  if (some) return "connections.a.some" as const;
  return used ? ("connections.a.used" as const) : ("connections.a.idle" as const);
}

export function Arrivals({ c, service, where }: { c: Connection; service: string; where: Where }) {
  const t = useT();
  const p = progress(c, service);
  const states = [p.scans, p.deploys, p.where];
  const all = states.every((s) => s === "arrived");
  const some = states.includes("arrived");
  const example: Where = {
    ...where,
    platform: where.platform || "openshift-prod",
    exposure: where.exposure || "internal",
  };
  const deploy = deployCommand(where);
  const located = deployCommand(example);
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <p role="status" className={`m-0 ${all ? "font-semibold text-ok" : ""}`}>
        {t(headline(all, some, p.used))}
      </p>
      {refused(c, p) && (
        <p role="alert" className="m-0 border-l-2 border-flag pl-3">
          {t("connections.a.refused")}
        </p>
      )}
      <ul className="m-0 list-none p-0">
        <Item name="scans" state={p.scans} at={p.service?.scan_at}>{`regia-ci ${SCAN_COMMAND}`}</Item>
        <Item name="deploys" state={p.deploys} at={p.service?.deploy_at}>
          {`regia-ci ${deploy}`}
        </Item>
        <Item name="where" state={p.where} at={p.where === "before" ? p.service?.deploy_at : null}>
          {located === deploy && p.deploys !== "arrived" ? "" : `regia-ci ${located}`}
        </Item>
      </ul>
    </div>
  );
}
