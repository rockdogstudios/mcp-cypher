// Independent loopback-only conformance client. Reads one wire message on stdin.
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

func deliver(target, rootsFile, certFile, keyFile string) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Hostname() != "127.0.0.1" {
		return fmt.Errorf("expected HTTPS loopback fixture")
	}
	root, err := os.ReadFile(rootsFile)
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(root) {
		return fmt.Errorf("invalid test trust anchor")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13,
			RootCAs: roots, Certificates: []tls.Certificate{cert},
		}},
	}
	defer client.CloseIdleConnections()
	var message struct {
		Version      int    `json:"version"`
		Type         string `json:"type"`
		ID           string `json:"id"`
		Relationship string `json:"relationship_id"`
		Sender       string `json:"sender_id"`
		Recipient    string `json:"recipient_id"`
		CreatedAt    int64  `json:"created_at"`
		Body         string `json:"body"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&message); err != nil {
		return err
	}
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	resp, err := client.Post(target, "application/json", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("delivery status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8193))
	if err != nil {
		return err
	}
	if len(body) > 8192 {
		return fmt.Errorf("oversized receipt")
	}
	var ack struct {
		Version      int    `json:"version"`
		Type         string `json:"type"`
		Message      string `json:"message_id"`
		Relationship string `json:"relationship_id"`
		Sender       string `json:"sender_id"`
		Recipient    string `json:"recipient_id"`
		Status       string `json:"status"`
	}
	if err := json.Unmarshal(body, &ack); err != nil {
		return err
	}
	if ack.Version != 1 || ack.Type != "ack" || ack.Status != "received" || ack.Message != message.ID ||
		ack.Relationship != message.Relationship || ack.Sender != message.Recipient || ack.Recipient != message.Sender {
		return fmt.Errorf("receipt does not match delivery")
	}
	_, err = os.Stdout.Write(body)
	return err
}

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "expected target, roots, client certificate and key")
		os.Exit(2)
	}
	if err := deliver(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
