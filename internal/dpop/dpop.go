// Package dpop signs DPoP proofs (RFC 9449).
package dpop

import (
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/url"
	"time"
)

const (
	pemType = "PRIVATE KEY"
	alg     = "ML-DSA-44"
)

var b64 = base64.RawURLEncoding

// Key signs DPoP proofs (RFC 9449) with ML-DSA-44 (FIPS 204), using the
// JOSE "AKP" key type (RFC 9964).
type Key struct{ priv *mldsa.PrivateKey }

// NewKey generates a new ML-DSA-44 key.
func NewKey() (*Key, error) {
	priv, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		return nil, err
	}
	return &Key{priv: priv}, nil
}

// ParseKey parses a PKCS #8 ML-DSA-44 private key in a "PRIVATE KEY" PEM block.
func ParseKey(pemData []byte) (*Key, error) {
	block, _ := pem.Decode(pemData)
	if block == nil || block.Type != pemType {
		return nil, errors.New("dpop: no PRIVATE KEY PEM block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	priv, ok := parsed.(*mldsa.PrivateKey)
	if !ok || priv.PublicKey().Parameters() != mldsa.MLDSA44() {
		return nil, errors.New("dpop: key is not an ML-DSA-44 key")
	}
	return &Key{priv: priv}, nil
}

// MarshalPEM encodes the key as PKCS #8 in a "PRIVATE KEY" PEM block.
func (k *Key) MarshalPEM() ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(k.priv)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemType, Bytes: der}), nil
}

type jwk struct {
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Pub string `json:"pub"`
}

type header struct {
	Typ string `json:"typ"`
	Alg string `json:"alg"`
	JWK jwk    `json:"jwk"`
}

type payload struct {
	JTI string `json:"jti"`
	HTM string `json:"htm"`
	HTU string `json:"htu"`
	IAT int64  `json:"iat"`
	ATH string `json:"ath,omitempty"`
}

func (k *Key) jwk() jwk {
	return jwk{Kty: "AKP", Alg: alg, Pub: b64.EncodeToString(k.priv.PublicKey().Bytes())}
}

// Proof returns a DPoP proof JWT for a request. accessToken may be empty,
// for example on the token request itself.
func (k *Key) Proof(method, rawURL, accessToken string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	// htu is the HTTP target URI (RFC 9110 section 7.1): no userinfo, query,
	// or fragment, and an empty path is sent as "/".
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	if u.Path == "" {
		u.Path, u.RawPath = "/", ""
	}

	jti := make([]byte, 16)
	if _, err := rand.Read(jti); err != nil {
		return "", err
	}
	p := payload{JTI: b64.EncodeToString(jti), HTM: method, HTU: u.String(), IAT: time.Now().Unix()}
	if accessToken != "" {
		sum := sha256.Sum256([]byte(accessToken))
		p.ATH = b64.EncodeToString(sum[:])
	}

	h, err := json.Marshal(header{Typ: "dpop+jwt", Alg: alg, JWK: k.jwk()})
	if err != nil {
		return "", err
	}
	pl, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	signingInput := b64.EncodeToString(h) + "." + b64.EncodeToString(pl)
	sig, err := k.priv.Sign(nil, []byte(signingInput), nil)
	if err != nil {
		return "", err
	}
	return signingInput + "." + b64.EncodeToString(sig), nil
}
