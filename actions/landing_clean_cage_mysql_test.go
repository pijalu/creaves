package actions

import (
	"testing"
	"time"

	"creaves/models"

	"github.com/gobuffalo/nulls"
	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnimalIDsCleanCageCurrentLocalDayMySQL(t *testing.T) {
	requireMySQLTestDB(t)
	tx := models.DB
	f := createAnimalSearchFixtures(t, tx)

	var caretypeID uuid.UUID
	require.NoError(t, tx.RawQuery("SELECT id FROM caretypes ORDER BY created_at, id LIMIT 1").First(&caretypeID))
	location, err := time.LoadLocation("Europe/Brussels")
	require.NoError(t, err)

	clean := nulls.NewBool(true)
	notClean := nulls.NewBool(false)
	nullClean := nulls.Bool{}
	tests := []struct {
		name         string
		now          time.Time
		careDate     time.Time
		clean        nulls.Bool
		careAnimalID int
		want         bool
	}{
		{
			name:     "yesterday evening does not survive midnight",
			now:      time.Date(2026, 11, 21, 0, 5, 0, 0, location),
			careDate: time.Date(2026, 11, 20, 18, 0, 0, 0, location),
			clean:    clean, want: false,
		},
		{
			name:     "night shift cleaning at 00:28 counts",
			now:      time.Date(2026, 11, 21, 0, 29, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 0, 28, 0, 0, location),
			clean:    clean, want: true,
		},
		{
			name:     "midnight action is included",
			now:      time.Date(2026, 11, 21, 0, 5, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 0, 0, 0, 0, location),
			clean:    clean, want: true,
		},
		{
			name:     "previous day within rolling 24 hours is excluded",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 20, 12, 1, 0, 0, location),
			clean:    clean, want: false,
		},
		{
			name:     "non-clean care does not count",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 8, 0, 0, 0, location),
			clean:    notClean, want: false,
		},
		{
			name:     "NULL clean flag does not count",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 8, 0, 0, 0, location),
			clean:    nullClean, want: false,
		},
		{
			name:     "future-dated cleaning does not count",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 13, 0, 0, 0, location),
			clean:    clean, want: false,
		},
		{
			name:     "another animal cleaning does not count",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 8, 0, 0, 0, location),
			clean:    clean, careAnimalID: -1, want: false,
		},
		{
			name:     "short DST day still uses calendar midnight",
			now:      time.Date(2026, 3, 29, 23, 30, 0, 0, location),
			careDate: time.Date(2026, 3, 28, 23, 30, 0, 0, location),
			clean:    clean, want: false,
		},
		{
			name:     "action exactly at now is included",
			now:      time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 12, 0, 0, 0, location),
			clean:    clean, want: true,
		},
		{
			name:     "UTC form wall clock is compared without timezone conversion",
			now:      time.Date(2026, 11, 21, 9, 10, 0, 0, location),
			careDate: time.Date(2026, 11, 21, 9, 8, 0, 0, time.UTC),
			clean:    clean, want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			careAnimalID := tc.careAnimalID
			if careAnimalID == 0 {
				careAnimalID = f.animalC
			} else if careAnimalID == -1 {
				careAnimalID = f.animalA
			}
			// Insert the intended DATETIME wall clock directly. Passing a non-UTC
			// time.Time through the MySQL driver would shift the fixture itself.
			careID := uuid.Must(uuid.NewV4())
			require.NoError(t, tx.RawQuery(
				"INSERT INTO cares (id, date, type_id, animal_id, clean, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NOW(), NOW())",
				careID, tc.careDate.Format("2006-01-02 15:04:05"), caretypeID, careAnimalID, tc.clean,
			).Exec())
			t.Cleanup(func() {
				tx.RawQuery("DELETE FROM cares WHERE id = ?", careID).Exec()
			})

			got, err := animalIDsCleanCageAt(tx, tc.now)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got[f.animalC])
		})
	}
}
