package architecture

import (
	"context"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestReadModelLexicalBindings(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(cqrsPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/infra/read_model.py": `from sqlalchemy.orm import Session as DB
def report(s: DB):
    alias = s
    chain = alias
    chain.add(order)
    alias = set()
    alias.add(1)
    def child(s: set):
        s.add(1)
    def closure():
        s.delete(order)
    return s.get(Order, 2)
def classify(s: set):
    s.add(3)
def query():
    from sqlalchemy import update as op
    op(Order)
def unrelated(op):
    op(Order)
class A:
    def __init__(self, db: DB):
        self.db = db
    def run(self):
        self.db.add(order)
class B:
    def run(self):
        self.db.add(1)
`,
	})
	r, err := Check(context.Background(), root, p)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]bool{5: true, 11: true, 17: true, 24: true}
	for _, f := range r.Findings {
		if f.Code != "ARCH_CQRS_ORM_WRITE_FORBIDDEN" || !want[f.Line] {
			t.Fatalf("unexpected ORM finding %+v", f)
		}
		delete(want, f.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing writes on lines %v", want)
	}
}
