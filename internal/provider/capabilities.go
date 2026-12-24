package provider

// Capabilities is what p can actually do with the session ref names: its own
// per-session answer where it has one, otherwise the interfaces it implements.
func Capabilities(p Provider, ref SessionRef) SessionCapabilities {
	if dynamic, ok := p.(SessionCapabilityProvider); ok {
		return dynamic.Capabilities(ref)
	}
	var caps SessionCapabilities
	_, caps.Rename = p.(SessionRenamer)
	_, caps.Archive = p.(SessionArchiver)
	_, caps.Delete = p.(SessionDeleter)
	_, caps.ReversibleDelete = p.(ReversibleSessionDeleter)
	if relocator, ok := p.(SessionRelocator); ok {
		caps.RelocateFork = relocator.SupportsRelocate(RelocateFork)
		caps.RelocateMove = relocator.SupportsRelocate(RelocateMove)
	}
	return caps
}
