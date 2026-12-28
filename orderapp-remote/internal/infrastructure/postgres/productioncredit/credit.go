// Package productioncredit replays completed production in inventory units.
// Its results do not change orders, reserve stock or authorise shipment.
package productioncredit

import (
	"math/big"
	"math/bits"
	"sort"
	"strings"
	"time"
)

type Result struct {
	HasDemand, HasProduction, HasLegacy      bool
	HasGap, Running, Complete                bool
	NeedUnits, ProducedUnits, AllocatedUnits int64
	// PriorGap checks the former fixed-ratio rule against the same eligible
	// demand. Redistributed additionally requires a shared completion to have
	// filled the shortage and the whole order to be complete.
	PriorGap, Redistributed bool
}

type item struct{ product, spec, variant int64 }

type need struct {
	item
	id             int64
	number         string
	qty, allocated int64
	reservedAt     *time.Time
	force, running bool
	produced       int64
	priorFraction  big.Rat
	redistributed  bool
}

type completion struct {
	item
	numbers    string
	units, run int64
	finishedAt *time.Time
}

type share struct {
	*need
	outstanding int64
	remainder   uint64
	gained      bool
}

// A reference is an exact order number, even when an import repeated it.
// Each completion has its own set of participants, not the union of all
// orders that have ever shared an item.
func (c completion) distribute(orders map[string]*need) {
	var total, remaining int64
	var maxCoverage big.Rat
	var participants []share
	seen := make(map[string]bool)
	for _, no := range strings.Split(c.numbers, ",") {
		no = strings.TrimSpace(no)
		d := orders[no]
		if d == nil || seen[no] {
			continue
		}
		seen[no] = true
		total += d.qty
		gap := d.qty - d.produced
		if d.priorFraction.Cmp(&maxCoverage) > 0 {
			maxCoverage.Set(&d.priorFraction)
		}
		// A later shipment can also create allocation rows. Only a full
		// reservation already in place at this completion can free its share.
		reserved := d.reservedAt == nil || c.finishedAt == nil || !d.reservedAt.After(*c.finishedAt)
		if !d.force && d.allocated >= d.qty && reserved {
			gap = 0
			if maxCoverage.Cmp(big.NewRat(1, 1)) < 0 {
				maxCoverage.SetInt64(1)
			}
		}
		remaining += gap
		participants = append(participants, share{need: d, outstanding: gap})
	}
	if total == 0 {
		return
	}
	// The previous algorithm credited every participant the same fraction
	// of its original demand. Compare those fractions exactly, including
	// repeating fractions such as thirds, before applying this log.
	ratio := big.NewRat(c.units, total)
	units := min(c.units, remaining)
	left := units
	for i, d := range participants {
		peerAhead := d.priorFraction.Cmp(&maxCoverage) < 0
		d.priorFraction.Add(&d.priorFraction, ratio)
		if d.outstanding == 0 {
			continue
		}
		// Largest remainder in whole pieces. The full-width product avoids
		// overflow for large quantities. Never carry surplus to a later log.
		hi, lo := bits.Mul64(uint64(units), uint64(d.outstanding))
		q, rem := bits.Div64(hi, lo, uint64(remaining))
		participants[i].remainder = rem
		d.produced += int64(q)
		left -= int64(q)
		// A rounding tie alone is not evidence of a previously misassigned
		// completion. Require an increased share due to earlier coverage.
		if peerAhead && remaining < total && big.NewRat(d.outstanding, remaining).Cmp(big.NewRat(d.qty, total)) > 0 {
			participants[i].gained = true
			if q > 0 {
				d.redistributed = true
			}
		}
	}
	if left == 0 {
		return
	}
	sort.Slice(participants, func(i, j int) bool {
		a, b := participants[i], participants[j]
		if a.remainder == b.remainder {
			return a.id < b.id
		}
		return a.remainder > b.remainder
	})
	for _, d := range participants[:left] {
		d.produced++
		d.redistributed = d.redistributed || d.gained
	}
}

// Corrections are negative completion rows on the original running item.
// Reverse only that run's preceding output, never another run or version.
func applyCorrections(logs []completion) {
	type key struct {
		item
		run     int64
		numbers string
	}
	debts := make(map[key]int64)
	for i := len(logs) - 1; i >= 0; i-- {
		c := &logs[i]
		k := key{c.item, c.run, ""}
		if c.run == 0 {
			k.numbers = c.numbers
		}
		if c.units < 0 {
			debts[k] -= c.units
			c.units = 0
		} else if debts[k] > 0 {
			undo := min(c.units, debts[k])
			c.units -= undo
			debts[k] -= undo
		}
	}
}

func evaluate(ids []int64, needs []*need, logs []completion) map[int64]Result {
	targets := make(map[int64]bool, len(ids))
	for _, id := range ids {
		targets[id] = true
	}
	byItem := make(map[item]map[string]*need)
	for _, d := range needs {
		if d.spec <= 0 || d.product <= 0 || d.qty <= 0 {
			continue
		}
		if byItem[d.item] == nil {
			byItem[d.item] = make(map[string]*need)
		}
		byItem[d.item][d.number] = d
	}
	applyCorrections(logs)
	for _, c := range logs {
		if c.units > 0 {
			c.distribute(byItem[c.item])
		}
	}
	out := make(map[int64]Result, len(ids))
	for _, d := range needs {
		if !targets[d.id] || d.qty <= 0 {
			continue
		}
		r := out[d.id]
		r.Running = r.Running || d.running
		if d.spec <= 0 || d.product <= 0 {
			r.HasLegacy = true
		} else {
			r.HasDemand = true
			r.NeedUnits += d.qty
			r.HasProduction = r.HasProduction || d.produced > 0
			r.ProducedUnits += d.produced
			r.AllocatedUnits += d.allocated
			// A reservation may already be from this production run. Do not
			// add those quantities or substitute stock for forced production.
			if d.force || d.allocated < d.qty {
				r.HasGap = r.HasGap || d.produced < d.qty
				if d.priorFraction.Cmp(big.NewRat(1, 1)) < 0 {
					r.PriorGap = true
					r.Redistributed = r.Redistributed || d.redistributed && d.produced >= d.qty
				}
			}
		}
		out[d.id] = r
	}
	for id, r := range out {
		r.Complete = r.HasDemand && !r.HasGap && !r.HasLegacy && !r.Running
		r.Redistributed = r.Complete && r.HasProduction && r.Redistributed
		out[id] = r
	}
	return out
}
