// «Pubblica vN» dagli editor del processo: prima di pubblicare si vede la stessa anteprima di «Pubblica con una
// data», e si pubblica con la regola mostrata, così chi è già in corso fa ciò che c'è scritto.
import { useCallback, useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type TransitionRule } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { publishEffects } from "./processEffects";

type Props = {
  processKey: string;
  version: number;
  disabled: boolean;
  /** Salva la bozza, se c'è qualcosa da salvare: l'anteprima legge quella salvata. */
  saveFirst?: () => Promise<unknown>;
  onPublish: (rule: TransitionRule) => void;
};

/** Da montare con una `key` che cambia con la definizione: una modifica chiude la domanda, che non varrebbe più. */
export function PublishNow({ processKey, version, disabled, saveFirst, onPublish }: Props) {
  const t = useT();
  // Ogni apertura chiede un'anteprima nuova: nel frattempo gli elementi possono essere andati avanti.
  const [{ open, visit }, setState] = useState({ open: false, visit: 0 });
  const onOpen = useCallback(() => setState((s) => ({ open: true, visit: s.visit + 1 })), []);
  const onClose = useCallback(() => setState((s) => ({ ...s, open: false })), []);
  const q = useQuery({
    queryKey: ["processPublishNow", processKey, version, visit],
    queryFn: async () => {
      await saveFirst?.();
      return api.previewPublish(processKey, {});
    },
    enabled: open,
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const preview = open ? q.data : undefined;
  const errors = (preview?.problems ?? []).filter((p) => p.level === "error").length;
  return (
    <ConfirmStep
      label={t("settings.processEditor.publishVersion", { version })}
      question={t("settings.processEffects.publish.question", { version })}
      confirmLabel={t("settings.versioni.publishNow")}
      disabled={disabled || (open && (!preview || errors > 0))}
      effects={preview ? publishEffects(preview) : []}
      onConfirm={() => preview && onPublish(preview.plan.rule)}
      testId="pubblica"
    >
      <Opened onOpen={onOpen} onClose={onClose} />
      {!preview && !q.error && (
        <p role="status" className="m-0 text-[13px] text-muted">
          {t("settings.processEffects.publish.loading")}
        </p>
      )}
      <ErrorNote error={q.error} />
      {errors > 0 && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {t("settings.versioni.draftErrors", { count: errors })}
        </p>
      )}
      <a className="text-[12.5px] text-accent" href="#pubblica-con-data">
        {t("settings.processEffects.publish.choose")}
      </a>
    </ConfirmStep>
  );
}

/** Sta dentro la domanda: dice quando si apre e quando si chiude. */
function Opened({ onOpen, onClose }: { onOpen: () => void; onClose: () => void }) {
  useEffect(() => {
    onOpen();
    return onClose;
  }, [onOpen, onClose]);
  return null;
}
