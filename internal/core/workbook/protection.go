package workbook

import (
	"crypto/sha1" //nolint:gosec // Excel's sheet-protection format mandates SHA-1 for old files
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash"
	"strings"
	"unicode/utf16"
)

// SheetProtection mirrors Excel's Protect Sheet dialog ("Allow all users of this worksheet to:").
// The Allow* flags are true when the action stays permitted on a protected sheet; selecting
// locked/unlocked cells is permitted unless the No* flag is set (so the zero value matches Excel's defaults).
type SheetProtection struct {
	// PasswordHash is the legacy 16-bit Excel hash as upper-case hex ("" = no password).
	PasswordHash string `json:"passwordHash,omitempty"`
	// Modern (SHA-2) password data kept from imported files.
	AlgorithmName string `json:"algorithmName,omitempty"`
	HashValue     string `json:"hashValue,omitempty"`
	SaltValue     string `json:"saltValue,omitempty"`
	SpinCount     int    `json:"spinCount,omitempty"`

	AllowFormatCells      bool `json:"formatCells,omitempty"`
	AllowFormatColumns    bool `json:"formatColumns,omitempty"`
	AllowFormatRows       bool `json:"formatRows,omitempty"`
	AllowInsertColumns    bool `json:"insertColumns,omitempty"`
	AllowInsertRows       bool `json:"insertRows,omitempty"`
	AllowInsertHyperlinks bool `json:"insertHyperlinks,omitempty"`
	AllowDeleteColumns    bool `json:"deleteColumns,omitempty"`
	AllowDeleteRows       bool `json:"deleteRows,omitempty"`
	AllowSort             bool `json:"sort,omitempty"`
	AllowAutoFilter       bool `json:"autoFilter,omitempty"`
	AllowPivotTables      bool `json:"pivotTables,omitempty"`
	AllowObjects          bool `json:"objects,omitempty"`
	AllowScenarios        bool `json:"scenarios,omitempty"`
	NoSelectLocked        bool `json:"noSelectLocked,omitempty"`
	NoSelectUnlocked      bool `json:"noSelectUnlocked,omitempty"`
}

// HasPassword reports whether unprotecting requires a password.
func (p SheetProtection) HasPassword() bool {
	return p.PasswordHash != "" || p.HashValue != ""
}

// Allows reports whether the named action (formatCells, insertRows, sort, ...) is permitted.
func (p SheetProtection) Allows(action string) bool {
	switch action {
	case "formatCells":
		return p.AllowFormatCells
	case "formatColumns":
		return p.AllowFormatColumns
	case "formatRows":
		return p.AllowFormatRows
	case "insertColumns":
		return p.AllowInsertColumns
	case "insertRows":
		return p.AllowInsertRows
	case "insertHyperlinks":
		return p.AllowInsertHyperlinks
	case "deleteColumns":
		return p.AllowDeleteColumns
	case "deleteRows":
		return p.AllowDeleteRows
	case "sort":
		return p.AllowSort
	case "autoFilter":
		return p.AllowAutoFilter
	case "pivotTables":
		return p.AllowPivotTables
	}
	return false
}

// SetPassword stores the legacy hash of pw ("" clears the password).
func (p *SheetProtection) SetPassword(pw string) {
	p.AlgorithmName, p.HashValue, p.SaltValue, p.SpinCount = "", "", "", 0
	if pw == "" {
		p.PasswordHash = ""
		return
	}
	p.PasswordHash = LegacyPasswordHash(pw)
}

// CheckPassword verifies pw against the stored hash (always true when there is no password).
func (p SheetProtection) CheckPassword(pw string) bool {
	if !p.HasPassword() {
		return true
	}
	if p.HashValue != "" {
		return modernHash(p.AlgorithmName, p.SaltValue, p.SpinCount, pw) == p.HashValue
	}
	return strings.EqualFold(LegacyPasswordHash(pw), p.PasswordHash)
}

// LegacyPasswordHash is Excel's pre-2013 16-bit sheet password hash, as upper-case hex.
func LegacyPasswordHash(pw string) string {
	rs := utf16.Encode([]rune(pw))
	var h uint16
	for i := len(rs) - 1; i >= 0; i-- {
		h = ((h >> 14) & 1) | ((h << 1) & 0x7fff)
		h ^= rs[i] & 0xff
	}
	h = ((h >> 14) & 1) | ((h << 1) & 0x7fff)
	h ^= uint16(len(rs))
	h ^= 0xCE4B
	return fmt.Sprintf("%X", h)
}

func modernHash(alg, saltB64 string, spin int, pw string) string {
	var newHash func() hash.Hash
	switch strings.ToUpper(strings.ReplaceAll(alg, "-", "")) {
	case "SHA512":
		newHash = sha512.New
	case "SHA384":
		newHash = sha512.New384
	case "SHA256":
		newHash = sha256.New
	case "SHA1":
		newHash = sha1.New //nolint:gosec // see import comment
	default:
		return ""
	}
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil {
		return ""
	}
	u := utf16.Encode([]rune(pw))
	pwBytes := make([]byte, 0, len(u)*2)
	for _, c := range u {
		pwBytes = append(pwBytes, byte(c), byte(c>>8))
	}
	h := newHash()
	h.Write(salt)
	h.Write(pwBytes)
	sum := h.Sum(nil)
	var iter [4]byte
	for i := 0; i < spin; i++ {
		binary.LittleEndian.PutUint32(iter[:], uint32(i))
		h = newHash()
		h.Write(sum)
		h.Write(iter[:])
		sum = h.Sum(nil)
	}
	return base64.StdEncoding.EncodeToString(sum)
}
