module github.com/alandtsang/cronkit/integration

go 1.19

require (
	github.com/alandtsang/cronkit v0.0.0
	github.com/go-sql-driver/mysql v1.7.1
	github.com/redis/go-redis/v9 v9.5.1
)

require (
	github.com/cespare/xxhash/v2 v2.2.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	github.com/robfig/cron/v3 v3.0.1 // indirect
)

replace github.com/alandtsang/cronkit => ../
