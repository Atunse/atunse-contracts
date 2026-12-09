import os
import subprocess
import tempfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
PROTO = ROOT / "proto"
BUF = os.environ.get("BUF", "buf")


def main() -> None:
    with tempfile.TemporaryDirectory(prefix="atunse-proto-format-") as temp_dir:
        formatted_root = Path(temp_dir)
        subprocess.run(
            [BUF, "format", "proto", "-o", str(formatted_root)],
            cwd=ROOT,
            check=True,
        )

        for source in PROTO.rglob("*.proto"):
            formatted = formatted_root / source.relative_to(PROTO)
            if not formatted.is_file() or source.read_text(encoding="utf-8") != formatted.read_text(
                encoding="utf-8"
            ):
                raise ValueError(f"Protobuf file is not formatted: {source.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
