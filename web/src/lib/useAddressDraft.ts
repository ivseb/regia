import { useState } from "react";

/**
 * Il testo di un campo che si conferma con Invio o con un pulsante e poi sta nell'indirizzo. Se l'indirizzo cambia
 * da fuori (un link, «indietro», un azzeramento) il campo lo segue, e non torna attivo un testo già tolto.
 */
export function useAddressDraft(value: string) {
  const [draft, set] = useState({ from: value, text: value });
  if (draft.from !== value) set({ from: value, text: value });
  return [draft.from === value ? draft.text : value, (text: string) => set({ from: value, text })] as const;
}
