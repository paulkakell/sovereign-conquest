"""Use the same Docker/OCI byte-level configuration check as the game publisher."""
from pathlib import Path
import runpy
import sys
import tarfile


if __name__ == "__main__":
    policy = runpy.run_path(str(Path(__file__).with_name("container-security-check.py")))
    with tarfile.open(sys.argv[1], mode="r:") as archive:
        print(policy["saved_config_digest"](archive))
