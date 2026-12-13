// Package peerwire defines transport constants shared by Cypher peers.
package peerwire

// ClientCertALPN signals that a peer can present a Cypher certificate. The
// server selects HTTP/1.1, which carries the signed correspondence requests.
const ClientCertALPN = "cypher-peer/1"
