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

is rejected. Phase 2 will execute configured commands without requiring implicit shell interpolation. This decision reduces quoting ambiguity and command-injection surface.

## Complete Phase 1 root example

```yaml
version: 1
project:
  id: my-project
  name: My Project
default_profile: local

execution:
  max_parallel: 2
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

Policy files are referenced by the root schema but are validated by the phases that introduce their semantics.

## Defaults

- `project.id`: derived from `project.name` when omitted.
- `execution.max_parallel`: `2`.
- `execution.state_dir`: `.devdoctor-state`.
- `execution.allow_external_state_dir`: `false`; external state locations require explicit opt-in.
- `logging.level`: `info`.
- `logging.format`: `text`.
- selected profile: explicit `--profile`, then `default_profile`, then `local` when present.
- profile `execution.max_parallel`: inherits the global value when omitted.

## Validation

```text
devdoctor config validate
devdoctor --project /path/to/project --profile ci config validate
devdoctor --format agent-json config validate
```

`config validate` is read-only. It does not run project checks and does not create runtime state.
