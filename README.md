# OpenBao Yandex Cloud KMS plugin

[![MIT License](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

Минимальная независимая реализация external KMS wrapper для OpenBao `2.7.3`. Это не production release и не изменение текущего OpenBao static seal в hive. Код не использует `yandex-cloud/vault-kms-wrapper`.

## Реализовано

- Официальный `go-kms-wrapping/plugin/v2` entrypoint с `WrapperFactoryFunc`.
- `SetConfig`, `Type`, `KeyId`, `Encrypt`, `Decrypt`, `Finalize` из `go-kms-wrapping/v2 v2.9.0`.
- Yandex symmetric KMS encrypt/decrypt с `key_id` и AAD.
- Service account authorized key JSON через официальный Yandex SDK; endpoint SDK является optional.
- Десятисекундные client/operation timeouts и ошибки с operation context.
- Максимум три попытки с bounded exponential backoff только для временных gRPC errors; permanent KMS errors не скрываются.
- Authorized key перечитывается при каждом IAM token exchange, поэтому обновление файла подхватывается при следующем refresh без рестарта plugin.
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

## CI и release flow

Workflow `.github/workflows/ci.yml` на каждом push/PR выполняет module verification, vet, tests, pinned `govulncheck`, source SBOM, проверку tracked artifacts и два одинаковых static build. Облачные credentials не нужны. `govulncheck` закреплён на upstream commit `ef4cb2f7cae47fe3e21fc596455f694951867b29`: release `v1.1.4` несовместим с Go `1.27.5`, а выбранный commit использует совместимый `x/tools`.

Push ветки сам по себе ничего не публикует. После semver tag `vX.Y.Z` сначала проходит тот же `verify`, затем `release`:

- создаёт версионированный linux/amd64 binary, `SHA256SUMS`, binary SBOM и GitHub build provenance;
- публикует GitHub Release с `IMAGE_DIGESTS.txt`;
- собирает единственный plugin OCI image с binary в `/` и `ENTRYPOINT`, без производного OpenBao image;
- использует GHCR и `GITHUB_TOKEN`, добавляет BuildKit provenance и keyless cosign signatures;
- не создаёт `latest` и не требует Yandex credentials.

Единственный планируемый image: `ghcr.io/zaryanezrya/openbao-yandex-kms:vX.Y.Z`. После release hive использует значение `plugin=` из `IMAGE_DIGESTS.txt`, а не только tag. Проверка cosign/provenance и SHA-256 остаётся частью staging gates. В этом репозитории подготовлен workflow, но release и image ещё не опубликованы.

## OpenBao staging config example

Используется штатный OCI auto-download OpenBao `2.7.3`, без производного image и ручного копирования binary. Подставьте digest из release `IMAGE_DIGESTS.txt` и SHA-256 binary из `SHA256SUMS`. Не применяйте этот пример к текущему hive static seal.

```hcl
plugin_directory = "/opt/openbao/plugins"
plugin_auto_download = true
plugin_download_behavior = "fail"

plugin "kms" "yandexkms" {
  image     = "ghcr.io/zaryanezrya/openbao-yandex-kms:vX.Y.Z@sha256:REPLACE_WITH_PLUGIN_DIGEST"
  sha256sum = "REPLACE_WITH_BINARY_SHA256"
}

seal "yandexkms" {
  key_id              = "REPLACE_WITH_STAGING_KMS_KEY_ID"
  authorized_key_path = "/etc/hive-infra/yandex-kms-key.json"
  # endpoint         = "api.cloud.yandex.net:443"
}
```

- `plugin_auto_download = true` разрешает скачивание при startup/SIGHUP; KMS plugins не регистрируются через API в sealed state.
- `plugin_download_behavior = "fail"` делает ошибку скачивания fail-closed и останавливает startup.
- `image` закреплён одновременно по version tag и immutable OCI digest.
- `sha256sum` — SHA-256 **binary**, не OCI image digest. OpenBao повторно проверяет binary на диске перед запуском; эта проверка не устраняет TOCTOU полностью.
- `plugin_directory` должен быть доступен OpenBao для сохранения verified binary.
- GHCR registry нужен при первом старте и обновлении, если binary отсутствует в локальном cache. Недоступность registry при таком startup является ошибкой.
- Yandex KMS остаётся отдельной runtime dependency: доступность GHCR не заменяет credentials, сеть и доступность KMS.
- `key_id` обязателен.
- `authorized_key_path` обязателен и должен быть абсолютным. Файл должен быть доступен только OpenBao administrator/root, рекомендуемый mode `0600`.
- `endpoint` optional, формат `host:port` без URL scheme. По умолчанию SDK использует Yandex Cloud API endpoint.

Framework references: [OpenBao declarative plugins](https://github.com/openbao/openbao/blob/v2.7.3/website/content/docs/configuration/plugins.mdx), [OpenBao AWS KMS entrypoint](https://github.com/openbao/openbao-plugins/tree/main/kms/aws), [Yandex Go SDK](https://github.com/yandex-cloud/go-sdk).

## IAM

Создайте staging service account и authorized key отдельно через обычный Yandex Cloud workflow. Назначьте только `kms.keys.encrypterDecrypter`, предпочтительно на конкретный staging symmetric key, как описано в [Yandex KMS access management](https://yandex.cloud/en/docs/kms/security/). Не назначайте `kms.admin`, cloud/folder admin или права на создание ключей этому plugin.

Plugin не создаёт KMS keys, service accounts, authorized keys и не изменяет IAM. Сейчас поддерживается только service account authorized key file; metadata service, OAuth и статический IAM token не используются.

## License

Исходники распространяются по [MIT License](LICENSE). Copyright: `2026 ivan@sha.run`.

## Ограничения

- Поддерживаются только Yandex symmetric KMS encrypt/decrypt; нет asymmetric keys, key management, HA или дополнительных seal features.
- Плагин не выполнял live Yandex или OpenBao seal/unseal. Нет production readiness claim.
- Нет собственных метрик или tracing. SDK отвечает за IAM token exchange и caching; замена authorized key применяется при следующем token refresh, а не при каждом KMS request.
- OCI packaging и release automation подготовлены, но не выполнялись на GitHub и не проверены live.

## Live staging gates

1. Создать отдельный staging key/account с минимальной role и проверить encrypt/decrypt через plugin wrapper.
2. Проверить SHA-256 binary и запуск external plugin на изолированном OpenBao.
3. Выполнить init → seal → restart → unseal на staging и подтвердить восстановление root key.
4. Проверить неверный key ID, отозванные credentials, недоступный KMS и timeout; убедиться в понятных ошибках и отсутствии secrets в logs.
5. Проверить KMS key rotation, старые ciphertext и rollback на отдельном staging state.
6. Только после этого отдельным изменением рассматривать миграцию hive seal; этот репозиторий пока сохраняет static auto-unseal.
