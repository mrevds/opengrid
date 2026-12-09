//go:build !linux && !darwin

package platform

// ListSystemFonts returns the standard Office compatibility font list.
func ListSystemFonts() []string {
	return MergeAndSortFonts(nil)
}
