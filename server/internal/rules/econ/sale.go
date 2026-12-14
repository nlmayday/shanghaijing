package econ

import "fmt"

// SaleProceeds is what the NPC pays for a piece (02_requirements/24 §7.1,
// §7.2; 05_technology/02 §8; 00 §3 note; ISS-292): the
// equipment_vendor_liability accrued when the piece was generated
// (VendorPrice, stored with the instance), settled as it is and never
// recomputed; a tutorial piece (progression entitlement, DEC-2026-066) is
// worth 0. The proceeds are no new system output.
func SaleProceeds(liability int64, entitlement bool) (int64, error) {
	if liability < 0 {
		return 0, fmt.Errorf("%w: vendor liability %d", ErrBadInput, liability)
	}
	if entitlement {
		return 0, nil
	}
	return liability, nil
}

// BuybackPrice is the 24-hour buyback price: the original sale proceeds,
// without a fee (24 §8.2).
func BuybackPrice(proceeds int64) int64 { return proceeds }
