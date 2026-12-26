import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { fmtCurrency } from "../../i18n/format";
import { useA } from "./assistant";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Che cosa fa l'AI da sola in questa Discovery e quanto è costata nel mese. Le scelte sono di chi la gestisce. */
export function AssistantSettings({ d }: { d: Desk }) {
  const t = useA();
  const tr = useN();
  const save = useSaveEntry(d);
  const { ai, ai_reason, assistant, configure, space } = d.view;
  const [limit, setLimit] = useState<string>();
  // La spunta si vede subito, mentre il salvataggio è in corso.
  const [wanted, want] = useState(assistant.reading);
  const manage = d.manage && !space.archived;
  if (!ai && !manage) return null;
  if (!ai)
    return (
      <section className="ds-stack ds-context" data-testid="discovery-ai">
        <h3>{t("settings")}</h3>
        <p>{t(`off.${ai_reason}`)}</p>
        {configure && (
          <Link to="/settings/ai" className="ds-link ds-fit">
            {t("settings.open")}
          </Link>
        )}
      </section>
    );
  const store = (v: { reading: boolean; limit: number }) => {
    want(v.reading);
    save.mutate({ action: "assistant", consent: v.reading, assistant: v }, { onSuccess: () => setLimit(undefined) });
  };
  const usd = (n: number) => fmtCurrency(n, "USD");
  const value = Number(limit);
  return (
    <details className="ds-stack ds-context" data-testid="discovery-ai">
      <summary>{t("settings")}</summary>
      <p>{t("spent", { spent: usd(assistant.spent), limit: usd(assistant.limit) })}</p>
      {!manage && assistant.reading && <p>{t("auto.on", { name: assistant.reader })}</p>}
      {manage && (
        <>
          {assistant.can_read && (
            <label className="ds-check">
              <input
                type="checkbox"
                checked={save.isPending ? wanted : assistant.reading}
                disabled={save.busy}
                onChange={(ev) => store({ reading: ev.target.checked, limit: assistant.limit })}
              />
              <span>
                {t("auto")}
                <small>{t("auto.hint")}</small>
              </span>
            </label>
          )}
          <form
            className="dn-line"
            onSubmit={(ev) => {
              ev.preventDefault();
              store({ reading: assistant.reading, limit: value });
            }}
          >
            <label>
              {t("limit")}
              <input
                className="field"
                type="number"
                min={0}
                max={10000}
                step={1}
                value={limit ?? String(assistant.limit)}
                onChange={(ev) => setLimit(ev.target.value)}
              />
            </label>
            {limit !== undefined && (
              <button className="btn ds-end" disabled={save.busy || !limit || value < 0 || value > 10000}>
                {tr("save")}
              </button>
            )}
          </form>
          <SaveError error={save.error} />
        </>
      )}
    </details>
  );
}
