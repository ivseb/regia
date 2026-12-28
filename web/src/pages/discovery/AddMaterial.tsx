import type { Desk } from "./model";
import { useN } from "./notebook";

/** I tre modi di aggiungere materiale, a portata di mano sopra l'elenco. */
export function AddMaterial({ d }: { d: Desk }) {
  const t = useN();
  if (!d.edit) return null;
  return (
    <div className="ds-flex" role="group" aria-label={t("addMaterial")}>
      {(["file", "meeting", "text"] as const).map((kind) => (
        <button key={kind} type="button" className="btn" onClick={() => d.add({ kind })}>
          {t(`add.${kind}`)}
        </button>
      ))}
    </div>
  );
}
