// Etichetta «Riservata» per l'intestazione della scheda e segno negli elenchi (docs/confidentiality.md).
// File a sé, senza dipendenze dalle pagine, perché lo usa anche ui.tsx.
import { useT } from "../i18n/react";

/** Lucchetto: segno grafico, il testo è sempre accanto o nel nome accessibile. */
function Lock({ size = 12 }: { size?: number }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      className="shrink-0"
    >
      <rect x="3" y="7" width="10" height="7" />
      <path d="M5 7V5a3 3 0 0 1 6 0v2" />
    </svg>
  );
}

/** Etichetta ben visibile nell'intestazione della scheda. */
export function ConfidentialLabel() {
  const t = useT();
  return (
    <span
      className="inline-flex items-center gap-1.5 self-start border border-flag px-1.5 py-px text-[12px] font-semibold text-flag"
      title={t("confidentiality.headerHint")}
    >
      <Lock />
      {t("confidentiality.label")}
    </span>
  );
}

/** Segno piccolo accanto al titolo negli elenchi. */
export function ConfidentialMark() {
  const t = useT();
  return (
    <span
      className="ml-2 inline-flex items-center gap-1 align-middle text-[11.5px] font-semibold text-flag"
      title={t("confidentiality.listMark")}
    >
      <Lock size={11} />
      <span>{t("confidentiality.label")}</span>
    </span>
  );
}
