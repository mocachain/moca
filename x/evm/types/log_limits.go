package types

const (
	// MaxLogsPerTx is the maximum number of logs a single EVM message may retain.
	MaxLogsPerTx = 65_536
	// MaxLogDataBytesPerTx is the maximum aggregate log data size, in bytes, a single EVM message may retain.
	MaxLogDataBytesPerTx = 4 * 1024 * 1024
)
