import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { quattroOcchiApi } from "../quattroOcchiApi";
import { useT } from "../i18n/react";

/**
 * La riga delle pagine di configurazione: se per quell'oggetto c'è una proposta in attesa,
 * lo dice e porta alla pagina della proposta. `kinds` sono le voci sensibili della pagina;
 * `objKey` restringe a un oggetto (la chiave dell'iter, del processo, dell'ambiente…).
 */
export function ProposteInAttesa({ kinds, objKey }: { kinds: string[]; objKey?: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["config-proposals", "pending"],
    queryFn: () => quattroOcchiApi.list(),
    staleTime: 15_000,
  });
  const mine = (q.data?.items ?? []).filter(
    (p) => p.status === "pending" && kinds.includes(p.sensitive_kind) && (objKey === undefined || p.key === objKey),
  );
  if (mine.length === 0) return null;
  return (
    <p
      role="status"
      className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 border-l-2 border-flag pl-3"
      data-testid="proposta-in-attesa"
    >
      <span>{t("configurazione.quattroOcchi.banner", { count: mine.length })}</span>
      <Link to="/configurazione/modifiche/$id" params={{ id: mine[0].id }} className="text-accent underline">
        {t("configurazione.quattroOcchi.banner.open")}
      </Link>
    </p>
  );
}
