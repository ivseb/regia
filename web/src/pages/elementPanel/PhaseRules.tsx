// Le regole di una fase, una riga per domanda: come ci si arriva, chi decide, che cosa serve, che cosa
// si blocca e che cosa parte. Le righe vuote non si mostrano: si aggiungono dai comandi in fondo.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { keyFrom } from "../processEditor/model";
import { baseFields, ownRoles, capital, linkSentence, listed, quoted, type Panel } from "./context";
import { GateForm } from "./GateForm";
import { entries, linkFrom, linkTo, mainPath, onlyNeeds, rulesIn, same } from "./model";
import { lockedOptions, requiredOptions } from "./phaseOptions";
import { Line, Options, TextButton, Value, type Option } from "./parts";
import { lives, RuleList } from "./RuleList";

type Row = "who" | "from" | "need" | "lock" | "auto";

export function PhaseRules({ p, onNewField }: { p: Panel; onNewField: (from: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState<Row | "">("");
  const [gate, setGate] = useState("");
  const [allRoles, setAllRoles] = useState(false);
  const d = p.s.def;
  const main = mainPath(d);
  const at = main.findIndex((x) => same(x.name, p.phase));
  const first = at === 0;
  const ways = entries(d, p.phase);
  // Nella prima fase si nasce: chi ci torna segue le regole del passaggio che lo riporta indietro.
  const entry = first ? undefined : ways.map((i) => d.transitions[i]).find((x) => !x.system);
  const entryAt = entry ? d.transitions.indexOf(entry) : -1;
  const toggle = (r: Row) => setOpen(open === r ? "" : r);

  // Come ci si arriva
  const born = p.s.links.filter((l) => l.enabled && l.kind === "create" && l.to === p.typeKey);
  const arrival = [
    ...(first ? [t("elementPanel.byHand"), ...born.map((l) => linkSentence(p, l))] : []),
    ...ways.map((i) => {
      const x = d.transitions[i];
      const from = x.from.includes("*") ? t("elementPanel.anyPhase") : listed(x.from.map(quoted), true);
      if (x.system) return t("elementPanel.arriveAlone", { from });
      return t("elementPanel.arrive", { from, label: x.label || p.phase });
    }),
  ];

  // Dati obbligatori e bloccati
  const base = baseFields(p.meta, p.locks, p.s.def);
  const required = requiredOptions(p, base, first);
  const locked = lockedOptions(p, base);
  const lockedHere = locked.filter((o) => o.on && !p.locks.find((l) => l.key === o.id)?.requester);
  const inPlace = lockedHere.filter((o) => p.s.corrections[o.id]?.length);

  // Controlli: quelli che chiedono solo un dato stanno già tra gli obbligatori.
  const gates = (d.gates ?? []).filter((g) => {
    const f = onlyNeeds(g);
    return !f || !base.some((b) => b.requirable && b.key.toLowerCase() === f) || g.key === gate;
  });
  const need: Option[] = gates.map((g) => ({
    id: g.key,
    name: g.name,
    on: !!entry?.gates?.includes(g.key),
    pick: () =>
      p.edit((s) => {
        const x = s.def.transitions[entryAt];
        x.gates = x.gates?.includes(g.key) ? x.gates.filter((k) => k !== g.key) : [...(x.gates ?? []), g.key];
      }),
  }));
  const newGate = () => {
    const key = keyFrom(
      t("elementPanel.newCheck"),
      (d.gates ?? []).map((g) => g.key),
    );
    p.edit((s) => {
      s.def.gates = [...(s.def.gates ?? []), { key, name: t("elementPanel.newCheck"), condition: "", message: "" }];
      const x = s.def.transitions[entryAt];
      x.gates = [...(x.gates ?? []), key];
    });
    setGate(key);
    setOpen("need");
  };

  const own = ownRoles(p.meta, d);
  const who: Option[] = [
    {
      id: "",
      name: t("elementPanel.anyone"),
      on: !entry?.roles?.length,
      pick: () => p.edit((s) => (s.def.transitions[entryAt].roles = undefined)),
    },
    ...p.meta.roles
      .filter((r) => allRoles || own.has(r.key.toLowerCase()))
      .map((r) => ({
        id: r.key,
        name: r.name,
        on: !!entry?.roles?.includes(r.key),
        pick: () =>
          p.edit((s) => {
            const x = s.def.transitions[entryAt];
            x.roles = x.roles?.includes(r.key) ? x.roles.filter((k) => k !== r.key) : [...(x.roles ?? []), r.key];
          }),
      })),
  ];
  const policy = p.meta.policies.find((x) => same(x.stage, p.phase) && (!x.type || x.type === p.typeKey));
  const rules = rulesIn(d, p.phase).filter((r) => lives(p, r));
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
          {chosen.length ? capital(listed(chosen, row === "who")) : t("elementPanel.chooseBelow")}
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
  const link = "font-semibold text-accent hover:underline";
  return (
    <div data-testid="regole-fase">
      <Line label={t(first ? "elementPanel.row.born" : "elementPanel.row.arrive")}>
        {(arrival.length ? arrival : [t("elementPanel.unreachable")]).map((x) => (
          <p key={x} className="m-0 py-1.5 text-[15px]">
            {x}
          </p>
        ))}
      </Line>
      {entry &&
        choice(
          "who",
          t("elementPanel.row.who"),
          t("elementPanel.ask.who"),
          who,
          p.canPath,
          t("elementPanel.row.who"),
          !allRoles && own.size < p.meta.roles.length && (
            <TextButton onClick={() => setAllRoles(true)}>{t("elementPanel.allRoles")}</TextButton>
          ),
        )}
      {policy && (
        <Line label={t("elementPanel.row.approval")}>
          <p className="m-0 flex flex-wrap items-center gap-x-4 text-[15px]">
            <span className="py-2">{policy.name}</span>
            <Link
              to="/processes/$key"
              params={{ key: p.processKey }}
              search={{ view: "who-approves", policy: policy.id }}
              className={`${link} inline-flex min-h-11 items-center`}
            >
              {t("elementPanel.whoApproves")}
            </Link>
          </p>
        </Line>
      )}
      {choice(
        "from",
        t("elementPanel.row.from"),
        t("elementPanel.ask.from"),
        required,
        p.canPath && p.canFields,
        t("elementPanel.add.from"),
        <TextButton onClick={() => onNewField(p.phase)}>+ {t("elementPanel.createField")}</TextButton>,
      )}
      {entry &&
        choice(
          "need",
          t("elementPanel.row.need"),
          t("elementPanel.ask.need"),
          need,
          p.canPath,
          t("elementPanel.add.need"),
          <div className="flex flex-col">
            <div className="flex flex-wrap gap-x-5">
              {gates
                .filter((g) => entry.gates?.includes(g.key))
                .map((g) => (
                  <TextButton key={g.key} open={gate === g.key} onClick={() => setGate(gate === g.key ? "" : g.key)}>
                    {t("elementPanel.changeCheck", { name: g.name })}
                  </TextButton>
                ))}
              <TextButton onClick={newGate}>+ {t("elementPanel.createCheck")}</TextButton>
            </div>
            {gates.some((g) => g.key === gate) && <GateForm p={p} gate={gates.find((g) => g.key === gate)!} />}
          </div>,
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
      {(rules.length > 0 || open === "auto") && (
        <Line label={t("elementPanel.row.auto")}>
          <RuleList
            p={p}
            rules={rules}
            newOn={`enter:${p.phase}`}
            addLabel={t("elementPanel.add.auto")}
            startNew={!rules.length}
          />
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
          {adds.map((a) => (
            <TextButton key={a.row} onClick={() => setOpen(a.row)}>
              + {a.text}
            </TextButton>
          ))}
          {canAddRule && <TextButton onClick={() => setOpen("auto")}>+ {t("elementPanel.add.auto")}</TextButton>}
        </div>
      )}
    </div>
  );
}
