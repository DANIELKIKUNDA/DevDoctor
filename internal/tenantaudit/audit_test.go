package tenantaudit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixturePolicy() Policy {
	return Policy{Roots: []string{"src"}, Tables: []Table{
		{Name: "students", TenantColumn: "school_id", Models: []string{"Student"}},
		{Name: "enrollments", TenantColumn: "school_id", Models: []string{"Enrollment"}},
	}}
}
func sqlFindings(t *testing.T, s string) Report {
	t.Helper()
	p, e := fixturePolicy().validate()
	if e != nil {
		t.Fatal(e)
	}
	r := Report{}
	auditSQL(&r, p, "src/query.sql", 1, s, false)
	return r
}
func assertCode(t *testing.T, r Report, code string) {
	t.Helper()
	for _, f := range r.Findings {
		if f.Code == code && f.Severity == "warning" {
			return
		}
	}
	t.Fatalf("expected %s, got %+v", code, r)
}

func TestSQLParametersAndAliasedTenantJoins(t *testing.T) {
	for _, q := range []string{
		"SELECT id FROM students WHERE school_id = :sid AND id=:id",
		"SELECT id FROM students WHERE school_id = %s",
		"SELECT id FROM students WHERE school_id = $1",
		"SELECT id FROM students WHERE school_id = ?",
		"SELECT id FROM students WHERE school_id = %(school_id)s",
		"SELECT s.id FROM students s JOIN enrollments e ON e.student_id=s.id AND e.school_id=s.school_id WHERE s.school_id=:sid",
		"SELECT s.id FROM public.students AS s LEFT JOIN enrollments e ON e.student_id=s.id AND e.school_id=s.school_id WHERE s.school_id=:sid",
		"UPDATE students SET name=:name WHERE school_id=:school AND id=:id",
		"DELETE FROM students WHERE school_id=:s AND id=:id",
		"INSERT INTO students (id,school_id,name) VALUES (:id,:s,:name)",
	} {
		r := sqlFindings(t, q)
		if r.FindingCount != 0 || r.TenantSQL != 1 {
			t.Errorf("scoped query %q: %+v", q, r)
		}
	}
}
func TestSQLMissingScopeNotHiddenByCommentsStringsOrJoin(t *testing.T) {
	for _, q := range []string{
		"SELECT id FROM students WHERE id=:id -- school_id=:s",
		"SELECT id FROM students WHERE name='school_id=:s'",
		"SELECT id FROM students /* WHERE school_id=:s */",
		"SELECT id FROM students WHERE note=$$school_id=:s$$",
		"SELECT s.id FROM students s JOIN enrollments e ON e.school_id=s.school_id",
	} {
		r := sqlFindings(t, q)
		if r.FindingCount == 0 {
			t.Errorf("scope falsely accepted: %q", q)
		}
	}
	r := sqlFindings(t, "SELECT id FROM students WHERE id IN (SELECT student_id FROM enrollments WHERE school_id=:s)")
	if r.FindingCount != 1 || r.Findings[0].Table != "students" {
		t.Fatalf("subquery predicate leaked into outer scope: %+v", r)
	}
	r = sqlFindings(t, "SELECT s.id FROM students s LEFT JOIN enrollments e ON s.school_id=:s AND e.school_id=s.school_id")
	if r.FindingCount == 0 {
		t.Fatal("ON predicate incorrectly scopes preserved outer row")
	}
	r = sqlFindings(t, "SELECT id FROM students WHERE school_id=:s OR true")
	assertCode(t, r, "TENANT_SCOPE_UNVERIFIABLE")
	r = sqlFindings(t, "SELECT id FROM students WHERE school_id=school_id")
	assertCode(t, r, "TENANT_PREDICATE_MISSING")
}

func TestSQLUnsafeWritesAndMultipleStatements(t *testing.T) {
	for _, q := range []string{"UPDATE students SET name=:name WHERE id=:id", "DELETE FROM students WHERE id=:id", "INSERT INTO students (id,name) VALUES (:id,:name)", "TRUNCATE TABLE students"} {
		assertCode(t, sqlFindings(t, q), "TENANT_WRITE_SCOPE_MISSING")
	}
	assertCode(t, sqlFindings(t, "UPDATE students SET school_id=:new WHERE school_id=:old"), "TENANT_WRITE_TENANT_COLUMN")
	assertCode(t, sqlFindings(t, "INSERT INTO students (id,school_id) VALUES (:id,:sid) ON CONFLICT (id) DO UPDATE SET school_id=:other"), "TENANT_SCOPE_UNVERIFIABLE")
	r := sqlFindings(t, "SELECT id FROM students WHERE school_id=:s; SELECT id FROM students")
	if r.CheckedSQL != 2 || r.FindingCount != 1 {
		t.Fatalf("multi-statement coverage %+v", r)
	}
}

func writeFixture(t *testing.T, root, rel, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestScanPythonASTTenantWarningsAndCoverage(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/access.py", `"""SELECT id FROM students -- docstring only"""
# SELECT id FROM students
from sqlalchemy import select, update, delete, insert, text
from sqlalchemy.orm import aliased
raise RuntimeError("candidate code must never execute")
safe = select(Student).where(Student.school_id == school_id)
unsafe = select(Student).where(Student.id == student_id)
joined = select(Student).join(Enrollment, Enrollment.school_id == Student.school_id).where(Student.school_id == school_id)
alias = aliased(Student)
sa = select(alias).where(alias.school_id == school_id)
self_join = select(Student).where(Student.school_id == Student.school_id)
wrong = update(Student).where(Student.id == student_id).values(name="x")
move = update(Student).where(Student.school_id == school_id).values(school_id=other_school)
ins = insert(Student).values(id=student_id, school_id=school_id)
ins_bad = insert(Student).values(id=student_id)
session.execute(text("SELECT id FROM students WHERE school_id=:s"), {"s":school_id})
session.execute(text("SELECT id FROM students WHERE id=:id"), {"id":student_id})
session.execute(text(f"SELECT id FROM students WHERE {predicate}"))
stmt = select(Student)
stmt = stmt.where(Student.school_id == school_id)
session.execute(stmt)
session.execute(computed)
`)
	writeFixture(t, root, "src/unsafe.sql", "DELETE FROM enrollments WHERE id=:id;")
	writeFixture(t, root, "src/unknown.ts", "const query='SELECT id FROM students';")
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil {
		t.Fatal(e)
	}
	if r.RLSVerified || r.ScanComplete || r.CheckedFiles != 2 || r.UnsupportedCount != 1 || r.DynamicExpressions < 2 || r.TenantORM < 8 {
		t.Fatalf("coverage %+v", r)
	}
	for _, code := range []string{"TENANT_PREDICATE_MISSING", "TENANT_WRITE_SCOPE_MISSING", "TENANT_SCOPE_UNVERIFIABLE", "TENANT_WRITE_TENANT_COLUMN", "TENANT_DYNAMIC_SQL"} {
		assertCode(t, r, code)
	}
	for _, f := range r.Findings {
		if f.File == "src/access.py" && (f.Line == 1 || f.Line == 2 || f.Line == 6 || f.Line == 8 || f.Line == 10 || f.Line == 14 || f.Line == 16) {
			t.Errorf("scoped or docstring line flagged: %+v", f)
		}
	}
}
func TestExplicitPolicyAndMalformedSource(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/a.py", "def broken(:")
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil || r.ParseErrorCount != 1 || r.ScanComplete {
		t.Fatalf("parse error reported as complete: %+v %v", r, e)
	}
	p := fixturePolicy()
	p.Roots = []string{"../escape"}
	if _, e = Scan(context.Background(), root, p); e == nil {
		t.Fatal("escaping scope accepted")
	}
	p = fixturePolicy()
	p.Tables = append(p.Tables, Table{Name: "public.students", TenantColumn: "tenant_id"})
	if _, e = Scan(context.Background(), root, p); e == nil {
		t.Fatal("ambiguous inventory accepted")
	}
}
func TestFindingOutputDoesNotRepeatSQLOrValues(t *testing.T) {
	r := sqlFindings(t, "SELECT id FROM students WHERE note='private secret value' -- more secrets")
	if strings.Contains(fmt.Sprintf("%+v", r), "secret") {
		t.Fatal("raw SQL leaked")
	}
}

func TestSQLNoFalseAnchorFromArithmeticFunctionOrNullInsert(t *testing.T) {
	for _, q := range []string{
		"SELECT id FROM students WHERE school_id=:school+1",
		"SELECT id FROM students WHERE COALESCE(school_id=:school,true)",
		"SELECT school_id=:school FROM students",
		"SELECT id FROM students WHERE NOT(school_id=:school)",
	} {
		r := sqlFindings(t, q)
		if r.FindingCount == 0 {
			t.Fatalf("unsafe computed predicate falsely accepted: %s", q)
		}
	}
	for _, q := range []string{
		"INSERT INTO students (id,school_id) VALUES (:id,NULL)",
		"INSERT INTO students (id,school_id) VALUES (:id,:school),(:id2,DEFAULT)",
	} {
		assertCode(t, sqlFindings(t, q), "TENANT_WRITE_SCOPE_MISSING")
	}
}
func TestExcludedMigrationsAndDynamicSummary(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/migrations/001.sql", "DELETE FROM students;")
	var code strings.Builder
	code.WriteString("from sqlalchemy import text\n")
	for i := 0; i < 20; i++ {
		code.WriteString("connection.execute(text(query_" + fmt.Sprint(i) + "))\n")
	}
	writeFixture(t, root, "src/access.py", code.String())
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil || r.ExcludedDirectories != 1 || r.DynamicExpressions != 20 || r.DynamicFiles != 1 || r.FindingCount != 1 || r.Findings[0].Occurrences != 20 || len(r.Findings[0].SampleLines) != 8 || r.RLSVerified {
		t.Fatalf("incorrect migration exclusion or dynamic grouping: %+v %v", r, e)
	}
}

func TestSameLineSafeAndUnsafeORMNotDeduplicated(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/same_line.py", `from sqlalchemy import select
good=select(Student).where(Student.school_id==school_id); bad=select(Student).where(Student.id==student_id)
connection.execute(text(query)); connection.execute(text(other_query))
`)
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil {
		t.Fatal(e)
	}
	if r.CheckedORM != 2 || r.DynamicExpressions != 2 {
		t.Fatalf("same-line distinct expressions lost: %+v", r)
	}
	assertCode(t, r, "TENANT_PREDICATE_MISSING")
}

func TestMissingPythonProviderKeepsSQLReportIncomplete(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/model.py", "SELECT = 'ignored'")
	writeFixture(t, root, "src/query.sql", "DELETE FROM students WHERE id=:id")
	t.Setenv("PATH", t.TempDir())
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil || r.ScanComplete || r.PythonProvider != "unavailable" || r.CheckedFiles != 1 || r.UnsupportedCount != 1 || r.RLSVerified {
		t.Fatalf("missing provider lost partial SQL report or implied success: %+v %v", r, e)
	}
	assertCode(t, r, "TENANT_WRITE_SCOPE_MISSING")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = Scan(ctx, root, fixturePolicy()); e == nil {
		t.Fatal("cancelled scan was reported as completed")
	}
}

// family_guardians is intentionally NOT in the tenant inventory. The explicit
// equality still binds the listed tables mathematically to the parameter.
func TestSQLTransitiveTenantBridgeFromActualEduSync(t *testing.T) {
	for _, q := range []string{
		`SELECT st.id FROM family_guardians f JOIN students st ON st.family_id=f.family_id AND st.school_id=f.school_id WHERE f.school_id=:s AND f.active`,
		`SELECT DISTINCT st.id::text AS id,concat_ws(' ',st.last_name,st.middle_name,st.first_name) AS full_name,st.matricule,
 c.id::text AS class_id,c.label AS class_label,sec.label AS section_label
 FROM family_guardians f JOIN students st ON st.family_id=f.family_id AND st.school_id=f.school_id AND st.status='ACTIVE'
 JOIN enrollments e ON e.student_id=st.id AND e.school_id=st.school_id AND e.status='VALIDATED'
 JOIN academic_years y ON y.id=e.academic_year_id AND y.status='ACTIVE'
 JOIN school_classes c ON c.id=e.class_id JOIN school_sections sec ON sec.id=c.section_id
 WHERE f.school_id=:s AND f.guardian_id=:g AND f.active ORDER BY 2`,
		`SELECT st.id FROM family_guardians f INNER JOIN students st ON (f.school_id=st.school_id) JOIN enrollments e ON (st.school_id=e.school_id AND e.student_id=st.id) WHERE (:s=f.school_id)`,
	} {
		if r := sqlFindings(t, q); r.TenantSQL != 1 || r.FindingCount != 0 {
			t.Errorf("explicit anchored equality not recognized: %+v", r)
		}
	}
}
func TestSQLTransitiveTenantBridgeNeverAssumesScope(t *testing.T) {
	for _, q := range []string{
		`SELECT st.id FROM family_guardians f JOIN students st ON st.family_id=f.family_id WHERE f.school_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE f.guardian_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE x.school_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE f.school_id=:s OR true`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id OR true WHERE f.school_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON (st.school_id=f.school_id) IS FALSE WHERE f.school_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE (f.school_id=:s) IS FALSE`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE f.school_id=:s+1`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE "F".school_id=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE f."School_ID"=:s`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE CASE WHEN f.school_id=:s THEN false ELSE true END`,

		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id WHERE EXISTS(SELECT 1 FROM enrollments f WHERE f.school_id=:s)`,
		`SELECT st.id FROM family_guardians f JOIN students st ON st.school_id=f.school_id JOIN enrollments f ON f.id=st.id WHERE f.school_id=:s`,
		`SELECT st.id FROM students st LEFT JOIN enrollments e ON st.school_id=e.school_id WHERE e.school_id=:s`, // conservatively no reverse ON inference
		`SELECT st.id FROM students st FULL JOIN enrollments e ON st.school_id=e.school_id WHERE st.school_id=:s`,
		`SELECT st.id FROM family_guardians f RIGHT JOIN students st ON st.school_id=f.school_id AND f.school_id=:s`,
		`SELECT st.id FROM students st WHERE (st.school_id=:s) IS FALSE`,
	} {
		if r := sqlFindings(t, q); r.FindingCount == 0 {
			t.Errorf("unsafe scope accepted: %s", q)
		}
	}
}

func TestIDFilterAdvisoryDoesNotAssumeRLS(t *testing.T) {
	for _, q := range []string{"SELECT * FROM students WHERE id=:id", "SELECT * FROM students s WHERE s.id=:id", "UPDATE students SET name=:name WHERE id=:id"} {
		r := sqlFindings(t, q)
		if r.FindingCount != 1 || r.RLSVerified || !strings.Contains(r.Findings[0].Message, "RLS") || !strings.Contains(r.Findings[0].Message, "identifiant") {
			t.Fatalf("missing conditional ID/RLS advisory: %+v", r)
		}
	}
	for _, q := range []string{"SELECT * FROM students WHERE name=:name", "SELECT * FROM students WHERE id=id", "SELECT * FROM students WHERE id=:id OR true", "SELECT * FROM students s JOIN enrollments e ON e.id=:id"} {
		r := sqlFindings(t, q)
		for _, f := range r.Findings {
			if f.Table == "students" && strings.Contains(f.Message, "identifiant") {
				t.Fatalf("unsafe ID advisory: %s %+v", q, f)
			}
		}
	}
}

func TestORMIDFilterAdvisoryDoesNotAssumeRLS(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "src/queries.py", "from sqlalchemy import select, update\nsafe=select(Student).where(Student.id==student_id)\nwrong=select(Student).where(Student.name==name)\nlookup=session.get(Student,student_id)\nfiltered=select(Student).filter_by(id=student_id)\n")
	r, e := Scan(context.Background(), root, fixturePolicy())
	if e != nil {
		t.Fatal(e)
	}
	if r.RLSVerified {
		t.Fatal("unexpected RLS verification")
	}
	got := map[int]bool{}
	for _, f := range r.Findings {
		if strings.Contains(f.Message, "identifiant") && strings.Contains(f.Message, "RLS") {
			got[f.Line] = true
		}
	}
	if len(got) != 3 || !got[2] || !got[4] || !got[5] {
		t.Fatalf("missing ORM ID hints: %+v", r)
	}
}
