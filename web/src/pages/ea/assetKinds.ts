import { tr, type Key } from "../../i18n/core";

const NAMES: Record<string, Key> = {
  product: "governance.architecture.prodotto",
  service: "governance.architecture.servizio",
  channel: "governance.architecture.canale",
  capability: "governance.architecture.capacita",
  other: "governance.architecture.altro",
};
/** Che cosa può essere un asset logico: prodotto, servizio, canale… */
export const ASSET_KINDS = Object.keys(NAMES);
export const assetKindName = (kind: string) => (NAMES[kind] ? tr(NAMES[kind]) : kind);
