import { Fragment, useState } from "react";
import { Link } from "@tanstack/react-router";
import { financeApi, type FinOverview, type FiscalYear } from "../../api";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact, parseAmount } from "../../lib/money";
import { Field, Table, Td, Th, useInvalidate } from "./finance-parts";

/** Gli esercizi: date, stato e budget dell'anno. Il budget si scrive e si divide nella pagina «Aree». */
export function FiscalYears({ ov }: { ov: FinOverview }) {
  const t = useT();
  const [editing, setEditing] = useState("");
  return (
    <section className="flex flex-col gap-3" data-testid="esercizi">
      <SectionTitle>{t("budget.fin.years.title")}</SectionTitle>
      {ov.fiscal_years.length > 0 && (
        <Table
          head={
            <>
              <Th>{t("budget.fin.esercizio")}</Th>
              <Th hide="hidden sm:table-cell">{t("budget.fin.years.dates")}</Th>
              <Th>{t("budget.fin.stato")}</Th>
              <Th right>{t("budget.fin.years.budget")}</Th>
              {ov.can_write && <Th />}
            </>
          }
        >
          {ov.fiscal_years.map((f) => (
            <Fragment key={f.id}>
              <tr className="border-b border-hair">
                <Td className="font-semibold">{f.name}</Td>
                <Td hide="hidden sm:table-cell">
                  {date(f.start_date)} – {date(f.end_date)}
                </Td>
                <Td>{t(`budget.fin.stato.${f.status}`)}</Td>
                <Td right>
                  {f.envelope_cents == null ? (
                    <Link to="/budget">{t("budget.fin.years.write")}</Link>
                  ) : (
                    moneyExact(f.envelope_cents, ov.settings.base_currency)
                  )}
                </Td>
                {ov.can_write && (
                  <Td right>
                    <button
                      type="button"
                      className="touch-44 text-accent underline"
                      aria-expanded={editing === f.id}
                      aria-label={t("budget.fin.years.editOf", { name: f.name })}
                      onClick={() => setEditing(editing === f.id ? "" : f.id)}
                    >
                      {t("budget.fin.years.edit")}
                    </button>
                  </Td>
                )}
              </tr>
              {editing === f.id && (
                <tr>
                  <Td colSpan={5} className="py-3">
                    <EditFiscalYear fy={f} onDone={() => setEditing("")} />
                  </Td>
                </tr>
              )}
            </Fragment>
          ))}
        </Table>
      )}
      {ov.can_write ? (
        <NewFiscalYear key={ov.fiscal_years.length ? "more" : "first"} ov={ov} />
      ) : (
        ov.fiscal_years.length === 0 && <p className="m-0 text-muted">{t("budget.fin.noFiscalYear")}</p>
      )}
    </section>
  );
}

/** «Modifica l'esercizio»: nome, date e stato. Chiuderlo o riaprirlo chiede conferma in pagina e dice cosa cambia. */
function EditFiscalYear({ fy, onDone }: { fy: FiscalYear; onDone: () => void }) {
  const t = useT();
  const [name, setName] = useState(fy.name);
  const [start, setStart] = useState(fy.start_date);
  const [end, setEnd] = useState(fy.end_date);
  const [status, setStatus] = useState<string>(fy.status);
  const [ask, setAsk] = useState(false);
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => financeApi.updateFiscalYear(fy.id, { name, start_date: start, end_date: end, status }),
    onSuccess: () => {
      invalidate();
      onDone();
    },
  });
  const closing = status === "closed" && fy.status !== "closed";
  const reopening = fy.status === "closed" && status !== "closed";
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-3"
      aria-label={t("budget.fin.editFiscalYear")}
      data-testid="esercizio-form"
      onSubmit={(e) => {
        e.preventDefault();
        if ((closing || reopening) && !ask) setAsk(true);
        else save.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-4 sm:items-end">
        <Field label={t("budget.fin.nome")}>
          <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.inizio")}>
          <input className="field" type="date" required value={start} onChange={(e) => setStart(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.fine")}>
          <input className="field" type="date" required value={end} onChange={(e) => setEnd(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.stato")}>
          <Select className="field" value={status} onChange={(e) => (setStatus(e.target.value), setAsk(false))}>
            {fy.status === "planning" && <option value="planning">{t("budget.fin.stato.planning")}</option>}
            <option value="open">{t("budget.fin.stato.open")}</option>
            <option value="closed">{t("budget.fin.stato.closed")}</option>
          </Select>
        </Field>
      </div>
      {ask && (
        <div
          role="alertdialog"
          aria-labelledby={`fy-ask-${fy.id}`}
          className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="esercizio-conferma"
        >
          <p id={`fy-ask-${fy.id}`} className="m-0 font-semibold">
            {t(closing ? "budget.fin.close.titolo" : "budget.fin.riapri.titolo", { name: fy.name })}
          </p>
          <p className="m-0 text-[13px]">{t(closing ? "budget.fin.close.effect" : "budget.fin.riapri.effect")}</p>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={save.isPending}>
          {ask ? t(closing ? "budget.fin.close.vai" : "budget.fin.riapri.vai") : t("budget.fin.salva")}
        </button>
        <button type="button" className="btn touch-44" onClick={onDone}>
          {t("budget.fin.annulla")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

/** L'anno che manca: quello dopo l'ultimo esercizio, o quello in corso se non ce n'è nessuno. */
const nextYear = (years: FiscalYear[]) =>
  years.length ? Math.max(...years.map((f) => Number(f.end_date.slice(0, 4)))) + 1 : new Date().getFullYear();

function NewFiscalYear({ ov }: { ov: FinOverview }) {
  const t = useT();
  const first = ov.fiscal_years.length === 0;
  const [open, setOpen] = useState(first);
  const y = nextYear(ov.fiscal_years);
  const [name, setName] = useState(String(y));
  const [start, setStart] = useState(`${y}-01-01`);
  const [end, setEnd] = useState(`${y}-12-31`);
  const [env, setEnv] = useState("");
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () =>
      financeApi.createFiscalYear({ name, start_date: start, end_date: end, envelope_cents: parseAmount(env) }),
    onSuccess: () => {
      invalidate();
      setOpen(false);
      setEnv("");
    },
  });
  if (!open)
    return (
      <button
        type="button"
        className="btn touch-44 self-start"
        onClick={() => {
          setName(String(y));
          setStart(`${y}-01-01`);
          setEnd(`${y}-12-31`);
          setOpen(true);
        }}
      >
        {t("budget.fin.newFiscalYear")}
      </button>
    );
  return (
    <form
      className="grid gap-3 border-l-2 border-accent pl-3 sm:grid-cols-5 sm:items-end"
      aria-label={t("budget.fin.newFiscalYear")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.nome")}>
        <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.inizio")}>
        <input className="field" type="date" required value={start} onChange={(e) => setStart(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.fine")}>
        <input className="field" type="date" required value={end} onChange={(e) => setEnd(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.envelopeLabel", { currency: ov.settings.base_currency })}>
        <MoneyInput value={env} onValue={setEnv} />
      </Field>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("budget.fin.crea")}
        </button>
        {!first && (
          <button type="button" className="btn" onClick={() => setOpen(false)}>
            {t("budget.fin.annulla")}
          </button>
        )}
      </div>
      <div className="sm:col-span-5">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}
