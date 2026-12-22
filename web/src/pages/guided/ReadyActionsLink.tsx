// Il collegamento alle azioni pronte dalla pagina dell'oggetto: l'oggetto (e la fase) già scelti.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { ActionName } from "../../api/readyActionsApi";

export function ActionLink({
  nome,
  oggetto,
  fase,
  className,
}: {
  nome: ActionName;
  oggetto?: string;
  fase?: string;
  className?: string;
}) {
  const t = useT();
  return (
    <Link
      to="/settings/actions/$name"
      params={{ name: nome }}
      search={{ object: oggetto, stage: fase }}
      data-testid={`action-${nome}`}
      className={className ?? "inline-flex min-h-11 items-center text-accent underline md:min-h-0"}
    >
      {t(`settings.azioniPronte.vai.${nome}`)}
    </Link>
  );
}

/** Una riga di azioni pronte sotto il titolo di un oggetto. */
export function ObjectActions({ nomi, oggetto }: { nomi: ActionName[]; oggetto: string }) {
  const t = useT();
  return (
    <p className="m-0 flex flex-wrap items-baseline gap-x-5 gap-y-1 text-[13px]" data-testid="azioni-oggetto">
      <span className="text-muted">{t("settings.azioniPronte.ready_plural")}</span>
      {nomi.map((n) => (
        <ActionLink key={n} nome={n} oggetto={oggetto} />
      ))}
    </p>
  );
}
