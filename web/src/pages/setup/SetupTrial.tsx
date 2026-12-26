// Ultimo passo di «Inizia da qui»: una richiesta finta percorre l'iter con le persone e le regole vere, poi si annulla.
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { setupApi, type TrialCheck } from "../../api/setupApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { loc } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { dutyName } from "../../lib/whoDoesWhat";
import type { Destination } from "./setupSteps";

/** Dove si risolve ogni controllo; quelli che mancano si sistemano sul server. */
const FIX: Record<string, Destination> = {
  delegation: { to: "/settings/people", search: { tab: "owners" } },
  teamReady: { to: "/time/team" },
  discoveryCreators: { to: "/settings/discovery" },
  documents: { to: "/documents" },
  apps: { to: "/architecture", search: { tab: "applications" } },
  framework: { to: "/compliance", search: { tab: "catalogs" } },
  connector: { to: "/devsecops/vulnerabilities/prepare" },
  project: { to: "/processes" },
  colleagues: { to: "/settings/people" },
  requester: { to: "/settings/people" },
  sponsor: { to: "/settings/people" },
  duty: { to: "/settings/people", search: { tab: "duties" } },
  unit: { to: "/settings/organization" },
  create: { to: "/processes" },
  send: { to: "/processes" },
  stage: { to: "/processes" },
  route: { to: "/processes" },
};
const FIELDS = ["requester", "sponsor", "unit"] as const;

export function SetupTrial() {
  const t = useT();
  const qc = useQueryClient();
  const box = useRef<HTMLDivElement>(null);
  const [values, setValues] = useState({ requester: "", sponsor: "", unit: "" });
  useEffect(() => {
    box.current?.scrollIntoView({ block: "center" });
    box.current?.focus();
  }, []);
  const test = useMutation({
    mutationFn: () => setupApi.trial(values),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["avvio"] }),
  });
  const checks = groupDuties(test.data?.checks ?? []);
  const passed = checks.filter((c) => c.status === "ok");
  // Prima ciò che blocca, poi ciò che è solo da guardare.
  const open = [...checks.filter((c) => c.status === "blocked"), ...checks.filter((c) => c.status === "warning")];
  return (
    <div ref={box} tabIndex={-1} className="flex w-full flex-col gap-3 pt-2" data-testid="avvio-prova">
      <p className="m-0 max-w-3xl">{t("setupGuide.testHint")}</p>
      <details>
        <summary className="min-h-11 cursor-pointer text-accent">{t("setupGuide.choose")}</summary>
        <fieldset disabled={test.isPending} className="m-0 grid min-w-0 gap-3 border-0 p-0 sm:grid-cols-3">
          <legend className="sr-only">{t("setupGuide.choose")}</legend>
          {FIELDS.map((k) => (
            <label key={k} className="grid min-w-0 gap-1">
              {t(`setupGuide.${k}`)}
              <EntitySelect
                kind={k === "unit" ? "unit" : "member"}
                value={values[k]}
                noneLabel={t("setupGuide.automatic")}
                onChange={(v) => {
                  test.reset();
                  setValues({ ...values, [k]: v });
                }}
              />
            </label>
          ))}
        </fieldset>
      </details>
      <button className="btn btn-primary self-start" disabled={test.isPending} onClick={() => test.mutate()}>
        {t(test.isPending ? "setupGuide.running" : "setupGuide.run")}
      </button>
      <ErrorNote error={test.error} />
      {test.data && (
        <>
          <h3 role="status" className={`m-0 text-[16px] font-bold ${test.data.ready ? "text-ok" : "text-danger"}`}>
            {t(test.data.ready ? "setupGuide.ready" : "setupGuide.blockedTitle")}
          </h3>
          {open.length > 0 && (
            <ul className="m-0 list-none p-0">
              {open.map((c, i) => (
                <CheckRow key={i} check={c} />
              ))}
            </ul>
          )}
          {open.some((c) => !FIX[c.key]) && <p className="m-0 text-[13px] text-muted">{t("setupGuide.serverHelp")}</p>}
          {passed.length > 0 && (
            <details>
              <summary className="min-h-11 cursor-pointer">{t("setupGuide.passed", { count: passed.length })}</summary>
              <ul className="m-0 list-none p-0">
                {passed.map((c, i) => (
                  <CheckRow key={i} check={c} />
                ))}
              </ul>
            </details>
          )}
          <p className="m-0 text-[13px] text-muted">{t("setupGuide.limits")}</p>
        </>
      )}
    </div>
  );
}

/** I compiti scoperti si risolvono tutti nella stessa pagina: una riga per esito con i loro nomi, non una per compito. */
function groupDuties(checks: TrialCheck[]): TrialCheck[] {
  const duties = checks.filter((c) => c.key === "duty");
  const grouped = [...new Set(duties.map((c) => c.status))].map((status) => {
    const same = duties.filter((c) => c.status === status);
    return { ...same[0], detail: same.map((c) => dutyName(c.detail!)).join(" · ") };
  });
  return [...checks.filter((c) => c.key !== "duty"), ...grouped];
}

function CheckRow({ check: c }: { check: TrialCheck }) {
  const t = useT();
  const fix = c.status === "ok" ? undefined : FIX[c.key];
  const tone = c.status === "ok" ? "text-ok" : c.status === "blocked" ? "text-danger" : "text-flag";
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2">
      <span className="min-w-0 flex-1 basis-52">
        {t(`setupGuide.${c.key}` as Key)} {c.amount?.toLocaleString(loc())}
        {c.detail && <span className="block text-[13px] break-words text-muted">{c.detail}</span>}
      </span>
      <span className={tone}>{t(`setupGuide.${c.status}`)}</span>
      {fix && (
        <Link to={fix.to as never} search={fix.search as never} className="btn no-underline">
          {t("setupGuide.resolve")}
        </Link>
      )}
    </li>
  );
}
