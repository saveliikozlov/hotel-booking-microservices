package main

import "testing"

func TestAMQPURIFromEnv(t *testing.T) {
	t.Setenv("RABBITMQ_HOST", "broker.example")
	t.Setenv("RABBITMQ_PORT", "5673")
	t.Setenv("RABBITMQ_USER", "admin")
	t.Setenv("RABBITMQ_PASSWORD", "s3cret")
	t.Setenv("RABBITMQ_VHOST", "team-04")

	uri, err := amqpURI()
	if err != nil {
		t.Fatalf("amqpURI: %v", err)
	}
	if uri.Scheme != "amqp" {
		t.Errorf("Scheme = %q, want amqp", uri.Scheme)
	}
	if uri.Host != "broker.example" {
		t.Errorf("Host = %q, want broker.example", uri.Host)
	}
	if uri.Port != 5673 {
		t.Errorf("Port = %d, want 5673", uri.Port)
	}
	if uri.Username != "admin" {
		t.Errorf("Username = %q, want admin", uri.Username)
	}
	if uri.Password != "s3cret" {
		t.Errorf("Password = %q, want s3cret", uri.Password)
	}
	if uri.Vhost != "team-04" {
		t.Errorf("Vhost = %q, want team-04", uri.Vhost)
	}
}

func TestAMQPURIDefaults(t *testing.T) {
	for _, k := range []string{"RABBITMQ_HOST", "RABBITMQ_PORT", "RABBITMQ_USER", "RABBITMQ_PASSWORD", "RABBITMQ_VHOST"} {
		t.Setenv(k, "")
	}
	uri, err := amqpURI()
	if err != nil {
		t.Fatalf("amqpURI: %v", err)
	}
	if uri.Host != "localhost" || uri.Port != 5672 || uri.Username != "guest" || uri.Password != "guest" || uri.Vhost != "/" {
		t.Fatalf("defaults = %+v, want localhost:5672 guest/guest vhost /", uri)
	}
}

func TestAMQPURIBadPort(t *testing.T) {
	t.Setenv("RABBITMQ_PORT", "not-a-number")
	if _, err := amqpURI(); err == nil {
		t.Fatal("expected error for non-numeric RABBITMQ_PORT")
	}
}
