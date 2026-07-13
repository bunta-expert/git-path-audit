package pathmodel

import "strings"

const upperHex = "0123456789ABCDEF"

// ArtifactURI percent-encodes raw path bytes for a relative SARIF artifact URI.
func ArtifactURI(raw []byte) string {
	var out strings.Builder
	componentStart := 0
	for i := 0; i <= len(raw); i++ {
		if i != len(raw) && raw[i] != '/' {
			continue
		}
		component := raw[componentStart:i]
		dotSegment := string(component) == "." || string(component) == ".."
		for _, b := range component {
			if isUnreserved(b) && !(dotSegment && b == '.') {
				out.WriteByte(b)
			} else {
				writePercent(&out, b)
			}
		}
		if i < len(raw) {
			if i == 0 || i == len(raw)-1 || (i > 0 && raw[i-1] == '/') {
				writePercent(&out, '/')
			} else {
				out.WriteByte('/')
			}
		}
		componentStart = i + 1
	}
	return out.String()
}

func isUnreserved(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' ||
		b == '-' || b == '.' || b == '_' || b == '~'
}

func writePercent(out *strings.Builder, b byte) {
	out.WriteByte('%')
	out.WriteByte(upperHex[b>>4])
	out.WriteByte(upperHex[b&0x0f])
}
