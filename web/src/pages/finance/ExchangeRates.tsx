import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { financeApi, type ExchangeRate } from "../../api";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { Field, Table, Td, Th, today } from "./finance-parts";
import { parseRate } from "./settings-model";

/** Le altre valute: finché non se ne usano c'è solo la frase che dice in quale si conta. */
export function ExchangeRates({ base, canWrite }: { base: string; canWrite: boolean }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const rates = useQuery({ queryKey: ["finance", "fx"], queryFn: financeApi.exchangeRates });
  const items = rates.data?.items ?? [];
  return (
    <section className="flex flex-col gap-3" aria-label={t("financeSettings.currencies")}>
      <SectionTitle>{t("financeSettings.currencies")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13.5px]">
        {t(items.length > 0 ? "financeSettings.currenciesUsed" : "financeSettings.currenciesNone", { currency: base })}
      </p>
      <ErrorNote error={rates.error} />
      {items.length > 0 && (
        <Table
          head={
            <>
              <Th>{t("budget.fin.valuta")}</Th>
              <Th>{t("financeSettings.from")}</Th>
              <Th right>{t("financeSettings.worth")}</Th>
              {canWrite && <Th />}
            </>
          }
        >
          {items.map((x) => (
            <RateRow key={x.currency + x.valid_on} x={x} base={base} canWrite={canWrite} />
          ))}
        </Table>
      )}
      {canWrite && !adding && (
        <p className="m-0">
          <button type="button" className="btn" onClick={() => setAdding(true)}>
            {t("financeSettings.addRate")}
          </button>
        </p>
      )}
      {adding && <NewRate base={base} onClose={() => setAdding(false)} />}
    </section>
  );
}

/** Chi scrive toglie un cambio sbagliato; se un costo l'ha già usato il server rifiuta e la riga dice perché. */
function RateRow({ x, base, canWrite }: { x: ExchangeRate; base: string; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const drop = useMutation({
    mutationFn: () => financeApi.deleteExchangeRate(x),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["finance", "fx"] }),
  });
  return (
    <tr className="border-b border-hair">
      <Td>{x.currency}</Td>
      <Td>{date(x.valid_on)}</Td>
      <Td right>
        {fmtNumber(x.rate_to_base, { maximumFractionDigits: 6 })} {base}
      </Td>
      {canWrite && (
        <Td right>
          <button
            type="button"
            className="touch-44 text-[12.5px] text-muted underline hover:text-danger"
            aria-label={t("budget.fin.removeFxOf", { currency: x.currency, date: date(x.valid_on) })}
            disabled={drop.isPending}
            onClick={() => drop.mutate()}
          >
            {t("budget.fin.removeFx")}
          </button>
          <ErrorNote error={drop.error} />
        </Td>
      )}
    </tr>
  );
}

function NewRate({ base, onClose }: { base: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [x, setX] = useState({ currency: base === "USD" ? "EUR" : "USD", valid_on: today(), rate: "" });
  const rate = parseRate(x.rate);
  const add = useSingleSubmission({
    mutationFn: () =>
      financeApi.setExchangeRate({ currency: x.currency, valid_on: x.valid_on, rate_to_base: rate ?? 0 }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["finance"] });
      onClose();
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      aria-label={t("financeSettings.addRate")}
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <Field label={t("budget.fin.valuta")}>
        <input
          className="field w-20 uppercase"
          maxLength={3}
          pattern="[A-Za-z]{3}"
          required
          value={x.currency}
          onChange={(e) => setX({ ...x, currency: e.target.value.toUpperCase() })}
        />
      </Field>
      <Field label={t("financeSettings.from")}>
        <input
          className="field"
          type="date"
          required
          value={x.valid_on}
          onChange={(e) => setX({ ...x, valid_on: e.target.value })}
        />
      </Field>
      <Field label={t("financeSettings.rate", { currency: x.currency || "—", base })}>
        <input
          className="field w-32 text-right tabular"
          inputMode="decimal"
          required
          value={x.rate}
          aria-invalid={x.rate !== "" && rate == null}
          onChange={(e) => setX({ ...x, rate: e.target.value })}
        />
      </Field>
      <button className="btn btn-primary" disabled={add.isPending || rate == null}>
        {t("budget.fin.add")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {t("budget.fin.annulla")}
      </button>
      {x.rate !== "" && rate == null && (
        <p className="m-0 w-full text-[13px] text-danger" role="alert">
          {t("financeSettings.rateBad")}
        </p>
      )}
      <ErrorNote error={add.error} />
    </form>
  );
}
