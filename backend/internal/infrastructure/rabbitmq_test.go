package infrastructure

import (
	"net"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// a broker under a resource alarm accepts the connection, keeps sending heartbeats, and answers nothing else
func TestOpenPublishChannelGivesUpOnSilentBroker(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = server.Close() }()

	go func() {
		buf := make([]byte, 4096)
		read := func() { _, _ = server.Read(buf) }
		read()
		// connection.start: version 0-9, empty properties, PLAIN, en_US
		_, _ = server.Write(methodFrame([]byte{0, 10, 0, 10, 0, 9, 0, 0, 0, 0, 0, 0, 0, 5, 'P', 'L', 'A', 'I', 'N', 0, 0, 0, 5, 'e', 'n', '_', 'U', 'S'}))
		read()
		// connection.tune: 0 channels, 128 KiB frames, 1 s heartbeat
		_, _ = server.Write(methodFrame([]byte{0, 10, 0, 30, 0, 0, 0, 2, 0, 0, 0, 1}))
		read()
		read()
		// connection.open-ok
		_, _ = server.Write(methodFrame([]byte{0, 10, 0, 41, 0}))
		go func() {
			for {
				if _, err := server.Read(buf); err != nil {
					return
				}
			}
		}()
		for {
			if _, err := server.Write([]byte{8, 0, 0, 0, 0, 0, 0, 0xCE}); err != nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()

	conn, err := amqp.DialConfig("amqp://guest:guest@silent/", amqp.Config{
		Dial: func(string, string) (net.Conn, error) { return client, nil },
	})
	if err != nil {
		t.Fatalf("handshake with fake broker: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := openPublishChannel(conn, client)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("opening a channel on a silent broker must fail")
		}
	case <-time.After(2 * brokerDialTimeout):
		t.Fatal("opening a channel on a silent broker never returned")
	}
}

func methodFrame(payload []byte) []byte {
	size := len(payload)
	frame := []byte{1, 0, 0, byte(size >> 24), byte(size >> 16), byte(size >> 8), byte(size)}
	return append(append(frame, payload...), 0xCE)
}
