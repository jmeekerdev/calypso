package firewall

// Expressions of a rule, from linux/netfilter/nf_tables.h. Each one works on registers, and the next one runs only if it matches.

const (
	tableOwned    = 2
	tablePersists = 4
	hookOutput    = 3
	drop          = 0
	accept        = 1

	metaOutputType = 9
	metaUser       = 10
	metaProtocol   = 16

	equal          = 0
	notEqual       = 1
	lessOrEqual    = 3
	greaterOrEqual = 5

	conntrackDirection = 1
	directionReply     = 1

	transportHeader = 2
	destinationPort = 2
	portSize        = 2
	numberSize      = 4
	verdictRegister = 0
	rejectWithReset = 1

	// Types are known only to nft, from its datatype.h.
	typePort = 13
	typeUser = 24
	typeBits = 6

	// register is the first of those with four bytes.
	register = 8
)

func expression(name string, attributes ...[]byte) []byte {
	return nested(1, text(1, name), nested(2, attributes...))
}

func loadMeta(key uint32) []byte { return expression("meta", number(1, register), number(2, key)) }

// loadDirection tells whether a packet comes from the one who has connected, or answers.
func loadDirection() []byte {
	return expression("ct", number(1, register), number(2, conntrackDirection))
}

// loadPort gets the port to which a packet goes. It is at the same place for TCP and UDP.
func loadPort(to uint32) []byte {
	return expression("payload", number(1, to), number(2, transportHeader), number(3, destinationPort), number(4, portSize))
}

// toBigEndian prepares a number for comparisons, which start with the first byte.
func toBigEndian() []byte {
	return expression("byteorder", number(1, register), number(2, register), number(3, 1), number(4, numberSize), number(5, numberSize))
}

func compare(operation uint32, value []byte) []byte {
	return expression("cmp", number(1, register), number(2, operation), nested(3, attribute(1, value)))
}

// lookup continues if the registers have an ID and a port that are in the set.
func lookup() []byte {
	return expression("lookup", text(1, setName), number(2, register), number(4, 1))
}

func verdict(code uint32) []byte {
	return expression("immediate", number(1, verdictRegister), nested(2, nested(2, number(1, code))))
}

// resetTCP answers as if no server were there. ICMP would not do, because the kernel limits how often it answers with that.
func resetTCP() []byte {
	return expression("reject", number(1, rejectWithReset), attribute(2, []byte{0}))
}
