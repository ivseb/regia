// Le regole di una fase, una riga per domanda: come ci si arriva, che cosa parte da solo, quanto ci si resta e
// che cosa si blocca. Ciò che serve per arrivarci sta sulla freccia (StepRules.tsx). Le righe vuote non si
// mostrano: si aggiungono dai comandi in fondo.
import { useState, type ReactNode } from "react";
import { useT } from "../../i18n/react";
import { baseFields, capital, linkSentence, listed, quoted, type Panel } from "./context";
import { entries, linkFrom, linkTo, mainPath, neighbours, same } from "./model";
import { lockedOptions, requiredOptions } from "./phaseOptions";
import { Line, Options, TextButton, Value, type Option } from "./parts";
import { PhaseTime } from "./PhaseTime";
import { lives, RuleList } from "./RuleList";
import { StepRules } from "./StepRules";
import { startsIn } from "./steps";

type Row = "from" | "lock" | "auto";

export function PhaseRules({ p, onNewField }: { p: Panel; onNewField: (from: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState<Row | "">("");
  const d = p.s.def;
  const main = mainPath(d);
  const at = main.findIndex((x) => same(x.name, p.phase));
  const first = at === 0;
  const prev = neighbours(d, p.phase).prev;
  const toggle = (r: Row) => setOpen(open === r ? "" : r);

  // Come ci si arriva
  const born = p.s.links.filter((l) => l.enabled && l.kind === "create" && l.to === p.typeKey);
  const arrival = [
    ...(first ? [t("elementPanel.byHand"), ...born.map((l) => linkSentence(p, l))] : []),
    ...entries(d, p.phase).map((i) => {
      const x = d.transitions[i];
      const from = x.from.includes("*") ? t("elementPanel.anyPhase") : listed(x.from.map(quoted), true);
      if (x.system) return t("elementPanel.arriveAlone", { from });
      return t("elementPanel.arrive", { from, label: x.label || p.phase });
    }),
  ];

  // Dati obbligatori fin dalla nascita, e dati bloccati
  const base = baseFields(p.meta, p.locks, d);
  const locked = lockedOptions(p, base);
  const lockedHere = locked.filter((o) => o.on && !p.locks.find((l) => l.key === o.id)?.requester);
  const inPlace = lockedHere.filter((o) => p.s.corrections[o.id]?.length);

  const rules = startsIn(d, p.phase).filter((r) => lives(p, r));
  const links = p.s.links.filter(
    (l) =>
      l.enabled &&
      !(first && born.includes(l)) &&
      ((l.from === p.typeKey && same(linkFrom(l), p.phase)) || (l.to === p.typeKey && same(linkTo(l), p.phase))),
  );

  const adds: { row: Row; text: string }[] = [];
  const choice = (
    row: Row,
    label: string,
    ask: string,
    options: Option[],
    can: boolean,
    add: string,
    extra?: ReactNode,
  ) => {
    const chosen = options.filter((o) => o.on).map((o) => o.name);
    if (!chosen.length && open !== row) {
      if (can && (options.length || extra)) adds.push({ row, text: add });
      return null;
    }
    return (
      <Line label={label}>
        <Value open={open === row} readOnly={!can} onClick={() => toggle(row)}>
          {chosen.length ? capital(listed(chosen)) : t("elementPanel.chooseBelow")}
        </Value>
        {open === row && (
          <Options ask={ask} options={options} many>
            {extra}
          </Options>
        )}
      </Line>
    );
  };
  const canAddRule = p.canPath && !rules.length && open !== "auto";
  return (
    <div data-testid="regole-fase">
      <Line label={t(first ? "elementPanel.row.born" : "elementPanel.row.arrive")}>
        {(arrival.length ? arrival : [t("elementPanel.unreachable")]).map((x) => (
          <p key={x} className="m-0 py-1.5 text-[15px]">
            {x}
          </p>
        ))}
        {at > 0 && prev && (
          <TextButton onClick={() => p.pick(p.phase, prev.name)}>{t("elementPanel.step.see")}</TextButton>
        )}
      </Line>
      {at < 0 && <StepRules key={p.phase} p={p} from="" to={p.phase} onNewField={onNewField} />}
      {(rules.length > 0 || open === "auto") && (
        <Line label={t("elementPanel.row.auto")}>
          <RuleList
            p={p}
            rules={rules}
            newOn={first ? "create" : `enter:${p.phase}`}
            addLabel={t("elementPanel.add.auto")}
            startNew={!rules.length}
          />
        </Line>
      )}
      <PhaseTime key={p.phase} p={p} />
      {first &&
        choice(
          "from",
          t("elementPanel.row.from"),
          t("elementPanel.ask.from"),
          requiredOptions(p, base, true),
          p.canPath && p.canFields,
          t("elementPanel.add.from"),
          <TextButton onClick={() => onNewField(p.phase)}>+ {t("elementPanel.createField")}</TextButton>,
        )}
      {at > 0 &&
        choice(
          "lock",
          t("elementPanel.row.lock"),
          t("elementPanel.ask.lock"),
          locked,
          p.canLocks,
          t("elementPanel.add.lock"),
        )}
      {at > 0 && lockedHere.length > 0 && (
        <Line label={t("elementPanel.row.fix")}>
          <Value onClick={() => p.goTab("data", `${(inPlace[0] ?? lockedHere[0]).id}:fix`)}>
            {!inPlace.length
              ? t("elementPanel.fix.goBack")
              : inPlace.length === lockedHere.length
                ? t("elementPanel.fix.inPlace")
                : t("elementPanel.fix.mixed", { names: listed(inPlace.map((o) => o.name)) })}
          </Value>
        </Line>
      )}
      {links.length > 0 && (
        <Line label={t("elementPanel.row.links")}>
          {links.map((l) => (
            <div key={l.key}>
              <Value onClick={() => p.goTab("links")}>{linkSentence(p, l)}</Value>
            </div>
          ))}
        </Line>
      )}
      {(adds.length > 0 || canAddRule) && (
        <div className="flex flex-wrap gap-x-6 border-t border-hair pt-1">
          {canAddRule && <TextButton onClick={() => setOpen("auto")}>+ {t("elementPanel.add.auto")}</TextButton>}
          {adds.map((a) => (
            <TextButton key={a.row} onClick={() => setOpen(a.row)}>
              + {a.text}
            </TextButton>
          ))}
        </div>
      )}
    </div>
  );
}
