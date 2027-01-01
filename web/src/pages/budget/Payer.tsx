import { useState } from "react";
import type { RequestSheet, SheetArea } from "../../api/budgetSheetApi";
import { OptionSelect } from "../../components/select";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { Field } from "./budget-ui";
import { NoAreaNote } from "./SheetNotes";

type Props = {
  sheet: RequestSheet;
  area: SheetArea | undefined;
  /** Chi pagherebbe secondo le regole, da quanto costa il lavoro. */
  proposed: SheetArea | undefined;
  unit?: string | null;
  project?: boolean;
  onArea: (id: string) => void;
};

/** «Chi paga»: con dei fondi per i progetti si sceglie tra il fondo e il reparto, altrimenti paga l'area della richiesta. */
export function Payer(props: Props) {
  const t = useT();
  const { sheet, area } = props;
  const funds = sheet.areas.filter((a) => a.kind === "fund");
  if (funds.length === 0) return <AreaChoice {...props} title={t("requestBudget.from")} />;
  const unit =
    area && area.kind !== "fund"
      ? area
      : (sheet.areas.find((a) => a.own) ?? sheet.areas.find((a) => a.kind !== "fund"));
  return (
    <fieldset className="m-0 flex max-w-2xl flex-col gap-2 border-0 p-0" data-testid="chi-paga">
      <legend className="p-0 pb-1 text-[14px] font-bold">{t("requestBudget.payer")}</legend>
      {[...funds, ...(unit ? [unit] : [])].map((a) => (
        <label
          key={a.id}
          className={`flex cursor-pointer items-start gap-3 border px-3 py-2.5 ${a.id === area?.id ? "border-accent bg-sel" : "border-hair"}`}
        >
          <input
            type="radio"
            name="payer"
            className="mt-1"
            checked={a.id === area?.id}
            onChange={() => props.onArea(a.id)}
          />
          <span className="flex min-w-0 flex-1 flex-col gap-0.5">
            <span className="flex flex-wrap justify-between gap-x-4">
              <strong>{a.name}</strong>
              <span className="tabular">{moneyExact(a.allocated_cents, sheet.currency)}</span>
            </span>
            <Why a={a} {...props} />
          </span>
        </label>
      ))}
      {area?.kind !== "fund" && <OtherAreas {...props} areas={sheet.areas.filter((a) => a.kind !== "fund")} />}
    </fieldset>
  );
}

/** Perché quella voce è proposta e che cosa vuol dire sceglierla. */
function Why({ a, sheet, proposed }: Props & { a: SheetArea }) {
  const t = useT();
  const eur = (v: number) => moneyExact(v, sheet.currency);
  const fund = a.kind === "fund";
  const over = fund ? a.propose_over_cents : sheet.areas.find((x) => x.kind === "fund")?.propose_over_cents;
  const race = sheet.waiting?.fund_id === a.fund_id && fund ? sheet.waiting : null;
  return (
    <span className="text-[13px] text-muted">
      {fund && sheet.decided?.inside && sheet.decided.fund_id === a.fund_id
        ? `${t("requestBudget.fundWon", { campaign: sheet.decided.campaign })} `
        : ""}
      {a.id === proposed?.id && over
        ? `${t(fund ? "requestBudget.proposedOver" : "requestBudget.proposedUnder", { amount: eur(over) })} `
        : ""}
      {fund
        ? race
          ? t("requestBudget.fundRace", { campaign: race.campaign })
          : t("requestBudget.fundHelp")
        : t("requestBudget.unitHelp")}
    </span>
  );
}

/** Un'altra area al posto di quella proposta: chi segue la finanza le vede tutte. */
function OtherAreas({ area, areas, sheet, onArea }: Props & { areas: SheetArea[] }) {
  const t = useT();
  const [picking, setPicking] = useState(false);
  if (!areas.some((a) => a.id !== area?.id)) return null;
  if (!picking && area)
    return (
      <button type="button" className="self-start text-accent underline" onClick={() => setPicking(true)}>
        {t("requestBudget.otherArea")}
      </button>
    );
  return <AreaSelect sheet={sheet} area={area} areas={areas} onArea={(id) => (setPicking(false), onArea(id))} />;
}

function areaName(sheet: RequestSheet, a: SheetArea) {
  return new Set(sheet.areas.map((x) => x.period_id)).size > 1 ? `${a.name} · ${a.period}` : a.name;
}

function AreaSelect({
  sheet,
  area,
  areas,
  onArea,
}: Pick<Props, "sheet" | "area" | "onArea"> & {
  areas: SheetArea[];
}) {
  const t = useT();
  return (
    <Field label={t("requestBudget.area")} className="max-w-sm">
      <OptionSelect
        value={area?.id ?? ""}
        noneLabel={area ? undefined : t("requestBudget.chooseArea")}
        onChange={(id) => id && onArea(id)}
        options={areas.map((a) => ({ value: a.id, label: areaName(sheet, a) }))}
      />
    </Field>
  );
}

/** «Dal budget di …», con il perché; si cambia solo se c'è un'altra area da scegliere. */
function AreaChoice({ sheet, area, proposed, unit, project, onArea, title }: Props & { title: string }) {
  const t = useT();
  const [picking, setPicking] = useState(false);
  const others = sheet.areas.some((a) => a.id !== area?.id);
  const why = !area || area.id !== proposed?.id || !unit ? "fromChosen" : area.name === unit ? "fromUnit" : "fromAbove";
  return (
    <div className="flex flex-col gap-2">
      <h4 className="m-0 text-[14px] font-bold">{title}</h4>
      {area && (
        <p className="m-0 text-[13.5px]">
          <Trans
            k={`requestBudget.${why}`}
            params={{ unit: unit ?? "" }}
            slots={{ area: <strong>{areaName(sheet, area)}</strong> }}
          />{" "}
          {others && !picking && (
            <button type="button" className="text-accent underline" onClick={() => setPicking(true)}>
              {t("requestBudget.change")}
            </button>
          )}
        </p>
      )}
      {!area && <NoAreaNote sheet={sheet} project={project} />}
      {others && (picking || !area) && (
        <AreaSelect sheet={sheet} area={area} areas={sheet.areas} onArea={(id) => (setPicking(false), onArea(id))} />
      )}
    </div>
  );
}
