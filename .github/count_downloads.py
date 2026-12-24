"""Remember how often the setup file of every version was downloaded.

GitHub forgets the count of a file when the file is removed, so every count is
kept in counts.json on the branch "download-counts". A saved count never goes down.
"""
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

BRANCH = "download-counts"


def run(*command, folder=None):
    done = subprocess.run(command, cwd=folder, check=True, stdout=subprocess.PIPE, encoding="utf-8")
    return done.stdout


def merge_counts(versions, releases, setup_file):
    """Add today's counts to the saved ones; the higher number wins."""
    for release in releases:
        for asset in release["assets"]:
            if asset["name"] != setup_file:
                continue
            files = versions.setdefault(release["tag_name"], {})
            file_id = str(asset["id"])
            files[file_id] = max(files.get(file_id, 0), asset["download_count"])
    return versions


def badge(label, number):
    return {"schemaVersion": 1, "label": label, "message": f"{number:,}"}


def write_json(path, data):
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8", newline="\n")


def open_branch(folder, remote):
    """Open the saved branch, or start it when it does not exist yet."""
    run("git", "init", "-q", "-b", BRANCH, folder)
    run("git", "remote", "add", "origin", remote, folder=folder)
    if run("git", "ls-remote", "--heads", "origin", BRANCH, folder=folder).strip():
        run("git", "fetch", "-q", "--depth=1", "origin", BRANCH, folder=folder)
        run("git", "reset", "-q", "--hard", "FETCH_HEAD", folder=folder)
        # A missing or broken file stops the job here: never start again from zero.
        return json.loads((folder / "counts.json").read_text(encoding="utf-8"))
    return {}


def main():
    repo, setup_file = os.environ["GITHUB_REPOSITORY"], os.environ["SETUP_FILE"]
    if not re.fullmatch(r"[\w.-]+/[\w.-]+", repo):
        raise SystemExit("Unexpected repository name")
    owner = repo.split("/")[0]
    remote = os.environ.get("COUNTS_REMOTE", f"https://github.com/{repo}.git")

    pages = json.loads(run("gh", "api", "--paginate", "--slurp", f"repos/{repo}/releases?per_page=100"))
    releases = [release for page in pages for release in page if not release["draft"]]
    newest = json.loads(run("gh", "api", f"repos/{repo}/releases/latest"))["tag_name"]

    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as name:
        folder = Path(name)
        versions = merge_counts(open_branch(folder, remote), releases, setup_file)
        if not versions:
            raise SystemExit(f"No release has a file named {setup_file}")
        total = sum(sum(files.values()) for files in versions.values())
        this_version = sum(versions.get(newest, {}).values())

        write_json(folder / "counts.json", versions)
        write_json(folder / "total.json", badge("total downloads", total))
        write_json(folder / "latest.json", badge("this version downloads", this_version))
        print(f"total {total}, {newest} {this_version}")

        run("git", "add", "counts.json", "total.json", "latest.json", folder=folder)
        if not run("git", "status", "--porcelain", folder=folder).strip():
            return
        email = f"{os.environ['OWNER_ID']}+{owner}@users.noreply.github.com"
        run("git", "-c", f"user.name={owner}", "-c", f"user.email={email}",
            "commit", "-q", "-m", f"Download counts: total {total}", folder=folder)
        run("git", "push", "-q", "origin", f"HEAD:refs/heads/{BRANCH}", folder=folder)


if __name__ == "__main__":
    main()
