// SAL e deliverable in attesa di accettazione (verifica di usabilità, G23): un passo invece di cinque.
// La Panoramica del progetto li elenca con il collegamento al work package e la decisione in linea;
// «Da fare» usa la stessa decisione (SupplierDecide). Le API sono quelle del pannello del fornitore.
import { useState, type FormEvent, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { projectKeys, projectsApi } from "../../projectsApi";
import { dafareApi, type SupplierWaiting } from "../../dafareApi";
import { ErrorNote, ago, euro } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtNumber } from "../../i18n/format";

/** Accetta o respingi (con il motivo) un SAL o un deliverable. */
export function SupplierDecide({
  kind,
  id,
  itemKey,
  onDone,
}: {
  kind: "claim" | "deliverable";
  id: string;
  itemKey: string;
  onDone?: (msg: string) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [rejecting, setRejecting] = useState(false);
  const [note, setNote] = useState("");
  const decide = useMutation({
    mutationFn: (d: { outcome: "accepted" | "rejected"; note?: string }) =>
      kind === "claim" ? projectsApi.decideClaim(id, d) : projectsApi.decideDeliverable(id, d),
    onSuccess: (_r, d) => {
      setRejecting(false);
      setNote("");
      onDone?.(t(d.outcome === "accepted" ? "dafare.s.accepted" : "dafare.s.rejected", { key: itemKey }));
      for (const k of [["todo"], ["projects"], ["project-waiting"], ["notifications"]])
        void qc.invalidateQueries({ queryKey: k });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (note.trim() && !decide.isPending) decide.mutate({ outcome: "rejected", note: note.trim() });
  };
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t("dafare.s.group", { key: itemKey })} className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={decide.isPending}
          onClick={() => decide.mutate({ outcome: "accepted" })}
        >
          {t("dafare.s.accept")}
        </button>
        <button
          type="button"
          className="btn btn-quiet touch-44"
          aria-pressed={rejecting}
          onClick={() => setRejecting(!rejecting)}
        >
          {t("dafare.s.reject")}
        </button>
      </div>
      {rejecting && (
        <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
          <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
            <span className="label text-muted">{t("dafare.s.rejectReason")}</span>
            <input
              autoFocus
              className="field"
              value={note}
              maxLength={2000}
              required
              onChange={(e) => setNote(e.target.value)}
              onKeyDown={(e) => e.key === "Escape" && setRejecting(false)}
            />
          </label>
          <button className="btn btn-primary" disabled={!note.trim() || decide.isPending}>
            {t("dafare.s.send")}
          </button>
          <button type="button" className="btn btn-quiet" onClick={() => setRejecting(false)}>
            {t("dafare.s.cancel")}
          </button>
        </form>
      )}
      <ErrorNote error={decide.error} />
    </div>
  );
}

/** L'elenco della Panoramica: ogni voce con il work package, chi l'ha dichiarata e la decisione. */
export function WaitingList({ refKey, fallback }: { refKey: string; fallback: ReactNode }) {
  const t = useT();
  const qc = useQueryClient();
  const [msg, setMsg] = useState("");
  const q = useQuery({ queryKey: ["project-waiting", refKey], queryFn: () => dafareApi.supplierWaiting(refKey) });
  const items: SupplierWaiting[] = q.data?.items ?? [];
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return null;
  if (items.length === 0)
    return (
      <>
        {fallback}
        {msg && (
          <p className="m-0 text-[12.5px] text-ok" role="status">
            {msg}
          </p>
        )}
      </>
    );
  const decides = items.some((x) => x.can_decide);
  return (
    <div className="flex flex-col gap-1">
      <p className="m-0 text-[12.5px] text-muted">{decides ? t("dafare.s.ov.hint") : t("dafare.s.ov.readOnly")}</p>
      <p className="m-0 text-[12.5px] text-ok" role="status">
        {msg}
      </p>
      <ul className="m-0 list-none p-0" data-testid="panoramica-sal">
        {items.map((x) => (
          <li key={x.id} className="flex flex-col gap-1.5 border-b border-hair py-2">
            <span className="flex flex-wrap items-baseline gap-x-2">
              <span className="text-[12px] font-semibold text-flag">
                {t(x.kind === "claim" ? "dafare.s.kind.claim" : "dafare.s.kind.deliverable")}
              </span>
              <Link
                to="/e/$key"
                params={{ key: x.work_package.key }}
                className="font-semibold text-fg no-underline hover:underline"
              >
                {x.title}
              </Link>
            </span>
            <span className="text-[12.5px] text-muted">
              <Link to="/e/$key" params={{ key: x.work_package.key }} className="text-accent">
                {t("dafare.s.wp", { key: x.work_package.key, title: x.work_package.title })}
              </Link>
              {x.percent != null &&
                ` · ${t("dafare.s.percent", { percent: fmtNumber(x.percent, { maximumFractionDigits: 1 }) })}`}
              {x.amount_cents != null && ` · ${euro(x.amount_cents)}`}
              {x.by && ` · ${t("dafare.s.by", { name: x.by })}`} · {ago(x.since)}
            </span>
            {x.note && <span className="text-[12.5px] break-words text-muted">«{x.note}»</span>}
            {x.can_decide && (
              <SupplierDecide
                kind={x.kind}
                id={x.id}
                itemKey={x.key}
                onDone={(m) => {
                  setMsg(m);
                  void qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) });
                }}
              />
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
