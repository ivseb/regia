import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { fundsApi, type Promised } from "../../api/fundsApi";
import { ConfidentialEntry } from "../../components/finance-ui";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Field, mny } from "./budget-ui";
import { useFundsChanged } from "./Funds";

/** «Già promessi»: i soldi che lavori partiti negli anni prima aspettano per quest'anno. Finanza li conferma o li toglie. */
export function Promises({ items, cur, canManage }: { items: Promised[]; cur: string; canManage: boolean }) {
  const t = useT();
  if (!items.length) return null;
  return (
    <section className="flex max-w-4xl flex-col gap-2" data-testid="gia-promessi">
      <SectionTitle>{t("budgetFunds.promises")}</SectionTitle>
      <p className="m-0 max-w-[75ch] text-muted">{t("budgetFunds.promises.help")}</p>
      <ul className="m-0 list-none p-0">
        {items.map((p) => (
          <PromiseRow key={p.id} p={p} cur={cur} canManage={canManage} />
        ))}
      </ul>
    </section>
  );
}

function PromiseRow({ p, cur, canManage }: { p: Promised; cur: string; canManage: boolean }) {
  const t = useT();
  const changed = useFundsChanged();
  const [removing, setRemoving] = useState(false);
  const [note, setNote] = useState("");
  const act = useMutation({
    mutationFn: (what: "confirm" | "unpromise" | "restore") =>
      what === "unpromise"
        ? fundsApi.unpromise(p.id, note.trim())
        : what === "confirm"
          ? fundsApi.confirm(p.id)
          : fundsApi.restore(p.id),
    onSuccess: () => {
      setRemoving(false);
      changed();
    },
  });
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-2" data-promise={p.title}>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <span className="flex min-w-0 flex-1 basis-60 flex-col">
          {p.key ? (
            <Link to="/e/$key" params={{ key: p.key }} className="font-semibold text-accent">
              {p.title}
            </Link>
          ) : (
            <ConfidentialEntry />
          )}
          <span className="text-[12.5px] text-muted">{t("budgetFunds.promises.payer", { payer: p.payer })}</span>
        </span>
        <strong className="tabular">{mny(p.amount_cents, cur)}</strong>
        {p.status === "confirmed" && (
          <span className="font-semibold text-ok">{t("budgetFunds.promises.confirmed")}</span>
        )}
        {p.status === "removed" && (
          <span className="font-semibold text-danger">{t("budgetFunds.promises.removed")}</span>
        )}
        {canManage && p.status === "removed" && (
          <button
            type="button"
            className="text-accent underline max-md:min-h-11"
            disabled={act.isPending}
            onClick={() => act.mutate("restore")}
          >
            {t("budgetFunds.promises.undo")}
          </button>
        )}
        {canManage && p.status === "promised" && !removing && (
          <span className="flex flex-wrap items-center gap-3">
            <button type="button" className="btn" disabled={act.isPending} onClick={() => act.mutate("confirm")}>
              {t("budgetFunds.promises.confirm")}
            </button>
            <button type="button" className="text-accent underline max-md:min-h-11" onClick={() => setRemoving(true)}>
              {t("budgetFunds.promises.remove")}
            </button>
          </span>
        )}
      </div>
      {p.status === "removed" && p.note && <p className="m-0 text-[13px]">{p.note}</p>}
      {removing && (
        <div className="flex flex-wrap items-end gap-3">
          <Field label={t("budgetFunds.promises.why")} className="min-w-0 flex-1 basis-72">
            <input className="field w-full" maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <button
            type="button"
            className="btn btn-primary"
            disabled={act.isPending}
            onClick={() => act.mutate("unpromise")}
          >
            {t("budgetFunds.promises.removeGo")}
          </button>
          <button type="button" className="btn" onClick={() => setRemoving(false)}>
            {t("common.cancel")}
          </button>
        </div>
      )}
      <ErrorNote error={act.error} />
    </li>
  );
}
