"""Run public source samples as data only. Never install their dependencies or run their code."""
import concurrent.futures, hashlib, json, os, shutil, subprocess, sys, tempfile, time, urllib.request
from pathlib import Path

here = Path(__file__).resolve().parent
kit = Path(sys.argv[1]).resolve()
cache = Path(sys.argv[2]).resolve() if len(sys.argv)>2 else None
projects = json.loads((here/'projects.lock.json').read_text())

def fetch(job):
    dest, name, filename, digest = job
    info = projects[name]
    if cache:
        data = (cache/name/filename).read_bytes()
    else:
        url = f"https://raw.githubusercontent.com/{info['repo']}/{info['commit']}/{info['prefix']}{filename}"
        for attempt in range(4):
            try:
                with urllib.request.urlopen(url, timeout=30) as r:
                    data = r.read(2_000_000)
                break
            except OSError:
                if attempt == 3:
                    raise
                time.sleep(2**attempt)
    if hashlib.sha256(data).hexdigest() != digest:
        raise ValueError(f"unexpected bytes: {name}/{filename}")
    dest.parent.mkdir(parents=True,exist_ok=True)
    dest.write_bytes(data)

with tempfile.TemporaryDirectory() as tmp:
    base = Path(tmp)
    jobs = [(base/name/f,name,f,d) for name,p in projects.items() for f,d in p['files'].items()]
    with concurrent.futures.ThreadPoolExecutor(6) as pool:
        list(pool.map(fetch,jobs))
    print(len(jobs), 'verified files', flush=True)
    if os.name == 'nt':
        # Test build only. Substitute the native picker and confirmation dialogs
        # with the same path and browser confirmation used on headless Linux.
        # The uploaded kit is never modified. Native dialogs have separate tests.
        dest = base/'driver'
        shutil.copytree(kit,dest)
        stub = base/'dialogs.go'
        stub.write_text('''package studio
import "context"
func homePicker() func(bool)(string,error) { return nil }
func homeConfirm() func(context.Context,string)(bool,error) { return nil }
func homeOpen(string) error { return nil }
''')
        overlay = base/'overlay.json'
        overlay.write_text(json.dumps({'Replace':{str(here.parent/'internal/studio/home_windows.go'):str(stub)}}))
        subprocess.run(['go','build','-overlay',str(overlay),'-o',str(dest/'devdoctor.exe'),'./cmd/devdoctor'],
                       cwd=here.parent,check=True,env=dict(os.environ,CGO_ENABLED='0'))
        kit=dest
    subprocess.run(['node',str(here/'qualify-projects.cjs'),str(kit),str(base),*projects],check=True)
