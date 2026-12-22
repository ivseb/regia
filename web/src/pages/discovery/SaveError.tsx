import { ErrorNote } from "../../components/ui";
import { isConflict, useN } from "./notebook";

/** L'errore di un salvataggio; se la voce è cambiata nel frattempo, dice che basta riprovare. */
export function SaveError({ error }: { error: unknown }) {
  const t = useN();
  return isConflict(error) ? <p role="alert">{t("conflict.retry")}</p> : <ErrorNote error={error} />;
}
