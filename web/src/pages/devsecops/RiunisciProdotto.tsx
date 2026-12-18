// «È lo stesso prodotto di un'altra applicazione?»: riunisce in questa le altre applicazioni di terze parti
// che sono copie dello stesso software (internal/modules/devsecops/products.go). Prima della conferma il
// server dice quali servizi passano e quali dichiarazioni «non ci riguarda» cambiano portata.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Application } from "../../api";
import { dsoApi } from "../../devsecopsApi";
import { tr } from "../../i18n/core";
import { OptionSelect } from "../../select";
import { ErrorNote } from "../../ui";

export function RiunisciProdotto({ refKey, title }: { refKey: string; title: string }) {
  const [open, setOpen] = useState(false);
  if (!open) {
    return (
      <button type="button" className="btn self-start py-1.5" onClick={() => setOpen(true)}>
        {tr("applicazione.prodotto.apri")}
      </button>
    );
  }
  return <Riunisci refKey={refKey} title={title} onClose={() => setOpen(false)} />;
}

function Riunisci({ refKey, title, onClose }: { refKey: string; title: string; onClose: () => void }) {
  const qc = useQueryClient();
  const [scelte, setScelte] = useState<string[]>([]);
  const apps = useQuery({ queryKey: ["applications", "da-riunire"], queryFn: () => api.applications() });
  const options = (apps.data?.items ?? [])
    .filter((a) => a.origin === "third_party" && !a.joined_into && a.key !== refKey && a.id !== refKey)
    .map((a) => ({ value: a.id, label: a.name, detail: a.code || a.key }));
  const prev = useQuery({
    queryKey: ["dso-join", refKey, scelte],
    queryFn: () => dsoApi.join(refKey, scelte, true),
    enabled: scelte.length > 0,
    gcTime: 0,
  });
  const join = useMutation({
    mutationFn: () => dsoApi.join(refKey, scelte, false),
    onSuccess: async () => {
      await qc.invalidateQueries();
      onClose();
    },
  });
  const p = scelte.length > 0 ? prev.data : undefined;
  return (
    <form
      className="flex min-w-0 flex-col gap-3 border border-hair p-3"
      data-testid="riunisci"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        join.mutate();
      }}
    >
      <p className="m-0 max-w-2xl text-[13px] text-muted">{tr("applicazione.prodotto.spiega", { title })}</p>
      {apps.data && options.length === 0 ? (
        <p className="m-0">{tr("applicazione.prodotto.nessuna")}</p>
      ) : (
        <label className="flex min-w-0 max-w-xl flex-col gap-1">
          <span className="label">{tr("applicazione.prodotto.scegli")}</span>
          <OptionSelect
            multiple
            options={options}
            value={scelte}
            onChange={setScelte}
            placeholder={tr("applicazione.prodotto.cerca")}
            aria-label={tr("applicazione.prodotto.scegli")}
          />
        </label>
      )}
      {p && (
        <div className="flex flex-col gap-1 text-[13px]" data-testid="riunisci-anteprima">
          <ul className="m-0 flex list-none flex-col p-0">
            {p.applications.map((a) => (
              <li key={a.key} className="border-b border-hair py-1">
                <span className="font-semibold">{a.title}</span>{" "}
                <span className="text-muted">
                  {a.services.length
                    ? tr("applicazione.prodotto.passano", { count: a.services.length, elenco: a.services.join(", ") })
                    : tr("applicazione.prodotto.senza_servizi")}
                </span>
              </li>
            ))}
          </ul>
          {p.statements_lost > 0 && (
            <p className="m-0 max-w-2xl font-semibold text-flag">
              {tr("applicazione.prodotto.vex_perse", { count: p.statements_lost })}
            </p>
          )}
          {p.statements_gained > 0 && (
            <p className="m-0 max-w-2xl font-semibold text-flag">
              {tr("applicazione.prodotto.vex_estese", { count: p.statements_gained, title })}
            </p>
          )}
          <p className="m-0 max-w-2xl text-muted">{tr("applicazione.prodotto.ritirate")}</p>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={!p || prev.isFetching || join.isPending}>
          {tr("applicazione.prodotto.conferma", { title })}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {tr("applicazione.prodotto.annulla")}
        </button>
      </div>
      <ErrorNote error={apps.error ?? (scelte.length > 0 ? prev.error : null) ?? join.error} />
    </form>
  );
}

/** Nella pagina di un'applicazione riunita in un'altra: dice dov'è finita. */
export function RiunitaIn({ app }: { app: Application }) {
  if (!app.joined_into) return null;
  return (
    <p className="m-0 max-w-2xl border-l-2 border-flag pl-3" data-testid="riunita-in">
      {tr("applicazione.prodotto.riunita_in")}{" "}
      <Link to="/e/$key" params={{ key: app.joined_into }} className="font-semibold">
        {app.joined_into_title}
      </Link>
      . <span className="text-muted">{tr("applicazione.prodotto.riunita_spiega")}</span>
    </p>
  );
}
