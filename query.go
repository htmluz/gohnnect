package main

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, "postgres://gohnnect:gohnnect@localhost:5432/gohnnect?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close(ctx)

	// Fetch logs explicitly checking the level
	rows, err := conn.Query(ctx, `
		SELECT level, COUNT(*) 
		FROM public.monitoring_line 
		WHERE monitoring_process_id = (SELECT monitoring_process_id FROM public.monitoring_process ORDER BY start_date_time DESC LIMIT 1) 
		GROUP BY level
	`)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var lvl string
		var count int
		if err := rows.Scan(&lvl, &count); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Level %s: %d lines\n", lvl, count)
	}
}
