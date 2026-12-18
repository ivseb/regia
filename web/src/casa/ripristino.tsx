// «Torna a questa versione» (docs/torna-versione.md; sviluppo: docs/sviluppo/torna-versione.md).
//
// Tre strade, un solo punto in cui si legge la risposta del salvataggio (`esitoRipristino`):
//   - processi: «Riporta la vN in bozza» (pages/RiportaVersione.tsx);
//   - «Chi approva»: «Torna a questa versione» (pages/chiApprova/ChiApprova.tsx);
//   - impostazioni senza versioni: «Ripristina questi valori» (RipristinaValori, qui sotto).
// Ogni ripristino chiama la funzione di salvataggio di sempre: se un salvataggio diventa una
// proposta da approvare (quattro occhi), `esitoRipristino` lo dice con il link alla proposta.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { adminApi, type RestoreChange } from "../adminApi";
import { ErrorNote } from "../ui";
import { lookup, tr } from "../i18n/core";
import { isProposed } from "../quattroOcchiModel";
import { useT } from "../i18n/react";

/** Come è andato il salvataggio di un ripristino: in vigore subito, o proposta da approvare. */
export type Esito = { kind: "salvato"; testo: string } | { kind: "proposta"; testo: string; id: string };

/**
 * L'unico punto che legge la risposta del salvataggio di un ripristino. Se la modifica è
 * sensibile e chi ripristina non amministra, il salvataggio diventa una proposta (quattro occhi,
 * risposta `{proposed: true, proposal_id}`): il ripristino aspetta un secondo responsabile.
 */
export function esitoRipristino(risposta: unknown, testo: string): Esito {
  if (isProposed(risposta)) {
    const id = String((risposta as { proposal_id?: unknown }).proposal_id ?? "");
    return { kind: "proposta", testo: tr("configurazione.ripristino.proposta"), id };
  }
  return { kind: "salvato", testo };
}

// Un ripristino di processo svuota il salvataggio automatico dell'editor: altrimenti, al
// rimontarsi, l'editor riscriverebbe nella bozza i suoi cambiamenti non salvati.
let saltaSalvataggio: string | null = null;
export const evitaSalvataggioEditor = (chiave: string) => void (saltaSalvataggio = chiave);
export function haDaSaltareSalvataggio(chiave: string): boolean {
  const s = saltaSalvataggio === chiave;
  if (s) saltaSalvataggio = null;
  return s;
}

/** Nome leggibile di un campo: l'impostazione (primo pezzo) e, sotto, le parti del percorso. */
export function nomeCampo(field: string): string {
  const [first, ...rest] = field.split(".");
  const base = lookup(`configurazione.ripristino.campo.${first}`) ?? first;
  if (rest.length === 0) return base;
  const parti = rest.map((p) =>
    /^\d+$/.test(p) ? `#${Number(p) + 1}` : (lookup(`configurazione.ripristino.parte.${p}`) ?? p),
  );
  return `${base} · ${parti.join(" · ")}`;
}

/** Un valore in parole: sì/no per i booleani, «(vuoto)» per niente. */
export function valoreLeggibile(v: string, t: ReturnType<typeof useT>): string {
  if (v === "") return t("configurazione.ripristino.vuoto");
  if (v === "true") return t("configurazione.ripristino.si");
  if (v === "false") return t("configurazione.ripristino.no");
  return v;
}

export function EsitoRipristino({ esito }: { esito: Esito }) {
  const t = useT();
  if (esito.kind === "proposta") {
    return (
      <p role="status" className="m-0 text-[13px]" data-testid="esito-ripristino">
        {esito.testo}{" "}
        {esito.id && (
          <Link to="/configurazione/modifiche/$id" params={{ id: esito.id }} className="underline">
            {t("configurazione.ripristino.propostaLink")}
          </Link>
        )}
      </p>
    );
  }
  return (
    <p role="status" className="m-0 text-[13px] text-ok" data-testid="esito-ripristino">
      {esito.testo}
    </p>
  );
}

/** Tabella «Cosa cambia»: impostazione, valore di ora, valore dopo il ripristino. */
export function TabellaCambi({ changes }: { changes: RestoreChange[] }) {
  const t = useT();
  return (
    <div className="min-w-0 overflow-x-auto">
      <table className="w-full border-collapse text-[13px]" data-testid="ripristino-cambi">
        <thead>
          <tr className="text-left text-[12px] text-muted">
            <th scope="col" className="border-b border-rule py-1 pr-3 font-semibold">
              {t("configurazione.ripristino.col.campo")}
            </th>
            <th scope="col" className="border-b border-rule py-1 pr-3 font-semibold">
              {t("configurazione.ripristino.col.ora")}
            </th>
            <th scope="col" className="border-b border-rule py-1 font-semibold">
              {t("configurazione.ripristino.col.dopo")}
            </th>
          </tr>
        </thead>
        <tbody>
          {changes.map((c) => (
            <tr key={c.field} className="border-b border-hair align-top">
              <td className="py-1 pr-3 [overflow-wrap:anywhere]">{nomeCampo(c.field)}</td>
              <td className="py-1 pr-3 text-muted [overflow-wrap:anywhere]">{valoreLeggibile(c.from, t)}</td>
              <td className="py-1 font-semibold [overflow-wrap:anywhere]">{valoreLeggibile(c.to, t)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/**
 * «Ripristina questi valori» su un evento di modifica: anteprima («Cosa cambia», con le modifiche
 * venute dopo) e conferma. Si monta solo sugli eventi `restorable`.
 */
export function RipristinaValori({ seq }: { seq: number }) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [esito, setEsito] = useState<Esito | null>(null);
  const preview = useQuery({
    queryKey: ["config-restore", seq],
    queryFn: () => adminApi.restorePreview(seq),
    enabled: open,
    retry: false,
    staleTime: 0,
  });
  const run = useMutation({
    mutationFn: () => adminApi.restore(seq),
    onSuccess: (r) => {
      setEsito(esitoRipristino(r, t("configurazione.ripristino.fatto")));
      setOpen(false);
      void qc.invalidateQueries();
    },
  });
  if (esito) return <EsitoRipristino esito={esito} />;
  if (!open) {
    return (
      <button
        type="button"
        className="inline-flex min-h-11 w-fit items-center text-[13px] text-accent underline md:min-h-0"
        onClick={() => setOpen(true)}
        data-testid="ripristina-valori"
      >
        {t("configurazione.ripristino.button")}
      </button>
    );
  }
  const d = preview.data;
  return (
    <div
      className="mt-1 flex min-w-0 flex-col gap-2 border-l-2 border-accent pl-3"
      role="group"
      aria-label={t("configurazione.ripristino.title")}
      data-testid="ripristino-pannello"
    >
      <p className="m-0 text-[13px] font-semibold">{t("configurazione.ripristino.title")}</p>
      <p className="m-0 text-[12.5px] text-muted">{t("configurazione.ripristino.intro")}</p>
      {preview.isPending && (
        <p className="m-0 text-[12.5px] text-muted">{t("configurazione.ripristino.caricamento")}</p>
      )}
      <ErrorNote error={preview.error} />
      {d && (
        <>
          <span className="label">{t("configurazione.ripristino.cosaCambia")}</span>
          {d.changes.length > 0 ? (
            <TabellaCambi changes={d.changes} />
          ) : (
            <p className="m-0 text-[13px] text-muted">{t("configurazione.ripristino.nulla")}</p>
          )}
          {d.newer > 0 && (
            <p className="m-0 text-[12.5px] text-flag" data-testid="ripristino-altre">
              {t("configurazione.ripristino.newer", { count: d.newer })}
            </p>
          )}
        </>
      )}
      <ErrorNote error={run.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={!d || d.changes.length === 0 || run.isPending}
          onClick={() => run.mutate()}
          data-testid="ripristina-conferma"
        >
          {t("configurazione.ripristino.conferma")}
        </button>
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t("configurazione.ripristino.annulla")}
        </button>
      </div>
    </div>
  );
}
