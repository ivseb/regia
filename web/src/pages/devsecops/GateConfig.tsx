// Configurazione → Gate di rilascio (passo 21):
// regole per ambiente con anteprima «cosa succederebbe ora», chi approva gli override e la
// mappatura dei controlli della pipeline sui controlli GRC (evidenze automatiche).
import { WaitingProposals } from "../../components/WaitingProposals";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { gateApi, type GateConfig } from "../../api/gateApi";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { LatestChanges } from "../../configHub/LatestChanges";
import { GateOverview } from "./GateOverview";
import { GateSentences } from "./GateSentences";
import { GateUncovered } from "./GateUncovered";
import type { AskedRule } from "./GateRuleEditor";
import { needsProductionLabel } from "../../components/environments";
import { blockingEnv, envLabel, isProductionEnv, modeName, recordDataNames } from "./gateConfigModel";
import { PolicyEditor } from "./GatePolicyEditor";
import { EvidenceMap } from "./GateEvidence";

/** Le azioni del registro che sono modifiche alla configurazione del gate (non le decisioni della pipeline). */
const GATE_CONFIG_ACTIONS = [
  "devsecops.gate_policy",
  "devsecops.gate_policy_delete",
  "devsecops.gate_evidence_map",
  "devsecops.gate_approvers",
];

export function GateConfigPage() {
  return <GateConfigPageForm />;
}

export function GateConfigPageForm({ embedded = false }: { embedded?: boolean }) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["gate-config"], queryFn: gateApi.config });
  const c = cfg.data;
  recordDataNames(c?.facts);
  return (
    <>
      {!embedded && <PageHeader path={t("settings.path.devsecops")} title={t("settings.gate.releaseGate")} />}
      <div className="flex flex-col gap-9 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("settings.gate.primaDelDeployLa")}</p>
        <WaitingProposals kinds={["gate_policy", "gate_policy_delete", "gate_evidence_map", "gate_approvers"]} />
        <ErrorNote error={cfg.error} />
        {cfg.isPending && <Loading className="m-0 text-muted" />}
        {c && (
          <>
            <Environments cfg={c} />
            <Approvers cfg={c} />
            <EvidenceMap cfg={c} />
          </>
        )}
        {/* Qui solo le modifiche alla configurazione del gate: le decisioni della pipeline stanno nel pannello e in «Decisioni del gate». */}
        <div className="flex min-w-0 flex-col gap-4" data-testid="gate-cronologia">
          <div id="gate-versioni-slot" className="min-w-0" />
          <LatestChanges area="devsecops" azioni={GATE_CONFIG_ACTIONS} enabled={!!c?.can_edit} />
        </div>
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// Regole per ambiente

function Environments({ cfg }: { cfg: GateConfig }) {
  const t = useT();
  const [sel, setSel] = useState<string | null>(null);
  const [name, setName] = useState("");
  const names = cfg.policies.map((p) => p.environment);
  const [added, setAdded] = useState<string[]>([]);
  const all = [...names, ...added.filter((a) => !names.includes(a))];
  // Si apre sull'ambiente che blocca (la produzione), non sul primo in ordine alfabetico.
  const current = sel && all.includes(sel) ? sel : blockingEnv(cfg, all);
  const free = cfg.environments.map((e) => e.name).filter((n) => !all.includes(n));
  const saved = cfg.policies.find((p) => p.environment === current);
  const open = (n: string) => {
    if (!all.includes(n)) setAdded([...added, n]);
    setSel(n);
  };
  // «Cambia» accanto a una frase apre quella regola nella modifica.
  const [asked, setAsked] = useState<AskedRule | null>(null);
  return (
    <>
      <section
        className="flex min-w-0 flex-col gap-4"
        aria-label={t("settings.gatevista.titolo")}
        data-testid="gate-vista"
      >
        <SectionTitle>{t("settings.gatevista.titolo")}</SectionTitle>
        <div className="flex flex-wrap items-center gap-2" role="tablist" aria-label={t("settings.gate.ambienti")}>
          {all.map((n) => {
            const p = cfg.policies.find((x) => x.environment === n);
            return (
              <button
                key={n}
                role="tab"
                aria-selected={n === current}
                className={`border px-2.5 py-1 text-[13px] ${n === current ? "border-accent bg-sel font-semibold" : "border-hair"}`}
                onClick={() => setSel(n)}
              >
                {envLabel(n)}
                {all.some((x) => x !== n && envLabel(x) === envLabel(n)) && <span className="font-mono"> ({n})</span>}
                <span className="ml-1.5 text-[11px] text-muted">
                  {isProductionEnv(cfg, n) && n !== "*" && needsProductionLabel(n, true)
                    ? `${t("settings.gatevers.produzione")} · `
                    : ""}
                  {p ? modeName(p.mode).toLowerCase() : t("settings.gate.newLower")}
                </span>
              </button>
            );
          })}
          {cfg.can_edit && (
            <form
              className="flex items-center gap-1.5"
              onSubmit={(e) => {
                e.preventDefault();
                const n = name.trim().toLowerCase();
                if (!n) return;
                open(n);
                setName("");
              }}
            >
              <input
                className="field w-40 py-1 text-[13px]"
                list="gate-envs"
                aria-label={t("settings.gate.newEnvironment")}
                placeholder={t("settings.gate.addEnvironment")}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <datalist id="gate-envs">
                {!all.includes("*") && <option value="*">{t("settings.gate.allOtherEnvironments")}</option>}
                {free.map((n) => (
                  <option key={n} value={n} />
                ))}
              </datalist>
              <button className="btn py-1" disabled={name.trim() === ""}>
                {t("settings.common.add")}
              </button>
            </form>
          )}
        </div>
        <GateUncovered cfg={cfg} onWrite={cfg.can_edit ? open : undefined} />
        {current === null && (
          <p className="m-0 text-muted">
            <Trans
              k="settings.gate.noEnvironment"
              slots={{ example: <span className="font-mono">{t("settings.gate.prod")}</span> }}
            />
          </p>
        )}
        {current !== null && (
          <GateSentences
            env={current}
            policy={saved}
            onChange={cfg.can_edit ? (r) => setAsked((x) => ({ id: r.id, n: (x?.n ?? 0) + 1 })) : undefined}
          />
        )}
        <GateOverview cfg={cfg} env={current} />
      </section>
      {current !== null && (
        <section
          id="gate-regole"
          className="flex min-w-0 scroll-mt-4 flex-col gap-4"
          aria-label={t(cfg.can_edit ? "settings.gatevista.edit" : "settings.gatevista.detail", {
            env: envLabel(current),
          })}
        >
          <SectionTitle>
            {t(cfg.can_edit ? "settings.gatevista.edit" : "settings.gatevista.detail", { env: envLabel(current) })}
          </SectionTitle>
          <PolicyEditor
            key={current}
            cfg={cfg}
            env={current}
            saved={saved}
            asked={asked}
            onGone={() => {
              setAdded(added.filter((a) => a !== current));
              setSel(null);
            }}
          />
        </section>
      )}
    </>
  );
}

function Approvers({ cfg }: { cfg: GateConfig }) {
  const t = useT();
  const qc = useQueryClient();
  return (
    <section
      id="gate-approvatori"
      className="flex min-w-0 scroll-mt-4 flex-col gap-3"
      aria-label={t("settings.gate.whoApprovesOverrides")}
    >
      <SectionTitle>{t("settings.gate.whoApprovesOverrides")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("whoApproves.approva.nota.gate")}</p>
      <WhoApproves
        stage="@gate_override"
        canCreate={cfg.can_edit}
        onSaved={() => void qc.invalidateQueries({ queryKey: ["gate-config"] })}
      />
    </section>
  );
}

// ---------------------------------------------------------------------
// Evidenze automatiche dei controlli GRC
