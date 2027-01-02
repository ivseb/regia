// Una freccia del percorso: che cosa serve per passare, chi ci pensa, entro quando e che cosa succede se manca.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { describeCondition, keyFrom } from "../processEditor/model";
import { capital, type Panel } from "./context";
import { linkFrom, linkTo, same } from "./model";
import { Line, TextButton } from "./parts";
import { NeedRow, Row } from "./StepNeeds";
import { AddNeed, StepButton, Who } from "./StepParts";
import { needsOf, stepIndex } from "./steps";

export function StepRules({
  p,
  from,
  to,
  onNewField,
}: {
  p: Panel;
  /** Fase di partenza; vuota = il passaggio che porta a una fase fuori dal percorso. */
  from: string;
  to: string;
  onNewField: (from: string) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState<"" | "add" | "who">("");
  const [gate, setGate] = useState("");
  const d = p.s.def;
  const at = stepIndex(d, from, to);
  const step = d.transitions[at];
  if (!step)
    return (
      <p className="m-0 flex flex-wrap items-center gap-x-4 py-2 text-[15px]">
        {t("elementPanel.step.none")}
        {p.canPath && from && (
          <TextButton onClick={() => p.edit((s) => s.def.transitions.push({ from: [from], to, label: capital(to) }))}>
            + {t("elementPanel.step.create")}
          </TextButton>
        )}
      </p>
    );
  const needs = needsOf(p.s, p.base, from, to);
  const waits = p.s.links.filter(
    (l) => l.enabled && l.kind === "wait" && l.from === p.typeKey && same(linkFrom(l), to),
  );
  const policy = step.approval
    ? p.meta.policies.find((x) => same(x.stage, to) && (!x.type || x.type === p.typeKey))
    : undefined;
  const newGate = () => {
    const name = t("elementPanel.newCheck");
    const key = keyFrom(
      name,
      (d.gates ?? []).map((g) => g.key),
    );
    p.edit((s) => {
      s.def.gates = [...(s.def.gates ?? []), { key, name, condition: "", message: "" }];
      const x = s.def.transitions[at];
      x.gates = [...(x.gates ?? []), key];
    });
    setOpen("");
    setGate(key);
  };
  const empty = !needs.length && !waits.length && !policy;
  return (
    <div data-testid="regole-freccia">
      <StepButton p={p} at={at} />
      <Who p={p} at={at} open={open === "who"} toggle={() => setOpen(open === "who" ? "" : "who")} />
      {step.when && (
        <Line label={t("elementPanel.step.onlyIf")}>
          <p className="m-0 py-2 text-[15px]">{describeCondition(step.when, p.names.facts)}</p>
        </Line>
      )}
      {empty ? (
        <p className="m-0 border-t border-hair py-2.5 text-[15px]">{t("elementPanel.step.free")}</p>
      ) : (
        <div className="border-t border-hair pt-2" data-testid="cose-che-servono">
          <div
            aria-hidden="true"
            className="hidden gap-x-4 pb-1 text-[13px] text-muted md:grid md:grid-cols-[minmax(0,2fr)_minmax(0,1.4fr)_minmax(0,1.1fr)_210px]"
          >
            <span>{t("elementPanel.step.what")}</span>
            <span>{t("elementPanel.step.who")}</span>
            <span>{t("elementPanel.step.within")}</span>
            <span>{t("elementPanel.step.missing")}</span>
          </div>
          <ul className="m-0 flex list-none flex-col p-0">
            {needs.map((n) => (
              <NeedRow
                key={n.id}
                p={p}
                need={n}
                from={from}
                to={to}
                step={at}
                open={gate === n.id && n.mode !== "off"}
                toggle={() => setGate(gate === n.id ? "" : n.id)}
              />
            ))}
            {policy && (
              <Row
                what={t("elementPanel.step.approval", { name: policy.name })}
                who={
                  <Link
                    to="/processes/$key"
                    params={{ key: p.processKey }}
                    search={{ view: "who-approves", policy: policy.id }}
                    className="font-semibold text-accent hover:underline"
                  >
                    {t("elementPanel.whoApproves")}
                  </Link>
                }
                within={t("elementPanel.step.byPolicy")}
                missing={t("elementPanel.step.mode.stop")}
              />
            )}
            {waits.map((l) => (
              <Row
                key={l.key}
                what={t("elementPanel.step.waits", { name: p.typeName(l.to), phase: linkTo(l) })}
                who={<TextButton onClick={() => p.goTab("links")}>{t("elementPanel.step.seeLink")}</TextButton>}
                within={null}
                missing={t("elementPanel.step.mode.stop")}
              />
            ))}
          </ul>
        </div>
      )}
      {p.canPath && (
        <div className="flex flex-wrap gap-x-6 border-t border-hair pt-1">
          <TextButton open={open === "add"} onClick={() => setOpen(open === "add" ? "" : "add")}>
            + {t("elementPanel.step.add")}
          </TextButton>
        </div>
      )}
      {open === "add" && p.canPath && (
        <AddNeed p={p} from={from} to={to} at={at} onNewField={onNewField} onNewGate={newGate} />
      )}
    </div>
  );
}
