package main

import (
	"context"
	"log"
	"time"

	"github.com/alandtsang/cronkit"
)

func main() {
	m := cronkit.New()
	if err := m.Register(cronkit.JobDefinition{Name: "hello", Schedule: "*/5 * * * *", Enabled: true, Handler: func(context.Context) error { log.Println("hello"); return nil }}); err != nil {
		log.Fatal(err)
	}
	if err := m.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	if _, err := m.Trigger("hello"); err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}
	log.Printf("%+v", m.ListExecutions())
}
