package main

import (
	"slices"
	"testing"
)

// ISS-408⑤: a formal character's bag and character warehouse hold exactly
// the free capacity of its node plus its paid slots (none in P2); test
// characters are not judged (GM node sets move them).

// freeCap is the formal configuration's shape: bag 60 + 10, warehouse
// 120 + 20 at nodes 5, 9 and 13.
func freeCap(kind string, node int) int {
	base, bonus := 60, 10
	if kind == "CHAR_WAREHOUSE" {
		base, bonus = 120, 20
	}
	for _, at := range []int{5, 9, 13} {
		if node >= at {
			base += bonus
		}
	}
	return base
}

func TestCapacityMatchesTheNode(t *testing.T) {
	s := cleanState()
	s.FreeCapacity = freeCap
	s.Capacities = []Capacity{
		{ContainerID: 101, Kind: "BAG", CharacterID: 11, Capacity: 70, Node: 5},
		{ContainerID: 102, Kind: "CHAR_WAREHOUSE", CharacterID: 11, Capacity: 140, Node: 5},
		// a test character lowered by GM before ISS-408: not judged
		{ContainerID: 103, Kind: "BAG", CharacterID: 12, Capacity: 70, Node: 2, TestAccount: true},
	}
	if fs := Check(s); len(fs) != 0 {
		t.Fatalf("clean capacities: %v", fs)
	}
	s.Capacities = append(s.Capacities,
		Capacity{ContainerID: 104, Kind: "BAG", CharacterID: 13, Capacity: 60, Node: 9},
		Capacity{ContainerID: 105, Kind: "CHAR_WAREHOUSE", CharacterID: 13, Capacity: 170, Node: 9})
	fs := Check(s)
	if got := categories(fs); !slices.Equal(got, []Category{CatCapacity}) {
		t.Fatalf("categories %v, want only %s", got, CatCapacity)
	}
	if got := subjects(fs, CatCapacity); !slices.Equal(got, []string{"container 104", "container 105"}) {
		t.Fatalf("subjects %v", got)
	}
}

// Without the configuration the check is skipped (FreeCapacity nil).
func TestCapacityNeedsTheConfiguration(t *testing.T) {
	s := cleanState()
	s.Capacities = []Capacity{{ContainerID: 104, Kind: "BAG", CharacterID: 13, Capacity: 1, Node: 9}}
	if fs := Check(s); len(fs) != 0 {
		t.Fatalf("findings without configuration: %v", fs)
	}
}
