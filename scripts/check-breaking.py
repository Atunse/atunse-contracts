import os
import subprocess
import sys
from pathlib import Path


def git(*args: str, check: bool = True) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["git", *args],
        check=check,
        capture_output=True,
        text=True,
    )


def main() -> int:
    project_dir = Path(__file__).resolve().parents[1]
    repo_dir = Path(git("-C", str(project_dir), "rev-parse", "--show-toplevel").stdout.strip())
    prefix = project_dir.relative_to(repo_dir).as_posix()
    schema_config = f"{prefix + '/' if prefix != '.' else ''}buf.yaml"

    branch = next(
        (
            ref
            for ref in ("origin/main", "main")
            if git("-C", str(repo_dir), "rev-parse", "--verify", ref, check=False).returncode == 0
        ),
        None,
    )
    if branch is None:
        print("Skipping breaking check: the default branch is not available locally.")
        return 0

    tags = git(
        "-C", str(repo_dir), "tag", "--merged", branch, "--list", "v[0-9]*",
        "--sort=-version:refname",
    ).stdout.splitlines()
    baseline = next(
        (
            f"{tag}:{schema_config}"
            for tag in tags
            if git(
                "-C", str(repo_dir), "cat-file", "-e", f"{tag}:{schema_config}", check=False
            ).returncode == 0
        ),
        None,
    )
    if baseline is None and git(
        "-C", str(repo_dir), "cat-file", "-e", f"{branch}:{schema_config}", check=False
    ).returncode == 0:
        baseline = f"{branch}:{schema_config}"

    if baseline is None:
        print("Skipping breaking check: no prior contracts release or default-branch schema exists.")
        return 0

    git_dir = repo_dir / ".git"
    against = f"{git_dir}#ref={baseline.split(':', 1)[0]}"
    if prefix != ".":
        against += f",subdir={prefix}"
    buf = os.environ.get("BUF", "buf")
    return subprocess.run([buf, "breaking", "--against", against], cwd=project_dir).returncode


if __name__ == "__main__":
    sys.exit(main())
