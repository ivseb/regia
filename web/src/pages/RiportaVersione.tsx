// «Riporta la vN in bozza» (docs/torna-versione.md): nello storico di un processo, una versione
// precedente si copia nella bozza. Prima si vede «Cosa cambia» rispetto alla versione pubblicata;
// con una bozza già aperta serve una conferma esplicita, perché la sostituisce. Non pubblica: la
// bozza si rivede e si pubblica come sempre.
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, processEditorApi, type ProcessInfo } from "../api";
import { ErrorNote, Loading } from "../ui";
import { useT } from "../i18n/react";
import { describeDiff, normalize } from "./processEditor/model";
import { esitoRipristino, type Esito } from "../casa/ripristino";

export function RiportaVersione({
  proc,
  number,
  onClose,
  onRestored,
}: {
  proc: ProcessInfo;
  number: number;
  onClose: () => void;
  onRestored: (esito: Esito) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const draft = proc.versions.find((v) => v.status === "draft");
  const cur = proc.versions.find((v) => v.status === "published");
  const [ok, setOk] = useState(false);
  const def = useQuery({
    queryKey: ["processVersion", proc.key, number],
    queryFn: () => api.processVersion(proc.key, number),
    staleTime: Infinity,
  });
  const meta = useQuery({
    queryKey: ["processMeta", proc.key],
    queryFn: () => processEditorApi.meta(proc.key),
    staleTime: 60_000,
  });
  const roleName = (k: string) => meta.data?.roles.find((r) => r.key === k)?.name ?? k;
  const changes = useMemo(
    () => (def.data && proc.current ? describeDiff(proc.current, normalize(def.data), { role: roleName }) : []),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [def.data, proc.current, meta.data],
  );
  const run = useMutation({
    mutationFn: () => api.restoreVersion(proc.key, number, !!draft),
    onSuccess: (p) => {
      qc.setQueryData(["process", proc.key], p);
      void qc.invalidateQueries({ queryKey: ["processes"] });
      void qc.invalidateQueries({ queryKey: ["config-audit"] });
      onRestored(esitoRipristino(p, t("configurazione.torna.processo.fatto", { version: number })));
    },
  });
  return (
    <section
      className="flex min-w-0 flex-col gap-3 border-l-2 border-accent pl-3"
      aria-label={t("configurazione.torna.processo.title", { version: number })}
      data-testid="riporta-versione"
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("configurazione.torna.processo.title", { version: number })}</h3>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        {t("configurazione.torna.processo.intro", { version: number })}
      </p>
      {def.isPending && <Loading className="m-0 text-[12.5px] text-muted" />}
      <ErrorNote error={def.error} />
      {def.data && (
        <div className="flex flex-col gap-1.5">
          <span className="label">
            {cur
              ? t("configurazione.torna.processo.cosaCambia", { current: cur.number })
              : t("configurazione.ripristino.cosaCambia")}
          </span>
          {!cur ? (
            <p className="m-0 text-[13px] text-muted">
              {t("configurazione.torna.processo.nessunaPubblicata", { version: number })}
            </p>
          ) : changes.length === 0 ? (
            <p className="m-0 text-[13px] text-muted">
              {t("configurazione.torna.processo.uguale", { version: number })}
            </p>
          ) : (
            <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5 text-[13px]" data-testid="riporta-cambi">
              {changes.map((c, i) => (
                <li key={i} className="[overflow-wrap:anywhere]">
                  {c}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      {draft && (
        <div className="flex flex-col gap-1.5">
          <p className="m-0 max-w-3xl text-[12.5px] text-flag" data-testid="riporta-sostituisce">
            {t("configurazione.torna.processo.sostituisce", { draft: draft.number, version: number })}
          </p>
          <label className="flex items-start gap-2 text-[13px]">
            <input type="checkbox" className="mt-1" checked={ok} onChange={(e) => setOk(e.target.checked)} />
            <span>{t("configurazione.torna.processo.confermaSostituzione")}</span>
          </label>
        </div>
      )}
      <ErrorNote error={run.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={!def.data || run.isPending || (!!draft && !ok)}
          onClick={() => run.mutate()}
          data-testid="riporta-conferma"
        >
          {t("configurazione.torna.processo.conferma")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("configurazione.torna.processo.annulla")}
        </button>
      </div>
    </section>
  );
}
