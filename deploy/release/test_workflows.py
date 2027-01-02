"""Rules that hold for every workflow file: pinned actions, read-only access, no release secret."""

from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]
FOLDER = ROOT / ".github" / "workflows"
OWN = "github.repository == 'clevermischief/kit-and-bard'"
# An action is named by the full commit it was reviewed at. A tag or a branch can move.
# The comment names the exact version whose tag is that commit, so a pin can be checked.
PINNED = re.compile(r"[\w.-]+/[\w./-]+@[0-9a-f]{40} # v\d+\.\d+\.\d+")
# GitHub has deprecated Node.js 20 for actions. By its release notes, each action below runs
# on Node.js 24 from this major version on. An action joins the list when it is first used.
NODE24 = {
    "actions/checkout": 5,
    "actions/setup-go": 6,
    "actions/setup-node": 5,
    "actions/setup-python": 6,
    "actions/upload-artifact": 6,
    "docker/build-push-action": 7,
    "docker/setup-buildx-action": 4,
    "docker/setup-qemu-action": 4,
    "gitleaks/gitleaks-action": 3,
    "golangci/golangci-lint-action": 9,
}
# A step runs with pipefail. `head` leaves after its lines, and a command that is still
# writing to it then ends with status 141, which fails the step now and then.
EARLY = re.compile(r"\|\s*head\b")


def uses(text):
    return re.findall(r"(?m)^\s*(?:- )?uses:\s*(.+)$", text)


def behind(action):
    """Why a pinned action would not run on Node.js 24, or nothing."""
    name, major = re.fullmatch(r"([^@]+)@[0-9a-f]{40} # v(\d+)\.\d+\.\d+", action).groups()
    if name not in NODE24:
        return f"{name} is not in the list of actions checked for Node.js 24"
    if int(major) < NODE24[name]:
        return f"{name} runs on Node.js 24 from v{NODE24[name]}, not v{major}"
    return None


class WorkflowTests(unittest.TestCase):
    def setUp(self):
        self.texts = {path.name: path.read_text(encoding="utf-8") for path in FOLDER.glob("*.y*ml")}

    def test_these_are_the_workflows(self):
        self.assertEqual(sorted(self.texts), ["ci.yml", "guide.yml", "release.yml"])

    def test_every_action_is_pinned_to_a_full_commit(self):
        for name, text in self.texts.items():
            found = uses(text)
            self.assertTrue(found, name)
            for action in found:
                with self.subTest(workflow=name, action=action):
                    self.assertRegex(action, f"^{PINNED.pattern}$")

    def test_the_pin_rule_refuses_a_tag_a_branch_a_short_commit_and_a_loose_version(self):
        commit = "3d3c42e5aac5ba805825da76410c181273ba90b1"
        self.assertTrue(PINNED.fullmatch(f"actions/checkout@{commit} # v7.0.1"))
        for moving in (
            "actions/checkout@v7",
            "actions/checkout@main",
            f"actions/checkout@{commit[:12]} # v7.0.1",
            f"actions/checkout@{commit}",
            f"actions/checkout@{commit} # v7",
            f"actions/checkout@{commit} # v7, after v7.0.1",
        ):
            with self.subTest(moving):
                self.assertIsNone(PINNED.fullmatch(moving))
        self.assertEqual(uses("      - uses: a/b@v1\n        uses: c/d@v2\n"), ["a/b@v1", "c/d@v2"])

    def test_every_action_runs_on_node_24(self):
        for name, text in self.texts.items():
            for action in uses(text):
                with self.subTest(workflow=name, action=action):
                    self.assertIsNone(behind(action))

    def test_the_node_rule_refuses_an_older_major_version_and_an_unlisted_action(self):
        commit = "3d3c42e5aac5ba805825da76410c181273ba90b1"
        self.assertIsNone(behind(f"actions/checkout@{commit} # v7.0.1"))
        self.assertIsNone(behind(f"actions/checkout@{commit} # v5.0.0"))
        self.assertIn("from v5, not v4", behind(f"actions/checkout@{commit} # v4.4.0"))
        self.assertIn("from v6, not v5", behind(f"actions/upload-artifact@{commit} # v5.0.0"))
        self.assertIn("not in the list", behind(f"example/new-action@{commit} # v1.0.0"))

    def test_no_command_pipes_into_head(self):
        for name, text in self.texts.items():
            with self.subTest(name):
                self.assertNotRegex(text, EARLY)
        self.assertRegex("          sha256sum --version | head -n 1\n", EARLY)
        self.assertRegex("kitandbard-smoke:amd64 -version |head -2", EARLY)
        self.assertNotRegex("          sha256sum --version | sed -n 1p\n", EARLY)

    def test_no_workflow_can_write_or_name_a_secret_of_its_own(self):
        for name, text in self.texts.items():
            with self.subTest(name):
                self.assertEqual(
                    re.findall(r"(?m)^permissions:\n((?:  .+\n)+)", text), ["  contents: read\n"]
                )
                self.assertNotIn("permissions:", text.split("\njobs:\n", 1)[1])
                self.assertLessEqual(set(re.findall(r"secrets\.(\w+)", text)), {"GITHUB_TOKEN"})
                self.assertNotIn("pull_request_target", text)

    def test_a_copy_of_the_repository_skips_the_weekly_runs(self):
        for name in ("ci.yml", "guide.yml"):
            text = self.texts[name]
            self.assertIn("  schedule:\n", text)
            parts = re.split(r"(?m)^  (?=[\w-]+:\n    name:)", text.split("\njobs:\n", 1)[1])
            jobs = [part for part in parts if part.strip()]
            self.assertGreaterEqual(len(jobs), 1)
            for job in jobs:
                with self.subTest(workflow=name, job=job.split(":", 1)[0]):
                    conditions = re.findall(r"(?m)^    if: (.+)$", job)
                    self.assertEqual(len(conditions), 1)
                    self.assertIn(OWN, conditions[0])
                    self.assertIn("schedule", conditions[0])

    def test_the_guide_check_runs_on_linux_and_windows_with_the_guides_own_commands(self):
        text = self.texts["guide.yml"]
        triggers = text.split("\non:\n")[1].split("\npermissions:")[0]
        self.assertEqual(re.findall(r"(?m)^  (\w+):", triggers), ["workflow_dispatch", "schedule"])
        self.assertIn("os: [ubuntu-24.04, windows-2025]", text)
        self.assertIn("shell: bash", text)
        for action in ("fetch", "run"):
            self.assertIn(
                f'python -B deploy/release/guide_check.py {action} "$RUNNER_TEMP/guide"', text
            )

    def test_the_release_check_starts_the_candidate_on_published_data(self):
        text = self.texts["release.yml"]
        self.assertIn(
            "python3 -B deploy/release/upgrade_check.py kitandbard-smoke:${{ matrix.arch }} \\\n"
            "            ghcr.io/clevermischief/kit-and-bard:latest --platform linux/${{ matrix.arch }}\n",
            text,
        )
        self.assertIn("run-name: Release ${{ inputs.version }}\n", text)


if __name__ == "__main__":
    unittest.main()
