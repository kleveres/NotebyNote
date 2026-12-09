package postgres

import "time"

// Option настраивает параметры подключения.
type Option func(*Postgres)

// WithMaxPoolSize задаёт размер пула соединений.
func WithMaxPoolSize(size int) Option {
	return func(p *Postgres) { p.maxPoolSize = size }
}

// WithConnAttempts задаёт число попыток подключения.
func WithConnAttempts(attempts int) Option {
	return func(p *Postgres) { p.connAttempts = attempts }
}

// WithConnTimeout задаёт интервал между попытками.
func WithConnTimeout(timeout time.Duration) Option {
	return func(p *Postgres) { p.connTimeout = timeout }
}