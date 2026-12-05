-- I rilasci scartati dal filtro dei tag (per esempio il tag del chart Helm, «servizio-0.10.17»,
-- pubblicato accanto a quello del servizio) lasciavano il loro deploy, senza rilascio: quel deploy
-- risultava la versione che gira nell'ambiente. Un deploy con source 'release' esiste solo per il
-- suo rilascio: senza, si toglie. Da qui in poi lo fa PruneReleases.
delete from deployments where source = 'release' and release_id is null;
