import csv
from pathlib import Path

with Path("input.csv").open(newline="", encoding="utf-8") as source:
    total = sum(int(row["amount"]) for row in csv.DictReader(source))

result = f"{total}\n"
Path("result.txt").write_text(result, encoding="utf-8")
print(total)
