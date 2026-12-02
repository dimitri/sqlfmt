package format

import "testing"

// TestMaintenanceOptionNamesAreLowercased is STYLE.md rule 1 reaching inside
// the parentheses of VACUUM, ANALYZE and REINDEX, the same way it now does
// for EXPLAIN.
//
// These three had the gap in its worst form, because the lexer's keyword
// table happens to hold some of their option words and not others. A
// "VACUUM (FULL, FREEZE, VERBOSE, ANALYZE) t" came out as "vacuum (full,
// FREEZE, VERBOSE, analyze) t": FULL is a keyword because of FULL OUTER
// JOIN and ANALYZE because it is also a statement, so those two lowercased,
// while FREEZE and VERBOSE are nothing to the lexer and stayed as typed.
// Which two words shouted was decided by an unrelated table.
func TestMaintenanceOptionNamesAreLowercased(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "vacuum, the two words the lexer happened to know",
			src:  "VACUUM (VERBOSE, ANALYZE) geoname;",
			want: "vacuum (verbose, analyze) geoname;\n",
		},
		{
			// full and analyze lowercased before this change; freeze and
			// verbose did not.
			name: "vacuum, all four of the old option words",
			src:  "VACUUM (FULL, FREEZE, VERBOSE, ANALYZE) t;",
			want: "vacuum (full, freeze, verbose, analyze) t;\n",
		},
		{
			// INDEX_CLEANUP takes AUTO as well as a boolean, and PARALLEL
			// takes a number, which has no case to change.
			name: "vacuum, values that are not booleans",
			src:  "VACUUM (INDEX_CLEANUP AUTO, PARALLEL 4, SKIP_LOCKED ON) t;",
			want: "vacuum (index_cleanup auto, parallel 4, skip_locked on) t;\n",
		},
		{
			// A size carries its own unit and is the author's text.
			name: "vacuum, a size value is left alone",
			src:  "VACUUM (BUFFER_USAGE_LIMIT '256 kB') t;",
			want: "vacuum (buffer_usage_limit '256 kB') t;\n",
		},
		{
			name: "vacuum, the newer options",
			src:  "VACUUM (DISABLE_PAGE_SKIPPING, PROCESS_TOAST OFF, TRUNCATE FALSE) t;",
			want: "vacuum (disable_page_skipping, process_toast off, truncate false) t;\n",
		},
		{
			// The spelling that predates the option list.
			name: "vacuum, the legacy bare form",
			src:  "VACUUM FULL FREEZE VERBOSE ANALYZE geoname;",
			want: "vacuum full freeze verbose analyze geoname;\n",
		},
		{
			// The legacy loop stops at the first word that is not an
			// option, which is the table the author named.
			name: "vacuum, a table name is not an option word",
			src:  "VACUUM MyTable;",
			want: "vacuum MyTable;\n",
		},
		{
			name: "analyze, its own three options",
			src:  "ANALYZE (VERBOSE, SKIP_LOCKED) geoname;",
			want: "analyze (verbose, skip_locked) geoname;\n",
		},
		{
			name: "analyze, the legacy bare form",
			src:  "ANALYZE VERBOSE geoname;",
			want: "analyze verbose geoname;\n",
		},
		{
			name: "analyze, a table name is not an option word",
			src:  "ANALYZE MyTable;",
			want: "analyze MyTable;\n",
		},
		{
			name: "reindex",
			src:  "REINDEX (VERBOSE) TABLE geoname;",
			want: "reindex (verbose) table geoname;\n",
		},
		{
			// TABLESPACE's value is the author's own name for a
			// tablespace, and lowercasing it would name a different one --
			// or nothing at all.
			name: "reindex, a tablespace name keeps its case",
			src:  "REINDEX (CONCURRENTLY, TABLESPACE MyFastSpace, VERBOSE) INDEX geoname_pkey;",
			want: "reindex (concurrently, tablespace MyFastSpace, verbose) index geoname_pkey;\n",
		},
		{
			// REINDEX has no legacy option form: these words follow the
			// command rather than standing in for a list, and the lexer
			// already has them.
			name: "reindex, words that follow the command rather than an option list",
			src:  "REINDEX SCHEMA CONCURRENTLY public;",
			want: "reindex schema concurrently public;\n",
		},
		{
			name: "an option this version does not know is left as typed",
			src:  "VACUUM (NOSUCHOPT) t;",
			want: "vacuum (NOSUCHOPT) t;\n",
		},
		{
			// Rule 4: no space between a name and its opening paren. The
			// column list VACUUM and ANALYZE take after a table reads the
			// same way a function's argument list does, and the parser
			// accepts it with or without the space.
			name: "a column list closes up against its table, per rule 4",
			src:  "VACUUM ANALYZE geoname (population, elevation);",
			want: "vacuum analyze geoname(population, elevation);\n",
		},
		{
			name: "the same with an option list in front of it",
			src:  "ANALYZE (VERBOSE) geoname (population);",
			want: "analyze (verbose) geoname(population);\n",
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

// TestOptionWordsOutsideAnOptionListAreUntouched is the whole argument for
// parsing the list rather than adding its words to the lexer, stated as a
// test: every one of these is an identifier where it stands, and TEXT is a
// type.
//
// Some of these words did lowercase before this change and still do:
// FULL from FULL OUTER JOIN, PARALLEL and TABLESPACE and CONCURRENTLY from
// the DDL that takes them, ANALYZE because it is also a statement. Those are
// in the lexer's keyword table on their own merits and nothing here widened
// that. The point is that TRUNCATE, VERBOSE,
// FREEZE, BUFFERS, TIMING and the rest did not become keywords, so a column
// or a cast still reads back as written.
func TestOptionWordsOutsideAnOptionListAreUntouched(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "columns named after EXPLAIN's options",
			src:  "select FORMAT, TIMING, WAL, MEMORY from t where x::TEXT = 'a';",
			want: "select FORMAT, TIMING, WAL, MEMORY\n  from t\n where x::TEXT = 'a';\n",
		},
		{
			name: "columns named after VACUUM's options",
			src:  "select TRUNCATE, FREEZE, VERBOSE, SKIP_LOCKED from t;",
			want: "select TRUNCATE, FREEZE, VERBOSE, SKIP_LOCKED\n  from t;\n",
		},
		{
			// The long option names, which no other construct has any
			// reason to claim.
			name: "columns named after the long option names",
			src:  "select INDEX_CLEANUP, BUFFER_USAGE_LIMIT, PROCESS_TOAST from t;",
			want: "select INDEX_CLEANUP, BUFFER_USAGE_LIMIT, PROCESS_TOAST\n  from t;\n",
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
