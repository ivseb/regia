// Riga che rimanda alle impostazioni dell'architettura dalle pagine di lavoro.
import { Link } from "@tanstack/react-router";
import type { Key } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";

export function SettingsPointer({ k }: { k: Key }) {
  const t = useT();
  return (
    <p
      className="m-0 text-[12.5px] text-muted"
      data-testid="rimando-impostazioni"
    >
      <Trans
        k={k}
        slots={{
          link: (
            <Link
              to="/architettura/impostazioni"
              className="text-accent underline"
            >
              {t("altro.eaordine.impostazioni")}
            </Link>
          ),
        }}
      />
    </p>
  );
}
