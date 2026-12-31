package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/tenantdb"
)

// Grant rows in yoto_accounts: each app has its own household grant.
const (
	GrantPlayers int64 = 1
	GrantStudio  int64 = 2
)

// Grant is one app's encrypted account state, bound to its row. It satisfies the
// vault's repository contract, so each grant has its own vault and refresh lock.
type Grant struct {
	store *Store
	id    int64
}

// Grant binds one app's grant row of an account-owning store.
func (s *Store) Grant(id int64) *Grant { return &Grant{store: s, id: id} }

// Account reads encrypted account state. It never contains an access token.
func (g *Grant) Account(ctx context.Context) (tenantdb.YotoAccount, error) {
	row, err := accountdb.New(g.store.tenant.read).Account(ctx, g.id)
	return tenantdb.YotoAccount(row), err
}

// SaveAccount atomically replaces a refresh secret and clears its durable marker.
// The grant row comes from the binding, never from the caller's arguments.
func (g *Grant) SaveAccount(ctx context.Context, arg tenantdb.SaveAccountParams) error {
	arg.ID = g.id
	return g.store.accountWrite(ctx, func(q *accountdb.Queries) error { return q.SaveAccount(ctx, accountdb.SaveAccountParams(arg)) })
}

// BeginRefresh durably marks a refresh as potentially spent before any network I/O.
func (g *Grant) BeginRefresh(ctx context.Context) error {
	return g.store.accountWrite(ctx, func(q *accountdb.Queries) error {
		n, err := q.BeginRefresh(ctx, g.id)
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("account is not ready to refresh")
		}
		return nil
	})
}

// RequireSignIn removes an unusable secret without attempting upstream reuse.
func (g *Grant) RequireSignIn(ctx context.Context) error {
	return g.store.accountWrite(ctx, func(q *accountdb.Queries) error { return q.RequireSignIn(ctx, g.id) })
}

// DisconnectAccount forgets a module's local Yoto sign-in and returns it to not_linked.
func (g *Grant) DisconnectAccount(ctx context.Context) error {
	return g.store.accountWrite(ctx, func(q *accountdb.Queries) error { return q.DisconnectAccount(ctx, g.id) })
}

// CancelUnsentRefresh clears a marker only when admission proved no request was sent.
func (g *Grant) CancelUnsentRefresh(ctx context.Context) error {
	return g.store.accountWrite(ctx, func(q *accountdb.Queries) error {
		n, err := q.CancelUnsentRefresh(ctx, g.id)
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("no pending refresh to cancel")
		}
		return nil
	})
}

// Account, SaveAccount, BeginRefresh, RequireSignIn and CancelUnsentRefresh on the
// store act on the Players grant.
func (s *Store) Account(ctx context.Context) (tenantdb.YotoAccount, error) {
	return s.Grant(GrantPlayers).Account(ctx)
}

func (s *Store) SaveAccount(ctx context.Context, arg tenantdb.SaveAccountParams) error {
	return s.Grant(GrantPlayers).SaveAccount(ctx, arg)
}

func (s *Store) BeginRefresh(ctx context.Context) error {
	return s.Grant(GrantPlayers).BeginRefresh(ctx)
}

func (s *Store) RequireSignIn(ctx context.Context) error {
	return s.Grant(GrantPlayers).RequireSignIn(ctx)
}

func (s *Store) DisconnectAccount(ctx context.Context) error {
	return s.Grant(GrantPlayers).DisconnectAccount(ctx)
}

func (s *Store) CancelUnsentRefresh(ctx context.Context) error {
	return s.Grant(GrantPlayers).CancelUnsentRefresh(ctx)
}

func (s *Store) accountWrite(ctx context.Context, write func(*accountdb.Queries) error) error {
	return s.credentialWrite(ctx, func(tx *sql.Tx) error { return write(accountdb.New(tx)) })
}

// credentialWrite commits credential changes with full durability on the single writer.
func (s *Store) credentialWrite(ctx context.Context, write func(*sql.Tx) error) error {
	conn, err := s.tenant.write.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, mustSQL("sql/sync-full.sql")); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(cleanup, mustSQL("sql/sync-normal.sql"))
	}()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}
