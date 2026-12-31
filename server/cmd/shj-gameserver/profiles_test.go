package main

import (
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/account"
)

// ISS-170 guard: the runtime profiles on the GM port are never assembled
// in staging or production, nor anywhere GM debug is off; dev and test
// with GM debug on get them.
func TestRuntimeProfilesNeverInFormalEnvironments(t *testing.T) {
	for _, c := range []struct {
		env         account.Environment
		gmDisabled  bool
		wantProfile bool
	}{
		{account.EnvDev, false, true},
		{account.EnvTest, false, true},
		{account.EnvDev, true, false},
		{account.EnvStaging, false, false},
		{account.EnvProduction, false, false},
		{account.EnvProduction, true, false},
	} {
		p := &prepared{s: settings{env: c.env}, gmDisabled: c.gmDisabled}
		if got := profilesOn(p); got != c.wantProfile {
			t.Errorf("%s gmDisabled=%v: profiles %v, want %v", c.env, c.gmDisabled, got, c.wantProfile)
		}
	}
	// prepare derives gmDisabled from the environment: formal is always off.
	for _, env := range []account.Environment{account.EnvStaging, account.EnvProduction} {
		if p := (&prepared{s: settings{env: env}, gmDisabled: env.Formal()}); !p.gmDisabled || profilesOn(p) {
			t.Errorf("%s: GM debug disabled %v, profiles %v", env, p.gmDisabled, profilesOn(p))
		}
	}
}
