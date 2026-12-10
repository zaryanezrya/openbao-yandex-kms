# OpenBao Yandex Cloud KMS plugin

Минимальная независимая реализация external KMS wrapper для OpenBao `2.7.3`. Это не production release и не изменение текущего OpenBao static seal в hive. Код не использует `yandex-cloud/vault-kms-wrapper`.

## Реализовано

- Официальный `go-kms-wrapping/plugin/v2` entrypoint с `WrapperFactoryFunc`.
- `SetConfig`, `Type`, `KeyId`, `Encrypt`, `Decrypt`, `Finalize` из `go-kms-wrapping/v2 v2.9.0`.
- Yandex symmetric KMS encrypt/decrypt с `key_id` и AAD.
- Service account authorized key JSON через официальный Yandex SDK; endpoint SDK является optional.
- Десятисекундные client/operation timeouts и ошибки с operation context.
- Нет вывода authorized key, private key, IAM token или plaintext в логи.
- Mock unit tests и отдельный gRPC plugin handshake через официальный `plugintest`.

## Pinned toolchain и dependencies

- Go toolchain: `go1.27.5`; module language version: `go 1.27.0`.
- OpenBao plugin framework: `plugin/v2 v2.4.0`, matching OpenBao `2.7.3`.
- Yandex genproto: `v0.77.0`.
- Yandex SDK: commit `9017a6755177018deea71c2f6a70921919ab898f`, pseudo-version `v0.31.1-0.20260504074737-9017a6755177`.

Yandex SDK tag `v2.99.0` указывает на этот commit, но не может быть указан в `go.mod`: module path не имеет `/v2`, поэтому Go требует v0/v1. Pseudo-version на полный commit используется намеренно. Все transitive versions и checksums закреплены в `go.mod`/`go.sum`.

## Build

Из корня репозитория `openbao-yandex-kms`:

```bash
export GOTOOLCHAIN=local
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' \
  -o bin/openbao-plugin-kms-yandex ./cmd/openbao-plugin-kms-yandex
sha256sum bin/openbao-plugin-kms-yandex
```

Используйте Go `1.27.5`. `go.sum` обязателен. Для воспроизводимого результата повторите build с той же ОС, архитектурой и toolchain; не коммитьте `bin/`.

## OpenBao staging config example

Сначала установите binary в `plugin_directory`, вычислите SHA-256 и подставьте его в конфигурацию. Не применяйте этот пример к текущему hive static seal.

```hcl
plugin_directory = "/opt/openbao/plugins"

plugin "kms" "yandexkms" {
  command   = "openbao-plugin-kms-yandex"
  version   = "v0.1.0"
  sha256sum = "REPLACE_WITH_BINARY_SHA256"
}

seal "yandexkms" {
  key_id              = "REPLACE_WITH_STAGING_KMS_KEY_ID"
  authorized_key_path = "/etc/hive-infra/yandex-kms-key.json"
  # endpoint         = "api.cloud.yandex.net:443"
}
```

- `key_id` обязателен.
- `authorized_key_path` обязателен и должен быть абсолютным. Файл должен быть доступен только OpenBao administrator/root, рекомендуемый mode `0600`.
- `endpoint` optional, формат `host:port` без URL scheme. По умолчанию SDK использует Yandex Cloud API endpoint.
- `sha256sum` в `plugin` — SHA-256 **binary**, не OCI image digest. OpenBao проверяет его перед запуском; это не устраняет TOCTOU полностью.
- Binary и authorized key должны быть установлены до запуска OpenBao. KMS plugin нельзя зарегистрировать позже через API в sealed state.

Framework references: [OpenBao declarative plugins](https://github.com/openbao/openbao/blob/v2.7.3/website/content/docs/configuration/plugins.mdx), [OpenBao AWS KMS entrypoint](https://github.com/openbao/openbao-plugins/tree/main/kms/aws), [Yandex Go SDK](https://github.com/yandex-cloud/go-sdk).

## IAM

Создайте staging service account и authorized key отдельно через обычный Yandex Cloud workflow. Назначьте только `kms.keys.encrypterDecrypter`, предпочтительно на конкретный staging symmetric key, как описано в [Yandex KMS access management](https://yandex.cloud/en/docs/kms/security/). Не назначайте `kms.admin`, cloud/folder admin или права на создание ключей этому plugin.

Plugin не создаёт KMS keys, service accounts, authorized keys и не изменяет IAM. Сейчас поддерживается только service account authorized key file; metadata service, OAuth и статический IAM token не используются.

## Ограничения

- Поддерживаются только Yandex symmetric KMS encrypt/decrypt; нет asymmetric keys, key management, HA или дополнительных seal features.
- Плагин не выполнял live Yandex или OpenBao seal/unseal. Нет production readiness claim.
- Нет собственных retry/backoff, метрик, tracing, credential rotation или OCI packaging. SDK отвечает за IAM token exchange.
- Нет LICENSE: перед публикацией владелец должен явно выбрать лицензию. Не публиковать plugin до этого решения.

## Live staging gates

1. Создать отдельный staging key/account с минимальной role и проверить encrypt/decrypt через plugin wrapper.
2. Проверить SHA-256 binary и запуск external plugin на изолированном OpenBao.
3. Выполнить init → seal → restart → unseal на staging и подтвердить восстановление root key.
4. Проверить неверный key ID, отозванные credentials, недоступный KMS и timeout; убедиться в понятных ошибках и отсутствии secrets в logs.
5. Проверить KMS key rotation, старые ciphertext и rollback на отдельном staging state.
6. Только после этого отдельным изменением рассматривать миграцию hive seal; этот репозиторий пока сохраняет static auto-unseal.
