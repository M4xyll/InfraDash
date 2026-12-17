// Package snmp is a small, dependency-free SNMP GET client (SNMPv2c and
// SNMPv3/USM) used by the server to read values such as per-outlet active
// power from rack PDUs.
//
// The scope is deliberately narrow: a single GET of up to MaxOIDs objects per
// call, no walks, no traps, no state shared between calls (every v3 Get does
// its own engine discovery). That keeps the attack surface and the amount of
// protocol state small.
//
// Security properties:
//   - the community, passwords and derived keys never appear in errors, nor in
//     the fmt output of Config;
//   - SNMPv3 responses are matched on msgID and request-id, and every
//     authenticated response is verified (HMAC, constant-time compare) before
//     it is decrypted or trusted; a response at a lower security level than
//     the request is discarded (only Report PDUs may be unauthenticated);
//   - responses are untrusted input: the BER decoder bounds-checks every
//     length, caps sizes and never panics (see FuzzDecode);
//   - the UDP socket is opened through Config.Dial so the caller can enforce a
//     destination policy; it is a connected socket, so the kernel drops
//     datagrams that do not come from the agent's address.
package snmp
