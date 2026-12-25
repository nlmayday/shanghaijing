package scene

// ConfigForTest exposes the scene's configuration so a test can wire the
// tutorial on a rig built without it (P2-B15).
func (s *Scene) ConfigForTest() *Config { return &s.cfg }
