"""Small fictitious application, invoked as independent OS processes."""
import os
import re
import subprocess
import sys

if os.environ.get("DEVDOCTOR_PERSISTENCE_TEST") != "1":
    raise SystemExit("Only run with the isolated DevDoctor harness")
key = os.environ["DEVDOCTOR_PROBE_ID"]
value = os.environ["DEVDOCTOR_PROBE_VALUE"]
if not re.fullmatch("[0-9a-f]{32}", key) or not re.fullmatch("[0-9a-f]{32}", value):
    raise SystemExit("Invalid generated markers")
if os.environ.get("PGHOST") != "127.0.0.1" or os.environ.get("PGUSER") != "devdoctor_probe":
    raise SystemExit("Expected isolated local database")

def sql(statement):
    return subprocess.run(
        ["psql", "-X", "-w", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", statement],
        check=True, capture_output=True, text=True,
    ).stdout.strip()

class PostgresRepository:
    def register(self, identifier, name):
        sql(f"INSERT INTO public.probe_students(id, name) VALUES ('{identifier}', '{name}');")
    def find(self, identifier):
        return sql(f"SELECT name FROM public.probe_students WHERE id='{identifier}';")

class MemoryRepository:
    def __init__(self):
        self.records = {}
    def register(self, identifier, name):
        self.records[identifier] = name

mode = sys.argv[1]
if mode == "setup":
    sql("CREATE TABLE public.probe_students(id text PRIMARY KEY, name text NOT NULL);")
elif mode == "setup-unlogged":
    sql("CREATE UNLOGGED TABLE public.probe_students(id text PRIMARY KEY, name text NOT NULL);")
elif mode == "write":
    PostgresRepository().register(key, value)
elif mode == "memory":
    MemoryRepository().register(key, value)
elif mode == "read":
    print(PostgresRepository().find(key))
elif mode == "fake-read":
    print("not-the-probe")
else:
    raise SystemExit("Unknown fixture command")
