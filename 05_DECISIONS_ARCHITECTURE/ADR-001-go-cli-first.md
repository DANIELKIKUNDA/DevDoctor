# ADR-001 — Go et CLI-first

## Statut
Accepté.

## Décision
Le cœur DevDoctor V1 est développé en **Go** et distribué comme CLI autonome.

## Raisons
- processus et concurrence ;
- `context.Context` pour cancellation/deadlines ;
- performance suffisante et prévisible ;
- binaire autonome ;
- cross-compilation ;
- tooling standard ;
- langage relativement simple pour développement assisté par agents.

## Alternatives
### Python
Excellent pour prototypage et automatisation, mais distribution autonome et dépendance à l'environnement moins favorables pour un outil de diagnostic système.

### TypeScript/Node
Très capable, mais ferait dépendre l'outil du runtime qu'il doit souvent diagnostiquer.

### Rust
Performance excellente, coût de développement et complexité supérieurs aux besoins V1.

## Conséquences
- pas de frontend obligatoire ;
- plugins dynamiques Go hors V1 ;
- adapters externes restent des processus/outils indépendants.
