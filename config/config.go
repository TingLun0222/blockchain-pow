package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	NodeType   string
	DataDir    string
	P2PPort    int
	RPCPort    int
	BootPeers  []string
	MaxPeers   int
	MinerAddr  [20]byte
	Difficulty uint64
	BlockTime  time.Duration
	ChainID    uint64
}

func DefaultConfig() *Config {
	return &Config{
		NodeType:   "full",
		DataDir:    "./data",
		P2PPort:    30303,
		RPCPort:    8545,
		MaxPeers:   10,
		Difficulty: 4,
		BlockTime:  10 * time.Second,
		ChainID:    1337,
	}
}

// FromEnv loads configuration overrides from environment variables.
func FromEnv(cfg *Config) *Config {
	if v := os.Getenv("NODE_TYPE"); v != "" {
		cfg.NodeType = v
	}
	if v := os.Getenv("DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("P2P_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.P2PPort = n
		}
	}
	if v := os.Getenv("RPC_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.RPCPort = n
		}
	}
	if v := os.Getenv("BOOT_PEERS"); v != "" {
		cfg.BootPeers = strings.Split(v, ",")
	}
	if v := os.Getenv("DIFFICULTY"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			cfg.Difficulty = n
		}
	}
	return cfg
}
