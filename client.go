package yandexkms

import (
	"context"
	"fmt"
	"time"

	kmscrypto "github.com/yandex-cloud/go-genproto/yandex/cloud/kms/v1"
	ycsdk "github.com/yandex-cloud/go-sdk"
	"github.com/yandex-cloud/go-sdk/iamkey"
	"google.golang.org/grpc"
)

const operationTimeout = 10 * time.Second

type Config struct {
	KeyID             string
	AuthorizedKeyPath string
	Endpoint          string
}

type SymmetricCryptoClient interface {
	Encrypt(context.Context, *kmscrypto.SymmetricEncryptRequest, ...grpc.CallOption) (*kmscrypto.SymmetricEncryptResponse, error)
	Decrypt(context.Context, *kmscrypto.SymmetricDecryptRequest, ...grpc.CallOption) (*kmscrypto.SymmetricDecryptResponse, error)
}

type ClientFactory func(context.Context, Config) (SymmetricCryptoClient, func(context.Context) error, error)

func newYandexClient(ctx context.Context, config Config) (SymmetricCryptoClient, func(context.Context) error, error) {
	key, err := iamkey.ReadFromJSONFile(config.AuthorizedKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read Yandex authorized key: %w", err)
	}
	credentials, err := ycsdk.ServiceAccountKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize Yandex service account credentials: %w", err)
	}
	sdk, err := ycsdk.Build(ctx, ycsdk.Config{
		Credentials:        credentials,
		DialContextTimeout: operationTimeout,
		Endpoint:           config.Endpoint,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("initialize Yandex SDK: %w", err)
	}
	return sdk.KMSCrypto().SymmetricCrypto(), sdk.Shutdown, nil
}
