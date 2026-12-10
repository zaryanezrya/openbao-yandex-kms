package yandexkms

import (
	"context"
	"errors"
	"fmt"
	"time"

	iam "github.com/yandex-cloud/go-genproto/yandex/cloud/iam/v1"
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

type reloadingCredentials struct {
	path string
}

func (reloadingCredentials) YandexCloudAPICredentials() {}

func (credentials reloadingCredentials) IAMTokenRequest() (*iam.CreateIamTokenRequest, error) {
	key, err := iamkey.ReadFromJSONFile(credentials.path)
	if err != nil {
		return nil, fmt.Errorf("reload Yandex authorized key: %w", err)
	}
	serviceAccount, err := ycsdk.ServiceAccountKey(key)
	if err != nil {
		return nil, fmt.Errorf("initialize reloaded Yandex credentials: %w", err)
	}
	exchangeable, ok := serviceAccount.(ycsdk.ExchangeableCredentials)
	if !ok {
		return nil, errors.New("Yandex service account credentials cannot be exchanged")
	}
	return exchangeable.IAMTokenRequest()
}

func newYandexClient(ctx context.Context, config Config) (SymmetricCryptoClient, func(context.Context) error, error) {
	key, err := iamkey.ReadFromJSONFile(config.AuthorizedKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read Yandex authorized key: %w", err)
	}
	if _, err := ycsdk.ServiceAccountKey(key); err != nil {
		return nil, nil, fmt.Errorf("initialize Yandex service account credentials: %w", err)
	}
	sdk, err := ycsdk.Build(ctx, ycsdk.Config{
		Credentials:        reloadingCredentials{path: config.AuthorizedKeyPath},
		DialContextTimeout: operationTimeout,
		Endpoint:           config.Endpoint,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("initialize Yandex SDK: %w", err)
	}
	return sdk.KMSCrypto().SymmetricCrypto(), sdk.Shutdown, nil
}
