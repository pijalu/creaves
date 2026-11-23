//go:build sqlite
// +build sqlite

package actions

import (
	"testing"
	"time"

	"creaves/models"

	"github.com/gobuffalo/nulls"
	"github.com/gobuffalo/pop/v6"
	"github.com/gofrs/uuid"
	"github.com/stretchr/testify/require"
)

// ensureLandingCaresTable creates the cares table in the shared SQLite test
// database if a previous test run has not already done so. Column set mirrors
// migrations/schema.sql for cares; the landing clean-cage query only touches
// animal_id, date and clean.
func ensureLandingCaresTable(t *testing.T, tx *pop.Connection) {
	t.Helper()
	q := `CREATE TABLE IF NOT EXISTS cares (
  "id" char(36) PRIMARY KEY,
  "date" datetime NOT NULL,
  "animal_id" int NOT NULL,
  "type_id" char(36) NOT NULL,
  "weight" varchar(255) DEFAULT NULL,
  "note" text,
  "clean" tinyint(1) DEFAULT NULL,
  "in_warning" tinyint(1) DEFAULT NULL,
  "heat_source" varchar(255) DEFAULT NULL,
  "oxygen" tinyint(1) NOT NULL DEFAULT '0',
  "link_to_id" char(36) DEFAULT NULL,
  "created_at" datetime NOT NULL,
  "updated_at" datetime NOT NULL
)`
	require.NoError(t, tx.RawQuery(q).Exec())
}

// TestAnimalIDsCleanCageCurrentLocalDay pins calendar-day reset behavior and
// the valid night-shift case independently of the wall clock.
func TestAnimalIDsCleanCageCurrentLocalDay(t *testing.T) {
	tx := pusherTestDB
	ensureLandingCaresTable(t, tx)

	location, err := time.LoadLocation("Europe/Brussels")
	require.NoError(t, err)
	now := time.Date(2026, 11, 21, 0, 5, 0, 0, location)

	type fixture struct {
		animalID int
		date     time.Time
		clean    nulls.Bool
		want     bool
	}
	fixtures := []fixture{
		{animalID: 990101, date: time.Date(2026, 11, 20, 18, 0, 0, 0, location), clean: nulls.NewBool(true), want: false},
		{animalID: 990102, date: time.Date(2026, 11, 21, 0, 0, 0, 0, location), clean: nulls.NewBool(true), want: true},
		{animalID: 990103, date: time.Date(2026, 11, 21, 0, 4, 0, 0, location), clean: nulls.NewBool(true), want: true},
		{animalID: 990104, date: time.Date(2026, 11, 21, 0, 6, 0, 0, location), clean: nulls.NewBool(true), want: false},
		{animalID: 990105, date: time.Date(2026, 11, 21, 0, 4, 0, 0, location), clean: nulls.NewBool(false), want: false},
		{animalID: 990106, date: time.Date(2026, 11, 21, 0, 4, 0, 0, location), clean: nulls.Bool{}, want: false},
	}

	for _, f := range fixtures {
		f := f
		care := &models.Care{
			ID: uuid.Must(uuid.NewV4()), Date: f.date, AnimalID: f.animalID,
			TypeID: uuid.Must(uuid.NewV4()), Clean: f.clean,
		}
		require.NoError(t, tx.Create(care), "fixture care for animal %d", f.animalID)
		t.Cleanup(func() {
			tx.RawQuery("DELETE FROM cares WHERE animal_id = ?", f.animalID).Exec()
		})
	}

	got, err := animalIDsCleanCageAt(tx, now)
	require.NoError(t, err)
	for _, f := range fixtures {
		require.Equal(t, f.want, got[f.animalID], "animal %d", f.animalID)
	}
}

// TestListAnimalWithCleanCage_MapsIDsToTrue checks the entry point's contract:
// every returned animal id maps to true for template lookups.
func TestListAnimalWithCleanCage_MapsIDsToTrue(t *testing.T) {
	tx := pusherTestDB
	ensureLandingCaresTable(t, tx)

	now := time.Now()
	care := &models.Care{
		ID: uuid.Must(uuid.NewV4()), Date: now.Add(-time.Minute), AnimalID: 990201,
		TypeID: uuid.Must(uuid.NewV4()), Clean: nulls.NewBool(true),
	}
	require.NoError(t, tx.Create(care))
	t.Cleanup(func() { tx.RawQuery("DELETE FROM cares WHERE animal_id = ?", 990201).Exec() })

	got, err := animalIDsCleanCageAt(tx, now)
	require.NoError(t, err)
	require.Equal(t, true, got[990201])
}
