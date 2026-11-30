package ui

import (
	"testing"

	"compare/internal/rules"
)

// The case from the Phase 7 check in the app: with the replacement
// applied, histogram matched Discount's closing brace to the moved Tax
// function's, so Discount's "}" showed as deleted. The indent heuristic
// keeps each function's brace with its function.
func TestIndentHeuristicKeepsBraces(t *testing.T) {
	dir := t.TempDir()
	l := write(t, dir, "left.go", `package shop

// Total returns the price of an order.
func Total(price, qty int) int {
	return price * qty // simple
}

// Discount takes 10% off big orders.
func Discount(total int) int {
	if total > 1000 {
		return total * 9 / 10
	}
	return total
}

// Tax adds sales tax to a total.
func Tax(total int) int {
	rate := 8
	return total + total*rate/100
}

func oldHelper(x int) int { return oldHelper2(x) }
`)
	r := write(t, dir, "right.go", `package shop

// Tax adds sales tax to a total.
func Tax(total int) int {
	rate := 8
	return total + total*rate/100
}

// Total returns the cost of an order.
func Total(price, quantity int) int {
	log.Println("computing total")
	return price * quantity // multiply
}

// Discount takes 10% off big orders.
func Discount(total int) int {
	if total > 1000 {
		return total * 9 / 10
	}
	return total
}

func newHelper(x int) int { return newHelper2(x) }
`)
	a := newApp(t)
	v, err := a.CompareText(l, r, "")
	if err != nil {
		t.Fatal(err)
	}
	reps := []rules.Replacement{{Left: "oldHelper", Right: "newHelper"}}
	d, err := a.Rediff(v.ID, TextEdit{Replacements: &reps})
	if err != nil {
		t.Fatal(err)
	}
	// Discount's "}" is left line 14 and right line 21: one same row.
	found := false
	for _, row := range d.Rows {
		if row[1] == 14 || row[2] == 21 {
			if row[1] != 14 || row[2] != 21 || row[0] != 0 {
				t.Fatalf("Discount's brace: row %v (kind, left, right, flags)", row)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("brace rows missing")
	}
}
