package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/bunta-expert/git-path-audit/internal/audit"
	"github.com/bunta-expert/git-path-audit/internal/pathmodel"
)

func writeText(w io.Writer, input audit.Report) error {
	for _, finding := range input.Findings {
		var line strings.Builder
		fmt.Fprintf(&line, "%s %s %s: \"%s\" — %s",
			strings.ToUpper(string(finding.Severity)), finding.RuleID, finding.Title,
			pathmodel.Display(finding.Primary.Raw()), finding.Message)
		if finding.ComponentIndex != nil {
			fmt.Fprintf(&line, " [component=%d]", *finding.ComponentIndex)
		}
		if finding.Offset != nil {
			fmt.Fprintf(&line, " [offset=%d]", *finding.Offset)
		}
		if len(finding.Related) > 0 {
			line.WriteString(" related=[")
			for i, related := range finding.Related {
				if i > 0 {
					line.WriteString(", ")
				}
				fmt.Fprintf(&line, "\"%s\"", pathmodel.Display(related.Raw()))
			}
			line.WriteByte(']')
		}
		if finding.HelpURI != "" {
			fmt.Fprintf(&line, " [help=%s]", finding.HelpURI)
		}
		line.WriteByte('\n')
		if _, err := io.WriteString(w, line.String()); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "Scanned %d unique path(s): %d error(s), %d warning(s), %d note(s).\n",
		input.PathsScanned, input.Count(audit.Error), input.Count(audit.Warning), input.Count(audit.Note))
	return err
}
