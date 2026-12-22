// Il dialogo unico della motivazione d'ufficio (web/src/lib/byAdmin.ts, internal/engine/config/by_admin.go): quando chi
// amministra agisce al posto di qualcuno e il server chiede perché, lo dice in chiaro («stai agendo d'ufficio
// al posto di …») e raccoglie la motivazione, che resta nella storia e arriva a chi avrebbe dovuto agire.
import { useEffect, useRef, useState } from "react";
import { setByAdminAsker } from "../../lib/byAdmin";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";

export function ByAdminDialog() {
  const t = useT();
  const [who, setWho] = useState<string | null>(null);
  const [action, setAction] = useState<string | undefined>();
  const [reason, setReason] = useState("");
  const resolver = useRef<((r: string | null) => void) | null>(null);
  useEffect(() => {
    setByAdminAsker(
      (w, a) =>
        new Promise<string | null>((resolve) => {
          resolver.current?.(null);
          resolver.current = resolve;
          setReason("");
          setAction(a);
          setWho(w);
        }),
    );
    return () => setByAdminAsker(null);
  }, []);
  const close = (r: string | null) => {
    resolver.current?.(r);
    resolver.current = null;
    setWho(null);
  };
  if (who === null) return null;
  return (
    <Dialog title={t("byAdmin.dialog.title")} onClose={() => close(null)}>
      <form
        className="flex flex-col gap-3"
        data-testid="ufficio-dialogo"
        onSubmit={(e) => {
          e.preventDefault();
          if (reason.trim()) close(reason.trim());
        }}
      >
        <p className="m-0 border-l-[3px] border-flag pl-3 text-[13.5px]">
          {action === "confidential.read"
            ? t("byAdmin.dialog.confidentialRead", { who })
            : who
              ? t("byAdmin.dialog.inPlaceOf", { who })
              : t("byAdmin.dialog.generic")}
        </p>
        <label className="flex flex-col gap-1">
          <span className="label">{t("byAdmin.dialog.reason")}</span>
          <textarea
            className="field min-h-20"
            required
            maxLength={2000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary touch-44" disabled={!reason.trim()}>
            {t("byAdmin.dialog.go")}
          </button>
          <button type="button" className="btn touch-44" onClick={() => close(null)}>
            {t("byAdmin.dialog.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
