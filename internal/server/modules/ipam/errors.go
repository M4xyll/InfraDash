package ipam

import (
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

func errSubnetNotFound() *httpx.Error  { return httpx.NotFound("Subnet") }
func errAddressNotFound() *httpx.Error { return httpx.NotFound("IP address") }

func errDuplicateAddress() *httpx.Error {
	return httpx.Conflict("This IP address is already recorded")
}

// mapWriteError turns constraint violations of ip_subnets / ip_addresses
// writes into explicit client errors; other errors pass through.
func mapWriteError(err error) error {
	if err == nil {
		return nil
	}
	name := db.ConstraintName(err)
	switch {
	case db.IsUniqueViolation(err):
		switch name {
		case "ip_subnets_cidr_key":
			return httpx.Conflict("A subnet with this CIDR already exists").WithCause(err)
		case "ip_addresses_address_key":
			return errDuplicateAddress().WithCause(err)
		case "ip_addresses_primary_key":
			return httpx.Conflict("Another primary address of this family was set concurrently for this asset; retry").WithCause(err)
		}
	case db.IsForeignKeyViolation(err):
		switch name {
		case "ip_subnets_location_id_fkey":
			return httpx.FieldError("location_id", "does not exist").WithCause(err)
		case "ip_subnets_routed_to_asset_id_fkey":
			return httpx.FieldError("routed_to_asset_id", "does not exist").WithCause(err)
		case "ip_addresses_asset_id_fkey":
			return httpx.FieldError("asset_id", "does not exist").WithCause(err)
		case "ip_addresses_subnet_id_fkey":
			return httpx.Conflict("The subnet was changed concurrently; retry").WithCause(err)
		}
	case db.IsCheckViolation(err) && name == "ip_subnets_vlan_id_check":
		return httpx.FieldError("vlan_id", "must be between 1 and 4094").WithCause(err)
	}
	return err
}
