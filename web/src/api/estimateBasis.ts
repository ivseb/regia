/** La stima accanto a cui si legge un importo. `estimate_check` manca se nell'organizzazione nessuno verifica le stime. */
export type EstimateBasis = {
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_check?: "verified" | "unverified" | "changed";
  verified_by?: string;
};
