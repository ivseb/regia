// «Dati» di un'applicazione come scelta guidata (verifica di usabilità, G32): personali, particolari,
// giudiziari, finanziari, credenziali, nessuno. Finanziari e credenziali contano come dati personali
// per la privacy, salvo la casella «solo dati aziendali, non di persone» (chiave «aziendali», quinta
// ondata). Il valore è l'elenco delle chiavi separate da ", ",
// come lo salva il server (internal/modules/architecture/datakinds.go). Serve alla scheda
// dell'applicazione (ApplicationFacts.tsx) e alla creazione nel catalogo (Architecture.tsx).
import type { Application } from "../api";
import { tr, type Key } from "../i18n/core";
import { useT } from "../i18n/react";

export const DATA_KINDS = [
  "personali",
  "particolari",
  "giudiziari",
  "finanziari",
  "credenziali",
  "aziendali",
  "nessuno",
] as const;
export type DataKind = (typeof DATA_KINDS)[number];

/** Le caselle dei tipi; «aziendali» è una precisazione di finanziari e credenziali, a parte. */
const KIND_BOXES = DATA_KINDS.filter((k) => k !== "aziendali");

/** «Solo aziendali» ha senso solo con dati finanziari o credenziali. */
export const companyOnlyApplies = (kinds: readonly string[]) =>
  kinds.includes("finanziari") || kinds.includes("credenziali");

/** Valore salvato → chiavi riconosciute (le altre parole si ignorano). */
export function parseKinds(value: string | null | undefined): DataKind[] {
  const parts = (value ?? "").split(/[,|;/+]/).map((p) => p.trim().toLowerCase());
  return DATA_KINDS.filter((k) => parts.includes(k));
}

/** Chiavi → valore da salvare, nell'ordine fisso; «nessuno» da solo. */
export function joinKinds(kinds: readonly string[]): string {
  if (kinds.includes("nessuno")) return "nessuno";
  return DATA_KINDS.filter((k) => kinds.includes(k)).join(", ");
}

/** Scelta di una casella: «nessuno» toglie gli altri, un altro tipo toglie «nessuno». */
export function toggleKind(kinds: readonly string[], k: DataKind, on: boolean): DataKind[] {
  const cur = parseKinds(joinKinds(kinds));
  if (!on) {
    const rest = cur.filter((x) => x !== k);
    return companyOnlyApplies(rest) ? rest : rest.filter((x) => x !== "aziendali");
  }
  if (k === "nessuno") return ["nessuno"];
  return [...cur.filter((x) => x !== "nessuno"), k];
}

export const kindLabel = (k: string) => tr(`applicazione.data.${k}` as Key);

/** Il valore da mostrare: i nomi dei tipi; un testo libero di prima con l'invito a rivederlo. */
export function dataText(app: Pick<Application, "data_classification" | "data_kinds" | "data_guided">): string {
  const raw = app.data_classification?.trim() ?? "";
  if (!raw) return tr("applicazione.dataNone");
  if (app.data_guided === false) return tr("applicazione.dataToReview", { value: raw });
  const kinds = app.data_kinds ?? parseKinds(raw);
  return kinds.map(kindLabel).join(", ") || raw;
}

/** Caselle dei tipi di dati, con una riga di spiegazione per ciascuno. */
export function DataKindsPicker({
  value,
  onChange,
  disabled,
  compact,
}: {
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
  compact?: boolean;
}) {
  const t = useT();
  const kinds = parseKinds(value);
  return (
    <fieldset
      className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0"
      disabled={disabled}
      data-testid="dati-applicazione"
    >
      <legend className="label mb-1 p-0">{t("applicazione.data.legend")}</legend>
      {!compact && <p className="m-0 mb-1 text-[12.5px] text-muted">{t("applicazione.data.hint")}</p>}
      <div className={compact ? "flex flex-wrap gap-x-4 gap-y-1" : "grid grid-cols-1 gap-x-4 gap-y-1 sm:grid-cols-2"}>
        {KIND_BOXES.map((k) => (
          <label key={k} className="flex items-baseline gap-2 text-[13px]">
            <input
              type="checkbox"
              checked={kinds.includes(k)}
              onChange={(e) => onChange(joinKinds(toggleKind(kinds, k, e.target.checked)))}
            />
            <span>
              <span className="font-medium">{kindLabel(k)}</span>
              {!compact && <span className="text-muted"> · {t(`applicazione.data.${k}.hint` as Key)}</span>}
            </span>
          </label>
        ))}
      </div>
      {companyOnlyApplies(kinds) && (
        <label className="mt-1 flex items-baseline gap-2 text-[13px]" data-testid="dati-solo-aziendali">
          <input
            type="checkbox"
            checked={kinds.includes("aziendali")}
            onChange={(e) => onChange(joinKinds(toggleKind(kinds, "aziendali", e.target.checked)))}
          />
          <span>
            <span className="font-medium">{t("applicazione.data.aziendali.box")}</span>
            {!compact && <span className="text-muted"> · {t("applicazione.data.aziendali.hint")}</span>}
          </span>
        </label>
      )}
    </fieldset>
  );
}
