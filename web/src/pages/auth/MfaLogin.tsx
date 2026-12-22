import { useEffect, useRef, useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import type { Me } from "../../api";
import { mfaApi } from "../../api/authApi";
import { ErrorNote } from "../../components/ErrorNote";
import { useT } from "../../i18n/react";
import { CodeField, QR, RecoveryCodes } from "./MfaFields";

/** Secondo passo del login: codice (o codice di recupero), oppure attivazione obbligatoria. */
export function MfaLoginStep({
  setup,
  onDone,
  onCancel,
}: {
  setup: boolean;
  onDone: (me: Me) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [codes, setCodes] = useState<{ me: Me; list: string[] } | null>(null);
  const begin = useMutation({ mutationFn: mfaApi.challengeSetup });
  const verify = useMutation({ mutationFn: () => mfaApi.verify(code), onSuccess: onDone });
  const confirm = useMutation({
    mutationFn: () => mfaApi.challengeConfirm(code),
    onSuccess: (r) => setCodes({ me: r.me, list: r.recovery_codes }),
  });
  const { mutate: startSetup } = begin;
  // Una sola richiesta: ogni chiamata genera un segreto nuovo e annulla il precedente.
  const started = useRef(false);
  useEffect(() => {
    if (setup && !started.current) {
      started.current = true;
      startSetup();
    }
  }, [setup, startSetup]);
  const expired = [verify.error, confirm.error, begin.error].some(
    (e) => (e as { status?: number } | null)?.status === 401,
  );

  function submit(e: FormEvent) {
    e.preventDefault();
    if (setup) confirm.mutate();
    else verify.mutate();
  }

  if (codes) {
    return (
      <div className="flex flex-col gap-5">
        <h2 className="m-0 border-b-2 border-rule pb-2 text-[22px] font-bold">{t("auth.mfa.stepDoneTitle")}</h2>
        <RecoveryCodes codes={codes.list} onDone={() => onDone(codes.me)} />
        <button className="btn btn-primary justify-center py-2.5" onClick={() => onDone(codes.me)}>
          {t("auth.mfa.continue")}
        </button>
      </div>
    );
  }
  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <h2 className="m-0 border-b-2 border-rule pb-2 text-[22px] font-bold">
        {setup ? t("auth.mfa.stepSetupTitle") : t("auth.mfa.stepTitle")}
      </h2>
      {setup ? (
        <>
          <p className="m-0">{t("auth.mfa.stepSetupText")}</p>
          {begin.data && <QR setup={begin.data} />}
        </>
      ) : (
        <p className="m-0">{recovery ? t("auth.mfa.stepRecoveryPrompt") : t("auth.mfa.stepAppPrompt")}</p>
      )}
      {expired ? (
        <p role="alert" className="m-0 border-l-2 border-danger pl-3 text-danger">
          {t("auth.mfa.expired")}
        </p>
      ) : (
        <>
          <CodeField value={code} onChange={setCode} recovery={recovery} autoFocus />
          <ErrorNote error={verify.error ?? confirm.error ?? begin.error} />
          <button
            className="btn btn-primary justify-center py-2.5"
            disabled={verify.isPending || confirm.isPending || !code.trim() || (setup && !begin.data)}
          >
            {setup ? t("auth.mfa.confirmLogin") : t("auth.mfa.login")}
          </button>
        </>
      )}
      <div className="flex flex-wrap justify-between gap-3 text-[12px]">
        {!setup && !expired && (
          <button
            type="button"
            className="text-muted underline hover:text-fg"
            onClick={() => {
              setRecovery((r) => !r);
              setCode("");
            }}
          >
            {recovery ? t("auth.mfa.useApp") : t("auth.mfa.useRecovery")}
          </button>
        )}
        <button type="button" className="text-muted underline hover:text-fg" onClick={onCancel}>
          {t("auth.mfa.back")}
        </button>
      </div>
    </form>
  );
}
