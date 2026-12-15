"""Builders for the crafted agent reports of scenario E (a simulated Proxmox
node reporting through the agent protocol, pkg/protocol wire types)."""

import datetime

CLUSTER = "standalone-e2e-pve1"
NODE = "e2e-pve1"
GiB = 1 << 30


def guest_ref(kind, vmid):
    return f"pve:{CLUSTER}:{kind}:{vmid}"


def storage_ref(name, shared=False):
    return f"pve:{CLUSTER}:storage:{'shared' if shared else NODE}:{name}"


def disk(volid, storage, name, size, shared=False):
    return {"external_ref": f"pve:{CLUSTER}:disk:{volid}", "storage_ref": storage_ref(storage, shared),
            "name": name, "volume": volid, "size_bytes": size}


def guest(kind, vmid, name, state="running", macs=(), ips=(), disks=(), template=False, cpus=2, mem=4 * GiB,
          legacy=False):
    """legacy=True mimics an older agent that sends mac_addresses without nics."""
    g = {"external_ref": guest_ref(kind, vmid), "type": kind, "vmid": vmid, "name": name, "state": state,
            "cpus": cpus, "memory_max": mem, "disk_max": sum(d["size_bytes"] for d in disks),
            "os_type": "l26" if kind == "qemu" else "debian", "mac_addresses": list(macs),
            "ip_addresses": list(ips), "tags": [], "template": template, "disks": list(disks)}
    if not legacy:
        g["nics"] = [{"name": f"net{i}", "mac": m.lower(), "bridge": "vmbr0"} for i, m in enumerate(macs)]
    return g


def container(cid, name, image="nginx:latest", state="running"):
    return {"external_ref": f"docker:{cid}", "id": cid, "name": name, "image": image, "state": state,
            "status": "Up", "runtime": "runc", "created_at": "2026-01-01T00:00:00Z", "ports": []}


def pools():
    return [
        {"external_ref": storage_ref("local-lvm"), "name": "local-lvm", "type": "lvm-thin", "total": 500 * GiB,
         "used": 120 * GiB, "shared": False, "enabled": True, "content": ["images", "rootdir"]},
        {"external_ref": storage_ref("cephpool", True), "name": "cephpool", "type": "ceph", "total": 4096 * GiB,
         "used": 1024 * GiB, "shared": True, "enabled": True, "content": ["images"]},
    ]


def inventory(guests, containers, storage=None, complete=True):
    return {
        "host": {"hostname": NODE, "os": "linux", "platform": "debian", "platform_version": "13.1",
                 "kernel_version": "6.14.8-pve", "arch": "amd64", "virtualization": "", "virtualization_role": "",
                 "machine_id": "e2e0000000000000000000000000pve1", "cpu_model": "AMD EPYC 7543", "cpu_cores": 32,
                 "cpu_threads": 64, "memory_total": 256 * GiB, "swap_total": 0,
                 "boot_time": "2026-01-01T00:00:00Z", "primary_ip": "10.88.0.2"},
        "interfaces": [{"name": "vmbr0", "mac": "aa:aa:aa:00:00:02", "addresses": ["10.88.0.2/24"], "mtu": 1500,
                        "speed_mbps": 10000, "is_up": True, "is_uplink": True, "is_virtual": True}],
        "filesystems": [{"mountpoint": "/", "device": "/dev/mapper/pve-root", "fstype": "ext4",
                         "total": 100 * GiB, "used": 20 * GiB}],
        "hypervisor": "proxmox",
        "proxmox": {"version": "9.0.3", "cluster_id": CLUSTER, "node": NODE},
        "guests": guests,
        "containers": containers,
        "storage_pools": pools() if storage is None else storage,
        "guests_complete": complete,
        "containers_complete": complete,
        "storage_complete": complete,
    }


def report(inv=None, guests_live=()):
    now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    body = {"protocol_version": 1, "agent_version": "e2e", "timestamp": now,
            "metrics": {"cpu_percent": 12.5, "load1": 0.5, "memory_used": 64 * GiB, "memory_total": 256 * GiB,
                        "disk_used": 20 * GiB, "disk_total": 100 * GiB, "net_rx_bps": 4_000_000,
                        "net_tx_bps": 2_000_000, "uptime_seconds": 1000, "processes": 300,
                        "interfaces": [{"name": "vmbr0", "rx_bps": 4_000_000, "tx_bps": 2_000_000,
                                        "rx_bytes": 1, "tx_bytes": 1, "is_uplink": True}]},
            "guests": list(guests_live), "capabilities": ["proxmox"]}
    if inv is not None:
        body["inventory"] = inv
    return body


def enroll_body(token, hostname, macs=(), ips=()):
    return {"token": token, "name": "", "agent_version": "e2e", "protocol_version": 1,
            "host": {"hostname": hostname, "os": "linux", "platform": "debian", "platform_version": "13",
                     "arch": "amd64", "cpu_cores": 2, "cpu_threads": 2, "memory_total": 4 * GiB},
            "mac_addresses": list(macs), "ip_addresses": list(ips), "capabilities": []}
