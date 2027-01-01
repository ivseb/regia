// La modifica delle regole di un ambiente: come si comporta il gate, le regole, l'override e la pubblicazione.
import { isProposed } from "../../lib/fourEyesModel";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  RULE_NAMES,
  codeFindingsParams,
  qualityParams,
  gateApi,
  testsParams,
  type GateConfig,
  type GatePolicy,
  type GateRule,
  type RuleKind,
  TESTS_DEFAULTS,
  QUALITY_DEFAULTS,
} from "../../api/gateApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { DraftBar, useDraft } from "../../configHub/Draft";
import { type Change, diffFields, diffList } from "../../configHub/differences";
import { VersionHistory } from "./GateVersions";
import { environmentName } from "../../components/environments";
import { MODES, appsTouched, paramsText } from "./gateConfigModel";
import { afterRemovingRules } from "./gateRulesRemoval";
import { RuleEditor, type AskedRule } from "./GateRuleEditor";
import { Preview } from "./GatePreview";
import { ConfirmStep } from "../../components/ConfirmStep";

const KINDS: RuleKind[] = [
  "requirements",
  "vulnerabilities",
  "code_findings",
  "change_approved",
  "checks",
  "tests",
  "code_quality",
  "acceptance",
  "window",
  "condition",
];

export function PolicyEditor({
  cfg,
  env,
  saved,
  asked,
  onGone,
}: {
  cfg: GateConfig;
  env: string;
  saved?: GatePolicy;
  asked?: AskedRule | null;
  onGone: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const isProd = cfg.environments.find((e) => e.name === env)?.production ?? /^prod/.test(env);
  const initial = useMemo<GatePolicy>(
    () =>
      saved ?? {
        environment: env,
        mode: "warn",
        rules: cfg.default_rules.map((r) => ({ ...r, enabled: isProd ? r.enabled : r.kind === "vulnerabilities" })),
        override_enabled: true,
        override_hours: 24,
      },
    [saved, env, cfg.default_rules, isProd],
  );
  // Bozza dell'ambiente: «Cosa cambia» e pubblicazione con il componente comune.
  const bozza = useDraft<GatePolicy>(initial, `gate.${env}`);
  const draft = bozza.draft;
  const setDraft = bozza.setDraft;
  const dirty = bozza.dirty;
  // «Torna a questa»: la versione le cui regole sono state caricate nella modifica.
  const [restoredFrom, setRestoredFrom] = useState<number | null>(null);
  const save = useMutation({
    mutationFn: () =>
      gateApi.savePolicy(env, {
        mode: draft.mode,
        rules: draft.rules,
        override_enabled: draft.override_enabled,
        override_hours: draft.override_hours,
      }),
    onSuccess: (p) => {
      // Quattro occhi: la modifica è una proposta (202); le regole in vigore non cambiano finché non è approvata.
      if (isProposed(p)) return;
      setDraft(p);
      void qc.invalidateQueries({ queryKey: ["gate-config"] });
      void qc.invalidateQueries({ queryKey: ["gate-panel"] });
      void qc.invalidateQueries({ queryKey: ["gate-policy-history", env] });
    },
  });
  const del = useMutation({
    mutationFn: () => gateApi.deletePolicy(env),
    onSuccess: (r) => {
      if (isProposed(r)) return;
      void qc.invalidateQueries({ queryKey: ["gate-config"] });
      void qc.invalidateQueries({ queryKey: ["gate-policy-history", env] });
      onGone();
    },
  });
  const setRule = (i: number, r: GateRule) =>
    setDraft({ ...draft, rules: draft.rules.map((x, j) => (j === i ? r : x)) });
  const unused = KINDS.filter((k) => k === "condition" || !draft.rules.some((r) => r.kind === k));
  const edit = cfg.can_edit;
  // Le regole aggiunte con i pulsanti partono aperte.
  const fresh = useRef(new WeakSet<GateRule>());
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  useEffect(() => setSlot(document.getElementById("gate-versioni-slot")), []);
  return (
    <div className="grid min-w-0 grid-cols-1 gap-8 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
      <div className="flex min-w-0 flex-col gap-5">
        <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0" disabled={!edit}>
          <legend className="label mb-1 p-0">
            {t("settings.gate.whatGateDoes", {
              env: env === "*" ? t("settings.gate.allOthers2") : environmentName(env),
            })}
          </legend>
          {MODES.map((m) => (
            <label key={m.key} className="flex items-start gap-2">
              <input
                type="radio"
                className="mt-1"
                name={`mode-${env}`}
                checked={draft.mode === m.key}
                onChange={() => setDraft({ ...draft, mode: m.key })}
              />
              <span>
                <span className="font-semibold">{m.name}</span>
                <span className="block text-[12.5px] text-muted">{m.help}</span>
              </span>
            </label>
          ))}
        </fieldset>

        {draft.mode !== "off" && (
          <div className="flex min-w-0 flex-col">
            <h3 className="label m-0 border-b-2 border-rule pb-1.5">{t("settings.common.regole")}</h3>
            {draft.rules.map((r, i) => (
              <RuleEditor
                key={r.id || i}
                rule={r}
                cfg={cfg}
                disabled={!edit}
                startOpen={fresh.current.has(r)}
                asked={asked && r.id === asked.id ? asked.n : 0}
                onChange={(x) => {
                  if (fresh.current.has(r)) fresh.current.add(x);
                  setRule(i, x);
                }}
                onRemove={() => setDraft({ ...draft, rules: draft.rules.filter((_, j) => j !== i) })}
              />
            ))}
            {edit && unused.length > 0 && (
              <div className="flex flex-wrap items-center gap-2 pt-3">
                <span className="text-[12.5px] text-muted">{t("settings.gate.addARule")}</span>
                {unused.map((k) => (
                  <button
                    key={k}
                    className="btn py-1 text-[12.5px]"
                    onClick={() => {
                      const base = cfg.default_rules.find((r) => r.kind === k);
                      const rule: GateRule = base
                        ? { ...base, id: "", enabled: true }
                        : {
                            id: "",
                            kind: k,
                            enabled: true,
                            level: "block",
                            params:
                              k === "condition"
                                ? { when: "", on: "application" }
                                : k === "tests"
                                  ? { ...TESTS_DEFAULTS }
                                  : k === "code_quality"
                                    ? { ...QUALITY_DEFAULTS }
                                    : {},
                          };
                      if (k === "code_findings") rule.params = codeFindingsParams(rule.params);
                      if (k === "tests") rule.params = testsParams(rule.params);
                      if (k === "code_quality") rule.params = qualityParams(rule.params);
                      fresh.current.add(rule);
                      setDraft({ ...draft, rules: [...draft.rules, rule] });
                    }}
                  >
                    {RULE_NAMES[k]}
                  </button>
                ))}
              </div>
            )}
          </div>
        )}

        <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0" disabled={!edit}>
          <legend className="label mb-1 p-0">{t("settings.gate.override")}</legend>
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-1"
              checked={draft.override_enabled}
              onChange={(e) => setDraft({ ...draft, override_enabled: e.target.checked })}
            />
            <span>
              {t("settings.gate.whoHasPermission")}
              <span className="block text-[12.5px] text-muted">{t("settings.gate.approvedByWhoYouIndicate")}</span>
            </span>
          </label>
          {draft.override_enabled && (
            <label className="flex items-center gap-2 pl-6">
              <span className="text-[13px]">{t("settings.gate.lastsAtMost")}</span>
              <input
                className="field w-20 py-1 font-mono"
                inputMode="numeric"
                aria-label={t("settings.gate.hoursValidityOfThe")}
                value={draft.override_hours}
                onChange={(e) => setDraft({ ...draft, override_hours: Number(e.target.value.replace(/\D/g, "")) || 0 })}
              />
              <span className="text-[13px]">{t("settings.gate.ore")}</span>
            </label>
          )}
        </fieldset>

        {edit && (
          <>
            <DraftBar
              changes={gateChanges(initial, draft, !saved)}
              pending={save.isPending}
              error={save.error}
              published={save.isSuccess && !dirty}
              publishLabel={saved ? t("configHub.bozza.publish") : t("settings.gate.createRules")}
              impact={
                <>
                  {initial.mode !== draft.mode
                    ? t("configHub.gate.impactMode", {
                        mode: MODES.find((m) => m.key === draft.mode)?.name ?? "",
                        help: MODES.find((m) => m.key === draft.mode)?.help ?? "",
                      })
                    : t("configHub.gate.impact")}{" "}
                  <span data-testid="gate-impatto-app">
                    {t(env === "*" ? "settings.gatevers.touchesWildcard" : "settings.gatevers.touches", {
                      count: appsTouched(cfg, env),
                    })}
                  </span>
                </>
              }
              onPublish={() => save.mutate()}
              onDiscard={() => {
                bozza.discard();
                save.reset();
              }}
            />
            {restoredFrom !== null && dirty && (
              <p className="m-0 border-l-2 border-accent pl-3 text-[13px]" data-testid="gate-caricata">
                {t("settings.torna.politica.uploaded", { n: restoredFrom })}
              </p>
            )}
            {saved && (
              <div>
                <ConfirmStep
                  danger
                  label={t("settings.gate.dropRules")}
                  question={
                    env === "*"
                      ? t("settings.gate.confirmRemoveCommon")
                      : t("settings.gate.confirmRemoveRules", { env: environmentName(env) })
                  }
                  confirmLabel={t("settings.gate.dropRules")}
                  effects={[t(`settings.gate.afterRemoval.${afterRemovingRules(env, cfg.policies)}`)]}
                  disabled={del.isPending}
                  onConfirm={() => del.mutate()}
                />
              </div>
            )}
          </>
        )}
        <ErrorNote error={save.error ?? del.error} />
        {/* «Versioni delle regole» sta in fondo alla pagina, accanto a «Ultime modifiche qui». */}
        {slot &&
          createPortal(
            <VersionHistory
              env={env}
              canRestore={edit}
              onRestore={(v) => {
                setDraft({
                  environment: env,
                  mode: v.mode,
                  rules: v.rules.map((r) => ({ ...r })),
                  override_enabled: v.override_enabled,
                  override_hours: v.override_hours,
                });
                setRestoredFrom(v.version);
                save.reset();
                document.getElementById("gate-regole")?.scrollIntoView({ block: "start" });
              }}
            />,
            slot,
          )}
        {!edit && <p className="m-0 text-[12.5px] text-muted">{t("settings.gate.rulesEditedBy")}</p>}
      </div>
      <Preview env={env} draft={draft} />
    </div>
  );
}

/** «Cosa cambia» nelle regole di un ambiente: modalità, override e una riga per regola. */
function gateChanges(before: GatePolicy, after: GatePolicy, isNew: boolean): Change[] {
  const mode = (m: GatePolicy["mode"]) => MODES.find((x) => x.key === m)?.name ?? m;
  const rule = (r: GateRule) =>
    `${r.enabled ? mode(r.level === "block" ? "block" : "warn").toLowerCase() : tr("configHub.gate.ruleOff")}${paramsText(r.params) ? ` · ${paramsText(r.params)}` : ""}`;
  const out: Change[] = [];
  if (isNew)
    out.push({
      label: tr("configHub.gate.newEnvironment"),
      before: tr("configHub.bozza.absent"),
      after: mode(after.mode),
    });
  out.push(
    ...diffFields([
      {
        label: tr("settings.gate.whatGateDoes", {
          env: after.environment === "*" ? tr("settings.gate.allOthers2") : environmentName(after.environment),
        }),
        before: before.mode,
        after: after.mode,
        format: (v) => mode(v as GatePolicy["mode"]),
      },
      { label: tr("settings.gate.override"), before: before.override_enabled, after: after.override_enabled },
      { label: tr("settings.gate.lastsAtMost"), before: before.override_hours, after: after.override_hours },
    ]),
    ...diffList(
      tr("settings.common.regole"),
      before.rules,
      after.rules,
      (r, i) => r.id || `${r.kind}#${i}`,
      (r) => RULE_NAMES[r.kind],
      rule,
    ),
  );
  return out;
}

// ---------------------------------------------------------------------
// Una regola
