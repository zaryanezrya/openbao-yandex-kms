# OpenBao Yandex Cloud KMS plugin

[![MIT License](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

External KMS plugin для OpenBao `2.7.3`, использующий Yandex Cloud symmetric KMS. Реализация независима и не использует код `yandex-cloud/vault-kms-wrapper`.

## Возможности

- OpenBao external KMS plugin через `go-kms-wrapping/plugin/v2`.
- KMS encrypt/decrypt с `key_id` и AAD.
- Аутентификация через authorized key service account.
- Перечитывание authorized key при обновлении IAM credentials.
- Общий 10-секундный timeout и не более трёх попыток только для временных KMS errors.
- Без вывода private keys, IAM tokens и plaintext в логи.

Это ранняя версия. Реальные Yandex KMS и OpenBao seal/unseal должны быть проверены на staging до production.

## Сборка и тесты

Требуется Go `1.27.5`:

```bash
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' \
  -o bin/openbao-plugin-kms-yandex ./cmd/openbao-plugin-kms-yandex
sha256sum bin/openbao-plugin-kms-yandex
```

Версии зависимостей закреплены в `go.mod` и `go.sum`. Каталог `bin/` не коммитится.

## Release и OCI artifact

GitHub Actions выполняет тесты, `go vet`, `govulncheck`, проверку воспроизводимой сборки и создание SBOM.

Тег `vX.Y.Z` запускает release pipeline и публикует:

- GitHub Release с binary, `SHA256SUMS`, SBOM и `IMAGE_DIGESTS.txt`;
- подписанный OCI-образ `ghcr.io/zaryanezrya/openbao-yandex-kms:vX.Y.Z` с build provenance.

Текущий release: [`v0.1.1`](https://github.com/zaryanezrya/openbao-yandex-kms/releases/tag/v0.1.1). `latest` не используется.

## Конфигурация OpenBao

OpenBao скачивает plugin через штатный OCI auto-download. Подставьте digest из `IMAGE_DIGESTS.txt` и SHA-256 бинарника из `SHA256SUMS`:

```hcl
plugin_directory = "/opt/openbao/plugins"
plugin_auto_download = true
plugin_download_behavior = "fail"

plugin "kms" "yandexkms" {
  image     = "ghcr.io/zaryanezrya/openbao-yandex-kms:v0.1.1@sha256:REPLACE_WITH_PLUGIN_DIGEST"
  sha256sum = "REPLACE_WITH_BINARY_SHA256"
}

seal "yandexkms" {
  key_id              = "REPLACE_WITH_KMS_KEY_ID"
  authorized_key_path = "/etc/openbao/yandex-kms-key.json"
}
```

- `image` должен содержать tag и immutable OCI digest.
- `sha256sum` относится к бинарнику, а не к образу.
- `fail` запрещает startup при невозможности получить непроверенный plugin.
- Registry нужен при первом запуске или обновлении, если plugin ещё не находится в локальном cache.
- `authorized_key_path` должен быть абсолютным; файл должен быть доступен только OpenBao/root с mode `0600`.
- Optional `endpoint` использует формат `host:port` без URL scheme.

Ссылки: [OpenBao plugins](https://github.com/openbao/openbao/blob/v2.7.3/website/content/docs/configuration/plugins.mdx), [Yandex Go SDK](https://github.com/yandex-cloud/go-sdk).

## IAM

Назначьте service account только `kms.keys.encrypterDecrypter`, предпочтительно на конкретный symmetric key. Не выдавайте `kms.admin` или широкие cloud/folder roles. Plugin не управляет ключами, аккаунтами или IAM.

Подробности: [Yandex KMS access management](https://yandex.cloud/en/docs/kms/security/).

## Ограничения

- Поддерживаются только Yandex symmetric KMS encrypt/decrypt.
- Нет собственных метрик, tracing или управления ключами.
- Обновление authorized key применяется при следующем IAM token refresh, а не при каждом KMS request.
- Plugin не устраняет необходимость доступности Yandex KMS при OpenBao startup/recovery.

Перед production проверьте на изолированном staging:

1. Реальные encrypt/decrypt с минимальной IAM role.
2. OpenBao init → seal → restart → auto-unseal.
3. Недоступность KMS, неверные credentials, timeout и отсутствие секретов в логах.
4. Смену authorized key, KMS key versions, старые ciphertext и rollback.

## License

[MIT](LICENSE), copyright `2026 ivan@sha.run`.
