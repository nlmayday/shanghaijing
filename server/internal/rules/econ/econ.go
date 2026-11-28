// Package econ holds reward vectors, budget ledgers, taxes, system minimum
// valuation, vendor prices and risk expectation (02_requirements/00;
// 02_requirements/11).
//
// Owner: B line (docs/tasks/README.md §2). P0-S04 fixes the signatures;
// P0-B13–B15 implement them. Valuer satisfies pk.QualifyingSoulValuer
// structurally; econ does not import pk (the assertion is in a test).
//
// Money is integer spirit stone. Realm multipliers r = sqrt(radicand) are
// applied exactly through num.RealmRadicand and num.MulSqrtRatio; caps in r
// units are compared exactly by squaring.
package econ
