package applications

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errStopAtQuery = errors.New("stop at query")

type queryArgsRecorder struct {
	queries [][]any
}

func (r *queryArgsRecorder) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	r.queries = append(r.queries, args)
	return nil, errStopAtQuery
}

type execModeQuerier struct {
	querier
	rec *queryArgsRecorder
}

func (q execModeQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return q.rec.Query(ctx, sql, args...)
}

func (q execModeQuerier) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return execModeTx{rec: q.rec}, nil
}

type execModeTx struct {
	pgx.Tx
	rec *queryArgsRecorder
}

func (execModeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (tx execModeTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return tx.rec.Query(ctx, sql, args...)
}

func (execModeTx) Rollback(context.Context) error { return nil }

func TestPostgresStore_ListQueriesRunInExecMode(t *testing.T) {
	t.Parallel()

	ring := []Coordinate{{0, 0}, {1, 0}, {1, 1}, {0, 0}}
	type listCall struct {
		name string
		call func(context.Context, *PostgresStore) error
	}
	sorts := []Sort{SortDistance, SortNewest, SortOldest, SortStatus, SortRecentActivity}
	filters := []struct {
		name   string
		status string
		unread bool
	}{{name: "unfiltered"}, {name: "status", status: StatusPermitted}, {name: "unread", unread: true}}
	calls := make([]listCall, 0, 2+2*len(sorts)*len(filters))
	calls = append(calls,
		listCall{"nearby", func(ctx context.Context, s *PostgresStore) error {
			_, _, err := s.FindNearbyPage(ctx, 51.5, -0.1, 1000, 10, "")
			return err
		}},
		listCall{"boundary", func(ctx context.Context, s *PostgresStore) error {
			_, _, err := s.FindInBoundaryPage(ctx, 51.5, -0.1, ring, 10, "")
			return err
		}},
	)
	for _, sort := range sorts {
		for _, f := range filters {
			calls = append(calls,
				listCall{"zone/" + string(sort) + "/" + f.name, func(ctx context.Context, s *PostgresStore) error {
					_, _, err := s.FindInZonePage(ctx, InZoneQuery{
						UserID: "u1", Latitude: 51.5, Longitude: -0.1, RadiusMetres: 1000,
						Sort: sort, Status: f.status, Unread: f.unread, Limit: 10,
					})
					return err
				}},
				listCall{"boundary-zone/" + string(sort) + "/" + f.name, func(ctx context.Context, s *PostgresStore) error {
					_, _, err := s.FindInBoundaryZonePage(ctx, InBoundaryQuery{
						UserID: "u1", Latitude: 51.5, Longitude: -0.1, Boundary: ring,
						Sort: sort, Status: f.status, Unread: f.unread, Limit: 10,
					})
					return err
				}},
			)
		}
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := &queryArgsRecorder{}

			err := tc.call(context.Background(), NewPostgresStore(execModeQuerier{rec: rec}))

			if !errors.Is(err, errStopAtQuery) {
				t.Fatalf("err = %v, want %v", err, errStopAtQuery)
			}
			if len(rec.queries) != 1 {
				t.Fatalf("ran %d queries, want 1", len(rec.queries))
			}
			if args := rec.queries[0]; len(args) == 0 || args[0] != pgx.QueryExecModeExec {
				t.Errorf("first arg is not QueryExecModeExec: %v", args)
			}
		})
	}
}
