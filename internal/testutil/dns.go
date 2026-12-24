// Package testutil provides fixtures for tests that do not use external services.
package testutil

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// PublicDNS serves a public address in memory for URL validation only.
// Tests using this process-wide resolver must run serially and never dial the address.
func PublicDNS(t *testing.T) {
	t.Helper()
	previous := net.DefaultResolver
	t.Cleanup(func() { net.DefaultResolver = previous })
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go answerDNS(server)
		return client, nil
	}}
}

// A stream resolver prefixes each DNS message with a two-byte length.
func answerDNS(c net.Conn) {
	defer c.Close()
	var size uint16
	if binary.Read(c, binary.BigEndian, &size) != nil {
		return
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(c, buf); err != nil {
		return
	}
	var msg dnsmessage.Message
	if msg.Unpack(buf) != nil || len(msg.Questions) != 1 {
		return
	}
	msg.Response = true
	msg.RecursionAvailable = true
	q := msg.Questions[0]
	if q.Type == dnsmessage.TypeA {
		msg.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, Type: q.Type}, Body: &dnsmessage.AResource{A: [4]byte{1, 1, 1, 1}}}}
	}
	data, err := msg.Pack()
	if err != nil {
		return
	}
	c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(data))), data...))
}
