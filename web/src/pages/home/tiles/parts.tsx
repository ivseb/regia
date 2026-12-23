// I pezzi comuni dei riquadri della pagina iniziale: la lettura con i suoi stati, i numeri in evidenza, le righe con
// una data e la tabella piccola.
import { createContext, useContext, useLayoutEffect, type ReactNode } from "react";
import type { UseQueryResult } from "@tanstack/react-query";
import { ErrorNote, Loading } from "../../../components/ui";
import { ApiError } from "../../../http";
import { fmtDate } from "../../../i18n/format";
import { useT } from "../../../i18n/react";

export type Read<T> = Pick<UseQueryResult<T>, "data" | "error" | "isPending">;

/** Il contenuto quando i dati ci sono; chi non può leggerli lo sa, senza un errore. */
export function TileData<T>({ q, children }: { q: Read<T>; children: (d: T) => ReactNode }) {
  const t = useT();
  if (q.data !== undefined) return children(q.data);
  if (q.isPending) return <Loading rows={3} />;
  if (q.error instanceof ApiError && [403, 404].includes(q.error.status)) return <Quiet>{t("home.notForYou")}</Quiet>;
  return <ErrorNote error={q.error} />;
}

/** Il riquadro che contiene la frase: quando non ha niente da mostrare si toglie dalla pagina (TileGrid.tsx). */
export const EmptyTile = createContext<(empty: boolean) => void>(() => {});

/** Una frase quando non c'è niente da mostrare: si legge solo mentre si sistema la vista. */
export function Quiet({ children }: { children: ReactNode }) {
  const setEmpty = useContext(EmptyTile);
  useLayoutEffect(() => {
    setEmpty(true);
    return () => setEmpty(false);
  }, [setEmpty]);
  return <p className="m-0 text-muted">{children}</p>;
}

export type Tone = "danger" | "flag" | "ok";
const TONE: Record<Tone, string> = { danger: "text-danger", flag: "text-flag", ok: "text-ok" };

export type FigureProps = { label: string; value: ReactNode; note?: ReactNode; tone?: Tone };

/** I numeri in testa a una vista. */
export function Figures({ children }: { children: ReactNode }) {
  return (
    <dl className="m-0 grid grid-cols-2 gap-x-6 gap-y-5 @3xl:auto-cols-fr @3xl:grid-flow-col @3xl:grid-cols-none">
      {children}
    </dl>
  );
}

export function Figure({ label, value, note, tone }: FigureProps) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="text-[14px]">{label}</dt>
      <dd className="m-0 flex flex-col gap-0.5">
        <span className="text-[27px] leading-tight font-bold tracking-[-0.01em] tabular [overflow-wrap:anywhere]">
          {value}
        </span>
        {note && <span className={`text-[13px] ${tone ? `font-semibold ${TONE[tone]}` : "text-muted"}`}>{note}</span>}
      </dd>
    </div>
  );
}

const shortDay = (iso: string) => fmtDate(iso, { day: "numeric", month: "short" });

export type DateRow = { key: string; date: string; content: ReactNode; note?: ReactNode };

export function DateRows({ rows }: { rows: DateRow[] }) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {rows.map((r) => (
        <li
          key={r.key}
          className="grid grid-cols-[4rem_minmax(0,1fr)] gap-3 border-b border-hair py-2.5 text-[14px] last:border-b-0"
        >
          <time dateTime={r.date} className="text-muted tabular">
            {shortDay(r.date)}
          </time>
          <span className="flex min-w-0 flex-col gap-0.5 [overflow-wrap:anywhere]">
            <span>{r.content}</span>
            {r.note && <span className="text-[13px] text-muted">{r.note}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

/** Tre colonne: che cosa, come sta, quando. Sul telefono la seconda va sotto la prima. */
export function MiniTable({
  head,
  rows,
}: {
  head: [string, string, string];
  rows: { key: string; cells: [ReactNode, ReactNode, ReactNode] }[];
}) {
  return (
    <table className="w-full border-collapse text-[14px]">
      <thead>
        <tr className="border-b border-rule text-left align-bottom text-[13px]">
          <th className="py-1.5 pr-4">{head[0]}</th>
          <th className="py-1.5 pr-4 max-sm:hidden">{head[1]}</th>
          <th className="py-1.5 text-right">{head[2]}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.key} className="border-b border-hair align-top last:border-b-0">
            <td className="min-w-0 py-2.5 pr-4 [overflow-wrap:anywhere]">
              {r.cells[0]}
              <span className="mt-0.5 block sm:hidden">{r.cells[1]}</span>
            </td>
            <td className="py-2.5 pr-4 break-words max-sm:hidden">{r.cells[1]}</td>
            <td className="py-2.5 text-right whitespace-nowrap tabular">{r.cells[2]}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export const dayOrDash = (iso: string | null | undefined) => (iso ? shortDay(iso) : "–");
