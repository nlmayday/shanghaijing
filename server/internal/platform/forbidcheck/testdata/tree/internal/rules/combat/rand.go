package combat

import "math/rand"

// Roll is a fixture violation: math/rand in rules.
func Roll() int { return rand.Intn(6) }
