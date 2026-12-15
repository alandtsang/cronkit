package mysql

import (
	"context"
	"testing"

	"github.com/alandtsang/cronkit/observe"
	"github.com/alandtsang/cronkit/store"
)

func TestObservedInvalidClaim(t *testing.T) {
	sink := observe.New(2)
	s := &Store{observer: sink}
	_, err := s.Claim(context.Background(), store.ClaimRequest{})
	if err != store.ErrInvalid {
		t.Fatal(err)
	}
	select {
	case e := <-sink.Events():
		if e.Operation != "claim" || e.Result != "invalid" {
			t.Fatal(e)
		}
	default:
		t.Fatal("missing event")
	}
}
