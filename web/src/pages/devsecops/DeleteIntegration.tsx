// «Elimina» di un collegamento con uno strumento esterno: prima di confermare si legge che cosa si perde e le strade che
// non perdono niente (cambiare la chiave, disattivare).
import { ConfirmStep } from "../../components/ConfirmStep";
import { useT } from "../../i18n/react";
import { integrationLosses, type IntegrationContents } from "./deleteIntegrationModel";

export function DeleteIntegration({
  name,
  active,
  contents,
  pending,
  onConfirm,
}: {
  name: string;
  active: boolean;
  contents: IntegrationContents;
  pending: boolean;
  onConfirm: () => void;
}) {
  const t = useT();
  return (
    <ConfirmStep
      danger
      label={t("connections.delete.label")}
      question={t("connections.delete.question", { name })}
      confirmLabel={t("connections.delete.confirm")}
      effects={integrationLosses(contents)}
      disabled={pending}
      onConfirm={onConfirm}
      testId="elimina-integrazione"
    >
      <p className="m-0 text-[13px]">
        {active ? t("connections.delete.insteadActive") : t("connections.delete.instead")}
      </p>
    </ConfirmStep>
  );
}
