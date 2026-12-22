import { ApiError } from "../http";
import { useT } from "../i18n/react";

export function ErrorNote({ error }: { error: unknown }) {
  const t = useT();
  if (!error) return null;
  const msg = error instanceof ApiError ? error.message : t("errors.network");
  return (
    <p role="alert" className="text-danger">
      <span className="font-semibold">{t("common.errorLabel")}: </span>
      {msg}
    </p>
  );
}
