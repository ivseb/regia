// I servizi esterni che usa un'applicazione, nella sua scheda: la stessa sezione in DevSecOps e in Architettura. Non si
// mostra se non ce ne sono e chi guarda non ne può aggiungere.
import { useState, type ReactNode } from "react";
import { SectionTitle } from "../../components/ui";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { External } from "../../api/externalsApi";
import { Sezione } from "../devsecops/parts";
import { EditDialog } from "./EditDialog";
import { useExternals, useExternalsPlace } from "./data";
import { dataText, followText, gapsText, wayText } from "./words";

export function useExternalsOf(application: string) {
  const { shown } = useExternalsPlace();
  const q = useExternals(application, shown);
  return { f: q.data, items: (q.data?.items ?? []).filter((x) => x.state !== "ours") };
}

/** application è la chiave; id serve per aggiungerne uno. card: nella scheda di Architettura, con i suoi titoli. */
export function ExternalsOfApplication({ application, id, card }: { application: string; id: string; card?: boolean }) {
  const t = useT();
  const { f, items } = useExternalsOf(application);
  const [adding, setAdding] = useState(false);
  const adds = !!f?.adds;
  if (!f || (items.length === 0 && !adds)) return null;
  return (
    <Section card={card}>
      {items.length === 0 && <p className="mt-3 mb-0 text-muted">{t("externals.of.none")}</p>}
      <ul className="m-0 list-none p-0">
        {items.map((x) => (
          <Item key={x.id} x={x} />
        ))}
      </ul>
      {adds && (
        <button type="button" className="btn btn-quiet mt-3 self-start" onClick={() => setAdding(true)}>
          {t("externals.add")}
        </button>
      )}
      {adding && <EditDialog applications={[id]} registry={f.registry} onClose={() => setAdding(false)} />}
    </Section>
  );
}

function Section({ card, children }: { card?: boolean; children: ReactNode }) {
  const t = useT();
  if (!card)
    return (
      <Sezione title={t("externals.title")} note={t("externals.of.note")} testid="external-of">
        {children}
      </Sezione>
    );
  return (
    <section className="pannello flex min-w-0 flex-col" data-testid="external-of">
      <SectionTitle>{t("externals.title")}</SectionTitle>
      {children}
    </section>
  );
}

function Item({ x }: { x: External }) {
  const t = useT();
  const follow = followText(x);
  return (
    <li className="grid grid-cols-1 gap-x-6 gap-y-1 border-b border-hair py-2.5 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1.4fr)_minmax(0,1.4fr)]">
      <span className="min-w-0 [overflow-wrap:anywhere]">
        <Link to="/external-services/$id" params={{ id: x.id }} className="nome font-semibold">
          {x.name}
        </Link>
        <span className="block text-[12.5px] text-muted">{x.purpose || wayText(x)}</span>
      </span>
      <span className="min-w-0 text-[13.5px]">{x.state === "new" ? t("externals.data.unknown") : dataText(x)}</span>
      <span className="min-w-0 text-[13.5px]">
        {x.state === "new" ? t("externals.todo.describe") : gapsText(x) || (x.state === "ok" && t("externals.fine"))}
        {follow && <span className="block text-muted">{follow}</span>}
      </span>
    </li>
  );
}
