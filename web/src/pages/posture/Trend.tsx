// L'andamento dei problemi corretti in tempo: dodici colonne in percentuale, con i numeri a richiesta.
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import type { Month } from "./model";

const name = (m: Month, long = false) =>
  fmtDate(`${m.month}-15T12:00:00Z`, long ? { month: "long", year: "numeric" } : { month: "short" });
const pct = (m: Month) => (m.due ? Math.round((100 * m.on_time) / m.due) : null);

export function Trend({ months, print }: { months: Month[]; print?: boolean }) {
  const t = useT();
  const text = (m: Month) =>
    `${name(m, true)}: ${m.due ? `${pct(m)}%, ${t("posture.t.of", { onTime: m.on_time, due: m.due })}` : t("posture.t.none")}`;
  return (
    <div className="flex max-w-3xl min-w-0 flex-col gap-2 py-2" data-testid="posture-trend">
      <div className="flex h-40 items-stretch gap-1 md:gap-2.5" role="img" aria-label={t("posture.t.label")}>
        {months.map((m) => {
          const p = pct(m);
          return (
            <div key={m.month} className="flex min-w-0 flex-1 flex-col text-center" title={text(m)}>
              <div className="flex min-h-0 flex-1 flex-col justify-end border-b border-rule">
                <span className="text-[11.5px] tabular">{p ?? "–"}</span>
                {p !== null && (
                  <span className="block w-full rounded-t-[3px] bg-accent" style={{ height: `${p * 0.86}%` }} />
                )}
              </div>
              <span className="pt-1 text-[11px] text-muted">{name(m)}</span>
            </div>
          );
        })}
      </div>
      <span className="text-[12.5px] text-muted">{t("posture.t.note")}</span>
      <details open={print || undefined}>
        <summary className="cursor-pointer text-[13px] print:hidden">{t("posture.t.numbers")}</summary>
        <table className="mt-2 border-collapse text-[13px]">
          <thead>
            <tr className="border-b border-hair text-left">
              <th className="py-1 pr-6">{t("posture.t.month")}</th>
              <th className="py-1 pr-6 text-right">{t("posture.t.due")}</th>
              <th className="py-1 text-right">{t("posture.t.inTime")}</th>
            </tr>
          </thead>
          <tbody>
            {(print ? months.filter((m) => m.due > 0) : months).map((m) => (
              <tr key={m.month} className="border-b border-hair">
                <td className="py-1 pr-6">{name(m, true)}</td>
                <td className="py-1 pr-6 text-right tabular">{m.due}</td>
                <td className="py-1 text-right tabular">{m.on_time}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </div>
  );
}
