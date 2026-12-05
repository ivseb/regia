// Stato vuoto delle pagine di lavoro dell'architettura: a cosa serve la pagina, cosa si sblocca
// compilandola e le due strade per cominciare (a mano o da CSV).
import type { ReactNode } from "react";
import { EmptyState } from "../../emptyState";
import { useT } from "../../i18n/react";
import { ImportBlock } from "./ImportBlock";

export function Starter({
  title,
  what,
  unlocks,
  canWrite,
  onAdd,
  addLabel,
  importKind,
  extra,
}: {
  title: string;
  what: string;
  unlocks: string;
  canWrite: boolean;
  onAdd?: () => void;
  addLabel?: string;
  importKind?: "capabilities" | "dependencies";
  extra?: ReactNode;
}) {
  const t = useT();
  return (
    <div className="min-w-0 max-w-full">
      <EmptyState
        title={title}
        text={
          <>
            {what}
            <span className="mt-1.5 block">
              <span className="font-semibold text-fg">
                {t("altro.eaordine.siSblocca")}
              </span>{" "}
              {unlocks}
            </span>
          </>
        }
        action={
          canWrite ? (
            <div className="mt-1 flex w-full min-w-0 flex-col items-start gap-3">
              {onAdd && (
                <button className="btn btn-primary" onClick={onAdd}>
                  {addLabel ?? t("altro.eaordine.aggiungiPrimaMano")}
                </button>
              )}
              {importKind && <ImportBlock kind={importKind} canWrite empty />}
              {extra}
            </div>
          ) : (
            <p className="m-0 text-[12.5px] text-muted">
              {t("altro.eaordine.chiediChiCura")}
            </p>
          )
        }
      />
    </div>
  );
}
