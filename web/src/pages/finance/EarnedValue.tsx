import { Select } from "../../components/select";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview } from "../../api";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { METHOD_KEYS, SCurve, fmtMonth, methodLabel, money, pct, ratio } from "../../components/finance-ui";
import { ElementPick } from "../budget/ElementPick";
import { Field, Table, Td, Th, useInvalidate } from "./finance-parts";

// Scheda «Earned value».

// Earned value
export function EVTab({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const list = useQuery({ queryKey: ["finance", "ev"], queryFn: financeApi.projects });
  const [sel, setSel] = useState(richiesta ?? "");
  useEffect(() => {
    if (!sel && list.data?.items[0]) setSel(list.data.items[0].key);
  }, [list.data, sel]);
  const [activate, setActivate] = useState("");
  const invalidate = useInvalidate();
  const on = useMutation({
    mutationFn: () => financeApi.saveProject(activate.trim(), { ev_enabled: true }),
    onSuccess: (p) => {
      invalidate();
      setSel(p.key);
      setActivate("");
    },
  });
  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.projectsWithEarnedValue")}</SectionTitle>
        <ErrorNote error={list.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.progetto")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.metodo")}</Th>
              <Th right>{t("budget.fin.completion2")}</Th>
              <Th right>CPI</Th>
              <Th right>SPI</Th>
              <Th right hide="hidden sm:table-cell">
                EAC
              </Th>
            </>
          }
          empty={list.data && list.data.items.length === 0 ? t("budget.fin.evOptional") : undefined}
        >
          {list.data?.items.map((p) => {
            const l = p.latest;
            return (
              <tr
                key={p.key}
                className={`cursor-pointer border-b border-hair hover:bg-sel ${sel === p.key ? "bg-sel" : ""}`}
                onClick={() => setSel(p.key)}
              >
                <Td>
                  <span className="font-mono text-[12px] text-accent">{p.key}</span>{" "}
                  <span className="block max-w-72 break-words">{p.title}</span>
                </Td>
                <Td hide="hidden md:table-cell">{p.ev_method ? methodLabel(p.ev_method) : "—"}</Td>
                <Td right mono>
                  {pct(l?.percent_complete, 1)}
                </Td>
                <Td right mono className={l?.cpi != null && l.cpi < 1 ? "text-danger" : ""}>
                  {ratio(l?.cpi)}
                </Td>
                <Td right mono className={l?.spi != null && l.spi < 1 ? "text-danger" : ""}>
                  {ratio(l?.spi)}
                </Td>
                <Td right mono hide="hidden sm:table-cell">
                  {money(l?.eac_cents, cur)}
                </Td>
              </tr>
            );
          })}
        </Table>
        {ov.can_write && (
          <form
            className="flex flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              on.mutate();
            }}
          >
            <Field label={t("budget.fin.activateOnARequest")}>
              <ElementPick
                className="field w-72"
                required
                value={activate}
                onChange={setActivate}
                aria-label={t("budget.fin.activateOnARequest")}
              />
            </Field>
            <button className="btn" disabled={on.isPending}>
              {t("budget.fin.attiva")}
            </button>
            <ErrorNote error={on.error} />
          </form>
        )}
      </section>
      {sel && <EVDetail key={sel} refKey={sel} currency={cur} />}
    </>
  );
}

function EVDetail({ refKey, currency }: { refKey: string; currency: string }) {
  const t = useT();
  const p = useQuery({ queryKey: ["finance", "ev", refKey], queryFn: () => financeApi.project(refKey) });
  const [method, setMethod] = useState("");
  const [pc, setPc] = useState("");
  useEffect(() => {
    if (p.data) {
      setMethod(p.data.ev_method ?? "percent_complete");
      setPc(String(p.data.percent_complete));
    }
  }, [p.data]);
  const invalidate = useInvalidate();
  const save = useMutation({
    mutationFn: () =>
      financeApi.saveProject(refKey, {
        ev_enabled: true,
        ev_method: method,
        percent_complete: Number(pc.replace(",", ".")),
      }),
    onSuccess: invalidate,
  });
  const off = useMutation({
    mutationFn: () => financeApi.saveProject(refKey, { ev_enabled: false }),
    onSuccess: invalidate,
  });
  const snap = useMutation({ mutationFn: () => financeApi.snapshot(refKey), onSuccess: invalidate });
  if (p.error) return <ErrorNote error={p.error} />;
  if (!p.data) return null;
  const d = p.data;
  const l = d.latest;
  const kpis: [string, string, boolean?][] = [
    ["BAC", money(d.bac_cents, currency)],
    ["PV", money(l?.pv_cents, currency)],
    ["EV", money(l?.ev_cents, currency)],
    ["AC", money(l?.ac_cents, currency)],
    ["CPI", ratio(l?.cpi), l?.cpi != null && l.cpi < 1],
    ["SPI", ratio(l?.spi), l?.spi != null && l.spi < 1],
    ["EAC", money(l?.eac_cents, currency), l?.eac_cents != null && l.eac_cents > d.bac_cents],
  ];
  return (
    <section className="flex flex-col gap-4" aria-label={t("budget.fin.evOf", { key: d.key })}>
      <SectionTitle
        aside={
          <Link to="/e/$key" params={{ key: d.key }} className="text-[12px] text-accent underline">
            {t("budget.fin.openRequest")}
          </Link>
        }
      >
        {d.key} · {d.title}
      </SectionTitle>
      {d.message && <p className="m-0 text-[12.5px] text-muted">{d.message}</p>}
      <dl className="m-0 grid grid-cols-4 gap-x-6 gap-y-2 sm:grid-cols-7">
        {kpis.map(([k, v, bad]) => (
          <div key={k} className="flex flex-col">
            <dt className="label text-muted">{k}</dt>
            <dd className={`m-0 font-mono text-[15px] font-semibold tabular ${bad ? "text-danger" : ""}`}>{v}</dd>
          </div>
        ))}
      </dl>
      {d.curve && d.curve.length > 0 ? (
        <SCurve project={d} currency={currency} />
      ) : (
        <p className="m-0 text-muted">{t("budget.fin.noPlannedDatesDoNot")}</p>
      )}
      {d.snapshots && d.snapshots.length > 0 && (
        <details>
          <summary className="cursor-pointer text-[12.5px] text-muted hover:text-fg">
            {t("budget.fin.snapshotsTable", { count: d.snapshots.length })}
          </summary>
          <Table
            head={
              <>
                <Th>{t("budget.fin.mese")}</Th>
                <Th right>PV</Th>
                <Th right>EV</Th>
                <Th right>AC</Th>
                <Th right>%</Th>
                <Th right>CPI</Th>
                <Th right>SPI</Th>
              </>
            }
          >
            {d.snapshots.map((s) => (
              <tr key={s.period_end} className="border-b border-hair">
                <Td mono>
                  {fmtMonth(s.period_end)}
                  {s.manual ? (
                    <span className="ml-1 font-sans text-[11px] text-muted">{t("budget.fin.manuale")}</span>
                  ) : null}
                </Td>
                <Td right mono>
                  {money(s.pv_cents, currency)}
                </Td>
                <Td right mono>
                  {money(s.ev_cents, currency)}
                </Td>
                <Td right mono>
                  {money(s.ac_cents, currency)}
                </Td>
                <Td right mono>
                  {pct(s.percent_complete, 1)}
                </Td>
                <Td right mono>
                  {ratio(s.cpi)}
                </Td>
                <Td right mono>
                  {ratio(s.spi)}
                </Td>
              </tr>
            ))}
          </Table>
        </details>
      )}
      {d.can_edit && (
        <form
          className="flex flex-wrap items-end gap-3 border-t border-hair pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <Field label={t("budget.fin.metodo")}>
            <Select className="field w-auto" value={method} onChange={(e) => setMethod(e.target.value)}>
              {METHOD_KEYS.map((k) => (
                <option key={k} value={k}>
                  {methodLabel(k)}
                </option>
              ))}
            </Select>
          </Field>
          {method === "percent_complete" && (
            <Field label={t("budget.fin.completion")}>
              <input
                className="field w-24 text-right tabular"
                inputMode="decimal"
                value={pc}
                onChange={(e) => setPc(e.target.value)}
              />
            </Field>
          )}
          <button className="btn btn-primary" disabled={save.isPending}>
            {t("budget.fin.saveAndUpdate")}
          </button>
          <button type="button" className="btn" disabled={snap.isPending} onClick={() => snap.mutate()}>
            {t("budget.fin.todaySnapshot")}
          </button>
          <button type="button" className="btn btn-danger" disabled={off.isPending} onClick={() => off.mutate()}>
            {t("budget.fin.deactivate")}
          </button>
          <ErrorNote error={save.error ?? snap.error ?? off.error} />
        </form>
      )}
      <p className="m-0 text-[12px] text-muted">{t("budget.fin.evHelp")}</p>
    </section>
  );
}
