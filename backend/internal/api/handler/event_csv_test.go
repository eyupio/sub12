package handler

import (
	"testing"
	"time"

	"github.com/jnnngs/sub-12/backend/internal/model"
)

func TestCsvSafeNeutralisesFormulaPrefixes(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"Alice":             "Alice",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1":                "'+1",
		"-2":                "'-2",
		"@SUM(A1)":          "'@SUM(A1)",
		"\tcmd":             "'\tcmd",
		"Team = Best":       "Team = Best",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestEventResultsCSVRow_CsvSafesEveryUserSourcedField pins that the results
// row builder csv-safes every attacker-reachable string, including the
// per-shot result. event_scores.result is free text per discipline, so a
// scorer-supplied value like `=HYPERLINK(...)` must be neutralised before a
// downloaded CSV is opened in a spreadsheet.
func TestEventResultsCSVRow_CsvSafesEveryUserSourcedField(t *testing.T) {
	ev := &model.Event{Slug: "abc123", Name: "=CMD('calc')", Discipline: "@danger"}
	s := &model.EventScore{Lane: 3, ShotNumber: 1, Result: "=HYPERLINK(\"https://evil.test\",\"click\")", RecordedAt: time.Unix(0, 0).UTC()}
	row := eventResultsCSVRow(ev, s, "-rogue", "+pwn")
	want := []string{"abc123", "'=CMD('calc')", "'@danger", "'-rogue", "'+pwn", "3", "1", "'=HYPERLINK(\"https://evil.test\",\"click\")", "1970-01-01T00:00:00Z"}
	if len(row) != len(want) {
		t.Fatalf("row length = %d, want %d", len(row), len(want))
	}
	for i := range want {
		if row[i] != want[i] {
			t.Errorf("row[%d] = %q, want %q", i, row[i], want[i])
		}
	}
}
