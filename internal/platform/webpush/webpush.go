package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	recordSize = 4096
	// maxPlain è quanto testo entra in un solo record, che è tutto ciò che i servizi accettano.
	maxPlain = recordSize - 16 - 1 - 86
	// tokenLife sta sotto le 24 ore che i servizi ammettono al massimo.
	tokenLife = 12 * time.Hour
)

var (
	// ErrEndpoint: l'indirizzo del dispositivo non è di un servizio conosciuto.
	ErrEndpoint = errors.New("indirizzo del dispositivo non ammesso")
	// ErrGone: il dispositivo non riceve più avvisi (permesso tolto, browser reinstallato).
	ErrGone = errors.New("il dispositivo non riceve più avvisi")
	// ErrKeys: le chiavi del dispositivo non sono valide.
	ErrKeys = errors.New("chiavi del dispositivo non valide")
)

// Service è un servizio che consegna gli avvisi per conto di un browser.
type Service struct {
	Key   string // google, microsoft, apple, mozilla
	Host  string // nome da aprire nel firewall
	Probe string // indirizzo da interrogare per sapere se si raggiunge
}

// Services è l'elenco chiuso dei servizi: l'indirizzo lo manda il browser di chi è entrato, e senza elenco il server
// chiamerebbe qualunque nome gli venga dato.
var Services = []Service{
	{Key: "google", Host: "fcm.googleapis.com", Probe: "https://fcm.googleapis.com/"},
	{Key: "microsoft", Host: "*.notify.windows.com", Probe: "https://wns2-par02p.notify.windows.com/"},
	{Key: "apple", Host: "*.push.apple.com", Probe: "https://web.push.apple.com/"},
	{Key: "mozilla", Host: "*.push.services.mozilla.com", Probe: "https://updates.push.services.mozilla.com/"},
}

func (s Service) match(host string) bool {
	if suffix, wild := strings.CutPrefix(s.Host, "*"); wild {
		return strings.HasSuffix(host, suffix) && len(host) > len(suffix)
	}
	return host == s.Host
}

// ServiceOf dice a quale servizio appartiene un indirizzo; falso se a nessuno.
func ServiceOf(endpoint string) (Service, bool) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return Service{}, false
	}
	for _, s := range Services {
		if s.match(strings.ToLower(u.Hostname())) {
			return s, true
		}
	}
	return Service{}, false
}

// Device è l'indirizzo di un browser con le chiavi per scrivergli.
type Device struct {
	Endpoint string
	P256dh   []byte // punto non compresso, 65 byte
	Auth     []byte // 16 byte
}

// Valid controlla indirizzo e chiavi di un dispositivo.
func (c *Client) Valid(d Device) error {
	if !c.allowed(d.Endpoint) {
		return ErrEndpoint
	}
	if _, err := ecdh.P256().NewPublicKey(d.P256dh); err != nil || len(d.Auth) != 16 {
		return ErrKeys
	}
	return nil
}

// Message è un avviso da consegnare.
type Message struct {
	Body   []byte
	TTL    time.Duration // per quanto il servizio lo tiene se il dispositivo è spento
	Urgent bool
}

// KeyPurpose distingue il segreto degli avvisi dagli altri che nascono dalla stessa chiave applicativa.
const KeyPurpose = "browser-push"

// Client firma, cifra e consegna gli avvisi.
type Client struct {
	key     *ecdsa.PrivateKey
	public  []byte
	subject string
	http    *http.Client
	// allowed decide a quali indirizzi si scrive; le prove lo sostituiscono con il loro servizio finto.
	allowed func(endpoint string) bool
	now     func() time.Time
}

// New prepara il client. seed è un segreto dell'istanza da 32 byte, da cui nasce sempre la stessa chiave: cambiarla
// renderebbe inutili tutti i dispositivi registrati. subject è l'indirizzo pubblico di Regia, che i servizi chiedono per
// sapere chi scrive.
func New(seed []byte, subject string, client *http.Client) (*Client, error) {
	key, err := deriveKey(seed)
	if err != nil {
		return nil, err
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(subject, "https://") {
		subject = "https://localhost"
	}
	// Un servizio non rimanda altrove: seguire un rinvio porterebbe fuori dall'elenco.
	direct := *client
	direct.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{key: key, public: public, subject: subject, http: &direct, now: time.Now,
		allowed: func(e string) bool { _, ok := ServiceOf(e); return ok }}, nil
}

// AllowEndpoints sostituisce l'elenco dei servizi ammessi. Serve solo alle prove.
func (c *Client) AllowEndpoints(allowed func(string) bool) { c.allowed = allowed }

// PublicKey è la chiave che il browser vuole per registrarsi.
func (c *Client) PublicKey() string { return base64.RawURLEncoding.EncodeToString(c.public) }

func deriveKey(seed []byte) (*ecdsa.PrivateKey, error) {
	// Quasi ogni valore di 32 byte è una chiave valida: il giro serve ai pochissimi che non lo sono.
	for i := range 8 {
		raw, err := hkdf.Key(sha256.New, seed, nil, "regia/webpush/"+strconv.Itoa(i), 32)
		if err != nil {
			return nil, err
		}
		if key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw); err == nil {
			return key, nil
		}
	}
	return nil, errors.New("impossibile ricavare la chiave degli avvisi")
}

// token è la firma che dice al servizio chi manda l'avviso (RFC 8292).
func (c *Client) token(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{u.Scheme + "://" + u.Host, c.now().Add(tokenLife).Unix(), c.subject})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signed := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + enc.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, c.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signed + "." + enc.EncodeToString(sig), nil
}

// encrypt cifra il testo per il solo dispositivo che lo riceve (RFC 8291): il servizio che lo consegna non può leggerlo.
func encrypt(d Device, plain []byte, ephemeral *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plain) > maxPlain {
		return nil, fmt.Errorf("avviso troppo lungo: %d byte", len(plain))
	}
	peer, err := ecdh.P256().NewPublicKey(d.P256dh)
	if err != nil {
		return nil, ErrKeys
	}
	shared, err := ephemeral.ECDH(peer)
	if err != nil {
		return nil, err
	}
	local := ephemeral.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, d.Auth, "WebPush: info\x00"+string(d.P256dh)+string(local), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(local)))
	out = append(out, local...)
	// Il byte 2 chiude l'ultimo record: qui ce n'è sempre uno solo.
	return gcm.Seal(out, nonce, append(append([]byte{}, plain...), 2), nil), nil
}

// StatusError è un rifiuto del servizio.
type StatusError struct{ Status int }

// Error dice con quale stato HTTP il servizio ha rifiutato l'avviso.
func (e StatusError) Error() string {
	return "il servizio degli avvisi ha risposto " + strconv.Itoa(e.Status)
}

// Temporary dice se vale la pena riprovare: il servizio è occupato o in errore, non è l'avviso a essere sbagliato.
func Temporary(err error) bool {
	var st StatusError
	if errors.As(err, &st) {
		return st.Status == http.StatusTooManyRequests || st.Status >= 500
	}
	return !errors.Is(err, ErrGone) && !errors.Is(err, ErrEndpoint) && !errors.Is(err, ErrKeys)
}

// Send consegna un avviso a un dispositivo.
func (c *Client) Send(ctx context.Context, d Device, m Message) error {
	if err := c.Valid(d); err != nil {
		return err
	}
	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	body, err := encrypt(d, m.Body, ephemeral, salt)
	if err != nil {
		return err
	}
	token, err := c.token(d.Endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(m.TTL.Seconds())))
	req.Header.Set("Authorization", "vapid t="+token+", k="+c.PublicKey())
	if m.Urgent {
		req.Header.Set("Urgency", "high")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return cause(err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode >= 300:
		return StatusError{Status: res.StatusCode}
	}
	return nil
}

// Reach prova a raggiungere un servizio dal server: qualunque risposta, anche un rifiuto, dice che la strada è aperta.
func (c *Client) Reach(ctx context.Context, s Service) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Probe, nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return cause(err)
	}
	return res.Body.Close()
}

// cause toglie l'indirizzo dall'errore: contiene l'identificativo segreto del dispositivo e finirebbe nei log.
func cause(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}
