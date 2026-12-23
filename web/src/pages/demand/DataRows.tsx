// I dati della richiesta in lettura: ognuno con il suo valore e, se la fase lo blocca, il lucchetto o «Correggi»
// per chi lo può correggere sul posto.
import type { FieldLock } from "../../api/blocksApi";
import { CorrectButton, Lucchetto } from "../../components/Blocks";
import { useT } from "../../i18n/react";

export type DataRow = { id: string; name: string; value: string; locks: FieldLock[] };

export function DataRows({
  rows,
  elementKey,
  can,
  onCorrect,
}: {
  rows: DataRow[];
  elementKey: string;
  /** Chi guarda può correggere questo dato adesso. */
  can: (l: FieldLock) => boolean;
  onCorrect: (id: string) => void;
}) {
  const t = useT();
  return (
    <dl className="m-0 grid grid-cols-[minmax(140px,190px)_minmax(0,1fr)]">
      {rows.map((r) => {
        const lock = r.locks.find(can) ?? r.locks[0];
        const why = lock && t("blocks.motivo", { key: elementKey, phase: lock.phase, until: lock.until });
        return (
          <div key={r.id} className="contents" data-testid={`dato-${r.id}`}>
            <dt className="flex items-center border-b border-hair py-1.5 pr-3 text-muted">{r.name}</dt>
            <dd className="m-0 flex items-baseline gap-1.5 border-b border-hair py-1.5 font-medium tabular">
              <span>{r.value}</span>
              {lock &&
                (can(lock) ? (
                  <CorrectButton
                    lock={{ ...lock, name: r.name }}
                    elementKey={elementKey}
                    onClick={() => onCorrect(r.id)}
                  />
                ) : (
                  <span className="text-muted" title={why}>
                    <Lucchetto />
                    <span className="sr-only">{why}</span>
                  </span>
                ))}
            </dd>
          </div>
        );
      })}
    </dl>
  );
}
