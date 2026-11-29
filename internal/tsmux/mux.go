// Package tsmux turns the framed samples emitted by the macOS native helper
// into MPEG-TS packets for internal/tsbuf.Ring.
//
// Keeping the ring's on-the-wire format identical to the Windows capture path
// means keyframe splitting, bookmarks, overlap merging, A/V trimming and the
// final "ffmpeg -c copy" remux are shared verbatim between both platforms.
package tsmux

import (
	"io"
)

const PacketSize = 188

type Muxer struct {
	videoPID  int
	videoType byte
	audioPIDs []int
	cc        map[int]byte
	videoN    int
	audioN    map[int]int
	pat       []byte
	pmt       []byte
	header    []byte
	pesBuf    []byte
	outBuf    []byte
}

var zeroPacket [PacketSize]byte

// New creates a muxer. videoType is the MPEG-TS stream type (0x1b H.264,
// 0x24 HEVC); audio PIDs are AAC-LC (0x0f).
func New(videoPID int, videoType byte, audioPIDs ...int) *Muxer {
	m := &Muxer{
		videoPID: videoPID, videoType: videoType,
		audioPIDs: append([]int(nil), audioPIDs...),
		cc:        map[int]byte{}, audioN: map[int]int{},
	}
	m.pat = patPacket(0x1000)
	m.pmt = pmtPacket(videoPID, videoType, m.audioPIDs)
	m.header = make([]byte, 0, 2*PacketSize)
	m.header = append(m.header, m.pat...)
	m.header = append(m.header, m.pmt...)
	return m
}

// Header returns PAT/PMT packets. Emit these at the start of a stream and
// periodically afterwards so a snapshot made at any point is self-contained.
func (m *Muxer) Header() []byte {
	return m.header
}

// Video writes one access unit (Annex-B) with a 90 kHz PTS. keyframe sets the
// random-access indicator, which is what tsbuf uses to start a new segment.
// A PAT/PMT pair is inserted once every 60 frames (1 s at 60 fps).
func (m *Muxer) Video(data []byte, pts int64, keyframe bool) []byte {
	m.videoN++
	out := m.outBuf[:0]
	if m.videoN%60 == 1 {
		// Header() is already a pair of complete TS packets. It must be appended
		// verbatim, not fed through chunks() which would restamp it as video PES.
		out = append(out, m.header...)
	}
	// Mark RAI on the first packet only; repeating it on every packet would
	// make tsbuf open a new segment mid-frame.
	out = m.chunksInto(out, m.videoPID, m.pes(m.videoPID, 0xe0, data, pts), keyframe)
	m.outBuf = out
	return out
}

// Audio writes one or more ADTS frames with a 90 kHz PTS.
func (m *Muxer) Audio(pid int, data []byte, pts int64) []byte {
	if len(m.audioPIDs) == 0 || len(data) == 0 {
		return nil
	}
	if pid == 0 {
		pid = m.audioPIDs[0]
	}
	idx := 0
	for i, p := range m.audioPIDs {
		if p == pid {
			idx = i
			break
		}
	}
	// Increment on every path: returning from the header branch before the
	// increment made every audio frame carry PAT/PMT.
	m.audioN[pid]++
	out := m.outBuf[:0]
	if (m.audioN[pid]-1)%30 == 0 {
		// PAT/PMT at least twice a second keeps audio-only windows decodable.
		out = append(out, m.header...)
	}
	out = m.chunksInto(out, pid, m.pes(pid, byte(0xc0+idx), data, pts), false)
	m.outBuf = out
	return out
}

func (m *Muxer) pes(pid int, streamID byte, payload []byte, pts int64) []byte {
	headerLen := 5
	length := 3 + headerLen + len(payload)
	if length > 0xffff {
		length = 0xffff
	}
	pes := m.pesBuf[:0]
	pes = append(pes, 0, 0, 1, streamID,
		byte(length>>8), byte(length),
		0x80, 0x80, byte(headerLen))
	pes = append(pes, encodePTS(pts)...)
	pes = append(pes, payload...)
	m.pesBuf = pes
	return pes
}

func encodePTS(pts int64) []byte {
	v := uint64(pts) & ((1 << 33) - 1)
	return []byte{
		byte((v>>30&0x07)<<1 | 0x01),
		byte(v >> 22 & 0xff),
		byte((v>>15&0x7f)<<1 | 0x01),
		byte(v >> 7 & 0xff),
		byte((v&0x7f)<<1 | 0x01),
	}
}

// chunks splits a PES packet into TS packets with continuity counters and
// adaptation-field stuffing. rai is set only on the first packet.
func (m *Muxer) chunksInto(out []byte, pid int, data []byte, rai bool) []byte {
	first := true
	for len(data) > 0 || first {
		n := min(len(data), 184)
		if n == 0 {
			break
		}
		start := len(out)
		out = append(out, zeroPacket[:]...)
		p := out[start:]
		p[0] = 0x47
		p[1] = byte(pid>>8) & 0x1f
		if first {
			p[1] |= 0x40 // PUSI only on the packet carrying the PES header
		}
		p[2] = byte(pid)
		afLen := 183 - n
		if afLen > 0 {
			p[3] = 0x30 // adaptation field + payload (AFC=11)
			p[4] = byte(afLen)
			p[5] = 0
			if rai && first {
				p[5] = 0x40
			}
			for i := 6; i < 6+afLen; i++ {
				p[i] = 0xff
			}
			copy(p[5+afLen:], data[:n])
		} else {
			p[3] = 0x10 // payload only (AFC=01)
			copy(p[4:], data[:n])
		}
		p[3] |= m.cc[pid] & 0x0f
		m.cc[pid]++
		data = data[n:]
		first = false
	}
	return out
}

func packet(pid int, pusi bool, payload []byte, cc byte) []byte {
	p := make([]byte, PacketSize)
	p[0] = 0x47
	p[1] = byte(pid>>8) & 0x1f
	p[2] = byte(pid)
	if pusi {
		p[1] |= 0x40
	}
	n := min(len(payload), 184)
	if n < 184 {
		p[3] = 0x30 // adaptation + payload
		af := 183 - n
		p[4] = byte(af)
		for i := 5; i < 5+af; i++ {
			p[i] = 0xff
		}
		copy(p[5+af:], payload[:n])
	} else {
		p[3] = 0x10 // payload only
		copy(p[4:], payload[:n])
	}
	p[3] |= cc & 0x0f
	return p
}

func patPacket(pmtPID int) []byte {
	s := make([]byte, 0, 16)
	s = append(s, 0x00)                         // table id
	s = append(s, 0xb0, 0x0d)                   // section syntax, length 13
	s = append(s, 0x00, 0x01, 0xc1, 0x00, 0x00) // tsid, version, section numbers
	s = append(s, 0x00, 0x01)                   // program number
	s = append(s, byte(pmtPID>>8)|0xe0, byte(pmtPID))
	s = append(s, crc32mpeg(s)...)
	s = append(s, 0xff, 0xff, 0xff, 0xff)
	return packet(0, true, append([]byte{0}, s...), 0)
}

func pmtPacket(videoPID int, videoType byte, audioPIDs []int) []byte {
	s := make([]byte, 0, 32)
	s = append(s, 0x02)
	sectionLen := 9 + 5 + len(audioPIDs)*5 + 4
	s = append(s, 0xb0, byte(sectionLen))
	s = append(s, 0x00, 0x01, 0xc1, 0x00, 0x00)
	s = append(s, byte(videoPID>>8)|0xe0, byte(videoPID)) // PCR PID
	s = append(s, 0xf0, 0x00)                             // program info length
	s = append(s, videoType, byte(videoPID>>8)|0xe0, byte(videoPID), 0xf0, 0x00)
	for _, pid := range audioPIDs {
		s = append(s, 0x0f, byte(pid>>8)|0xe0, byte(pid), 0xf0, 0x00)
	}
	s = append(s, crc32mpeg(s)...)
	s = append(s, 0xff, 0xff, 0xff, 0xff)
	return packet(0x1000, true, append([]byte{0}, s...), 0)
}

// MPEG-2 CRC used by PSI tables. Not the CRC-32 variant used by zip/gzip.
func crc32mpeg(data []byte) []byte {
	crc := uint32(0xffffffff)
	for _, b := range data {
		crc ^= uint32(b) << 24
		for i := 0; i < 8; i++ {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return []byte{byte(crc >> 24), byte(crc >> 16), byte(crc >> 8), byte(crc)}
}

// Stream is a convenience writer used by the recorder.
type Stream struct {
	mux *Muxer
	w   io.Writer
}

func NewStream(w io.Writer, videoPID int, videoType byte, audioPIDs ...int) *Stream {
	return &Stream{mux: New(videoPID, videoType, audioPIDs...), w: w}
}

func (s *Stream) Start() error {
	_, err := s.w.Write(s.mux.Header())
	return err
}

func (s *Stream) Video(data []byte, pts int64, keyframe bool) error {
	_, err := s.w.Write(s.mux.Video(data, pts, keyframe))
	return err
}

func (s *Stream) Audio(pid int, data []byte, pts int64) error {
	_, err := s.w.Write(s.mux.Audio(pid, data, pts))
	return err
}

func (s *Stream) Header() error {
	_, err := s.w.Write(s.mux.Header())
	return err
}
