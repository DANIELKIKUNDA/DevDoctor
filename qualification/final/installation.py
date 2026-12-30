"""Essais isolés, sans toucher à LOCALAPPDATA ni aux projets."""
import sys, tempfile, shutil, hashlib
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[2]))
import qualifier as q
def reject():
    try:
        q.change(base,'rollback')
    except ValueError:
        return
    raise RuntimeError('Retour non autorisé accepté')
with tempfile.TemporaryDirectory() as t:
    base=Path(t)/'App Data'
    if len(sys.argv)==3:
        old,new=[Path(p).resolve() for p in sys.argv[1:]]
    else:
        old,new=[Path(t)/v for v in ('old','new')]
        for kit in (old,new):
            (kit/'providers').mkdir(parents=True)
            names=['devdoctor.exe','02-STUDIO.cmd','providers/typescript.js']
            for name in names:
                (kit/name).write_bytes(kit.name.encode())
            (kit/q.MAN).write_text(''.join(q.digest(kit/name)+'  '+name+'\n' for name in names))
    first=q.change(base,'install',old)
    reject()
    second=q.change(base,'install',new)
    q.check(first!=second and q.change(base,'install',new)==second,'Réinstallation')
    q.check(q.change(base,'rollback')==first,'Retour')
    q.check(q.change(base,'rollback')==second,'Réactivation')
    state=(base/'active.json').read_bytes()
    (first/'02-STUDIO.cmd').write_bytes(b'altered')
    reject()
    q.check(state==(base/'active.json').read_bytes(),'Pointeur modifié')
    q.verify(second)
    print('Installation, mise à jour, retour et refus de corruption OK')
