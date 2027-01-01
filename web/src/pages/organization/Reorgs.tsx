import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { reorgApi, type Reorg } from "../../api/reorgApi";
import { ErrorNote } from "../../components/ui";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import { errorText } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import { Link } from "@tanstack/react-router";
import { ReorgEditor } from "./ReorgEditor";
import { ReorgPreview } from "./ReorgPreview";

// Riorganizzazioni dell'albero: si preparano in bozza, si guarda chi guadagna e chi perde accesso, si
// programmano per una data. Il giro periodico le applica in quel giorno; con la data di oggi subito.
export function Reorgs() {
  const t = useT();
  const list = useQuery({ queryKey: ["reorgs"], queryFn: reorgApi.list });
  const [editing, setEditing] = useState<Reorg | "new" | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const items = list.data?.items ?? [];
  return (
    <>
      <PageHeader
        path={t("budget.org.path")}
        title={t("reorg.title")}
        aiuto={t("reorg.intro")}
        actions={
          <button className="btn btn-primary min-h-11" onClick={() => setEditing("new")}>
            {t("reorg.new")}
          </button>
        }
      />
      <div className="flex max-w-[1100px] flex-col gap-4 px-4 pb-10 md:px-7">
        <Link to="/settings/organization" className="self-start text-sm text-accent underline max-md:py-2.5">
          {t("organization.nav.back")}
        </Link>
        <ErrorNote error={list.error} />
        {items.length === 0 && !list.isLoading && <p className="text-sm text-muted">{t("reorg.none")}</p>}
        <ul className="grid gap-2">
          {items.map((r) => (
            <ReorgRow
              key={r.id}
              reorg={r}
              open={open === r.id}
              onToggle={() => setOpen(open === r.id ? null : r.id)}
              onEdit={() => setEditing(r)}
            />
          ))}
        </ul>
        {editing && (
          <ReorgEditor
            reorg={editing === "new" ? undefined : editing}
            onClose={() => setEditing(null)}
            onSaved={(id) => {
              setEditing(null);
              setOpen(id);
            }}
          />
        )}
      </div>
    </>
  );
}

function ReorgRow({
  reorg,
  open,
  onToggle,
  onEdit,
}: {
  reorg: Reorg;
  open: boolean;
  onToggle: () => void;
  onEdit: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: ["reorgs"] });
  const schedule = useMutation({ mutationFn: () => reorgApi.schedule(reorg.id), onSuccess: done });
  const cancel = useMutation({ mutationFn: () => reorgApi.cancel(reorg.id), onSuccess: done });
  const live = reorg.status === "draft" || reorg.status === "scheduled";
  return (
    <li className="rounded-lg border border-hair p-3">
      <button
        type="button"
        className="flex w-full flex-wrap items-baseline justify-between gap-2 text-left"
        aria-expanded={open}
        onClick={onToggle}
      >
        <span className="font-semibold">{reorg.title}</span>
        <span className="text-sm text-muted">
          {reorg.failure ? (
            <span className="font-semibold text-danger">{t("reorg.status.failed")}</span>
          ) : (
            t(`reorg.status.${reorg.status}`)
          )}{" "}
          · {fmtDate(reorg.effective_on)}
        </span>
      </button>
      {reorg.failure && (
        <p className="m-0 mt-1 text-sm" data-testid="reorg-failure">
          {t("reorg.failureWhy", { reason: errorText(reorg.failure.code, reorg.failure.detail).replace(/\.$/, "") })}
        </p>
      )}
      {open && (
        <div className="mt-3 grid gap-3">
          {reorg.note && <p className="text-sm">{reorg.note}</p>}
          <ul className="grid gap-1 text-sm">
            {reorg.moves.map((m) => (
              <li key={m.unit_id}>
                {m.close
                  ? t("reorg.moveClose", { unit: m.unit_name ?? "" })
                  : t("reorg.moveTo", { unit: m.unit_name ?? "", parent: m.new_parent_name || t("reorg.top") })}
              </li>
            ))}
          </ul>
          {reorg.status === "draft" && <ReorgPreview id={reorg.id} />}
          <ErrorNote error={schedule.error ?? cancel.error} />
          {live && (
            <div className="flex flex-wrap gap-2">
              {reorg.status === "draft" && (
                <>
                  <button
                    className="btn btn-primary min-h-11"
                    disabled={schedule.isPending}
                    onClick={() => schedule.mutate()}
                  >
                    {t("reorg.schedule")}
                  </button>
                  <button className="btn min-h-11" onClick={onEdit}>
                    {t("reorg.edit")}
                  </button>
                </>
              )}
              <button className="btn min-h-11" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
                {t("reorg.cancel")}
              </button>
            </div>
          )}
        </div>
      )}
    </li>
  );
}
