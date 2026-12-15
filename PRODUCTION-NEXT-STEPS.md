# PQC Infrastructure Public v1 — transition notes

## Important security status

This package is a development transition, not a production-certified release.

The uploaded source archive contained `pqc-chain/node.key`. The source code confirms this file is used as the ML-DSA-65 private-key seed. Treat that validator identity as compromised. This rebuilt source package intentionally omits `node.key` and the compiled `pqcca` binary. It preserves `chain.json` and `node.pub` for read-only historical verification.

Do not run `pqc-chain init` against the existing data directory. Do not delete or overwrite `chain.json`. Do not publish the old validator key.

## Offline Root / Online Intermediate workflow

1. On the online CA host, build the CA source and run:
   `./pqcca prepare-intermediate`
2. Transfer only `intermediate.csr.pem` to the offline Root CA machine.
3. On the offline machine, place the CSR beside `root-cert.pem` and `root-key.pem`, then run:
   `./pqcca sign-intermediate intermediate.csr.pem`
4. Transfer only `intermediate-cert.pem` back to the online CA host.
5. Keep `intermediate-key.pem` only on the online CA host, mode 0600.
6. The online host can then run `./pqcca issue NODE-001`. Register leaf certificates using the updated chain command with all three certificates: `pqc-chain register-cert CERT.pem intermediate-cert.pem root-cert.pem`.

The offline Root CA private key must never be copied to the online host. Keep offline backups and a documented recovery ceremony.

## Limitations not yet solved

- The chain's current `verify` checks each block's self-declared public key and signature, but does not establish that the key belongs to an authorized validator.
- `chain.json` is a single-file local ledger; it has no distributed consensus, peer authentication, durable database transactions, or multi-host replication.
- Seven validator identities and a Byzantine-fault-tolerant consensus protocol are not implemented in this transition package.
- Certificate revocation, CRL/OCSP, API authentication, MFA, RBAC, CSRF defenses, rate limits, monitoring, and security audit are not implemented here.
- Do not expose the current CLI or web panel to the public Internet.

## Before any public deployment

1. Design and implement a trusted validator registry and key rotation.
2. Select and formally specify a consensus protocol; test partitions, equivocation, replay, and Byzantine behavior.
3. Move the ledger to transactional storage with atomic commits and recovery.
4. Implement revocation and certificate status checking.
5. Harden the web/API boundary (TLS, MFA, RBAC, CSRF, strict origin checks, rate limiting, audit).
6. Conduct independent cryptographic and application security reviews.
7. Run multi-operator, multi-host testnet before mainnet.
