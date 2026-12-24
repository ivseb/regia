// Perché un'applicazione non manda tutto: gli stessi motivi in «Collegamenti» e in «Prepara le vulnerabilità».
import type { Why } from "../../api/connectionsApi";
import { useT } from "../../i18n/react";
import { reasons } from "../../lib/connections";
import { giorno } from "../devsecops/parts";

const SHOWN = 3;

function whyText(t: ReturnType<typeof useT>, w: Why): string {
  if (w.code !== "stopped" && w.code !== "scans_stopped") return t(`connections.w.${w.code}`);
  const text = t(`connections.w.${w.code}`, { date: giorno(w.since) });
  return w.every > 0 ? `${text} ${t("connections.w.every", { count: w.every })}` : text;
}

/** I motivi, una volta sola ciascuno; named: l'applicazione ha più servizi e si dice di quali si parla. */
export function Reasons({ why, named }: { why: Why[]; named: boolean }) {
  const t = useT();
  return reasons(why).map(({ why: w, services }) => {
    const more = services.length - SHOWN;
    return (
      <span key={w.service + w.code} className="[overflow-wrap:anywhere]">
        {whyText(t, w)}
        {named && (
          <span className="text-muted">
            {" "}
            {services.slice(0, SHOWN).join(", ")}
            {more > 0 && ` ${t("connections.w.more", { count: more })}`}
          </span>
        )}
      </span>
    );
  });
}
