package steps

import (
	"bufio"
	"bytes"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

// Checksums maps artifact names ("linux-amd64-infradash-agent") to SHA-256
// digests, as published in checksums.txt (sha256sum format).
type Checksums map[string][32]byte

// ArtifactName returns the checksums.txt key for a binary.
func ArtifactName(goos, arch, binary string) string { return goos + "-" + arch + "-" + binary }

// ParseChecksums parses "<hex>  <name>" lines. Binary-mode markers ("*name")
// are accepted; malformed lines are rejected so a tampered file fails loudly.
func ParseChecksums(data []byte) (Checksums, error) {
	out := Checksums{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("checksums.txt line %d: expected \"<sha256>  <name>\"", n)
		}
		sum, err := hex.DecodeString(fields[0])
		if err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("checksums.txt line %d: invalid SHA-256 digest", n)
		}
		name := strings.TrimPrefix(fields[1], "*")
		var digest [32]byte
		copy(digest[:], sum)
		out[name] = digest
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("checksums.txt is empty")
	}
	return out, nil
}

// DigestEqual compares two digests in constant time.
func DigestEqual(a, b [32]byte) bool { return subtle.ConstantTimeCompare(a[:], b[:]) == 1 }
