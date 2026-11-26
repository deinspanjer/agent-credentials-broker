# Proposal

## Why

Git can save a URL directly as a branch's upstream destination. That URL can supply a password even when the checkout has no named remotes and the command gives no URL.

## What changes

- Include implicit fetch and push destinations in the direct App Git launch check, including destinations saved for other branches.
- Refuse a password-bearing HTTP URL for the App's provider host anywhere in the effective Git configuration, even for a repository the App does not grant.

## Capabilities

### Modified capabilities

- `github-apps`: Direct App Git checks implicit destinations and applies a host-wide check to effective Git configuration.

## Impact

The selected App and permission set still determine the credential. The broader refusal applies to direct App Git only, including local commands. It does not change configuration or extend the host-wide refusal to other hosts.
