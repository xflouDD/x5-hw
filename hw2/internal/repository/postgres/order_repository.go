package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/xflouDD/x5-hw/hw2/internal/order"
)

type OrderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx,
		"INSERT INTO orders (total_price, status, created_at) VALUES ($1, $2, $3) RETURNING id",
		value.TotalPrice, value.Status, value.CreatedAt,
	).Scan(&value.ID)
	if err != nil {
		return order.Order{}, err
	}
	for _, item := range value.Items {
		_, err = tx.ExecContext(ctx,
			"INSERT INTO order_items (order_id, name, quantity, price) VALUES ($1, $2, $3, $4)",
			value.ID, item.Name, item.Quantity, item.Price,
		)
		if err != nil {
			return order.Order{}, err
		}
	}
	for _, change := range value.History {
		_, err = tx.ExecContext(ctx,
			"INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)",
			value.ID, change.Status, change.ChangedAt,
		)
		if err != nil {
			return order.Order{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()
	value, err := loadOrder(ctx, tx, id, false)
	if err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT id FROM orders ORDER BY id")
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	values := make([]order.Order, 0, len(ids))
	for _, id := range ids {
		value, err := loadOrder(ctx, tx, id, false)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return values, nil
}

func (r *OrderRepository) Update(ctx context.Context, id int64, change func(order.Order) (order.Order, error)) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()
	value, err := loadOrder(ctx, tx, id, true)
	if err != nil {
		return order.Order{}, err
	}
	value, err = change(value)
	if err != nil {
		return order.Order{}, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE orders SET status = $1 WHERE id = $2", value.Status, id)
	if err != nil {
		return order.Order{}, err
	}
	lastChange := value.History[len(value.History)-1]
	_, err = tx.ExecContext(ctx,
		"INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)",
		id, lastChange.Status, lastChange.ChangedAt,
	)
	if err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func loadOrder(ctx context.Context, tx *sql.Tx, id int64, lock bool) (order.Order, error) {
	var value order.Order
	query := "SELECT id, total_price, status, created_at FROM orders WHERE id = $1"
	if lock {
		query += " FOR UPDATE"
	}
	err := tx.QueryRowContext(ctx, query, id).Scan(&value.ID, &value.TotalPrice, &value.Status, &value.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT name, quantity, price FROM order_items WHERE order_id = $1 ORDER BY id", id,
	)
	if err != nil {
		return order.Order{}, err
	}
	value.Items = make([]order.Item, 0)
	for rows.Next() {
		var item order.Item
		if err := rows.Scan(&item.Name, &item.Quantity, &item.Price); err != nil {
			rows.Close()
			return order.Order{}, err
		}
		value.Items = append(value.Items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return order.Order{}, err
	}
	rows, err = tx.QueryContext(ctx,
		"SELECT status, changed_at FROM order_status_history WHERE order_id = $1 ORDER BY changed_at, id", id,
	)
	if err != nil {
		return order.Order{}, err
	}
	defer rows.Close()
	value.History = make([]order.StatusChange, 0)
	for rows.Next() {
		var change order.StatusChange
		if err := rows.Scan(&change.Status, &change.ChangedAt); err != nil {
			return order.Order{}, err
		}
		value.History = append(value.History, change)
	}
	return value, rows.Err()
}
