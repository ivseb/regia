// «Collega a una richiesta» sul change: nella certificazione del change e
// nella pagina del rilascio. Prima si faceva solo in Configurazione → DevSecOps scrivendo la chiave;
// ora lo fa chi lavora sulla richiesta (demand manager, PM, PMO) con il selettore delle richieste.
// Il server (devsecops/change_link.go) dice chi può (can_link_request) e lo ricontrolla al salvataggio.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { dsoApi } from "../../api/devsecopsApi";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { ErrorNote } from "../../components/ui";

type Props = {
  /** Numero del change (o un suo alias). */
  number: string;
  request: { key: string; title: string } | null;
  canLink: boolean;
  /** Il testo quando manca la richiesta (la certificazione ha il suo). */
  emptyText?: string;
  className?: string;
};

export function ChangeRequestLink({ number, request, canLink, emptyText, className }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [pick, setPick] = useState("");
  const save = useMutation({
    mutationFn: (req: string) => dsoApi.updateChange(number, { request: req }),
    onSuccess: () => {
      setEditing(false);
      setPick("");
      void qc.invalidateQueries({ queryKey: ["change"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
      void qc.invalidateQueries({ queryKey: ["release"] });
      void qc.invalidateQueries({ queryKey: ["devsecops"] });
    },
  });
  if (editing)
    return (
      <form
        className={`flex flex-wrap items-end gap-2 ${className ?? ""}`}
        data-testid="collega-change"
        onSubmit={(e) => {
          e.preventDefault();
          if (pick) save.mutate(pick);
        }}
      >
        <label className="flex min-w-[260px] flex-1 flex-col gap-1">
          <span className="label text-muted">{t("selectors.change.richiesta")}</span>
          <EntitySelect
            kind="element"
            types={["business_request"]}
            memory="change-richiesta"
            value={pick}
            onChange={setPick}
            placeholder={t("selectors.change.cerca")}
          />
        </label>
        <button className="btn btn-primary" disabled={!pick || save.isPending}>
          {t("selectors.change.collega")}
        </button>
        {request && (
          <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate("")}>
            {t("selectors.change.detach")}
          </button>
        )}
        <button type="button" className="btn" onClick={() => setEditing(false)}>
          {t("selectors.annulla")}
        </button>
        <span className="w-full text-[12px] text-muted">{t("selectors.change.aiuto")}</span>
        <ErrorNote error={save.error} />
      </form>
    );
  return (
    <p className={`m-0 min-w-0 break-words ${className ?? ""}`}>
      {request ? (
        <>
          <Link to="/e/$key" params={{ key: request.key }} className="font-mono">
            {request.key}
          </Link>{" "}
          {request.title}
        </>
      ) : (
        emptyText !== "" && <span className="text-muted">{emptyText ?? t("selectors.change.nessuna")}</span>
      )}
      {canLink && (
        <>
          {" "}
          <button
            type="button"
            className="touch-44 text-[12.5px] text-accent underline"
            onClick={() => setEditing(true)}
            data-testid="apri-collega-change"
          >
            {request ? t("selectors.change.cambia") : t("selectors.change.open")}
          </button>
        </>
      )}
    </p>
  );
}
