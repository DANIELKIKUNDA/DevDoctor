exec(open('gittrial74.py').read().split('for lang in')[0])
rules=open("gitmodules74.py").read().split('"""')[1].replace('@caisse/','@school/caisse/').replace('@scolarite/','@school/scolarite/').replace('models/public.ts','index.ts')
with tempfile.TemporaryDirectory() as t:
 root=Path(t)/"Project"
 base=init(root,{"caisse/Fee.ts":"import {amount} from '@school/scolarite';","scolarite/index.ts":"export {amount} from './internal';","scolarite/internal.ts":"export const amount=60;"})
 for spec,expected in [('',''),('/internal','ARCH_CONTEXT_PRIVATE_IMPORT'),('/missing','ARCH_LOCAL_UNRESOLVED'),('','')]:
  (root/'caisse/Fee.ts').write_text("import {amount} from '@school/scolarite"+spec+"';")
  git(root,'add','.')
  code,actions,res,_=run(root,base,rules)
  print(spec,code,actions)
  assert (code,actions)==((10,[expected]) if expected else (0,[]))
