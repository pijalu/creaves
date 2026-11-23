package actions

import (
	"database/sql"
	"os"
	"testing"

	"creaves/models"

	"github.com/gobuffalo/pop/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type feedingMigrationCase struct {
	name              string
	start             sql.NullString
	end               sql.NullString
	wantStart         sql.NullString
	wantEnd           sql.NullString
	wantFeedingListed bool
}

func validFeedingTime(value string) sql.NullString {
	return sql.NullString{String: value, Valid: true}
}

// TestFeedingMigrationsPreserveAnimalSchedules executes the real migration
// chain and proves that repairing invalid dates never discards time-of-day or
// invents a schedule for a genuinely NULL boundary.
func TestFeedingMigrationsPreserveAnimalSchedules(t *testing.T) {
	requireMySQLTestDB(t)
	f := createAnimalSearchFixtures(t, models.DB)

	migrationPaths := []string{
		"../migrations/20261007140000_animal_feeding_zero_dates_null_205_item15.up.sql",
		"../migrations/20261107090000_animal_feeding_year1_rebase_205.up.sql",
		"../migrations/20261121175500_restore_null_animal_feeding_windows.up.sql",
	}
	migrations := make([]string, len(migrationPaths))
	for i, path := range migrationPaths {
		migration, err := os.ReadFile(path)
		require.NoError(t, err)
		migrations[i] = string(migration)
	}

	tests := []feedingMigrationCase{
		{
			name:  "both year-one boundaries keep their custom times",
			start: validFeedingTime("0001-01-01 09:10:00"), end: validFeedingTime("0001-01-01 18:45:00"),
			wantStart: validFeedingTime("2000-01-01 09:10:00"), wantEnd: validFeedingTime("2000-01-01 18:45:00"),
			wantFeedingListed: true,
		},
		{
			name:  "invalid start preserves valid companion end",
			start: validFeedingTime("0001-01-01 06:25:00"), end: validFeedingTime("2024-02-03 19:35:00"),
			wantStart: validFeedingTime("2000-01-01 06:25:00"), wantEnd: validFeedingTime("2024-02-03 19:35:00"),
			wantFeedingListed: true,
		},
		{
			name:  "invalid end preserves valid companion start",
			start: validFeedingTime("2024-02-03 05:45:00"), end: validFeedingTime("0001-01-01 20:15:00"),
			wantStart: validFeedingTime("2024-02-03 05:45:00"), wantEnd: validFeedingTime("2000-01-01 20:15:00"),
			wantFeedingListed: true,
		},
		{
			name:  "midnight remains a real writable boundary",
			start: validFeedingTime("0001-01-01 00:00:00"), end: validFeedingTime("0001-01-01 23:59:00"),
			wantStart: validFeedingTime("2000-01-01 00:00:00"), wantEnd: validFeedingTime("2000-01-01 23:59:00"),
			wantFeedingListed: true,
		},
		{
			name:  "valid sentinel remains byte-identical",
			start: validFeedingTime("2000-01-01 08:20:00"), end: validFeedingTime("2000-01-01 17:40:00"),
			wantStart: validFeedingTime("2000-01-01 08:20:00"), wantEnd: validFeedingTime("2000-01-01 17:40:00"),
			wantFeedingListed: true,
		},
		{
			name:  "NULL start remains NULL",
			start: sql.NullString{}, end: validFeedingTime("2000-01-01 18:00:00"),
			wantStart: sql.NullString{}, wantEnd: validFeedingTime("2000-01-01 18:00:00"),
			wantFeedingListed: false,
		},
		{
			name:  "NULL end remains NULL",
			start: validFeedingTime("2000-01-01 08:00:00"), end: sql.NullString{},
			wantStart: validFeedingTime("2000-01-01 08:00:00"), wantEnd: sql.NullString{},
			wantFeedingListed: false,
		},
	}

	require.NoError(t, models.DB.Rollback(func(tx *pop.Connection) {
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				checkFeedingMigrationCase(t, tx, f.animalC, migrations, tc)
			})
		}
	}))
}

func checkFeedingMigrationCase(t *testing.T, tx *pop.Connection, animalID int, migrations []string, tc feedingMigrationCase) {
	t.Helper()
	const diet = "animal-specific diet; do not replace"
	if !assert.NoError(t, tx.RawQuery(
		"UPDATE animals SET feeding_start = ?, feeding_end = ?, feeding_period = 365, feeding = ?, force_feed = 1 WHERE id = ?",
		tc.start, tc.end, diet, animalID,
	).Exec()) {
		return
	}
	for _, migration := range migrations {
		if !assert.NoError(t, tx.RawQuery(migration).Exec()) {
			return
		}
	}

	var got struct {
		FeedingStart  sql.NullString `db:"feeding_start"`
		FeedingEnd    sql.NullString `db:"feeding_end"`
		FeedingPeriod int            `db:"feeding_period"`
		Feeding       string         `db:"feeding"`
		ForceFeed     bool           `db:"force_feed"`
	}
	if !assert.NoError(t, tx.RawQuery(
		"SELECT DATE_FORMAT(feeding_start, '%Y-%m-%d %H:%i:%s') AS feeding_start, DATE_FORMAT(feeding_end, '%Y-%m-%d %H:%i:%s') AS feeding_end, feeding_period, feeding, force_feed FROM animals WHERE id = ?",
		animalID,
	).First(&got)) {
		return
	}
	assert.Equal(t, tc.wantStart, got.FeedingStart)
	assert.Equal(t, tc.wantEnd, got.FeedingEnd)
	assert.Equal(t, 365, got.FeedingPeriod)
	assert.Equal(t, diet, got.Feeding)
	assert.True(t, got.ForceFeed)

	// A normal animal UPDATE must no longer encounter MySQL Error 1292 on a
	// rebased midnight value.
	assert.NoError(t, tx.RawQuery("UPDATE animals SET feeding = feeding WHERE id = ?", animalID).Exec())
	rows := []AnimalFeeding{}
	if !assert.NoError(t, tx.RawQuery(FEEDING_SQL).All(&rows)) {
		return
	}
	assert.Equal(t, tc.wantFeedingListed, feedingRowsContain(rows, animalID))
}

func feedingRowsContain(rows []AnimalFeeding, animalID int) bool {
	for _, row := range rows {
		if row.ID == animalID {
			return true
		}
	}
	return false
}
