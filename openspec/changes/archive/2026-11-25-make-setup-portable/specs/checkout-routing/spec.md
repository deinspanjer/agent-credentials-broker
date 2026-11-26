# Spec Delta

## Purpose

Defines which Git checkouts can be routed through the broker and what a user must grant before a route is enabled.

## ADDED Requirements

### Requirement: The remote's grant decides whether a checkout can be routed
`tools/checkout-route.mjs enable CHECKOUT REMOTE` SHALL write a route for a Git checkout at any path when `REMOTE` points to a github.com repository that the configured login owns and that `githubIdentity.gitCredentialRepositories` lists. In every other case the command SHALL exit with a non-zero code and write no route.

#### Scenario: A granted checkout outside the home directory
- **WHEN** `/Volumes/code/project` is a Git checkout whose `origin` points to `YOUR_LOGIN/REPO`, `gitCredentialRepositories` lists `YOUR_LOGIN/REPO`, and a user runs `node tools/checkout-route.mjs enable /Volumes/code/project origin`
- **THEN** the command exits with code 0
- **AND** a new OpenCode shell in `/Volumes/code/project` pushes to `https://github.com/YOUR_LOGIN/REPO.git` through the broker's credential helper

#### Scenario: A remote that another account owns
- **WHEN** the `origin` of a checkout points to `OTHER_OWNER/REPO` and a user runs `node tools/checkout-route.mjs enable CHECKOUT origin`
- **THEN** the command exits with a non-zero code
- **AND** a new OpenCode shell in that checkout uses the checkout's own Git configuration

#### Scenario: A repository that is not granted
- **WHEN** the `origin` of a checkout points to `YOUR_LOGIN/OTHER_REPO`, `gitCredentialRepositories` does not list it, and a user runs `node tools/checkout-route.mjs enable CHECKOUT origin`
- **THEN** the command exits with a non-zero code and writes no route
