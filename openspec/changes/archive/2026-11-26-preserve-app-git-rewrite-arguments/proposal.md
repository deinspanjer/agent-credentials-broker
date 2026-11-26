# Proposal

## Why

A Git destination can contain `=`. Checking only the value after `=` can miss the rewrite Git applies to the full destination.

## What changes

Check the original argument and any separate option value inferred from it. Each can resolve to a different URL.

## Capabilities

### Modified capabilities

- `github-apps`: Direct App Git checks rewrites for both original arguments and inferred option values.

## Impact

Direct App Git refuses a password-bearing URL found in either form, without changing the requested command or the credential selected for it.
