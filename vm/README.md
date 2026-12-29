# Consul servers on virtual machines

Installs and updates three or five Consul servers on your Linux VMs, with gossip
encryption and ACLs. The default ACL policy is `deny`. It connects by SSH and runs
the containers with Docker Compose. Kubernetes is not needed.

You can start it from the archive, as a Docker image or with the GitLab pipeline of
`vm-installer`. The files and the result are always the same.

## Prepare the VMs

| Item | Requirement |
| --- | --- |
| VMs | Three or five with IPv4 addresses |
| Software | Linux, Docker Engine with Compose v2, Python 3.8 or later |
| Access | SSH with a key, a user with passwordless sudo |
| Storage | One mounted directory per server, writable for UID 100, at least 1 GiB free |

Open ports 8300, 8301 and 8302 between the servers, and 8500, 8502 and 8600 for
clients. HTTP is not encrypted, TLS is not supported yet.

## Install from the archive

Use any Linux machine that reaches the VMs by SSH. It needs Python 3.10 or later and
the OpenSSH client, but no Docker.

1. Unpack the archive and install Ansible:

   ```sh
   unzip qubership-consul-vm-<version>.zip
   cd qubership-consul-vm-<version>
   python3 -m venv ~/consul-vm && . ~/consul-vm/bin/activate
   pip install -r requirements.txt
   ```

2. Copy `values.example.yaml` to `values.yaml`. Enter the VMs, the SSH key, the data
   directory and the token. The token is a UUID, `uuidgen` prints one.
3. Look at what will happen, then install:

   ```sh
   ./deploy.py plan
   ./deploy.py apply
   ./deploy.py verify
   ```

## Install with Docker

Put `values.yaml` and the key into one directory:

```sh
docker run --rm -v "$PWD:/site" \
  ghcr.io/netcracker/qubership-consul-vm:<version> apply --values /site/values.yaml
```

Pass passwords written as `${NAME}` with `-e NAME` or `--env-file`.

## Change something

Change `values.yaml` and run `apply` again. It replaces one server at a time and
stops if one does not recover. Correct the cause and run `apply` again.

For a new release, use its archive or image with your old `values.yaml`.

If the disk of a server is lost, mount an empty one at the same path and run
`./deploy.py apply --replace-node <name>`.

## Parameters

All defaults are in [config/defaults.yaml](config/defaults.yaml). An unknown name is an error.
Names under `parameters` match the Helm chart.

- `parameters.global.secrets.server.bootstrapToken` is the management token. It
  cannot be changed after the installation.
- `parameters.server.extraConfig` is added to the Consul configuration as it is.
- The gossip key is generated once and kept in the data directory.

## Limits

- Servers cannot be added or removed after the installation yet.
- Backup, disaster recovery and the ACL configurator are not part of it yet.

## Try a change

[dev-kit/deploy.sh](dev-kit/deploy.sh) builds the image from the working copy and runs
it with the values and the key in `dev-kit/site/`. Git ignores that directory.
