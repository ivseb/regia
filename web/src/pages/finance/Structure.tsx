import { Select } from "../../components/select";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { financeApi, type CostCategory, type ExchangeRate, type FinOverview, type FundingSource } from "../../api";
import { fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { LatestChanges } from "../../configHub/LatestChanges";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { BudgetSettingsForm } from "../budget/BudgetSettingsForm";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { FiscalYears } from "./FiscalYears";
import { Field, Table, Td, Th, today, useInvalidate } from "./finance-parts";

// Scheda «Impostazioni»: esercizi, regole del budget, valuta, soglie, categorie, fonti di finanziamento, cambi.

/** Una fonte di finanziamento: nome e codice, con «Rinomina» e «Disattiva»/«Riattiva» per chi scrive. */
function FundingSourceRow({ f, canWrite }: { f: FundingSource; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [edit, setEdit] = useState<{ name: string; code: string } | null>(null);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateFundingSource(f.id, p),
    onSuccess: () => {
      setEdit(null);
      invalidate();
    },
  });
  if (edit)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={3}>
          <form
            className="flex flex-wrap items-end gap-2"
            aria-label={t("budget.fin.renameSource", { name: f.name })}
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate({ name: edit.name, code: edit.code });
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field w-64"
                required
                autoFocus
                value={edit.name}
                onChange={(e) => setEdit({ ...edit, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field w-28 font-mono"
                value={edit.code}
                onChange={(e) => setEdit({ ...edit, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("budget.fin.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEdit(null)}>
              {t("budget.fin.annulla")}
            </button>
            <ErrorNote error={save.error} />
          </form>
        </Td>
      </tr>
    );
  return (
    <tr className={`border-b border-hair ${f.active ? "" : "text-muted"}`}>
      <Td>
        {f.name}
        {!f.active && <span className="ml-2 text-[12px]">{t("budget.fin.spenta")}</span>}
      </Td>
      <Td mono>{f.code ?? "—"}</Td>
      <Td right>
        {canWrite && (
          <span className="inline-flex gap-3">
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              aria-label={t("budget.fin.renameSource", { name: f.name })}
              onClick={() => {
                save.reset();
                setEdit({ name: f.name, code: f.code ?? "" });
              }}
            >
              {t("budget.fin.rename")}
            </button>
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              disabled={save.isPending}
              onClick={() => save.mutate({ active: !f.active })}
            >
              {f.active ? t("budget.fin.deactivate") : t("budget.fin.reactivate")}
            </button>
          </span>
        )}
        {!edit && save.error ? <ErrorNote error={save.error} /> : null}
      </Td>
    </tr>
  );
}

/** Una categoria di costo: nome e codice si rinominano, si spegne e si riaccende. Natura e origine restano quelle. */
function CategoryRow({ c, canWrite }: { c: CostCategory; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [edit, setEdit] = useState<{ name: string; code: string } | null>(null);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateCategory(c.id, p),
    onSuccess: () => {
      setEdit(null);
      invalidate();
    },
  });
  if (edit)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={5}>
          <form
            className="flex flex-wrap items-end gap-2"
            aria-label={t("budget.fin.renameCategory", { name: c.name })}
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate({ name: edit.name, code: edit.code });
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field w-64"
                required
                autoFocus
                value={edit.name}
                onChange={(e) => setEdit({ ...edit, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field w-28 font-mono"
                value={edit.code}
                onChange={(e) => setEdit({ ...edit, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("budget.fin.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEdit(null)}>
              {t("budget.fin.annulla")}
            </button>
            <ErrorNote error={save.error} />
          </form>
        </Td>
      </tr>
    );
  return (
    <tr className={`border-b border-hair ${c.active ? "" : "text-muted"}`}>
      <Td>{c.name}</Td>
      <Td mono>{c.code ?? "—"}</Td>
      <Td mono>{c.nature.toUpperCase()}</Td>
      <Td hide="hidden sm:table-cell">
        {c.sourcing === "internal" ? t("budget.fin.interna") : t("budget.fin.esterna")}
      </Td>
      <Td right>
        {canWrite && (
          <span className="inline-flex gap-3">
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              aria-label={t("budget.fin.renameCategory", { name: c.name })}
              onClick={() => {
                save.reset();
                setEdit({ name: c.name, code: c.code ?? "" });
              }}
            >
              {t("budget.fin.rename")}
            </button>
            <button
              className="text-[12px] text-muted underline hover:text-fg"
              disabled={save.isPending}
              onClick={() => save.mutate({ active: !c.active })}
            >
              {c.active ? t("budget.fin.deactivate") : t("budget.fin.reactivate")}
            </button>
          </span>
        )}
        {save.error ? <ErrorNote error={save.error} /> : null}
      </Td>
    </tr>
  );
}

/** Un cambio: chi scrive lo toglie se è un errore; se un costo l'ha già usato, il server rifiuta e la riga dice perché. */
function ExchangeRateRow({ x, base, canWrite }: { x: ExchangeRate; base: string; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const drop = useMutation({
    mutationFn: () => financeApi.deleteExchangeRate(x),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["finance", "fx"] }),
  });
  return (
    <tr className="border-b border-hair">
      <Td mono>{x.currency}</Td>
      <Td mono>{date(x.valid_on)}</Td>
      <Td right mono>
        {fmtNumber(x.rate_to_base, { maximumFractionDigits: 6 })} {base}
      </Td>
      {canWrite && (
        <Td right>
          <button
            className="text-[12px] text-muted underline hover:text-danger"
            aria-label={t("budget.fin.removeFxOf", { currency: x.currency, date: date(x.valid_on) })}
            disabled={drop.isPending}
            onClick={() => drop.mutate()}
          >
            {t("budget.fin.removeFx")}
          </button>
          {drop.error ? <ErrorNote error={drop.error} /> : null}
        </Td>
      )}
    </tr>
  );
}

export function StructureTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const invalidate = useInvalidate();
  const rates = useQuery({ queryKey: ["finance", "fx"], queryFn: financeApi.exchangeRates });
  const [cat, setCat] = useState({ name: "", code: "", nature: "opex", sourcing: "external" });
  const addCat = useSingleSubmission({
    mutationFn: () => financeApi.createCategory(cat),
    onSuccess: () => {
      invalidate();
      setCat({ ...cat, name: "", code: "" });
    },
  });
  const [fs, setFs] = useState("");
  const addFs = useSingleSubmission({
    mutationFn: () => financeApi.createFundingSource(fs),
    onSuccess: () => {
      invalidate();
      setFs("");
    },
  });
  const [fx, setFx] = useState({ currency: "USD", valid_on: today(), rate: "" });
  const addFx = useMutation({
    mutationFn: () =>
      financeApi.setExchangeRate({
        currency: fx.currency,
        valid_on: fx.valid_on,
        rate_to_base: Number(fx.rate.replace(",", ".")),
      }),
    onSuccess: invalidate,
  });
  const [labor, setLabor] = useState(ov.settings.labor_category_id ?? "");
  const [basis, setBasis] = useState(ov.settings.portfolio_basis);
  const [th, setTh] = useState(ov.settings.alert_thresholds.join(", "));
  const saveSettings = useMutation({
    mutationFn: () =>
      financeApi.saveSettings({
        labor_category_id: labor || undefined,
        portfolio_basis: basis,
        alert_thresholds: th
          .split(/[,\s]+/)
          .filter(Boolean)
          .map(Number),
      }),
    onSuccess: invalidate,
  });
  const w = ov.can_write;
  return (
    <>
      <FiscalYears ov={ov} />
      <BudgetSettingsForm canWrite={w} />
      <section
        className="flex min-w-0 flex-col gap-3"
        aria-label={t("whoApproves.approva.tab")}
        data-testid="chi-approva-budget"
      >
        <SectionTitle>{t("whoApproves.approva.tab")}</SectionTitle>
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("whoApproves.approva.nota.budget")}</p>
        <WhoApproves stage="@budget" />
        <WhoApproves stage="@budget_transfer" />
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.impostazioni")}</SectionTitle>
        <form
          className="grid gap-3 sm:grid-cols-4 sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            saveSettings.mutate();
          }}
        >
          <Field label={t("budget.fin.valutaBase")}>
            <input
              className="field font-mono"
              disabled
              value={ov.settings.base_currency}
              title={t("budget.fin.chosenAtCreation")}
            />
          </Field>
          <Field label={t("budget.fin.costCategoryOf")}>
            <Select className="field" disabled={!w} value={labor} onChange={(e) => setLabor(e.target.value)}>
              {ov.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.financeView.portfolioBudget")}>
            <Select
              className="field"
              disabled={!w}
              value={basis}
              onChange={(e) => setBasis(e.target.value as "envelope" | "residual")}
            >
              <option value="residual">{t("budget.fin.residualBasis")}</option>
              <option value="envelope">{t("budget.fin.fiscalYearCeiling")}</option>
            </Select>
          </Field>
          <Field label={t("budget.fin.alertThresholds")}>
            <input className="field font-mono" disabled={!w} value={th} onChange={(e) => setTh(e.target.value)} />
          </Field>
          {w && (
            <button className="btn btn-primary justify-self-start" disabled={saveSettings.isPending}>
              {t("budget.fin.salva")}
            </button>
          )}
          <div className="sm:col-span-4">
            <ErrorNote error={saveSettings.error} />
          </div>
        </form>
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.costCategories")}</SectionTitle>
        <Table
          head={
            <>
              <Th>{t("budget.fin.nome")}</Th>
              <Th>{t("budget.fin.codice")}</Th>
              <Th>{t("budget.fin.nature")}</Th>
              <Th hide="hidden sm:table-cell">{t("budget.fin.source")}</Th>
              <Th />
            </>
          }
        >
          {ov.categories.map((c) => (
            <CategoryRow key={c.id} c={c} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="grid gap-2 sm:grid-cols-5 sm:items-end"
            onSubmit={(e) => {
              e.preventDefault();
              addCat.mutate();
            }}
          >
            <Field label={t("budget.fin.nome")}>
              <input
                className="field"
                required
                value={cat.name}
                onChange={(e) => setCat({ ...cat, name: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.codice")}>
              <input
                className="field font-mono"
                value={cat.code}
                onChange={(e) => setCat({ ...cat, code: e.target.value.toUpperCase() })}
              />
            </Field>
            <Field label={t("budget.fin.nature")}>
              <Select className="field" value={cat.nature} onChange={(e) => setCat({ ...cat, nature: e.target.value })}>
                <option value="opex">OPEX</option>
                <option value="capex">CAPEX</option>
              </Select>
            </Field>
            <Field label={t("budget.fin.source")}>
              <Select
                className="field"
                value={cat.sourcing}
                onChange={(e) => setCat({ ...cat, sourcing: e.target.value })}
              >
                <option value="internal">{t("budget.fin.interna")}</option>
                <option value="external">{t("budget.fin.esterna")}</option>
              </Select>
            </Field>
            <button className="btn" disabled={addCat.isPending}>
              {t("budget.fin.add")}
            </button>
            <div className="sm:col-span-5">
              <ErrorNote error={addCat.error} />
            </div>
          </form>
        )}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.fundingSources")}</SectionTitle>
        {/* ogni fonte si rinomina e si disattiva; quella spenta resta sulle righe che la usano. */}
        <Table
          head={
            <>
              <Th>{t("budget.fin.nome")}</Th>
              <Th>{t("budget.fin.codice")}</Th>
              <Th />
            </>
          }
          empty={ov.funding_sources.length === 0 ? t("budget.fin.noSource") : undefined}
        >
          {ov.funding_sources.map((f) => (
            <FundingSourceRow key={f.id} f={f} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              addFs.mutate();
            }}
          >
            <Field label={t("budget.fin.newSource")}>
              <input className="field w-64" required value={fs} onChange={(e) => setFs(e.target.value)} />
            </Field>
            <button className="btn" disabled={addFs.isPending}>
              {t("budget.fin.add")}
            </button>
            <ErrorNote error={addFs.error} />
          </form>
        )}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.fxTitle", { currency: ov.settings.base_currency })}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.everyEntryUsesThe")}</p>
        <ErrorNote error={rates.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.valuta")}</Th>
              <Th>{t("budget.fin.dal")}</Th>
              <Th right>{t("budget.fin.oneUnit")}</Th>
              {w && <Th />}
            </>
          }
          empty={rates.data && rates.data.items.length === 0 ? t("budget.fin.noFx") : undefined}
        >
          {rates.data?.items.map((x) => (
            <ExchangeRateRow key={x.currency + x.valid_on} x={x} base={ov.settings.base_currency} canWrite={w} />
          ))}
        </Table>
        {w && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              addFx.mutate();
            }}
          >
            <Field label={t("budget.fin.valuta")}>
              <input
                className="field w-20 font-mono uppercase"
                maxLength={3}
                required
                value={fx.currency}
                onChange={(e) => setFx({ ...fx, currency: e.target.value.toUpperCase() })}
              />
            </Field>
            <Field label={t("budget.fin.dal")}>
              <input
                className="field"
                type="date"
                required
                value={fx.valid_on}
                onChange={(e) => setFx({ ...fx, valid_on: e.target.value })}
              />
            </Field>
            <Field label={t("budget.fin.fxIn", { currency: ov.settings.base_currency })}>
              <input
                className="field w-28 text-right tabular"
                inputMode="decimal"
                required
                value={fx.rate}
                onChange={(e) => setFx({ ...fx, rate: e.target.value })}
              />
            </Field>
            <button className="btn" disabled={addFx.isPending}>
              {t("budget.fin.saveChange")}
            </button>
            <ErrorNote error={addFx.error} />
          </form>
        )}
      </section>
      <LatestChanges area="finance" enabled={w} />
    </>
  );
}
