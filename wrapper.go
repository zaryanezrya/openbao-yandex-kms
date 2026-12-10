package yandexkms

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	wrapping "github.com/openbao/go-kms-wrapping/v2"
	kmscrypto "github.com/yandex-cloud/go-genproto/yandex/cloud/kms/v1"
)

const WrapperType wrapping.WrapperType = "yandexkms"

type Wrapper struct {
	config  Config
	client  SymmetricCryptoClient
	close   func(context.Context) error
	factory ClientFactory
}

func NewWrapper() *Wrapper {
	return &Wrapper{factory: newYandexClient}
}

func (w *Wrapper) Type(context.Context) (wrapping.WrapperType, error) {
	return WrapperType, nil
}

func (w *Wrapper) SetConfig(ctx context.Context, options ...wrapping.Option) (*wrapping.WrapperConfig, error) {
	opts, err := wrapping.GetOpts(options...)
	if err != nil {
		return nil, fmt.Errorf("parse OpenBao options: %w", err)
	}
	values := opts.WithConfigMap
	for name := range values {
		switch name {
		case "key_id", "authorized_key_path", "endpoint":
		default:
			return nil, fmt.Errorf("unknown Yandex KMS option %q", name)
		}
	}
	config := Config{
		KeyID:             values["key_id"],
		AuthorizedKeyPath: values["authorized_key_path"],
		Endpoint:          values["endpoint"],
	}
	if opts.WithKeyId != "" {
		if config.KeyID != "" && config.KeyID != opts.WithKeyId {
			return nil, errors.New("conflicting Yandex KMS key_id values")
		}
		config.KeyID = opts.WithKeyId
	}
	if config.KeyID == "" {
		return nil, errors.New("Yandex KMS key_id is required")
	}
	if config.AuthorizedKeyPath == "" {
		return nil, errors.New("Yandex authorized_key_path is required")
	}
	if !filepath.IsAbs(config.AuthorizedKeyPath) {
		return nil, errors.New("Yandex authorized_key_path must be absolute")
	}
	if strings.Contains(config.Endpoint, "://") || strings.ContainsAny(config.Endpoint, " \t\r\n") {
		return nil, errors.New("Yandex endpoint must be host:port without a URL scheme")
	}
	factory := w.factory
	if factory == nil {
		factory = newYandexClient
	}
	clientCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	client, closeClient, err := factory(clientCtx, config)
	if err != nil {
		return nil, err
	}
	w.config = config
	w.client = client
	w.close = closeClient
	return &wrapping.WrapperConfig{
		Metadata: map[string]string{"key_id": config.KeyID},
	}, nil
}

func (w *Wrapper) KeyId(context.Context) (string, error) {
	if w.config.KeyID == "" {
		return "", errors.New("Yandex KMS wrapper is not configured")
	}
	return w.config.KeyID, nil
}

func (w *Wrapper) Encrypt(ctx context.Context, plaintext []byte, options ...wrapping.Option) (*wrapping.BlobInfo, error) {
	if w.client == nil {
		return nil, errors.New("Yandex KMS wrapper is not configured")
	}
	opts, err := wrapping.GetOpts(options...)
	if err != nil {
		return nil, fmt.Errorf("parse encrypt options: %w", err)
	}
	keyID := w.config.KeyID
	if opts.WithKeyId != "" {
		keyID = opts.WithKeyId
	}
	requestCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	var response *kmscrypto.SymmetricEncryptResponse
	err = retryOperation(requestCtx, func() error {
		var err error
		response, err = w.client.Encrypt(requestCtx, &kmscrypto.SymmetricEncryptRequest{
			KeyId:      keyID,
			Plaintext:  plaintext,
			AadContext: opts.WithAad,
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("Yandex KMS encrypt: %w", err)
	}
	if response == nil || len(response.Ciphertext) == 0 {
		return nil, errors.New("Yandex KMS encrypt returned empty ciphertext")
	}
	responseKeyID := response.KeyId
	if responseKeyID == "" {
		responseKeyID = keyID
	}
	return &wrapping.BlobInfo{
		Ciphertext: response.Ciphertext,
		KeyInfo:    &wrapping.KeyInfo{KeyId: responseKeyID},
	}, nil
}

func (w *Wrapper) Decrypt(ctx context.Context, ciphertext *wrapping.BlobInfo, options ...wrapping.Option) ([]byte, error) {
	if w.client == nil {
		return nil, errors.New("Yandex KMS wrapper is not configured")
	}
	if ciphertext == nil || len(ciphertext.Ciphertext) == 0 {
		return nil, errors.New("Yandex KMS decrypt requires non-empty ciphertext")
	}
	opts, err := wrapping.GetOpts(options...)
	if err != nil {
		return nil, fmt.Errorf("parse decrypt options: %w", err)
	}
	keyID := w.config.KeyID
	if ciphertext.KeyInfo != nil && ciphertext.KeyInfo.KeyId != "" {
		keyID = ciphertext.KeyInfo.KeyId
	}
	if opts.WithKeyId != "" {
		keyID = opts.WithKeyId
	}
	requestCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	var response *kmscrypto.SymmetricDecryptResponse
	err = retryOperation(requestCtx, func() error {
		var err error
		response, err = w.client.Decrypt(requestCtx, &kmscrypto.SymmetricDecryptRequest{
			KeyId:      keyID,
			Ciphertext: ciphertext.Ciphertext,
			AadContext: opts.WithAad,
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("Yandex KMS decrypt: %w", err)
	}
	if response == nil || len(response.Plaintext) == 0 {
		return nil, errors.New("Yandex KMS decrypt returned empty plaintext")
	}
	return response.Plaintext, nil
}

func (w *Wrapper) Finalize(ctx context.Context, _ ...wrapping.Option) error {
	if w.close == nil {
		return nil
	}
	return w.close(ctx)
}
