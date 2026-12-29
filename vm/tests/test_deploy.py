"""Everything that needs no VM: values, inventory and rendered files."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import yaml

VM = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(VM))

from common import deploy as common     # noqa: E402
import deploy                           # noqa: E402

TOKEN = "11111111-2222-3333-4444-555555555555"


class DeployTest(unittest.TestCase):
    def setUp(self):
        environment = patch.dict(os.environ, CONSUL_BOOTSTRAP_TOKEN=TOKEN)
        environment.start()
        self.addCleanup(environment.stop)
        self.site = common.read(VM / "values.example.yaml")
        self.server = self.site["parameters"]["server"]
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.directory = Path(temporary.name)

    def inventory(self):
        path = self.directory / "values.yaml"
        path.write_text(yaml.safe_dump(self.site))
        return deploy.build_inventory(common.load(path))

    def refused(self, text):
        with self.assertRaises(common.Refused) as caught:
            self.inventory()
        self.assertIn(text, str(caught.exception))
        self.assertNotIn(TOKEN, str(caught.exception))

    def render(self):
        """{node: {component: {release, files}}} from the real Ansible tasks."""
        inventory = self.inventory()
        inventory["all"]["vars"].update(home=str(VM), output=str(self.directory), ansible_python_interpreter=sys.executable)
        file = self.directory / "inventory.json"
        file.write_text(json.dumps(inventory))
        done = subprocess.run(["ansible-playbook", "-i", str(file), str(VM / "tests/render.yml")], text=True,
                              capture_output=True, env={**os.environ, "ANSIBLE_CONFIG": str(VM / "playbooks/ansible.cfg")})
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        return {n: json.loads((self.directory / f"{n}.json").read_text()) for n in inventory["all"]["hosts"]}

    def test_placement(self):
        self.site["nodes"].append({"name": "node4", "host": "10.0.0.4"})
        self.server["nodes"] = ["node4", "node2", "node3"]
        self.server["storage"]["nodes"] = {"node2": "/mnt/consul"}
        servers = self.inventory()["all"]["children"]["server"]["hosts"]
        self.assertEqual(servers["node4"], {"server_id": 1, "data_dir": "/var/opt/consul"})
        self.assertEqual(servers["node2"], {"server_id": 2, "data_dir": "/mnt/consul"})

    def test_refusals(self):
        self.server["replicas"] = 5
        self.refused("there are 3 nodes for it")
        self.server["replicas"] = 3
        self.server["replica"] = 3
        self.refused("parameters.server: unknown replica")
        del self.server["replica"]
        self.site["parameters"]["global"]["secrets"]["server"]["bootstrapToken"] = "${MISSING}"
        self.refused("the variable MISSING is not set")

    def test_rendered_files(self):
        self.server["extraConfig"] = {"performance": {"raft_multiplier": 1}}
        files = self.render()["node2"]["server"]["files"]
        config = json.loads(files["secrets/consul/server.json"])
        self.assertEqual((config["node_name"], config["advertise_addr"]), ("consul-server-2", "10.0.0.2"))
        self.assertEqual(config["retry_join"], ["10.0.0.1", "10.0.0.2", "10.0.0.3"])
        self.assertEqual(config["acl"]["default_policy"], "deny")
        self.assertEqual(json.loads(files["secrets/consul/extra.json"])["performance"], {"raft_multiplier": 1})
        self.assertNotIn(TOKEN, files["compose.yaml"])
        self.assertEqual(files["secrets/token/token"], TOKEN)

    def test_images_have_one_set_of_names(self):
        images = common.read(VM / "product.yaml")["images"]
        self.assertEqual(set(images), set(common.read(VM / "config/defaults.yaml")["images"]))

    def test_image_takes_files_by_name(self):
        """This directory holds private keys on developer machines."""
        copied = [w for line in (VM / "Dockerfile").read_text().splitlines() if line.startswith("COPY ") for w in line.split()[1:-1]]
        self.assertFalse({".", "dev-kit", "tests"} & set(copied))
        for name in copied:
            self.assertTrue((VM / name).exists(), name)


if __name__ == "__main__":
    unittest.main()
