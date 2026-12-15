package telemetry

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/infradash/infradash/internal/server/publicurl"
	"github.com/infradash/infradash/pkg/protocol"
)

// Distributed binaries. The download route only ever opens files whose name
// is built from these allow-lists, so no request can reach another path of
// the dist directory (or outside it).
var (
	distOS          = []string{"linux"}
	distArch        = []string{"amd64", "arm64"}
	distBinaryNames = []string{"infradash-agent", "infradash-installer"}
)

const (
	checksumsFile = "checksums.txt"
	// maxChecksumsBytes bounds the checksums file read by install-info.
	maxChecksumsBytes = 64 << 10
	// serverURLPlaceholder is replaced in deploy/install.sh when served.
	serverURLPlaceholder = "__INFRADASH_SERVER_URL__"
)

// artifactFor returns the dist file name of a download, or ok=false when
// any component is outside the allow-lists.
func artifactFor(goos, arch, binary string) (string, bool) {
	if !slices.Contains(distOS, goos) || !slices.Contains(distArch, arch) || !slices.Contains(distBinaryNames, binary) {
		return "", false
	}
	return protocol.ArtifactName(goos, arch, binary), true
}

// distPath returns the path of a dist file ("" when no dist dir is set).
func (m *Module) distPath(name string) string {
	if m.cfg.DistDir == "" {
		return ""
	}
	return filepath.Join(m.cfg.DistDir, name)
}

var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// parseChecksums parses sha256sum output ("<hex>  <name>" or "<hex> *<name>")
// into name → lower-case digest. Malformed lines are skipped.
func parseChecksums(data []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if sha256Re.MatchString(sum) && name != "" {
			out[name] = sum
		}
	}
	return out
}

// distBinaries lists the allow-listed binaries present in the dist directory
// with their published checksum (empty when checksums.txt is absent).
func (m *Module) distBinaries() []InstallBinary {
	out := []InstallBinary{}
	path := m.distPath(checksumsFile)
	if path == "" {
		return out
	}
	data, err := readFileLimited(path, maxChecksumsBytes)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.log.Warn("telemetry: cannot read checksums.txt", "err", err)
		}
		return out
	}
	sums := parseChecksums(data)
	for _, binary := range distBinaryNames {
		for _, goos := range distOS {
			for _, arch := range distArch {
				name, _ := artifactFor(goos, arch, binary)
				sum, ok := sums[name]
				if !ok {
					continue
				}
				st, err := os.Stat(m.distPath(name))
				if err != nil || !st.Mode().IsRegular() {
					continue // listed but not deployed: downloads would 404
				}
				out = append(out, InstallBinary{OS: goos, Arch: arch, Binary: binary, SHA256: sum, Size: st.Size()})
			}
		}
	}
	return out
}

func readFileLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("file too large")
	}
	return data, nil
}

var errUnsafeServerURL = errors.New("server URL is not safe to embed in a shell script")

// renderInstallScript bakes serverURL into the install script template. The
// URL is quoted in the script but must still never be able to break out of
// the quotes: anything not shell-safe is refused.
func renderInstallScript(tpl []byte, serverURL string) ([]byte, error) {
	if !publicurl.IsShellSafe(serverURL) {
		return nil, errUnsafeServerURL
	}
	return bytes.ReplaceAll(tpl, []byte(serverURLPlaceholder), []byte(serverURL)), nil
}
