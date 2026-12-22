import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { call } from "../../http";
import { useT } from "../../i18n/react";
import { loc } from "../../i18n/format";
import type { Key } from "../../i18n/core";
import { setupApi } from "../../api/setupApi";
import { EntitySelect } from "../../components/select";
import type { LaunchDraft } from "./launch";
import { dutyName } from "../../lib/whoDoesWhat";
import { ErrorNote } from "../../components/ui";

type Check = { key: string; status: "ok" | "blocked" | "warning"; step: number; detail?: string; amount?: number };
type Result = { ready: boolean; checks: Check[] };

export function LaunchChecks({ draft, go }: { draft: LaunchDraft; go: (step: number) => void }) {
  const t = useT(),
    qc = useQueryClient();
  const [values, set] = useState({ requester: "", sponsor: "", unit: "" });
  const test = useMutation({
    mutationFn: () => call<Result>("POST", "/setup/test-run", { ...values, revision: draft.revision }),
  });
  const finish = useMutation({
    mutationFn: setupApi.close,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["avvio"] }),
  });
  const result = test.data;
  const fields = ["requester", "sponsor", "unit"] as const;
  return (
    <div className="grid gap-4">
      <h2 className="text-xl font-semibold">{t("setupGuide.test")}</h2>
      <p>{t("setupGuide.testHint")}</p>
      {draft.plan.modules.includes("demand") && (
        <>
          <p>{t("setupGuide.chooseHint")}</p>
          <fieldset disabled={test.isPending} className="grid min-w-0 gap-3 border border-hair p-3 sm:grid-cols-3">
            <legend>{t("setupGuide.choose")}</legend>
            {fields.map((k) => (
              <label key={k} className="grid min-w-0 gap-1">
                {t(`setupGuide.${k}`)}
                <EntitySelect
                  kind={k === "unit" ? "unit" : "member"}
                  value={values[k]}
                  noneLabel={t("setupGuide.automatic")}
                  onChange={(v) => {
                    test.reset();
                    finish.reset();
                    set({ ...values, [k]: v });
                  }}
                />
              </label>
            ))}
          </fieldset>
        </>
      )}
      <button
        className="btn btn-primary justify-self-start"
        disabled={test.isPending || finish.isPending}
        onClick={() => {
          finish.reset();
          test.mutate();
        }}
      >
        {t(test.isPending ? "setupGuide.running" : "setupGuide.run")}
      </button>
      <ErrorNote error={test.error ?? finish.error} />
      {result && (
        <>
          <h3 role="status" className={`text-lg font-semibold ${result.ready ? "text-ok" : "text-danger"}`}>
            {t(result.ready ? "setupGuide.ready" : "setupGuide.blockedTitle")}
          </h3>
          <ul className="m-0 list-none p-0">
            {result.checks.map((c, i) => {
              const detail =
                c.key === "module"
                  ? t(`setupGuide.${c.detail}` as Key)
                  : c.key === "duty"
                    ? dutyName(c.detail!)
                    : c.detail;
              return (
                <li key={i} className="flex flex-wrap items-center gap-2 border-b border-hair py-2">
                  <div className="min-w-0 flex-1 basis-52">
                    {t(`setupGuide.${c.key}` as Key)} {c.amount?.toLocaleString(loc())}
                    {detail && <span className="block text-[13px] break-words text-muted">{detail}</span>}
                  </div>
                  <span
                    className={c.status === "ok" ? "text-ok" : c.status === "blocked" ? "text-danger" : "text-flag"}
                  >
                    {t(`setupGuide.${c.status}`)}
                  </span>
                  {c.status !== "ok" && c.step >= 0 && (
                    <button className="btn" onClick={() => go(c.step)}>
                      {t("setupGuide.resolve")}
                    </button>
                  )}
                </li>
              );
            })}
          </ul>
          {result.checks.some((c) => c.step < 0 && c.status !== "ok") && <p>{t("setupGuide.serverHelp")}</p>}
          <p className="text-muted">{t("setupGuide.limits")}</p>
          {result.ready &&
            (finish.isSuccess ? (
              <p role="status" className="text-ok">
                {t("setupGuide.finished")}
              </p>
            ) : (
              <button
                className="btn btn-primary justify-self-start"
                disabled={finish.isPending}
                onClick={() => finish.mutate()}
              >
                {t("setupGuide.finish")}
              </button>
            ))}
        </>
      )}
      <div className="flex flex-wrap gap-3">
        <a className="btn" href="/settings/sandbox">
          {t("setupGuide.sandbox")}
        </a>
        <a className="btn" href="/settings/people?tab=members">
          {t("setupGuide.simulate")}
        </a>
        <a className="btn" href="/settings/audit">
          {t("setupGuide.history")}
        </a>
      </div>
    </div>
  );
}
