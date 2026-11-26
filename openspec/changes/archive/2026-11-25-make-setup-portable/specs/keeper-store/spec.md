# Spec Delta

## Purpose

Defines the Keeper secret store: its settings in `config.json`, its unlock methods, and how it selects credentials from one Keeper record.

## ADDED Requirements

### Requirement: Share links from every Keeper region are accepted
The broker SHALL accept a One-Time Share link of the form `https://HOST/vault/share/#` followed by 43 characters, where `HOST` is one of `keepersecurity.com`, `keepersecurity.eu`, `keepersecurity.com.au`, `keepersecurity.ca`, `keepersecurity.jp`, and `govcloud.keepersecurity.us`. The broker SHALL redeem the link at the host that the link names. The broker SHALL reject a link with any other host before it sends a request.

#### Scenario: A link from the EU region
- **WHEN** a user submits a new One-Time Share link whose host is `keepersecurity.eu` for a record that holds the mapped fields
- **THEN** Work Status shows **Unlocked until** and a time

#### Scenario: A host that only resembles a Keeper host
- **WHEN** a user submits `https://keepersecurity.com.example.org/vault/share/#` followed by 43 characters
- **THEN** the unlock fails
- **AND** the broker sends no request to `keepersecurity.com.example.org`
