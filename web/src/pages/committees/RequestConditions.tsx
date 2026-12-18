// Le condizioni di un'approvazione nella scheda della richiesta: chi le deve
// soddisfare, entro quando, e il pulsante per segnarle come soddisfatte. Chi ha deciso (o il PMO) cambia
// responsabile e scadenza.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect } from "../../select";
import { ErrorNote } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { comitatiApi, type Condition } from "../../committeesApi";

/** Le condizioni della richiesta di approvazione requestId; niente se non ce ne sono. */
export function RequestConditions({ elementKey, requestId }: { elementKey: string; requestId: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["approval-conditions", elementKey],
    queryFn: () => comitatiApi.conditions(elementKey),
  });
  const items = (q.data?.items ?? []).filter((c) => c.request_id === requestId);
  if (items.length === 0) return null;
  const met = items.filter((c) => c.status === "met").length;
  return (
    <section
      className="flex flex-col gap-1.5 pl-4 md:pl-7"
      aria-label={t("committees.condizioni.elenco")}
      data-testid="condizioni-richiesta"
    >
      <h4 className="m-0 flex flex-wrap items-baseline gap-2 text-[13px] font-semibold">
        {t("committees.condizioni.elenco")}
        <span className="font-normal text-muted">
          {t("committees.condizioni.conteggio", { count: items.length, met })}
        </span>
      </h4>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((c) => (
          <Entry key={c.id} c={c} elementKey={elementKey} />
        ))}
      </ul>
    </section>
  );
}

function Entry({ c, elementKey }: { c: Condition; elementKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"" | "met" | "edit">("");
  const [note, setNote] = useState("");
  const [owner, setOwner] = useState(c.owner_id ?? "");
  const [due, setDue] = useState(c.due ?? "");
  const done = () => {
    setMode("");
    setNote("");
    void qc.invalidateQueries({ queryKey: ["approval-conditions", elementKey] });
    void qc.invalidateQueries({ queryKey: ["todo"] });
  };
  const meet = useMutation({ mutationFn: () => comitatiApi.meet(c.id, note), onSuccess: done });
  const reopen = useMutation({ mutationFn: () => comitatiApi.reopen(c.id), onSuccess: done });
  const save = useMutation({
    mutationFn: () =>
      comitatiApi.updateCondition(c.id, { ...(owner && owner !== c.owner_id ? { owner_id: owner } : {}), due }),
    onSuccess: done,
  });
  const isMet = c.status === "met";
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2" data-testid="condizione">
      <div className="flex items-start gap-2.5">
        <span
          className={`mt-0.5 flex size-[18px] shrink-0 items-center justify-center border-[1.5px] text-[11px] font-bold ${isMet ? "border-ok text-ok" : c.late ? "border-danger text-danger" : "border-muted text-muted"}`}
          aria-hidden="true"
        >
          {isMet ? "✓" : c.ordinal}
        </span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className={`break-words ${isMet ? "text-muted line-through" : ""}`}>{c.text}</span>
          <span className="flex flex-wrap gap-x-2.5 text-[12px] text-muted">
            <span>
              {c.owner ? t("committees.condizioni.di", { name: c.owner }) : t("committees.condizioni.nessuno")}
            </span>
            {c.due && !isMet && (
              <span className={c.late ? "font-semibold text-danger" : ""}>
                {c.late
                  ? t("committees.condizioni.scaduta", { date: fmtDate(c.due) })
                  : t("committees.condizioni.entro", { date: fmtDate(c.due) })}
              </span>
            )}
            {isMet && c.met_at && (
              <span className="text-ok">
                {t("committees.condizioni.soddisfatta", { by: c.met_by ?? "—", when: fmtDate(c.met_at) })}
              </span>
            )}
          </span>
          {isMet && c.met_note && <span className="text-[12px] break-words text-muted">«{c.met_note}»</span>}
        </span>
      </div>
      {mode === "" && (c.can_meet || c.can_edit) && (
        <div className="flex flex-wrap gap-2 pl-7">
          {!isMet && c.can_meet && (
            <button type="button" className="btn touch-44 py-1" onClick={() => setMode("met")}>
              {t("committees.condizioni.segna")}
            </button>
          )}
          {isMet && c.can_meet && (
            <button
              type="button"
              className="btn touch-44 py-1"
              disabled={reopen.isPending}
              onClick={() => reopen.mutate()}
            >
              {t("committees.condizioni.riapri")}
            </button>
          )}
          {!isMet && c.can_edit && (
            <button
              type="button"
              className="touch-44 inline-flex items-center text-[12.5px] text-accent underline"
              onClick={() => setMode("edit")}
            >
              {t("committees.condizioni.cambia")}
            </button>
          )}
        </div>
      )}
      {mode === "met" && (
        <form
          className="flex flex-col gap-2 pl-7"
          onSubmit={(e) => {
            e.preventDefault();
            meet.mutate();
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("committees.condizioni.nota")}</span>
            <textarea
              className="field min-h-14"
              value={note}
              maxLength={2000}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary touch-44" disabled={meet.isPending}>
              {t("committees.condizioni.conferma")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setMode("")}>
              {t("committees.condizioni.lasciaAperta")}
            </button>
          </div>
        </form>
      )}
      {mode === "edit" && (
        <form
          className="flex flex-wrap items-end gap-2 pl-7"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <label className="flex min-w-48 flex-1 flex-col gap-1 text-[12.5px]">
            <span className="text-muted">{t("committees.condizioni.responsabile")}</span>
            <EntitySelect
              kind="member"
              className="field py-1"
              value={owner}
              hints={c.owner_id && c.owner ? { [c.owner_id]: c.owner } : undefined}
              onChange={(v) => setOwner(v)}
            />
          </label>
          <label className="flex flex-col gap-1 text-[12.5px]">
            <span className="text-muted">{t("committees.condizioni.scadenza")}</span>
            <input className="field py-1" type="date" value={due} onChange={(e) => setDue(e.target.value)} />
          </label>
          <button className="btn btn-primary touch-44" disabled={save.isPending}>
            {t("committees.condizioni.salva")}
          </button>
          <button type="button" className="btn touch-44" onClick={() => setMode("")}>
            {t("committees.condizioni.lascia")}
          </button>
        </form>
      )}
      <ErrorNote error={meet.error ?? reopen.error ?? save.error} />
    </li>
  );
}
