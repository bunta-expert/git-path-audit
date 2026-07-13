// Package report renders deterministic text, JSON, and SARIF output.
package report

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

// Format identifies a supported report representation.
type Format string

const (
	Text  Format = "text"
	JSON  Format = "json"
	SARIF Format = "sarif"
)

// Write renders a complete report.
func Write(w io.Writer, format Format, input audit.Report, toolVersion string) error {
	switch format {
	case Text:
		return writeText(w, input)
	case JSON:
		return writeJSON(w, input, toolVersion)
	case SARIF:
		return writeSARIF(w, input, toolVersion)
	default:
		return fmt.Errorf("unsupported report format %q", format)
	}
}

type asciiString string

func (s asciiString) MarshalJSON() ([]byte, error) {
	encoded, err := json.Marshal(string(s))
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	for i := 0; i < len(encoded); {
		if encoded[i] == 0x7f {
			output.WriteString(`\u007F`)
			i++
			continue
		}
		if encoded[i] < utf8.RuneSelf {
			output.WriteByte(encoded[i])
			i++
			continue
		}
		r, size := utf8.DecodeRune(encoded[i:])
		if r <= 0xffff {
			fmt.Fprintf(&output, `\u%04X`, r)
		} else {
			high, low := utf16.EncodeRune(r)
			fmt.Fprintf(&output, `\u%04X\u%04X`, high, low)
		}
		i += size
	}
	return output.Bytes(), nil
}

type pathDTO struct {
	RawPathBase64 string       `json:"raw_path_base64"`
	Path          *asciiString `json:"path,omitempty"`
	DisplayPath   asciiString  `json:"display_path"`
}

func newPathDTO(path pathmodel.Path) pathDTO {
	raw := path.Raw()
	result := pathDTO{
		RawPathBase64: base64.StdEncoding.EncodeToString(raw),
		DisplayPath:   asciiString(pathmodel.Display(raw)),
	}
	if utf8.Valid(raw) {
		value := asciiString(string(raw))
		result.Path = &value
	}
	return result
}

func marshalDocument(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func writeDocument(w io.Writer, data []byte) error {
	written, err := w.Write(data)
	if err != nil {
		return err
	}
	if written != len(data) {
		return io.ErrShortWrite
	}
	return nil
}
