package format

import (
	"bytes"
	"strings"
	"testing"
)

// fmtOne is a Format() wrapper for the single-statement cases below.
func fmtOne(t *testing.T, src string) string {
	t.Helper()
	got, err := Format(bytes.NewReader([]byte(src)))
	if err != nil {
		t.Fatalf("Format(%q) error: %v", src, err)
	}
	return got
}

// TestExplainJoinsTheRiver is the core of STYLE.md rule 19: "explain" is a
// clause keyword like "select" or "order by", padded into the same river as
// the statement it wraps -- not a prefix bolted on above it.
//
// Before EXPLAIN was handled at all, "explain" lexed as a bare identifier,
// statementKeyword returned "", and formatStatement's default arm ran
// flatJoin over the whole statement: any EXPLAIN cost you every clause break
// in the query underneath it, silently and with exit status 0.
func TestExplainJoinsTheRiver(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			// "explain" (7) is itself the widest keyword here, so it sets
			// the river and the query's own clauses indent under it.
			name: "explain sets the river",
			src:  "explain (analyze, buffers) select a, b from t where c = 1;",
			want: "explain (analyze, buffers)\n" +
				" select a, b\n" +
				"   from t\n" +
				"  where c = 1;\n",
		},
		{
			// "order by" (8) is wider, so it sets the river instead and the
			// EXPLAIN line indents by one -- the whole point of aligning it
			// rather than pinning it to column 0.
			name: "order by is wider and sets the river",
			src:  "explain (costs off, buffers, analyze) select name, location, country from circuits order by position <-> point(2.349014, 48.864716);",
			want: " explain (costs off, buffers, analyze)\n" +
				"  select name, location, country\n" +
				"    from circuits\n" +
				"order by position <-> point(2.349014, 48.864716);\n",
		},
		{
			name: "group by and order by together",
			src:  "explain (analyze, buffers) select a, b from t group by a order by b;",
			want: " explain (analyze, buffers)\n" +
				"  select a, b\n" +
				"    from t\n" +
				"group by a\n" +
				"order by b;\n",
		},
		{
			// A JOIN phrase can widen the river past every clause keyword
			// (riverWidth's maxJoinPhraseLen arm); EXPLAIN follows it.
			name: "a join phrase widens the river",
			src:  "explain select title, name from album left join track using(album_id) where album_id = 1;",
			want: "    explain\n" +
				"     select title, name\n" +
				"       from album\n" +
				"  left join track using(album_id)\n" +
				"      where album_id = 1;\n",
		},
		{
			name: "bare explain, no option list",
			src:  "explain select a, b from t where c = 1;",
			want: "explain\n select a, b\n   from t\n  where c = 1;\n",
		},
		{
			// The legacy spelling the grammar still accepts. It is preserved
			// as written, not rewritten into the parenthesized form (rule 1:
			// never change content). Its extra words are the clause's body,
			// so they do not widen the river.
			name: "legacy bare analyze verbose",
			src:  "explain analyze verbose select a, b from t where c = 1;",
			want: "explain analyze verbose\n select a, b\n   from t\n  where c = 1;\n",
		},
		{
			name: "long option list does not widen the river",
			src:  "explain (analyze, buffers, costs off, timing off, summary off) select a from t;",
			want: "explain (analyze, buffers, costs off, timing off, summary off)\n" +
				" select a\n" +
				"   from t;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmtOne(t, tc.src); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

// TestExplainNonSelectPayloads covers the DML statements EXPLAIN accepts:
// each still forms a clause river, so EXPLAIN aligns into it the same way.
func TestExplainNonSelectPayloads(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "insert",
			src:  "explain (analyze) insert into t (a) values (1);",
			want: "    explain (analyze)\ninsert into t(a)\n     values (1);\n",
		},
		{
			name: "update",
			src:  "explain (analyze) update t set a = 1 where b = 2;",
			want: "explain (analyze)\n update t\n    set a = 1\n  where b = 2;\n",
		},
		{
			name: "delete",
			src:  "explain (analyze) delete from t where b = 2;",
			want: "explain (analyze)\n delete\n   from t\n  where b = 2;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmtOne(t, tc.src); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

// TestExplainPayloadsWithNoRiver covers the statements that have no single
// top-level clause river for EXPLAIN to join. They fall back to an unpadded
// prefix line plus the statement formatted as it would be on its own.
func TestExplainPayloadsWithNoRiver(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			// EXECUTE is not a clause keyword at all.
			name: "execute",
			src:  "explain (analyze) execute p(1);",
			want: "explain (analyze)\nexecute p(1);\n",
		},
		{
			// A CTE list gets its own per-CTE layout; there is no top-level
			// river to align with.
			name: "with",
			src:  "explain (analyze) with x as (select 1 as n) select n from x;",
			want: "explain (analyze)\nwith x as (\n  select 1 as n\n)\nselect n from x;\n",
		},
		{
			name: "explain with nothing to wrap",
			src:  "explain;",
			want: "explain;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmtOne(t, tc.src); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

// TestExplainPrefixAlwaysBreaks: the EXPLAIN line keeps a line of its own
// even when the whole statement would fit inline, so what is being explained
// still reads as a statement and not as an argument (fitsInline's rule-19
// arm).
func TestExplainPrefixAlwaysBreaks(t *testing.T) {
	got := fmtOne(t, "explain select a from t;")
	if strings.HasPrefix(strings.TrimLeft(got, " "), "explain select") {
		t.Errorf("EXPLAIN collapsed onto one line with its payload:\n%s", got)
	}
	if lines := strings.Split(strings.TrimRight(got, "\n"), "\n"); len(lines) < 2 {
		t.Errorf("expected the prefix on its own line, got:\n%s", got)
	}
}

// TestExplainNoTrailingWhitespace guards the empty-body case: "explain" with
// no option list must not leave the clause-keyword/body separator behind.
func TestExplainNoTrailingWhitespace(t *testing.T) {
	for _, src := range []string{
		"explain select a, b from t where c = 1;",
		"explain (analyze) select a, b from t where c = 1;",
		"explain analyze select a from t;",
	} {
		for _, line := range strings.Split(fmtOne(t, src), "\n") {
			if line != strings.TrimRight(line, " \t") {
				t.Errorf("trailing whitespace in %q output line: %q", src, line)
			}
		}
	}
}

// TestExplainIdempotent guards the property the pre-filter use depends on:
// formatting already-formatted EXPLAIN output changes nothing. It is the
// river cases that make this worth testing -- the EXPLAIN line's own
// indentation is input to the next parse.
func TestExplainIdempotent(t *testing.T) {
	srcs := []string{
		"explain select a, b from t where c = 1;",
		"explain (analyze, buffers) select a from t;",
		"explain analyze select a from t;",
		"explain (analyze, buffers) select a, b from t group by a order by b;",
		"explain select title, name from album left join track using(album_id) where album_id = 1;",
		"explain (analyze) insert into t (a) values (1);",
		"explain (analyze) execute p(1);",
		"explain (analyze) with x as (select 1 as n) select n from x;",
	}
	for _, src := range srcs {
		once := fmtOne(t, src)
		twice := fmtOne(t, once)
		if once != twice {
			t.Errorf("not idempotent for %q:\nfirst:\n%s\nsecond:\n%s", src, once, twice)
		}
	}
}

// TestExplainPreservesComments checks that a comment header above an
// EXPLAIN -- the shape every course example uses -- still survives.
func TestExplainPreservesComments(t *testing.T) {
	got := fmtOne(t, "-- why this plan matters\nexplain (analyze) select a, b from t where c = 1;")
	if !strings.HasPrefix(got, "-- why this plan matters\n") {
		t.Errorf("leading comment lost:\n%s", got)
	}
	if !strings.Contains(got, "explain (analyze)\n select a, b\n") {
		t.Errorf("explain not river-aligned after its comment:\n%s", got)
	}
}

// TestExplainKeywordDoesNotBreakIdentifiers: adding "explain" to the keyword
// table must not change how it lexes elsewhere in a statement -- a column
// named "explain" is still just a column.
func TestExplainKeywordAsColumnName(t *testing.T) {
	got := fmtOne(t, "select explain from t;")
	if !strings.Contains(got, "select explain") {
		t.Errorf("column named explain mangled:\n%s", got)
	}
}

// TestExplainOptionNamesAreLowercased covers STYLE.md rule 1 reaching inside
// EXPLAIN's parentheses.
//
// It did not, for a reason worth keeping written down: the option names are
// not keywords. ANALYZE is one -- it is also a statement -- so the formatter
// lowercased that word and left BUFFERS, FORMAT and TEXT exactly as typed,
// emitting "explain (analyze, BUFFERS)": one word of a list in house style
// and the rest shouting. Three TAOP courses carried sixteen of those lines.
//
// The fix parses the option list rather than teaching the lexer these words,
// and the last two cases here are why. FORMAT, TIMING, WAL and MEMORY are
// ordinary names outside the parentheses, and TEXT is a type; a lexer that
// called them keywords would rewrite a column and a cast.
func TestExplainOptionNamesAreLowercased(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "the list the courses had",
			src:  "EXPLAIN (ANALYZE, BUFFERS) select a from t;",
			want: "explain (analyze, buffers)\n select a\n   from t;\n",
		},
		{
			// FORMAT takes a word rather than a boolean, and both halves
			// belong to the option.
			name: "an option whose value is a format name",
			src:  "explain (ANALYZE, BUFFERS, FORMAT TEXT) select a from t;",
			want: "explain (analyze, buffers, format text)\n select a\n   from t;\n",
		},
		{
			name: "boolean values, spelled as words",
			src:  "explain (COSTS OFF, TIMING OFF, SUMMARY ON) select a from t;",
			want: "explain (costs off, timing off, summary on)\n select a\n   from t;\n",
		},
		{
			name: "true and false are booleans too",
			src:  "explain (BUFFERS TRUE, WAL FALSE) select a from t;",
			want: "explain (buffers true, wal false)\n select a\n   from t;\n",
		},
		{
			name: "SERIALIZE takes its own three words",
			src:  "explain (SERIALIZE BINARY) select a from t;",
			want: "explain (serialize binary)\n select a\n   from t;\n",
		},
		{
			name: "the newer options are in the table as well",
			src:  "explain (GENERIC_PLAN, MEMORY, SETTINGS) select a from t;",
			want: "explain (generic_plan, memory, settings)\n select a\n   from t;\n",
		},
		{
			// A boolean may be written 1 or 0, which has no case to change.
			name: "a numeric boolean is left alone",
			src:  "explain (BUFFERS 1) select a from t;",
			want: "explain (buffers 1)\n select a\n   from t;\n",
		},
		{
			// The bare form the grammar still accepts, whose only two
			// words are these.
			name: "the legacy form without parentheses",
			src:  "explain ANALYZE VERBOSE select a from t;",
			want: "explain analyze verbose\n select a\n   from t;\n",
		},
		{
			// A later PostgreSQL will add options. Printing a word we do
			// not know unchanged is honest; lowercasing whatever sits in an
			// option slot would also rewrite the operand of a typo.
			name: "an option this version does not know is left as typed",
			src:  "explain (NOSUCHOPTION) select a from t;",
			want: "explain (NOSUCHOPTION)\n select a\n   from t;\n",
		},
		{
			// The whole argument for parsing rather than lexing: every one
			// of these words is an identifier here, and TEXT is a type.
			name: "the same words outside the parentheses are untouched",
			src:  "select FORMAT, TIMING, WAL, MEMORY from t where x::TEXT = 'a';",
			want: "select FORMAT, TIMING, WAL, MEMORY\n  from t\n where x::TEXT = 'a';\n",
		},
		{
			// The payload that cannot join the river takes the other path
			// out of layoutExplain, and has to lowercase the same way.
			name: "a WITH payload, which does not join the river",
			src:  "explain (ANALYZE, BUFFERS) with x as (select 1) select * from x;",
			want: "explain (analyze, buffers)\n" +
				"with x as (\n  select 1\n)\n" +
				"select * from x;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmtOne(t, tc.src); got != tc.want {
				t.Errorf("Format(%q) =\n%q\nwant\n%q", tc.src, got, tc.want)
			}
		})
	}
}

// TestExplainOptionLoweringIsIdempotentAndAllocationFree asserts the two
// properties the copy-on-change in lowerStatementOptions exists for: a list
// already in house style is returned as the very same slice, and running the
// formatter over its own output changes nothing.
func TestExplainOptionLoweringIsIdempotentAndAllocationFree(t *testing.T) {
	src := "explain (analyze, buffers, format text) select a from t;"
	once := fmtOne(t, src)
	if twice := fmtOne(t, once); twice != once {
		t.Errorf("not idempotent:\nfirst  %q\nsecond %q", once, twice)
	}

	toks, err := Lex([]byte(src))
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	if out := lowerStatementOptions(toks); !sameSlice(out, toks) {
		t.Error("a list already lowercase was copied; copy-on-change did not hold")
	}
}

// TestExplainKeywordIsLowercasedOnEitherPath pins rule 1 to the word
// "explain" itself on both ways out of layoutExplain.
//
// The river path renders every token through renderTokenText, which
// lowercases keywords, and so got this right from the start. The fallback
// path -- the one a WITH payload or an "explain execute" takes -- built its
// first word from prefix[0].Text and skipped that function, so the same file
// could hold "explain (analyze, buffers)" above a SELECT and "EXPLAIN
// (analyze, buffers)" above a WITH. Found by formatting a course's queries
// and diffing against the hand-corrected versions: 24 of 25 matched, and
// this was the 25th.
func TestExplainKeywordIsLowercasedOnEitherPath(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "river path, SELECT payload",
			src:  "EXPLAIN (analyze, buffers) select a from t;",
			want: "explain (analyze, buffers)\n select a\n   from t;\n",
		},
		{
			name: "fallback path, WITH payload",
			src:  "EXPLAIN (analyze, buffers) with x as (select 1) select * from x;",
			want: "explain (analyze, buffers)\n" +
				"with x as (\n  select 1\n)\n" +
				"select * from x;\n",
		},
		{
			name: "fallback path, a payload that is not a query at all",
			src:  "EXPLAIN (analyze) execute p(1);",
			want: "explain (analyze)\nexecute p(1);\n",
		},
		{
			name: "fallback path, legacy bare form",
			src:  "EXPLAIN ANALYZE with x as (select 1) select * from x;",
			want: "explain analyze\n" +
				"with x as (\n  select 1\n)\n" +
				"select * from x;\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fmtOne(t, tc.src); got != tc.want {
				t.Errorf("Format(%q) =\n%q\nwant\n%q", tc.src, got, tc.want)
			}
		})
	}
}
