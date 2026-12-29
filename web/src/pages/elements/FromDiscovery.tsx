// Quali pezzi del documento di una Discovery compilano questo campo della richiesta. Ogni pezzo va a un campo solo: se due
// lo chiedono, vale il primo del modulo; ciò che nessun campo raccoglie resta nella descrizione.
import type { FieldSettings } from "../../api/fieldsApi";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";

const PIECES = [
  "why",
  "asked",
  "beyond",
  "inside",
  "outside",
  "apps",
  "areas",
  "settled",
  "times",
  "later",
  "goals",
] as const;

export function FromDiscovery({ s, onChange }: { s: FieldSettings; onChange: (s: FieldSettings) => void }) {
  const t = useT();
  const me = useMe();
  if (!moduleOn(me.data, "discovery")) return null;
  const on = s.from_discovery ?? [];
  const toggle = (k: string) => {
    const next = on.includes(k) ? on.filter((x) => x !== k) : [...on, k];
    onChange({ ...s, from_discovery: next.length > 0 ? next : undefined });
  };
  return (
    <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0" data-testid="campo-da-discovery">
      <legend className="label mb-1.5 p-0">{t("settings.fromDiscovery.title")}</legend>
      <span className="text-[12px] text-muted">{t("settings.fromDiscovery.hint")}</span>
      <div className="flex flex-wrap gap-x-4 gap-y-1.5">
        {PIECES.map((k) => (
          <label key={k} className="flex items-center gap-2">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={on.includes(k)}
              onChange={() => toggle(k)}
            />
            {t(`settings.fromDiscovery.${k}`)}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
