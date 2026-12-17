package ipmi

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

const (
	dcmiGroupExt         = 0xDC
	dcmiModeSystemPower  = 0x01 // system power statistics
	powerReadingLen      = 19   // cc, group ext, 4×uint16, timestamp, period, state
	powerStateActiveFlag = 0x40
)

// PowerReading is the DCMI Get Power Reading answer (DCMI 1.5 §6.6.1).
type PowerReading struct {
	Current, Minimum, Maximum, Average uint16        // watts
	Timestamp                          time.Time     // BMC timestamp (seconds since epoch, from the response)
	Period                             time.Duration // statistics reporting period (ms in the response)
	Active                             bool          // power measurement active (state byte bit 6)
}

// GetPowerReading opens a session, issues DCMI Get Power Reading (system
// power statistics) and closes the session.
func GetPowerReading(ctx context.Context, cfg Config) (PowerReading, error) {
	s, err := Dial(ctx, cfg)
	if err != nil {
		return PowerReading{}, err
	}
	defer func() {
		// Close even when ctx is done: an abandoned session holds one of the
		// BMC's few session slots until it times out. Bounded to one attempt.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.t.timeout)
		defer cancel()
		_ = s.Close(cctx)
	}()
	resp, err := s.Command(ctx, netFnDCMI, cmdGetPowerReading,
		[]byte{dcmiGroupExt, dcmiModeSystemPower, 0x00, 0x00})
	if err != nil {
		return PowerReading{}, err
	}
	return parsePowerReading(resp)
}

// powerUnsupportedCode lists the completion codes BMCs use on Get Power
// Reading when they have no (usable) power metering: invalid command or LUN,
// parameter out of range, invalid data field, insufficient privilege, not
// supported in present state, sub-function disabled.
func powerUnsupportedCode(code byte) bool {
	switch code {
	case 0xC1, 0xC2, 0xC9, 0xCC, 0xD4, 0xD5, 0xD6:
		return true
	}
	return false
}

// parsePowerReading decodes the response data (completion code first). A
// non-zero completion code is returned as *CompletionError, which matches
// ErrNotSupported for the codes of powerUnsupportedCode.
func parsePowerReading(resp []byte) (PowerReading, error) {
	if len(resp) < 1 {
		return PowerReading{}, errors.New("ipmi: DCMI get power reading: empty response")
	}
	if resp[0] != 0 {
		return PowerReading{}, &CompletionError{NetFn: netFnDCMI, Cmd: cmdGetPowerReading, Code: resp[0]}
	}
	if len(resp) < powerReadingLen {
		return PowerReading{}, fmt.Errorf("ipmi: DCMI get power reading: short response (%d bytes)", len(resp))
	}
	if resp[1] != dcmiGroupExt {
		return PowerReading{}, fmt.Errorf("ipmi: DCMI get power reading: unexpected group extension 0x%02X", resp[1])
	}
	le := binary.LittleEndian
	r := PowerReading{
		Current:   le.Uint16(resp[2:4]),
		Minimum:   le.Uint16(resp[4:6]),
		Maximum:   le.Uint16(resp[6:8]),
		Average:   le.Uint16(resp[8:10]),
		Timestamp: time.Unix(int64(le.Uint32(resp[10:14])), 0).UTC(),
		Period:    time.Duration(le.Uint32(resp[14:18])) * time.Millisecond,
		Active:    resp[18]&powerStateActiveFlag != 0,
	}
	if !r.Active {
		// Readings of an inactive measurement are meaningless (often zero).
		return PowerReading{}, fmt.Errorf("%w: power measurement is not active", ErrNotSupported)
	}
	return r, nil
}
