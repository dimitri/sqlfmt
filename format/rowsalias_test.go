package format

import "testing"

// "rows" is an ordinary column alias as well as the first word of the
// ROWS FROM table item, and the guard that keeps ROWS FROM's own FROM
// from starting a clause used to fire on the alias too. The FROM then had
// no bound, so the table ran on at the end of the select list -- and only
// when that list was wide enough to wrap, which is what made it hard to
// see: narrow arms of a UNION kept their FROM line and wide ones lost it.
func TestRowsAliasDoesNotSwallowFrom(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"wrapping select list aliased rows",
			"select 'artists' as entity, count(distinct artist_id) as rows from chinook.artist;\n",
			"select 'artists' as entity, count(distinct artist_id) as rows\n  from chinook.artist;\n"},
		{"aliased rows with a subquery relation",
			"select count(*) as rows from (select 1) s;\n",
			"select count(*) as rows from (select 1) s;\n"},
		{"union arms keep the same shape",
			"select 'artists' as entity, count(distinct artist_id) as rows from chinook.artist union all select 'albums', count(distinct album_id) from chinook.album;\n",
			"select 'artists' as entity, count(distinct artist_id) as rows\n  from chinook.artist\nunion all\nselect 'albums', count(distinct album_id)\n  from chinook.album;\n"},
		{"rows from is still a table item",
			"select * from rows from (generate_series(1,3), generate_series(4,6)) as t(a,b);\n",
			"select *\n  from rows from (generate_series(1, 3), generate_series(4, 6)) as t(a, b);\n"},
	}
	for _, c := range cases {
		got := formatOK(t, c.src)
		if got != c.want {
			t.Errorf("%s:\ngot:\n%s\nwant:\n%s", c.name, got, c.want)
		}
		if again := formatOK(t, got); again != got {
			t.Errorf("%s: not idempotent:\n%s", c.name, again)
		}
	}
}
