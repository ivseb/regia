// Tutto ciò che si può cambiare di una valutazione: i casi in cui si apre, chi la compila, chi risponde, i giorni
// e che cosa succede se qualcuno è in ritardo.
import { Link } from "@tanstack/react-router";
import { EntitySelect, Select } from "../../components/select";
import { knownEntity } from "../../components/entities";
import { useT } from "../../i18n/react";
import { ownRoles, type Panel } from "./context";
import { neighbours } from "./model";
import { Line, Options, TextButton, Value } from "./parts";
import { useState } from "react";
import { ReviewCase } from "./ReviewCase";
import {
  gatedPhases,
  openingsBefore,
  perItem,
  restoreReview,
  sameOpenings,
  setOpening,
  waitable,
  waitAt,
  type Opening,
  type ReviewState,
} from "./reviews";
import { Late, useSet } from "./ReviewLate";
import { compilers, reviewSentence } from "./reviewWords";
import { writing } from "./reviewWriting";

export function ReviewForm({ p, x, openings }: { p: Panel; x: ReviewState; openings: Opening[] }) {
  const t = useT();
  const each = perItem(x.scope);
  const phase = gatedPhases(p.s.def, each)[0] ?? "";
  const before = openingsBefore(p.s, p.base, x.key, each);
  const was = p.base.reviews.find((y) => y.key === x.key);
  const changed = JSON.stringify(was) !== JSON.stringify(x) || !sameOpenings(before, openings);
  return (
    <div className="px-3 pb-3" data-testid="modifica-valutazione">
      <p className="m-0 mb-2 max-w-[90ch] text-[15px]" aria-live="polite">
        {reviewSentence(t, p, x, openings, phase)}
      </p>
      {openings.map((o, i) => (
        <ReviewCase key={i} p={p} x={x} o={o} n={openings.length > 1 ? i + 1 : 0} />
      ))}
      {p.canPath && openings.length > 0 && (
        <TextButton
          onClick={() =>
            p.edit((s) =>
              setOpening(s.def, x.key, each, undefined, { moment: openings[0].moment, when: "" }, writing(t, p)),
            )
          }
        >
          + {t("elementPanel.reviews.addCase")}
        </TextButton>
      )}
      {openings.length > 0 && <People p={p} x={x} />}
      {openings.length > 0 && <Stops p={p} x={x} phase={phase} />}
      {openings.length > 0 && <Late p={p} x={x} />}
      <div className="flex flex-wrap items-center gap-x-6 border-t border-hair pt-1">
        {changed && before.length > 0 && p.canPath && (
          <TextButton onClick={() => p.edit((s) => restoreReview(s, p.base, x.key))}>
            {t("elementPanel.reviews.restore")}
          </TextButton>
        )}
        {p.canPath && x.canEdit && (
          <Link
            to="/settings/assessments"
            search={{ tab: "types" }}
            hash={`review-type-${x.key}`}
            className="inline-flex min-h-11 items-center font-semibold text-accent hover:underline"
          >
            {t("elementPanel.reviews.questionnaire")}
          </Link>
        )}
      </div>
    </div>
  );
}

function Days({
  label,
  value,
  min,
  max,
  disabled,
  onChange,
}: {
  label: string;
  value: number;
  min: 0 | 1;
  max: number;
  disabled: boolean;
  onChange: (n: number) => void;
}) {
  const t = useT();
  return (
    <label className="flex min-h-11 flex-wrap items-center gap-2 text-[15px]">
      {t("elementPanel.reviews.within")}
      <input
        type="number"
        min={min}
        max={max}
        inputMode="numeric"
        className="field w-20 tabular"
        disabled={disabled}
        value={value || ""}
        placeholder="—"
        aria-label={label}
        onChange={(e) => onChange(Math.min(max, Math.max(min, Math.round(Number(e.target.value) || 0))))}
      />
      {t("elementPanel.time.after")}
    </label>
  );
}

/** Chi la compila e chi dà l'esito, ognuno con i suoi giorni. */
function People({ p, x }: { p: Panel; x: ReviewState }) {
  const t = useT();
  const set = useSet(p, x);
  const [open, setOpen] = useState(false);
  const can = p.canPath && x.canEdit;
  const own = ownRoles(p.meta, p.s.def);
  const roles = p.meta.roles.filter(
    (r) => own.has(r.key.toLowerCase()) || p.responsible.includes(r.key) || x.owner_roles.includes(r.key),
  );
  return (
    <>
      <Line label={t("elementPanel.reviews.compile")}>
        <span className="flex flex-wrap items-center gap-x-6">
          <Value open={open} readOnly={!can} onClick={() => setOpen(!open)}>
            {compilers(p, x) || t("elementPanel.reviews.nobody")}
          </Value>
          <Days
            label={t("elementPanel.reviews.daysCompile")}
            value={x.compile_days}
            min={0}
            max={250}
            disabled={!can}
            onChange={(n) => set((r) => (r.compile_days = n))}
          />
        </span>
        {open && (
          <Options
            ask={t("elementPanel.reviews.askCompile")}
            many
            options={roles.map((r) => ({
              id: r.key,
              name: r.name,
              on: x.owner_roles.includes(r.key),
              pick: () =>
                set((y) => {
                  y.owner_roles = y.owner_roles.includes(r.key)
                    ? y.owner_roles.filter((k) => k !== r.key)
                    : [...y.owner_roles, r.key];
                }),
            }))}
          >
            <p className="m-0 text-[13px] text-muted">{t("elementPanel.reviews.compileHelp")}</p>
          </Options>
        )}
      </Line>
      <Line label={t("elementPanel.reviews.answer")}>
        <span className="flex flex-wrap items-center gap-x-6 gap-y-1 py-1">
          {can ? (
            <span className="w-full max-w-[300px]">
              <EntitySelect
                kind="unit"
                className="field"
                value={x.unit_id}
                hints={{ [x.unit_id]: x.unit }}
                aria-label={t("elementPanel.reviews.answer")}
                onChange={(v) =>
                  v &&
                  set((r) => {
                    r.unit_id = v;
                    r.unit = knownEntity("unit", v)?.label ?? r.unit;
                  })
                }
              />
            </span>
          ) : (
            <span className="text-[15px]">{x.unit || t("elementPanel.reviews.noUnit")}</span>
          )}
          <Days
            label={t("elementPanel.reviews.daysAnswer")}
            value={x.sla_days}
            min={1}
            max={250}
            disabled={!can}
            onChange={(n) => set((r) => (r.sla_days = n))}
          />
        </span>
        {!x.canEdit && p.canPath && (
          <p className="m-0 pb-1 text-[13px] text-muted">{t("elementPanel.reviews.notYours")}</p>
        )}
      </Line>
    </>
  );
}

/** Se la valutazione ferma il passaggio: conta la fase in cui il percorso aspetta quelle obbligatorie. */
function Stops({ p, x, phase }: { p: Panel; x: ReviewState; phase: string }) {
  const t = useT();
  const choose = (to: string) =>
    p.edit((n) => {
      const r = n.reviews.find((y) => y.key === x.key);
      if (r) r.mandatory = to !== "";
      if (to && !phase) waitAt(n.def, to, t("elementPanel.reviews.gateName"), t("elementPanel.reviews.gateMessage"));
    });
  const from = phase ? (neighbours(p.s.def, phase).prev?.name ?? "") : "";
  return (
    <Line label={t("elementPanel.reviews.needed")}>
      <span className="flex flex-wrap items-center gap-x-5">
        <Select
          className="field my-1 max-w-[300px]"
          aria-label={t("elementPanel.reviews.needed")}
          disabled={!p.canPath || !x.canEdit}
          value={phase && x.mandatory ? phase : ""}
          onChange={(e) => choose(e.target.value)}
        >
          {(phase ? [phase] : waitable(p.s.def)).map((n) => (
            <option key={n} value={n}>
              «{n}»
            </option>
          ))}
          <option value="">{t("elementPanel.reviews.optional")}</option>
        </Select>
        {phase && <TextButton onClick={() => p.pick(phase, from)}>{t("elementPanel.reviews.seeStep")}</TextButton>}
      </span>
      {phase && x.mandatory && <p className="m-0 pb-1 text-[13px] text-muted">{t("elementPanel.reviews.allWait")}</p>}
    </Line>
  );
}
