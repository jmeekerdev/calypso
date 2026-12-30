package firewall

import (
	"encoding/binary"
	"errors"
	"os"
	"sync"
	"syscall"
)

// Messages to nftables, from linux/netfilter/nfnetlink.h and nf_tables.h.
const (
	netfilter    = 12 // The protocol of the socket.
	subsystem    = 10 // nftables, in the upper byte of each kind.
	familyInet   = 1  // IPv4 and IPv6 together.
	batchBegin   = 0x10
	batchEnd     = 0x11
	nestedFlag   = 0x8000
	alignment    = 4
	headerSize   = 4 // Of an attribute.
	answerSize   = 1 << 16
	answerSecond = 5

	newTable       = subsystem << 8
	deleteTable    = subsystem<<8 | 2
	newChain       = subsystem<<8 | 3
	newRule        = subsystem<<8 | 6
	newSet         = subsystem<<8 | 9
	newElements    = subsystem<<8 | 12
	deleteElements = subsystem<<8 | 14
)

type message struct {
	kind, flags uint16
	attributes  []byte
}

// encode adds the headers nlmsghdr and nfgenmsg.
func (m message) encode(sequence uint32, family byte, resource uint16) []byte {
	data := binary.NativeEndian.AppendUint32(nil, uint32(syscall.NLMSG_HDRLEN+headerSize+len(m.attributes)))
	data = binary.NativeEndian.AppendUint16(data, m.kind)
	data = binary.NativeEndian.AppendUint16(data, m.flags|syscall.NLM_F_REQUEST)
	data = binary.NativeEndian.AppendUint32(data, sequence)
	data = binary.NativeEndian.AppendUint32(data, 0)
	data = append(data, family, 0)
	return append(binary.BigEndian.AppendUint16(data, resource), m.attributes...)
}

// connection owns the tables that are created through it.
type connection struct {
	mutex    sync.Mutex // One batch at a time.
	socket   int
	sequence uint32
}

func dial() (*connection, error) {
	socket, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, netfilter)
	if err != nil {
		return nil, err
	}
	err = errors.Join(syscall.Bind(socket, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}),
		syscall.SetsockoptTimeval(socket, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &syscall.Timeval{Sec: answerSecond}))
	if err != nil {
		return nil, errors.Join(err, syscall.Close(socket))
	}
	return &connection{socket: socket}, nil
}

func (c *connection) close() error { return syscall.Close(c.socket) }

// send makes all changes at once, or none.
func (c *connection) send(messages ...message) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.sequence++
	batch := message{kind: batchBegin}.encode(c.sequence, 0, subsystem)
	for _, m := range messages {
		batch = append(batch, m.encode(c.sequence, familyInet, 0)...)
	}
	batch = append(batch, message{kind: batchEnd, flags: syscall.NLM_F_ACK}.encode(c.sequence, 0, subsystem)...)
	if err := syscall.Sendto(c.socket, batch, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return os.NewSyscallError("sendto", err)
	}
	return c.answer()
}

// answer returns the first error of the present batch, and skips what is left of earlier ones.
func (c *connection) answer() error {
	buffer := make([]byte, answerSize)
	for {
		n, _, err := syscall.Recvfrom(c.socket, buffer, 0)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return os.NewSyscallError("recvfrom", err)
		}
		answers, err := syscall.ParseNetlinkMessage(buffer[:n])
		if err != nil {
			return err
		}
		for _, a := range answers {
			if a.Header.Seq != c.sequence || a.Header.Type != syscall.NLMSG_ERROR || len(a.Data) < numberSize {
				continue
			}
			if code := int32(binary.NativeEndian.Uint32(a.Data)); code != 0 {
				return syscall.Errno(-code)
			}
			return nil
		}
	}
}

func attribute(kind uint16, value []byte) []byte {
	data := binary.NativeEndian.AppendUint16(nil, uint16(headerSize+len(value)))
	data = append(binary.NativeEndian.AppendUint16(data, kind), value...)
	for len(data)%alignment != 0 {
		data = append(data, 0)
	}
	return data
}

func nested(kind uint16, attributes ...[]byte) []byte {
	return attribute(kind|nestedFlag, join(attributes...))
}

func text(kind uint16, value string) []byte { return attribute(kind, append([]byte(value), 0)) }

func number(kind uint16, value uint32) []byte { return attribute(kind, big32(value)) }

func join(attributes ...[]byte) []byte {
	var all []byte
	for _, a := range attributes {
		all = append(all, a...)
	}
	return all
}

func big16(value uint16) []byte { return binary.BigEndian.AppendUint16(nil, value) }

func big32(value uint32) []byte { return binary.BigEndian.AppendUint32(nil, value) }

func native16(value uint16) []byte { return binary.NativeEndian.AppendUint16(nil, value) }
