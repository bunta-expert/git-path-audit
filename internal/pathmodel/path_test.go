package pathmodel

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPathOwnsRawBytesAndSplitsStructurally(t *testing.T) {
	raw := []byte("docs/한글.md")
	p := New(raw)
	raw[0] = 'X'
	if got := string(p.Raw()); got != "docs/한글.md" {
		t.Fatalf("raw changed through caller: %q", got)
	}
	copyOut := p.Raw()
	copyOut[0] = 'Y'
	if got := p.Identity(); got != "docs/한글.md" {
		t.Fatalf("raw changed through returned copy: %q", got)
	}
	components := p.Components()
	if len(components) != 2 || components[1].Raw != "한글.md" || components[1].Start != 5 {
		t.Fatalf("components = %#v", components)
	}
}

func TestComponentsRetainInvalidStructure(t *testing.T) {
	got := New([]byte("/a//../")).Components()
	want := []string{"", "a", "", "..", ""}
	if len(got) != len(want) {
		t.Fatalf("got %d components", len(got))
	}
	for i := range want {
		if got[i].Raw != want[i] {
			t.Errorf("component %d = %q, want %q", i, got[i].Raw, want[i])
		}
	}
}

func TestDisplaySecurityBoundary(t *testing.T) {
	bidi := []rune{0x061c, 0x200e, 0x200f, 0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069}
	invisible := []rune{0x00ad, 0x034f, 0x180e, 0x200b, 0x200c, 0x200d, 0x2060, 0x2061, 0x2062, 0x2063, 0x2064, 0xfeff}
	var hostile []byte
	for b := byte(0); b < 0x20; b++ {
		hostile = append(hostile, b)
	}
	hostile = append(hostile, 0x7f, 0xff)
	for _, r := range append(bidi, invisible...) {
		hostile = utf8.AppendRune(hostile, r)
	}
	for r := rune(0x0080); r <= 0x009f; r++ {
		hostile = utf8.AppendRune(hostile, r)
	}
	hostile = utf8.AppendRune(hostile, 0x2028)
	hostile = utf8.AppendRune(hostile, 0x2029)
	hostile = append(hostile, []byte("/한글/emoji-😀/name. ")...)
	got := Display(hostile)
	if !utf8.ValidString(got) {
		t.Fatal("display is not valid UTF-8")
	}
	if !strings.Contains(got, `\x00\x01`) || !strings.Contains(got, `\xFF`) ||
		!strings.Contains(got, `\u{202E}`) || !strings.Contains(got, `\u{200B}`) ||
		!strings.Contains(got, `\u{0085}`) || !strings.Contains(got, `\u{2028}`) ||
		!strings.Contains(got, "한글") || !strings.Contains(got, "😀") ||
		!strings.HasSuffix(got, `name\u{002E}\u{0020}`) {
		t.Fatalf("unexpected display: %q", got)
	}
	for _, b := range []byte(got) {
		if b < 0x20 || b == 0x7f {
			t.Fatalf("raw control 0x%02X in display", b)
		}
	}
	for _, r := range got {
		if IsUnsafeFormatRune(r) {
			t.Fatalf("raw unsafe rune U+%04X in display", r)
		}
	}
}

func TestDisplayEscapesANSILookingInput(t *testing.T) {
	got := Display([]byte("x\x1b[31m\ny\r\t"))
	if strings.ContainsAny(got, "\x1b\n\r\t") || got != `x\x1B[31m\x0Ay\x0D\x09` {
		t.Fatalf("Display() = %q", got)
	}
}

func TestDisplayEscapesPathDelimitersWithoutDoubleEscapingGeneratedEscapes(t *testing.T) {
	control := Display([]byte("a\nb"))
	literal := Display([]byte(`a\x0Ab`))
	quoted := Display([]byte(`quote"slash\percent%tick` + "`"))

	if control != `a\x0Ab` {
		t.Fatalf("control display = %q", control)
	}
	if literal != `a\\x0Ab` {
		t.Fatalf("literal escape-looking display = %q", literal)
	}
	if control == literal {
		t.Fatalf("distinct raw paths share display %q", control)
	}
	if quoted != "quote\\\"slash\\\\percent%tick`" {
		t.Fatalf("quoted display = %q", quoted)
	}
}

func TestArtifactURIRoundTrip(t *testing.T) {
	cases := [][]byte{
		[]byte("docs/한글 file.md"),
		[]byte("a/%?#.txt"),
		[]byte("../escape"),
		[]byte("/absolute"),
		[]byte{'x', '/', 0xff},
	}
	for _, raw := range cases {
		t.Run(fmt.Sprintf("%x", raw), func(t *testing.T) {
			encoded := ArtifactURI(raw)
			decoded, err := url.PathUnescape(encoded)
			if err != nil || !bytes.Equal([]byte(decoded), raw) {
				t.Fatalf("round trip %q -> %q -> %x (%v)", raw, encoded, decoded, err)
			}
			if bytes.HasPrefix(raw, []byte("../")) && strings.HasPrefix(encoded, "../") {
				t.Fatalf("dot traversal was not encoded: %q", encoded)
			}
		})
	}
}

func FuzzDisplayIsAlwaysSafe(f *testing.F) {
	f.Add([]byte("ordinary/한글.md"))
	f.Add([]byte("\x1b[31m\n\xff\xe2\x80\xae"))
	f.Add([]byte("component. /next"))
	f.Add([]byte(`quote"slash\percent%tick` + "`"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got := Display(raw)
		if !utf8.ValidString(got) {
			t.Fatal("display is not valid UTF-8")
		}
		for _, b := range []byte(got) {
			if b < 0x20 || b == 0x7f {
				t.Fatalf("raw control 0x%02X", b)
			}
		}
		for _, r := range got {
			if IsUnsafeFormatRune(r) {
				t.Fatalf("raw unsafe rune U+%04X", r)
			}
		}
	})
}

func FuzzArtifactURIRoundTrip(f *testing.F) {
	f.Add([]byte("docs/file.txt"))
	f.Add([]byte("../\xff/%?#"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		encoded := ArtifactURI(raw)
		decoded, err := url.PathUnescape(encoded)
		if err != nil || !bytes.Equal([]byte(decoded), raw) {
			t.Fatalf("round trip failed: %q -> %q -> %x (%v)", raw, encoded, decoded, err)
		}
	})
}
