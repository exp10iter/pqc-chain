PQC-CHAIN: первый модуль Wallet + Transfer

Содержимое:
  wallet/wallet.go       генерация ML-DSA-65 и адрес SHA3-256(public key)
  wallet/transaction.go  подписанный перевод и in-memory state transition
  wallet/transaction_test.go

Установка из корня pqc-chain:
  cp -r wallet wallet.backup  # только если каталог wallet уже существует
  cp -r /путь/к/распакованному/pqc-wallet-patch/wallet ./wallet
  go test ./wallet

Важно:
- Приватный ключ хранится только у владельца. Не отправляйте его в API.
- Суммы задаются в атомарных единицах: 1 PQC = 100000000.
- NewLedger принимает только начальные распределения и проверяет общий лимит.
- Этот пакет пока НЕ подключён к chain.json, созданию блоков, веб-API или PoS.
- Ledger пока только in-memory: перезапуск теряет его состояние. Не использовать
  для реальных средств и не открывать публично до интеграции в консенсус,
  проверки состояния при replay и атомарного хранения вместе с блоками.
- Текущий проект требует Go 1.27.4 из go.mod и crypto/mldsa.
