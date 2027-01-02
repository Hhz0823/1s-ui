package database

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Hhz0823/1s-ui/cmd/migration"
	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/logger"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var importMu sync.Mutex

// CreateBackupFile snapshots the live SQLite database into a temporary file so
// callers can stream it to disk or HTTP responses without loading the entire DB
// into memory.
func CreateBackupFile(exclude string) (string, func(), error) {
	active := GetDB()
	if active == nil {
		return "", nil, errors.New("database is not initialized")
	}
	temp, err := os.CreateTemp("", config.GetName()+"-backup-*.db")
	if err != nil {
		return "", nil, err
	}
	path := temp.Name()
	cleanup := func() { _ = os.Remove(path) }
	if err := temp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	// A SQLite snapshot preserves all tables and sees one consistent version
	// even while the panel is writing traffic statistics into WAL.
	if err := active.Exec("VACUUM INTO ?", path).Error; err != nil {
		cleanup()
		return "", nil, err
	}
	if err := trimDatabaseBackup(path, exclude); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

func GetDb(exclude string) ([]byte, error) {
	path, cleanup, err := CreateBackupFile(exclude)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return os.ReadFile(path)
}

func trimDatabaseBackup(path, exclude string) error {
	tables := make(map[string]bool)
	for _, table := range strings.Split(exclude, ",") {
		tables[strings.TrimSpace(table)] = true
	}
	if !tables["stats"] && !tables["changes"] {
		return nil
	}
	backup, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return err
	}
	sqlDB, err := backup.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	if tables["stats"] {
		if err := backup.Exec("DELETE FROM stats").Error; err != nil {
			return err
		}
	}
	if tables["changes"] {
		if err := backup.Exec("DELETE FROM changes").Error; err != nil {
			return err
		}
	}
	// Remove the deleted rows from the backup file as well as from its tables.
	return backup.Exec("VACUUM").Error
}

func ImportDB(file multipart.File) error {
	importMu.Lock()
	defer importMu.Unlock()
	valid, err := IsSQLiteDB(file)
	if err != nil {
		return fmt.Errorf("check database format: %w", err)
	}
	if !valid {
		return errors.New("invalid SQLite database")
	}
	if _, err = file.Seek(0, 0); err != nil {
		return err
	}

	path := config.GetDBPath()
	staged, err := os.CreateTemp(filepath.Dir(path), ".import-*.db")
	if err != nil {
		return err
	}
	stagedPath := staged.Name()
	defer os.Remove(stagedPath)
	defer removeDBSidecars(stagedPath)
	_, copyErr := io.Copy(staged, file)
	if err := errors.Join(copyErr, staged.Close()); err != nil {
		return fmt.Errorf("stage imported database: %w", err)
	}
	if err := validateImport(stagedPath); err != nil {
		return err
	}
	if err := migration.MigrateFile(stagedPath); err != nil {
		return err
	}

	active := GetDB()
	if active == nil {
		return errors.New("database is not initialized")
	}
	sqlDB, err := active.DB()
	if err != nil {
		return err
	}
	var busy, pages, checkpointed int
	if err := sqlDB.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &pages, &checkpointed); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("the active database is busy; retry the import")
	}
	fallback := path + ".backup-" + time.Now().Format("20060102-150405.000000000")
	if err := sqlDB.Close(); err != nil {
		return errors.Join(err, OpenDB(path))
	}
	if err := removeDBSidecars(path); err != nil {
		return errors.Join(err, OpenDB(path))
	}
	if err := os.Rename(path, fallback); err != nil {
		return errors.Join(err, OpenDB(path))
	}
	if err := os.Rename(stagedPath, path); err != nil {
		if restoreErr := os.Rename(fallback, path); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore %s: %w", fallback, restoreErr))
		}
		return errors.Join(err, OpenDB(path))
	}
	nextDB, err := initDatabase(path)
	if err != nil {
		sidecarErr := removeDBSidecars(path)
		if restoreErr := os.Rename(fallback, path); restoreErr != nil {
			return errors.Join(err, sidecarErr, fmt.Errorf("restore %s: %w", fallback, restoreErr))
		}
		return errors.Join(err, sidecarErr, OpenDB(path))
	}
	currentDB.Store(nextDB)

	logger.Info("database imported; previous database saved at ", fallback)
	return SendSighup()
}

func validateImport(path string) error {
	candidate, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		return fmt.Errorf("open imported database: %w", err)
	}
	sqlDB, err := candidate.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	for _, table := range []string{"settings", "clients", "inbounds"} {
		if !candidate.Migrator().HasTable(table) {
			return fmt.Errorf("panel database table %q is missing", table)
		}
	}
	var result string
	if err := sqlDB.QueryRow("PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("database integrity check failed: %s", result)
	}
	return nil
}

func removeDBSidecars(path string) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func IsSQLiteDB(file io.Reader) (bool, error) {
	signature := []byte("SQLite format 3\x00")
	buf := make([]byte, len(signature))
	if _, err := io.ReadFull(file, buf); err != nil {
		return false, err
	}
	return bytes.Equal(buf, signature), nil
}

func SendSighup() error {
	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		return err
	}
	go func() {
		time.Sleep(3 * time.Second)
		var signalErr error
		if runtime.GOOS == "windows" {
			signalErr = process.Kill()
		} else {
			signalErr = process.Signal(syscall.SIGHUP)
		}
		if signalErr != nil {
			logger.Error("send signal SIGHUP failed:", signalErr)
		}
	}()
	return nil
}
