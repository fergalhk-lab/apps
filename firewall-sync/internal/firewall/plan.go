package firewall

import "net/netip"

type ruleKey struct {
	port   int
	source netip.Prefix
}

// BuildPlan compares the current rules with the wanted set (every range on
// every port). In ModeUpsert nothing is ever removed.
func BuildPlan(current []Rule, ranges []netip.Prefix, ports []int, mode Mode) Plan {
	var wanted []Rule
	wantedSet := map[ruleKey]bool{}
	for _, port := range ports {
		for _, r := range ranges {
			rule := NewSimple(port, r)
			key := ruleKey{rule.Port, rule.Source}
			if wantedSet[key] {
				continue
			}
			wantedSet[key] = true
			wanted = append(wanted, rule)
		}
	}

	have := map[ruleKey]bool{}
	for _, c := range current {
		if !c.Foreign {
			have[ruleKey{c.Port, c.Source.Masked()}] = true
		}
	}

	var plan Plan
	for _, w := range wanted {
		if !have[ruleKey{w.Port, w.Source}] {
			plan.Add = append(plan.Add, w)
		}
	}
	if mode == ModeSync {
		for _, c := range current {
			if c.Foreign || !wantedSet[ruleKey{c.Port, c.Source.Masked()}] {
				plan.Remove = append(plan.Remove, c)
			}
		}
	}
	return plan
}
