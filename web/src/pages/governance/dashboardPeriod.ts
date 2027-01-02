import type { DashFilter } from "../../api/reportApi";

/** Il periodo finisce prima di cominciare: finché è così i numeri non si chiedono e lo si dice accanto alle date. */
export const reversedPeriod = (f: DashFilter) => !!f.from && !!f.to && f.from > f.to;

/**
 * Ciò che resta dei filtri quando il server li rifiuta: un'unità o una motivazione di un indirizzo vecchio può non
 * esserci più, il periodo invece è già stato controllato e si tiene.
 */
export const withoutGone = (f: DashFilter): DashFilter => ({ from: f.from, to: f.to });
