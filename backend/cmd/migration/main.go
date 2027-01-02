package migration

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/Hhz0823/1s-ui/config"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func MigrateDb() {
	if err := MigrateFile(config.GetDBPath()); err != nil {
		log.Fatal(err)
	}
}

// MigrateFile also accepts a staged upload so a failed migration leaves the
// live database available.
func MigrateFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	db, err := gorm.Open(sqlite.Open(path))
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	return db.Transaction(func(tx *gorm.DB) error {
		currentVersion := config.GetVersion()
		var dbVersion string
		if err := tx.Raw("SELECT value FROM settings WHERE key = ?", "version").Scan(&dbVersion).Error; err != nil {
			return err
		}
		if currentVersion == dbVersion {
			return nil
		}
		if dbVersion == "" {
			if err := to1_1(tx); err != nil {
				return fmt.Errorf("migration to 1.1: %w", err)
			}
			if err := to1_2(tx); err != nil {
				return fmt.Errorf("migration to 1.2: %w", err)
			}
			dbVersion = "1.2"
		}
		if strings.HasPrefix(dbVersion, "1.2") {
			if err := to1_3(tx); err != nil {
				return fmt.Errorf("migration to 1.3: %w", err)
			}
		}
		if compareMigrationVersions(dbVersion, "1.5.2") < 0 {
			if err := to1_5_2(tx); err != nil {
				return fmt.Errorf("migration to 1.5.2: %w", err)
			}
		}
		return tx.Exec("UPDATE settings SET value = ? WHERE key = ?", currentVersion, "version").Error
	})
}

func compareMigrationVersions(a, b string) int {
	parse := func(v string) [3]int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if idx := strings.IndexAny(v, "-+Q"); idx >= 0 {
			v = v[:idx]
		}
		parts := strings.Split(v, ".")
		var out [3]int
		for i := 0; i < len(parts) && i < 3; i++ {
			out[i], _ = strconv.Atoi(parts[i])
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}
