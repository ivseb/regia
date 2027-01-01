import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type AllocationNode } from "../../api";
import { fundsApi, type Fund, type FundInput, type Named, type PeriodFunds } from "../../api/fundsApi";
import { MoneyInput } from "../../components/MoneyInput";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { amountText, parseAmount } from "../../lib/money";
import type { AreaTexts } from "./areas-model";
import { Field, mny } from "./budget-ui";
import { MoveMoney } from "./MoveMoney";

/** Ciò che cambia quando cambia un fondo: le aree, i budget delle richieste, la gara e le cose da fare. */
export function useFundsChanged() {
  const qc = useQueryClient();
  return () => {
    for (const k of ["budget", "finance", "ranking", "campagne", "todo", "todo-count"])
      qc.invalidateQueries({ queryKey: [k] });
  };
}

/** «Fondi per i progetti»: i soldi di nessun reparto. Con `texts` gli importi si scrivono insieme a quelli delle aree. */
export function Funds({
  data,
  cur,
  texts,
  onTexts,
  nodes,
}: {
  data: PeriodFunds;
  cur: string;
  /** Le aree dell'anno in corso: da lì si portano altri soldi nel fondo. */
  nodes?: AllocationNode[];
  texts?: AreaTexts;
  onTexts?: (changed: AreaTexts) => void;
}) {
  const t = useT();
  const [creating, setCreating] = useState(false);
  if (data.funds.length === 0 && !data.can_manage) return null;
  return (
    <section className="flex max-w-4xl flex-col gap-3" data-testid="fondi">
      <SectionTitle>{t("budgetFunds.title")}</SectionTitle>
      <p className="m-0 max-w-[75ch] text-muted">
        {t(data.funds.length ? "budgetFunds.help" : creating ? "budgetFunds.help" : "budgetFunds.none")}
      </p>
      {data.funds.map((f) => (
        <FundCard key={f.id} fund={f} data={data} cur={cur} text={texts?.[f.id]} onText={onTexts} nodes={nodes} />
      ))}
      {creating ? (
        <FundForm bodies={data.bodies} onClose={() => setCreating(false)} />
      ) : (
        data.can_manage && (
          <button type="button" className="btn self-start" onClick={() => setCreating(true)}>
            {t("budgetFunds.create")}
          </button>
        )
      )}
    </section>
  );
}

function FundCard({
  fund,
  data,
  cur,
  text,
  onText,
  nodes,
}: {
  fund: Fund;
  data: PeriodFunds;
  cur: string;
  text?: string;
  onText?: (changed: AreaTexts) => void;
  nodes?: AllocationNode[];
}) {
  const t = useT();
  const [edit, setEdit] = useState(false);
  const [moving, setMoving] = useState(false);
  const changed = useFundsChanged();
  const remove = useMutation({ mutationFn: () => fundsApi.remove(fund.id), onSuccess: changed });
  const amount = onText ? (parseAmount(text ?? "") ?? 0) : fund.amount_cents;
  if (edit) return <FundForm fund={fund} bodies={data.bodies} onClose={() => setEdit(false)} />;
  return (
    <div className="flex flex-col gap-2 bg-side px-4 py-3" data-fund={fund.name}>
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <h4 className="m-0 text-[16px] font-bold">{fund.name}</h4>
        {onText ? (
          <span className="inline-flex flex-col items-end">
            <MoneyInput
              className="w-32 sm:w-40"
              aria-label={t("budgetAreas.amountOf", { area: fund.name })}
              placeholder="0"
              value={text ?? ""}
              onValue={(v) => onText({ [fund.id]: v })}
            />
          </span>
        ) : (
          <strong className="text-[17px] tabular">{mny(fund.amount_cents, cur)}</strong>
        )}
      </div>
      <p className="m-0 text-[13.5px]">
        {fund.body ? t("budgetFunds.decides", { who: fund.body.name }) : t("budgetFunds.decidesRules")}
        {fund.owner && ` · ${t("budgetFunds.follows", { who: fund.owner.name })}`}
      </p>
      <p className="m-0 text-[13.5px]">
        {fund.propose_over_cents
          ? t("budgetFunds.over", { amount: mny(fund.propose_over_cents, cur) })
          : t("budgetFunds.always")}
      </p>
      <NewRace fund={fund} amount={amount} cur={cur} canManage={data.can_manage} />
      {data.can_manage && (
        <div className="flex flex-wrap gap-x-5">
          {nodes && (
            <button
              type="button"
              className="text-accent underline max-md:min-h-11"
              aria-expanded={moving}
              onClick={() => setMoving(!moving)}
            >
              {t("budgetAreas.move.title")}
            </button>
          )}
          <button type="button" className="text-accent underline max-md:min-h-11" onClick={() => setEdit(true)}>
            {t("budgetFunds.change")}
          </button>
          {fund.kept ? (
            <span className="text-[13px] text-muted">{fund.kept}</span>
          ) : (
            <button
              type="button"
              className="text-accent underline max-md:min-h-11"
              disabled={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {t("budgetFunds.remove")}
            </button>
          )}
        </div>
      )}
      {moving && nodes && <MoveMoney fund={fund} nodes={nodes} cur={cur} finance />}
      <ErrorNote error={remove.error} />
    </div>
  );
}

/** Dal secondo anno: che cosa fare dell'avanzo del periodo prima e quanto resta per le richieste nuove. */
function NewRace({ fund, amount, cur, canManage }: { fund: Fund; amount: number; cur: string; canManage: boolean }) {
  const t = useT();
  const changed = useFundsChanged();
  const before = fund.previous;
  const keep = useMutation({
    mutationFn: (carry: boolean) => budgetApi.patchNode(before!.node_id, { end_policy: carry ? "carry" : "return" }),
    onSuccess: changed,
  });
  if (!before && !fund.promised_cents) return null;
  const carried = before?.carry ? before.left_cents : 0;
  const free = amount + carried - fund.promised_cents - fund.given_cents;
  const sums: [string, string][] = [[t("budgetFunds.sum.put"), mny(amount, cur)]];
  if (carried) sums.push([t("budgetFunds.sum.left", { period: before!.period }), `+ ${mny(carried, cur)}`]);
  if (fund.given_cents) sums.push([t("budgetFunds.sum.given"), `− ${mny(fund.given_cents, cur)}`]);
  if (fund.promised_cents) sums.push([t("budgetFunds.sum.promised"), `− ${mny(fund.promised_cents, cur)}`]);
  return (
    <div className="flex flex-col gap-3 border-t border-hair pt-3">
      {before && (
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0" disabled={!canManage || keep.isPending}>
          <legend className="p-0">
            {t("budgetFunds.left", { period: before.period, amount: mny(before.left_cents, cur) })}
          </legend>
          {[true, false].map((carry) => (
            <label key={String(carry)} className="flex min-h-9 items-center gap-2 max-md:min-h-11">
              <input
                type="radio"
                name={`left-${fund.id}`}
                checked={before.carry === carry}
                onChange={() => keep.mutate(carry)}
              />
              {t(carry ? "budgetFunds.left.carry" : "budgetFunds.left.return")}
            </label>
          ))}
          <ErrorNote error={keep.error} />
        </fieldset>
      )}
      <dl className="m-0 max-w-md" data-testid="gara-nuova">
        {sums.map(([label, value]) => (
          <div key={label} className="flex justify-between gap-4 border-b border-hair py-1.5">
            <dt>{label}</dt>
            <dd className="m-0 tabular">{value}</dd>
          </div>
        ))}
        <div className={`flex justify-between gap-4 py-1.5 font-bold ${free < 0 ? "text-danger" : ""}`}>
          <dt>{t(free < 0 ? "budgetFunds.sum.missing" : "budgetFunds.sum.free")}</dt>
          <dd className="m-0 tabular">{mny(Math.abs(free), cur)}</dd>
        </div>
      </dl>
    </div>
  );
}

/** Nome, chi lo segue, chi decide e da quanto si propone. Sta anche dentro il modulo degli importi: non è un modulo suo. */
function FundForm({ fund, bodies, onClose }: { fund?: Fund; bodies: Named[]; onClose: () => void }) {
  const t = useT();
  const changed = useFundsChanged();
  const [name, setName] = useState(fund?.name ?? t("budgetFunds.name.first"));
  const [owner, setOwner] = useState(fund?.owner?.id ?? "");
  const [body, setBody] = useState(fund?.body?.id ?? "");
  const [over, setOver] = useState(amountText(fund?.propose_over_cents));
  const input: FundInput = { name: name.trim(), owner_id: owner, body_id: body, propose_over_cents: parseAmount(over) };
  const save = useMutation({
    mutationFn: () => (fund ? fundsApi.update(fund.id, input) : fundsApi.create(input).then(() => undefined)),
    onSuccess: () => {
      changed();
      onClose();
    },
  });
  return (
    <div
      role="group"
      aria-label={fund?.name ?? t("budgetFunds.create")}
      className="flex flex-col gap-3 border-l-2 border-accent bg-side/50 px-4 py-3"
    >
      <Field label={t("budgetFunds.name")} className="max-w-md">
        <input className="field w-full" maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <div className="flex flex-wrap gap-x-6 gap-y-3">
        <Field label={t("budgetFunds.body")} className="w-full sm:w-72">
          <Select className="field w-full" value={body} onChange={(e) => setBody(e.target.value)}>
            <option value="">{t("budgetFunds.body.rules")}</option>
            {bodies.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budgetFunds.owner")} className="w-full sm:w-72">
          <EntitySelect
            kind="member"
            aria-label={t("budgetFunds.owner")}
            noneLabel={t("budgetFunds.owner.none")}
            hints={fund?.owner ? { [fund.owner.id]: fund.owner.name } : undefined}
            value={owner}
            onChange={(v) => setOwner(v as string)}
          />
        </Field>
      </div>
      <Field label={t("budgetFunds.threshold")} className="max-w-md">
        <MoneyInput className="w-40" placeholder={t("budgetFunds.threshold.all")} value={over} onValue={setOver} />
      </Field>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={save.isPending || !input.name || (over.trim() !== "" && input.propose_over_cents == null)}
          onClick={() => save.mutate()}
        >
          {t(fund ? "budgetFunds.save" : "budgetFunds.create")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("common.cancel")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </div>
  );
}
