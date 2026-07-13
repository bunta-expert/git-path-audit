package pathmodel

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Display renders raw path bytes without terminal controls or invisible format characters.
func Display(raw []byte) string {
	var out strings.Builder
	for i := 0; i < len(raw); {
		b := raw[i]
		if b < utf8.RuneSelf {
			switch {
			case b < 0x20 || b == 0x7f:
				fmt.Fprintf(&out, `\x%02X`, b)
			case b == '\\':
				out.WriteString(`\\`)
			case b == '"':
				out.WriteString(`\"`)
			case (b == ' ' || b == '.') && inUnsafeSuffix(raw, i):
				fmt.Fprintf(&out, `\u{%04X}`, b)
			default:
				out.WriteByte(b)
			}
			i++
			continue
		}

		r, size := utf8.DecodeRune(raw[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&out, `\x%02X`, b)
			i++
			continue
		}
		if IsUnsafeFormatRune(r) {
			if r <= 0xffff {
				fmt.Fprintf(&out, `\u{%04X}`, r)
			} else {
				fmt.Fprintf(&out, `\U{%08X}`, r)
			}
		} else {
			out.WriteRune(r)
		}
		i += size
	}
	return out.String()
}

func inUnsafeSuffix(raw []byte, at int) bool {
	for i := at; i < len(raw) && raw[i] != '/'; i++ {
		if raw[i] != ' ' && raw[i] != '.' {
			return false
		}
	}
	return true
}

// IsBidiControl reports whether r is in the GPA105 set.
func IsBidiControl(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f ||
		(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// IsInvisibleFormat reports whether r is in the bounded GPA106 set.
func IsInvisibleFormat(r rune) bool {
	switch r {
	case 0x00ad, 0x034f, 0x180e, 0x200b, 0x200c, 0x200d,
		0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0xfeff:
		return true
	default:
		return false
	}
}

// IsUnsafeFormatRune is the presentation boundary shared by all reporters.
func IsUnsafeFormatRune(r rune) bool {
	return IsBidiControl(r) || IsInvisibleFormat(r) ||
		(r >= 0x0080 && r <= 0x009f) || r == 0x2028 || r == 0x2029
}
