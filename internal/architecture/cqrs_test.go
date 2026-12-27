package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const cqrsPolicy = `version: 1
require_coverage: true
read_only_python_paths: ["src/infra/*read_model*.py"]
groups:
  infra:
    paths: ["src/infra/**"]
`

func TestCQRSWriteLiteralVariants(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(cqrsPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/infra/read_model.py": `"""UPDATE people SET name='docs'"""
a = "SELECT id FROM people"
b = "SELECT 'DELETE FROM people' AS note"
c = "SELECT id FROM people /* UPDATE people SET id=1 */"
d = "SELECT \"update\" FROM people"
e = "SELECT $$INSERT INTO people$$ AS note"
f = "WITH records AS (SELECT id FROM people) SELECT * FROM records"
g = "SELECT a FROM people -- DELETE FROM people"
h = "UPDATE people SET id=1"
i = "with changed as (delete from people returning id) select * from changed"
j = f"INSERT INTO {table} VALUES (1)"
k = "SELECT id FROM people FOR UPDATE"
l = "SELECT id INTO temp_people FROM people"
m = "SELECT 1; DELETE FROM people"
n = "UP" + "DATE people SET id=1"
o = '/* note */ UPDATE "people" SET id=2'
p = "TRUNCATE TABLE people"
q = "SELECT id FROM people FOR KEY SHARE"
r = "CALL mutation()"
s = "CREATE TABLE people_new (id int)"
t = "EXPLAIN ANALYZE UPDATE people SET id=2"
u = "WITH records AS (SELECT id FROM people) SELECT id INTO tmp FROM records"
v = "SELECT nextval('people_id_seq')"
`,
		"src/infra/command_adapter.py": "q='UPDATE people SET id=1'\n",
	})
	r, err := Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.CheckedFiles != 2 || r.ReadOnlyCheckedFiles != 1 || r.Violations != 15 {
		t.Fatalf("unexpected report %+v", r)
	}
	for i, f := range r.Findings {
		if f.Code != "ARCH_CQRS_WRITE_FORBIDDEN" || f.Line != i+9 || f.File != "src/infra/read_model.py" || len(f.Fingerprint) != 64 {
			t.Fatalf("unexpected diagnostic %+v", f)
		}
	}
}

func TestCQRSUnclassifiedAndEmptyCoverage(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(cqrsPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/infra/command.py": "pass\n"})
	r, err := Check(context.Background(), root, p)
	if err != nil || len(r.Findings) != 1 || r.Findings[0].Code != "ARCH_CQRS_EMPTY_COVERAGE" {
		t.Fatalf("%+v %v", r, err)
	}
	p.ReadOnlyPythonPaths = []string{"other/*read_model.py"}
	writeFixture(t, root, map[string]string{"other/user_read_model.py": "q='DELETE FROM people'\n"})
	r, err = Check(context.Background(), root, p)
	if err != nil || len(r.Findings) != 2 || r.Findings[0].Code != "ARCH_CQRS_UNCLASSIFIED" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCQRSPinnedDeltaAndBrief(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/infra/read_model.py": "a='UPDATE people SET id=1'\n"})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	base := gitTest(t, root, "rev-parse", "HEAD")
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(cqrsPolicy)))
	run := func() DeltaReport {
		t.Helper()
		d, err := PinnedDelta(context.Background(), root, base, []byte(cqrsPolicy), digest)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := run()
	if len(d.Existing) != 1 || len(d.New) != 0 {
		t.Fatalf("%+v", d)
	}
	writeFixture(t, root, map[string]string{"src/infra/read_model.py": "# shift\na='UPDATE people SET id=2'\n"})
	d = run()
	b := Brief(d)
	if len(d.Existing) != 0 || len(d.Resolved) != 1 || b.NewCount != 1 || b.ReadOnlyCheckedFiles != 1 ||
		b.Actions[0].Code != "ARCH_CQRS_WRITE_FORBIDDEN" || b.Actions[0].Line != 2 {
		t.Fatalf("%+v %+v", d, b)
	}
	writeFixture(t, root, map[string]string{"src/infra/read_model.py": "q='SELECT id FROM people'\n", "src/infra/command.py": "q='UPDATE people SET id=2'\n"})
	d = run()
	if len(d.New) != 0 || len(d.Resolved) != 1 {
		t.Fatalf("%+v", d)
	}
	if err := os.Remove(filepath.Join(root, "src/infra/read_model.py")); err != nil {
		t.Fatal(err)
	}
	d = run()
	if len(d.New) != 1 || d.New[0].Code != "ARCH_CQRS_EMPTY_COVERAGE" {
		t.Fatalf("%+v", d)
	}
}

func TestCQRSSQLAlchemyDirectMutations(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(cqrsPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/infra/read_model.py": `import sqlalchemy as sa
from sqlalchemy import delete as remove
from sqlalchemy.orm import Session as DBSession
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy.sql import insert
def read(session: DBSession, other_set):
    other_set.add(1)
    return session.execute(sa.select(User))
def bad(session: DBSession):
    session.execute(sa.update(User).values(name="secret"))
    session.add(User())
    remove(User)
    insert(User)
    table = sa.Table("users", metadata)
    table.delete()
async def bad_async(s: AsyncSession):
    await s.delete(User())
def bad_context():
    with DBSession(engine) as s:
        s.merge(User())
`,
		"src/infra/command.py": "import sqlalchemy as sa\nsa.update(User)\n",
	})
	r, err := Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	if r.Violations != 7 || r.ReadOnlyCheckedFiles != 1 {
		t.Fatalf("%+v", r)
	}
	for _, f := range r.Findings {
		if f.Code != "ARCH_CQRS_ORM_WRITE_FORBIDDEN" || f.Line < 10 || f.File != "src/infra/read_model.py" || len(f.Fingerprint) != 64 {
			t.Fatalf("%+v", f)
		}
	}
}
