package actions

import (
	"os"
	"testing"

	"creaves/models"

	"github.com/stretchr/testify/require"
)

// TestFeedingNullWindowMigrationRestoresListEligibility verifies the exact
// production migration against the unchanged feeding query. Legacy animals
// receive the same default 07:00-22:00 window shown on the animal sheet.
func TestFeedingNullWindowMigrationRestoresListEligibility(t *testing.T) {
	requireMySQLTestDB(t)
	tx := models.DB
	f := createAnimalSearchFixtures(t, tx)

	require.NoError(t, tx.RawQuery(
		"UPDATE animals SET feeding_start = NULL, feeding_end = NULL, feeding_period = 240, feeding = ? WHERE id = ?",
		"default-window feeding", f.animalC,
	).Exec())

	migration, err := os.ReadFile("../migrations/20261121175500_restore_null_animal_feeding_windows.up.sql")
	require.NoError(t, err)
	require.NoError(t, tx.RawQuery(string(migration)).Exec())

	rows := []AnimalFeeding{}
	require.NoError(t, tx.RawQuery(FEEDING_SQL).All(&rows))

	var got *AnimalFeeding
	for i := range rows {
		if rows[i].ID == f.animalC {
			got = &rows[i]
			break
		}
	}
	require.NotNil(t, got, "animal with a feeding period and NULL window must be selected")
	require.Equal(t, models.DEF_FEEDING_START, got.FeedingStart.Format("15:04"))
	require.Equal(t, models.DEF_FEEDING_END, got.FeedingEnd.Format("15:04"))
}
