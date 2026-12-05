package league

import "testing"

// OnSeasonLoaded runs f in every SeasonTx attempt between loading the season
// and starting its transaction, until the test ends.
func OnSeasonLoaded(t testing.TB, f func()) {
	testHookSeasonLoaded = f
	t.Cleanup(func() { testHookSeasonLoaded = nil })
}
