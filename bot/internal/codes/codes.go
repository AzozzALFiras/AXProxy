package codes

import (
	"crypto/rand"
	"strings"
)

// Crockford base32 (no I/L/O/U) for readability.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Generate creates a 16-char activation code formatted as XXXX-XXXX-XXXX-XXXX.
// Uses 16 random bytes mod 32 (no bias because 256 is divisible by 32).
func Generate() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	var b strings.Builder
	for i, by := range raw {
		b.WriteByte(alphabet[int(by)%len(alphabet)])
		if i%4 == 3 && i < 15 {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// ExtractCode pulls the first 16 alphanumeric characters out of arbitrary text
// (handling pasted text like "أرسل كود التفعيل:ABCD-EFGH-IJKL-MNOP" or
// "ABCDEFGHIJKLMNOP" without dashes) and returns the canonical XXXX-XXXX-XXXX-XXXX
// form. Returns "" if no 16-char alphanumeric run exists.
func ExtractCode(text string) string {
	text = strings.ToUpper(text)
	var b strings.Builder
	for _, r := range text {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) < 16 {
		return ""
	}
	s = s[:16]
	return s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
}

// RandomShortID returns 16 hex chars (8 random bytes).
func RandomShortID() string {
	var b [8]byte
	rand.Read(b[:])
	const hex = "0123456789abcdef"
	out := make([]byte, 16)
	for i, x := range b {
		out[i*2] = hex[x>>4]
		out[i*2+1] = hex[x&0xf]
	}
	return string(out)
}

// RandomEmailTag generates a 12-char identifier used as XRay client email tag.
func RandomEmailTag() string {
	var b [9]byte
	rand.Read(b[:])
	const a = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, 12)
	for i := range out {
		out[i] = a[int(b[i%len(b)])%len(a)]
		b[i%len(b)] = byte((int(b[i%len(b)]) + 7) & 0xff)
	}
	return string(out)
}
