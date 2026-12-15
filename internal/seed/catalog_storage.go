package seed

import "time"

// poolSpec is a storage pool of the catalog. Proxmox storages (source
// proxmox) and ZFS pools (source agent) are reported by agents; manual ones
// are created through the API. Shared Proxmox storages are reported by every
// node listed in reporters.
type poolSpec struct {
	min       Size
	host      string
	reporters []string
	name, typ string
	totalGiB  int
	usedFrac  float64 // used fraction for pools without guest disks (dir, zfs, nfs)
	content   []string
	shared    bool
	source    string
	notes     string
}

var poolCatalog = []poolSpec{
	{min: SizeSmall, host: "pve-par-01", name: "local", typ: "dir", totalGiB: 98, usedFrac: 0.31, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
	{min: SizeSmall, host: "pve-par-01", name: "local-lvm", typ: "lvm-thin", totalGiB: 1700, content: []string{"images", "rootdir"}, source: "proxmox"},
	{min: SizeMedium, host: "pve-par-02", name: "local", typ: "dir", totalGiB: 98, usedFrac: 0.28, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
	{min: SizeMedium, host: "pve-par-02", name: "local-lvm", typ: "lvm-thin", totalGiB: 1700, content: []string{"images", "rootdir"}, source: "proxmox"},
	{min: SizeMedium, host: "pve-par-03", name: "local", typ: "dir", totalGiB: 94, usedFrac: 0.44, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
	{min: SizeMedium, host: "pve-par-03", name: "local-lvm", typ: "lvm-thin", totalGiB: 820, usedFrac: 0.88, content: []string{"images", "rootdir"}, source: "proxmox",
		notes: "Small NVMe: keep only CI scratch disks here."},
	{min: SizeSmall, host: "pve-par-01", reporters: []string{"pve-par-01", "pve-par-02", "pve-par-03"}, name: "ceph-vm", typ: "ceph", totalGiB: 6900,
		content: []string{"images", "rootdir"}, shared: true, source: "proxmox", notes: "RBD pool, 3 replicas over 6 OSDs."},
	{min: SizeMedium, host: "pve-fra-01", name: "local", typ: "dir", totalGiB: 98, usedFrac: 0.22, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
	{min: SizeMedium, host: "pve-fra-01", name: "local-zfs", typ: "zfs", totalGiB: 6900, content: []string{"images", "rootdir"}, source: "proxmox"},
	{min: SizeSmall, host: "pve-home-01", name: "local", typ: "dir", totalGiB: 60, usedFrac: 0.52, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
	{min: SizeSmall, host: "pve-home-01", name: "local-lvm", typ: "lvm-thin", totalGiB: 1700, content: []string{"images", "rootdir"}, source: "proxmox"},
	{min: SizeSmall, host: "pve-home-01", reporters: []string{"pve-home-01"}, name: "tank-nfs", typ: "nfs", totalGiB: 44600, usedFrac: 0.71,
		content: []string{"backup", "images", "iso"}, shared: true, source: "proxmox", notes: "NFS export of nas-01:/mnt/tank/proxmox."},
	{min: SizeSmall, host: "nas-01", name: "tank", typ: "zfs", totalGiB: 44600, usedFrac: 0.71, source: "agent", notes: "RAIDZ2, 6 × 12 TB."},
	{min: SizeSmall, host: "pbs-par-01", name: "datastore", typ: "zfs", totalGiB: 44600, usedFrac: 0.64, source: "agent", notes: "RAIDZ1, 4 × 16 TB."},
	{min: SizeMedium, host: "db-fra-01", name: "pgdata", typ: "zfs", totalGiB: 7100, usedFrac: 0.66, source: "agent", notes: "Striped mirrors, recordsize=16K."},
	{min: SizeSmall, host: "kvm-fra-01", name: "vg-vps", typ: "lvm", totalGiB: 5600, source: "manual", content: []string{"images"},
		notes: "Thick LVM volumes on RAID10 SSD."},
	{min: SizeMedium, host: "kvm-fra-02", name: "nvme-vds", typ: "lvm-thin", totalGiB: 7400, source: "manual", content: []string{"images"},
		notes: "Thin pool on 3 × 3.84 TB NVMe (RAID5)."},
}

// targetSpec is a backup target of the catalog.
type targetSpec struct {
	min                      Size
	key, name, typ, asset    string
	site, provider, endpoint string
	capacitySource, mount    string
	totalGiB, usedGiB, warn  int
	notes                    string
}

var targetCatalog = []targetSpec{
	{min: SizeSmall, key: "pbs", name: "PBS Paris", typ: "pbs", asset: "pbs-par-01", site: "par", provider: "Self-hosted",
		endpoint: "pbs-par-01.par.acme.example:8007 (datastore main)", capacitySource: "agent", mount: "/mnt/datastore/main", warn: 85,
		notes: "Nightly vzdump of every Paris guest, verify jobs on Sundays."},
	{min: SizeSmall, key: "box", name: "Storage Box FRA", typ: "storage_box", site: "fra", provider: "MainLink Storage",
		endpoint: "u284113.storagebox.example (SFTP/BorgBackup)", capacitySource: "manual", totalGiB: 10240, usedGiB: 6730, warn: 90,
		notes: "Off-site copy of databases and home lab data."},
	{min: SizeSmall, key: "s3", name: "S3 Offsite", typ: "s3", provider: "Nimbus Object Storage",
		endpoint: "s3.nl-ams.nimbus.example / acme-backups", capacitySource: "manual", totalGiB: 25600, usedGiB: 8020, warn: 80,
		notes: "Bucket quota 25 TiB, object lock 30 days."},
}

// jobSpec is a backup job of the catalog with its last run.
type jobSpec struct {
	min                 Size
	target, asset, name string
	schedule, retention string
	disabled            bool
	status              string // success|warning|failed|running|"" (never ran)
	sizeGiB             float64
	message             string
	ago                 time.Duration
}

var jobCatalog = []jobSpec{
	{min: SizeSmall, target: "pbs", asset: "web-01", name: "web-01 nightly", schedule: "daily 01:00", retention: "keep-daily=7, keep-weekly=4", status: "success", sizeGiB: 21.4, ago: 7 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "web-02", name: "web-02 nightly", schedule: "daily 01:00", retention: "keep-daily=7, keep-weekly=4", status: "success", sizeGiB: 20.9, ago: 7 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "web-03", name: "web-03 nightly", schedule: "daily 01:00", retention: "keep-daily=7, keep-weekly=4", status: "success", sizeGiB: 19.7, ago: 7 * time.Hour},
	{min: SizeSmall, target: "pbs", asset: "db-primary", name: "db-primary nightly", schedule: "daily 01:30", retention: "keep-daily=14, keep-monthly=6", status: "success", sizeGiB: 412.6, ago: 6 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "mail-01", name: "mail-01 nightly", schedule: "daily 02:00", retention: "keep-daily=14", status: "failed",
		message: "TASK ERROR: job failed: backup write data failed: connection reset by peer", ago: 5*time.Hour + 40*time.Minute},
	{min: SizeMedium, target: "pbs", asset: "git-01", name: "git-01 nightly", schedule: "daily 02:00", retention: "keep-daily=14", status: "success", sizeGiB: 187.3, ago: 5 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "mon-01", name: "mon-01 nightly", schedule: "daily 02:30", retention: "keep-daily=7", status: "success", sizeGiB: 96.2, ago: 5 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "minio-01", name: "minio-01 weekly", schedule: "sun 03:00", retention: "keep-weekly=8", status: "success", sizeGiB: 1033.8, ago: 3 * 24 * time.Hour},
	{min: SizeMedium, target: "pbs", asset: "erp-01", name: "erp-01 nightly", schedule: "daily 01:15", retention: "keep-daily=30", status: "warning", sizeGiB: 88.5,
		message: "backup finished with 1 warning: skipped disk scsi1 (backup=0)", ago: 6*time.Hour + 20*time.Minute},
	{min: SizeSmall, target: "box", asset: "db-primary", name: "db-primary pg_basebackup", schedule: "daily 03:00", retention: "14 days", status: "success", sizeGiB: 96.4, ago: 4 * time.Hour},
	{min: SizeMedium, target: "box", asset: "db-fra-01", name: "db-fra-01 pgBackRest full", schedule: "sun 01:00", retention: "4 full", status: "success", sizeGiB: 2210, ago: 3*24*time.Hour + 2*time.Hour},
	{min: SizeMedium, target: "box", asset: "db-fra-01", name: "db-fra-01 pgBackRest diff", schedule: "daily 01:00", retention: "7 diff", status: "running", ago: 25 * time.Minute},
	{min: SizeSmall, target: "box", asset: "nas-01", name: "nas-01 photos (borg)", schedule: "daily 04:00", retention: "keep-daily=7, keep-monthly=12", status: "success", sizeGiB: 3.2, ago: 3 * time.Hour},
	{min: SizeSmall, target: "box", asset: "homeassistant", name: "homeassistant snapshots", schedule: "daily 05:00", retention: "10 copies", status: "success", sizeGiB: 1.4, ago: 2 * time.Hour},
	{min: SizeSmall, target: "box", asset: "vps-acme-shop", name: "acme-shop files + db", schedule: "every 6h", retention: "28 copies", status: "success", sizeGiB: 12.8, ago: 90 * time.Minute},
	{min: SizeMedium, target: "s3", asset: "minio-01", name: "minio-01 bucket mirror", schedule: "hourly", retention: "versioning 30 days", status: "success", sizeGiB: 4.1, ago: 35 * time.Minute},
	{min: SizeMedium, target: "s3", asset: "git-01", name: "git-01 repositories", schedule: "daily 03:30", retention: "30 days", status: "failed",
		message: "upload failed: 403 SignatureDoesNotMatch (access key rotated?)", ago: 4*time.Hour + 30*time.Minute},
	{min: SizeMedium, target: "s3", asset: "nextcloud", name: "nextcloud data", schedule: "daily 04:30", retention: "30 days", status: "success", sizeGiB: 7.6, ago: 3*time.Hour + 30*time.Minute},
	{min: SizeMedium, target: "s3", asset: "elastic-01", name: "elastic snapshots", schedule: "daily 00:30", retention: "14 snapshots", status: "warning", sizeGiB: 64.2,
		message: "snapshot PARTIAL: 2 of 48 shards failed", ago: 8 * time.Hour},
	{min: SizeSmall, target: "s3", asset: "pbs-par-01", name: "PBS offsite sync", schedule: "daily 06:00", retention: "keep-daily=7", status: "success", sizeGiB: 238.0, ago: 1 * time.Hour},
	{min: SizeMedium, target: "s3", asset: "vps-legacy-07", name: "legacy FTP archive", schedule: "manual", retention: "", disabled: true},
}
