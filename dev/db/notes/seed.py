"""Makes the SQLite database of seed.sql anew, at the path given."""

import os
import sqlite3
import sys

out = sys.argv[1]
# Built beside the file and moved over it, so that a program reading the old one never sees half of the new.
tmp = out + ".new"
for path in (tmp, tmp + "-journal"):
    if os.path.exists(path):
        os.remove(path)

with open(os.path.join(os.path.dirname(__file__), "seed.sql"), encoding="utf-8") as f:
    script = f.read()
db = sqlite3.connect(tmp)
db.executescript(script)
db.commit()
db.close()
os.replace(tmp, out)
