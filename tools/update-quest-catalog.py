"""Refresh the offline challenge catalog from the MH Wilds Database mission indexes."""
import json
from pathlib import Path
from urllib.request import urlopen

SOURCES = ("https://mhws-info.eggtargaryen.com", "https://mhwa-info.eggtargaryen.com")
LANGUAGES = ("en", "ja", "zh-hant")
DEST = Path(__file__).resolve().parents[1] / "internal/questcatalog/quests.json"


def read_index(base, language):
    with urlopen(f"{base}/{language}/missions/", timeout=30) as response:
        page = response.read().decode("utf-8")
    data, _ = json.JSONDecoder().raw_decode(page.split("window.__PRELOADED_DATA__=", 1)[1])
    quests = data[f"{language}/missions/index.json"]["quests"]
    index = {quest["id"]: quest for quest in quests}
    if not index or len(index) != len(quests):
        raise ValueError(f"Missing or duplicate quest IDs in {language}")
    return index


def catalog(indexes):
    first = indexes[0]
    if any(index.keys() != first.keys() for index in indexes):
        raise ValueError("Language indexes contain different quests")
    for key, quest in sorted(first.items()):
        rows = [index[key] for index in indexes]
        master = quest["rankKey"] == "master"
        yield {
            "id": key, "names": [row["name"] for row in rows],
            **({"master": True} if master else {}),
            "stars": quest["stars"] - 10 if master else quest["stars"], "category": quest["category"],
            "targets": [" / ".join(t.get("formName") or t["name"] for t in row["targets"]) for row in rows],
        }


if __name__ == "__main__":
    merged = {}
    for base in SOURCES:
        for row in catalog([read_index(base, lang) for lang in LANGUAGES]):
            if row["id"] in merged and row != merged[row["id"]]:
                raise ValueError(f"Conflicting mission {row['id']}")
            merged[row["id"]] = row
    rows = [merged[key] for key in sorted(merged)]
    DEST.write_text("[\n" + ",\n".join(json.dumps(r, ensure_ascii=False) for r in rows) + "\n]\n", encoding="utf-8")
