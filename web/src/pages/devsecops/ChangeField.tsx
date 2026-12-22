// Il change di un rilascio pianificato (Releases.tsx, PlannedRelease.tsx, devsecops/AssetRelease.tsx):
// si sceglie fra i change di Regia (CHG-n); solo se il change vive in un altro sistema si scrive il numero.
// Il valore è l'id dell'elemento del change oppure il numero esterno: il server li distingue (devsecops/plans.go).
import { useState } from "react";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";

const isUUID = (v: string) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(v);

export function ChangeField({
  value,
  onChange,
  testId,
}: {
  value: string;
  onChange: (v: string) => void;
  testId?: string;
}) {
  const t = useT();
  const [esterno, setExternal] = useState(value !== "" && !isUUID(value));
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="label">{t("releases.fieldchange.etichetta")}</span>
      {esterno ? (
        <input
          className="field font-mono"
          maxLength={120}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={t("releases.fieldchange.outer_example")}
          aria-label={t("releases.fieldchange.esterno")}
          data-testid={testId}
        />
      ) : (
        <EntitySelect
          kind="element"
          types={["change"]}
          memory="rilascio-change"
          value={value}
          onChange={onChange}
          noneLabel={t("releases.fieldchange.nessuno")}
          placeholder={t("releases.fieldchange.cerca")}
          aria-label={t("releases.fieldchange.etichetta")}
          data-testid={testId}
        />
      )}
      <button
        type="button"
        className="self-start border-0 bg-transparent p-0 text-left text-[12px] text-muted underline"
        onClick={() => {
          setExternal(!esterno);
          onChange("");
        }}
      >
        {esterno ? t("releases.fieldchange.torna") : t("releases.fieldchange.other_system")}
      </button>
    </div>
  );
}
