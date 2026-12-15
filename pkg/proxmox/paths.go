package proxmox

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
)

// Guest types as used in API paths, cluster resources and external references.
const (
	GuestTypeQemu = "qemu"
	GuestTypeLXC  = "lxc"
)

// Proxmox node names are host names; storage ids start with a letter. Inputs
// are validated before being placed into a URL path so a crafted name can
// never address another endpoint.
var (
	nodeNamePattern  = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,62})$`)
	storageIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]{0,127}$`)
)

// maxVMID is the largest id Proxmox accepts (999999999).
const maxVMID = 999_999_999

func validateNode(node string) error {
	if !nodeNamePattern.MatchString(node) {
		return fmt.Errorf("%w: invalid node name %q", ErrInvalidArgument, node)
	}
	return nil
}

func validateVMID(vmid int) error {
	if vmid < 1 || vmid > maxVMID {
		return fmt.Errorf("%w: invalid vmid %d", ErrInvalidArgument, vmid)
	}
	return nil
}

// nodePath returns "/nodes/<node>" + suffix after validating node.
func nodePath(node, suffix string) (string, error) {
	if err := validateNode(node); err != nil {
		return "", err
	}
	return "/nodes/" + url.PathEscape(node) + suffix, nil
}

// guestPath returns "/nodes/<node>/<type>/<vmid>" + suffix.
func guestPath(node, guestType string, vmid int, suffix string) (string, error) {
	if guestType != GuestTypeQemu && guestType != GuestTypeLXC {
		return "", fmt.Errorf("%w: invalid guest type %q", ErrInvalidArgument, guestType)
	}
	if err := validateVMID(vmid); err != nil {
		return "", err
	}
	return nodePath(node, "/"+guestType+"/"+strconv.Itoa(vmid)+suffix)
}
