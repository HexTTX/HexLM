package services

import (
	"context"
	"errors"
	"time"

	"hexlm/config"
	"hexlm/database/models"
	"hexlm/internal/kit"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// JWTKeyringSyncInterval is how often an instance checks whether another rotated the signing secret.
const JWTKeyringSyncInterval = 30 * time.Second

const jwtKeyringSchedulerName = "jwt_keyring"

// JWTKeyringService keeps the console token signing secret in one sealed row, so every instance
// signs and checks with the same one: a rotation writes the row and applies at once here, and the
// other instances adopt it at their next check.
type JWTKeyringService struct {
	db  *gorm.DB
	now func() time.Time
}

// NewJWTKeyringService builds the service.
func NewJWTKeyringService(db ...*gorm.DB) *JWTKeyringService {
	return &JWTKeyringService{db: selectServiceDB(db...), now: time.Now}
}

// Sync reconciles this instance with the row: no row takes this instance's secret, a newer row is
// adopted, and a newer local version (an operator edited the configuration) is written back.
func (s *JWTKeyringService) Sync() error {
	if s.db == nil {
		return nil
	}
	var row models.JWTKeyring
	err := s.db.Where("id = ?", models.JWTKeyringID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.write(config.GetJWTSecret(), config.GetJWTVersion())
	}
	if err != nil {
		return err
	}
	switch local := config.GetJWTVersion(); {
	case row.Version > local:
		secret, err := kit.DecryptBoundKey(row.Secret, "jwt_keyring", "1", "secret")
		if err != nil {
			return err
		}
		return adoptJWT(secret, row.Version)
	case row.Version < local:
		return s.write(config.GetJWTSecret(), local)
	}
	return nil
}

// Rotate replaces the secret and moves the version on, or with keepSecret only moves the version,
// which signs every existing token out. It returns the new version.
func (s *JWTKeyringService) Rotate(keepSecret bool) (int, error) {
	if s.db == nil {
		return 0, errors.New("signing keyring needs the database")
	}
	var version int
	var secret string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var row models.JWTKeyring
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", models.JWTKeyringID).Take(&row).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		version = max(row.Version, config.GetJWTVersion()) + 1
		secret = config.GetJWTSecret()
		if !keepSecret {
			if secret, err = kit.GenerateRandomKey(48); err != nil {
				return err
			}
		}
		sealed, err := kit.EncryptBoundKey(secret, "jwt_keyring", "1", "secret")
		if err != nil {
			return err
		}
		return tx.Save(&models.JWTKeyring{ID: models.JWTKeyringID, Version: version, Secret: sealed, UpdatedAt: s.now()}).Error
	})
	if err != nil {
		return 0, err
	}
	return version, adoptJWT(secret, version)
}

func (s *JWTKeyringService) write(secret string, version int) error {
	sealed, err := kit.EncryptBoundKey(secret, "jwt_keyring", "1", "secret")
	if err != nil {
		return err
	}
	return s.db.Save(&models.JWTKeyring{ID: models.JWTKeyringID, Version: version, Secret: sealed, UpdatedAt: s.now()}).Error
}

func adoptJWT(secret string, version int) error {
	if err := kit.ValidateSecretKeyValue(secret); err != nil {
		return err
	}
	if err := config.AdoptJWT(secret, version); err != nil {
		return err
	}
	kit.SetSecretKey(secret)
	return nil
}

// StartJWTKeyringScheduler syncs once now and then every JWTKeyringSyncInterval.
func StartJWTKeyringScheduler() {
	stop := make(chan struct{})
	if !serviceSchedulerWaits.begin(jwtKeyringSchedulerName, func() { close(stop) }) {
		return
	}
	go func() {
		defer serviceSchedulerWaits.finish(jwtKeyringSchedulerName)
		syncJWTKeyring()
		ticker := time.NewTicker(JWTKeyringSyncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				syncJWTKeyring()
			}
		}
	}()
}

func syncJWTKeyring() {
	if err := NewJWTKeyringService(nil).Sync(); err != nil && kit.Logger != nil {
		kit.Logger.Warn("signing keyring sync failed", zap.Error(err))
	}
}

// StopJWTKeyringScheduler stops the sync.
func StopJWTKeyringScheduler() {
	serviceSchedulerWaits.stop(jwtKeyringSchedulerName)
}

// WaitJWTKeyringScheduler waits for the sync to stop.
func WaitJWTKeyringScheduler(ctx context.Context) error {
	return serviceSchedulerWaits.wait(jwtKeyringSchedulerName, ctx)
}
