// Conferme dell'organigramma: che cosa succede archiviando un'unità o togliendone una persona.
import type { Source } from "../types";

export default {
  "organization.unitEffects.archive.question": "Archiviare «{name}»?",
  "organization.unitEffects.archive.blocked": {
    one: "Per archiviarla, archivia o sposta prima l'unità che sta sotto: {names}.",
    other: "Per archiviarla, archivia o sposta prima le {count} unità che stanno sotto: {names}.",
  },
  "organization.unitEffects.archive.people": {
    one: "La persona che ne fa parte perde gli accessi che ha grazie a questa unità.",
    other: "Le {count} persone che ne fanno parte perdono gli accessi che hanno grazie a questa unità.",
  },
  "organization.unitEffects.archive.manager": "Il responsabile è {name}: non la guida più finché resta archiviata.",
  "organization.unitEffects.archive.work": {
    one: "1 lavoro ancora aperto resta assegnato a questa unità.",
    other: "{count} lavori ancora aperti restano assegnati a questa unità.",
  },
  "organization.unitEffects.archive.budget": "Il suo budget di {amount} ({period}) resta assegnato a lei.",
  "organization.unitEffects.archive.restore": "Puoi ripristinarla quando vuoi.",
  "organization.unitEffects.remove.question": "Togliere {name} da «{unit}»?",
  "organization.unitEffects.remove.manager":
    "{name} è il responsabile: «{unit}» resta senza, finché non ne scegli un altro.",
} satisfies Source;
