// La board senza niente da mostrare perché un filtro nasconde tutto: non è lo stesso che non avere lavoro.
import { EmptyState } from "../../components/emptyState";
import { useT } from "../../i18n/react";

export function FilteredEmpty({ onClear }: { onClear: () => void }) {
  const t = useT();
  return (
    <EmptyState
      title={t("work.filtered.none")}
      text={t("work.filtered.text")}
      action={
        <button type="button" className="btn" onClick={onClear}>
          {t("work.filtered.clear")}
        </button>
      }
    />
  );
}
