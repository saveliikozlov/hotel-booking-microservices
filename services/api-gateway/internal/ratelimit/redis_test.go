package ratelimit

import "testing"

func TestNewRedisStoreRejectsEmptyAddress(t *testing.T) {
	store, client, err := NewRedisStore(" ", "")
	if err == nil {
		t.Fatal("NewRedisStore should reject an empty address")
	}
	if store != nil {
		t.Fatal("store should be nil")
	}
	if client != nil {
		t.Fatal("client should be nil")
	}
}
