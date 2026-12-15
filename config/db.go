package config

import (
    "log"
    "os"
    "time"

    "github.com/glebarez/sqlite"
    "gorm.io/gorm"
    "gorm.io/gorm/logger"

    "e-class-backend/models"
)

var DB *gorm.DB

func ConnectDB() {
    databasePath := os.Getenv("DATABASE_PATH")
    if databasePath == "" {
        databasePath = "eclass.db"
    }

    dsn := "file:" + databasePath +
        "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)"

    newLogger := logger.New(
        log.New(os.Stdout, "\r\n", log.LstdFlags),
        logger.Config{
            SlowThreshold:             500 * time.Millisecond,
            LogLevel:                  logger.Warn,
            IgnoreRecordNotFoundError: true,
            Colorful:                  true,
        },
    )

    db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: newLogger})
    if err != nil {
        log.Fatal("Gagal konek database:", err)
    }

    err = db.AutoMigrate(
        &models.User{},
        &models.Jurusan{},
        &models.Kelas{},
        &models.Pelajaran{},
        &models.Materi{},
        &models.Tugas{},
        &models.PengumpulanTugas{},
        &models.Kuis{},
		&models.PengumpulanKuis{},
        &models.PengumpulanKuis{},
    )
    if err != nil {
        log.Fatal("Gagal migrasi:", err)
    }

    DB = db
    log.Println("Database connected & migrated")
}

