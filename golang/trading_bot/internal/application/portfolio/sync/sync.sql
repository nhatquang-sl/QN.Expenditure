-- name: GetExchangeCredentials :many
SELECT user_id, api_key_enc, api_secret_enc, passphrase_enc, key_version
FROM exchange_credentials
ORDER BY user_id;

-- name: DeleteAccountBalancesForUser :exec
DELETE FROM account_balances
WHERE user_id = $1;

-- name: InsertAccountBalance :exec
INSERT INTO account_balances (id, user_id, asset, total, available, locked, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: MarkCredentialsUsed :exec
UPDATE exchange_credentials
SET last_used_at = $2,
    last_error   = NULL
WHERE user_id = $1;

-- name: MarkCredentialsFailed :exec
UPDATE exchange_credentials
SET last_error = $2
WHERE user_id = $1;
