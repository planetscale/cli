package dpop

import (
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"

	qt "github.com/frankban/quicktest"
)

func decode(c *qt.C, proof string) (header, map[string]any, string, []byte) {
	parts := strings.Split(proof, ".")
	c.Assert(parts, qt.HasLen, 3)
	var h header
	var p map[string]any
	hb, err := b64.DecodeString(parts[0])
	c.Assert(err, qt.IsNil)
	c.Assert(json.Unmarshal(hb, &h), qt.IsNil)
	pb, err := b64.DecodeString(parts[1])
	c.Assert(err, qt.IsNil)
	c.Assert(json.Unmarshal(pb, &p), qt.IsNil)
	sig, err := b64.DecodeString(parts[2])
	c.Assert(err, qt.IsNil)
	return h, p, parts[0] + "." + parts[1], sig
}

func TestProof(t *testing.T) {
	c := qt.New(t)
	k, err := NewKey()
	c.Assert(err, qt.IsNil)

	proof, err := k.Proof("GET", "https://api.planetscale.com/v1/organizations?page=2#x", "tok")
	c.Assert(err, qt.IsNil)
	h, p, signingInput, sig := decode(c, proof)

	c.Assert(h.Typ, qt.Equals, "dpop+jwt")
	c.Assert(h.Alg, qt.Equals, "ML-DSA-44")
	c.Assert(h.JWK.Kty, qt.Equals, "AKP")
	c.Assert(h.JWK.Alg, qt.Equals, "ML-DSA-44")
	pubBytes, err := b64.DecodeString(h.JWK.Pub)
	c.Assert(err, qt.IsNil)
	pub, err := mldsa.NewPublicKey(mldsa.MLDSA44(), pubBytes)
	c.Assert(err, qt.IsNil)
	c.Assert(pub.Equal(k.priv.PublicKey()), qt.IsTrue)

	c.Assert(p["htu"], qt.Equals, "https://api.planetscale.com/v1/organizations")
	c.Assert(p["htm"], qt.Equals, "GET")
	ath := sha256.Sum256([]byte("tok"))
	c.Assert(p["ath"], qt.Equals, b64.EncodeToString(ath[:]))

	c.Assert(sig, qt.HasLen, mldsa.MLDSA44().SignatureSize())
	c.Assert(mldsa.Verify(pub, []byte(signingInput), sig, nil), qt.IsNil)

	proof2, err := k.Proof("GET", "https://api.planetscale.com/v1/organizations", "tok")
	c.Assert(err, qt.IsNil)
	_, p2, _, _ := decode(c, proof2)
	c.Assert(p2["jti"], qt.Not(qt.Equals), p["jti"])

	proof3, err := k.Proof("POST", "https://auth.planetscale.com/oauth/token", "")
	c.Assert(err, qt.IsNil)
	_, p3, _, _ := decode(c, proof3)
	_, hasATH := p3["ath"]
	c.Assert(hasATH, qt.IsFalse)
}

func TestProofHTU(t *testing.T) {
	k, err := NewKey()
	qt.Assert(t, err, qt.IsNil)

	for _, tt := range []struct{ in, want string }{
		{"https://api.planetscale.com", "https://api.planetscale.com/"},
		{"https://api.planetscale.com?x=1", "https://api.planetscale.com/"},
		{"https://user:pass@api.planetscale.com/v1", "https://api.planetscale.com/v1"},
		{"https://api.planetscale.com/v1/a%2Fb?x", "https://api.planetscale.com/v1/a%2Fb"},
	} {
		t.Run(tt.in, func(t *testing.T) {
			c := qt.New(t)
			proof, err := k.Proof("GET", tt.in, "")
			c.Assert(err, qt.IsNil)
			_, p, _, _ := decode(c, proof)
			c.Assert(p["htu"], qt.Equals, tt.want)
		})
	}
}

func TestParseKeyRoundTrip(t *testing.T) {
	c := qt.New(t)
	k, err := NewKey()
	c.Assert(err, qt.IsNil)
	pemData, err := k.MarshalPEM()
	c.Assert(err, qt.IsNil)

	k2, err := ParseKey(pemData)
	c.Assert(err, qt.IsNil)
	c.Assert(k2.priv.Equal(k.priv), qt.IsTrue)
	c.Assert(k2.jwk(), qt.Equals, k.jwk())
}
