// Le evidenze di conformità che Regia registra da sola quando un controllo o il gate danno il via libera.
import { isProposed } from "../../lib/fourEyesModel";
import { Select } from "../../components/select";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { checkLabel, gateApi, type EvidenceMapItem, type GateConfig } from "../../api/gateApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";

export function EvidenceMap({ cfg }: { cfg: GateConfig }) {
  const t = useT();
  const qc = useQueryClient();
  const ev = cfg.evidence;
  const [rows, setRows] = useState<EvidenceMapItem[]>(ev.items);
  const dirty = JSON.stringify(rows) !== JSON.stringify(ev.items);
  const save = useMutation({
    mutationFn: () => gateApi.saveEvidenceMap(rows.filter((r) => r.control)),
    onSuccess: (r) => {
      if (isProposed(r)) return;
      setRows(r.items);
      void qc.invalidateQueries({ queryKey: ["gate-config"] });
    },
  });
  const edit = cfg.can_edit;
  const sources = [
    { key: "gate", name: t("settings.gate.gateDecisionOverridden") },
    { key: "certification", name: t("releases.certificazione.source") },
    { key: "tests", name: t("alm.gate.source") },
    ...ev.check_names.map((n) => ({
      key: `check:${n}`,
      name: t("settings.gate.checkPassedInBlock", { name: checkLabel(n) }),
    })),
  ];
  for (const r of rows)
    if (!sources.some((s) => s.key === r.source))
      sources.push({
        key: r.source,
        name: r.source.startsWith("check:")
          ? t("settings.gate.checkPassedInBlock", { name: r.source.slice(6) })
          : r.source,
      });
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={t("settings.gate.evidenceForCompliance")}>
      <SectionTitle>{t("settings.gate.evidenceForCompliance")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        <Trans k="settings.gate.evidenceHelp" slots={{ block: <span>{t("settings.gate.block")}</span> }} />
      </p>
      {!ev.enabled && <p className="m-0 text-muted">{t("settings.gate.complianceModule")}</p>}
      {ev.enabled && ev.controls.length === 0 && (
        <p className="m-0 border-l-2 border-rule pl-3">
          <Trans
            k="settings.gate.noControlsYet"
            slots={{ link: <Link to="/compliance">{t("settings.gate.createThemInCompliance")}</Link> }}
          />
        </p>
      )}
      {ev.enabled && ev.controls.length > 0 && (
        <>
          <ul className="m-0 flex list-none flex-col gap-3 p-0">
            {rows.map((r, i) => {
              const set = (patch: Partial<EvidenceMapItem>) =>
                setRows(rows.map((x, j) => (j === i ? { ...x, ...patch } : x)));
              return (
                <li key={i} className="flex flex-wrap items-end gap-x-3 gap-y-2 border-b border-hair pb-3">
                  <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
                    <span className="label">{t("settings.gate.whenItHappens")}</span>
                    <Select
                      className="field"
                      disabled={!edit}
                      value={r.source}
                      onChange={(e) => set({ source: e.target.value })}
                    >
                      {sources.map((s) => (
                        <option key={s.key} value={s.key}>
                          {s.name}
                        </option>
                      ))}
                    </Select>
                  </label>
                  <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
                    <span className="label">{t("settings.gate.evidenceForControl")}</span>
                    <Select
                      className="field"
                      disabled={!edit}
                      value={r.control}
                      onChange={(e) => set({ control: e.target.value })}
                    >
                      <option value="">{t("settings.common.choose")}</option>
                      {ev.controls.map((c) => (
                        <option key={c.key} value={c.key}>
                          {c.key} · {c.title}
                        </option>
                      ))}
                    </Select>
                  </label>
                  <label className="flex w-28 flex-col gap-1">
                    <span className="label">{t("settings.gate.validityDays")}</span>
                    <input
                      className="field font-mono"
                      inputMode="numeric"
                      disabled={!edit}
                      placeholder={t("settings.gate.standard")}
                      value={r.valid_days ?? ""}
                      onChange={(e) =>
                        set({
                          valid_days: e.target.value === "" ? null : Number(e.target.value.replace(/\D/g, "")) || null,
                        })
                      }
                    />
                  </label>
                  <label className="flex items-center gap-1.5 pb-2 text-[13px]">
                    <input
                      type="checkbox"
                      disabled={!edit}
                      checked={r.production_only}
                      onChange={(e) => set({ production_only: e.target.checked })}
                    />
                    {t("settings.gate.onlyInProduction")}
                  </label>
                  {edit && (
                    <button
                      className="pb-2 text-[12px] text-muted underline"
                      onClick={() => setRows(rows.filter((_, j) => j !== i))}
                    >
                      {t("settings.common.drop2")}
                    </button>
                  )}
                </li>
              );
            })}
            {rows.length === 0 && <li className="text-muted">{t("settings.gate.noMappingReleases")}</li>}
          </ul>
          {edit && (
            <span className="flex flex-wrap items-center gap-2">
              <button
                className="btn"
                onClick={() =>
                  setRows([
                    ...rows,
                    {
                      source: ev.check_names[0] ? `check:${ev.check_names[0]}` : "gate",
                      control: "",
                      valid_days: null,
                      production_only: true,
                    },
                  ])
                }
              >
                {t("settings.gate.addAMapping")}
              </button>
              <button className="btn btn-primary" disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
                {t("settings.gate.saveTheMapping")}
              </button>
              {save.isSuccess && !dirty && (
                <span className="text-[12.5px] text-ok">{t("settings.common.salvata")}</span>
              )}
            </span>
          )}
          <ErrorNote error={save.error} />
        </>
      )}
    </section>
  );
}
