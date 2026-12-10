package yandexkms

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"strings"
	"testing"
)

func writeAuthorizedKey(t *testing.T, path, keyID string) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(map[string]string{
		"id":                 keyID,
		"service_account_id": "service-account-1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
		})),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCredentialsReloadAuthorizedKey(t *testing.T) {
	path := t.TempDir() + "/key.json"
	credentials := reloadingCredentials{path: path}

	writeAuthorizedKey(t, path, "key-one")
	request, err := credentials.IAMTokenRequest()
	if err != nil {
		t.Fatalf("first IAMTokenRequest: %v", err)
	}
	first := request.GetJwt()

	writeAuthorizedKey(t, path, "key-two")
	request, err = credentials.IAMTokenRequest()
	if err != nil {
		t.Fatalf("second IAMTokenRequest: %v", err)
	}
	second := request.GetJwt()

	if first == second {
		t.Fatal("JWT did not change after authorized key reload")
	}
	if got := jwtHeaderKeyID(t, first); got != "key-one" {
		t.Fatalf("first key ID: %s", got)
	}
	if got := jwtHeaderKeyID(t, second); got != "key-two" {
		t.Fatalf("reloaded key ID: %s", got)
	}
}

func TestReloadErrorDoesNotLeakPrivateKey(t *testing.T) {
	const privateKey = "DO_NOT_LOG_RELOADED_PRIVATE_KEY"
	path := t.TempDir() + "/key.json"
	if err := os.WriteFile(path, []byte(`{"private_key":"`+privateKey+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (reloadingCredentials{path: path}).IAMTokenRequest()
	if err == nil {
		t.Fatal("expected invalid reloaded key error")
	}
	if strings.Contains(err.Error(), privateKey) {
		t.Fatal("reload error contains private key material")
	}
}

func jwtHeaderKeyID(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected JWT length: %d", len(parts))
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]string
	if err := json.Unmarshal(data, &header); err != nil {
		t.Fatal(err)
	}
	return header["kid"]
}
