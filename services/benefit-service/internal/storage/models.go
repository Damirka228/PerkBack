package storage

import (
	"time"

	"github.com/Damirka228/PerkBack/services/benefit-service/internal/domain"
)

type monthlyLimit struct {
	limitKopecks    int64
	reservedKopecks int64
	creditedKopecks int64
}

type cashbackReservation struct {
	userID        string
	periodStart   time.Time
	amountKopecks int64
	status        string
	result        *domain.ReservationResult
}
