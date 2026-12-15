package reward

// Thaw exposes thaw to the external tests: the bundle a snapshot grants
// and the number of audited replacements.
func (r Rules) Thaw(bundleID string, raw []byte) (Bundle, int, error) {
	b, fbs, _, err := r.thaw(bundleID, raw)
	return b, len(fbs), err
}
