import { MoneyInput } from "../../components/MoneyInput";
import { EntitySelect, Select } from "../../components/select";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview, type Rate } from "../../api";
import { fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { amountText, parseAmount } from "../../lib/money";
import { ConfidentialEntry, money } from "../../components/finance-ui";
import { ConfirmStep } from "../../components/ConfirmStep";
import { DeleteRate, RecomputeCosts } from "./Recost";
import { COST_TYPES, ElementPick } from "../budget/ElementPick";
import { Field, Table, Td, Th, today, useInvalidate } from "./finance-parts";

// Scheda «Tariffe e ore».

// i18n-ok: chiave di ruolo di esempio, non un testo dell'interfaccia
const ROLE_EXAMPLE = "backend";

// Tariffe e ore
export function RatesTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const rates = useQuery({ queryKey: ["finance", "rates"], queryFn: financeApi.rates });
  const logs = useQuery({
    queryKey: ["finance", "worklogs", richiesta ?? ""],
    queryFn: () => financeApi.workLogs(richiesta),
  });
  const [edit, setEdit] = useState<Rate | null>(null);
  const invalidate = useInvalidate();
  const del = useMutation({ mutationFn: financeApi.deleteRate, onSuccess: invalidate });
  const delLog = useMutation({ mutationFn: financeApi.deleteWorkLog, onSuccess: invalidate });
  const recompute = useMutation({ mutationFn: financeApi.recompute, onSuccess: invalidate });
  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.hourlyRates")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.ratesHelp")}</p>
        <ErrorNote error={rates.error ?? del.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.personOrRole")}</Th>
              <Th right>{t("budget.fin.rate")}</Th>
              <Th>{t("budget.fin.validity")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budget.fin.voci")}
              </Th>
              <Th />
            </>
          }
          empty={rates.data && rates.data.items.length === 0 ? t("budget.fin.noRates") : undefined}
        >
          {rates.data?.items.map((r) => (
            <tr key={r.id} className={`border-b border-hair ${r.valid_to && r.valid_to < today() ? "text-muted" : ""}`}>
              <Td>
                {r.member ? (
                  r.member
                ) : (
                  <span>
                    {t("budget.fin.role2")} <span className="font-mono">{r.role_key}</span>
                  </span>
                )}
                {r.note && <span className="block text-[11.5px] text-muted">{r.note}</span>}
              </Td>
              <Td right mono>
                {money(r.hourly_cents, r.currency, true)}/{t("budget.fin.hoursUnit")}
              </Td>
              <Td mono className="whitespace-nowrap">
                {date(r.valid_from)} → {r.valid_to ? date(r.valid_to) : t("budget.fin.ongoing")}
              </Td>
              <Td right mono hide="hidden sm:table-cell">
                {r.uses}
              </Td>
              <Td right>
                {ov.can_write && (
                  <span className="flex justify-end gap-3 text-[12px]">
                    <button className="text-accent underline" onClick={() => setEdit(r)}>
                      {t("budget.fin.modifica")}
                    </button>
                    <DeleteRate
                      rate={r}
                      cur={cur}
                      disabled={del.isPending}
                      onDelete={() => del.mutate(r.id)}
                      onEnd={() => setEdit({ ...r, valid_to: today() })}
                    />
                  </span>
                )}
              </Td>
            </tr>
          ))}
        </Table>
        {ov.can_write && (
          <RateForm
            key={edit ? `${edit.id} ${edit.valid_to ?? ""}` : "nuova"}
            rate={edit}
            currency={cur}
            onDone={() => setEdit(null)}
          />
        )}
      </section>
      <section className="flex flex-col gap-3">
        <SectionTitle
          aside={
            ov.can_write ? (
              <RecomputeCosts cur={cur} disabled={recompute.isPending} onConfirm={() => recompute.mutate()} />
            ) : undefined
          }
        >
          {t("budget.fin.hoursLogged")}
          {richiesta ? ` · ${richiesta}` : ""}
        </SectionTitle>
        {recompute.data && (
          <p className="m-0 text-[12.5px]">
            {t("budget.fin.recomputed", { costed: recompute.data.costed, missing: recompute.data.without_rate })}
          </p>
        )}
        <ErrorNote error={logs.error ?? delLog.error ?? recompute.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.data")}</Th>
              <Th>{t("budget.fin.richiesta")}</Th>
              <Th>{t("budget.fin.persona")}</Th>
              <Th right>{t("budget.fin.ore")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.ruolo")}</Th>
              <Th right>{t("budget.fin.costo")}</Th>
              <Th />
            </>
          }
          empty={logs.data && logs.data.items.length === 0 ? t("budget.fin.noHours") : undefined}
        >
          {logs.data?.items.map((w) => (
            <tr key={w.id} className="border-b border-hair">
              <Td mono className="whitespace-nowrap">
                {date(w.work_date)}
              </Td>
              <Td mono={!w.restricted}>
                {w.restricted ? <ConfidentialEntry /> : <span className="text-accent">{w.element_key}</span>}
              </Td>
              <Td>{w.member}</Td>
              <Td right mono>
                {fmtNumber(w.hours)}
              </Td>
              <Td hide="hidden md:table-cell">{w.role_key ?? "—"}</Td>
              <Td right mono>
                {w.cost_base_cents != null ? (
                  money(w.cost_base_cents, cur, true)
                ) : (
                  <span className="font-sans text-danger">{t("budget.fin.noRate")}</span>
                )}
                {w.hourly_cents != null && (
                  <span className="block font-sans text-[11px] text-muted">
                    {money(w.hourly_cents, w.rate_currency ?? cur, true)}/{t("budget.fin.hoursUnit")} ·{" "}
                    {w.rate_kind === "member" ? t("budget.fin.persona2") : t("budget.fin.role2")}
                  </span>
                )}
              </Td>
              <Td right>
                {ov.can_write && !w.restricted && (
                  <ConfirmStep
                    link
                    danger
                    className="text-left text-[12px]"
                    label={t("budget.fin.elimina")}
                    question={t("budget.fin.deleteHoursAsk", {
                      hours: fmtNumber(w.hours),
                      who: w.member,
                      date: date(w.work_date),
                      key: w.element_key,
                    })}
                    confirmLabel={t("budget.fin.deleteHoursYes")}
                    disabled={delLog.isPending}
                    effects={[
                      w.cost_base_cents
                        ? t("budget.fin.deleteHoursCost", {
                            amount: money(w.cost_base_cents, cur, true),
                            key: w.element_key,
                          })
                        : "",
                    ]}
                    onConfirm={() => delLog.mutate(w.id)}
                  />
                )}
              </Td>
            </tr>
          ))}
        </Table>
        {ov.can_write && <WorkLogForm richiesta={richiesta} />}
      </section>
    </>
  );
}

function RateForm({ rate, currency, onDone }: { rate: Rate | null; currency: string; onDone: () => void }) {
  const t = useT();
  const [subject, setSubject] = useState<"role" | "member">(rate?.member_id ? "member" : "role");
  const [role, setRole] = useState(rate?.role_key ?? "");
  const [member, setMember] = useState(rate?.member_id ?? "");
  const [hourly, setHourly] = useState(rate ? amountText(rate.hourly_cents) : "");
  const [cur, setCur] = useState(rate?.currency ?? currency);
  const [from, setFrom] = useState(rate?.valid_from ?? today());
  const [to, setTo] = useState(rate?.valid_to ?? "");
  const [note, setNote] = useState(rate?.note ?? "");
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => {
      const r = {
        member_id: subject === "member" ? member : null,
        role_key: subject === "role" ? role : null,
        hourly_cents: parseAmount(hourly) ?? 0,
        currency: cur,
        valid_from: from,
        valid_to: to || null,
        note,
      };
      return rate ? financeApi.updateRate(rate.id, r) : financeApi.createRate(r);
    },
    onSuccess: () => {
      invalidate();
      onDone();
    },
  });
  return (
    <form
      className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-3 lg:grid-cols-[9rem_minmax(0,1fr)_8rem_5rem_9rem_9rem_auto] lg:items-end"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.per")}>
        <Select className="field" value={subject} onChange={(e) => setSubject(e.target.value as "role" | "member")}>
          <option value="role">{t("budget.fin.role2")}</option>
          <option value="member">{t("budget.fin.persona2")}</option>
        </Select>
      </Field>
      {subject === "role" ? (
        <Field label={t("budget.fin.ruolo")}>
          <input
            className="field font-mono"
            required
            placeholder={ROLE_EXAMPLE}
            value={role}
            onChange={(e) => setRole(e.target.value)}
          />
        </Field>
      ) : (
        <Field label={t("budget.fin.persona")}>
          <EntitySelect
            kind="member"
            noneLabel="—"
            className="field"
            required
            value={member}
            onChange={(v) => setMember(v)}
          />
        </Field>
      )}
      <Field label={t("budget.fin.hourlyRate")}>
        <MoneyInput required value={hourly} onValue={setHourly} />
      </Field>
      <Field label={t("budget.fin.valuta")}>
        <input
          className="field font-mono uppercase"
          maxLength={3}
          value={cur}
          onChange={(e) => setCur(e.target.value.toUpperCase())}
        />
      </Field>
      <Field label={t("budget.fin.dal")}>
        <input className="field" type="date" required value={from} onChange={(e) => setFrom(e.target.value)} />
      </Field>
      <Field label={t("budget.fin.inProgressEmpty")}>
        <input className="field" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
      </Field>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {rate ? t("budget.fin.salva") : t("budget.fin.add")}
        </button>
        {rate && (
          <button type="button" className="btn" onClick={onDone}>
            {t("budget.fin.annulla")}
          </button>
        )}
      </div>
      <Field label={t("budget.fin.nota")} wide>
        <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
      </Field>
      <div className="sm:col-span-3 lg:col-span-7">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

function WorkLogForm({ richiesta }: { richiesta?: string }) {
  const t = useT();
  const [f, setF] = useState({
    element: richiesta ?? "",
    member_id: "",
    work_date: today(),
    hours: "8",
    role_key: "",
    capitalizable: false,
  });
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () =>
      financeApi.createWorkLog({
        element: f.element.trim(),
        member_id: f.member_id || undefined,
        work_date: f.work_date,
        hours: Number(f.hours.replace(",", ".")),
        role_key: f.role_key || null,
        capitalizable: f.capitalizable,
      }),
    onSuccess: invalidate,
  });
  return (
    <form
      className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-3 lg:grid-cols-[8rem_minmax(0,1fr)_9rem_5rem_8rem_auto_auto] lg:items-end"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budget.fin.richiesta")}>
        <ElementPick
          types={COST_TYPES}
          required
          value={f.element}
          onChange={(v) => setF({ ...f, element: v })}
          aria-label={t("budget.fin.richiesta")}
        />
      </Field>
      <Field label={t("budget.fin.persona")}>
        <EntitySelect
          kind="member"
          noneLabel={t("budget.fin.me")}
          className="field"
          value={f.member_id}
          onChange={(v) => setF({ ...f, member_id: v })}
        />
      </Field>
      <Field label={t("budget.fin.data")}>
        <input
          className="field"
          type="date"
          required
          value={f.work_date}
          onChange={(e) => setF({ ...f, work_date: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.ore")}>
        <input
          className="field text-right tabular"
          inputMode="decimal"
          required
          value={f.hours}
          onChange={(e) => setF({ ...f, hours: e.target.value })}
        />
      </Field>
      <Field label={t("budget.fin.ruolo")}>
        <input
          className="field font-mono"
          placeholder={ROLE_EXAMPLE}
          value={f.role_key}
          onChange={(e) => setF({ ...f, role_key: e.target.value })}
        />
      </Field>
      <label className="flex items-center gap-2 pb-2">
        <input
          type="checkbox"
          checked={f.capitalizable}
          onChange={(e) => setF({ ...f, capitalizable: e.target.checked })}
        />
        {t("budget.fin.capitalizzabile")}
      </label>
      <button className="btn btn-primary" disabled={save.isPending}>
        {t("budget.fin.logHours")}
      </button>
      <div className="sm:col-span-3 lg:col-span-7">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}
