package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"net"
	"syscall"

	"github.com/google/uuid"
)

// ErrDatabaseUnavailable denotes a transient connectivity or database-lock failure.
var ErrDatabaseUnavailable = errors.New("database is temporarily unreachable")

// StoreID returns the private identity created on upgrade, or an empty string
// for an uninitialised store or an older read-only preview.
func (s *Notes) StoreID(ctx context.Context) (string, error) {
	if s.empty {
		return "", ctx.Err()
	}
	var current int
	if err := s.DB.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").Scan(&current); err != nil {
		return "", readFailure(ctx, err)
	}
	const identityVersion = 8
	if current < identityVersion {
		return "", nil
	}
	var id string
	var count int
	if err := s.DB.QueryRowContext(ctx, "SELECT MIN(id), COUNT(*) FROM cairn_identity").Scan(&id, &count); err != nil {
		return "", readFailure(ctx, err)
	}
	if count != 1 || uuid.Validate(id) != nil {
		return "", errors.New("invalid private store identity")
	}
	return id, nil
}

// Classify transport errors before removing driver data and credentials.
func readFailure(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	var sqlite interface{ Code() int }
	if errors.As(err, &sqlite) {
		// The low byte of an extended SQLite error is its primary result.
		const busy, locked = 5, 6
		switch sqlite.Code() & 0xff {
		case busy, locked:
			return ErrDatabaseUnavailable
		}
	}
	var server interface{ SQLState() string }
	if errors.As(err, &server) {
		switch server.SQLState() {
		case "08006", "57P01", "57P02", "57P03":
			return ErrDatabaseUnavailable
		default:
			return failure(ctx)
		}
	}
	var op *net.OpError
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(
			err,
			syscall.EHOSTUNREACH,
		) || errors.As(err, &op) && (op.Timeout() || op.Op == "dial" && op.Net == "unix" && errors.Is(op.Err, syscall.ENOENT)) {
		return ErrDatabaseUnavailable
	}
	return failure(ctx)
}
