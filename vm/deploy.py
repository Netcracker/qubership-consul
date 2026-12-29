#!/usr/bin/env python3
"""Install and update Consul servers on virtual machines.

  ./deploy.py plan      show what would change, nothing is touched
  ./deploy.py apply     install, update or repair
  ./deploy.py verify    fail if a node is not healthy or differs from the values
"""

import sys

from common.deploy import Refused, component, data_dirs, main, node_addresses, placement

SERVER = {"project": "qubership-consul", "ports": [8300, 8301, 8302, 8500, 8502, 8600], "uid": 100,
          "min_free_mb": 1024}


def build_inventory(values):
    parameters, addresses = values["parameters"], node_addresses(values)
    server = parameters["server"]
    nodes = placement("server", server.get("nodes") or list(addresses)[:server["replicas"]], addresses)
    if len(nodes) != server["replicas"]:
        raise Refused(f"server.replicas is {server['replicas']}, but there are {len(nodes)} nodes for it")
    disks = data_dirs("server", server["storage"], nodes)
    servers = {node: {"server_id": number, "data_dir": disks[node]} for number, node in enumerate(nodes, 1)}
    return {"all": {
        "hosts": {name: {"ansible_host": host} for name, host in addresses.items()},
        "children": {"server": {"hosts": servers}},
        "vars": {"product": "consul", "parameters": parameters, "registry_auth": values["registryAuth"],
                 "components": {"server": component("server", SERVER, values, nodes)},
                 "servers": [addresses[node] for node in nodes]},
    }}


if __name__ == "__main__":
    sys.exit(main(__doc__, build_inventory))
