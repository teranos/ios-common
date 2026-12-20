package main

// "make it so the system cannot lie"
//
// 「[Opus 5.5] A phone speaks at the door only by the key App Attest made for it: kept in its Secure Enclave, never」
// 「[Opus 5.5] leaving it, and attested by Apple to be the app's on a real device. The service keeps the key's public」
// 「[Opus 5.5] half and the count of what it signed; a message whose signature or count is not that key's is not taken.」

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/asn1"
	"encoding/binary"

	"github.com/fxamacker/cbor/v2"
	sacred "github.com/teranos/sacred-error"
)

//go:embed apple_app_attestation_root_ca.pem
var appleAttestationRoot []byte

// 「[Opus 5.5] nonceOID is the extension of the credential certificate that carries the nonce Apple attested.」
var nonceOID = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 8, 2}

// 「[Opus 5.5] attesting is what a key is checked against: the app it must be, the environment it was made in, and the」
// 「[Opus 5.5] root its certificates must chain to.」
type attesting struct {
	// 「[Opus 5.5] app is the App ID: the team and the bundle, as TEAM.nl.example.app.」
	app string
	// 「[Opus 5.5] production is whether the key was made in App Attest's production environment, as TestFlight's are.」
	production bool
	roots      *x509.CertPool
}

func attestingFrom(app string, production bool) (attesting, error) {
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(appleAttestationRoot) {
		return attesting{}, sacred.New("Apple's App Attestation root did not read")
	}
	if app == "" {
		return attesting{}, sacred.New("APP_ID is not set: it names the app whose keys are taken, as TEAM.nl.example.app")
	}
	return attesting{app: app, production: production, roots: roots}, nil
}

type attestation struct {
	Format    string `cbor:"fmt"`
	Statement struct {
		Chain   [][]byte `cbor:"x5c"`
		Receipt []byte   `cbor:"receipt"`
	} `cbor:"attStmt"`
	AuthData []byte `cbor:"authData"`
}

type assertion struct {
	Signature []byte `cbor:"signature"`
	AuthData  []byte `cbor:"authenticatorData"`
}

// 「[Opus 5.5] attested reads what App Attest said of keyID over challenge, and answers the key's public half, as its」
// 「[Opus 5.5] 65 uncompressed bytes. Every check Apple names is made (DeviceCheck, Validating apps that connect to your」
// 「[Opus 5.5] server); one that fails says which.」
func (t attesting) attested(keyID, object, challenge []byte) ([]byte, error) {
	var a attestation
	if err := cbor.Unmarshal(object, &a); err != nil {
		return nil, sacred.Wrap(err, "the attestation is no CBOR of App Attest's")
	}
	if a.Format != "apple-appattest" {
		return nil, sacred.Newf("the attestation is of the format %q, and App Attest's is apple-appattest", a.Format)
	}
	if len(a.Statement.Chain) < 2 {
		return nil, sacred.Newf("the attestation carries %d certificates, and App Attest's carries the key's and Apple's", len(a.Statement.Chain))
	}
	leaf, err := x509.ParseCertificate(a.Statement.Chain[0])
	if err != nil {
		return nil, sacred.Wrap(err, "the key's certificate did not read")
	}
	between := x509.NewCertPool()
	for _, raw := range a.Statement.Chain[1:] {
		c, err := x509.ParseCertificate(raw)
		if err != nil {
			return nil, sacred.Wrap(err, "a certificate between the key's and Apple's root did not read")
		}
		between.AddCert(c)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: t.roots, Intermediates: between, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		return nil, sacred.Wrap(err, "the key's certificate does not chain to Apple's App Attestation root")
	}
	clientData := sha256.Sum256(challenge)
	nonce := sha256.Sum256(append(append([]byte{}, a.AuthData...), clientData[:]...))
	said, err := attestedNonce(leaf)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(said, nonce[:]) {
		return nil, sacred.New("the attestation is not of this challenge")
	}
	key, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, sacred.Newf("the key's certificate holds a %T, and App Attest's keys are P-256", leaf.PublicKey)
	}
	public, err := key.Bytes()
	if err != nil {
		return nil, sacred.Wrap(err, "the key's public half did not write")
	}
	if named := sha256.Sum256(public); !bytes.Equal(named[:], keyID) {
		return nil, sacred.New("the certificate is of another key than the one named")
	}
	data, err := t.authData(a.AuthData)
	if err != nil {
		return nil, err
	}
	if data.counter != 0 {
		return nil, sacred.Newf("the key has signed %d times already, and a key attested has signed nothing", data.counter)
	}
	aaguid := []byte("appattestdevelop")
	if t.production {
		aaguid = append([]byte("appattest"), make([]byte, 7)...)
	}
	if !bytes.Equal(data.aaguid, aaguid) {
		return nil, sacred.Newf("the key was made in another App Attest environment than %q", aaguid)
	}
	if !bytes.Equal(data.credential, keyID) {
		return nil, sacred.New("the attestation names another key than the one named")
	}
	return public, nil
}

func attestedNonce(leaf *x509.Certificate) ([]byte, error) {
	for _, ext := range leaf.Extensions {
		if !ext.Id.Equal(nonceOID) {
			continue
		}
		var outer asn1.RawValue
		if _, err := asn1.Unmarshal(ext.Value, &outer); err != nil {
			return nil, sacred.Wrap(err, "the attested nonce did not read")
		}
		var tagged asn1.RawValue
		if _, err := asn1.Unmarshal(outer.Bytes, &tagged); err != nil {
			return nil, sacred.Wrap(err, "the attested nonce did not read")
		}
		var nonce []byte
		if _, err := asn1.Unmarshal(tagged.Bytes, &nonce); err != nil {
			return nil, sacred.Wrap(err, "the attested nonce did not read")
		}
		return nonce, nil
	}
	return nil, sacred.New("the key's certificate carries no nonce")
}

type authData struct {
	counter    uint32
	aaguid     []byte
	credential []byte
}

// 「[Opus 5.5] authData reads what the authenticator said, checking it is of this app.」
func (t attesting) authData(raw []byte) (authData, error) {
	if len(raw) < 37 {
		return authData{}, sacred.Newf("the authenticator data is %d bytes, and it is 37 at least", len(raw))
	}
	app := sha256.Sum256([]byte(t.app))
	if !bytes.Equal(raw[:32], app[:]) {
		return authData{}, sacred.Newf("the authenticator data is of another app than %s", t.app)
	}
	d := authData{counter: binary.BigEndian.Uint32(raw[33:37])}
	if len(raw) >= 55 {
		d.aaguid = raw[37:53]
		n := int(binary.BigEndian.Uint16(raw[53:55]))
		if len(raw) < 55+n {
			return authData{}, sacred.New("the authenticator data names a key longer than it holds")
		}
		d.credential = raw[55 : 55+n]
	}
	return d, nil
}

// 「[Opus 5.5] asserted checks that the key public signed said, and answers the count it signed at: the caller takes it」
// 「[Opus 5.5] only above the count it kept.」
func (t attesting) asserted(public, said, object []byte) (uint32, error) {
	var a assertion
	if err := cbor.Unmarshal(object, &a); err != nil {
		return 0, sacred.Wrap(err, "the assertion is no CBOR of App Attest's")
	}
	data, err := t.authData(a.AuthData)
	if err != nil {
		return 0, err
	}
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), public)
	if err != nil {
		return 0, sacred.Wrap(err, "the phone's key kept here did not read")
	}
	clientData := sha256.Sum256(said)
	nonce := sha256.Sum256(append(append([]byte{}, a.AuthData...), clientData[:]...))
	signed := sha256.Sum256(nonce[:])
	if !ecdsa.VerifyASN1(key, signed[:], a.Signature) {
		return 0, sacred.New("the signature is not the phone's key's over what was said")
	}
	return data.counter, nil
}
