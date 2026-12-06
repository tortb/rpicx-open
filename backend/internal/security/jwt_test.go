package security

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestParseRS256PEMKeys(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: func() []byte { data, _ := x509.MarshalPKCS8PrivateKey(private); return data }()})
	publicDER, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})
	parsedPrivate, err := ParseRS256PrivateKey(privatePEM)
	if err != nil {
		t.Fatal(err)
	}
	parsedPublic, err := ParseRS256PublicKey(publicPEM)
	if err != nil {
		t.Fatal(err)
	}
	if parsedPrivate.N.Cmp(private.N) != 0 || parsedPublic.N.Cmp(private.N) != 0 {
		t.Fatalf("parse error=%v", err)
	}
}
