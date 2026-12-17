package customsource

// Older sources without a descriptor implement the v1 interface. A descriptor,
// including one with no permissions, is authoritative whenever present.
func supports(s Source, need Capability) bool {
	d, ok := s.(Described)
	return !ok || d.Descriptor().Capabilities&need == need
}
