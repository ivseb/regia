// L'ordine di priorità delle aree toccate della richiesta (internal/modules/architecture/impacts_ordine.go).
// Ogni area mostra il suo posto; chi può modificare le aree le sposta su o giù con due pulsanti (da tastiera,
// con il nome dell'area per lo screen reader) e il salvataggio è immediato. Finché nessuna area ha un posto non si
// mostrano numeri: una riga lo dice a chi può dare l'ordine.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type Impact } from "../api";
import { useT } from "../i18n/react";

type Dir = "up" | "down";

export function useAreeOrdine(requestKey: string, impacts: Impact[], canEdit: boolean) {
  const t = useT();
  const qc = useQueryClient();
  const [said, setSaid] = useState("");
  // Dopo lo spostamento il fuoco resta sul pulsante usato (o sull'altro, se quello è arrivato in cima o in fondo).
  const focusNext = useRef<{ id: string; dir: Dir } | null>(null);
  // Un'area annullata non ha un posto e non si sposta.
  const movable = impacts.filter(
    (i) => i.state_category !== "cancelled" && !["none", "verify", "pending"].includes(i.change_kind),
  );
  const ordered = movable.some((i) => i.priority != null);
  const canMove = canEdit && movable.length >= 2;

  const save = useMutation({
    mutationFn: (v: { ids: string[]; moved?: string }) => api.reorderImpacts(requestKey, v.ids),
    onError: () => {
      focusNext.current = null;
    },
    onSuccess: (data, v) => {
      qc.setQueryData(["analysis", requestKey], data);
      qc.invalidateQueries({ queryKey: ["activity"] });
      const moved = data.impacts.find((i) => i.id === v.moved);
      setSaid(
        moved?.priority != null
          ? t("richieste.ordine.moved", {
              name: moved.application,
              n: moved.priority,
              total: data.impacts.filter((i) => i.priority != null).length,
            })
          : t("richieste.ordine.saved"),
      );
    },
  });

  const order = impacts.map((i) => i.id).join(",");
  useEffect(() => {
    const want = focusNext.current;
    if (!want || save.isPending) return;
    focusNext.current = null;
    const find = (dir: Dir) => document.querySelector<HTMLButtonElement>(`[data-sposta="${want.id}:${dir}"]`);
    const same = find(want.dir);
    (same && !same.disabled ? same : find(want.dir === "up" ? "down" : "up"))?.focus();
  }, [order, save.isPending]);

  const move = (id: string, dir: Dir) => {
    if (save.isPending) return;
    const ids = movable.map((m) => m.id);
    const at = ids.indexOf(id);
    const to = at + (dir === "up" ? -1 : 1);
    if (at < 0 || to < 0 || to >= ids.length) return;
    [ids[at], ids[to]] = [ids[to], ids[at]];
    focusNext.current = { id, dir };
    save.mutate({ ids, moved: id });
  };

  /** La cella dell'area: il posto e, per chi può, i due pulsanti. */
  const cell = (i: Impact): ReactNode => {
    const at = movable.findIndex((m) => m.id === i.id);
    const arrow = (dir: Dir, off: boolean) => (
      <button
        type="button"
        className="btn btn-quiet touch-44 px-2"
        data-sposta={`${i.id}:${dir}`}
        aria-label={t(dir === "up" ? "richieste.ordine.up" : "richieste.ordine.down", { name: i.application })}
        disabled={off}
        onClick={() => move(i.id, dir)}
      >
        <span aria-hidden="true">{dir === "up" ? "↑" : "↓"}</span>
      </button>
    );
    return (
      <td className="py-1 pr-2 whitespace-nowrap" data-testid={`area-ordine-${i.key}`}>
        <span className="inline-flex items-center gap-1">
          {ordered && at >= 0 && (
            <span className="inline-block min-w-5 font-mono tabular" data-testid="area-priorita">
              {i.priority ?? (
                <>
                  <span aria-hidden="true">—</span>
                  <span className="sr-only">{t("richieste.ordine.noPlace")}</span>
                </>
              )}
            </span>
          )}
          {canMove && at >= 0 && (
            <>
              {arrow("up", at === 0)}
              {arrow("down", at === movable.length - 1)}
            </>
          )}
        </span>
      </td>
    );
  };

  /** Senza ordine: una riga breve, solo a chi può darlo. */
  const note: ReactNode =
    canEdit && !ordered && movable.length > 0 ? (
      <p
        className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] text-muted"
        data-testid="aree-senza-ordine"
      >
        <span>
          {t("richieste.ordine.none")}
          {canMove && ` ${t("richieste.ordine.noneHow")}`}
        </span>
        <button
          type="button"
          className="btn touch-44"
          disabled={save.isPending}
          onClick={() => {
            // La riga sparisce a ordine dato: il fuoco passa ai pulsanti della prima area.
            focusNext.current = { id: movable[0].id, dir: "up" };
            save.mutate({ ids: movable.map((m) => m.id) });
          }}
        >
          {t("richieste.ordine.confirm")}
        </button>
      </p>
    ) : null;

  return {
    /** La colonna c'è se almeno un'area ha un posto, o se chi guarda può spostarle. */
    column: ordered || canMove,
    cell,
    note,
    /** Annuncio per lo screen reader dopo ogni salvataggio. */
    live: (
      <span role="status" className="sr-only" data-testid="aree-ordine-annuncio">
        {said}
      </span>
    ),
    error: save.error,
  };
}
