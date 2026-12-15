package collector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// ZFS limits.
const (
	zpoolTimeout        = 5 * time.Second
	maxZpoolOutputBytes = 1 << 20
)

// zpoolFallbackPaths are tried when zpool is not on PATH (interactive shells
// of unprivileged users often lack the sbin directories).
var zpoolFallbackPaths = []string{"/usr/sbin/zpool", "/sbin/zpool", "/usr/local/sbin/zpool"}

// zfsDevice is the ZFS control device. A hardened unit with PrivateDevices
// hides it: zpool would then fail on every call, so the collector is treated
// as unavailable rather than failing (which would block storage
// reconciliation for the other sources).
const zfsDevice = "/dev/zfs"

// zfsCollector lists ZFS pools with "zpool list -Hp -o name,size,alloc".
type zfsCollector struct {
	bin string
	run func(ctx context.Context, bin string, args ...string) ([]byte, error)
}

// detectZFS returns a collector when the zpool binary and /dev/zfs exist,
// nil otherwise.
func detectZFS() *zfsCollector {
	if _, err := os.Stat(zfsDevice); err != nil {
		return nil
	}
	bin, err := exec.LookPath("zpool")
	if err != nil {
		bin = ""
		for _, p := range zpoolFallbackPaths {
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				bin = p
				break
			}
		}
	}
	if bin == "" {
		return nil
	}
	return &zfsCollector{bin: bin, run: runCommand}
}

// pools returns one storage pool per zpool.
func (z *zfsCollector) pools(ctx context.Context) ([]protocol.StoragePool, error) {
	ctx, cancel := context.WithTimeout(ctx, zpoolTimeout)
	defer cancel()
	out, err := z.run(ctx, z.bin, "list", "-Hp", "-o", "name,size,alloc")
	if err != nil {
		return nil, err
	}
	return ParseZpoolList(out)
}

// ParseZpoolList parses tab-separated "name size alloc" lines (bytes, -p).
func ParseZpoolList(out []byte) ([]protocol.StoragePool, error) {
	pools := []protocol.StoragePool{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			fields = strings.Fields(line)
		}
		if len(fields) != 3 || fields[0] == "" || len(fields[0]) > 255 {
			return nil, fmt.Errorf("zpool: unexpected output line %q", sanitizeText(line, 80))
		}
		size, err1 := strconv.ParseUint(fields[1], 10, 64)
		alloc, err2 := strconv.ParseUint(fields[2], 10, 64)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("zpool: invalid sizes for pool %q", sanitizeText(fields[0], 80))
		}
		pools = append(pools, protocol.StoragePool{
			ExternalRef: protocol.ZFSPoolRef(fields[0]),
			Name:        sanitizeText(fields[0], 255),
			Type:        "zfs",
			Total:       size,
			Used:        min(alloc, size),
			Enabled:     true,
			Content:     []string{},
		})
		if len(pools) > protocol.MaxStoragePools {
			return nil, errors.New("zpool: too many pools")
		}
	}
	return pools, nil
}

// runCommand executes bin directly (never through a shell) with a minimal
// environment and a bounded output buffer.
func runCommand(ctx context.Context, bin string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.WaitDelay = time.Second
	stdout := &limitedBuffer{max: maxZpoolOutputBytes}
	stderr := &limitedBuffer{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if msg := sanitizeText(stderr.String(), 200); msg != "" {
			return nil, fmt.Errorf("%s: %w: %s", bin, err, msg)
		}
		return nil, fmt.Errorf("%s: %w", bin, err)
	}
	if stdout.overflow {
		return nil, fmt.Errorf("%s: output larger than %d bytes", bin, maxZpoolOutputBytes)
	}
	return stdout.Bytes(), nil
}

// limitedBuffer keeps at most max bytes and records an overflow. The buffer
// is a named field, not embedded: an embedded bytes.Buffer would expose
// ReadFrom, which io.Copy (used by os/exec) prefers over Write, bypassing the
// limit.
type limitedBuffer struct {
	buf      bytes.Buffer
	max      int
	overflow bool
}

// Write implements io.Writer; it never fails so the child is never blocked.
func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room < len(p) {
		b.overflow = true
		if room > 0 {
			b.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return b.buf.Write(p)
}

// Bytes returns the kept output.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }

// String returns the kept output as a string.
func (b *limitedBuffer) String() string { return b.buf.String() }
