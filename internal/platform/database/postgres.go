// Package database crea el pool de conexiones a PostgreSQL con pgx.
package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	minConns      = 4
	minIdleConns  = 2
	pingAfterIdle = time.Minute
	cancelGrace   = 5 * time.Second
)

// Connect abre un pool de conexiones y verifica que la base de datos responda.
// Un pool reutiliza conexiones entre peticiones en lugar de abrir una nueva cada vez.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL inválida: %w", err)
	}
	cfg.MaxConns = 10

	// Abrir una conexión con Neon (TCP, TLS y autenticación, varios viajes de ida y vuelta)
	// cuesta segundos cuando la base de datos está lejos, mientras que una consulta en una
	// conexión abierta cuesta un viaje. Por eso el pool mantiene siempre minConns abiertas (una
	// página usa hasta tres a la vez: la del handler y las dos ventanas de la columna lateral) y
	// al menos minIdleConns libres, que repone en segundo plano. Las que sobran se cierran tras
	// MaxConnIdleTime sin usarse.
	cfg.MinConns = minConns
	cfg.MinIdleConns = minIdleConns
	cfg.MaxConnIdleTime = 30 * time.Minute

	// Por defecto, pgx comprueba con un ping cada conexión que lleve más de 1 s libre antes de
	// entregarla: un viaje más en casi cada petición. Basta con hacerlo si lleva un rato sin
	// usarse, que es cuando Neon puede haberla cerrado (al suspender la base de datos por
	// inactividad); si una conexión cae antes, la consulta falla y el pool la descarta.
	cfg.ShouldPing = func(_ context.Context, p pgxpool.ShouldPingParams) bool {
		return p.IdleDuration > pingAfterIdle
	}

	// Si el contexto se cancela a mitad de una consulta (el navegador abandonó la petición), pgx
	// corta la conexión en el acto, y la siguiente petición tiene que abrir otra. En su lugar se
	// deja a la consulta cancelGrace para terminar: si termina, la conexión vuelve sana al pool;
	// si no, se corta como antes. CancelRequestDelay es mayor que DeadlineDelay para que nunca se
	// envíe una petición de cancelación al servidor, que abriría otra conexión más.
	cfg.ConnConfig.BuildContextWatcherHandler = func(c *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{
			Conn:               c,
			DeadlineDelay:      cancelGrace,
			CancelRequestDelay: 2 * cancelGrace,
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("no se pudo crear el pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("no se pudo conectar a la base de datos: %w", err)
	}
	return pool, nil
}
