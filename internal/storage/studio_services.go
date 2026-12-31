package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/services"
	"kitandbard/internal/storage/studiodb"
)

// Connected services in the Studio store, so a Studio-only install has them. The
// sealed address and key are stored as given; this layer never opens them.

func connectedService(row studiodb.ConnectedService) (services.Stored, error) {
	var features, grants []string
	if json.Unmarshal([]byte(row.Features), &features) != nil || json.Unmarshal([]byte(row.Grants), &grants) != nil {
		return services.Stored{}, errors.New("invalid connected service features")
	}
	return services.Stored{Connection: services.Connection{ID: row.ID, Name: row.Name, Host: row.Host, Features: features, Grants: grants,
		Reports: row.Reports == 1, LastStatus: row.LastStatus, LastAt: row.LastAt, LastOKAt: row.LastOkAt}, Sealed: row.Secret}, nil
}

func (s *Store) ConnectedServices(ctx context.Context) ([]services.Stored, error) {
	rows, err := studiodb.New(s.tenant.read).ConnectedServices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]services.Stored, 0, len(rows))
	for _, row := range rows {
		connection, err := connectedService(row)
		if err != nil {
			return nil, err
		}
		out = append(out, connection)
	}
	return out, nil
}

func (s *Store) ConnectedService(ctx context.Context, id int64) (services.Stored, error) {
	row, err := studiodb.New(s.tenant.read).ConnectedService(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return services.Stored{}, services.ErrNotFound
	}
	if err != nil {
		return services.Stored{}, err
	}
	return connectedService(row)
}

// CreateConnectedService adds a connection unless the list is full. The count and the
// insert share one write transaction, so two requests cannot both take the last place.
func (s *Store) CreateConnectedService(ctx context.Context, row services.Stored) (int64, error) {
	features, grants, err := offerJSON(row.Features, row.Grants)
	if err != nil {
		return 0, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil) // Writer DSN makes this BEGIN IMMEDIATE.
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	count, err := q.ConnectedServiceCount(ctx)
	if err != nil {
		return 0, err
	}
	if count >= services.MaxConnections {
		return 0, services.ErrTooMany
	}
	id, err := q.CreateConnectedService(ctx, studiodb.CreateConnectedServiceParams{Name: row.Name, Host: row.Host, Features: features,
		Grants: grants, Reports: boolInt(row.Reports), Secret: row.Sealed, LastStatus: row.LastStatus, Now: row.LastAt})
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) DeleteConnectedService(ctx context.Context, id int64) error {
	count, err := studiodb.New(s.tenant.write).DeleteConnectedService(ctx, id)
	if err == nil && count == 0 {
		return services.ErrNotFound
	}
	return err
}

// RecordServiceCheck keeps a check's result. A check that worked also keeps what the
// service offers now; one that failed leaves the features and the last good time alone.
func (s *Store) RecordServiceCheck(ctx context.Context, id int64, check services.Check) error {
	q := studiodb.New(s.tenant.write)
	var count int64
	var err error
	if check.Status == services.StatusOK {
		var features, grants string
		if features, grants, err = offerJSON(check.Features, check.Grants); err != nil {
			return err
		}
		count, err = q.RecordServiceWorked(ctx, studiodb.RecordServiceWorkedParams{LastStatus: check.Status, Features: features, Grants: grants,
			Reports: boolInt(check.Reports), Now: check.At, ID: id})
	} else {
		count, err = q.RecordServiceFailed(ctx, studiodb.RecordServiceFailedParams{LastStatus: check.Status, Now: check.At, ID: id})
	}
	if err == nil && count == 0 {
		return services.ErrNotFound
	}
	return err
}

// offerJSON is what a service offers as stored: its catalog features and its key's grants.
func offerJSON(features, grants []string) (string, string, error) {
	if features == nil {
		features = []string{}
	}
	if grants == nil {
		grants = []string{}
	}
	f, err := json.Marshal(features)
	if err != nil {
		return "", "", err
	}
	g, err := json.Marshal(grants)
	return string(f), string(g), err
}
