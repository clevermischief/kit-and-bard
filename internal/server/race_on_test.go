//go:build race

package server

// The race detector slows everything about tenfold, so speed budgets are widened under it.
// The real budget is checked by the normal build in go-core.
const speedBudgetFactor = 10
