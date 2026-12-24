// Gli ambienti in cui girano applicazioni ma per cui nessuno ha scritto regole: lì il gate lascia passare tutto. Il caso
// tipico è lo stesso ambiente chiamato in due modi («prod» nelle regole, «production» nelle pipeline).
import type { GateConfig } from "../../api/gateApi";
import { useT } from "../../i18n/react";
import { useFirst } from "./First";
import { isProductionEnv } from "./gateConfigModel";

export function GateUncovered({ cfg, onWrite }: { cfg: GateConfig; onWrite?: (env: string) => void }) {
  const t = useT();
  const has = new Set(cfg.policies.map((p) => p.environment.toLowerCase()));
  const open = Object.entries(cfg.apps_by_env ?? {})
    .filter(([env, apps]) => apps.length > 0 && !has.has(env))
    .map(([env, apps]) => ({ env, count: apps.length, production: isProductionEnv(cfg, env) }))
    .sort((a, b) => Number(b.production) - Number(a.production) || b.count - a.count);
  const shown = useFirst(open, 4);
  if (open.length === 0 || has.has("*")) return null;
  return (
    <div
      className={`flex min-w-0 flex-col gap-1 border-l-4 pl-3 text-[13.5px] ${open[0].production ? "border-danger" : "border-flag"}`}
      data-testid="gate-scoperti"
    >
      <strong>{t("settings.gatevista.uncovered")}</strong>
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {shown.items.map((o) => (
          <li key={o.env} className="flex min-w-0 flex-wrap items-baseline gap-x-2">
            <span className="font-mono [overflow-wrap:anywhere]">{o.env}</span>
            <span className="text-muted">
              {o.production ? `${t("settings.gatevers.produzione")} · ` : ""}
              {t("settings.gatevista.uncoveredApps", { count: o.count })}
            </span>
            {onWrite && (
              <button
                type="button"
                className="touch-44 text-[12.5px] text-accent underline"
                aria-label={t("settings.gatevista.writeOf", { env: o.env })}
                onClick={() => onWrite(o.env)}
              >
                {t("settings.gatevista.write")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {shown.more}
    </div>
  );
}
