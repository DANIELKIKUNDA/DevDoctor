"""Synthetic SQLAlchemy ORM application for the disposable PostgreSQL harness."""
import os
import re
import sys

from sqlalchemy import create_engine, text, select, update, delete
from sqlalchemy.engine import make_url
from sqlalchemy.exc import DBAPIError
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column, Session

mode = sys.argv[1]
url = make_url(os.environ["DATABASE_URL"])
key, value = (os.environ[name] for name in ("DEVDOCTOR_PROBE_ID", "DEVDOCTOR_PROBE_VALUE"))
expected = "devdoctor_reader" if mode.startswith("read") else "devdoctor_probe"
assert os.environ["DEVDOCTOR_PERSISTENCE_TEST"] == "1"
assert url.host == "127.0.0.1" and url.port and url.port != 5432
assert url.username == os.environ["PGUSER"] == expected and url.database == "postgres"
assert re.fullmatch("[0-9a-f]{32}", url.password or "")
assert re.fullmatch("[0-9a-f]{32}", key) and re.fullmatch("[0-9a-f]{32}", value)
engine = create_engine(url.set(drivername="postgresql+psycopg"))

class Base(DeclarativeBase):
    pass

class Student(Base):
    __tablename__ = "probe_students"
    id: Mapped[str] = mapped_column(primary_key=True)
    name: Mapped[str]

def expect_denied(operation):
    with Session(engine) as session:
        try:
            operation(session)
            session.flush()
        except DBAPIError as error:
            assert error.orig.sqlstate == "42501", str(error.orig.sqlstate)
            session.rollback()
        else:
            session.rollback()
            raise AssertionError("ORM mutation unexpectedly allowed")

try:
    if mode.startswith("setup"):
        Base.metadata.create_all(engine)
        if mode == "setup-public-write":
            with engine.begin() as conn:
                conn.execute(text("GRANT UPDATE (name) ON public.probe_students TO PUBLIC"))
    elif mode == "write":
        with Session(engine) as session:
            session.add(Student(id=key, name=value))
            session.commit()
    elif mode.startswith("read"):
        if mode == "read-denials":
            expect_denied(lambda s: s.add(Student(id="unexpected", name="probe")))
            expect_denied(lambda s: s.execute(update(Student).where(Student.id == key).values(name="changed")))
            expect_denied(lambda s: s.execute(delete(Student).where(Student.id == key)))
        with Session(engine) as session:
            assert session.execute(text("SELECT current_user")).scalar_one() == "devdoctor_reader"
            if mode == "read-mutates":
                # An unhandled write attempt must fail the application read.
                session.execute(update(Student).where(Student.id == key).values(name="changed"))
            print(session.execute(select(Student.name).where(Student.id == key)).scalar_one())
    else:
        raise ValueError("unknown fixture command")
finally:
    engine.dispose()
