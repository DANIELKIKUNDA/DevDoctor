exec(open('gittrial74.py').read().split('for lang in')[0])
rules="""version: 1
require_coverage: true
typescript_ast: true
strict_local_imports: true
import_aliases: ["@caisse/=caisse", "@scolarite/=scolarite"]
context_scope: ["caisse/**", "scolarite/**"]
bounded_contexts:
  caisse:
    paths: ["caisse/**"]
    allow: ["scolarite"]
  scolarite:
    paths: ["scolarite/**"]
    public_paths: ["scolarite/models/public.ts"]
groups:
  app:
    paths: ["caisse/**", "scolarite/**"]
rules:
  app:
    deny_cycles: true
"""
def contents(case):
 d=src/('Modules-'+case)
 return {p.relative_to(d).as_posix():p.read_text() for p in d.rglob('*') if p.is_file()}
for case,expected in [('Prive','ARCH_CONTEXT_PRIVATE_IMPORT'),('Inverse','ARCH_CONTEXT_EDGE_FORBIDDEN'),('Absent','ARCH_LOCAL_UNRESOLVED'),('Ambigu','ARCH_LOCAL_AMBIGUOUS'),('Relatif','ARCH_CONTEXT_PRIVATE_IMPORT')]:
 with tempfile.TemporaryDirectory() as temp:
  root=Path(temp)/'Project'
  base=init(root,contents('Public'))
  for name in [case,'Public']:
   for f in set(contents(case))-set(contents(name)):(root/f).unlink()
   for f,body in contents(name).items():(root/f).write_text(body)
   git(root,'add','.')
   code,actions,res,_=run(root,base,rules)
   print(name,code,actions,flush=True)
   if name==case:assert code==10 and expected in actions,res
   else:assert code==0 and actions==[],res
