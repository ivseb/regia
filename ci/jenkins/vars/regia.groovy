// A cosa serve: passo per una shared library di Jenkins. Si usa così:
//   regia('scan --dir .')
//   regia('gate --environment prod')
// e lancia l'immagine di regia-ci con Docker, passando le variabili di
// Jenkins che servono e il token preso dalle credenziali.
// Cosa va cambiato: niente nel file. In Jenkins servono:
//   - la shared library con questo file in vars/regia.groovy;
//   - le credenziali di tipo «Secret text» con id regia-token;
//   - la variabile d'ambiente REGIA_URL (per esempio nel blocco environment);
//   - Docker sull'agente.
// Stato: scritto seguendo la documentazione di Jenkins, non ancora provato su un'istanza vera.

def call(String comando, Map opzioni = [:]) {
    // «analyze» vuole l'immagine con gli strumenti per il codice.
    String predefinita = comando.startsWith('analyze') ? 'ghcr.io/ivseb/regia-ci:analyze' : 'ghcr.io/ivseb/regia-ci:latest'
    String immagine = opzioni.immagine ?: predefinita
    String credenziale = opzioni.credenziale ?: 'regia-token'
    String socket = opzioni.dockerSocket ? '-v /var/run/docker.sock:/var/run/docker.sock' : ''
    // Il comando passa per una variabile d'ambiente: non entra nel testo dello script.
    withEnv(["REGIA_COMANDO=${comando}", "REGIA_IMMAGINE=${immagine}", "REGIA_SOCKET=${socket}"]) {
        withCredentials([string(credentialsId: credenziale, variable: 'REGIA_TOKEN')]) {
            // Stringa tra apici singoli: Groovy non interpola, il segreto resta fuori dal testo.
            sh '''
                docker run --rm -v "$WORKSPACE:/work" -w /work $REGIA_SOCKET \
                  -e JENKINS_URL -e BUILD_URL -e BUILD_NUMBER -e JOB_NAME \
                  -e GIT_URL -e GIT_COMMIT -e GIT_BRANCH -e BRANCH_NAME -e TAG_NAME -e CHANGE_ID \
                  -e REGIA_URL -e REGIA_TOKEN -e REGIA_SERVICE -e REGIA_APPLICATION \
                  -e REGIA_VERSION -e REGIA_ENVIRONMENT -e REGIA_OPERATION \
                  -e REGIA_PLATFORM -e REGIA_EXPOSURE -e REGIA_ADDRESS \
                  "$REGIA_IMMAGINE" $REGIA_COMANDO
            '''
        }
    }
}
