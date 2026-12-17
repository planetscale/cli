package printer

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fatih/color"
)

type nilCellRow struct {
	Name      string `header:"name" json:"name"`
	MaxCount  *int   `header:"max_count,n/a" json:"max_count"`
	Enabled   bool   `header:"enabled" json:"enabled"`
	Target    *int   `header:"target,n/a" json:"target"`
	CreatedAt int64  `header:"created_at" json:"created_at"`
}

// A nil pointer field used to render no cell at all, so every value after it
// lined up under the wrong header.
func TestPrintResourceKeepsColumnsAlignedWithNilFields(t *testing.T) {
	format := Human
	var out bytes.Buffer
	p := NewPrinter(&format)
	p.SetResourceOutput(&out)

	if err := p.PrintResource(&nilCellRow{Name: "main", Enabled: true, CreatedAt: 42}); err != nil {
		t.Fatalf("print resource: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected a header and a row, got %q", out.String())
	}

	// The separator line has one run of dashes per rendered column.
	columns := len(strings.Fields(lines[1]))
	values := strings.Fields(lines[len(lines)-1])
	if len(values) != columns {
		t.Fatalf("expected %d values for %d columns, got %v", columns, columns, values)
	}

	want := []string{"main", "n/a", "Yes", "n/a", "42"}
	for i := range want {
		if values[i] != want[i] {
			t.Errorf("column %d: got %q, want %q", i, values[i], want[i])
		}
	}
}

func TestPrintJSONDoesNotEscapeHTMLPlaceholders(t *testing.T) {
	format := JSON
	var out bytes.Buffer
	p := NewPrinter(&format)
	p.SetResourceOutput(&out)

	if err := p.PrintJSON(map[string]string{"next_step": "pscale branch list <database> --org <org> --format json"}); err != nil {
		t.Fatalf("print json: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "<database>") || !strings.Contains(got, "<org>") {
		t.Fatalf("expected unescaped placeholders, got %s", got)
	}
	if strings.Contains(got, `\u003c`) || strings.Contains(got, `\u003e`) {
		t.Fatalf("expected no escaped angle brackets, got %s", got)
	}
}

type timestampRow struct {
	Name      string `header:"name" json:"name"`
	CreatedAt int64  `header:"created_at,timestamp(ms|utc|RFC3339)" json:"created_at"`
}

func TestPrintResourceShowsAbsoluteTimestamps(t *testing.T) {
	format := Human
	var out bytes.Buffer
	p := NewPrinter(&format)
	p.SetResourceOutput(&out)

	row := &timestampRow{Name: "main", CreatedAt: GetMilliseconds(time.Date(2022, time.March, 4, 15, 4, 5, 0, time.UTC))}
	if err := p.PrintResource(row); err != nil {
		t.Fatalf("print resource: %v", err)
	}

	if !strings.Contains(out.String(), "2022-03-04T15:04:05Z") {
		t.Fatalf("expected an RFC3339 timestamp, got %q", out.String())
	}
	if strings.Contains(out.String(), "ago") {
		t.Fatalf("expected no relative time, got %q", out.String())
	}
}

type escapeRow struct {
	Name string `header:"name" json:"name"`
}

func TestPrintResourceSanitizesHumanOutputOnly(t *testing.T) {
	const name = "evil\x1b]52;c;YWJj\x07\x1b[2Jname"

	human := Human
	var out bytes.Buffer
	p := NewPrinter(&human)
	p.SetResourceOutput(&out)
	if err := p.PrintResource([]*escapeRow{{Name: name}}); err != nil {
		t.Fatalf("print resource: %v", err)
	}
	if strings.ContainsAny(out.String(), "\x1b\x07") || !strings.Contains(out.String(), "evil]52;c;YWJj[2Jname") {
		t.Fatalf("expected escape sequences neutralized, got %q", out.String())
	}

	jsonFormat := JSON
	out.Reset()
	p = NewPrinter(&jsonFormat)
	p.SetResourceOutput(&out)
	if err := p.PrintResource([]*escapeRow{{Name: name}}); err != nil {
		t.Fatalf("print resource: %v", err)
	}
	var rows []escapeRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if len(rows) != 1 || rows[0].Name != name {
		t.Fatalf("expected JSON to keep the raw value, got %q", out.String())
	}
}

func TestPrinterSanitizesPrintfArgsButKeepsColor(t *testing.T) {
	noColor := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = noColor })

	format := Human
	var out bytes.Buffer
	p := NewPrinter(&format)
	p.SetHumanOutput(&out)

	p.Printf("%s %s %s %v\n", BoldBlue("db\x1b[8m"), "title\x1b]0;pwned\x07", "hid\x1b[8;1mden\tcol\x1b[0m", errors.New("err\x1b[1A"))

	want := color.New(color.FgBlue).Add(color.Bold).Sprint("db[8m") + " title]0;pwned hid[8;1mden\tcol\x1b[0m err[1A\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestSanitizeStyledTextKeepsEveryHelperColor(t *testing.T) {
	noColor := color.NoColor
	color.NoColor = false
	t.Cleanup(func() { color.NoColor = noColor })

	styled := []string{
		BoldBlue("x"), BoldRed("x"), BoldGreen("x"), BoldBlack("x"), BoldYellow("x"), Red("x"), Bold("x"),
		color.New(color.Faint).Sprint("x"),
	}
	for _, s := range styled {
		if got := sanitizeStyledText(s); got != s {
			t.Errorf("sanitizeStyledText(%q) = %q, want unchanged", s, got)
		}
	}
}
