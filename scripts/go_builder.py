"""Select one exact Go patch for both builders, CI and CodeQL."""

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BUILDER = re.compile(
    r"^FROM (golang:(1\.27\.([1-9][0-9]*))-alpine3\.[0-9]+(?:@sha256:[0-9a-f]{64})?) AS build[ \t]*$",
    re.MULTILINE,
)


def builder_version(root):
    images = []
    for name in ("Dockerfile", "server/Dockerfile"):
        matches = BUILDER.findall((root / name).read_text(encoding="utf-8"))
        if len(matches) != 1 or int(matches[0][2]) < 5:
            raise ValueError(f"{name} must pin one approved Go 1.27 Alpine builder (patch >= 5)")
        image, version, _ = matches[0]
        images.append(image)
    if images[0] != images[1]:
        raise ValueError("Combined and standalone API builders must use the same image")
    return version


if __name__ == "__main__":
    print(f"version={builder_version(ROOT)}")
