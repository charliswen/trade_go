#!/usr/bin/env python3
"""从 test/ 运行 Go 测试，在原包上下文中编译包内测试。"""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def main():
    root = Path(__file__).resolve().parents[1]
    package_tests = root / "test" / "_packages"
    replacements = {
        str(root / path.relative_to(package_tests)): str(path)
        for path in sorted(package_tests.rglob("*_test.go"))
    }

    with tempfile.TemporaryDirectory(prefix="trade-go-tests-") as directory:
        overlay = Path(directory) / "overlay.json"
        overlay.write_text(json.dumps({"Replace": replacements}), encoding="utf-8")
        return subprocess.call(
            [os.environ.get("GO", "go"), "test", "-overlay", str(overlay), *sys.argv[1:]],
            cwd=root,
        )


if __name__ == "__main__":
    sys.exit(main())
