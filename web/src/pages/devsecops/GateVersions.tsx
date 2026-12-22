import { useHistoryPage } from "../../components/HistoryPages";
// Le versioni delle regole di un ambiente: chi le ha scritte e quando,
// a parole (modalità, override, una riga per regola: mai JSON) e «Torna a questa», che porta le
// regole nella modifica in corso: si controlla «Cosa cambia» e si pubblica, come per «Chi approva».
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { gateApi, type GatePolicyVersion } from "../../api/gateApi";
import { ErrorNote, Loading } from "../../components/ui";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { modeName, ruleLine, ruleName } from "./gateConfigModel";

export function VersionHistory({
  env,
  canRestore,
  onRestore,
}: {
  env: string;
  canRestore: boolean;
  onRestore: (v: GatePolicyVersion) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const versions = useHistoryPage(env);
  const h = useQuery({
    queryKey: ["gate-policy-history", env, versions.params],
    queryFn: () => gateApi.policyHistory(env, versions.params),
    enabled: open,
  });
  const who = (n: string | null) => n ?? t("whoApproves.approva.someone");
  return (
    <details
      className="text-[12.5px]"
      onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}
      data-testid="gate-storico"
    >
      <summary className="touch-44 inline-flex cursor-pointer items-center text-muted">
        {t("settings.gatevers.titolo")}
      </summary>
      {h.isPending && open && <Loading className="mt-1 text-muted" rows={2} />}
      <ErrorNote error={h.error} />
      {h.data && h.data.page.total <= 1 && h.data.items[0]?.current && (
        <p className="m-0 mt-1 text-muted">{t("settings.gatevers.vuoto")}</p>
      )}
      {h.data && (
        <ol className="m-0 mt-1 flex list-none flex-col gap-2.5 p-0">
          {h.data.items.map((v) => (
            <li key={v.version} className="flex min-w-0 flex-col gap-0.5 border-b border-hair pb-2 last:border-b-0">
              <span className="flex flex-wrap gap-x-2">
                <span className="font-semibold">{t("whoApproves.approva.versione", { n: v.version })}</span>
                {v.current && <span className="text-ok">{t("whoApproves.approva.inForce")}</span>}
                <span className="text-muted">
                  {v.at
                    ? t("whoApproves.approva.writtenBy", { who: who(v.by), when: fmtDateTime(v.at) })
                    : t("whoApproves.approva.iniziale")}
                </span>
                {v.replaced_at && !v.removed && (
                  <span className="text-muted">
                    {t("whoApproves.approva.replacedBy", {
                      who: who(v.replaced_by),
                      when: fmtDateTime(v.replaced_at),
                    })}
                  </span>
                )}
                {v.removed && v.replaced_at && (
                  <span className="text-flag">
                    {t("settings.gatevers.tolta", { who: who(v.replaced_by), when: fmtDateTime(v.replaced_at) })}
                  </span>
                )}
                {canRestore && !v.current && (
                  <button
                    type="button"
                    className="inline-flex min-h-11 items-center text-accent underline md:min-h-0"
                    onClick={() => onRestore(v)}
                    data-testid={`gate-torna-v${v.version}`}
                  >
                    {t("settings.gatevers.backToThis")}
                  </button>
                )}
              </span>
              <Riepilogo v={v} />
            </li>
          ))}
        </ol>
      )}
      {h.data && versions.controls(h.data.page.total, h.isFetching)}
    </details>
  );
}

/** Le regole di una versione a parole: modalità, override e una riga per regola. */
function Riepilogo({ v }: { v: GatePolicyVersion }) {
  const t = useT();
  return (
    <div className="flex min-w-0 flex-col text-muted">
      <span>
        {t("settings.gatevers.modeRow", { mode: modeName(v.mode).toLowerCase() })} ·{" "}
        {t("settings.gatevers.override", {
          stato: v.override_enabled
            ? t("settings.gatevers.overrideOn", { count: v.override_hours })
            : t("settings.gatevers.overrideOff"),
        })}
      </span>
      {v.mode !== "off" &&
        (v.rules.length === 0 ? (
          <span>{t("settings.gatevers.noRule")}</span>
        ) : (
          v.rules.map((r, i) => (
            <span key={r.id || i} className="[overflow-wrap:anywhere]">
              <span className="text-fg">{ruleName(r)}</span>: {ruleLine(r)}
            </span>
          ))
        ))}
    </div>
  );
}
