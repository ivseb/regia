// Inizio e fine della finestra di un rilascio, nei moduli «Pianifica» e «Modifica».
import { tr } from "../../i18n/core";

export function ReleaseWindowFields({
  start,
  end,
  onStart,
  onEnd,
  testId = "finestra",
}: {
  start: string;
  end: string;
  onStart: (v: string) => void;
  onEnd: (v: string) => void;
  testId?: string;
}) {
  return (
    <>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{tr("releases.finestra.inizio")}</span>
        <input
          className="field"
          type="datetime-local"
          value={start}
          onChange={(e) => onStart(e.target.value)}
          data-testid={`${testId}-inizio`}
        />
      </label>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{tr("releases.finestra.fine")}</span>
        <input
          className="field"
          type="datetime-local"
          value={end}
          min={start || undefined}
          onChange={(e) => onEnd(e.target.value)}
          data-testid={`${testId}-fine`}
        />
      </label>
      <p className="m-0 text-[12px] text-muted sm:col-span-2">{tr("releases.finestra.aiuto")}</p>
    </>
  );
}
