// Package rauthy is a thin HTTP client for the Rauthy admin API (/auth/v1),
// together with the value constraints Rauthy enforces on OIDC clients and on
// the password policy. PasswordPolicy.Validate goes further than Rauthy: it
// also rejects two policies Rauthy saves but no password can satisfy (see its
// doc). The request and response types, and the contract tests that check
// them against Rauthy's own OpenAPI document, track Rauthy v0.36.2. The client
// authenticates with a Rauthy API key and retries transient failures (see
// WithRetryPolicy); ExampleNew shows a minimal use.
package rauthy
