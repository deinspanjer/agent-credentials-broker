# Secret stores delta

## ADDED Requirements

### Requirement: Work Status requires a private broker socket directory
Before connecting to the broker socket, the Work Status service SHALL require its containing directory to be a real directory owned by the current user with mode `0700`. It SHALL not connect through a symbolic link. On rejection, Work Status SHALL show **The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link.**

#### Scenario: The socket directory fails the check
- **WHEN** the socket directory has the wrong owner or mode, is not a directory, or is a symbolic link
- **THEN** Work Status shows the fixed diagnostic, requests no input key, and submits no unlock to that socket

#### Scenario: A first start has no state directory
- **WHEN** Work Status checks status with the default socket before the daemon has created its state directory
- **THEN** the service can start the daemon and connects only after the directory passes the check
