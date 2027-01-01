// Budget a tranche (internal/modules/projects/numbers/tranche.go). Nella scheda dei work package del progetto, accanto ai
// conti delle parti: quanto del budget approvato è sbloccato, l'elenco delle tranche e, per chi governa il budget,
// il modulo «Sblocca una tranche». Il blocco c'è solo se l'organizzazione ha scelto il budget a tranche, se chi
// guarda vede gli importi del progetto e se il progetto ha un budget approvato. Chi può cosa lo dice il server.
import { MoneyInput } from "../../components/MoneyInput";
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact, parseAmount } from "../../lib/money";
import { useT } from "../../i18n/react";
import { projectKeys } from "../../api/projectsApi";
import { BeforeRelease } from "./PlanMoneyLine";
import { trancheApi, trancheKeys, type Tranches } from "../../api/trancheApi";

export function UnlockedBudget({ refKey }: { refKey: string }) {
  const t = useT();
  const q = useQuery({ queryKey: trancheKeys.of(refKey), queryFn: () => trancheApi.get(refKey) });
  const d: Tranches | undefined = q.data;
  if (q.error) return <ErrorNote error={q.error} />;
  if (!d || !d.enabled || !d.can_see || d.approved_cents == null) return null;
  const cur = d.currency;
  const m = (c: number) => moneyExact(c, cur);
  const toUnlock = d.approved_cents - d.unlocked_cents;
  const toAssign = d.unlocked_cents - d.assigned_cents;
  const cell = "border-b border-hair px-2 py-2 align-top";
  const head = "label border-b-2 border-rule px-2 py-2 text-left font-semibold text-muted";
  return (
    <section className="flex flex-col gap-2" aria-label={t("projects.tranche.title")} data-testid="budget-sbloccato">
      <SectionTitle>{t("projects.tranche.title")}</SectionTitle>
      <p className="m-0 max-w-3xl" data-testid="budget-sbloccato-somma">
        <span className="tabular font-semibold">
          {t("projects.tranche.summary", { unlocked: m(d.unlocked_cents), approved: m(d.approved_cents) })}
        </span>{" "}
        {toUnlock <= 0 && <span className="text-muted">{t("projects.tranche.allUnlocked")}</span>}
      </p>
      {d.spent_cents > d.unlocked_cents && (
        <p className="m-0 max-w-3xl text-flag" data-testid="speso-oltre-sbloccato">
          {t("planMoney.beyondUnlocked", { spent: m(d.spent_cents) })}
        </p>
      )}
      {d.assigned_cents > 0 && (
        <p className={`m-0 max-w-3xl text-[12.5px] ${toAssign < 0 ? "text-flag" : "text-muted"}`}>
          {toAssign < 0
            ? t("projects.tranche.assignedOver", { assigned: m(d.assigned_cents) })
            : t("projects.tranche.assigned", { assigned: m(d.assigned_cents), room: m(toAssign) })}
        </p>
      )}
      {d.tranches.length === 0 && (
        <p className="m-0 max-w-3xl text-muted" data-testid="tranche-nessuna">
          {t("projects.tranche.none")}
        </p>
      )}
      {d.tranches.length > 0 && (
        <>
          <div className="hidden min-w-0 md:block">
            <table
              className="w-full border-collapse text-[13px]"
              aria-label={t("projects.tranche.list")}
              data-testid="tranche-elenco"
            >
              <thead>
                <tr>
                  <th className={`${head} w-28`}>{t("projects.tranche.col.date")}</th>
                  <th className={`${head} w-36 text-right`}>{t("projects.tranche.col.amount")}</th>
                  <th className={`${head} w-48`}>{t("projects.tranche.col.by")}</th>
                  <th className={head}>{t("projects.tranche.col.note")}</th>
                </tr>
              </thead>
              <tbody>
                {d.tranches.map((x) => (
                  <tr key={x.id}>
                    <td className={`${cell} tabular`}>{date(x.at)}</td>
                    <td className={`${cell} tabular text-right`}>{m(x.amount_cents)}</td>
                    <td className={cell}>{x.by ?? "—"}</td>
                    <td className={`${cell} break-words`}>{x.note || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <ul className="m-0 flex list-none flex-col p-0 md:hidden" aria-label={t("projects.tranche.list")}>
            {d.tranches.map((x) => (
              <li key={x.id} className="flex min-w-0 flex-col gap-0.5 border-b border-hair py-2.5">
                <span className="tabular font-semibold">{m(x.amount_cents)}</span>
                <span className="text-[12.5px] text-muted">
                  {date(x.at)}
                  {x.by ? ` · ${x.by}` : ""}
                </span>
                {x.note && <span className="break-words text-[12.5px]">{x.note}</span>}
              </li>
            ))}
          </ul>
        </>
      )}
      {d.can_unlock && toUnlock > 0 && <BeforeRelease check={d.check} currency={cur} />}
      {d.can_unlock && toUnlock > 0 && <UnlockForm refKey={refKey} room={m(toUnlock)} />}
      {!d.can_unlock && toUnlock > 0 && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">
          {t(d.calendar ? "projects.tranche.calendar" : "projects.tranche.who")}
        </p>
      )}
    </section>
  );
}

/** «Sblocca una tranche»: importo in euro e nota. Solo per chi governa il budget. */
function UnlockForm({ refKey, room }: { refKey: string; room: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [amount, setAmount] = useState("");
  const [note, setNote] = useState("");
  const cents = parseAmount(amount) ?? 0;
  const valid = cents > 0;
  const unlock = useMutation({
    mutationFn: () => trancheApi.unlock(refKey, cents, note.trim()),
    onSuccess: async (x) => {
      setAmount("");
      setNote("");
      qc.setQueryData(trancheKeys.of(refKey), x);
      await Promise.all([
        qc.invalidateQueries({ queryKey: projectKeys.parts(refKey) }),
        qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) }),
      ]);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (valid && !unlock.isPending) unlock.mutate();
  };
  return (
    <form
      onSubmit={submit}
      className="mt-1 flex max-w-3xl flex-col gap-2"
      aria-label={t("projects.tranche.form.title")}
      data-testid="tranche-modulo"
    >
      <span className="font-semibold">{t("projects.tranche.form.title")}</span>
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex flex-col gap-1">
          <span className="text-[12.5px] text-muted">
            {t("projects.tranche.form.amount")} ({t("projects.parte.money.unit")})
          </span>
          <MoneyInput
            className="w-40"
            value={amount}
            disabled={unlock.isPending}
            onValue={(text) => {
              unlock.reset();
              setAmount(text);
            }}
          />
        </label>
        <label className="flex min-w-0 flex-1 basis-full flex-col gap-1 sm:basis-64">
          <span className="text-[12.5px] text-muted">{t("projects.tranche.form.note")}</span>
          <input
            className="field w-full"
            value={note}
            maxLength={500}
            disabled={unlock.isPending}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
        <button className="btn btn-primary touch-44" disabled={!valid || unlock.isPending}>
          {t("projects.tranche.form.submit")}
        </button>
      </div>
      <p className="m-0 text-[12.5px] text-muted">
        {t("projects.tranche.form.room", { room })} {t("projects.tranche.form.noteHelp")}
      </p>
      {unlock.isSuccess && (
        <p role="status" className="m-0 text-[12.5px] font-semibold text-ok">
          {t("projects.tranche.form.done")}
        </p>
      )}
      <ErrorNote error={unlock.error} />
    </form>
  );
}

/** L'errore del salvataggio della quota di una parte, accanto al campo in cui la si scrive. */
export function QuotaError({ error }: { error: unknown }) {
  const t = useT();
  if (!error) return null;
  return (
    <p role="alert" className="m-0 mt-1.5 max-w-xl text-[12.5px] text-danger" data-testid="parte-quota-errore">
      <span className="font-semibold">{t("common.errorLabel")}: </span>
      {error instanceof ApiError ? error.message : t("errors.network")}
    </p>
  );
}
