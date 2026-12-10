package yandexkms

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openbao/go-kms-wrapping/plugin/v2"
	"github.com/openbao/go-kms-wrapping/plugin/v2/plugintest"
	wrapping "github.com/openbao/go-kms-wrapping/v2"
	kmscrypto "github.com/yandex-cloud/go-genproto/yandex/cloud/kms/v1"
	"google.golang.org/grpc"
)

func TestServer(t *testing.T) {
	plugintest.Server(t, &plugin.ServeOpts{
		WrapperFactoryFunc: func() wrapping.Wrapper {
			wrapper := NewWrapper()
			wrapper.factory = func(context.Context, Config) (SymmetricCryptoClient, func(context.Context) error, error) {
				return &fakeKMS{}, func(context.Context) error { return nil }, nil
			}
			return wrapper
		},
	})
}

func TestPluginHandshake(t *testing.T) {
	connection := plugintest.Client(t, "TestServer")
	instance, err := connection.Dispense("wrapper")
	if err != nil {
		t.Fatalf("Dispense: %v", err)
	}
	wrapper, ok := instance.(wrapping.Wrapper)
	if !ok {
		t.Fatalf("unexpected plugin type %T", instance)
	}
	if _, err := wrapper.SetConfig(context.Background(), wrapping.WithConfigMap(map[string]string{
		"key_id":              "key-1",
		"authorized_key_path": "/credentials/key.json",
	})); err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	wrapperType, err := wrapper.Type(context.Background())
	if err != nil || wrapperType != WrapperType {
		t.Fatalf("Type: %q, %v", wrapperType, err)
	}
}

type fakeKMS struct {
	encrypt func(context.Context, *kmscrypto.SymmetricEncryptRequest) (*kmscrypto.SymmetricEncryptResponse, error)
	decrypt func(context.Context, *kmscrypto.SymmetricDecryptRequest) (*kmscrypto.SymmetricDecryptResponse, error)
}

func (f *fakeKMS) Encrypt(ctx context.Context, request *kmscrypto.SymmetricEncryptRequest, _ ...grpc.CallOption) (*kmscrypto.SymmetricEncryptResponse, error) {
	return f.encrypt(ctx, request)
}

func (f *fakeKMS) Decrypt(ctx context.Context, request *kmscrypto.SymmetricDecryptRequest, _ ...grpc.CallOption) (*kmscrypto.SymmetricDecryptResponse, error) {
	return f.decrypt(ctx, request)
}

func configuredWrapper(t *testing.T, client SymmetricCryptoClient) (*Wrapper, *bool) {
	t.Helper()
	wrapper := NewWrapper()
	closed := false
	wrapper.factory = func(ctx context.Context, config Config) (SymmetricCryptoClient, func(context.Context) error, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("client factory has no timeout")
		}
		if config.KeyID != "key-1" || config.AuthorizedKeyPath != "/credentials/key.json" {
			t.Fatalf("unexpected config: %#v", config)
		}
		return client, func(context.Context) error {
			closed = true
			return nil
		}, nil
	}
	_, err := wrapper.SetConfig(context.Background(), wrapping.WithConfigMap(map[string]string{
		"key_id":              "key-1",
		"authorized_key_path": "/credentials/key.json",
	}))
	if err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	return wrapper, &closed
}

func TestEncryptDecrypt(t *testing.T) {
	client := &fakeKMS{
		encrypt: func(ctx context.Context, request *kmscrypto.SymmetricEncryptRequest) (*kmscrypto.SymmetricEncryptResponse, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("encrypt has no timeout")
			}
			if request.KeyId != "key-1" || string(request.AadContext) != "aad" {
				t.Fatalf("unexpected encrypt request: %#v", request)
			}
			return &kmscrypto.SymmetricEncryptResponse{
				KeyId:      "key-1",
				Ciphertext: append([]byte("encrypted:"), request.Plaintext...),
			}, nil
		},
		decrypt: func(ctx context.Context, request *kmscrypto.SymmetricDecryptRequest) (*kmscrypto.SymmetricDecryptResponse, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("decrypt has no timeout")
			}
			if request.KeyId != "key-1" || string(request.AadContext) != "aad" {
				t.Fatalf("unexpected decrypt request: %#v", request)
			}
			return &kmscrypto.SymmetricDecryptResponse{
				Plaintext: []byte(strings.TrimPrefix(string(request.Ciphertext), "encrypted:")),
			}, nil
		},
	}
	wrapper, closed := configuredWrapper(t, client)
	blob, err := wrapper.Encrypt(context.Background(), []byte("root-key"), wrapping.WithAad([]byte("aad")))
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if blob.KeyInfo.KeyId != "key-1" {
		t.Fatalf("unexpected key ID: %s", blob.KeyInfo.KeyId)
	}
	plaintext, err := wrapper.Decrypt(context.Background(), blob, wrapping.WithAad([]byte("aad")))
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if string(plaintext) != "root-key" {
		t.Fatalf("unexpected plaintext: %q", plaintext)
	}
	keyID, err := wrapper.KeyId(context.Background())
	if err != nil || keyID != "key-1" {
		t.Fatalf("KeyId: %q, %v", keyID, err)
	}
	wrapperType, err := wrapper.Type(context.Background())
	if err != nil || wrapperType != WrapperType {
		t.Fatalf("Type: %q, %v", wrapperType, err)
	}
	if err := wrapper.Finalize(context.Background()); err != nil || !*closed {
		t.Fatalf("Finalize: %v, closed=%v", err, *closed)
	}
}

func TestKMSErrors(t *testing.T) {
	client := &fakeKMS{
		encrypt: func(context.Context, *kmscrypto.SymmetricEncryptRequest) (*kmscrypto.SymmetricEncryptResponse, error) {
			return nil, errors.New("encrypt unavailable")
		},
		decrypt: func(context.Context, *kmscrypto.SymmetricDecryptRequest) (*kmscrypto.SymmetricDecryptResponse, error) {
			return nil, errors.New("decrypt denied")
		},
	}
	wrapper, _ := configuredWrapper(t, client)
	if _, err := wrapper.Encrypt(context.Background(), []byte("root-key")); err == nil || !strings.Contains(err.Error(), "encrypt unavailable") {
		t.Fatalf("expected encrypt error, got %v", err)
	}
	if _, err := wrapper.Decrypt(context.Background(), &wrapping.BlobInfo{Ciphertext: []byte("ciphertext")}); err == nil || !strings.Contains(err.Error(), "decrypt denied") {
		t.Fatalf("expected decrypt error, got %v", err)
	}
}

func TestInvalidConfig(t *testing.T) {
	tests := map[string]map[string]string{
		"missing key": {
			"authorized_key_path": "/credentials/key.json",
		},
		"missing credentials": {
			"key_id": "key-1",
		},
		"relative credentials path": {
			"key_id":              "key-1",
			"authorized_key_path": "key.json",
		},
		"endpoint with scheme": {
			"key_id":              "key-1",
			"authorized_key_path": "/credentials/key.json",
			"endpoint":            "https://api.cloud.yandex.net:443",
		},
		"unknown option": {
			"key_id":              "key-1",
			"authorized_key_path": "/credentials/key.json",
			"unknown":             "value",
		},
	}
	for name, config := range tests {
		t.Run(name, func(t *testing.T) {
			wrapper := NewWrapper()
			wrapper.factory = func(context.Context, Config) (SymmetricCryptoClient, func(context.Context) error, error) {
				t.Fatal("factory must not be called for invalid config")
				return nil, nil, nil
			}
			if _, err := wrapper.SetConfig(context.Background(), wrapping.WithConfigMap(config)); err == nil {
				t.Fatal("expected config error")
			}
		})
	}
}

func TestMissingCredentials(t *testing.T) {
	wrapper := NewWrapper()
	_, err := wrapper.SetConfig(context.Background(), wrapping.WithConfigMap(map[string]string{
		"key_id":              "key-1",
		"authorized_key_path": filepath.Join(t.TempDir(), "missing.json"),
	}))
	if err == nil || !strings.Contains(err.Error(), "read Yandex authorized key") {
		t.Fatalf("expected credentials read error, got %v", err)
	}
}

func TestCredentialErrorDoesNotLeakPrivateKey(t *testing.T) {
	const privateKey = "DO_NOT_LOG_PRIVATE_KEY"
	path := filepath.Join(t.TempDir(), "key.json")
	if err := os.WriteFile(path, []byte(`{"private_key":"`+privateKey+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wrapper := NewWrapper()
	_, err := wrapper.SetConfig(context.Background(), wrapping.WithConfigMap(map[string]string{
		"key_id":              "key-1",
		"authorized_key_path": path,
	}))
	if err == nil {
		t.Fatal("expected invalid authorized key error")
	}
	if strings.Contains(err.Error(), privateKey) {
		t.Fatal("credential error contains private key material")
	}
}
