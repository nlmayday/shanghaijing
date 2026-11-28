package combat

import (
	"slices"
	"strings"
)

// Event classes of the stable same-instant order (02_requirements/05 §4.4,
// TC-ORDER-001; 05_technology/01 §4). Events sort by OrderKey:
//
//  1. At ascending (absolute milliseconds);
//  2. Class ascending, in this order:
//     ClassStatusExpire – statuses and shields whose expiry is due end first,
//     so nothing that has ended still applies at that instant;
//     ClassCommit – skill commits (resources, cooldowns) of that instant;
//     ClassDamage – hits, including periodic ticks;
//     ClassHeal – heals and shields applied after the damage of the instant;
//     ClassDeath – death checks after all HP changes of the instant;
//     ClassDerived – derived effects queued by the events above;
//  3. Source ascending (byte order of the source ID);
//  4. Seq ascending (the source's own sequence number).
//
// The key is total for distinct events, so the outcome does not depend on
// arrival order.
const (
	ClassStatusExpire = 10
	ClassCommit       = 20
	ClassDamage       = 30
	ClassHeal         = 40
	ClassDeath        = 50
	ClassDerived      = 60
)

// CompareOrder compares two keys in the stable event order.
func CompareOrder(a, b OrderKey) int {
	switch {
	case a.At != b.At:
		return cmpInt(int64(a.At), int64(b.At))
	case a.Class != b.Class:
		return cmpInt(int64(a.Class), int64(b.Class))
	case a.Source != b.Source:
		return strings.Compare(a.Source, b.Source)
	case a.Seq != b.Seq:
		if a.Seq < b.Seq {
			return -1
		}
		return 1
	}
	return 0
}

func cmpInt(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// SortEvents sorts keys into the stable event order in place.
func SortEvents(keys []OrderKey) {
	slices.SortStableFunc(keys, CompareOrder)
}
