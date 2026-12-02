module github.com/mide-clp/mandate/core

go 1.25.0

require (
	github.com/jackc/pgx/v5 v5.7.5
	github.com/mide-clp/longtail-platform v0.0.0
)

replace github.com/mide-clp/longtail-platform => ../platform
