type Arc = { from: number; to: number; label: string; row: number };

/**
 * Dispone i ritorni su più righe, così due che si sovrappongono non si coprono. Si sovrappongono anche se
 * hanno in comune una sola fase: ogni ritorno parte da un lato del riquadro e arriva all'altro.
 */
export function arcsOf(items: { from: number; to: number; label: string }[]): { arcs: Arc[]; rows: number } {
  const rows: [number, number][][] = [];
  const arcs = [...items]
    .sort((a, b) => a.from - a.to - (b.from - b.to))
    .map((a) => {
      let row = rows.findIndex((r) => r.every(([x, y]) => a.from < x || a.to > y));
      if (row < 0) row = rows.push([]) - 1;
      rows[row].push([a.to, a.from]);
      return { ...a, row };
    });
  return { arcs, rows: rows.length };
}
