package main

// "make it so the system cannot lie"
// 「[Opus 5.5] Tested as a phone of its own: a test root stands in for Apple's, and a key made here for the Secure」
// 「[Opus 5.5] Enclave's. Never the person's phone.」

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/fxamacker/cbor/v2"
)

const testApp = "TEAM.nl.example.app"

// 「[Opus 5.5] testPhone is a phone's App Attest, made here: its key, the root that vouches for it, and the count it signed.」
type testPhone struct {
	t       *testing.T
	root    *x509.Certificate
	rootKey *ecdsa.PrivateKey
	key     *ecdsa.PrivateKey
	counter uint32
}

func newTestPhone(t *testing.T) *testPhone {
	t.Helper()
	rootKey, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "a test App Attestation Root"},
		NotBefore: time.Unix(1_700_000_000, 0), NotAfter: time.Unix(2_500_000_000, 0), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := x509.ParseCertificate(der)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return &testPhone{t: t, root: root, rootKey: rootKey, key: key}
}

func (p *testPhone) attesting(production bool) *attesting {
	roots := x509.NewCertPool()
	roots.AddCert(p.root)
	return &attesting{app: testApp, production: production, roots: roots}
}

func (p *testPhone) keyID() []byte {
	public, _ := p.key.PublicKey.Bytes()
	id := sha256.Sum256(public)
	return id[:]
}

func authDataOf(app string, counter uint32, aaguid, credential []byte) []byte {
	rp := sha256.Sum256([]byte(app))
	data := append(rp[:], 0x40)
	data = binary.BigEndian.AppendUint32(data, counter)
	if aaguid != nil {
		data = append(data, aaguid...)
		data = binary.BigEndian.AppendUint16(data, uint16(len(credential)))
		data = append(data, credential...)
	}
	return data
}

// 「[Opus 5.5] attestation is what App Attest says of the key over challenge, as Apple writes it; change bends one part.」
func (p *testPhone) attestation(challenge []byte, change func(app *string, counter *uint32, aaguid *[]byte, nonce *[]byte)) []byte {
	return p.attestationOf(challenge, p.keyID(), change)
}

// 「[Opus 5.5] attestationOf names credential as the key in the authenticator data.」
func (p *testPhone) attestationOf(challenge, credential []byte, change func(app *string, counter *uint32, aaguid *[]byte, nonce *[]byte)) []byte {
	p.t.Helper()
	app, counter, aaguid := testApp, uint32(0), append([]byte("appattest"), make([]byte, 7)...)
	var bent []byte
	if change != nil {
		change(&app, &counter, &aaguid, &bent)
	}
	data := authDataOf(app, counter, aaguid, credential)
	clientData := sha256.Sum256(challenge)
	nonce := sha256.Sum256(append(append([]byte{}, data...), clientData[:]...))
	said := nonce[:]
	if bent != nil {
		said = bent
	}
	inner, _ := asn1.Marshal(said)
	tagged, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 1, IsCompound: true, Bytes: inner})
	value, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true, Bytes: tagged})
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "a test key"},
		NotBefore: time.Unix(1_700_000_000, 0), NotAfter: time.Unix(2_500_000_000, 0),
		ExtraExtensions: []pkix.Extension{{Id: nonceOID, Value: value}}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, p.root, &p.key.PublicKey, p.rootKey)
	if err != nil {
		p.t.Fatal(err)
	}
	var a attestation
	a.Format = "apple-appattest"
	a.Statement.Chain = [][]byte{der, p.root.Raw}
	a.AuthData = data
	object, err := cbor.Marshal(a)
	if err != nil {
		p.t.Fatal(err)
	}
	return object
}

// 「[Opus 5.5] assertion is what the key signs over said, at its next count.」
func (p *testPhone) assertion(said []byte) string {
	p.t.Helper()
	p.counter++
	data := authDataOf(testApp, p.counter, nil, nil)
	clientData := sha256.Sum256(said)
	nonce := sha256.Sum256(append(append([]byte{}, data...), clientData[:]...))
	signed := sha256.Sum256(nonce[:])
	signature, err := ecdsa.SignASN1(rand.Reader, p.key, signed[:])
	if err != nil {
		p.t.Fatal(err)
	}
	object, _ := cbor.Marshal(assertion{Signature: signature, AuthData: data})
	return base64.StdEncoding.EncodeToString(object)
}

// 「[Opus 5.5] doorSays is what the door answers a phone saying body, with signature in its header where there is one.」
func doorSays(t *testing.T, s *service, body string, signature string) (int, map[string]json.RawMessage) {
	t.Helper()
	headers := map[string]string{}
	if signature != "" {
		headers[attestHeader] = signature
	}
	out, err := s.handle(context.Background(), invoked{RequestContext: &events.LambdaFunctionURLRequestContext{DomainName: "door"}, Headers: headers, Body: body})
	if err != nil {
		t.Fatalf("the door returned %v", err)
	}
	r := out.(events.LambdaFunctionURLResponse)
	var said map[string]json.RawMessage
	_ = json.Unmarshal([]byte(r.Body), &said)
	return r.StatusCode, said
}

func doorFor(p *testPhone) (*service, kept) {
	s, k, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.attests = p.attesting(true)
	return s, k
}

func (p *testPhone) attests(t *testing.T, s *service, phone string) {
	t.Helper()
	status, said := doorSays(t, s, `{"phone":"`+phone+`","challenge":true}`, "")
	var challenge string
	if status != http.StatusOK || json.Unmarshal(said["challenge"], &challenge) != nil {
		t.Fatalf("a challenge was answered %d: %s", status, said)
	}
	c, _ := base64.StdEncoding.DecodeString(challenge)
	body, _ := json.Marshal(heard{Phone: phone, Attest: &attestSaid{Key: base64.StdEncoding.EncodeToString(p.keyID()),
		Attestation: base64.StdEncoding.EncodeToString(p.attestation(c, nil)), Challenge: challenge}})
	if status, said := doorSays(t, s, string(body), ""); status != http.StatusAccepted {
		t.Fatalf("the key attested was answered %d: %s", status, said)
	}
}

func TestAPhoneSpeaksByTheKeyItAttestedOnceACallerVouchesForIt(t *testing.T) {
	p := newTestPhone(t)
	s, k := doorFor(p)
	token := `{"phone":"test","token":"its-token"}`
	p.attests(t, s, "test")
	if status, _ := doorSays(t, s, token, p.assertion([]byte(token))); status != http.StatusForbidden {
		t.Fatalf("a key no caller vouched for was answered %d", status)
	}
	if said := s.trust(context.Background(), "test"); said.Status != http.StatusOK {
		t.Fatalf("vouching for the key attested was answered %+v", said)
	}
	signature := p.assertion([]byte(token))
	if status, said := doorSays(t, s, token, signature); status != http.StatusOK || k["phone:test"] == nil || k["phone:test"].Token != "its-token" {
		t.Fatalf("what the key signed was answered %d: %s", status, said)
	}
	if status, _ := doorSays(t, s, token, signature); status != http.StatusForbidden {
		t.Fatalf("a signature said again was answered %d", status)
	}
	if status, _ := doorSays(t, s, token, ""); status != http.StatusForbidden {
		t.Fatalf("what no key signed was answered %d", status)
	}
	other := `{"phone":"test","token":"another"}`
	if status, _ := doorSays(t, s, other, p.assertion([]byte(token))); status != http.StatusForbidden || k["phone:test"].Token != "its-token" {
		t.Fatalf("a signature over something else was answered %d", status)
	}
	if status, _ := doorSays(t, s, `{"phone":"operator","token":"its-token"}`, p.assertion([]byte(`{"phone":"operator","token":"its-token"}`))); status != http.StatusForbidden {
		t.Fatalf("a key speaking for another phone was answered %d", status)
	}
	stranger := newTestPhone(t)
	stranger.root, stranger.rootKey = p.root, p.rootKey
	if status, _ := doorSays(t, s, token, stranger.assertion([]byte(token))); status != http.StatusForbidden {
		t.Fatalf("another key's signature was answered %d", status)
	}
}

func TestOnlyAKeyAttestedAsAppleSaysItIsKept(t *testing.T) {
	p := newTestPhone(t)
	challenge := []byte("the challenge")
	production := p.attesting(true)
	if _, err := production.attested(p.keyID(), p.attestation(challenge, nil), challenge); err != nil {
		t.Fatalf("a key attested as Apple says was refused: %v", err)
	}
	for why, bend := range map[string]func(app *string, counter *uint32, aaguid *[]byte, nonce *[]byte){
		"another app":              func(app *string, _ *uint32, _ *[]byte, _ *[]byte) { *app = "TEAM.nl.example.other" },
		"a key that signed before": func(_ *string, counter *uint32, _ *[]byte, _ *[]byte) { *counter = 1 },
		"another environment":      func(_ *string, _ *uint32, aaguid *[]byte, _ *[]byte) { *aaguid = []byte("appattestdevelop") },
		"another nonce":            func(_ *string, _ *uint32, _ *[]byte, nonce *[]byte) { *nonce = make([]byte, 32) },
	} {
		if _, err := production.attested(p.keyID(), p.attestation(challenge, bend), challenge); err == nil {
			t.Errorf("a key attested for %s was kept", why)
		}
	}
	if _, err := production.attested(p.keyID(), p.attestation(challenge, nil), []byte("another challenge")); err == nil {
		t.Error("a key attested over another challenge was kept")
	}
	other := newTestPhone(t).keyID()
	if _, err := production.attested(p.keyID(), p.attestationOf(challenge, other, nil), challenge); err == nil {
		t.Error("a key whose authenticator data names another key was kept")
	}
	if _, err := production.attested(other, p.attestationOf(challenge, other, nil), challenge); err == nil {
		t.Error("a key whose certificate holds another key than the one named was kept")
	}
	elsewhere := newTestPhone(t).attesting(true)
	if _, err := elsewhere.attested(p.keyID(), p.attestation(challenge, nil), challenge); err == nil {
		t.Error("a key whose certificate chains to another root was kept")
	}
	running, err := attestingFrom(testApp, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := running.attested(p.keyID(), p.attestation(challenge, nil), challenge); err == nil {
		t.Error("a key not attested by Apple's own root was kept by the door that runs")
	}
}

func TestAChallengeIsAttestedOverOnceAndWithinItsTime(t *testing.T) {
	p := newTestPhone(t)
	s, _ := doorFor(p)
	status, said := doorSays(t, s, `{"phone":"test","challenge":true}`, "")
	var challenge string
	if status != http.StatusOK || json.Unmarshal(said["challenge"], &challenge) != nil {
		t.Fatalf("a challenge was answered %d", status)
	}
	c, _ := base64.StdEncoding.DecodeString(challenge)
	body, _ := json.Marshal(heard{Phone: "test", Attest: &attestSaid{Key: base64.StdEncoding.EncodeToString(p.keyID()),
		Attestation: base64.StdEncoding.EncodeToString(p.attestation(c, nil)), Challenge: challenge}})
	if status, _ := doorSays(t, s, string(body), ""); status != http.StatusAccepted {
		t.Fatalf("the first attestation over it was answered %d", status)
	}
	if status, _ := doorSays(t, s, string(body), ""); status != http.StatusForbidden {
		t.Fatalf("a second attestation over it was answered %d", status)
	}
	made := []byte("a challenge this door never gave")
	body, _ = json.Marshal(heard{Phone: "test", Attest: &attestSaid{Key: base64.StdEncoding.EncodeToString(p.keyID()),
		Attestation: base64.StdEncoding.EncodeToString(p.attestation(made, nil)), Challenge: base64.StdEncoding.EncodeToString(made)}})
	if status, _ := doorSays(t, s, string(body), ""); status != http.StatusForbidden {
		t.Fatalf("an attestation over a challenge never given was answered %d", status)
	}
	clock := s.now()
	s.now = func() time.Time { return clock.Add(s.rules.Attesting) }
	if said := s.trust(context.Background(), "test"); said.Status != http.StatusNotFound {
		t.Fatalf("vouching for a key past its %s was answered %+v", s.rules.Attesting, said)
	}
}
