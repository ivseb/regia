import { useT } from "../../i18n/react";

/** Sopra una mappa rimasta vuota: dice che sono i filtri e li toglie. */
export function NothingShown({ text, onClear }: { text: string; onClear: () => void }) {
  const t = useT();
  return (
    <div
      role="status"
      data-testid="map-none-shown"
      className="absolute inset-x-4 top-1/3 z-10 mx-auto flex w-fit max-w-full flex-col items-center gap-3 border border-hair bg-bg p-4 text-center"
    >
      <p className="m-0">{text}</p>
      <button type="button" className="btn" onClick={onClear}>
        {t("ea.landscape.filtersOff")}
      </button>
    </div>
  );
}
