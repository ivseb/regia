import { film, opening, type Film } from "../studio";

const F: Film = {
  id: "00-pilota",
  chapter: 0,
  title: { en: "A first look at Regia", it: "Un primo sguardo a Regia" },
  intro: { en: "Where things are, and how a request becomes work.", it: "Dove stanno le cose, e come una richiesta diventa lavoro." },
  points: { en: ["The menu and the to-do list", "The request list", "One request, from idea to production"], it: ["Il menu e «Da fare»", "L'elenco delle richieste", "Una richiesta, dall'idea alla produzione"] },
  next: { en: "Next: submitting a request from the portal.", it: "Poi: inviare una richiesta dal portale." },
};

film(F, async (s) => {
  await s.login("dm", "/da-fare");
  await opening(s, F);
  await s.step({ en: "Regia opens on your to-do list: what is waiting for you, most urgent first.", it: "Regia si apre su «Da fare»: quello che aspetta te, dal più urgente." });
  await s.step({ en: "Open Requests from the menu.", it: "Apri Richieste dal menu." }, async () => {
    await s.click(s.page.getByRole("navigation").getByRole("link", { name: s.t("Requests", "Richieste"), exact: true }).first());
  });
  await s.step({ en: "Every request shows its phase, who owns it and what it costs.", it: "Ogni richiesta mostra la fase, chi la segue e quanto costa." }, async () => {
    await s.spot(s.page.getByRole("table").first());
  });
  await s.step({ en: "Open one to see its whole story.", it: "Aprine una per vedere tutta la sua storia." }, async () => {
    await s.click(s.page.getByRole("link", { name: "DEM-3", exact: true }).first());
  });
  await s.step({ en: "The phases run across the top; the fields, the people and the history are below.", it: "Le fasi scorrono in alto; sotto ci sono i campi, le persone e la storia." }, async () => {
    await s.scroll(420);
  });
});
