package tx

import (
	"cmp"
	"slices"
)

// ResourceType is the resource_type_order of the business lock table
// (05_technology/02 §2): locks are taken by type order, then by stable ID.
type ResourceType int

// Resource types of the lock table that P2 commands use. ResAccount is not
// in the table; account-level commands lock their account right after the
// character type and before any instance (ISS-246).
const (
	ResCharacter ResourceType = 10
	ResAccount   ResourceType = 11
	ResItem      ResourceType = 20
	ResWallet    ResourceType = 40
	ResReceive   ResourceType = 90 // receiving slots: a container of the owner
)

var knownTypes = map[ResourceType]bool{ResCharacter: true, ResAccount: true, ResItem: true, ResWallet: true,
	ResReceive: true}

// LockKey is one business lock.
type LockKey struct {
	Type ResourceType
	ID   int64
}

// SortLocks returns the keys in the global lock order, each once.
func SortLocks(keys []LockKey) []LockKey {
	out := slices.Clone(keys)
	slices.SortFunc(out, func(a, b LockKey) int {
		if c := cmp.Compare(a.Type, b.Type); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return slices.Compact(out)
}

func validLocks(keys []LockKey) bool {
	for _, k := range keys {
		if !knownTypes[k.Type] || k.ID <= 0 {
			return false
		}
	}
	return true
}
