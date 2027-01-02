"""The upgrade check with a stand-in for Docker that records each command. No container starts."""

import io
import tarfile
import unittest

import upgrade_check


def archive(*names):
    """What `docker cp <container>:/data -` writes for a data folder with these files."""
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode="w") as tar:
        folder = tarfile.TarInfo("data")
        folder.type = tarfile.DIRTYPE
        tar.addfile(folder)
        for name in names:
            info = tarfile.TarInfo(f"data/{name}")
            info.size = 1
            tar.addfile(info, io.BytesIO(b"x"))
    return data.getvalue()


class Docker:
    """Answers the commands of the check. Only the images named healthy pass their health check."""

    def __init__(self, healthy=("published", "candidate"), files=("kitandbard.db", "master.key")):
        self.calls = []
        self.healthy = healthy
        self.files = files
        self.failing = ""
        self.images = {}

    def __call__(self, *args):
        self.calls.append(args)
        if args[0] == self.failing:
            return 125, b"the daemon said no\n"
        if args[0] == "run":
            container = f"container-{len(self.images) + 1}"
            self.images[container] = args[-1]
            return 0, f"{container}\n".encode()
        if args[0] == "exec":
            return (0 if self.images[args[1]] in self.healthy else 1), b""
        if args[0] == "cp":
            return 0, archive(*self.files)
        if args[0] == "logs":
            return 0, b"could not open the database\n"
        return 0, b""

    def words(self):
        return [call[0] for call in self.calls]

    def check(self):
        upgrade_check.check("candidate", "published", "linux/arm64", self, lambda _: None)


class UpgradeTests(unittest.TestCase):
    def test_the_candidate_starts_on_the_volume_the_published_release_wrote(self):
        docker = Docker()
        docker.check()
        one = ["run", "exec", "stop", "cp", "rm"]
        self.assertEqual(docker.words(), ["pull", "volume", *one, *one, "volume"])
        self.assertEqual(docker.calls[0], ("pull", "--platform", "linux/arm64", "published"))
        runs = [call for call in docker.calls if call[0] == "run"]
        self.assertEqual([run[-1] for run in runs], ["published", "candidate"])
        volume = docker.calls[1][2]
        for run in runs:
            self.assertEqual(run[1:6], ("-d", "--platform", "linux/arm64", "-v", f"{volume}:/data"))
            self.assertIn("DATA_DIR=/data", run)
        # The published release has stopped before the candidate opens the same files.
        self.assertLess(
            docker.calls.index(("rm", "-f", "container-1")), docker.calls.index(runs[1])
        )
        self.assertEqual(docker.calls[-1], ("volume", "rm", "-f", volume))
        self.assertIn(("stop", "--time", "20", "container-2"), docker.calls)

    def test_a_candidate_that_never_reports_healthy_fails_and_everything_is_removed(self):
        docker = Docker(healthy=("published",))
        with self.assertRaisesRegex(ValueError, "candidate did not report healthy") as caught:
            docker.check()
        self.assertIn("could not open the database", str(caught.exception))
        asked = [call for call in docker.calls if call[:2] == ("exec", "container-2")]
        self.assertEqual(len(asked), upgrade_check.WAIT)
        self.assertNotIn(("stop", "--time", "20", "container-2"), docker.calls)
        self.assertIn(("rm", "-f", "container-1"), docker.calls)
        self.assertIn(("rm", "-f", "container-2"), docker.calls)
        self.assertEqual(docker.calls[-1][:3], ("volume", "rm", "-f"))

    def test_a_published_release_that_wrote_nothing_proves_nothing(self):
        docker = Docker(files=())
        with self.assertRaisesRegex(ValueError, "nothing to upgrade"):
            docker.check()
        self.assertEqual(docker.words().count("run"), 1)
        self.assertEqual(docker.calls[-1][:3], ("volume", "rm", "-f"))

    def test_a_failed_docker_command_stops_with_its_output(self):
        for word, later in (("pull", "volume"), ("run", "exec"), ("stop", "cp")):
            with self.subTest(word=word):
                docker = Docker()
                docker.failing = word
                with self.assertRaisesRegex(
                    ValueError, f"docker {word} failed.*the daemon said no"
                ):
                    docker.check()
                self.assertNotIn(later, docker.words()[:-1])

    def test_only_files_count_as_data(self):
        self.assertEqual(upgrade_check.written(archive()), [])
        self.assertEqual(upgrade_check.written(archive("b", "a")), ["data/a", "data/b"])


if __name__ == "__main__":
    unittest.main()
