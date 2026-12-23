// Il dialogo unico con cui si corregge un dato bloccato: da che valore a che valore, che cosa si muove
// altrove, chi lo saprà, e il motivo. Lo apre http.ts quando il server lo chiede (lib/correction.ts).
import { useEffect, useRef, useState } from "react";
import { setCorrectionAsker, type CorrectionAsk, type CorrectionChange } from "../lib/correction";
import { correctionValue } from "../lib/correctionValue";
import { useT } from "../i18n/react";
import { Dialog } from "./work-ui";

export function CorrectionDialog() {
  const t = useT();
  const [ask, setAsk] = useState<CorrectionAsk | null>(null);
  const [reason, setReason] = useState("");
  const resolver = useRef<((r: string | null) => void) | null>(null);
  useEffect(() => {
    setCorrectionAsker(
      (a) =>
        new Promise<string | null>((resolve) => {
          resolver.current?.(null);
          resolver.current = resolve;
          setReason(a.reason ?? "");
          setAsk(a);
        }),
    );
    return () => setCorrectionAsker(null);
  }, []);
  if (!ask) return null;
  const close = (r: string | null) => {
    resolver.current?.(r);
    resolver.current = null;
    setAsk(null);
  };
  const told = ask.told.slice(0, 4).join(", ");
  const others = ask.told.length - 4;
  return (
    <Dialog title={t("correction.title", { key: ask.key })} onClose={() => close(null)}>
      <form
        className="flex flex-col gap-3"
        data-testid="correzione-dialogo"
        onSubmit={(e) => {
          e.preventDefault();
          if (reason.trim()) close(reason.trim());
        }}
      >
        <p className="m-0 text-muted">{t("correction.stays", { phase: ask.phase })}</p>
        <dl className="m-0 flex flex-col gap-3">
          {ask.changes.map((c) => (
            <Change key={c.key} c={c} />
          ))}
        </dl>
        <label className="flex flex-col gap-1">
          <span className="label">{t("correction.reason")}</span>
          <textarea
            className="field min-h-20"
            required
            autoFocus
            maxLength={2000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
        {ask.told.length > 0 && (
          <p className="m-0 text-[13px] text-muted">
            {others > 0
              ? t("correction.toldMore", { names: told, count: others })
              : t("correction.told", { names: told })}
          </p>
        )}
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary touch-44" disabled={!reason.trim()}>
            {t("correction.go")}
          </button>
          <button type="button" className="btn touch-44" onClick={() => close(null)}>
            {t("correction.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function Change({ c }: { c: CorrectionChange }) {
  const t = useT();
  const to = correctionValue(c.kind, c.to);
  return (
    <div>
      <dt className="text-[13px] text-muted">{c.name}</dt>
      <dd className="m-0 font-semibold [overflow-wrap:anywhere]">
        <span className="font-normal line-through">{correctionValue(c.kind, c.from)}</span>
        <span aria-hidden="true"> → </span>
        <span className="sr-only"> {t("correction.becomes")} </span>
        {to}
      </dd>
      {c.effect && (
        <dd className="m-0 mt-1 border-l-[3px] border-flag pl-3 text-[13px]">
          {c.to.value == null ? t("correction.effect.noUnit") : t("correction.effect.unit", { to })}{" "}
          {c.effect.key === "unit_linked" &&
            (c.effect.names?.length
              ? t("correction.effect.linked", { names: c.effect.names.join(", ") })
              : t("correction.effect.linkedHidden"))}
        </dd>
      )}
    </div>
  );
}
