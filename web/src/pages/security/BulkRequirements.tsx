// Azioni in blocco sui requisiti: accettarli tutti, segnarli come realizzati, verificare tutti quelli pronti. Un'azione
// si propone solo se chi guarda ha qualcosa da fare. Aprendola si legge subito che cosa succede e che cosa resta fuori,
// con il motivo; poi si conferma.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { sectestApi, type BulkActionKind, type BulkResult } from "../../api/sectestApi";

type Column = { impact_key: string; application: string };

const ACTIONS: BulkActionKind[] = ["accept", "verify", "ready"];

export function BulkRequirements({
  refKey,
  columns,
  withRequests = false,
}: {
  refKey: string;
  columns: Column[];
  /** Su un progetto: anche i requisiti rimasti sulle richieste da cui è nato. */
  withRequests?: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [action, setAction] = useState<BulkActionKind | null>(null);
  const [application, setApplication] = useState("");
  const [note, setNote] = useState("");
  const [link, setLink] = useState("");
  const counts = useQuery({
    queryKey: ["requirements", "bulk", refKey, withRequests],
    queryFn: () => sectestApi.bulkCounts(refKey, withRequests),
  });
  // Con le richieste la stessa applicazione compare due volte, come impatto e come parte del progetto: si sceglie una volta.
  const applications = [...new Set(columns.map((c) => c.application))];
  const body = (kind: BulkActionKind, app: string, dry: boolean) => ({
    action: kind,
    filter: {
      with_requests: withRequests,
      work_packages: app ? columns.filter((c) => c.application === app).map((c) => c.impact_key) : undefined,
    },
    dry_run: dry,
  });
  const preview = useMutation({
    mutationFn: ({ kind, app }: { kind: BulkActionKind; app: string }) =>
      sectestApi.bulk(refKey, body(kind, app, true)),
  });
  const run = useMutation({
    mutationFn: (kind: BulkActionKind) =>
      sectestApi.bulk(refKey, {
        ...body(kind, application, false),
        note: note.trim() || undefined,
        link: kind === "verify" ? link.trim() || undefined : undefined,
      }),
    onSuccess: () => {
      setAction(null);
      void qc.invalidateQueries({ queryKey: ["requirements"] });
      void qc.invalidateQueries({ queryKey: ["element"] });
      void qc.invalidateQueries({ queryKey: ["inbox"] });
    },
  });
  const open = (kind: BulkActionKind) => {
    setAction(kind);
    setApplication("");
    setNote("");
    setLink("");
    run.reset();
    preview.mutate({ kind, app: "" });
  };
  const available = ACTIONS.filter((a) => (counts.data?.[a] ?? 0) > 0);
  if (available.length === 0 && !action && !run.data) return null;
  return (
    <div className="flex flex-col gap-2" data-testid="requisiti-in-blocco">
      <div className="flex flex-wrap items-end gap-2">
        {available.map((a, i) => (
          <button
            key={a}
            type="button"
            className={`btn py-1 text-[12.5px] ${i === 0 && !action ? "btn-primary" : ""}`}
            aria-expanded={a === action}
            onClick={() => open(a)}
          >
            {t(`security.bulk.${a}`, { count: counts.data?.[a] ?? 0 })}
          </button>
        ))}
      </div>
      {!action && run.data && (
        <p role="status" className="m-0 text-[12.5px] text-muted">
          {run.data.message}
        </p>
      )}
      {action && (
        <form
          className="flex flex-col gap-3 border border-hair p-3"
          onSubmit={(e) => {
            e.preventDefault();
            run.mutate(action);
          }}
        >
          {applications.length > 1 && (
            <label className="flex max-w-sm flex-col gap-1">
              <span className="label">{t("security.f.applications")}</span>
              <Select
                className="field"
                value={application}
                onChange={(e) => {
                  setApplication(e.target.value);
                  preview.mutate({ kind: action, app: e.target.value });
                }}
              >
                <option value="">{t("security.all")}</option>
                {applications.map((a) => (
                  <option key={a} value={a}>
                    {a}
                  </option>
                ))}
              </Select>
            </label>
          )}
          {preview.data && <Preview r={preview.data} />}
          <label className="flex flex-col gap-1">
            <span className="label">{t(action === "verify" ? "security.bulk.checked" : "security.bulk.note")}</span>
            <textarea
              className="field min-h-[56px]"
              value={note}
              required={action === "verify"}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          {action === "verify" && (
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.bulk.link")}</span>
              <input className="field" type="url" value={link} onChange={(e) => setLink(e.target.value)} />
            </label>
          )}
          <ErrorNote error={run.error ?? preview.error} />
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary"
              disabled={
                run.isPending ||
                preview.isPending ||
                !preview.data?.done.length ||
                (action === "verify" && note.trim() === "")
              }
            >
              {t("security.bulk.confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setAction(null)}>
              {t("security.bulk.cancel")}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}

/** Che cosa succede confermando, e le righe che restano fuori con il motivo. */
function Preview({ r }: { r: BulkResult }) {
  const t = useT();
  return (
    <div role="status" className="flex flex-col gap-1">
      <p className="m-0 font-semibold">{r.message}</p>
      {r.skipped.length > 0 && (
        <details>
          <summary>{t("security.verify.skipped", { n: r.skipped.length })}</summary>
          <ul className="m-0 mt-1 list-none p-0 text-[13px]">
            {r.skipped.map((l) => (
              <li key={`${l.requirement} ${l.impact}`}>
                {l.requirement} {l.title}
                {l.application ? ` (${l.application})` : ""} · {l.detail}
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
