// «Cosa succederebbe ora»: l'esito con le regole che si stanno modificando, senza registrare nulla.
import { Select } from "../../components/select";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { dsoApi } from "../../api/devsecopsApi";
import { gateApi, type GatePolicy } from "../../api/gateApi";
import { ErrorNote } from "../../components/ui";
import { ReasonList, ResultBadge } from "./GateReasons";
import { useT } from "../../i18n/react";
import { Markdown } from "../../components/markdown";
import { useDebounced } from "../../lib/useDebounced";

export function Preview({ env, draft }: { env: string; draft: GatePolicy }) {
  const t = useT();
  const apps = useQuery({ queryKey: ["dso-config-apps"], queryFn: dsoApi.config, staleTime: 60_000 });
  const [app, setApp] = useState("");
  const [request, setRequest] = useState("");
  const [version, setVersion] = useState("");
  const body = useDebounced(JSON.stringify({ app, request: request.trim(), version: version.trim(), draft }), 450);
  const run = useQuery({
    queryKey: ["gate-preview", env, body],
    enabled: app !== "",
    queryFn: () => {
      const b = JSON.parse(body) as { app: string; request: string; version: string; draft: GatePolicy };
      return gateApi.preview({
        application: b.app,
        environment: env === "*" ? "altro" : env,
        request: b.request || undefined,
        version: b.version || undefined,
        policy: b.draft,
      });
    },
    retry: false,
  });
  const o = run.data;
  return (
    <aside
      className="flex min-w-0 flex-col gap-3 border-t-2 border-rule pt-3 lg:border-t-0 lg:sticky lg:top-4 lg:max-h-[calc(100vh-2rem)] lg:self-start lg:overflow-y-auto lg:border-l lg:border-hair lg:pl-6 lg:pt-0"
      aria-label={t("settings.common.anteprima")}
    >
      <h3 className="label m-0">{t("settings.gate.whatWouldHappenNow")}</h3>
      <label className="flex flex-col gap-1">
        <span className="label">{t("settings.gate.applicazione")}</span>
        <Select className="field" value={app} onChange={(e) => setApp(e.target.value)}>
          <option value="">{t("settings.gate.chooseAnApplication")}</option>
          {(apps.data?.applications ?? []).map((a) => (
            <option key={a.id} value={a.key}>
              {a.code ? `${a.code} · ` : ""}
              {a.name}
            </option>
          ))}
        </Select>
      </label>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[1_1_120px] flex-col gap-1">
          <span className="label">{t("settings.gate.requestOptional")}</span>
          <input
            className="field font-mono"
            value={request}
            onChange={(e) => setRequest(e.target.value.toUpperCase())}
            placeholder="DEM-12"
          />
        </label>
        <label className="flex min-w-0 flex-[1_1_120px] flex-col gap-1">
          <span className="label">{t("settings.gate.versionOptional")}</span>
          <input
            className="field font-mono"
            value={version}
            onChange={(e) => setVersion(e.target.value)}
            placeholder="1.4.0"
          />
        </label>
      </div>
      {app === "" && <p className="m-0 text-[12.5px] text-muted">{t("settings.gate.chooseAnApplicationL")}</p>}
      {app !== "" && run.isFetching && !o && <p className="m-0 text-muted">{t("settings.gate.calcolo")}</p>}
      <ErrorNote error={run.error} />
      {o && (
        <div className={`flex flex-col gap-3 ${run.isFetching ? "opacity-60" : ""}`} aria-live="polite">
          <div className="flex flex-wrap items-center gap-2">
            <ResultBadge result={o.result} overridden={o.overridden} />
            {o.raw_result !== o.result && !o.overridden && (
              <span className="text-[12px] text-muted">
                {o.raw_result === "fail"
                  ? t("settings.gate.wouldBeBlocked")
                  : t("settings.gate.wouldBe", { result: o.raw_result })}
              </span>
            )}
          </div>
          <div className="text-[13px]">
            <Markdown text={o.summary} />
          </div>
          <ReasonList reasons={o.reasons} />
        </div>
      )}
    </aside>
  );
}

// ---------------------------------------------------------------------
// Chi approva gli override
