package explain

import (
	"strings"
	"testing"
)

// TestParseActualBlock covers every shape of the ANALYZE parenthetical,
// with costs on and off. Under COSTS OFF the block used to be taken for the
// relation's alias, "(actual"; and with or without costs, TIMING OFF and
// PostgreSQL 18's decimal rows= lost the actual values altogether.
func TestParseActualBlock(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	i := func(v int64) *int64 { return &v }
	const cost = " (cost=0.00..15.00 rows=1000 width=8)"

	shapes := []struct {
		name, block string
		rows, time  *float64
		loops       *int64
	}{
		{"timing off, integer rows", "(actual rows=667 loops=1)", f(667), nil, i(1)},
		{"timing off, decimal rows", "(actual rows=0.33 loops=3)", f(0.33), nil, i(3)},
		{"timing, integer rows", "(actual time=0.010..0.100 rows=667 loops=1)", f(667), f(0.1), i(1)},
		{"timing, decimal rows", "(actual time=0.010..0.100 rows=667.00 loops=2)", f(667), f(0.1), i(2)},
		{"never executed", "(never executed)", f(0), nil, i(0)},
	}
	for _, s := range shapes {
		for _, costs := range []string{"", cost} {
			for _, alias := range []string{"", "b_1"} {
				name := strings.TrimSpace("a " + alias)
				line := " Seq Scan on " + name + costs + " " + s.block + "\n"
				n := mustParse(t, line).Root
				if n.Relation != "a" || n.Alias != alias {
					t.Errorf("%s: %q: relation %q alias %q", s.name, line, n.Relation, n.Alias)
				}
				if !eqFloat(n.RowsActual, s.rows) || !eqFloat(n.TimeActual, s.time) || !eqInt(n.Loops, s.loops) {
					t.Errorf("%s: %q: wrong actuals: %+v", s.name, line, n)
				}
			}
		}
	}
}

// A costs-off ANALYZE plan with subplans, from PostgreSQL 19.
func TestCostsOffAnalyzePlan(t *testing.T) {
	plan := mustParse(t, ` Seq Scan on a (actual rows=667.00 loops=1)
   Filter: ((NOT (ANY (x = (hashed SubPlan any_1).col1))) OR (id = (InitPlan expr_2).col1))
   InitPlan expr_2
     ->  Aggregate (actual rows=1.00 loops=1)
           ->  Seq Scan on b b_3 (actual rows=334.00 loops=1)
   SubPlan any_1
     ->  Seq Scan on b b_1 (never executed)
`)
	got := AdviceString(plan)
	for _, want := range []string{"SEQ_SCAN(a b_3 b_1)", "JOIN_ORDER(a b_3 b_1)"} {
		if !strings.Contains(got, want) {
			t.Errorf("advice missing %q:\n%s", want, got)
		}
	}

	out, err := ToJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "(actual") || strings.Contains(s, "(never") {
		t.Errorf("stats block leaked into JSON:\n%s", s)
	}
	for _, want := range []string{`"Actual Rows": 667`, `"Actual Loops": 0`} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON missing %q:\n%s", want, s)
		}
	}
}
