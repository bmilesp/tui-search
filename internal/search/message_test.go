package search

import (
	"encoding/base64"
	"testing"
)

// Wave 0 RED tests for SRCH-06 (counts) + decode of all 5 NDJSON message types
// incl. the base64 lines.bytes variant. Mirrors layout.go table-test discipline.
//
// These FAIL until message.go implements decodeLine + the typed value structs.

func TestDecode(t *testing.T) {
	t.Run("begin yields a path", func(t *testing.T) {
		v, err := decodeLine([]byte(`{"type":"begin","data":{"path":{"text":"a.go"}}}`))
		if err != nil {
			t.Fatalf("decodeLine begin: %v", err)
		}
		b, ok := v.(beginMsg)
		if !ok {
			t.Fatalf("expected beginMsg, got %T", v)
		}
		if b.path != "a.go" {
			t.Fatalf("begin path = %q, want a.go", b.path)
		}
	})

	t.Run("match (utf8 text) carries path, line, text, byte submatch offsets", func(t *testing.T) {
		line := `{"type":"match","data":{"path":{"text":"a.go"},"lines":{"text":"héllo world\n"},"line_number":1,"submatches":[{"match":{"text":"llo"},"start":3,"end":6}]}}`
		v, err := decodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decodeLine match: %v", err)
		}
		batch, ok := v.(matchBatchMsg)
		if !ok {
			t.Fatalf("expected matchBatchMsg, got %T", v)
		}
		if len(batch.matches) != 1 {
			t.Fatalf("expected 1 match, got %d", len(batch.matches))
		}
		m := batch.matches[0]
		if m.Path != "a.go" || m.LineNumber != 1 {
			t.Fatalf("match meta wrong: %+v", m)
		}
		if m.Line != "héllo world\n" {
			t.Fatalf("match line = %q", m.Line)
		}
		if len(m.Submatches) != 1 || m.Submatches[0].Start != 3 || m.Submatches[0].End != 6 {
			t.Fatalf("submatch byte offsets wrong: %+v", m.Submatches)
		}
	})

	t.Run("match (non-utf8 bytes) decodes base64 lines.bytes; offsets stay byte offsets", func(t *testing.T) {
		// "caf\xe9 match\n" Latin-1 → base64; "match" submatch at byte 5..10.
		raw := []byte("caf\xe9 match\n")
		b64 := base64.StdEncoding.EncodeToString(raw)
		line := `{"type":"match","data":{"path":{"text":"a.txt"},"lines":{"bytes":"` + b64 + `"},"line_number":2,"submatches":[{"match":{"bytes":"bWF0Y2g="},"start":5,"end":10}]}}`
		v, err := decodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decodeLine bytes match: %v", err)
		}
		batch, ok := v.(matchBatchMsg)
		if !ok {
			t.Fatalf("expected matchBatchMsg, got %T", v)
		}
		m := batch.matches[0]
		if m.Line != string(raw) {
			t.Fatalf("decoded line = %q, want %q", m.Line, string(raw))
		}
		if m.Submatches[0].Start != 5 || m.Submatches[0].End != 10 {
			t.Fatalf("bytes-variant offsets wrong: %+v", m.Submatches)
		}
	})

	t.Run("end yields path + per-file matched count (SRCH-06)", func(t *testing.T) {
		line := `{"type":"end","data":{"path":{"text":"a.go"},"stats":{"matched_lines":2,"matches":3}}}`
		v, err := decodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decodeLine end: %v", err)
		}
		e, ok := v.(endMsg)
		if !ok {
			t.Fatalf("expected endMsg, got %T", v)
		}
		if e.path != "a.go" || e.matches != 3 {
			t.Fatalf("end = %+v, want path a.go matches 3", e)
		}
	})

	t.Run("summary yields total match count (SRCH-06)", func(t *testing.T) {
		line := `{"type":"summary","data":{"stats":{"matches":7}}}`
		v, err := decodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decodeLine summary: %v", err)
		}
		s, ok := v.(summaryMsg)
		if !ok {
			t.Fatalf("expected summaryMsg, got %T", v)
		}
		if s.matches != 7 {
			t.Fatalf("summary matches = %d, want 7", s.matches)
		}
	})

	t.Run("context line is recognized and ignored (nil, no error)", func(t *testing.T) {
		line := `{"type":"context","data":{"path":{"text":"a.go"},"lines":{"text":"ctx\n"},"line_number":4}}`
		v, err := decodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decodeLine context should not error: %v", err)
		}
		if v != nil {
			t.Fatalf("context should decode to nil (ignored), got %T", v)
		}
	})
}
