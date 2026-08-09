# Quick start

1. Place `.devdoctor/devdoctor.yaml` in the project root.
2. Run `devdoctor config validate`.
3. Run `devdoctor preflight`; fix required environment failures first.
4. Run `devdoctor run`. Raw tool output is retained locally with restrictive permissions and redacted after parsing; compact reports are created under `.devdoctor-state/runs/<run-id>/`.
5. Run `devdoctor certify` when a certification policy is configured.
6. Read `devdoctor report --agent` from an agent/CI or `devdoctor report --human` as a person.

`resume <run-id>` reuses a successful check only when its evidence is still fresh against code, configuration, provider and relevant environment fingerprints.
