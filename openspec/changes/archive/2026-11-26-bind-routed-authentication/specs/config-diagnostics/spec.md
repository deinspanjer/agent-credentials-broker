# Configuration diagnostics delta

## ADDED Requirements

### Requirement: Provider credentials stay with one provider account
Personal and named GitHub token roles SHALL NOT share a credential name or store locator with Bitbucket Git or read roles. Ordinary routes on one provider MAY share a binding when their configured accounts agree. Existing signer, App, and upstream role rules SHALL remain in force.

#### Scenario: A daily GitHub token aliases a Bitbucket read token
- **WHEN** a GitHub daily route and Bitbucket read name the same credential or store locator
- **THEN** configuration validation exits 69 with a fixed diagnostic and reads no store
