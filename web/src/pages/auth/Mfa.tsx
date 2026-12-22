// Autenticazione a due fattori con TOTP (piano, passo 15): sezione del profilo e secondo
// passo del login. Il QR arriva dal server come SVG (nessun servizio esterno) e si mostra
// come immagine data: (la CSP lo consente), sempre scuro su bianco perché le app lo leggano.
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CodeField, QR, RecoveryCodes } from "./MfaFields";
import { mfaApi, type MfaSetup } from "../../api/adminApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { dateTime } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";

/** Sezione del profilo. */
export function MfaSection() {
  const t = useT();
  const qc = useQueryClient();
  const status = useQuery({ queryKey: ["mfa-status"], queryFn: mfaApi.status });
  const [setup, setSetup] = useState<MfaSetup | null>(null);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [action, setAction] = useState<"" | "disable" | "codes">("");
  const refresh = () => qc.invalidateQueries({ queryKey: ["mfa-status"] });
  const begin = useMutation({
    mutationFn: mfaApi.setup,
    onSuccess: (s) => {
      setSetup(s);
      setCode("");
    },
  });
  const enable = useMutation({
    mutationFn: () => mfaApi.enable(code),
    onSuccess: (r) => {
      setCodes(r.recovery_codes);
      setSetup(null);
      setCode("");
      refresh();
    },
  });
  const disable = useMutation({
    mutationFn: () => mfaApi.disable(code),
    onSuccess: () => {
      setAction("");
      setCode("");
      refresh();
    },
  });
  const regen = useMutation({
    mutationFn: () => mfaApi.recoveryCodes(code),
    onSuccess: (r) => {
      setCodes(r.recovery_codes);
      setAction("");
      setCode("");
      refresh();
    },
  });
  const s = status.data;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (setup) enable.mutate();
    else if (action === "disable") disable.mutate();
    else if (action === "codes") regen.mutate();
  }

  return (
    <section className="flex flex-col gap-4">
      <SectionTitle
        aside={s?.enabled ? <span className="text-[12px] font-semibold text-ok">{t("auth.mfa.on")}</span> : undefined}
      >
        {t("auth.mfa.title")}
      </SectionTitle>
      <ErrorNote error={status.error} />
      {codes && <RecoveryCodes codes={codes} onDone={() => setCodes(null)} />}
      {s && !s.available && <p className="m-0 text-muted">{t("auth.mfa.ssoNote")}</p>}
      {s?.available && !s.enabled && !setup && (
        <div className="flex flex-col gap-3">
          <p className="m-0 max-w-[640px]">
            {t("auth.mfa.intro")}
            {s.required && <span className="font-semibold text-flag"> {t("auth.mfa.requiredByOrg")}</span>}
          </p>
          <div>
            <button className="btn btn-primary" disabled={begin.isPending} onClick={() => begin.mutate()}>
              {t("auth.mfa.activate")}
            </button>
          </div>
          <ErrorNote error={begin.error} />
        </div>
      )}
      {setup && (
        <form onSubmit={submit} className="flex flex-col gap-4">
          <QR setup={setup} />
          <CodeField value={code} onChange={setCode} autoFocus />
          <ErrorNote error={enable.error} />
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary" disabled={enable.isPending || !code.trim()}>
              {t("auth.mfa.confirmActivate")}
            </button>
            <button type="button" className="btn" onClick={() => setSetup(null)}>
              {t("common.cancel")}
            </button>
          </div>
        </form>
      )}
      {s?.enabled && (
        <div className="flex flex-col gap-3">
          <p className="m-0">
            <Trans
              k="auth.mfa.enabledSince"
              params={{ date: dateTime(s.enabled_at) }}
              slots={{
                left: (
                  <span className={s.recovery_codes_left < 3 ? "font-semibold text-flag" : "font-semibold"}>
                    {s.recovery_codes_left}
                  </span>
                ),
              }}
            />
            {s.required && <span className="text-muted"> {t("auth.mfa.requiredPolicy")}</span>}
          </p>
          {action === "" ? (
            <div className="flex flex-wrap gap-2">
              <button
                className="btn py-1.5"
                onClick={() => {
                  setAction("codes");
                  setCode("");
                }}
              >
                {t("auth.mfa.newCodes")}
              </button>
              <button
                className="btn btn-danger py-1.5"
                disabled={s.required}
                title={s.required ? t("auth.mfa.disableBlocked") : undefined}
                onClick={() => {
                  setAction("disable");
                  setCode("");
                }}
              >
                {t("auth.mfa.disable")}
              </button>
            </div>
          ) : (
            <form onSubmit={submit} className="flex flex-col gap-3">
              <p className="m-0 text-muted">
                {action === "disable" ? t("auth.mfa.disablePrompt") : t("auth.mfa.codesPrompt")}
              </p>
              <CodeField value={code} onChange={setCode} autoFocus />
              <ErrorNote error={action === "disable" ? disable.error : regen.error} />
              <div className="flex flex-wrap gap-2">
                <button
                  className={`btn ${action === "disable" ? "btn-danger" : "btn-primary"}`}
                  disabled={disable.isPending || regen.isPending || !code.trim()}
                >
                  {action === "disable" ? t("auth.mfa.disable") : t("auth.mfa.generate")}
                </button>
                <button type="button" className="btn" onClick={() => setAction("")}>
                  {t("common.cancel")}
                </button>
              </div>
            </form>
          )}
        </div>
      )}
    </section>
  );
}
