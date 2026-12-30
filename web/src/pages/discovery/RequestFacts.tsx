import type { ReactNode } from "react";
import { useDrivers } from "../../components/drivers";
import type { TriageField } from "../../api/aiApi";
import type { FieldView } from "../../api/fieldsApi";
import { FieldEditor, isEmpty } from "../../components/fields";
import { MoneyInput } from "../../components/MoneyInput";
import { EntitySelect, Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { amountText, moneyExact } from "../../lib/money";
import type { NewRequestDraft } from "./newRequest";
import { useRq } from "./requestDocument";

/** Un dato: il nome, se manca o da dove viene, il campo e una riga che aiuta a compilarlo. */
function Fact({
  name,
  empty,
  hint,
  source,
  help,
  children,
  group,
  wide,
}: {
  name: string;
  empty: boolean;
  hint?: Pick<TriageField, "reason">;
  /** Da dove viene la proposta, se non dall'AI. */
  source?: string;
  help?: string;
  children: ReactNode;
  /** Più controlli sotto lo stesso nome: un gruppo, non un'etichetta. */
  group?: boolean;
  /** Un testo lungo: occupa tutta la riga. */
  wide?: boolean;
}) {
  const t = useRq();
  const Box = group ? "div" : "label";
  return (
    <Box className={wide ? "dn-fact dn-fact-wide" : "dn-fact"} {...(group && { role: "group", "aria-label": name })}>
      <span className="dn-fact-name">
        {name}
        {empty && <span className="ds-pill ds-warn">{t("missing")}</span>}
        {hint && <span className="ds-pill">{source ?? t("proposed")}</span>}
      </span>
      {children}
      {(hint?.reason || help) && <small>{hint?.reason || help}</small>}
    </Box>
  );
}

function Custom({ r, f }: { r: NewRequestDraft; f: FieldView }) {
  return (
    <Fact
      name={f.name}
      empty={isEmpty(r.custom[f.key])}
      hint={r.hint(f.key)}
      help={f.help}
      group
      wide={f.data_type === "text"}
    >
      <FieldEditor f={f} value={r.custom[f.key]} onChange={(v) => r.setCustom(f.key, v)} />
    </Fact>
  );
}

/** I dati della richiesta: in vista quelli che servono a tutti, gli altri a parte. */
export function RequestFacts({ r }: { r: NewRequestDraft }) {
  const t = useRq();
  // Gli stessi nomi che i dati avranno nella pagina della richiesta.
  const tr = useT();
  const drivers = useDrivers();
  const { v, set, has, amount } = r;
  return (
    <section className="ds-stack" aria-labelledby="request-facts">
      <div>
        <h3 id="request-facts">{t("facts")}</h3>
        <small role="status">
          {r.reading ? t("reading") : r.failed ? t("noProposals") : t("factsHint", { count: r.missing })}
        </small>
      </div>
      <div className="dn-fact-grid">
        <Fact name={tr("whatIsAsked.f.unit")} empty={!has.unit} help={t("unitHelp")}>
          <EntitySelect kind="unit" noneLabel={t("later")} value={v.unit} onChange={(unit) => set({ unit })} />
        </Fact>
        <Fact
          name={tr("whatIsAsked.f.sponsor")}
          empty={!has.sponsor}
          hint={r.sponsor && { reason: tr("sponsorProposal.why", { unit: r.sponsor.unit }) }}
          source={tr("sponsorProposal.badge")}
          help={t("sponsorHelp")}
        >
          <EntitySelect kind="member" noneLabel={t("later")} value={v.sponsor} onChange={r.setSponsor} />
        </Fact>
        <Fact name={tr("whatIsAsked.f.driver")} empty={!has.driver} hint={r.hint("driver")} help={t("driverHelp")}>
          <Select className="field" value={v.driver} onChange={(e) => set({ driver: e.target.value })}>
            <option value="">{t("later")}</option>
            {drivers.active.map(({ key: k, name }) => (
              <option key={k} value={k}>
                {name}
              </option>
            ))}
          </Select>
        </Fact>
        <Fact
          name={tr("whatIsAsked.f.desired")}
          empty={!has.desired_date}
          hint={r.hint("desired_date")}
          help={t("desiredHelp")}
        >
          <input
            className="field"
            type="date"
            value={v.desired_date}
            onChange={(e) => set({ desired_date: e.target.value })}
          />
        </Fact>
        <Fact name={tr("whatIsAsked.f.estimate")} empty={!has.estimate} help={t("estimateHelp")} group>
          <span className="ds-pair">
            <MoneyInput aria-label={t("low")} placeholder={t("from")} value={v.low} onValue={(low) => set({ low })} />
            <MoneyInput aria-label={t("high")} placeholder={t("to")} value={v.high} onValue={(high) => set({ high })} />
          </span>
          {amount && !has.estimate && (
            <span className="ds-flex">
              <small>{t("found", { amount: moneyExact(Number(amount.value)), reason: amount.reason })}</small>
              <button type="button" className="ds-link" onClick={() => set({ high: amountText(Number(amount.value)) })}>
                {t("useAmount")}
              </button>
            </span>
          )}
        </Fact>
        {r.first.map((f) => (
          <Custom key={f.key} r={r} f={f} />
        ))}
      </div>
      {!!r.rest.length && (
        <details>
          <summary>{t("more", { count: r.rest.length })}</summary>
          <div className="dn-fact-grid">
            {r.rest.map((f) => (
              <Custom key={f.key} r={r} f={f} />
            ))}
          </div>
        </details>
      )}
    </section>
  );
}
