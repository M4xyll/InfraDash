// Package ipmi is a small IPMI v2.0 over LAN (RMCP+) client: just enough of
// the protocol to open an authenticated, integrity-protected and encrypted
// session with a BMC and read the server's power draw with the DCMI
// "Get Power Reading" command.
//
// Only cipher suites 3 (RAKP-HMAC-SHA1 / HMAC-SHA1-96 / AES-CBC-128) and 17
// (RAKP-HMAC-SHA256 / HMAC-SHA256-128 / AES-CBC-128) are implemented: suites
// without integrity or confidentiality, and the IPMI 1.5 MD5/"straight
// password" authentication types, are deliberately unsupported.
//
// Every datagram received from the network is untrusted. Parsers bound-check
// everything, never panic, and anything that is not the authentic answer to
// the outstanding request is dropped while waiting, so a stray or forged
// datagram can at worst delay a request until it times out.
//
// Errors never contain the password or any key derived from it.
//
// References: IPMI v2.0 rev 1.1 §13 (RMCP+ sessions), DCMI 1.5 §6.6.1.
package ipmi
