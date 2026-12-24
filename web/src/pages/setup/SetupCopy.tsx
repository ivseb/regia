// «Come un'altra mia organizzazione»: da quale copiare. La scelta compare solo se c'è un'organizzazione da cui si può.
import type { CopySource } from "../../api/setupApi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";

export function CopyFields({
  sources,
  value,
  onChange,
}: {
  sources: CopySource[];
  value: string;
  onChange: (v: string) => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-2" data-testid="avvio-copia-campi">
      <label className="flex max-w-md flex-col gap-1">
        <span className="label">{t("settings.avvio.copy.from")}</span>
        <Select value={value} onChange={(e) => onChange(e.target.value)} aria-label={t("settings.avvio.copy.from")}>
          {sources.map((o) => (
            <option key={o.tenant_id} value={o.tenant_id}>
              {o.name}
            </option>
          ))}
        </Select>
      </label>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("settings.avvio.copy.left")}</p>
    </div>
  );
}
