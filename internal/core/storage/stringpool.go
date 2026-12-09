// Package storage implements a memory-compact, GC-friendly chunked sparse grid for spreadsheet cells.
package storage

// StringPool deduplicates strings stored across cells via uint32 IDs.
// Index 0 is permanently reserved for the empty string "".
type StringPool struct {
	strings []string
	index   map[string]uint32
}

// NewStringPool initializes a StringPool with index 0 mapped to "".
func NewStringPool() *StringPool {
	return &StringPool{
		strings: []string{""},
		index:   map[string]uint32{"": 0},
	}
}

// Intern returns the unique ID for s, storing s if not yet present.
func (p *StringPool) Intern(s string) uint32 {
	if s == "" {
		return 0
	}
	if id, ok := p.index[s]; ok {
		return id
	}
	id := uint32(len(p.strings))
	p.strings = append(p.strings, s)
	p.index[s] = id
	return id
}

// Get retrieves the string associated with id, or "" if out of range.
func (p *StringPool) Get(id uint32) string {
	if int(id) >= len(p.strings) {
		return ""
	}
	return p.strings[id]
}

// Len returns the number of interned strings (including the empty string at index 0).
func (p *StringPool) Len() int {
	return len(p.strings)
}
