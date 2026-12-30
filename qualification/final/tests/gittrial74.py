from pathlib import Path
exec(Path('parcours.py').read_text())
env['DEVDOCTOR_COMPONENTS']='1'
src=Path('run')
for lang in ('Vue','Svelte'):
 with tempfile.TemporaryDirectory() as temp:
  root=Path(temp)/'Project'
  def contents(case):
   d=src/(lang+'-'+case)
   return {p.relative_to(d).as_posix():p.read_text() for p in d.rglob('*') if p.is_file()}
  base=init(root,contents('Correction'))
  rules="""version: 1
require_coverage: true
typescript_ast: true
groups:
  component:
    paths: [components/*]
  page:
    paths: [pages/*]
  service:
    paths: [services/*]
rules:
  component:
    deny: [service]
"""
  for case in ['Correction','Erreur','Correction','Erreur']:
   for f,body in contents(case).items():(root/f).write_text(body)
   code,actions,res,_=run(root,base,rules)
   print(lang,case,code,actions,flush=True)
   assert code==(10 if case=='Erreur' else 0)
   if code:assert actions==['ARCH_DEPENDENCY_FORBIDDEN']
