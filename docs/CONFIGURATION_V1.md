# DevDoctor configuration schema v1

## Location

A controlled project uses:

```text
.devdoctor/devdoctor.yaml
```

The root file is versioned by the mandatory `version` field. Phase 1 freezes schema version `1` for the root configuration and the command-spec shape used by checks.

## Security model

DevDoctor configuration is trusted project configuration, but parsing remains intentionally strict. V1 accepts a conservative YAML subset instead of the entire YAML language:

- UTF-8 only;
- two-space indentation;
- mappings;
- scalar sequences, either block or `[a, b]` form;
- strings, integers, booleans, and null;
- comments;
- single- and double-quoted strings.

The parser rejects duplicate keys, unknown schema keys, YAML anchors/aliases/tags, merge keys, block scalars, non-empty flow mappings, tabs used for indentation, and ambiguous mapping-style objects inside sequences.

This is deliberate: configuration must be deterministic and auditable. A feature not explicitly supported is rejected rather than guessed.

## Command specification

Checks use direct executable-plus-argv configuration:

```yaml
checks:
  unit:
    adapter: generic
    priority: 20
    resource_class: cpu
    command:
      executable: go
      args: ["test", "./..."]
      working_dir: .
```

`command.working_dir`, when present, must remain project-relative and may not escape with `..`.

A shell string such as:

```yaml
command: "go test ./..."
```

is rejected. The execution engine executes configured commands without requiring implicit shell interpolation. This decision reduces quoting ambiguity and command-injection surface.

## Root configuration example

```yaml
version: 1
project:
  id: my-project
  name: My Project
default_profile: local

execution:
  max_parallel: 2
  resource_limits:
    cpu: 2
    database: 1
  state_dir: .devdoctor-state
  allow_external_state_dir: false

logging:
  level: info
  format: text

profiles:
  local:
    description: Local workstation
    enabled: true
  ci:
    description: CI
    enabled: true
    execution:
      max_parallel: 2

checks:
  unit:
    adapter: generic
    priority: 20
    resource_class: cpu
    command:
      executable: go
      args: ["test", "./..."]
    depends_on: []
    timeout:
      hard: 10m
    retry:
      max_attempts: 1
    resource_class: cpu

policies:
  architecture: .devdoctor/architecture.yaml
  quality: .devdoctor/quality.yaml
  certification: .devdoctor/certification.yaml
```

Configured policy files must exist. Architecture and certification policies are parsed and semantically validated during `config validate`; the optional quality policy path is reserved for project-specific/external quality policy integration and is not silently ignored when configured.

## Defaults

- `project.id`: derived from `project.name` when omitted.
- `execution.max_parallel`: `2`.
- `execution.state_dir`: `.devdoctor-state`.
- `execution.resource_limits`: empty by default; when a check names a `resource_class`, an optional class limit constrains only that class in addition to `max_parallel`.
- `checks.<id>.priority`: `0`; higher values run first among otherwise runnable checks, with stable check-ID ordering as the tie-breaker. Accepted range is `-100..100`.
- `execution.allow_external_state_dir`: `false`; external state locations require explicit opt-in.
- `logging.level`: `info`.
- `logging.format`: `text`.
- selected profile: explicit `--profile`, then `default_profile`, then `local` when present. The selected profile is recorded in preflight and participates in the environment fingerprint so evidence is conservatively invalidated when the execution profile changes.
- profile `execution.max_parallel`: inherits the global value when omitted.

## Validation

```text
devdoctor config validate
devdoctor --project /path/to/project --profile ci config validate
devdoctor --format agent-json config validate
```

`config validate` is read-only. It does not run project checks and does not create runtime state.

### Fresh checks

Optional `checks.<id>.always_run: true` prevents reuse from the smart-run
cache and from a resumed run for that check and its transitive dependents.
Use it for integration/persistence checks whose external conditions cannot
be proved by unchanged source fingerprints. It cannot be combined with
`enabled: false`. See [PostgreSQL persistence verification](PERSISTENCE.md).
