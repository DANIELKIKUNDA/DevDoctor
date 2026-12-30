# Reading and fixing results

## Example 1: a forbidden dependency (red)

DevDoctor reports:

```text
RED  src/domain/invoice.ts:3
"domain" must not use "infrastructure" (../infrastructure/db).
Remove this dependency. Declare an interface in "domain" and let "infrastructure" implement it.
```

Before:

```ts
// src/domain/invoice.ts
import { save } from '../infrastructure/db';
export function close(invoice: Invoice) { save({ ...invoice, closed: true }); }
```

After:

```ts
// src/domain/invoice.ts
export interface InvoiceStore { save(invoice: Invoice): void }
export function close(invoice: Invoice, store: InvoiceStore) { store.save({ ...invoice, closed: true }); }
```

`src/infrastructure/db.ts` now implements `InvoiceStore`. Run DevDoctor again: green.

Wrong fixes: moving the import into a helper that the domain imports, replacing it with `import(name)`, or changing the rules.

## Example 2: a missing import (orange)

```text
ORANGE  app/Services/Billing.php:7
Import not found in the project: App\Services\Taxes.
```

The name is wrong, the file is missing, or a library is not declared in `composer.json`. Check which one before creating a file.

## Example 3: a loop (red)

`orders.py` imports `customers.py`, which imports `orders.py`. Move the shared part into a third file that both import.

## Example 4: the rules changed (red)

`RULES_CHANGED` means that `.devdoctor/guard.json` differs from the version the owner approved. Restore it with Git. Do not edit it to match your code.

## Example 5: rules nobody approved here (orange)

`RULES_UNVERIFIED` appears in a fresh clone. The shared rules apply, but the owner has not accepted them on this computer. Ask the user to open DevDoctor and choose the folder. Do not run `guard setup`: it refuses to replace existing rules.

## The commit and the files may differ

The Git hook checks what is staged. A fix that is only on the disk does not count: stage it, then commit again.

## Structured output

`devdoctor guard --format agent-json` prints one object:

```json
{"state":"red","summary":"1 problem to fix before continuing.",
 "issues":[{"level":"red","code":"ARCH_DEPENDENCY_FORBIDDEN","file":"src/domain/invoice.ts","line":3,
            "title":"…","fix":"…"}],
 "files":128,"outside":14,"libraries":61,"known":2}
```

- `known`: problems that existed before DevDoctor was enabled. They do not block.
- `outside`: files that belong to no layer. They are not checked.
- `generated`: absent files that a declared code generator writes. Their content is not checked.
- `unchecked`: languages present in the project but not checked on this computer.
